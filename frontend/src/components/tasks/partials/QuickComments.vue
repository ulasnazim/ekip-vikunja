<template>
	<!-- Ekip: read the latest comments of a task and write one without opening the task page. -->
	<div
		class="quick-comments"
		@click.stop
	>
		<p
			v-if="query.isPending.value"
			class="quick-comments__empty"
		>
			{{ $t('ekip.quickComments.loading') }}
		</p>
		<p
			v-else-if="!latest.length"
			class="quick-comments__empty"
		>
			{{ $t('ekip.quickComments.none') }}
		</p>
		<ul
			v-else
			class="quick-comments__list"
		>
			<li
				v-for="c in latest"
				:key="c.id"
			>
				<strong>{{ c.author?.name || c.author?.username }}</strong>
				<span class="quick-comments__when">{{ formatDateSince(c.created) }}</span>
				<span class="quick-comments__text">{{ plainText(c.comment) }}</span>
			</li>
		</ul>
		<form
			class="quick-comments__form"
			@submit.prevent="send"
		>
			<input
				ref="field"
				v-model="draft"
				class="input"
				:placeholder="$t('ekip.quickComments.placeholder')"
				:disabled="sending"
				maxlength="5000"
				@keydown.esc="emit('close')"
			>
			<XButton
				:loading="sending"
				:disabled="!draft.trim()"
				@click="send"
			>
				{{ $t('ekip.quickComments.send') }}
			</XButton>
		</form>
	</div>
</template>

<script setup lang="ts">
import {computed, onMounted, ref} from 'vue'
import {useQuery} from '@tanstack/vue-query'

import {commentsQuery, useCreateCommentMutation} from '@/client/queries/comments'
import {formatDateSince} from '@/helpers/time/formatDate'

const props = defineProps<{taskId: number}>()
const emit = defineEmits<{close: []}>()

const LATEST = 3

const query = useQuery(computed(() => commentsQuery(props.taskId, 'desc', 1)))
const latest = computed(() => [...(query.data.value?.items ?? [])].slice(0, LATEST).reverse())
const create = useCreateCommentMutation()

const draft = ref('')
const sending = ref(false)
const field = ref<HTMLInputElement>()
onMounted(() => field.value?.focus())

// Comments are stored as HTML; the box shows them as plain text, so nothing in a comment becomes markup here.
function plainText(html: string): string {
	const doc = new DOMParser().parseFromString(html, 'text/html')
	return (doc.body.textContent ?? '').trim()
}

function escapeHtml(text: string): string {
	return text.replace(/&/g, '&amp;').replace(/</g, '&lt;').replace(/>/g, '&gt;').replace(/"/g, '&quot;')
}

async function send() {
	const text = draft.value.trim()
	if (!text || sending.value) return
	sending.value = true
	try {
		await create.mutateAsync({taskId: props.taskId, comment: `<p>${escapeHtml(text)}</p>`})
		draft.value = ''
		await query.refetch()
	} finally {
		sending.value = false
	}
}
</script>

<style lang="scss" scoped>
.quick-comments {
	margin: 0 .5rem .6rem 2.6rem;
	padding: .6rem .75rem;
	border-radius: 10px;
	background: rgba(15, 23, 42, .035);
	border: 1px solid rgba(15, 23, 42, .08);
	cursor: default;
}
.quick-comments__list { list-style: none; margin: 0 0 .5rem; display: flex; flex-direction: column; gap: .35rem; font-size: .88rem; }
.quick-comments__when { color: var(--grey-500); font-size: .78rem; margin-inline: .4rem; }
.quick-comments__text { color: var(--grey-800); white-space: pre-wrap; overflow-wrap: anywhere; }
.quick-comments__empty { margin: 0 0 .5rem; font-size: .85rem; color: var(--grey-500); }
.quick-comments__form { display: flex; gap: .5rem; align-items: center;
	.input { block-size: 36px; font-size: .9rem; } }
</style>
