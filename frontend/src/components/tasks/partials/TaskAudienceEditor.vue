<script setup lang="ts">
import {computed, onBeforeUnmount, ref, useId, watch} from 'vue'
import {useI18n} from 'vue-i18n'
import type {TaskVisibilityWritable, User} from '@/client/generated'
import {type TaskAudience, useUpdateTaskVisibilityMutation} from '@/client/queries/taskVisibility'
import {useQuery} from '@tanstack/vue-query'
import {projectUserSearchQuery} from '@/client/queries/userSearch'
import {teamSearchQuery} from '@/client/queries/teams'
import {useConfigStore} from '@/stores/config'
import Multiselect from '@/components/input/Multiselect.vue'
import XButton from '@/components/input/Button.vue'
import BaseButton from '@/components/base/BaseButton.vue'
import {getDisplayName} from '@/helpers/user'
import {isRequestContextAbort} from '@/client/requestContext'

type AudienceOption = {id: number, name: string, username?: string}
const props = withDefaults(defineProps<{
	taskId: number
	projectId: number
	initialAudience: TaskAudience
	assignees: User[]
	disabled: boolean
 draftOnly?: boolean
}>(), {draftOnly: false})
const emit = defineEmits<{cancel: [], saved: [], saving: [value: boolean], apply: [audience: TaskAudience]}>()
const {t} = useI18n({useScope: 'global'})
const id = useId()
const mutation = useUpdateTaskVisibilityMutation()
const failure = ref('')
// A mounted editor is a draft. Background reads never replace unsaved choices.
// eslint-disable-next-line vue/no-setup-props-reactivity-loss -- seeded once on opening the editor
const restricted = ref(props.initialAudience.restricted)
// eslint-disable-next-line vue/no-setup-props-reactivity-loss -- seeded once on opening the editor
const people = ref<AudienceOption[]>(props.initialAudience.user_ids.map(userId => {
	const user = props.initialAudience.users.find(user => user.id === userId)
	return {id: userId, name: getDisplayName(user) || t('task.visibility.unknownPerson', {id: userId}), username: user?.username}
}))
// eslint-disable-next-line vue/no-setup-props-reactivity-loss -- seeded once on opening the editor
const groups = ref<AudienceOption[]>(props.initialAudience.team_ids.map(teamId => ({
	id: teamId,
	name: props.initialAudience.teams.find(team => team.id === teamId)?.name || t('task.visibility.unknownGroup', {id: teamId}),
})))

const peopleSearch = ref('')
const groupSearch = ref('')
const userSearch = useQuery(computed(() => ({...projectUserSearchQuery(props.projectId, peopleSearch.value), enabled: restricted.value, meta: {handlesError: true}})))
const config = useConfigStore()
const teamSearch = useQuery(computed(() => ({...teamSearchQuery(groupSearch.value, config.public_teams_enabled), enabled: restricted.value, meta: {handlesError: true}})))
const peopleOptions = computed(() => (userSearch.data.value ?? []).flatMap(user => user.id === undefined ? [] : [{
	id: user.id,
	name: getDisplayName(user),
	username: user.username,
}]).filter(person => !people.value.some(selected => selected.id === person.id)))
const groupOptions = computed(() => (teamSearch.data.value ?? []).flatMap(team => team.id === undefined ? [] : [{id: team.id, name: team.name || t('task.visibility.unknownGroup', {id: team.id})}]).filter(group => !groups.value.some(selected => selected.id === group.id)))
const blocked = computed(() => props.disabled || mutation.isPending.value)

function chooseRestricted(value: boolean) {
	restricted.value = value
	if (!value) return
	// Switching a legacy public task to private must retain its responsible people.
	for (const user of props.assignees) {
		if (user.id === undefined || people.value.some(person => person.id === user.id)) continue
		people.value.push({id: user.id, name: getDisplayName(user), username: user.username})
	}
}
function setPeople(value: AudienceOption | AudienceOption[] | null) {
	people.value = Array.isArray(value) ? value : []
}
function setGroups(value: AudienceOption | AudienceOption[] | null) {
	groups.value = Array.isArray(value) ? value : []
}
async function save() {
	if (blocked.value) return
	failure.value = ''
	const audience: TaskVisibilityWritable = {
		restricted: restricted.value,
		user_ids: restricted.value ? people.value.map(person => person.id) : [],
		team_ids: restricted.value ? groups.value.map(group => group.id) : [],
	}
	if (props.draftOnly) {
		emit('apply', {
			...audience,
			restricted: restricted.value,
			user_ids: audience.user_ids ?? [],
			team_ids: audience.team_ids ?? [],
			users: people.value.map(person => ({
				id: person.id,
				name: person.name,
				username: person.username,
			})),
			teams: groups.value,
		})
		return
	}
	try {
		await mutation.mutateAsync({taskId: props.taskId, audience})
	} catch (cause) {
		if (!isRequestContextAbort(cause)) failure.value = t((cause as {status?: number})?.status === 422 ? 'task.visibility.invalidAudience' : 'task.visibility.saveFailed')
		return
	}
	emit('saved')
}
watch(mutation.isPending, value => emit('saving', value), {flush: 'sync'})
onBeforeUnmount(() => emit('saving', false))
</script>

<template>
	<form
		class="audience-editor"
		@submit.prevent="save"
	>
		<fieldset :disabled="blocked">
			<legend class="is-sr-only">
				{{ t('task.visibility.title') }}
			</legend>
			<label class="audience-choice">
				<input
					v-focus
					type="radio"
					:name="`${id}-mode`"
					:checked="!restricted"
					@change="chooseRestricted(false)"
				>
				{{ t('task.visibility.everyone') }}
			</label>
			<label class="audience-choice">
				<input
					type="radio"
					:name="`${id}-mode`"
					:checked="restricted"
					@change="chooseRestricted(true)"
				>
				{{ t('task.visibility.selected') }}
			</label>
			<template v-if="restricted">
				<label
					class="label"
					:for="`${id}-people`"
				>{{ t('task.visibility.people') }}</label>
				<Multiselect
					:id="`${id}-people`"
					:model-value="people"
					:search-results="peopleOptions"
					:loading="userSearch.isFetching.value"
					:disabled="blocked"
					:placeholder="t('task.visibility.addPerson')"
					:aria-label="t('task.visibility.people')"
					multiple
					show-empty
					:autocomplete-enabled="false"
					label="name"
					@update:modelValue="setPeople"
					@search="peopleSearch = $event"
				>
					<template #items="{items, remove}">
						<span
							v-for="person in items"
							:key="person.id"
							class="audience-selection"
						>
							{{ person.name }}
							<BaseButton
								:disabled="blocked"
								:aria-label="t('task.visibility.remove', {name: person.name})"
								@click="remove(person)"
							>×</BaseButton>
						</span>
					</template>
					<template #searchResult="{option}">
						<span>{{ option.name }} <small v-if="option.username && option.username !== option.name">@{{ option.username }}</small></span>
					</template>
				</Multiselect>
				<p
					v-if="userSearch.isError.value"
					role="alert"
					class="help is-danger"
				>
					{{ t('task.visibility.peopleFailed') }}
				</p>
				<XButton
					v-if="userSearch.isError.value"
					type="button"
					variant="secondary"
					:disabled="blocked"
					:loading="userSearch.isFetching.value"
					@click="userSearch.refetch()"
				>
					{{ t('task.visibility.retry') }}
				</XButton>

				<label
					class="label mbs-3"
					:for="`${id}-groups`"
				>{{ t('task.visibility.groups') }}</label>
				<Multiselect
					:id="`${id}-groups`"
					:model-value="groups"
					:search-results="groupOptions"
					:loading="teamSearch.isFetching.value"
					:disabled="blocked"
					:placeholder="t('task.visibility.addGroup')"
					:aria-label="t('task.visibility.groups')"
					multiple
					show-empty
					:autocomplete-enabled="false"
					label="name"
					@update:modelValue="setGroups"
					@search="groupSearch = $event"
				>
					<template #items="{items, remove}">
						<span
							v-for="group in items"
							:key="group.id"
							class="audience-selection"
						>
							{{ group.name }}
							<BaseButton
								:disabled="blocked"
								:aria-label="t('task.visibility.remove', {name: group.name})"
								@click="remove(group)"
							>×</BaseButton>
						</span>
					</template>
				</Multiselect>
				<p
					v-if="teamSearch.isError.value"
					role="alert"
					class="help is-danger"
				>
					{{ t('task.visibility.groupsFailed') }}
				</p>
				<XButton
					v-if="teamSearch.isError.value"
					type="button"
					variant="secondary"
					:disabled="blocked"
					:loading="teamSearch.isFetching.value"
					@click="teamSearch.refetch()"
				>
					{{ t('task.visibility.retry') }}
				</XButton>
				<p class="help">
					{{ people.length || groups.length ? t('task.visibility.selectedHint') : t('task.visibility.adminsOnly') }}
				</p>
				<p class="help">
					{{ t('task.visibility.projectAccessHint') }}
				</p>
				<p class="help">
					{{ t('task.visibility.assignmentHint') }}
				</p>
			</template>
			<p
				v-else
				class="help"
			>
				{{ t('task.visibility.everyoneHint') }}
			</p>
			<p
				v-if="failure"
				role="alert"
				class="help is-danger"
			>
				{{ failure }}
			</p>
			<div class="audience-actions">
				<XButton
					type="submit"
					:disabled="blocked"
					:loading="mutation.isPending.value"
				>
					{{ t(draftOnly ? 'task.simpleCreate.applyAudience' : 'task.visibility.save') }}
				</XButton>
				<XButton
					type="button"
					variant="secondary"
					:disabled="blocked"
					@click="emit('cancel')"
				>
					{{ t('misc.cancel') }}
				</XButton>
			</div>
		</fieldset>
	</form>
</template>

<style scoped lang="scss">
.audience-editor {
	min-inline-size: 0;

	fieldset {
		border: 0;
		padding: 0;
		margin: 0;
		min-inline-size: 0;
	}

	:deep(.input), :deep(.search-result-button) {
		min-block-size: 2.75rem;
	}
}

.audience-choice {
	display: flex;
	align-items: center;
	gap: .75rem;
	min-block-size: 2.75rem;
	padding-block: .5rem;
	cursor: pointer;

	input {
		accent-color: var(--primary);
		flex-shrink: 0;
	}
}

.audience-selection {
	display: inline-flex;
	align-items: center;
	gap: .25rem;
	margin: .25rem;
	padding-inline-start: .5rem;
	border-radius: $radius;
	background: var(--grey-100);
	overflow-wrap: anywhere;
	max-inline-size: 100%;

	button {
		min-inline-size: 2.75rem;
		min-block-size: 2.75rem;
		flex-shrink: 0;
	}
}

.audience-actions {
	display: flex;
	flex-wrap: wrap;
	gap: .5rem;
	margin-block-start: 1rem;

	:deep(.button) {
		min-block-size: 2.75rem;
		flex: 1 1 auto;
	}
}
</style>
