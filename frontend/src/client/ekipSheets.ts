// Ekip: API calls for shared sheets (backend: pkg/routes/api/v1/ekip_sheets.go).
// The generated client only allows /api/v2 addresses, so these calls use fetch with the same session token and
// renew the session once when the server says it has expired, as the shared client does.
import {getToken, refreshToken} from '@/helpers/auth'
import {getApiRootUrl} from '@/helpers/apiUrl'

export class EkipSheetRequestError extends Error {
	constructor(public status: number) {
		super(`Sheet request failed with status ${status}`)
		this.name = 'EkipSheetRequestError'
	}
}

async function request<T>(method: string, path: string, body?: unknown, query?: Record<string, number>): Promise<T> {
	const url = new URL(`${getApiRootUrl()}/api/v1${path}`, window.location.origin)
	for (const [key, value] of Object.entries(query ?? {})) url.searchParams.set(key, String(value))
	const payload = body === undefined ? undefined : JSON.stringify(body)
	const send = () => fetch(url, {
		method,
		credentials: 'include',
		// Lets a save started while the tab closes still reach the server; browsers cap such requests at 64 KB.
		keepalive: payload !== undefined && payload.length < 60000,
		headers: {
			...(body === undefined ? {} : {'Content-Type': 'application/json'}),
			...(getToken() ? {Authorization: `Bearer ${getToken()}`} : {}),
		},
		body: payload,
	})
	let response = await send()
	if (response.status === 401) {
		try {
			await refreshToken(true)
			response = await send()
		} catch {
			// Fall through with the original 401.
		}
	}
	if (!response.ok) throw new EkipSheetRequestError(response.status)
	return response.json() as Promise<T>
}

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
	style: string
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

export const listSheets = (projectId: number) =>
	request<{sheets: EkipSheet[], can_write: boolean}>('GET', `/projects/${projectId}/ekip-sheets`)

export const createSheet = (projectId: number, title: string) =>
	request<EkipSheet>('PUT', `/projects/${projectId}/ekip-sheets`, {title})

export const updateSheet = (sheet: Pick<EkipSheet, 'id' | 'title' | 'rows' | 'cols' | 'meta'>) =>
	request<EkipSheet>('POST', `/ekip-sheets/${sheet.id}`, {title: sheet.title, rows: sheet.rows, cols: sheet.cols, meta: sheet.meta})

export const deleteSheet = (sheetId: number) =>
	request<unknown>('DELETE', `/ekip-sheets/${sheetId}`)

export const getSheet = (sheetId: number, since = 0) =>
	request<{sheet: EkipSheet, cells: EkipSheetCell[], can_write: boolean}>('GET', `/ekip-sheets/${sheetId}`, undefined, {since})

export const saveCells = (sheetId: number, edits: {row: number, col: number, value: string}[]) =>
	request<{revision: number}>('POST', `/ekip-sheets/${sheetId}/cells`, {edits})

export const saveStyles = (sheetId: number, styles: {row: number, col: number, style: string}[]) =>
	request<{revision: number}>('POST', `/ekip-sheets/${sheetId}/styles`, {styles})

export type EkipSheetStructureOp = 'insert_rows' | 'delete_rows' | 'insert_columns' | 'delete_columns'

export const changeStructure = (sheetId: number, op: EkipSheetStructureOp, index: number, count: number) =>
	request<EkipSheet>('POST', `/ekip-sheets/${sheetId}/structure`, {op, index, count})

export const getHistory = (sheetId: number, cell?: {row: number, col: number}) =>
	request<{changes: EkipSheetChange[], users: Record<string, EkipSheetUser>}>('GET', `/ekip-sheets/${sheetId}/history`, undefined, cell)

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
