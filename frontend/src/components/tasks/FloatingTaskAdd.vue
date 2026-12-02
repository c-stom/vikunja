<script setup lang="ts">
import {computed, nextTick, ref} from 'vue'
import {useRoute} from 'vue-router'
import {useI18n} from 'vue-i18n'
import {useActiveElement, useEventListener} from '@vueuse/core'
import {useProjects} from '@/composables/useProjects'
import {useIsMobile} from '@/composables/useIsMobile'
import {useAuthStore} from '@/stores/auth'
import {useBaseStore} from '@/stores/base'
import {canCreateSimpleTask, chooseCreationProject} from '@/helpers/simpleTaskCreate'
import BaseButton from '@/components/base/BaseButton.vue'
import Modal from '@/components/misc/Modal.vue'
import SimpleTaskCreate from './SimpleTaskCreate.vue'

const props = defineProps<{blocked: boolean}>()
const {t} = useI18n({useScope: 'global'})
const projects = useProjects()
const auth = useAuthStore()
const base = useBaseStore()
const route = useRoute()
const mobile = useIsMobile()
const viewport = ref({
	height: window.visualViewport?.height ?? window.innerHeight,
	top: window.visualViewport?.offsetTop ?? 0,
})
function measureViewport() {
	viewport.value = {
		height: window.visualViewport?.height ?? window.innerHeight,
		top: window.visualViewport?.offsetTop ?? 0,
	}
}
useEventListener(window.visualViewport, 'resize', measureViewport)
useEventListener(window.visualViewport, 'scroll', measureViewport)
const viewportStyle = computed(() => mobile.value ? {
	'--creation-viewport-height': `${viewport.value.height}px`,
	'--creation-viewport-top': `${viewport.value.top}px`,
} : undefined)
const activeElement = useActiveElement()
const open = ref(false)
const busy = ref(false)
const initialProjectId = ref(0)
const root = ref<HTMLElement | null>(null)
const typing = computed(() => mobile.value
	&& viewport.value.height < window.innerHeight - 120
	&& (activeElement.value?.matches('input, textarea, select') || activeElement.value?.isContentEditable))
const available = computed(() => auth.authUser && !props.blocked && !(mobile.value && base.menuActive) && !typing.value && projects.projectsArray.some(canCreateSimpleTask))

function launch() {
	const project = chooseCreationProject(projects.projectsArray, [
		Number(route.params.projectId),
		base.currentProjectId,
		auth.settings.frontend_settings.home_project_id,
		auth.settings.default_project_id,
	])
	initialProjectId.value = project?.id ?? 0
	open.value = true
}
async function close() {
	if (busy.value) return
	open.value = false
	await nextTick()
	root.value?.querySelector<HTMLButtonElement>('[data-task-create-launcher]')?.focus()
}
function created(_task: unknown, again: boolean) {
	// The mutation has completed; close even while the form is settling its busy event.
	if (!again) {
		busy.value = false
		close()
	}
}
</script>

<template>
	<div ref="root">
		<div v-show="available && !open">
			<BaseButton
				class="task-create-launcher d-print-none"
				data-task-create-launcher
				:aria-label="t('task.simpleCreate.title')"
				@click="launch"
			>
				<span aria-hidden="true">+</span>
			</BaseButton>
		</div>
		<Modal
			class="simple-task-create-modal"
			:style="viewportStyle"
			:enabled="open"
			:variant="mobile ? 'sheet' : 'default'"
			:title="t('task.simpleCreate.title')"
			:aria-label="t('task.simpleCreate.title')"
			:aria-busy="busy"
			@close="close"
		>
			<SimpleTaskCreate
				v-if="open"
				:initial-project-id="initialProjectId"
				:show-heading="!mobile"
				@close="close"
				@created="created"
				@busy="busy = $event"
			/>
		</Modal>
	</div>
</template>

<style scoped lang="scss">
:global(.simple-task-create-modal.bottom-sheet) {
 block-size:var(--creation-viewport-height,100dvh);
 inset-block-start:var(--creation-viewport-top,0);
}
:global(.simple-task-create-modal.bottom-sheet .bottom-sheet__panel) {
 max-block-size:calc(var(--creation-viewport-height,100dvh) - 1rem);
}

.task-create-launcher {
	position: fixed;
	inset-inline-end: 1rem;
	// Keep clear of the existing keyboard-shortcuts and scroll controls.
	inset-block-end: calc(5rem + env(safe-area-inset-bottom, 0px) + var(--bottom-banners-end-height, 0px));
	z-index: 100;
	inline-size: 3.5rem;
	block-size: 3.5rem;
	border-radius: 50%;
	background: var(--primary);
	color: var(--primary-invert);
	box-shadow: var(--shadow-md);
	font-size: 2rem;
	line-height: 1;
	display: grid;
	place-items: center;
}
</style>
