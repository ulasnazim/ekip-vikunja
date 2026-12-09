// Ekip: a small, safe formula evaluator for shared sheets.
//
// The grid library's own formula engine turns cell text into JavaScript and runs it, so a crafted formula, or plain
// text referenced by a formula, could run code in other people's browsers. Sheets therefore switch that engine off
// and compute formulas here instead: the text is parsed into a small expression tree and evaluated by this code
// only. Nothing is ever passed to eval or Function. Unknown names and functions are errors, not code.

export type FormulaValue = number | string | boolean

export const FORMULA_ERROR = '#ERROR'
export const FORMULA_DIV0 = '#DIV/0!'
export const FORMULA_CYCLE = '#CYCLE!'

class FormulaError extends Error {
	constructor(public code: string) {
		super(code)
	}
}

type Token =
	| {kind: 'num', value: number}
	| {kind: 'str', value: string}
	| {kind: 'ref', col: number, row: number}
	| {kind: 'name', value: string}
	| {kind: 'op', value: string}

type Node =
	| {kind: 'num', value: number}
	| {kind: 'str', value: string}
	| {kind: 'bool', value: boolean}
	| {kind: 'ref', col: number, row: number}
	| {kind: 'range', from: {col: number, row: number}, to: {col: number, row: number}}
	| {kind: 'unary', op: string, arg: Node}
	| {kind: 'binary', op: string, left: Node, right: Node}
	| {kind: 'call', name: string, args: Node[]}

const MAX_LENGTH = 2000
const MAX_RANGE_CELLS = 20000

export function columnIndex(letters: string): number {
	let n = 0
	for (const ch of letters) n = n * 26 + (ch.charCodeAt(0) - 64)
	return n - 1
}

function tokenize(text: string): Token[] {
	const tokens: Token[] = []
	let i = 0
	while (i < text.length) {
		const ch = text[i]
		if (ch === ' ' || ch === '\t') { i++; continue }
		if (ch === '"') {
			let value = ''
			i++
			for (;;) {
				if (i >= text.length) throw new FormulaError(FORMULA_ERROR)
				if (text[i] === '"') {
					if (text[i + 1] === '"') { value += '"'; i += 2; continue }
					i++
					break
				}
				value += text[i++]
			}
			tokens.push({kind: 'str', value})
			continue
		}
		const num = /^(\d+(\.\d+)?|\.\d+)/.exec(text.slice(i))
		if (num) {
			tokens.push({kind: 'num', value: Number(num[0])})
			i += num[0].length
			continue
		}
		const ref = /^\$?([A-Za-z]{1,3})\$?(\d{1,6})(?![A-Za-z0-9_(])/.exec(text.slice(i))
		if (ref) {
			tokens.push({kind: 'ref', col: columnIndex(ref[1].toUpperCase()), row: Number(ref[2]) - 1})
			i += ref[0].length
			continue
		}
		const name = /^[A-Za-z][A-Za-z0-9.]*/.exec(text.slice(i))
		if (name) {
			tokens.push({kind: 'name', value: name[0].toUpperCase()})
			i += name[0].length
			continue
		}
		const op = /^(<=|>=|<>|[-+*/^&=<>(),;:%])/.exec(text.slice(i))
		if (op) {
			tokens.push({kind: 'op', value: op[0] === ';' ? ',' : op[0]})
			i += op[0].length
			continue
		}
		throw new FormulaError(FORMULA_ERROR)
	}
	return tokens
}

function parse(tokens: Token[]): Node {
	let pos = 0
	const peek = () => tokens[pos]
	const isOp = (value: string) => peek()?.kind === 'op' && (peek() as {value: string}).value === value
	const expectOp = (value: string) => {
		if (!isOp(value)) throw new FormulaError(FORMULA_ERROR)
		pos++
	}

	const comparison = (): Node => {
		let left = concat()
		while (['=', '<>', '<', '>', '<=', '>='].some(isOp)) {
			const op = (tokens[pos++] as {value: string}).value
			left = {kind: 'binary', op, left, right: concat()}
		}
		return left
	}
	const concat = (): Node => {
		let left = additive()
		while (isOp('&')) { pos++; left = {kind: 'binary', op: '&', left, right: additive()} }
		return left
	}
	const additive = (): Node => {
		let left = multiplicative()
		while (isOp('+') || isOp('-')) {
			const op = (tokens[pos++] as {value: string}).value
			left = {kind: 'binary', op, left, right: multiplicative()}
		}
		return left
	}
	const multiplicative = (): Node => {
		let left = power()
		while (isOp('*') || isOp('/')) {
			const op = (tokens[pos++] as {value: string}).value
			left = {kind: 'binary', op, left, right: power()}
		}
		return left
	}
	const power = (): Node => {
		const base = unary()
		if (isOp('^')) { pos++; return {kind: 'binary', op: '^', left: base, right: power()} }
		return base
	}
	const unary = (): Node => {
		if (isOp('-') || isOp('+')) {
			const op = (tokens[pos++] as {value: string}).value
			return {kind: 'unary', op, arg: unary()}
		}
		const node = primary()
		if (isOp('%')) { pos++; return {kind: 'binary', op: '/', left: node, right: {kind: 'num', value: 100}} }
		return node
	}
	const primary = (): Node => {
		const t = peek()
		if (!t) throw new FormulaError(FORMULA_ERROR)
		pos++
		if (t.kind === 'num') return {kind: 'num', value: t.value}
		if (t.kind === 'str') return {kind: 'str', value: t.value}
		if (t.kind === 'ref') {
			if (isOp(':')) {
				pos++
				const end = tokens[pos++]
				if (!end || end.kind !== 'ref') throw new FormulaError(FORMULA_ERROR)
				return {kind: 'range', from: {col: t.col, row: t.row}, to: {col: end.col, row: end.row}}
			}
			return {kind: 'ref', col: t.col, row: t.row}
		}
		if (t.kind === 'name') {
			if (t.value === 'TRUE' || t.value === 'FALSE') return {kind: 'bool', value: t.value === 'TRUE'}
			if (!(t.value in FUNCTIONS)) throw new FormulaError(FORMULA_ERROR)
			expectOp('(')
			const args: Node[] = []
			if (!isOp(')')) {
				args.push(comparison())
				while (isOp(',')) { pos++; args.push(comparison()) }
			}
			expectOp(')')
			return {kind: 'call', name: t.value, args}
		}
		if (t.kind === 'op' && t.value === '(') {
			const inner = comparison()
			expectOp(')')
			return inner
		}
		throw new FormulaError(FORMULA_ERROR)
	}

	const tree = comparison()
	if (pos !== tokens.length) throw new FormulaError(FORMULA_ERROR)
	return tree
}

/**
 * Reads cell text as a number the way people type it here: "1.200" and "1.200,50" (Turkish), "2,5" and "2.5".
 * Returns null for anything that is not a number.
 */
export function parseSheetNumber(value: string): number | null {
	let text = value.trim()
	if (text.includes(',')) text = text.replace(/\./g, '').replace(',', '.')
	else if (/^-?\d{1,3}(\.\d{3})+$/.test(text)) text = text.replace(/\./g, '')
	if (!/^-?(\d+(\.\d+)?|\.\d+)$/.test(text)) return null
	return Number(text)
}

const toNumber = (v: FormulaValue): number => {
	if (typeof v === 'number') return v
	if (typeof v === 'boolean') return v ? 1 : 0
	if (v.trim() === '') return 0
	const n = parseSheetNumber(v)
	if (n === null) throw new FormulaError(FORMULA_ERROR)
	return n
}
const toText = (v: FormulaValue): string => typeof v === 'boolean' ? (v ? 'TRUE' : 'FALSE') : String(v)
const toBool = (v: FormulaValue): boolean => typeof v === 'boolean' ? v : toNumber(v) !== 0
const numericOnly = (values: FormulaValue[]) => values.filter(v => typeof v === 'number' || (typeof v === 'string' && parseSheetNumber(v) !== null)).map(toNumber)

// Each function receives its arguments already evaluated; a range argument arrives as a list.
type Arg = FormulaValue | FormulaValue[]
const flat = (args: Arg[]): FormulaValue[] => args.flatMap(a => Array.isArray(a) ? a : [a])
const single = (a: Arg | undefined): FormulaValue => {
	if (a === undefined || Array.isArray(a)) throw new FormulaError(FORMULA_ERROR)
	return a
}

const FUNCTIONS: Record<string, (args: Arg[]) => FormulaValue> = {
	SUM: args => numericOnly(flat(args)).reduce((a, b) => a + b, 0),
	AVERAGE: args => {
		const n = numericOnly(flat(args))
		if (!n.length) throw new FormulaError(FORMULA_DIV0)
		return n.reduce((a, b) => a + b, 0) / n.length
	},
	MIN: args => { const n = numericOnly(flat(args)); return n.length ? Math.min(...n) : 0 },
	MAX: args => { const n = numericOnly(flat(args)); return n.length ? Math.max(...n) : 0 },
	COUNT: args => numericOnly(flat(args)).length,
	COUNTA: args => flat(args).filter(v => toText(v) !== '').length,
	ROUND: args => {
		const digits = args.length > 1 ? toNumber(single(args[1])) : 0
		const f = 10 ** digits
		return Math.round(toNumber(single(args[0])) * f) / f
	},
	ABS: args => Math.abs(toNumber(single(args[0]))),
	IF: args => toBool(single(args[0])) ? (args.length > 1 ? single(args[1]) : true) : (args.length > 2 ? single(args[2]) : false),
	AND: args => flat(args).every(toBool),
	OR: args => flat(args).some(toBool),
	NOT: args => !toBool(single(args[0])),
	CONCATENATE: args => flat(args).map(toText).join(''),
	CONCAT: args => flat(args).map(toText).join(''),
	LEN: args => toText(single(args[0])).length,
	UPPER: args => toText(single(args[0])).toLocaleUpperCase('tr-TR'),
	LOWER: args => toText(single(args[0])).toLocaleLowerCase('tr-TR'),
}

export type CellReader = (row: number, col: number) => string

/**
 * Evaluates `formula` (with or without the leading "=") against the sheet. Referenced cells that hold formulas are
 * evaluated in turn; a loop is reported as #CYCLE! instead of running forever.
 */
export function evaluateFormula(formula: string, read: CellReader, visiting: Set<string> = new Set()): FormulaValue {
	try {
		const text = formula.startsWith('=') ? formula.slice(1) : formula
		if (text.length > MAX_LENGTH) throw new FormulaError(FORMULA_ERROR)
		return evaluate(parse(tokenize(text)), read, visiting)
	} catch (e) {
		if (e instanceof FormulaError) return e.code
		throw e
	}
}

function cellValue(row: number, col: number, read: CellReader, visiting: Set<string>): FormulaValue {
	const raw = read(row, col) ?? ''
	if (!raw.startsWith('=')) return raw
	const key = `${row}:${col}`
	if (visiting.has(key)) throw new FormulaError(FORMULA_CYCLE)
	visiting.add(key)
	try {
		const result = evaluate(parse(tokenize(raw.slice(1))), read, visiting)
		if (typeof result === 'string' && result.startsWith('#')) throw new FormulaError(result)
		return result
	} finally {
		visiting.delete(key)
	}
}

function evaluate(node: Node, read: CellReader, visiting: Set<string>): FormulaValue {
	const ev = (n: Node) => evaluate(n, read, visiting)
	switch (node.kind) {
		case 'num': return node.value
		case 'str': return node.value
		case 'bool': return node.value
		case 'ref': return cellValue(node.row, node.col, read, visiting)
		case 'range': throw new FormulaError(FORMULA_ERROR)
		case 'unary': {
			const v = toNumber(ev(node.arg))
			return node.op === '-' ? -v : v
		}
		case 'call': {
			const args: Arg[] = node.args.map(a => a.kind === 'range' ? rangeValues(a, read, visiting) : ev(a))
			return FUNCTIONS[node.name](args)
		}
		case 'binary': {
			const l = ev(node.left), r = ev(node.right)
			switch (node.op) {
				case '+': return toNumber(l) + toNumber(r)
				case '-': return toNumber(l) - toNumber(r)
				case '*': return toNumber(l) * toNumber(r)
				case '/': {
					const d = toNumber(r)
					if (d === 0) throw new FormulaError(FORMULA_DIV0)
					return toNumber(l) / d
				}
				case '^': return toNumber(l) ** toNumber(r)
				case '&': return toText(l) + toText(r)
				default: return compare(node.op, l, r)
			}
		}
	}
}

function rangeValues(node: Extract<Node, {kind: 'range'}>, read: CellReader, visiting: Set<string>): FormulaValue[] {
	const r1 = Math.min(node.from.row, node.to.row), r2 = Math.max(node.from.row, node.to.row)
	const c1 = Math.min(node.from.col, node.to.col), c2 = Math.max(node.from.col, node.to.col)
	if ((r2 - r1 + 1) * (c2 - c1 + 1) > MAX_RANGE_CELLS) throw new FormulaError(FORMULA_ERROR)
	const values: FormulaValue[] = []
	for (let r = r1; r <= r2; r++) {
		for (let c = c1; c <= c2; c++) values.push(cellValue(r, c, read, visiting))
	}
	return values
}

function compare(op: string, l: FormulaValue, r: FormulaValue): boolean {
	const bothNumbers = numericOnly([l]).length === 1 && numericOnly([r]).length === 1
	const a = bothNumbers ? toNumber(l) : toText(l).toLocaleLowerCase('tr-TR')
	const b = bothNumbers ? toNumber(r) : toText(r).toLocaleLowerCase('tr-TR')
	switch (op) {
		case '=': return a === b
		case '<>': return a !== b
		case '<': return a < b
		case '>': return a > b
		case '<=': return a <= b
		default: return a >= b
	}
}

/** How a computed value is shown in a cell. */
export function displayFormulaValue(v: FormulaValue): string {
	if (typeof v === 'number') {
		if (!Number.isFinite(v)) return FORMULA_ERROR
		return String(Math.round(v * 1e10) / 1e10)
	}
	return toText(v)
}

export type ShiftAxis = 'rows' | 'columns'

function columnLetters(index: number): string {
	let name = ''
	let n = index + 1
	while (n > 0) {
		const rest = (n - 1) % 26
		name = String.fromCharCode(65 + rest) + name
		n = Math.floor((n - 1) / 26)
	}
	return name
}

// Where position `p` lands after inserting (shift > 0) or deleting (shift < 0) at `index`; null when it was deleted.
function shiftPosition(p: number, index: number, shift: number): number | null {
	if (shift > 0) return p >= index ? p + shift : p
	if (p < index) return p
	if (p < index - shift) return null
	return p + shift
}

const REF_PATTERN = /(\$?)([A-Za-z]{1,3})(\$?)(\d{1,6})(?:(:)(\$?)([A-Za-z]{1,3})(\$?)(\d{1,6}))?(?![A-Za-z0-9_(])/y

/**
 * Rewrites a formula's cell references after rows or columns were inserted or deleted, the way spreadsheets do:
 * references move with their cells, ranges grow or shrink, and a reference to a deleted cell becomes #REF!.
 * Text inside double quotes is left alone.
 */
export function shiftFormulaReferences(formula: string, axis: ShiftAxis, index: number, shift: number): string {
	let result = ''
	let i = 0
	while (i < formula.length) {
		const ch = formula[i]
		if (ch === '"') {
			const close = formula.indexOf('"', i + 1)
			const end = close === -1 ? formula.length : close + 1
			result += formula.slice(i, end)
			i = end
			continue
		}
		const before = i > 0 ? formula[i - 1] : ''
		REF_PATTERN.lastIndex = i
		const m = /[A-Za-z0-9_.]/.test(before) ? null : REF_PATTERN.exec(formula)
		if (!m) {
			result += ch
			i++
			continue
		}
		i = REF_PATTERN.lastIndex
		const ref = (d1: string, col: string, d2: string, row: string) => ({d1, col: columnIndex(col.toUpperCase()), d2, row: Number(row) - 1})
		const start = ref(m[1], m[2], m[3], m[4])
		const end = m[5] ? ref(m[6], m[7], m[8], m[9]) : null
		const key = axis === 'rows' ? 'row' : 'col'
		const write = (r: {d1: string, col: number, d2: string, row: number}) => `${r.d1}${columnLetters(r.col)}${r.d2}${r.row + 1}`
		if (!end) {
			const moved = shiftPosition(start[key], index, shift)
			result += moved === null ? '#REF!' : write({...start, [key]: moved})
			continue
		}
		let from = Math.min(start[key], end[key]), to = Math.max(start[key], end[key])
		if (shift > 0) {
			from = shiftPosition(from, index, shift) as number
			to = shiftPosition(to, index, shift) as number
		} else {
			const removedEnd = index - shift
			from = from >= removedEnd ? from + shift : Math.min(from, index)
			to = to >= removedEnd ? to + shift : Math.min(to, index - 1)
		}
		result += to < from ? '#REF!' : `${write({...start, [key]: from})}:${write({...end, [key]: to})}`
	}
	return result
}
