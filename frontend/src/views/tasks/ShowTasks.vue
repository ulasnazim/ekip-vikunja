<template>
	<div
		v-cy="'showTasks'"
		class="is-max-width-desktop has-text-start"
	>
		<h2 class="mbe-2 title">
			{{ pageTitle }}
		</h2>
		<Message
			v-if="filteredLabels.length > 0"
			class="label-filter-info mbe-2"
		>
			<i18n-t
				keypath="task.show.filterByLabel"
				tag="span"
				class="filter-label-text"
			>
				<template #label>
					<XLabel
						v-for="label in filteredLabels"
						:key="label.id"
						:label="label"
					/>
				</template>
			</i18n-t>
			<BaseButton
				v-tooltip="$t('task.show.clearLabelFilter')"
				class="clear-filter-button"
				:aria-label="$t('task.show.clearLabelFilter')"
				@click="clearLabelFilter"
			>
				<Icon icon="times" />
			</BaseButton>
		</Message>
		<Message
			v-if="savedFilterIgnored"
			class="mbe-2"
		>
			{{ $t('task.show.savedFilterIgnored') }}
		</Message>
		<p
			v-if="!showAll"
			class="show-tasks-options"
		>
			<DatepickerWithRange
				:model-value="{dateFrom: dateFrom ?? null, dateTo: dateTo ?? null}"
				@update:modelValue="setDate"
			>
				<template #trigger="{toggle}">
					<XButton
						variant="primary"
						:shadow="false"
						class="mbe-2"
						@click.prevent.stop="toggle()"
					>
						{{ $t('task.show.select') }}
					</XButton>
				</template>
			</DatepickerWithRange>
			<FancyCheckbox
				:model-value="showNulls"
				class="mie-2"
				@update:modelValue="setShowNulls"
			>
				{{ $t('task.show.noDates') }}
			</FancyCheckbox>
			<FancyCheckbox
				:model-value="showOverdue"
				@update:modelValue="setShowOverdue"
			>
				{{ $t('task.show.overdue') }}
			</FancyCheckbox>
		</p>
		<template v-if="!loading && (!tasks || tasks.length === 0) && showNothingToDo">
			<h3 class="has-text-centered mbs-6">
				{{ $t('task.show.noTasks') }}
			</h3>
			<LlamaCool class="llama-cool" />
		</template>

		<div
			v-if="personFilter && people.length"
			class="ekip-person-filter"
			role="group"
			:aria-label="$t('ekip.tasks.person')"
		>
			<button
				type="button"
				:class="{'is-on': person === ''}"
				@click="person = ''"
			>
				{{ $t('ekip.tasks.everyone') }}
			</button>
			<button
				v-for="p in people"
				:key="p.username"
				type="button"
				:class="{'is-on': person === p.username}"
				@click="person = p.username"
			>
				{{ p.name }}
			</button>
			<button
				type="button"
				:class="{'is-on': person === '-'}"
				@click="person = '-'"
			>
				{{ $t('ekip.tasks.unassigned') }}
			</button>
		</div>
		<template v-if="hasTasks && groupByProject">
			<p
				v-if="!visibleTasks.length"
				class="ekip-empty"
			>
				{{ $t('ekip.tasks.noneForPerson') }}
			</p>
			<section
				v-for="group in groups"
				:key="group.projectId"
				class="ekip-task-group"
			>
				<h3 class="ekip-task-group__title">
					<span
						class="ekip-task-group__dot"
						:style="{background: group.color ? `#${group.color.replace('#', '')}` : 'var(--grey-400)'}"
					/>
					<RouterLink :to="{name: 'project.index', params: {projectId: group.projectId}}">
						{{ group.title }}
					</RouterLink>
					<span class="ekip-task-group__count">{{ group.tasks.length }}</span>
				</h3>
				<Card
					:padding="false"
					class="has-overflow"
					:has-content="false"
				>
					<ul class="p-2 tasks">
						<li
							v-for="task in group.tasks"
							:key="task.id"
						>
							<SingleTaskInProject
								:show-project="false"
								:hide-project="true"
								:the-task="task"
								:can-mark-as-done="(projectList.projects[task.project_id]?.max_permission ?? 0) > PERMISSIONS.READ"
								@taskUpdated="updateTasks"
							/>
						</li>
					</ul>
				</Card>
			</section>
		</template>
		<Card
			v-else-if="hasTasks"
			:padding="false"
			class="has-overflow"
			:has-content="false"
			:loading="loading"
		>
			<ul class="p-2 tasks">
				<li
					v-for="task in visibleTasks"
					:key="task.id"
				>
					<SingleTaskInProject
						:show-project="true"
						:the-task="task"
						:can-mark-as-done="(projectList.projects[task.project_id]?.max_permission ?? 0) > PERMISSIONS.READ"
						@taskUpdated="updateTasks"
					/>
				</li>
			</ul>
		</Card>
		<div
			v-else
			:class="{ 'is-loading': showLoading}"
			class="spinner"
		/>
	</div>
</template>

<script setup lang="ts">
import {computed, ref, watch, watchEffect} from 'vue'
import {useRoute, useRouter} from 'vue-router'
import {useI18n} from 'vue-i18n'

import {formatDate} from '@/helpers/time/formatDate'
import {setTitle} from '@/helpers/setTitle'

import BaseButton from '@/components/base/BaseButton.vue'
import Icon from '@/components/misc/Icon'
import Message from '@/components/misc/Message.vue'
import FancyCheckbox from '@/components/input/FancyCheckbox.vue'
import SingleTaskInProject from '@/components/tasks/partials/SingleTaskInProject.vue'
import DatepickerWithRange from '@/components/date/DatepickerWithRange.vue'
import XLabel from '@/components/tasks/partials/Label.vue'
import {DATE_RANGES} from '@/components/date/dateRanges'
import LlamaCool from '@/assets/llama-cool.svg?component'
import {useAuthStore} from '@/stores/auth'
import {useProjects} from '@/composables/useProjects'
import {useLabels} from '@/composables/useLabels'
import type {TaskFilterParams} from '@/client/queries/tasks'
import {useTasks} from '@/composables/useTasks'
import {useDelayedLoading} from '@/composables/useDelayedLoading'
import type {TaskScope} from '@/client/queries/tasks'
import {PERMISSIONS} from '@/constants/permissions'

const props = withDefaults(defineProps<{
	dateFrom?: Date | string,
	dateTo?: Date | string,
	showNulls?: boolean,
	showOverdue?: boolean,
	labelIds?: string[],
	/** Ekip: only the signed-in user's tasks (the home page). */
	assignedToMe?: boolean,
	/** Ekip: tasks under one heading per project. */
	groupByProject?: boolean,
	/** Ekip: a person filter above the list (the Görevler page). */
	personFilter?: boolean,
	title?: string,
}>(), {
	assignedToMe: false,
	groupByProject: false,
	personFilter: false,
	title: undefined,
	showNulls: false,
	showOverdue: false,
	dateFrom: undefined,
	dateTo: undefined,
	labelIds: undefined,
})

const emit = defineEmits<{
	'tasksLoaded': [loaded: true],
	'clearLabelFilter': [],
}>()

const authStore = useAuthStore()
const projectList = useProjects()
const {getLabelById} = useLabels()

const route = useRoute()
const router = useRouter()
const {t} = useI18n({useScope: 'global'})

const taskScope = ref<TaskScope | null>(null)
const taskQuery = useTasks(
	() => taskScope.value ?? {},
	{enabled: () => authStore.authenticated && taskScope.value !== null},
)
const tasks = taskQuery.tasks
const showNothingToDo = ref<boolean>(false)


setTimeout(() => showNothingToDo.value = true, 100)

const showAll = computed(() => typeof props.dateFrom === 'undefined' || typeof props.dateTo === 'undefined')

const filteredLabels = computed(() => {
	if (!props.labelIds || props.labelIds.length === 0) {
		return []
	}
	return props.labelIds
		.map(id => getLabelById(Number(id)))
		.filter(label => label !== null && label !== undefined)
})

const savedFilterIgnored = computed(() => {
	return filteredLabels.value.length > 0
		&& filterIdUsedOnOverview.value
		&& typeof projectList.projects[filterIdUsedOnOverview.value] !== 'undefined'
})

const pageTitle = computed(() => {
	if (props.title) return props.title
	// We need to define "key" because it is the first parameter in the array and we need the second
	const predefinedRange = Object.entries(DATE_RANGES)
		.find(([, value]) => props.dateFrom === value[0] && props.dateTo === value[1])
		?.[0]
	if (typeof predefinedRange !== 'undefined') {
		return t(`input.datepickerRange.ranges.${predefinedRange}`)
	}

	return showAll.value
		? t('task.show.titleCurrent')
		: t('task.show.fromuntil', {
			from: formatDate(props.dateFrom, 'LL'),
			until: formatDate(props.dateTo, 'LL'),
		})
})
// Ekip: the person filter works on the loaded tasks; '' is everyone, '-' is tasks nobody has yet.
const person = ref('')
const people = computed(() => {
	const seen = new Map<string, string>()
	for (const task of tasks.value ?? []) {
		for (const a of task.assignees ?? []) {
			if (a.username) seen.set(a.username, a.name || a.username)
		}
	}
	return [...seen.entries()].map(([username, name]) => ({username, name})).sort((a, b) => a.name.localeCompare(b.name, 'tr'))
})
const visibleTasks = computed(() => {
	const all = tasks.value ?? []
	if (!props.personFilter || person.value === '') return all
	if (person.value === '-') return all.filter(task => !(task.assignees ?? []).length)
	return all.filter(task => (task.assignees ?? []).some(a => a.username === person.value))
})
function projectPath(projectId: number): string {
	const titles: string[] = []
	let current: (typeof projectList.projects)[number] | undefined = projectList.projects[projectId]
	for (let depth = 0; current && depth < 10; depth++) {
		titles.unshift(current.title)
		current = current.parent_project_id ? projectList.projects[current.parent_project_id] : undefined
	}
	return titles.join(' › ')
}
const groups = computed(() => {
	const byProject = new Map<number, typeof visibleTasks.value>()
	for (const task of visibleTasks.value) {
		const list = byProject.get(task.project_id) ?? []
		list.push(task)
		byProject.set(task.project_id, list)
	}
	return [...byProject.entries()]
		.map(([projectId, list]) => ({
			projectId,
			title: projectPath(projectId),
			color: projectList.projects[projectId]?.hex_color ?? '',
			tasks: list,
		}))
		.sort((a, b) => a.title.localeCompare(b.title, 'tr'))
})
const hasTasks = computed(() => visibleTasks.value.length > 0 || (props.personFilter && (tasks.value?.length ?? 0) > 0))
const userAuthenticated = computed(() => authStore.authenticated)
const loading = taskQuery.isFetching
const showLoading = useDelayedLoading(loading)
const filterIdUsedOnOverview = computed(() => authStore.settings?.frontend_settings?.filter_id_used_on_overview)

interface dateStrings {
	dateFrom: Date | string | null,
	dateTo: Date | string | null,
}

function setDate(dates: dateStrings) {
	const from = dates.dateFrom ?? props.dateFrom
	const to = dates.dateTo ?? props.dateTo
	router.push({
		name: route.name as string,
		query: {
			from: from instanceof Date ? from.toISOString() : from,
			to: to instanceof Date ? to.toISOString() : to,
			showOverdue: props.showOverdue ? 'true' : 'false',
			showNulls: props.showNulls ? 'true' : 'false',
		},
	})
}

function setShowOverdue(show: boolean) {
	router.push({
		name: route.name as string,
		query: {
			...route.query,
			showOverdue: show ? 'true' : 'false',
		},
	})
}

function setShowNulls(show: boolean) {
	router.push({
		name: route.name as string,
		query: {
			...route.query,
			showNulls: show ? 'true' : 'false',
		},
	})
}

function clearLabelFilter() {
	emit('clearLabelFilter')
}

async function loadPendingTasks(from: Date|string|undefined, to: Date|string|undefined, filterId: number | null | undefined) {
	// FIXME: HACK! This should never happen.
	// Since this route is authentication only, users would get an error message if they access the page unauthenticated.
	// Since this component is mounted as the home page before unauthenticated users get redirected
	// to the login page, they will almost always see the error message.
	if (!userAuthenticated.value) {
		return
	}

	const params: TaskFilterParams = {
		sort_by: ['due_date', 'id'],
		order_by: ['asc', 'desc'],
		filter: props.assignedToMe && authStore.info?.username
			? `done = false && assignees in '${authStore.info.username}'`
			: 'done = false',
		filter_include_nulls: props.showNulls,
		q: '',
		expand: ['comment_count', 'is_unread'],
	}

	if (!showAll.value) {

		params.filter += ` && due_date < '${to instanceof Date ? to.toISOString() : to}'`

		// NOTE: Ideally we could also show tasks with a start or end date in the specified range, but the api
		//       is not capable (yet) of combining multiple filters with 'and' and 'or'.

		if (!props.showOverdue) {
			params.filter += ` && due_date > '${from instanceof Date ? from.toISOString() : from}'`
		}
	}

	// Add label filtering
	if (props.labelIds && props.labelIds.length > 0) {
		const labelFilter = `labels in ${props.labelIds.join(', ')}`
		params.filter += params.filter ? ` && ${labelFilter}` : labelFilter
	}

	let projectId = null
	if (showAll.value && filterId && typeof projectList.projects[filterId] !== 'undefined'
		&& (!props.labelIds || props.labelIds.length === 0)) {
		projectId = filterId
	}

	taskScope.value = {project: projectId, params: {...params, filter_timezone: authStore.settings.timezone}}
}

watch(taskQuery.data, data => { if (data) emit('tasksLoaded', true) })

function updateTasks() { return taskQuery.refetch() }

// Keep sidebar setting changes from reloading tasks.
watch(
	[
		() => props.dateFrom,
		() => props.dateTo,
		filterIdUsedOnOverview,
		() => props.showOverdue,
		() => props.showNulls,
		() => props.labelIds,
	],
	([from, to, filterId]) => loadPendingTasks(from, to, filterId),
	{immediate: true},
)
watchEffect(() => setTitle(pageTitle.value))
</script>

<style lang="scss" scoped>
.ekip-person-filter { display: flex; flex-wrap: wrap; gap: 6px; margin-block-end: 1rem;
	button { border: 1px solid rgba(15, 23, 42, .14); background: #fff; border-radius: 999px; padding: 6px 14px; font-weight: 600;
		font-size: .85rem; color: #374151; cursor: pointer; }
	button:hover { background: #f8fafc; }
	button.is-on { background: #1e3a8a; border-color: #1e3a8a; color: #fff; }
}
.ekip-task-group { margin-block-end: 1.25rem; }
.ekip-task-group__title { display: flex; align-items: center; gap: 8px; font-size: 1rem; font-weight: 700; margin: 0 0 .5rem;
	a { color: #111827; } }
.ekip-task-group__dot { inline-size: 10px; block-size: 10px; border-radius: 50%; }
.ekip-task-group__count { font-size: .75rem; font-weight: 700; color: #4b5563; background: rgba(15, 23, 42, .07); border-radius: 999px; padding: 1px 8px; }
.ekip-empty { color: var(--grey-500); margin: 1rem 0; }

.tasks {
	list-style: none;
	margin: 0;
}

.show-tasks-options {
	display: flex;
	flex-direction: column;
}

.llama-cool {
	margin: 3rem auto 0;
	display: block;
}

.label-filter-info {
	margin-block-end: 1rem;
	
	.clear-filter-button {
		margin-inline-start: auto;
		padding: 0.25rem 0.5rem;
		
		&:hover {
			color: var(--danger);
		}
	}

	:deep(.message.info) {
		inline-size: 100%;
		display: flex;
		align-items: center;
		justify-content: center;
		gap: 0.5rem;
	}
}
</style>
