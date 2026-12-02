<script setup lang="ts">
import dayjs from 'dayjs'
import {computed, ref, useId, watch} from 'vue'
import {useRouteQuery} from '@vueuse/router'
import {useI18n} from 'vue-i18n'
import {useAuthStore} from '@/stores/auth'
import EditAssignees from '@/components/tasks/partials/EditAssignees.vue'
import BaseButton from '@/components/base/BaseButton.vue'
import {isSimpleUsername} from '@/helpers/simpleFilter'
import {boardDateRange, boardQuickQuery, deadlineChoices, readBoardDeadline, readBoardPeople, readBoardUsers} from '@/helpers/boardFilters'
import type {User} from '@/client/generated'

const props = defineProps<{projectId: number, hasOtherFilters: boolean, includesEmpty?: boolean}>()
const emit = defineEmits<{'update:query': [query: string], clear: []}>()
const {t} = useI18n({useScope: 'global'})
const auth = useAuthStore()
const id = useId()
const peopleParam = useRouteQuery<string | undefined>('people', undefined, {mode: 'push'})
const usersParam = useRouteQuery<string | undefined>('people_users', undefined, {mode: 'push'})
const deadlineParam = useRouteQuery<string | undefined>('deadline', undefined, {mode: 'push'})
const from = useRouteQuery('deadline_from', '', {mode: 'push'})
const to = useRouteQuery('deadline_to', '', {mode: 'push'})
const people = computed({get: () => readBoardPeople(peopleParam.value), set: value => { peopleParam.value = value === 'any' ? undefined : value }})
const deadline = computed({get: () => readBoardDeadline(deadlineParam.value), set: value => { deadlineParam.value = value === 'any' ? undefined : value }})
const names = ref<Record<string, User>>({})
const users = computed(() => readBoardUsers(usersParam.value))
const selected = computed(() => users.value.map((username, index) => names.value[username] ?? {id: -index - 1, username}))
function selectUsers(value: User[] | undefined) {
	const valid = (value ?? []).filter(u => u.username && isSimpleUsername(u.username))
	for (const user of valid) names.value[user.username!] = user
	usersParam.value = valid.length ? JSON.stringify(valid.map(u => u.username)) : undefined
}
const range = computed(() => boardDateRange(String(from.value), String(to.value), auth.settings.timezone))
const query = computed(() => boardQuickQuery(people.value, users.value, auth.info?.username, deadline.value, range.value))
watch(query, value => emit('update:query', value), {immediate: true})
const dateSummary = computed(() => {
	const today = dayjs().tz(auth.settings.timezone)
	if (deadline.value === 'today') return today.format('DD.MM.YYYY')
	if (deadline.value === 'week') return `${today.format('DD.MM.YYYY')} – ${today.add(6, 'day').format('DD.MM.YYYY')}`
	return ''
})
const active = computed(() => people.value !== 'any' || deadline.value !== 'any' || props.hasOtherFilters)
function clear() {
	people.value = 'any'
	deadline.value = 'any'
	usersParam.value = undefined
	from.value = ''
	to.value = ''
	emit('clear')
}
</script>

<template>
	<section
		class="board-quick-filters"
		:aria-label="t('filters.board.title')"
	>
		<div class="quick-field">
			<label :for="`${id}-people`">{{ t('task.attributes.assignees') }}</label>
			<select
				:id="`${id}-people`"
				v-model="people"
				class="input"
			>
				<option
					v-for="choice in ['any', 'me', 'selected', 'none'] as const"
					:key="choice"
					:value="choice"
				>
					{{ t(`filters.board.people.${choice}`) }}
				</option>
			</select>
		</div>
		<div
			v-if="people === 'selected'"
			class="quick-field quick-users"
		>
			<EditAssignees
				:model-value="selected"
				report-search-errors
				:project-id="projectId > 0 ? projectId : undefined"
				:filter="user => !!user.username && isSimpleUsername(user.username) && !users.includes(user.username)"
				:aria-label="t('task.attributes.assignees')"
				@update:modelValue="selectUsers"
			/>
		</div>
		<div class="quick-field">
			<label :for="`${id}-deadline`">{{ t('task.attributes.dueDate') }}</label>
			<select
				:id="`${id}-deadline`"
				v-model="deadline"
				class="input"
			>
				<option
					v-for="choice in deadlineChoices"
					:key="choice"
					:value="choice"
				>
					{{ t(`filters.board.deadline.${choice}`) }}
				</option>
			</select>
		</div>
		<div
			v-if="deadline === 'custom'"
			class="quick-range"
		>
			<label>{{ t('filters.board.from') }}<input
				v-model="from"
				class="input"
				type="date"
			></label>
			<label>{{ t('filters.board.to') }}<input
				v-model="to"
				class="input"
				type="date"
				:min="String(from)"
			></label>
			<p
				v-if="!range"
				class="has-text-danger"
				role="status"
			>
				{{ t('filters.board.invalidRange') }}
			</p>
		</div>
		<div
			v-if="active"
			class="quick-selections"
		>
			<BaseButton
				v-if="people !== 'any'"
				class="quick-chip"
				@click="people = 'any'"
			>
				{{ t('task.attributes.assignees') }}: {{ t(`filters.board.people.${people}`) }} ×
			</BaseButton>
			<BaseButton
				v-if="deadline !== 'any'"
				class="quick-chip"
				@click="deadline = 'any'"
			>
				{{ t(`filters.board.deadline.${deadline}`) }} ×
			</BaseButton>
			<BaseButton
				class="quick-clear"
				@click="clear"
			>
				{{ t('filters.board.clear') }}
			</BaseButton>
		</div>
		<p
			v-if="includesEmpty && query"
			class="quick-hint"
		>
			{{ t('filters.board.strict') }}
		</p>
		<p
			v-if="deadline === 'today' || deadline === 'week' || deadline === 'custom'"
			class="quick-hint"
		>
			{{ dateSummary }} {{ t('filters.board.timezone', {zone: auth.settings.timezone}) }}
		</p>
	</section>
</template>

<style scoped lang="scss">
.board-quick-filters {
	display: flex;
	flex-wrap: wrap;
	align-items: end;
	gap: .75rem;
	padding-block: .75rem;
}
.quick-field {
	flex: 1 1 12rem;
	min-inline-size: 0;
	label {
		display: block;
		font-weight: 600;
		margin-block-end: .25rem;
	}
}
.quick-users {
	flex-basis: 18rem;
}
.input {
	min-block-size: 44px;
	font-size: 1rem;
}
.quick-range, .quick-selections {
	display: flex;
	flex-wrap: wrap;
	gap: .5rem;
	inline-size: 100%;
}
.quick-range label {
	flex: 1 1 9rem;
	min-inline-size: 0;
}
.quick-chip, .quick-clear {
	min-block-size: 44px;
	padding: .5rem .75rem;
}
.quick-chip {
	background: var(--primary);
	border-radius: $radius;
}
.quick-clear {
	color: var(--primary);
	text-decoration: underline;
}
.quick-hint {
	font-size: .875rem;
	inline-size: 100%;
	margin: 0;
}
</style>
