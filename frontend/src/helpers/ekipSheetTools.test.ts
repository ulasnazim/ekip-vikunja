import {describe, expect, it} from 'vitest'

import {capturedValues, shiftWidths, sortRowsEdits} from './ekipSheetTools'

function apply(data: string[][], edits: {row: number, col: number, value: string}[]) {
	const copy = data.map(r => [...r])
	for (const e of edits) copy[e.row][e.col] = e.value
	return copy
}

describe('sortRowsEdits', () => {
	const data = [
		['Plaka', 'Adet'],
		['ŞL 3', '10'],
		['ÇA 1', '9'],
		['', ''],
		['AB 2', '1.200'],
		['KK 4', '2,5'],
		['', ''],
	]

	it('sorts by text the Turkish way and keeps the header', () => {
		const result = apply(data, sortRowsEdits(data, 0, false, true))
		expect(result.map(r => r[0])).toEqual(['Plaka', 'AB 2', 'ÇA 1', 'KK 4', 'ŞL 3', '', ''])
	})

	it('sorts numbers as numbers, descending, rows moving whole', () => {
		const result = apply(data, sortRowsEdits(data, 1, true, true))
		expect(result.slice(1, 5)).toEqual([['AB 2', '1.200'], ['ŞL 3', '10'], ['ÇA 1', '9'], ['KK 4', '2,5']])
	})

	it('can include the first row', () => {
		const result = apply(data, sortRowsEdits(data, 0, false, false))
		expect(result[0][0]).toBe('AB 2')
	})
})

describe('shiftWidths', () => {
	it('moves widths right on insert and drops deleted columns', () => {
		expect(shiftWidths({0: 80, 2: 200}, 1, 2)).toEqual({0: 80, 4: 200})
		expect(shiftWidths({0: 80, 1: 90, 3: 200}, 1, -2)).toEqual({0: 80, 1: 200})
	})
})

describe('capturedValues', () => {
	it('keeps non-empty cells of the deleted area', () => {
		const data = [['a', 'b'], ['', 'c'], ['d', '']]
		expect(capturedValues(data, 'rows', 1, 2)).toEqual([{row: 1, col: 1, value: 'c'}, {row: 2, col: 0, value: 'd'}])
		expect(capturedValues(data, 'columns', 0, 1)).toEqual([{row: 0, col: 0, value: 'a'}, {row: 2, col: 0, value: 'd'}])
	})
})
