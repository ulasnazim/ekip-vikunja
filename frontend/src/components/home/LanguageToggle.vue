<template>
	<div
		class="lang-toggle"
		role="group"
		aria-label="Dil / Language"
	>
		<button
			v-for="option in OPTIONS"
			:key="option.code"
			type="button"
			class="lang-toggle__button"
			:class="{'is-active': locale === option.code}"
			:aria-pressed="locale === option.code"
			:title="option.name"
			@click="choose(option.code)"
		>
			{{ option.label }}
		</button>
	</div>
</template>

<script setup lang="ts">
// Ekip: one-click switch between the two languages the team uses. The choice is saved to the account,
// exactly as the language field in the settings does, so it follows the person to every device.
import {useI18n} from 'vue-i18n'

import {useAuthStore} from '@/stores/auth'
import {useUpdateSettingsMutation} from '@/client/queries/account'
import {setLanguage, type SupportedLocale} from '@/i18n'

const OPTIONS: {code: SupportedLocale, label: string, name: string}[] = [
	{code: 'tr-TR', label: 'TR', name: 'Türkçe'},
	{code: 'en', label: 'EN', name: 'English'},
]

const {locale} = useI18n({useScope: 'global'})
const authStore = useAuthStore()
const updateSettings = useUpdateSettingsMutation()

async function choose(language: SupportedLocale) {
	if (locale.value === language) return
	await setLanguage(language)
	const session = authStore.session
	if (!session) return
	await updateSettings.mutateAsync({id: session.id, type: session.type, edits: {language}})
}
</script>

<style lang="scss">
.lang-toggle {
	display: inline-flex;
	align-items: center;
	align-self: center;
	gap: 2px;
	margin-inline-end: .5rem;
	padding: 3px;
	border-radius: 10px;
	background: rgba(15, 23, 42, .07);
	min-inline-size: 0 !important;
}

.lang-toggle__button {
	border: 0;
	background: transparent;
	cursor: pointer;
	padding: 4px 9px;
	border-radius: 7px;
	font-size: .74rem;
	font-weight: 700;
	letter-spacing: .04em;
	color: #64748B;

	&.is-active {
		background: #fff;
		color: #2338B8;
		box-shadow: 0 1px 2px rgba(15, 23, 42, .15);
	}
}
</style>
