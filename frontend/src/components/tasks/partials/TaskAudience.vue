<script setup lang="ts">
import {computed, nextTick, ref, useId} from 'vue'
import {useQuery} from '@tanstack/vue-query'
import {useI18n} from 'vue-i18n'
import type {User} from '@/client/generated'
import {taskVisibilityQuery} from '@/client/queries/taskVisibility'
import {getDisplayName} from '@/helpers/user'
import XButton from '@/components/input/Button.vue'
import TaskAudienceEditor from './TaskAudienceEditor.vue'

const props = defineProps<{
	taskId: number
	projectId: number
	restricted: boolean
	canManage: boolean
	assignees: User[]
	disabled: boolean
}>()
const emit = defineEmits<{saving: [value: boolean]}>()
const {t} = useI18n({useScope: 'global'})
const id = useId()
const editing = ref(false)
const section = ref<HTMLElement | null>(null)
async function closeEditor() {
	editing.value = false
	await nextTick()
	section.value?.querySelector<HTMLButtonElement>('[data-audience-edit]')?.focus()
}
const query = useQuery(computed(() => ({...taskVisibilityQuery(props.taskId), enabled: props.taskId > 0 && props.canManage})))
const denied = computed(() => [403, 404].includes((query.error.value as {status?: number} | null)?.status ?? 0))
const audience = computed(() => props.canManage && !denied.value ? query.data.value : undefined)
const isRestricted = computed(() => audience.value?.restricted ?? props.restricted)
const names = computed(() => [
	...(audience.value?.user_ids ?? []).map(userId => getDisplayName(audience.value?.users.find(user => user.id === userId)) || t('task.visibility.unknownPerson', {id: userId})),
	...(audience.value?.team_ids ?? []).map(teamId => t('task.visibility.groupSummary', {name: audience.value?.teams.find(team => team.id === teamId)?.name || t('task.visibility.unknownGroup', {id: teamId})})),
])
</script>

<template>
	<section
		ref="section"
		class="task-audience"
		:aria-labelledby="`${id}-title`"
	>
		<h3
			:id="`${id}-title`"
			class="label"
		>
			{{ t('task.visibility.title') }}
		</h3>
		<template v-if="canManage && (denied || !audience)">
			<p
				v-if="query.isPending.value"
				role="status"
			>
				{{ t('misc.loading') }}
			</p>
			<template v-else>
				<p
					role="alert"
					class="help is-danger"
				>
					{{ t('task.visibility.loadFailed') }}
				</p>
				<XButton
					type="button"
					variant="secondary"
					:loading="query.isFetching.value"
					@click="query.refetch()"
				>
					{{ t('task.visibility.retry') }}
				</XButton>
			</template>
		</template>
		<TaskAudienceEditor
			v-else-if="editing && audience"
			:task-id="taskId"
			:project-id="projectId"
			:initial-audience="audience"
			:assignees="assignees"
			:disabled="disabled"
			@saving="emit('saving', $event)"
			@cancel="closeEditor"
			@saved="closeEditor"
		/>
		<template v-else>
			<p class="audience-summary">
				{{ !isRestricted ? t('task.visibility.everyone') : audience ? (names.length ? names.join(', ') : t('task.visibility.adminsOnly')) : t('task.visibility.selected') }}
			</p>
			<p
				v-if="isRestricted && (!audience || names.length)"
				class="help"
			>
				{{ t('task.visibility.adminsHint') }}
			</p>
			<p
				v-if="audience?.team_ids.length"
				class="help"
			>
				{{ t('task.visibility.groupHint') }}
			</p>
			<XButton
				v-if="canManage && audience"
				data-audience-edit
				type="button"
				variant="secondary"
				:disabled="disabled"
				:aria-expanded="editing"
				@click="editing = true"
			>
				{{ t('task.visibility.edit') }}
			</XButton>
		</template>
	</section>
</template>

<style scoped lang="scss">
.task-audience {
	min-inline-size: 0;
	padding-block: .75rem;
	border-block-end: 1px solid var(--grey-200);

	.label { margin-block-end: .5rem; }

	:deep(.button) {
		min-block-size: 2.75rem;
		margin-block-start: .5rem;
	}
}

.audience-summary {
	overflow-wrap: anywhere;
	margin-block-end: .25rem;
}
</style>
