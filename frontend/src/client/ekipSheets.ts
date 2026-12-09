// Ekip: API calls for shared sheets (backend: pkg/routes/api/v1/ekip_sheets.go).
// The shared API client adds the session and renews it; the sheet routes live under /api/v1.
import {client} from '@/client/generated/client.gen'
import {getApiRootUrl} from '@/helpers/apiUrl'

export interface EkipSheet {
	id: number
	project_id: number
	title: string
	rows: number
	cols: number
	meta: string
	revision: number
	created: string
	updated: string
}

export interface EkipSheetCell {
	row: number
	col: number
	value: string
	revision: number
	updated_by_id: number
	updated: string
}

export interface EkipSheetChange {
	id: number
	row: number
	col: number
	old_value: string
	new_value: string
	user_id: number
	revision: number
	created: string
}

export interface EkipSheetUser {
	id: number
	name: string
	username: string
}

export interface EkipSheetMeta {
	widths?: Record<string, number>
}

const v1 = () => `${getApiRootUrl()}/api/v1`
const json = {'Content-Type': 'application/json'}

export async function listSheets(projectId: number) {
	const {data} = await client.get({baseUrl: v1(), url: `/projects/${projectId}/ekip-sheets`})
	return data as {sheets: EkipSheet[], can_write: boolean}
}

export async function createSheet(projectId: number, title: string) {
	const {data} = await client.put({baseUrl: v1(), url: `/projects/${projectId}/ekip-sheets`, body: {title}, headers: json})
	return data as EkipSheet
}

export async function updateSheet(sheet: Pick<EkipSheet, 'id' | 'title' | 'rows' | 'cols' | 'meta'>) {
	const {data} = await client.post({
		baseUrl: v1(),
		url: `/ekip-sheets/${sheet.id}`,
		body: {title: sheet.title, rows: sheet.rows, cols: sheet.cols, meta: sheet.meta},
		headers: json,
	})
	return data as EkipSheet
}

export async function deleteSheet(sheetId: number) {
	await client.delete({baseUrl: v1(), url: `/ekip-sheets/${sheetId}`})
}

export async function getSheet(sheetId: number, since = 0) {
	const {data} = await client.get({baseUrl: v1(), url: `/ekip-sheets/${sheetId}`, query: {since}})
	return data as {sheet: EkipSheet, cells: EkipSheetCell[], can_write: boolean}
}

export async function saveCells(sheetId: number, edits: {row: number, col: number, value: string}[]) {
	const {data} = await client.post({baseUrl: v1(), url: `/ekip-sheets/${sheetId}/cells`, body: {edits}, headers: json})
	return data as {revision: number}
}

export async function getHistory(sheetId: number, cell?: {row: number, col: number}) {
	const {data} = await client.get({baseUrl: v1(), url: `/ekip-sheets/${sheetId}/history`, query: cell ?? {}})
	return data as {changes: EkipSheetChange[], users: Record<string, EkipSheetUser>}
}

/** Spreadsheet name of a cell, for example row 0, column 1 → "B1". */
export function cellName(row: number, col: number): string {
	let name = ''
	let n = col + 1
	while (n > 0) {
		const rest = (n - 1) % 26
		name = String.fromCharCode(65 + rest) + name
		n = Math.floor((n - 1) / 26)
	}
	return `${name}${row + 1}`
}

export function parseMeta(meta: string): EkipSheetMeta {
	try {
		const parsed = JSON.parse(meta || '{}')
		return typeof parsed === 'object' && parsed !== null ? parsed : {}
	} catch {
		return {}
	}
}
