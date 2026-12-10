<template>
	<!-- Ekip: everyone's open tasks, by project, with a person filter. -->
	<div class="content-widescreen">
		<ShowTasks
			:group-by-project="true"
			:person-filter="true"
			:title="$t('ekip.tasks.all')"
		/>
	</div>
</template>

<script setup lang="ts">
import ShowTasks from '@/views/tasks/ShowTasks.vue'
</script>
