<script setup lang="ts">
// Ekip: shared sheets of a project. Each cell edit is saved on its own, edits by others arrive every few seconds,
// and the history panel shows who changed what and when.
import {computed, nextTick, onBeforeUnmount, ref, watch} from 'vue'
import {useI18n} from 'vue-i18n'
import {useRouter} from 'vue-router'
import {useQuery} from '@tanstack/vue-query'
import jspreadsheet from 'jspreadsheet-ce'
import 'jsuites/dist/jsuites.css'
import 'jspreadsheet-ce/dist/jspreadsheet.css'

import ProjectWrapper from '@/components/project/ProjectWrapper.vue'
import {projectQuery} from '@/client/queries/projects'
import {useBaseStore} from '@/stores/base'
import {formatDateSince} from '@/helpers/time/formatDate'
import {displayFormulaValue, evaluateFormula} from '@/helpers/ekipFormula'
import {
	cellName, createSheet, deleteSheet, getHistory, getSheet, listSheets, parseMeta, saveCells, updateSheet,
	type EkipSheet, type EkipSheetChange, type EkipSheetUser,
} from '@/client/ekipSheets'

const props = defineProps<{
	projectId: number,
	sheetId?: number,
}>()

const POLL_MS = 3000
const SAVE_DELAY_MS = 300
// The server accepts at most this many cell edits per request.
const MAX_EDITS_PER_SAVE = 1000
const DEFAULT_WIDTH = 120
const ROWS_STEP = 20

const {t} = useI18n()
const router = useRouter()
const baseStore = useBaseStore()
const project = useQuery(computed(() => projectQuery(props.projectId)))
watch(() => project.data.value, p => baseStore.setCurrentProject(p ?? null, 0), {immediate: true})

const sheets = ref<EkipSheet[]>([])
const canWrite = ref(false)
const loading = ref(true)
const loadError = ref('')
const active = ref<EkipSheet | null>(null)
const gridEl = ref<HTMLDivElement>()
const status = ref<'idle' | 'saving' | 'saved' | 'error'>('idle')

const newTitle = ref('')
const addingSheet = ref(false)
const renaming = ref(false)
const renameTitle = ref('')
const confirmDelete = ref(false)

const historyOpen = ref(false)
const historyCell = ref<{row: number, col: number} | null>(null)
const history = ref<EkipSheetChange[]>([])
const historyUsers = ref<Record<string, EkipSheetUser>>({})

// eslint-disable-next-line @typescript-eslint/no-explicit-any
let worksheet: any = null
let lastRevision = 0
let applyingRemote = false
let editing: {row: number, col: number} | null = null
let pollTimer: number | undefined
let saveTimer: number | undefined
let saving = false
const pending = new Map<string, {row: number, col: number, value: string}>()
// Opening a sheet waits on the network; when a newer open starts meanwhile (a route change during the first load),
// only the newest may draw, otherwise two grids end up stacked in the same box.
let openGeneration = 0

async function loadSheets() {
	loading.value = true
	loadError.value = ''
	try {
		const result = await listSheets(props.projectId)
		sheets.value = result.sheets
		canWrite.value = result.can_write
		const wanted = sheets.value.find(s => s.id === props.sheetId) ?? sheets.value[0] ?? null
		if (wanted && wanted.id !== props.sheetId) {
			await router.replace({name: 'project.sheets', params: {projectId: props.projectId, sheetId: wanted.id}})
		}
		await openSheet(wanted)
	} catch {
		loadError.value = t('ekip.sheets.loadError')
	} finally {
		loading.value = false
	}
}

function destroyGrid() {
	if (gridEl.value && worksheet) {
		jspreadsheet.destroy(gridEl.value as never, true)
	}
	worksheet = null
}

type GridReader = {getValueFromCoords: (x: number, y: number) => unknown}

function readerFor(grid: GridReader) {
	return (row: number, col: number) => {
		const v = grid.getValueFromCoords(col, row)
		return v === null || v === undefined ? '' : String(v)
	}
}

// Shows the computed result of a formula cell. textContent keeps any text, however crafted, from becoming markup.
function renderCell(cell: HTMLElement, value: unknown, _x: unknown, _y: unknown, instance: GridReader) {
	const raw = value === null || value === undefined ? '' : String(value)
	if (!raw.startsWith('=')) return
	cell.textContent = displayFormulaValue(evaluateFormula(raw, readerFor(instance)))
	cell.classList.add('is-formula')
}

// Formulas are not tracked as dependencies, so every formula cell is recomputed after any change.
function refreshFormulas() {
	const grid = worksheet as (GridReader & {getData: () => unknown[][], getCellFromCoords: (x: number, y: number) => HTMLElement | null}) | null
	if (!grid) return
	const rows = grid.getData()
	rows.forEach((cols, y) => cols.forEach((v, x) => {
		if (typeof v !== 'string' || !v.startsWith('=')) return
		const cell = grid.getCellFromCoords(x, y)
		if (cell) renderCell(cell, v, x, y, grid)
	}))
}

async function openSheet(sheet: EkipSheet | null) {
	const generation = ++openGeneration
	await flushNow()
	if (generation !== openGeneration) return
	destroyGrid()
	stopPolling()
	active.value = sheet
	renaming.value = false
	confirmDelete.value = false
	historyCell.value = null
	if (!sheet) return
	const {sheet: fresh, cells, can_write} = await getSheet(sheet.id)
	if (generation !== openGeneration) return
	active.value = fresh
	canWrite.value = can_write
	lastRevision = fresh.revision
	const data: string[][] = Array.from({length: fresh.rows}, () => Array<string>(fresh.cols).fill(''))
	for (const c of cells) {
		if (c.row < fresh.rows && c.col < fresh.cols) data[c.row][c.col] = c.value
	}
	const widths = parseMeta(fresh.meta).widths ?? {}
	await nextTick()
	if (generation !== openGeneration || !gridEl.value) return
	destroyGrid()
	gridEl.value.replaceChildren()
	const created = jspreadsheet(gridEl.value, {
		worksheets: [{
			data,
			minDimensions: [fresh.cols, fresh.rows],
			columns: Array.from({length: fresh.cols}, (_, i) => ({width: widths[i] ?? DEFAULT_WIDTH, render: renderCell})),
			editable: can_write,
			allowInsertRow: false,
			allowDeleteRow: false,
			allowInsertColumn: false,
			allowDeleteColumn: false,
			allowRenameColumn: false,
			columnSorting: false,
			tableOverflow: true,
			tableWidth: '100%',
			tableHeight: 'calc(100vh - 290px)',
			wordWrap: true,
		}],
		// The library's own formula engine runs cell text as JavaScript; formulas are computed by ekipFormula instead.
		parseFormulas: false,
		contextMenu: () => null,
		onafterchanges: (_instance, changes) => onLocalChanges(changes),
		oneditionstart: (_instance, _cell, x, y) => { editing = {row: Number(y), col: Number(x)} },
		oneditionend: () => { editing = null },
		onselection: (_instance, x1, y1, x2, y2) => onSelect(x1, y1, x2, y2),
		onresizecolumn: () => saveWidths(),
	})
	worksheet = Array.isArray(created) ? created[0] : created
	refreshFormulas()
	startPolling()
	if (historyOpen.value) loadHistory()
}

function onLocalChanges(changes: {x: string, y: string, value: unknown}[]) {
	if (!applyingRemote) refreshFormulas()
	if (applyingRemote || !active.value || !canWrite.value) return
	for (const c of changes) {
		const row = Number(c.y), col = Number(c.x)
		pending.set(`${row}:${col}`, {row, col, value: c.value == null ? '' : String(c.value)})
	}
	status.value = 'saving'
	window.clearTimeout(saveTimer)
	saveTimer = window.setTimeout(flushNow, SAVE_DELAY_MS)
}

async function flushNow(): Promise<void> {
	window.clearTimeout(saveTimer)
	if (saving || pending.size === 0 || !active.value) return
	saving = true
	const sheetId = active.value.id
	const batch = [...pending.values()].slice(0, MAX_EDITS_PER_SAVE)
	for (const e of batch) pending.delete(`${e.row}:${e.col}`)
	try {
		await saveCells(sheetId, batch)
		status.value = pending.size ? 'saving' : 'saved'
		if (historyOpen.value) loadHistory()
	} catch {
		// Keep the edits so the next attempt sends them again, unless the user typed something newer meanwhile.
		for (const e of batch) {
			const key = `${e.row}:${e.col}`
			if (!pending.has(key)) pending.set(key, e)
		}
		status.value = 'error'
		saveTimer = window.setTimeout(flushNow, 3000)
	} finally {
		saving = false
	}
	if (pending.size && status.value !== 'error') await flushNow()
}

async function pollOnce() {
	if (!active.value || document.visibilityState !== 'visible' || saving || editing) return
	const sheetId = active.value.id
	try {
		const {sheet, cells} = await getSheet(sheetId, lastRevision)
		if (!active.value || active.value.id !== sheetId || editing) return
		if (sheet.rows !== active.value.rows || sheet.cols !== active.value.cols) {
			await openSheet(sheet)
			return
		}
		applyingRemote = true
		try {
			for (const c of cells) {
				if (pending.has(`${c.row}:${c.col}`)) continue
				const current = worksheet?.getValueFromCoords(c.col, c.row)
				if ((current ?? '') !== c.value) worksheet?.setValueFromCoords(c.col, c.row, c.value, true)
			}
		} finally {
			applyingRemote = false
		}
		if (cells.length) refreshFormulas()
		lastRevision = sheet.revision
		if (cells.length && historyOpen.value) loadHistory()
	} catch {
		// A missed poll is retried on the next tick.
	}
}

// Sends what is still waiting and, if anything is unsaved, asks the browser to confirm leaving.
function onBeforeUnload(event: BeforeUnloadEvent) {
	if (!pending.size && !saving) return
	flushNow()
	event.preventDefault()
}

function startPolling() {
	stopPolling()
	pollTimer = window.setInterval(pollOnce, POLL_MS)
}

function stopPolling() {
	window.clearInterval(pollTimer)
	pollTimer = undefined
}

function onSelect(x1: number, y1: number, x2: number, y2: number) {
	historyCell.value = x1 === x2 && y1 === y2 ? {row: y1, col: x1} : null
	if (historyOpen.value) loadHistory()
}

let widthTimer: number | undefined
function saveWidths() {
	if (!canWrite.value || !worksheet || !active.value) return
	window.clearTimeout(widthTimer)
	widthTimer = window.setTimeout(async () => {
		if (!active.value) return
		const all = worksheet.getWidth() as (number | string)[]
		const widths: Record<string, number> = {}
		all.forEach((w, i) => { const n = Number(w); if (n && n !== DEFAULT_WIDTH) widths[i] = Math.round(n) })
		const meta = JSON.stringify({...parseMeta(active.value.meta), widths})
		active.value = await updateSheet({...active.value, meta})
	}, 600)
}

async function addRows() {
	if (!active.value) return
	await flushNow()
	const sheet = await updateSheet({...active.value, rows: active.value.rows + ROWS_STEP})
	await openSheet(sheet)
}

async function addSheet() {
	const title = newTitle.value.trim()
	if (!title) return
	const sheet = await createSheet(props.projectId, title)
	sheets.value.push(sheet)
	newTitle.value = ''
	addingSheet.value = false
	await router.push({name: 'project.sheets', params: {projectId: props.projectId, sheetId: sheet.id}})
}

async function rename() {
	const title = renameTitle.value.trim()
	if (!active.value || !title) return
	const sheet = await updateSheet({...active.value, title})
	active.value = sheet
	sheets.value = sheets.value.map(s => s.id === sheet.id ? sheet : s)
	renaming.value = false
}

async function removeSheet() {
	if (!active.value) return
	const id = active.value.id
	destroyGrid()
	stopPolling()
	pending.clear()
	await deleteSheet(id)
	sheets.value = sheets.value.filter(s => s.id !== id)
	active.value = null
	confirmDelete.value = false
	const next = sheets.value[0]
	await router.replace({name: 'project.sheets', params: {projectId: props.projectId, sheetId: next?.id}})
	if (!next) await openSheet(null)
}

async function loadHistory() {
	if (!active.value) return
	try {
		const result = await getHistory(active.value.id, historyCell.value ?? undefined)
		history.value = result.changes
		historyUsers.value = result.users
	} catch {
		history.value = []
	}
}

function toggleHistory() {
	historyOpen.value = !historyOpen.value
	if (historyOpen.value) loadHistory()
}

function personName(id: number) {
	const u = historyUsers.value[String(id)]
	return u ? (u.name || u.username) : t('ekip.sheets.unknownUser')
}

const statusText = computed(() => ({
	idle: '',
	saving: t('ekip.sheets.saving'),
	saved: t('ekip.sheets.saved'),
	error: t('ekip.sheets.saveError'),
}[status.value]))

function onVisibility() {
	if (document.visibilityState === 'visible') pollOnce()
}
document.addEventListener('visibilitychange', onVisibility)
window.addEventListener('beforeunload', onBeforeUnload)

watch(() => props.projectId, loadSheets, {immediate: true})
watch(() => props.sheetId, async id => {
	if (!id || id === active.value?.id) return
	const sheet = sheets.value.find(s => s.id === id)
	if (sheet) await openSheet(sheet)
})

onBeforeUnmount(() => {
	flushNow()
	stopPolling()
	destroyGrid()
	document.removeEventListener('visibilitychange', onVisibility)
	window.removeEventListener('beforeunload', onBeforeUnload)
})
</script>

<template>
	<ProjectWrapper
		class="project-sheets"
		:project-id="projectId"
		:view-id="0"
		:is-loading-project="project.isPending.value"
	>
		<div class="sheets">
			<div class="sheets__bar">
				<nav
					class="sheets__tabs"
					:aria-label="$t('ekip.sheets.title')"
				>
					<RouterLink
						v-for="s in sheets"
						:key="s.id"
						class="sheets__tab"
						:class="{'is-active': s.id === active?.id}"
						:to="{name: 'project.sheets', params: {projectId, sheetId: s.id}}"
					>
						{{ s.title }}
					</RouterLink>
					<form
						v-if="canWrite && addingSheet"
						class="sheets__inline"
						@submit.prevent="addSheet"
					>
						<input
							v-model="newTitle"
							v-focus
							class="input"
							:placeholder="$t('ekip.sheets.newPlaceholder')"
							maxlength="120"
							@keyup.esc="addingSheet = false"
						>
						<XButton
							variant="primary"
							:disabled="!newTitle.trim()"
							@click="addSheet"
						>
							{{ $t('ekip.sheets.create') }}
						</XButton>
					</form>
					<XButton
						v-else-if="canWrite"
						variant="secondary"
						icon="plus"
						@click="addingSheet = true"
					>
						{{ $t('ekip.sheets.new') }}
					</XButton>
				</nav>
				<div
					v-if="active"
					class="sheets__actions"
				>
					<span
						class="sheets__status"
						:class="`is-${status}`"
						role="status"
					>{{ statusText }}</span>
					<template v-if="canWrite">
						<form
							v-if="renaming"
							class="sheets__inline"
							@submit.prevent="rename"
						>
							<input
								v-model="renameTitle"
								v-focus
								class="input"
								maxlength="120"
								@keyup.esc="renaming = false"
							>
							<XButton
								variant="primary"
								@click="rename"
							>
								{{ $t('misc.save') }}
							</XButton>
						</form>
						<XButton
							v-else
							variant="tertiary"
							icon="pen"
							@click="renaming = true; renameTitle = active.title"
						>
							{{ $t('ekip.sheets.rename') }}
						</XButton>
						<XButton
							variant="tertiary"
							icon="plus"
							@click="addRows"
						>
							{{ $t('ekip.sheets.addRows') }}
						</XButton>
						<XButton
							v-if="!confirmDelete"
							variant="tertiary"
							icon="trash-alt"
							class="sheets__delete"
							@click="confirmDelete = true"
						>
							{{ $t('ekip.sheets.delete') }}
						</XButton>
						<XButton
							v-else
							variant="primary"
							class="sheets__delete is-confirm"
							@click="removeSheet"
						>
							{{ $t('ekip.sheets.deleteConfirm') }}
						</XButton>
					</template>
					<XButton
						:variant="historyOpen ? 'primary' : 'secondary'"
						icon="history"
						@click="toggleHistory"
					>
						{{ $t('ekip.sheets.history') }}
					</XButton>
				</div>
			</div>

			<p
				v-if="loadError"
				class="sheets__empty"
			>
				{{ loadError }}
			</p>
			<div
				v-else-if="!loading && !active"
				class="sheets__empty"
			>
				<p>{{ canWrite ? $t('ekip.sheets.emptyCanWrite') : $t('ekip.sheets.empty') }}</p>
			</div>

			<div
				v-show="active"
				class="sheets__body"
				:class="{'has-history': historyOpen}"
			>
				<div
					ref="gridEl"
					class="sheets__grid"
				/>
				<aside
					v-if="historyOpen"
					class="sheets__history"
				>
					<h3>
						{{ historyCell ? $t('ekip.sheets.historyCell', {cell: cellName(historyCell.row, historyCell.col)}) : $t('ekip.sheets.historyAll') }}
					</h3>
					<p
						v-if="!history.length"
						class="sheets__history-empty"
					>
						{{ $t('ekip.sheets.historyEmpty') }}
					</p>
					<ol>
						<li
							v-for="c in history"
							:key="c.id"
						>
							<div class="sheets__history-head">
								<b>{{ personName(c.user_id) }}</b>
								<span class="sheets__cellname">{{ cellName(c.row, c.col) }}</span>
								<time :title="c.created">{{ formatDateSince(c.created) }}</time>
							</div>
							<div class="sheets__history-change">
								<del v-if="c.old_value">{{ c.old_value }}</del>
								<span
									v-else
									class="is-blank"
								>{{ $t('ekip.sheets.blank') }}</span>
								<span aria-hidden="true">→</span>
								<ins v-if="c.new_value">{{ c.new_value }}</ins>
								<span
									v-else
									class="is-blank"
								>{{ $t('ekip.sheets.cleared') }}</span>
							</div>
						</li>
					</ol>
				</aside>
			</div>
		</div>
	</ProjectWrapper>
</template>

<style lang="scss" scoped>
.sheets { display: flex; flex-direction: column; gap: 12px; }
.sheets__bar { display: flex; flex-wrap: wrap; align-items: center; justify-content: space-between; gap: 10px; }
.sheets__tabs, .sheets__actions { display: flex; flex-wrap: wrap; align-items: center; gap: 6px; }
.sheets__tab {
	padding: 7px 14px; border-radius: 999px; font-weight: 600; font-size: .88rem;
	color: var(--grey-700); background: rgba(15, 23, 42, .06); border: 1px solid transparent;
	&:hover { background: rgba(15, 23, 42, .1); }
	&.is-active { background: #fff; color: var(--primary); border-color: rgba(15, 23, 42, .14); box-shadow: 0 1px 2px rgba(15, 23, 42, .1); }
}
.sheets__inline { display: flex; gap: 6px; align-items: center; .input { inline-size: 200px; } }
.sheets__status { font-size: .8rem; font-weight: 600; color: var(--grey-500); min-inline-size: 90px; text-align: end;
	&.is-saved { color: var(--success); }
	&.is-error { color: var(--danger); }
}
.sheets__delete.is-confirm { background: var(--danger) !important; border-color: var(--danger) !important; }
.sheets__empty { padding: 40px 16px; text-align: center; color: var(--grey-600);
	background: rgba(255, 255, 255, .7); border: 1px dashed rgba(15, 23, 42, .18); border-radius: 14px; }
.sheets__body { display: grid; grid-template-columns: minmax(0, 1fr); gap: 12px;
	&.has-history { grid-template-columns: minmax(0, 1fr) 300px; }
}
.sheets__grid { min-inline-size: 0; background: #fff; border-radius: 12px; border: 1px solid rgba(15, 23, 42, .12); overflow: hidden; }
// Sheets are switched with our own tabs above; the library's single "Sheet1" tab strip only takes space.
.sheets__grid :deep(.jtabs-headers-container) { display: none; }
.sheets__history {
	background: rgba(255, 255, 255, .9); border: 1px solid rgba(15, 23, 42, .12); border-radius: 14px; padding: 12px 14px;
	max-block-size: calc(100vh - 290px); overflow: auto;
	h3 { font-size: .9rem; font-weight: 700; margin: 0 0 8px; padding-block-end: 8px; border-block-end: 1px solid rgba(15, 23, 42, .1); }
	ol { list-style: none; margin: 0; padding: 0; display: flex; flex-direction: column; }
	li { padding-block: 8px; border-block-end: 1px solid rgba(15, 23, 42, .07); font-size: .84rem; }
}
.sheets__history-empty { font-size: .84rem; color: var(--grey-500); }
.sheets__history-head { display: flex; align-items: baseline; gap: 6px; time { margin-inline-start: auto; color: var(--grey-500); font-size: .76rem; } }
.sheets__cellname { font-family: ui-monospace, monospace; font-size: .74rem; padding: 1px 6px; border-radius: 6px; background: rgba(61, 90, 254, .1); color: #2338B8; }
.sheets__history-change { margin-block-start: 3px; display: flex; flex-wrap: wrap; gap: 6px; align-items: baseline; word-break: break-word;
	del { color: #B91C1C; text-decoration: line-through; }
	ins { color: #047857; text-decoration: none; font-weight: 600; }
	.is-blank { color: var(--grey-500); font-style: italic; }
}
@media screen and (max-width: 900px) {
	.sheets__body.has-history { grid-template-columns: minmax(0, 1fr); }
	.sheets__history { max-block-size: 360px; }
}
</style>
