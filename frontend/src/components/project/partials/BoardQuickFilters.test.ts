import {beforeEach, describe, expect, it, vi} from 'vitest'
import {mount} from '@vue/test-utils'
import {ref, nextTick} from 'vue'

const route = vi.hoisted(() => ({values: {} as Record<string, ReturnType<typeof ref>>}))
vi.mock('@vueuse/router', () => ({useRouteQuery: (key: string, fallback?: string) => route.values[key] ??= ref(fallback)}))
vi.mock('vue-i18n', () => ({useI18n: () => ({t: (key: string) => key})}))
vi.mock('@/stores/auth', () => ({useAuthStore: () => ({settings: {timezone: 'Europe/Moscow'}, info: {username: 'anna'}})}))
vi.mock('@/components/tasks/partials/EditAssignees.vue', () => ({default: {name: 'EditAssignees', props: ['modelValue'], template: '<div />'}}))
import BoardQuickFilters from './BoardQuickFilters.vue'

function render() {
	return mount(BoardQuickFilters, {props: {projectId: 1, hasOtherFilters: false}, global: {stubs: {BaseButton: {template: '<button><slot /></button>'}}}})
}
describe('board filter controls', () => {
	beforeEach(() => { route.values = {} })
	it('restores URL choices and emits their combined query immediately', () => {
		route.values.people = ref('me')
		route.values.deadline = ref('today')
		const wrapper = render()
		expect(wrapper.findAll('select').map(s => s.element.value)).toEqual(['me', 'today'])
		expect(wrapper.emitted('update:query')?.[0][0]).toBe('assignees in anna && due_date >= now/d && due_date < now/d+1d')
	})
	it('updates on browser navigation and clears both quick and other filters', async () => {
		const wrapper = render()
		route.values.deadline.value = 'none'
		await nextTick()
		expect(wrapper.emitted('update:query')?.at(-1)?.[0]).toContain('0001-01-01')
		await wrapper.find('.quick-clear').trigger('click')
		expect(wrapper.emitted('clear')).toHaveLength(1)
		expect(wrapper.emitted('update:query')?.at(-1)?.[0]).toBe('')
	})
	it('keeps restored individual people and never writes an assignment', async () => {
		route.values.people = ref('selected')
		route.values.people_users = ref('["anna", "ivan"]')
		const wrapper = render()
		const picker = wrapper.findComponent({name: 'EditAssignees'})
		expect(picker.props('modelValue').map((u: {username: string}) => u.username)).toEqual(['anna', 'ivan'])
		picker.vm.$emit('update:modelValue', [{id: 5, username: 'boris', name: 'Борис'}])
		await nextTick()
		expect(route.values.people_users.value).toBe('["boris"]')
		expect(wrapper.emitted('update:query')?.at(-1)?.[0]).toBe('assignees in boris')
	})
	it('shows invalid custom dates without applying an invisible date condition', async () => {
		route.values.deadline = ref('custom')
		const wrapper = render()
		expect(wrapper.find('[role="status"]').text()).toBe('filters.board.invalidRange')
		expect(wrapper.emitted('update:query')?.at(-1)?.[0]).toBe('')
	})
})
