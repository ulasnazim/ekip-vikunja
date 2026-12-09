<template>
	<div
		v-cy="'projects-list'"
		class="content loader-container"
		:class="{'is-loading': loading}"
	>
		<header class="project-header">
			<FancyCheckbox
				v-model="showArchived"
				v-cy="'show-archived-check'"
			>
				{{ $t('project.showArchived') }}
			</FancyCheckbox>

			<div class="action-buttons">
				<XButton
					:to="{name: 'filters.create'}"
					icon="filter"
				>
					{{ $t('filters.create.title') }}
				</XButton>
				<XButton
					v-cy="'new-project'"
					:to="{name: 'project.create'}"
					icon="plus"
				>
					{{ $t('project.create.header') }}
				</XButton>
			</div>
		</header>

		<!-- Ekip: a project with sub-projects is shown as a family, its sub-projects grouped and indented under it. -->
		<template
			v-for="block in blocks"
			:key="block.key"
		>
			<ProjectCardGrid
				v-if="block.kind === 'single'"
				class="project-block"
				:projects="block.projects"
				:show-archived="showArchived"
			/>
			<section
				v-else
				class="project-family"
				:style="{'--family-color': block.parent.hex_color ? `#${block.parent.hex_color.replace('#', '')}` : 'var(--primary)'}"
			>
				<ProjectCardGrid
					:projects="[block.parent]"
					:show-archived="showArchived"
				/>
				<div class="project-family__children">
					<p class="project-family__label">
						{{ $t('ekip.projects.subProjectsOf', {name: block.parent.title}) }}
					</p>
					<ProjectCardGrid
						class="is-sub"
						:projects="block.projects"
						:show-archived="showArchived"
					/>
				</div>
			</section>
		</template>
	</div>
</template>

<script setup lang="ts">
import {computed} from 'vue'
import {useI18n} from 'vue-i18n'

import FancyCheckbox from '@/components/input/FancyCheckbox.vue'
import ProjectCardGrid from '@/components/project/partials/ProjectCardGrid.vue'

import {useTitle} from '@/composables/useTitle'
import {useStorage} from '@vueuse/core'

import {useProjects} from '@/composables/useProjects'
import {useDelayedLoading} from '@/composables/useDelayedLoading'

const {t} = useI18n()
const projectList = useProjects()

useTitle(() => t('project.title'))
const showArchived = useStorage('showArchived', false)

const loading = useDelayedLoading(() => projectList.isLoading)
const projects = computed(() => {
	return showArchived.value
		? projectList.projectsArray
		: projectList.projectsArray.filter(({is_archived}) => !is_archived)
})

type Project = (typeof projects.value)[number]
type Block = {kind: 'single', key: string, projects: Project[]} | {kind: 'family', key: string, parent: Project, projects: Project[]}

// Top-level projects in their order; one with sub-projects starts a family block with all its descendants,
// consecutive projects without sub-projects share one grid.
const blocks = computed<Block[]>(() => {
	const all = projects.value
	const ids = new Set(all.map(p => p.id))
	const childrenOf = (id: number) => all.filter(p => p.parent_project_id === id)
	const descendants = (id: number): Project[] => childrenOf(id).flatMap(c => [c, ...descendants(c.id)])
	const result: Block[] = []
	for (const project of all.filter(p => !p.parent_project_id || !ids.has(p.parent_project_id))) {
		const family = descendants(project.id)
		if (family.length) {
			result.push({kind: 'family', key: `family-${project.id}`, parent: project, projects: family})
			continue
		}
		const last = result[result.length - 1]
		if (last?.kind === 'single') last.projects.push(project)
		else result.push({kind: 'single', key: `single-${project.id}`, projects: [project]})
	}
	return result
})
</script>

<style lang="scss" scoped>
.project-block, .project-family { margin-block-end: 1.5rem; }
.project-family {
	padding: 1rem;
	border-radius: 18px;
	background: color-mix(in srgb, var(--family-color) 6%, transparent);
	border: 1px solid color-mix(in srgb, var(--family-color) 22%, transparent);
}
.project-family__children {
	margin-block-start: .75rem;
	margin-inline-start: 1.25rem;
	padding-inline-start: 1.25rem;
	border-inline-start: 3px solid color-mix(in srgb, var(--family-color) 45%, transparent);
}
.project-family__label {
	margin: 0 0 .6rem;
	font-size: .78rem;
	font-weight: 700;
	letter-spacing: .04em;
	text-transform: uppercase;
	color: var(--grey-600);
}
.is-sub { --project-grid-item-height: 110px; }
.is-sub :deep(.project-title) { font-size: 1rem; }

.project-header {
	display: flex;
	justify-content: space-between;
	align-items: center;
	gap: 1rem;
	margin-block-end: 1rem;

	@media screen and (max-width: $tablet) {
		flex-direction: column;
	}
}

.action-buttons {
	display: flex;
	justify-content: space-between;
	gap: 1rem;

	@media screen and (max-width: $tablet) {
		inline-size: 100%;
		flex-direction: column;
		align-items: stretch;
	}
}

.project:not(:first-child) {
	margin-block-start: 1rem;
}

.project-title {
	display: flex;
	align-items: center;
}

.is-archived {
	font-size: 0.75rem;
	border: 1px solid var(--grey-500);
	color: $grey !important;
	padding: 2px 4px;
	border-radius: 3px;
	font-family: $vikunja-font;
	background: var(--white-translucent);
	margin-inline-start: .5rem;
}
</style>
