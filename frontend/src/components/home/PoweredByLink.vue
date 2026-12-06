<template>
	<BaseButton
		class="menu-bottom-link"
		:href="computedUrl"
		target="_blank"
	>
		{{ $t('misc.poweredBy') }}
	</BaseButton>
</template>

<script setup lang="ts">
import {computed} from 'vue'
import BaseButton from '@/components/base/BaseButton.vue'

defineProps<{
	utmMedium: string;
}>()

// This instance runs a modified Vikunja; AGPL asks that its users can get the source, so the link points there.
const SOURCE_URL = 'https://github.com/ulasnazim/ekip-vikunja'
const computedUrl = computed(() => SOURCE_URL)
</script>

<style lang="scss">
.menu-bottom-link {
	color: var(--grey-300);
	text-align: center;
	display: block;
	padding-block-start: 1rem;
	padding-block-end: 1rem;
	font-size: .8rem;
}
</style>
