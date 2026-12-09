// Ekip: pure helpers behind the shared sheet's right-click menu, kept apart from the grid so they can be tested.

export interface CellEdit {
	row: number
	col: number
	value: string
}

const collator = new Intl.Collator('tr', {numeric: true, sensitivity: 'base'})

// Reads "1.200", "1.200,50", "2,5" and "2.5" as numbers; anything else is text.
function asNumber(value: string): number | null {
	let text = value.trim()
	if (text.includes(',')) text = text.replace(/\./g, '').replace(',', '.')
	else if (/^-?\d{1,3}(\.\d{3})+$/.test(text)) text = text.replace(/\./g, '')
	if (!/^-?\d+(\.\d+)?$/.test(text)) return null
	return Number(text)
}

/**
 * Sorts the sheet's rows by one column and returns the cell edits that produce the new order. Empty rows stay at the
 * bottom, numbers compare as numbers, text compares the Turkish way. With `keepHeader` the first row stays in place.
 */
export function sortRowsEdits(data: string[][], col: number, descending: boolean, keepHeader: boolean): CellEdit[] {
	const start = keepHeader ? 1 : 0
	let end = data.length
	while (end > start && data[end - 1].every(v => (v ?? '') === '')) end--
	const rows = data.slice(start, end).map(r => r.map(v => v ?? ''))
	const sorted = [...rows].sort((a, b) => {
		const x = a[col] ?? '', y = b[col] ?? ''
		if (x === '' || y === '') return x === y ? 0 : x === '' ? 1 : -1
		const nx = asNumber(x), ny = asNumber(y)
		const order = nx !== null && ny !== null ? nx - ny : collator.compare(x, y)
		return descending ? -order : order
	})
	const edits: CellEdit[] = []
	sorted.forEach((row, i) => row.forEach((value, c) => {
		if (value !== rows[i][c]) edits.push({row: start + i, col: c, value})
	}))
	return edits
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
