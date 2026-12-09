<template>
	<!-- Ekip: sign-in pages in the Navilo style, with the Nazım & Co globe. -->
	<div class="no-auth-wrapper">
		<header class="ekip-auth__brand">
			<img
				src="@/assets/ekip/nazim-globe.png"
				alt=""
				class="ekip-auth__globe"
				width="40"
				height="40"
			>
			<span class="ekip-auth__word">Ekip<i>.</i></span>
		</header>
		<div class="noauth-container">
			<section class="ekip-auth__intro">
				<p class="ekip-auth__tag">
					<span class="ekip-auth__dot" />NAZIM &amp; CO · {{ $t('ekip.auth.tag') }}
				</p>
				<h1 class="ekip-auth__headline">
					{{ $t('ekip.auth.line1') }}<br>{{ $t('ekip.auth.line2') }}<br><mark>{{ $t('ekip.auth.line3') }}</mark>
				</h1>
				<p class="ekip-auth__lead">
					{{ $t('ekip.auth.lead') }}
				</p>
				<Message
					v-if="motd !== ''"
					class="ekip-auth__motd"
				>
					{{ motd }}
				</Message>
			</section>
			<main
				id="main-content"
				tabindex="-1"
				class="content"
			>
				<div>
					<h2
						v-if="title"
						class="title"
					>
						{{ title }}
					</h2>
					<slot />
				</div>
				<Legal />
			</main>
		</div>
	</div>
</template>

<script lang="ts" setup>
import { computed } from 'vue'
import { useRoute } from 'vue-router'
import { useI18n } from 'vue-i18n'

import Message from '@/components/misc/Message.vue'
import Legal from '@/components/misc/Legal.vue'

import { useTitle } from '@/composables/useTitle'
import { useConfigStore } from '@/stores/config'

// Ekip: the API address switcher is not offered; the prop stays so callers keep working.
defineProps<{
	showApiConfig?: boolean;
}>()


const configStore = useConfigStore()
const motd = computed(() => configStore.motd)

const route = useRoute()
const { t } = useI18n({ useScope: 'global' })
const title = computed(() =>
	route.meta?.title ? t(route.meta.title as string) : '',
)
useTitle(() => title.value)
</script>

<style lang="scss" scoped>
@import '@/assets/ekip/fonts.css';

.no-auth-wrapper {
	--paper: #eff0ec; --ink: #15161a; --muted: #697079; --line: #e3e4df; --accent: #dd8a1c; --accent-ink: #1b1404;
	min-block-size: 100vh;
	padding: 28px max(20px, env(safe-area-inset-left)) 48px;
	background:
		radial-gradient(900px 520px at 88% 0%, rgba(221, 138, 28, .16), transparent 62%),
		radial-gradient(700px 500px at 0% 100%, rgba(30, 143, 225, .07), transparent 60%),
		var(--paper) !important;
	color: var(--ink);
	font-family: 'Hanken Grotesk', system-ui, sans-serif;
	display: flex;
	flex-direction: column;
	align-items: center;
}

.ekip-auth__brand { inline-size: 100%; max-inline-size: 1120px; display: flex; align-items: center; gap: 12px; margin-block-end: 6vh; }
.ekip-auth__globe { inline-size: 40px; block-size: 40px; border-radius: 50%; box-shadow: 0 6px 16px rgba(192, 57, 43, .25); }
.ekip-auth__word { font-family: 'Bricolage Grotesque', system-ui, sans-serif; font-weight: 800; font-size: 1.7rem; letter-spacing: -.04em;
	i { color: var(--accent); font-style: normal; } }

.noauth-container {
	// The app theme frames .noauth-container as a glass card; here only the sign-in card is framed.
	background: transparent !important; border: 0 !important; outline: 0 !important; box-shadow: none !important; overflow: visible !important;
	inline-size: 100%;
	max-inline-size: 1120px;
	display: grid;
	grid-template-columns: minmax(0, 1.15fr) minmax(320px, 440px);
	gap: clamp(24px, 6vw, 88px);
	align-items: center;
	@media (max-width: 900px) { grid-template-columns: minmax(0, 1fr); }
}

.ekip-auth__tag { display: inline-flex; align-items: center; gap: 10px; padding: 7px 14px; border-radius: 999px; background: #fff;
	border: 1px solid var(--line); font-family: 'JetBrains Mono', ui-monospace, monospace; font-size: .78rem; letter-spacing: .14em; margin: 0 0 24px; }
.ekip-auth__dot { inline-size: 8px; block-size: 8px; border-radius: 50%; background: #1c9b57; }
.ekip-auth__headline {
	font-family: 'Bricolage Grotesque', system-ui, sans-serif; font-weight: 800; letter-spacing: -.055em; line-height: .98;
	font-size: clamp(2.6rem, 6vw, 5rem); margin: 0 0 22px; color: var(--ink);
	mark { background: linear-gradient(transparent 58%, rgba(221, 138, 28, .28) 58%); color: inherit; padding-inline: 2px; }
}
.ekip-auth__lead { font-size: 1.15rem; line-height: 1.6; color: #3d424a; max-inline-size: 30rem; margin: 0; }
.ekip-auth__motd { margin-block-start: 20px; }
@media (max-width: 900px) { .ekip-auth__headline { font-size: 2.4rem; } .ekip-auth__lead { display: none; } }

.content {
	background: #fff;
	border: 1px solid var(--line);
	border-radius: 22px;
	padding: 32px 30px 22px;
	box-shadow: 0 30px 60px -30px rgba(21, 22, 26, .28);
	display: flex;
	flex-direction: column;
	justify-content: space-between;
	gap: 18px;
	min-inline-size: 0;
}
.title { font-family: 'Bricolage Grotesque', system-ui, sans-serif; font-weight: 800; letter-spacing: -.03em; font-size: 1.8rem;
	color: var(--ink) !important; margin-block-end: 18px !important; }

.content :deep(.input) { block-size: 46px; border-radius: 12px !important; border-color: var(--line) !important; background: #fafaf8 !important;
	font-family: inherit; font-size: 1rem; }
.content :deep(.input:focus) { border-color: var(--accent) !important; box-shadow: 0 0 0 3px rgba(221, 138, 28, .18) !important; }
.content :deep(.label) { font-family: inherit; color: var(--ink) !important; font-weight: 600; }
.content :deep(.button.is-primary) { background: var(--accent) !important; color: var(--accent-ink) !important; border: 0 !important;
	border-radius: 12px !important; block-size: 46px; padding-inline: 26px; font-weight: 700; font-size: 1rem; box-shadow: 0 10px 22px -10px rgba(221, 138, 28, .9) !important; }
.content :deep(.button.is-primary:hover) { filter: brightness(1.04); }
.content :deep(a) { color: #9a5b0b; }
</style>
