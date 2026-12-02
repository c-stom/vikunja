<script setup lang="ts">
import {computed, nextTick, ref, useId} from 'vue'
import {useRouter} from 'vue-router'
import {useI18n} from 'vue-i18n'
import type {Task, User} from '@/client/generated'
import {useCreateTaskMutation} from '@/client/queries/taskMutations'
import {normalizeAudience, type TaskAudience} from '@/client/queries/taskVisibility'
import {useProjects} from '@/composables/useProjects'
import {useAuthStore} from '@/stores/auth'
import {PERMISSIONS} from '@/constants/permissions'
import {canCreateSimpleTask, creationDay, creationDeadline, creationDueTime} from '@/helpers/simpleTaskCreate'
import {getDisplayName} from '@/helpers/user'
import {isRequestContextAbort} from '@/client/requestContext'
import ProjectSearch from '@/components/tasks/partials/ProjectSearch.vue'
import EditAssignees from '@/components/tasks/partials/EditAssignees.vue'
import TaskAudienceEditor from '@/components/tasks/partials/TaskAudienceEditor.vue'
import XButton from '@/components/input/Button.vue'

const props = defineProps<{initialProjectId: number, showHeading: boolean}>()
const emit = defineEmits<{close: [], created: [task: Task, again: boolean], busy: [value: boolean]}>()
const {t} = useI18n({useScope: 'global'})
const router = useRouter()
const projects = useProjects()
const auth = useAuthStore()
const id = useId()
// eslint-disable-next-line vue/no-setup-props-reactivity-loss -- each opening starts a separate draft
const projectId = ref(props.initialProjectId)
// eslint-disable-next-line vue/no-ref-object-reactivity-loss -- keep initial rights to detect a later permission change
const expectedPermission = ref(projects.projects[projectId.value]?.max_permission)
const title = ref('')
const description = ref('')
const dueDay = ref('')
const assignees = ref<User[]>([])
const audience = ref<TaskAudience>(normalizeAudience({restricted: true}))
const editingAudience = ref(false)
const moreDetails = ref(false)
const failure = ref('')
const titleInput = ref<HTMLInputElement | null>(null)
const project = computed({
	get: () => projects.projects[projectId.value],
	set(value) {
		projectId.value = value?.id ?? 0
		expectedPermission.value = value?.max_permission
		assignees.value = []
		audience.value = normalizeAudience({restricted: true})
		failure.value = ''
	},
})
const isAdmin = computed(() => project.value?.max_permission === PERMISSIONS.ADMIN)
const isEmployee = computed(() => project.value?.max_permission === PERMISSIONS.EMPLOYEE)
const roleChanged = computed(() => expectedPermission.value !== project.value?.max_permission)
const canCreate = computed(() => project.value && canCreateSimpleTask(project.value) && !roleChanged.value)
const zone = computed(() => auth.settings.timezone || Intl.DateTimeFormat().resolvedOptions().timeZone || 'UTC')
const dueTime = computed(() => creationDueTime(auth.settings.frontend_settings.default_due_time))
const creationAudience = computed<TaskAudience>(() => ({
	...audience.value,
	user_ids: [...new Set([
		...audience.value.user_ids,
		...assignees.value.flatMap(user => user.id === undefined ? [] : [user.id]),
	])],
	users: [...audience.value.users, ...assignees.value],
}))
const audienceNames = computed(() => [
	...creationAudience.value.user_ids.map(userId =>
		getDisplayName(creationAudience.value.users.find(user => user.id === userId))
			|| t('task.visibility.unknownPerson', {id: userId}),
	),
	...audience.value.team_ids.map(teamId => t('task.visibility.groupSummary', {
		name: audience.value.teams.find(team => team.id === teamId)?.name
			|| t('task.visibility.unknownGroup', {id: teamId}),
	})),
])
const audienceSummary = computed(() => !audience.value.restricted
	? t('task.visibility.everyone')
	: audienceNames.value.length ? audienceNames.value.join(', ') : t('task.visibility.adminsOnly'))
const submitting = ref(false)
const mutation = useCreateTaskMutation({
	atomicAssignees: true,
	format: 'markdown',
	toastError: false,
	successActions: task => task.id === undefined ? [] : [{
		title: t('task.simpleCreate.openTask'),
		callback: () => {
			emit('close')
			router.push({name: 'task.detail', params: {id: task.id}})
		},
	}],
})

function applyAudience(value: TaskAudience) {
	audience.value = value
	editingAudience.value = false
}
async function submit(again = false) {
	if (submitting.value || mutation.isPending.value) return
	failure.value = ''
	if (!title.value.trim()) {
		failure.value = t('task.simpleCreate.titleRequired')
		titleInput.value?.focus()
		return
	}
	if (!canCreate.value) {
		failure.value = t('task.simpleCreate.chooseProject')
		return
	}
	let deadline: string | undefined
	try {
		deadline = creationDeadline(dueDay.value, zone.value, dueTime.value)
	} catch {
		failure.value = t('task.simpleCreate.invalidDate')
		return
	}
	const submittedTitle = title.value
	const submittedDescription = description.value
	submitting.value = true
	emit('busy', true)
	try {
		const task = await mutation.mutateAsync({
			project_id: projectId.value,
			title: submittedTitle,
			description: submittedDescription,
			due_date: deadline,
			assignees: isEmployee.value ? undefined : assignees.value,
			visibility: isAdmin.value ? {
				restricted: audience.value.restricted,
				user_ids: audience.value.restricted ? [...new Set([...audience.value.user_ids, ...assignees.value.flatMap(user => user.id === undefined ? [] : [user.id])])] : [],
				team_ids: audience.value.restricted ? audience.value.team_ids : [],
			} : undefined,
		})
		emit('created', task, again)
		if (again && title.value === submittedTitle && description.value === submittedDescription) {
			title.value = ''
			description.value = ''
			await nextTick()
			titleInput.value?.focus()
		}
	} catch (cause) {
		if (!isRequestContextAbort(cause)) failure.value = t('task.simpleCreate.failed')
	} finally {
		submitting.value = false
		emit('busy', false)
	}
}
</script>

<template>
	<div class="simple-task-create">
		<template v-if="editingAudience">
			<h2 class="title is-4">
				{{ t('task.visibility.title') }}
			</h2>
			<TaskAudienceEditor
				:project-id="projectId"
				:task-id="0"
				:initial-audience="creationAudience"
				:assignees="assignees"
				:disabled="false"
				draft-only
				@apply="applyAudience"
				@cancel="editingAudience = false"
			/>
		</template>
		<form
			v-else
			@submit.prevent="submit()"
		>
			<h2
				v-if="showHeading"
				class="title is-4"
			>
				{{ t('task.simpleCreate.title') }}
			</h2>
			<fieldset :disabled="mutation.isPending.value">
				<legend class="is-sr-only">
					{{ t('task.simpleCreate.title') }}
				</legend>
				<div class="field">
					<label
						class="label"
						:for="`${id}-title`"
					>{{ t('task.simpleCreate.taskTitle') }}</label>
					<input
						:id="`${id}-title`"
						ref="titleInput"
						v-model="title"
						v-focus
						class="input"
						type="text"
						autocomplete="off"
						required
						:placeholder="t('task.simpleCreate.placeholder')"
					>
				</div>
				<div class="field">
					<div
						:id="`${id}-project-label`"
						class="label"
					>
						{{ t('task.simpleCreate.project') }}
					</div>
					<ProjectSearch
						v-model="project"
						:filter="canCreateSimpleTask"
						:aria-labelledby="`${id}-project-label`"
					/>
					<p
						v-if="roleChanged"
						role="alert"
						class="help is-danger"
					>
						{{ t('task.simpleCreate.roleChanged') }}
					</p>
				</div>
				<div
					v-if="project"
					class="field"
				>
					<div class="label">
						{{ t('task.visibility.title') }}
					</div>
					<template v-if="isAdmin">
						<p>{{ audienceSummary }}</p>
						<p
							v-if="audience.restricted && audienceNames.length"
							class="help"
						>
							{{ t('task.visibility.adminsHint') }}
						</p>
						<XButton
							type="button"
							variant="secondary"
							@click="editingAudience = true"
						>
							{{ t('task.visibility.edit') }}
						</XButton>
					</template>
					<p v-else>
						{{ isEmployee ? t('task.simpleCreate.employeeAudience') : t('task.visibility.everyone') }}
					</p>
				</div>
				<div
					v-if="project && !isEmployee"
					class="field"
				>
					<div
						:id="`${id}-responsible-label`"
						class="label"
					>
						{{ t('task.simpleCreate.responsible') }}
					</div>
					<EditAssignees
						v-model="assignees"
						:project-id="projectId"
						:disabled="mutation.isPending.value"
						:aria-labelledby="`${id}-responsible-label`"
					/>
					<p
						v-if="isAdmin && audience.restricted"
						class="help"
					>
						{{ t('task.simpleCreate.assigneeHint') }}
					</p>
				</div>
				<div class="field">
					<label
						:for="`${id}-due`"
						class="label"
					>{{ t('task.simpleCreate.deadline') }}</label>
					<div class="deadline-presets">
						<XButton
							type="button"
							variant="secondary"
							:aria-pressed="dueDay === ''"
							@click="dueDay = ''"
						>
							{{ t('task.simpleCreate.noDeadline') }}
						</XButton>
						<XButton
							type="button"
							variant="secondary"
							@click="dueDay = creationDay(zone)"
						>
							{{ t('task.simpleCreate.today') }}
						</XButton>
						<XButton
							type="button"
							variant="secondary"
							@click="dueDay = creationDay(zone, true)"
						>
							{{ t('task.simpleCreate.tomorrow') }}
						</XButton>
					</div>
					<input
						:id="`${id}-due`"
						v-model="dueDay"
						class="input"
						type="date"
					>
					<p
						v-if="dueDay"
						class="help"
					>
						{{ t('task.simpleCreate.dueTime', {time: dueTime}) }}
					</p>
				</div>
				<XButton
					type="button"
					variant="tertiary"
					:aria-expanded="moreDetails"
					@click="moreDetails = !moreDetails"
				>
					{{ t('task.simpleCreate.moreDetails') }}
				</XButton>
				<div
					v-if="moreDetails"
					class="field"
				>
					<label
						:for="`${id}-description`"
						class="label"
					>{{ t('task.simpleCreate.description') }}</label>
					<textarea
						:id="`${id}-description`"
						v-model="description"
						class="textarea"
						rows="3"
					/>
				</div>
				<p
					v-if="failure"
					class="help is-danger"
					role="alert"
				>
					{{ failure }}
				</p>
			</fieldset>
			<div class="creation-actions">
				<XButton
					type="submit"
					:disabled="!canCreate"
					:loading="mutation.isPending.value"
				>
					{{ t('task.simpleCreate.create') }}
				</XButton>
				<XButton
					type="button"
					variant="secondary"
					:disabled="!canCreate"
					:aria-disabled="submitting || mutation.isPending.value"
					@click="submit(true)"
				>
					{{ t('task.simpleCreate.createAnother') }}
				</XButton>
				<XButton
					type="button"
					variant="tertiary"
					:disabled="mutation.isPending.value"
					@click="emit('close')"
				>
					{{ t('misc.cancel') }}
				</XButton>
			</div>
		</form>
	</div>
</template>

<style scoped lang="scss">
.simple-task-create {
	min-inline-size: 0;
	padding: 1.25rem;
	border-radius: $radius-large;
	background: var(--white);
	color: var(--text);
	text-align: start;

	.title,
	.label {
		color: var(--grey-900);
	}

	@media screen and (max-width: $tablet) {
		padding: .25rem 1rem 1rem;
		border-radius: 0;
	}

	fieldset {
		border: 0;
		margin: 0;
		padding: 0;
		min-inline-size: 0;
	}

	:deep(.input), :deep(.textarea) {
		font-size: max(1rem, 16px);
		min-block-size: 2.75rem;
	}

	:deep(.button) { min-block-size: 2.75rem; }
}

.deadline-presets, .creation-actions {
	display: flex;
	flex-wrap: wrap;
	gap: .5rem;
	margin-block: .75rem;
}

.creation-actions {
 position: sticky;
 inset-block-end: 0;
 background: var(--white);
 padding-block: .75rem;
 z-index: 1;
}

.creation-actions :deep(.button) {
	flex: 1 1 auto;
}
</style>
