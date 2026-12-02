import {afterEach, beforeEach, describe, expect, it, vi} from 'vitest'
import {enableAutoUnmount, flushPromises, shallowMount} from '@vue/test-utils'

const state = vi.hoisted(() => ({
	create: vi.fn(),
	projects: {
		1: {id: 1, title: 'Business', max_permission: 2, is_archived: false},
		2: {id: 2, title: 'Other', max_permission: 2, is_archived: false},
		3: {id: 3, title: 'Employee', max_permission: 3, is_archived: false},
	},
}))
vi.mock('@/composables/useProjects', () => ({useProjects: () => ({projects: state.projects})}))
vi.mock('@/stores/auth', () => ({useAuthStore: () => ({settings: {timezone: 'Europe/Moscow', frontend_settings: {}}})}))
vi.mock('@/i18n', () => ({i18n: {global: {t: (key: string) => key}}}))
vi.mock('vue-i18n', () => ({useI18n: () => ({t: (key: string) => key})}))
vi.mock('vue-router', () => ({useRouter: () => ({push: vi.fn()})}))
vi.mock('@/client/queries/taskMutations', async () => {
	const {ref} = await import('vue')
	return {useCreateTaskMutation: () => ({isPending: ref(false), mutateAsync: state.create})}
})

import SimpleTaskCreate from './SimpleTaskCreate.vue'
import EditAssignees from './partials/EditAssignees.vue'
import TaskAudienceEditor from './partials/TaskAudienceEditor.vue'
import XButton from '@/components/input/Button.vue'
import {normalizeAudience} from '@/client/queries/taskVisibility'

enableAutoUnmount(afterEach)
beforeEach(() => {
	vi.resetAllMocks()
	state.create.mockResolvedValue({id: 20, project_id: 1})
})
function form(initialProjectId = 1) {
	return shallowMount(SimpleTaskCreate, {
		props: {initialProjectId, showHeading: true},
		global: {renderStubDefaultSlot: true, directives: {focus: () => {}}},
	})
}

describe('simple task creation form', () => {
	it('keeps title syntax literal and creates privately with the responsible person', async () => {
		const wrapper = form()
		await wrapper.find('input[type="text"]').setValue('tomorrow +IT @anna')
		wrapper.findComponent(EditAssignees).vm.$emit('update:modelValue', [{id: 2, name: 'Пётр'}])
		await wrapper.find('input[type="date"]').setValue('2026-12-03')
		await wrapper.find('form').trigger('submit')
		await flushPromises()
		expect(state.create).toHaveBeenCalledWith(expect.objectContaining({
			title: 'tomorrow +IT @anna',
			project_id: 1,
			due_date: '2026-12-03T14:00:00.000Z',
			assignees: [{id: 2, name: 'Пётр'}],
			visibility: {restricted: true, user_ids: [2], team_ids: []},
		}))
	})

	it('keeps the draft after failure', async () => {
		const wrapper = form()
		state.create.mockRejectedValue(new Error('offline'))
		await wrapper.find('input[type="text"]').setValue('Keep this draft')
		await wrapper.find('form').trigger('submit')
		await flushPromises()
		expect(wrapper.find<HTMLInputElement>('input[type="text"]').element.value).toBe('Keep this draft')
		expect(wrapper.find('[role="alert"]').text()).toContain('task.simpleCreate.failed')
		expect(wrapper.emitted('created')).toBeUndefined()
	})

	it('applies audience changes locally before creating the task', async () => {
		const wrapper = form()
		await wrapper.find('input[type="text"]').setValue('Draft')
		const edit = wrapper.findAllComponents(XButton).find(button => button.text() === 'task.visibility.edit')!
		await edit.trigger('click')
		const editor = wrapper.findComponent(TaskAudienceEditor)
		expect(editor.props('draftOnly')).toBe(true)
		editor.vm.$emit('apply', normalizeAudience({restricted: true, team_ids: [5], teams: [{id: 5, name: 'ИТ'}]}))
		await flushPromises()
		expect(state.create).not.toHaveBeenCalled()
		expect(wrapper.find<HTMLInputElement>('input[type="text"]').element.value).toBe('Draft')
		await wrapper.find('form').trigger('submit')
		await flushPromises()
		expect(state.create.mock.calls[0][0].visibility).toMatchObject({restricted: true, team_ids: [5]})
	})

	it('clears project-specific defaults when the destination changes', async () => {
		const wrapper = form()
		await wrapper.find('input[type="text"]').setValue('Other project')
		wrapper.findComponent(EditAssignees).vm.$emit('update:modelValue', [{id: 2}])
		wrapper.findComponent({name: 'ProjectSearch'}).vm.$emit('update:modelValue', state.projects[2])
		await flushPromises()
		await wrapper.find('form').trigger('submit')
		await flushPromises()
		expect(state.create.mock.calls[0][0]).toMatchObject({project_id: 2, assignees: [], visibility: {restricted: true, user_ids: [], team_ids: []}})
	})

	it('creates an employee task without delegation or an administrator audience override', async () => {
		const wrapper = form(3)
		expect(wrapper.findComponent(EditAssignees).exists()).toBe(false)
		await wrapper.find('input[type="text"]').setValue('My task')
		await wrapper.find('form').trigger('submit')
		await flushPromises()
		expect(state.create.mock.calls[0][0]).toMatchObject({project_id: 3, assignees: undefined, visibility: undefined})
	})

	it('prevents a second submit while the first write is pending', async () => {
		const wrapper = form()
		let finish!: (value: {id: number}) => void
		state.create.mockImplementation(() => new Promise(resolve => {finish = resolve}))
		await wrapper.find('input[type="text"]').setValue('Only once')
		await wrapper.find('form').trigger('submit')
		await wrapper.find('form').trigger('submit')
		expect(state.create).toHaveBeenCalledTimes(1)
		finish({id: 20})
		await flushPromises()
	})

	it('keeps visible defaults and clears the title when adding another', async () => {
		const wrapper = form()
		await wrapper.find('input[type="text"]').setValue('First task')
		await wrapper.find('input[type="date"]').setValue('2026-12-03')
		const another = wrapper.findAllComponents(XButton).find(button => button.text() === 'task.simpleCreate.createAnother')!
		await another.trigger('click')
		await flushPromises()
		expect(wrapper.find<HTMLInputElement>('input[type="text"]').element.value).toBe('')
		expect(wrapper.find<HTMLInputElement>('input[type="date"]').element.value).toBe('2026-12-03')
		expect(wrapper.emitted('created')?.[0][1]).toBe(true)
	})
})
