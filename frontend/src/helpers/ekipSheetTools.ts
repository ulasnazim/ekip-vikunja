// Ekip: pure helpers behind the shared sheet's right-click menu, kept apart from the grid so they can be tested.

import {parseSheetNumber, shiftFormulaReferences, type ShiftAxis} from './ekipFormula'

export interface CellEdit {
	row: number
	col: number
	value: string
}

const collator = new Intl.Collator('tr', {numeric: true, sensitivity: 'base'})

/**
 * The order of the sheet's rows after sorting by one column: entry i is the row that moves to position i (counted
 * from `keepHeader ? 1 : 0`). Empty rows stay at the bottom, numbers compare as numbers, text the Turkish way.
 */
export function sortOrder(data: string[][], col: number, descending: boolean, keepHeader: boolean): {start: number, order: number[]} {
	const start = keepHeader ? 1 : 0
	let end = data.length
	while (end > start && data[end - 1].every(v => (v ?? '') === '')) end--
	const order = Array.from({length: Math.max(0, end - start)}, (_, i) => start + i)
	order.sort((ra, rb) => {
		const x = data[ra][col] ?? '', y = data[rb][col] ?? ''
		if (x === '' || y === '') return x === y ? 0 : x === '' ? 1 : -1
		const nx = parseSheetNumber(x), ny = parseSheetNumber(y)
		const result = nx !== null && ny !== null ? nx - ny : collator.compare(x, y)
		return descending ? -result : result
	})
	return {start, order}
}

/** The cell edits that put `grid` (values or formatting) into the given row order. */
export function reorderEdits(grid: string[][], start: number, order: number[]): CellEdit[] {
	const edits: CellEdit[] = []
	order.forEach((from, i) => {
		const target = start + i
		if (from === target) return
		grid[from].forEach((value, c) => {
			if ((value ?? '') !== (grid[target][c] ?? '')) edits.push({row: target, col: c, value: value ?? ''})
		})
	})
	return edits
}

export function sortRowsEdits(data: string[][], col: number, descending: boolean, keepHeader: boolean): CellEdit[] {
	const {start, order} = sortOrder(data, col, descending, keepHeader)
	return reorderEdits(data, start, order)
}

export interface CellFormat {
	bold?: boolean
	italic?: boolean
	underline?: boolean
	strike?: boolean
	align?: 'l' | 'c' | 'r'
	color?: string
	fill?: string
}

const HEX = /^#[0-9a-f]{6}$/

/** Reads the stored formatting code ("b;i;a:c;c:#rrggbb;f:#rrggbb"); unknown parts are ignored. */
export function parseFormat(style: string | undefined): CellFormat {
	const format: CellFormat = {}
	for (const part of (style ?? '').split(';')) {
		if (part === 'b') format.bold = true
		else if (part === 'i') format.italic = true
		else if (part === 'u') format.underline = true
		else if (part === 's') format.strike = true
		else if (/^a:[lcr]$/.test(part)) format.align = part.slice(2) as CellFormat['align']
		else if (part.startsWith('c:') && HEX.test(part.slice(2))) format.color = part.slice(2)
		else if (part.startsWith('f:') && HEX.test(part.slice(2))) format.fill = part.slice(2)
	}
	return format
}

export function formatCode(format: CellFormat): string {
	const parts: string[] = []
	if (format.bold) parts.push('b')
	if (format.italic) parts.push('i')
	if (format.underline) parts.push('u')
	if (format.strike) parts.push('s')
	if (format.align) parts.push(`a:${format.align}`)
	if (format.color && HEX.test(format.color)) parts.push(`c:${format.color}`)
	if (format.fill && HEX.test(format.fill)) parts.push(`f:${format.fill}`)
	return parts.join(';')
}

/** Moves saved column widths along when columns are inserted or deleted, so each width stays with its column. */
export function shiftWidths(widths: Record<string, number>, index: number, shift: number): Record<string, number> {
	const result: Record<string, number> = {}
	for (const [key, width] of Object.entries(widths)) {
		const col = Number(key)
		if (shift < 0 && col >= index && col < index - shift) continue
		result[col >= index ? col + shift : col] = width
	}
	return result
}

/** The non-empty values of rows or columns about to be deleted, so a delete can be undone. */
export function capturedValues(data: string[][], axis: 'rows' | 'columns', index: number, count: number): CellEdit[] {
	const kept: CellEdit[] = []
	data.forEach((row, r) => row.forEach((value, c) => {
		const position = axis === 'rows' ? r : c
		if (position >= index && position < index + count && (value ?? '') !== '') kept.push({row: r, col: c, value})
	}))
	return kept
}

/**
 * The edits that keep formulas pointing at the same cells after rows or columns are inserted (shift > 0) or
 * deleted (shift < 0) at `index`, addressed at each formula's position after the change.
 */
export function formulaEditsAfterShift(data: string[][], axis: ShiftAxis, index: number, shift: number): CellEdit[] {
	const edits: CellEdit[] = []
	data.forEach((row, r) => row.forEach((value, c) => {
		if (!value?.startsWith('=')) return
		const position = axis === 'rows' ? r : c
		if (shift < 0 && position >= index && position < index - shift) return
		const moved = position >= index ? position + shift : position
		const text = shiftFormulaReferences(value, axis, index, shift)
		if (text !== value) edits.push(axis === 'rows' ? {row: moved, col: c, value: text} : {row: r, col: moved, value: text})
	}))
	return edits
}

/** Every formula as it is now, so an undo can put them back after their references were rewritten. */
export function formulaCells(data: string[][]): CellEdit[] {
	const cells: CellEdit[] = []
	data.forEach((row, r) => row.forEach((value, c) => { if (value?.startsWith('=')) cells.push({row: r, col: c, value}) }))
	return cells
}
