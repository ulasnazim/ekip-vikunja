import {describe, expect, it, afterEach} from 'vitest'

import {displayFormulaValue, evaluateFormula, FORMULA_CYCLE, FORMULA_DIV0, FORMULA_ERROR, shiftFormulaReferences} from './ekipFormula'

function sheet(cells: Record<string, string>) {
	return (row: number, col: number) => cells[`${String.fromCharCode(65 + col)}${row + 1}`] ?? ''
}

const pwned = () => (globalThis as Record<string, unknown>).__pwned

afterEach(() => {
	delete (globalThis as Record<string, unknown>).__pwned
})

describe('evaluateFormula', () => {
	it('does arithmetic with references and ranges', () => {
		const read = sheet({A1: '6', A2: '12', A3: '=A1+A2', B1: 'text'})
		expect(evaluateFormula('=A1+A2', read)).toBe(18)
		expect(evaluateFormula('=SUM(A1:A3)', read)).toBe(36)
		expect(evaluateFormula('=AVERAGE(A1:A2)', read)).toBe(9)
		expect(evaluateFormula('=(A1+A2)*2/4', read)).toBe(9)
		expect(evaluateFormula('=2^3', read)).toBe(8)
		expect(evaluateFormula('=50%', read)).toBe(0.5)
		expect(evaluateFormula('=COUNT(A1:B1)', read)).toBe(1)
		expect(evaluateFormula('=COUNTA(A1:B1)', read)).toBe(2)
		expect(evaluateFormula('=SUM(C1:C4)', sheet({C1: '1.200', C2: '2,5', C3: '0.5', C4: '1.200,50'}))).toBe(2403.5)
	})

	it('handles text, comparisons and IF', () => {
		const read = sheet({A1: 'Kaner', B1: '6'})
		expect(evaluateFormula('=A1&" - "&B1', read)).toBe('Kaner - 6')
		expect(evaluateFormula('=IF(B1>5,"çok","az")', read)).toBe('çok')
		expect(evaluateFormula('=IF(B1<5;"çok";"az")', read)).toBe('az')
		expect(evaluateFormula('="a ""quoted"" word"', read)).toBe('a "quoted" word')
		expect(evaluateFormula('=UPPER("ışık")', read)).toBe('IŞIK')
		expect(evaluateFormula('=ROUND(2.345, 2)', read)).toBe(2.35)
	})

	it('reports errors instead of throwing', () => {
		const read = sheet({A1: '=B1', B1: '=A1', C1: 'abc'})
		expect(evaluateFormula('=A1', read)).toBe(FORMULA_CYCLE)
		expect(evaluateFormula('=1/0', read)).toBe(FORMULA_DIV0)
		expect(evaluateFormula('=C1+1', read)).toBe(FORMULA_ERROR)
		expect(evaluateFormula('=NOSUCHFN(1)', read)).toBe(FORMULA_ERROR)
		expect(evaluateFormula('=1+', read)).toBe(FORMULA_ERROR)
	})

	it('never runs code, whatever the formula or the referenced text holds', () => {
		const read = sheet({
			A1: 'x";globalThis.__pwned=1;"',
			A2: "x';globalThis.__pwned=1;'",
			A3: '1;globalThis.__pwned=1',
			A4: '=[]["constructor"]["constructor"]("globalThis.__pwned=1")()',
		})
		const attempts = [
			'=[]["constructor"]["constructor"]("globalThis.__pwned=1")()',
			'=(globalThis.__pwned=1)',
			'=constructor.constructor("globalThis.__pwned=1")()',
			'=A1', '=A1&""', '=A2', '=A3+1', '=A4', '=SUM(A1:A4)',
			'=`${globalThis.__pwned=1}`',
			'=\\u0061lert(1)',
		]
		for (const f of attempts) {
			const result = evaluateFormula(f, read)
			expect(['string', 'number', 'boolean']).toContain(typeof result)
		}
		expect(pwned()).toBeUndefined()
		expect(evaluateFormula('=A1', read)).toBe('x";globalThis.__pwned=1;"')
	})
})

describe('displayFormulaValue', () => {
	it('trims floating point noise', () => {
		expect(displayFormulaValue(0.1 + 0.2)).toBe('0.3')
		expect(displayFormulaValue(true)).toBe('TRUE')
		expect(displayFormulaValue(Infinity)).toBe(FORMULA_ERROR)
	})
})

describe('shiftFormulaReferences', () => {
	it('moves references and widens ranges on insert', () => {
		expect(shiftFormulaReferences('=SUM(B2:B4)', 'rows', 2, 1)).toBe('=SUM(B2:B5)')
		expect(shiftFormulaReferences('=A1+A3', 'rows', 1, 2)).toBe('=A1+A5')
		expect(shiftFormulaReferences('=A1+C1', 'columns', 1, 1)).toBe('=A1+D1')
		expect(shiftFormulaReferences('=$B$2*2', 'columns', 0, 1)).toBe('=$C$2*2')
	})

	it('shrinks ranges and marks deleted cells on delete', () => {
		expect(shiftFormulaReferences('=SUM(B2:B5)', 'rows', 2, -1)).toBe('=SUM(B2:B4)')
		expect(shiftFormulaReferences('=SUM(B2:B5)', 'rows', 0, -1)).toBe('=SUM(B1:B4)')
		expect(shiftFormulaReferences('=B3+1', 'rows', 2, -1)).toBe('=#REF!+1')
		expect(shiftFormulaReferences('=SUM(B3:B4)', 'rows', 2, -2)).toBe('=SUM(#REF!)')
		expect(evaluateFormula('=#REF!+1', () => '')).toBe(FORMULA_ERROR)
	})

	it('leaves text and function names alone', () => {
		expect(shiftFormulaReferences('=IF(A2>1,"A2 ok",LOG10(A2))', 'rows', 0, 1)).toBe('=IF(A3>1,"A2 ok",LOG10(A3))')
	})
})
