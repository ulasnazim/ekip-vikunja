<template>
	<div
		ref="taskAdd"
		class="task-add"
	>
		<div class="add-task__field field">
			<p class="control task-input-wrapper">
				<label
					class="is-sr-only"
					:for="textareaId"
				>
					{{ $t('project.list.addPlaceholder') }}
				</label>
				<span class="icon is-small task-icon">
					<Icon icon="tasks" />
				</span>
				<textarea
					:id="textareaId"
					ref="newTaskInput"
					v-model="newTaskTitle"
					v-focus="autofocus"
					class="add-task-textarea input"
					:class="{'textarea-empty': newTaskTitle === ''}"
					:placeholder="$t('project.list.addPlaceholder')"
					rows="1"
					@keydown="resetEmptyTitleError"
					@keydown.enter="handleEnter"
					@keydown.esc="blurTaskInput"
				/>
				<QuickAddMagic
					:highlight-hint-icon="taskAddHovered"
				/>
			</p>
			<p class="control">
				<XButton
					class="add-task-button"
					:disabled="newTaskTitle === '' || showLoading || undefined"
					icon="plus"
					:loading="loading"
					:aria-label="$t('project.list.add')"
					@click="addTask()"
				>
					<span class="button-text">
						{{ $t('project.list.add') }}
					</span>
				</XButton>
			</p>
		</div>
		<!-- Ekip: pick assignees, priority and due date for the task being added. -->
		<div class="add-task__extras">
			<label
				v-if="routeProjectId <= 0"
				class="add-task__chip"
				:class="{'is-set': chosenProjectId > 0}"
			>
				<Icon icon="layer-group" />
				<select
					v-model.number="chosenProjectId"
					:aria-label="$t('ekip.addTask.project')"
					@change="extraAssignees = []; peopleOpen = false"
				>
					<option :value="0">{{ $t('ekip.addTask.project') }}</option>
					<option
						v-for="option in projectOptions"
						:key="option.id"
						:value="option.id"
					>
						{{ option.label }}
					</option>
				</select>
			</label>
			<div
				v-if="currentProjectId > 0"
				class="add-task__picker"
			>
				<button
					type="button"
					class="add-task__chip"
					:class="{'is-set': extraAssignees.length}"
					:aria-expanded="peopleOpen"
					@click="togglePeople"
				>
					<Icon icon="users" />
					{{ extraAssignees.length ? extraAssignees.map(displayName).join(', ') : $t('ekip.addTask.people') }}
				</button>
				<div
					v-if="peopleOpen"
					class="add-task__menu"
				>
					<p
						v-if="!projectPeople.length"
						class="add-task__menu-empty"
					>
						{{ $t('ekip.addTask.noPeople') }}
					</p>
					<label
						v-for="person in projectPeople"
						:key="person.id"
						class="add-task__person"
					>
						<input
							type="checkbox"
							:checked="extraAssignees.some(a => a.id === person.id)"
							@change="toggleAssignee(person)"
						>
						{{ displayName(person) }}
					</label>
				</div>
			</div>
			<label
				class="add-task__chip"
				:class="{'is-set': extraPriority > 0}"
			>
				<Icon icon="exclamation" />
				<select
					v-model.number="extraPriority"
					:aria-label="$t('ekip.addTask.priority')"
				>
					<option :value="0">{{ $t('ekip.addTask.priority') }}</option>
					<option
						v-for="p in PRIORITY_CHOICES"
						:key="p.value"
						:value="p.value"
					>
						{{ $t(`task.priority.${p.key}`) }}
					</option>
				</select>
			</label>
			<label
				class="add-task__chip"
				:class="{'is-set': extraDueDate !== ''}"
			>
				<Icon icon="calendar" />
				<span v-if="extraDueDate === ''">{{ $t('ekip.addTask.due') }}</span>
				<input
					v-model="extraDueDate"
					type="date"
					:aria-label="$t('ekip.addTask.due')"
					:class="{'is-empty': extraDueDate === ''}"
				>
			</label>
			<button
				v-if="hasExtras"
				type="button"
				class="add-task__clear"
				@click="clearExtras"
			>
				{{ $t('ekip.addTask.clear') }}
			</button>
		</div>
		<Expandable :open="errorMessage !== ''">
			<p
				v-if="errorMessage !== ''"
				class="pbs-3 mbs-0 help is-danger"
			>
				{{ errorMessage }}
			</p>
		</Expandable>
	</div>
</template>

<script setup lang="ts">
import {assertClientRequestContext, captureClientRequestContext} from '@/client/requestContext'
import {useCreateTaskRelationMutation} from '@/client/queries/taskMutations'
import {computed, ref} from 'vue'
import {useI18n} from 'vue-i18n'
import {useElementHover} from '@vueuse/core'
import {useRouter} from 'vue-router'

import {RELATION_KIND} from '@/types/IRelationKind'
import type {Task as ITask} from '@/client/generated'

import Expandable from '@/components/base/Expandable.vue'
import QuickAddMagic from '@/components/tasks/partials/QuickAddMagic.vue'
import {parseSubtasksViaIndention, type TaskWithParent} from '@/helpers/parseSubtasksViaIndention'
import {getLabelsFromPrefix} from '@/modules/quickAddMagic'
import {runWrites} from '@/helpers/runWrites'
import {error} from '@/message'

import {useAuthStore} from '@/stores/auth'
import {useConfigStore} from '@/stores/config'
import {reportSkippedLabels, useQuickAddTask, type QuickAddExtras} from '@/composables/useQuickAddTask'
import {searchProjectUsers} from '@/client/queries/userSearch'
import type {User} from '@/client/generated'
import {PRIORITIES} from '@/constants/priorities'
import {useProjects} from '@/composables/useProjects'

import {useAutoHeightTextarea} from '@/composables/useAutoHeightTextarea'
import {useDelayedLoading} from '@/composables/useDelayedLoading'

const {autofocus = true} = defineProps<{
	autofocus?: boolean,
}>()

const emit = defineEmits<{
	tasksAdded: [tasks: ITask[]],
}>()

const textareaId = computed(() => `task-add-textarea-${Math.random().toString(36).substr(2, 9)}`)

const newTaskTitle = ref('')
const {textarea: newTaskInput} = useAutoHeightTextarea(newTaskTitle)

const {t} = useI18n({useScope: 'global'})
const authStore = useAuthStore()
const configStore = useConfigStore()
const {createNewTasksBulk, findProjectId, ensureLabelsExist, isLoading: loading} = useQuickAddTask()
const showLoading = useDelayedLoading(loading)
const createRelationMutation = useCreateTaskRelationMutation()
const router = useRouter()

// enable only if we don't have a modal
// onStartTyping(() => {
// 	if (newTaskInput.value === null || document.activeElement === newTaskInput.value) {
// 		return
// 	}
// 	newTaskInput.value.focus()
// })

const taskAdd = ref<HTMLElement | null>(null)
const taskAddHovered = useElementHover(taskAdd)

const errorMessage = ref('')

// Ekip: choices from the pickers under the field, applied to the next task(s) added and then cleared.
const PRIORITY_CHOICES = [
	{value: PRIORITIES.LOW, key: 'low'},
	{value: PRIORITIES.MEDIUM, key: 'medium'},
	{value: PRIORITIES.HIGH, key: 'high'},
	{value: PRIORITIES.URGENT, key: 'urgent'},
	{value: PRIORITIES.DO_NOW, key: 'doNow'},
]
const extraAssignees = ref<User[]>([])
const extraPriority = ref(0)
const extraDueDate = ref('')
const peopleOpen = ref(false)
const projectPeople = ref<User[]>([])
const hasExtras = computed(() => extraAssignees.value.length > 0 || extraPriority.value > 0 || extraDueDate.value !== '')
const routeProjectId = computed(() => Number(router.currentRoute.value.params.projectId ?? 0))
// Outside a project (the home page) the project is picked with the Proje button; it stays picked for the next task.
const chosenProjectId = ref(0)
const currentProjectId = computed(() => routeProjectId.value > 0 ? routeProjectId.value : chosenProjectId.value)
const projectList = useProjects()
const projectOptions = computed(() => {
	const all = projectList.projectsArray.filter(p => p.id > 0 && !p.is_archived)
	const byId = new Map(all.map(p => [p.id, p]))
	const path = (p: (typeof all)[number]): string => {
		const parent = p.parent_project_id ? byId.get(p.parent_project_id) : undefined
		return parent ? `${path(parent)} › ${p.title}` : p.title
	}
	return all.map(p => ({id: p.id, label: path(p)})).sort((a, b) => a.label.localeCompare(b.label, 'tr'))
})

const displayName = (user: User) => user.name || user.username || ''

async function togglePeople() {
	peopleOpen.value = !peopleOpen.value
	if (!peopleOpen.value || currentProjectId.value <= 0) return
	try {
		projectPeople.value = await searchProjectUsers(currentProjectId.value, '')
	} catch {
		projectPeople.value = []
	}
}
function toggleAssignee(person: User) {
	extraAssignees.value = extraAssignees.value.some(a => a.id === person.id)
		? extraAssignees.value.filter(a => a.id !== person.id)
		: [...extraAssignees.value, person]
}
function clearExtras() {
	extraAssignees.value = []
	extraPriority.value = 0
	extraDueDate.value = ''
	peopleOpen.value = false
}
function currentExtras(): QuickAddExtras | undefined {
	if (!hasExtras.value) return undefined
	return {
		assignees: extraAssignees.value,
		priority: extraPriority.value || undefined,
		// A date picked without a time means noon that day, which stays on the same date in every time zone nearby.
		due_date: extraDueDate.value ? new Date(`${extraDueDate.value}T12:00:00`).toISOString() : undefined,
	}
}

function resetEmptyTitleError() {
	if (!newTaskTitle.value) {
		errorMessage.value = ''
	}
}

async function addTask() {
	if (newTaskTitle.value === '') {
		errorMessage.value = t('project.create.addTitleRequired')
		return
	}
	errorMessage.value = ''

	if (loading.value) {
		return
	}

	const context = captureClientRequestContext()
	const taskTitleBackup = newTaskTitle.value
	// Keyed by the title the task had before quick add magic parsed it. A Map,
	// because a user-entered `__proto__` would corrupt plain-object lookups.
	const createdTasks = new Map<ITask['title'], ITask>()
	const tasksToCreate = parseSubtasksViaIndention(newTaskTitle.value, authStore.settings.frontend_settings.quick_add_magic_mode)

	// We ensure all labels exist prior to passing them down to the create task method
	// In the store it will only ever see one task at a time so there's no way to reliably 
	// check if a new label was created before (because everything happens async).
	const allLabels = tasksToCreate.map(({title}) => getLabelsFromPrefix(title, authStore.settings.frontend_settings.quick_add_magic_mode) ?? [])
	const requestedLabels = [...new Set(allLabels.flat())]
	const {skipped} = await ensureLabelsExist(requestedLabels, context)
	assertClientRequestContext(context)

	// Skipped labels (e.g. link shares may not create them) don't block task creation; just tell the user.
	reportSkippedLabels(skipped)

	const targetProjectId = currentProjectId.value || authStore.settings.default_project_id

	try {
		newTaskTitle.value = ''

		const entries = await Promise.all(tasksToCreate
			.filter(({title}) => title !== '')
			.map(async ({title, project}) => ({
				title,
				project_id: (project !== null
					? await findProjectId({project, projectId: 0})
					: targetProjectId) || authStore.settings.default_project_id || 0,
			})))

		// Input like a lone bullet passes the empty check but parses to nothing.
		if (entries.length === 0) {
			newTaskTitle.value = taskTitleBackup
			errorMessage.value = t('project.create.addTitleRequired')
			return
		}

		// Separate from createdTasks: duplicate lines create two tasks but collapse
		// into a single map entry.
		const allCreated: ITask[] = []

		assertClientRequestContext(context)
		const bulk = await createNewTasksBulk(entries, currentExtras())
		if (bulk.error === null) clearExtras()
		entries.forEach(({title}, index) => {
			const task = bulk.tasks[index]
			if (task === null) {
				return
			}
			createdTasks.set(title, task)
			allCreated.push(task)
		})

		const allParentTasks = tasksToCreate.filter(t => t.parent !== null).map(t => t.parent)
		const createRelation = async (t: TaskWithParent) => {
			const createdTask = createdTasks.get(t.title)
			if (typeof createdTask === 'undefined') {
				return
			}

			const isParent = allParentTasks.includes(t.title)
			if (t.parent === null && !isParent) {
				return
			}

			const createdParentTask = createdTasks.get(t.parent ?? '')
			if (typeof createdTask === 'undefined' || typeof createdParentTask === 'undefined') {
				return
			}

			assertClientRequestContext(context)
			const rel = await createRelationMutation.mutateAsync({
				taskId: createdTask.id!,
				other_task_id: createdParentTask.id,
				relation_kind: RELATION_KIND.PARENTTASK,
			})

			return rel
		}

		try {
			await runWrites(tasksToCreate, createRelation, configStore.concurrent_writes)
		} catch (e) {
			// The tasks themselves exist by now — reporting and moving on beats
			// restoring the input and letting the user duplicate all of them.
			error(e)
		}

		assertClientRequestContext(context)
		if (allCreated.length > 0) {
			emit('tasksAdded', allCreated)
		}

		if (bulk.error !== null) {
			newTaskTitle.value = taskTitleBackup
			error(bulk.error)
		}
	} catch (e) {
		newTaskTitle.value = taskTitleBackup
		if (e instanceof Error && e.message === 'NO_PROJECT') {
			errorMessage.value = t('project.create.addProjectRequired')
			return
		}
		throw e
	}
}

function handleEnter(e: KeyboardEvent) {
	// when pressing shift + enter we want to continue as we normally would. Otherwise, we want to create 
	// the new task(s). The vue event modifier don't allow this, hence this method.
	if (e.shiftKey) {
		return
	}

	if (e.isComposing) {
		return
	}

	e.preventDefault()
	addTask()
}

function focusTaskInput() {
	newTaskInput.value?.focus()
}

function blurTaskInput() {
	newTaskInput.value?.blur()
}

defineExpose({
	focusTaskInput,
})
</script>

<style lang="scss" scoped>
.add-task__extras { display: flex; flex-wrap: wrap; align-items: center; gap: 6px; margin-block-start: 8px; }
.add-task__picker { position: relative; }
.add-task__chip {
	display: inline-flex; align-items: center; gap: 6px; block-size: 30px; padding-inline: 12px; border-radius: 999px;
	border: 1px solid rgba(15, 23, 42, .14); background: #fff; color: #4b5563; font-size: .82rem; font-weight: 600;
	cursor: pointer; max-inline-size: 320px; overflow: hidden; white-space: nowrap; text-overflow: ellipsis;
	&:hover { background: #f8fafc; }
	&.is-set { border-color: rgba(37, 99, 235, .45); background: rgba(37, 99, 235, .08); color: #1d4ed8; }
	select, input { border: 0; background: transparent; color: inherit; font: inherit; cursor: pointer; outline: none; padding: 0; }
	input.is-empty { inline-size: 18px; opacity: 0; position: absolute; }
	position: relative;
}
.add-task__menu {
	position: absolute; z-index: 40; inset-block-start: calc(100% + 6px); inset-inline-start: 0; min-inline-size: 220px;
	max-block-size: 280px; overflow: auto; padding: 6px; background: #fff; border-radius: 12px;
	border: 1px solid rgba(15, 23, 42, .14); box-shadow: 0 12px 30px rgba(15, 23, 42, .16);
}
.add-task__person { display: flex; align-items: center; gap: 8px; padding: 7px 8px; border-radius: 8px; cursor: pointer; font-size: .88rem;
	&:hover { background: #f1f5f9; } }
.add-task__menu-empty { margin: 6px 8px; font-size: .85rem; color: #6b7280; }
.add-task__clear { border: 0; background: none; color: #6b7280; font-size: .8rem; cursor: pointer; text-decoration: underline; }

.task-add,
	// overwrite bulma styles
.task-add .add-task__field {
	margin-block-end: 0;
}

.task-add .add-task__field {
	display: flex;
	justify-content: flex-start;
	gap: .75rem;

	.control {
		flex-shrink: 0;
		margin-block-end: 0;
	}
}

.task-input-wrapper {
	position: relative;
	flex-shrink: 1;
	flex-grow: 1;

	textarea {
		padding-inline: 2.5rem;
	}

	.icon {
		color: var(--grey-300);
	}

	.task-icon, 
	:deep(.quick-add-magic-trigger-btn) {
		position: absolute;
		inset-block-start: .75rem;
	}

	:deep(.quick-add-magic-trigger-btn) {
		inset-inline-end: .75rem;
	}

	.task-icon {
		inset-inline-start: 1rem;
	}
}

.add-task-button {
	block-size: 100% !important;

	@media screen and (max-width: $tablet) {
		.button-text {
			display: none;
		}

		:deep(.icon) {
			margin: 0 !important;
		}
	}
}

.add-task-textarea {
	transition: border-color $transition;
	resize: none;
}

// Adding this class when the textarea has no text prevents the textarea from wrapping the placeholder.
.textarea-empty {
	white-space: nowrap;
	text-overflow: ellipsis;
}

.control .icon {
	transition: all $transition;
	z-index: 4;
}
</style>

<style>
button.show-helper-text {
	inset-inline-end: 0;
}
</style>
