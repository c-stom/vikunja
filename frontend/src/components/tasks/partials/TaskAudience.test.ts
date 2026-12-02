import {afterEach, beforeEach, describe, expect, it, vi} from 'vitest'
import {QueryClient, VueQueryPlugin} from '@tanstack/vue-query'
import {enableAutoUnmount, flushPromises, shallowMount} from '@vue/test-utils'

const sdk = vi.hoisted(() => ({taskVisibilityRead: vi.fn(), taskVisibilityUpdate: vi.fn(), projectsUsersSearch: vi.fn(), teamsList: vi.fn()}))
vi.mock('@/client/generated', () => sdk)
vi.mock('@/message', () => ({error: vi.fn(), success: vi.fn()}))
vi.mock('@/i18n', () => ({i18n: {global: {t: (key: string) => key}}}))
vi.mock('vue-i18n', () => ({useI18n: () => ({t: (key: string, params?: unknown) => params ? `${key}:${JSON.stringify(params)}` : key})}))
vi.mock('@/stores/config', () => ({useConfigStore: () => ({public_teams_enabled: false})}))


import TaskAudience from './TaskAudience.vue'
import TaskAudienceEditor from './TaskAudienceEditor.vue'
import {normalizeAudience} from '@/client/queries/taskVisibility'

enableAutoUnmount(afterEach)
let client: QueryClient
beforeEach(() => {
	vi.resetAllMocks()
 sdk.projectsUsersSearch.mockResolvedValue({data:{items:[{id:2,name:"Пётр"}]}})
 sdk.teamsList.mockResolvedValue({data:{items:[]}})
	client = new QueryClient({defaultOptions: {queries: {retry: false}, mutations: {retry: false}}})
})

const audience = () => normalizeAudience({restricted: true, user_ids: [2, 99], team_ids: [3], users: [{id: 2, name: 'Пётр', username: 'petr'}], teams: [{id: 3, name: 'ИТ'}]})
const globals = () => ({plugins: [[VueQueryPlugin, {queryClient: client}] as [typeof VueQueryPlugin, {queryClient: QueryClient}]], directives: {focus: () => {}}})

describe('audience summary', () => {
	it('does not request management data or show edit controls to employees', async () => {
		const wrapper = shallowMount(TaskAudience, {
			props: {taskId: 7, projectId: 1, restricted: true, canManage: false, assignees: [], disabled: false},
			global: globals(),
		})
		await flushPromises()
		expect(sdk.taskVisibilityRead).not.toHaveBeenCalled()
		expect(wrapper.find('[data-audience-edit]').exists()).toBe(false)
		expect(wrapper.text()).toContain('task.visibility.adminsHint')
	})

	it('shows selected names from the response without relying on search results', async () => {
		sdk.taskVisibilityRead.mockResolvedValue({data: audience()})
		const wrapper = shallowMount(TaskAudience, {
			props: {taskId: 7, projectId: 1, restricted: true, canManage: true, assignees: [], disabled: false},
			global: globals(),
		})
		await flushPromises()
		expect(wrapper.text()).toContain('Пётр')
		expect(wrapper.text()).toContain('ИТ')
		expect(wrapper.text()).toContain('task.visibility.unknownPerson')
		expect(wrapper.find('[data-audience-edit]').exists()).toBe(true)
	})

	it('offers retry without an editor when the audience could not be loaded', async () => {
		sdk.taskVisibilityRead.mockRejectedValue(new Error('offline'))
		const wrapper = shallowMount(TaskAudience, {
			props: {taskId: 7, projectId: 1, restricted: true, canManage: true, assignees: [], disabled: false},
			global: globals(),
		})
		await flushPromises()
		expect(wrapper.find('[role="alert"]').text()).toContain('task.visibility.loadFailed')
		expect(wrapper.findComponent(TaskAudienceEditor).exists()).toBe(false)
		expect(wrapper.find('[data-audience-edit]').exists()).toBe(false)
	})
})

describe('audience draft', () => {
	function editor(initialAudience = audience(), assignees = [] as {id: number, name: string}[]) {
		return shallowMount(TaskAudienceEditor, {
			props: {taskId: 7, projectId: 1, initialAudience, assignees, disabled: false},
			global: globals(),
		})
	}

	it('preserves selected ids that are missing from the directory and writes only on save', async () => {
		const wrapper = editor()
		expect(sdk.taskVisibilityUpdate).not.toHaveBeenCalled()
        await flushPromises()
        expect(wrapper.findAllComponents({name:'Multiselect'})[0]!.props('searchResults')).toEqual([])
		expect(wrapper.findAllComponents({name: 'Multiselect'})[0]!.props('modelValue')).toMatchObject([{id: 2}, {id: 99}])
		sdk.taskVisibilityUpdate.mockResolvedValue({data: audience()})
		await wrapper.find('form').trigger('submit')
		await flushPromises()
		expect(sdk.taskVisibilityUpdate).toHaveBeenCalledWith({path: {task: 7}, body: {restricted: true, user_ids: [2, 99], team_ids: [3]}})
		expect(wrapper.emitted('saved')).toHaveLength(1)
	})

 it('applies a creation audience without sending an update for a nonexistent task', async () => {
  const wrapper = editor()
  await wrapper.setProps({draftOnly:true,taskId:0})
  await wrapper.find('form').trigger('submit')
  await flushPromises()
  expect(sdk.taskVisibilityUpdate).not.toHaveBeenCalled()
  expect(wrapper.emitted('apply')?.[0][0]).toMatchObject({restricted:true,user_ids:[2,99],team_ids:[3]})
 })

	it('retains the draft and explains a failed save', async () => {
		const wrapper = editor()
		sdk.taskVisibilityUpdate.mockRejectedValue({status: 422})
		await wrapper.find('form').trigger('submit')
		await flushPromises()
		expect(wrapper.find('[role="alert"]').text()).toContain('task.visibility.invalidAudience')
		expect(wrapper.findAllComponents({name: 'Multiselect'})[0]!.props('modelValue')).toMatchObject([{id: 2}, {id: 99}])
		expect(wrapper.emitted('saved')).toBeUndefined()
	})

	it('clears grants when saving project-wide visibility', async () => {
		const wrapper = editor()
		await wrapper.findAll('input[type="radio"]')[0]!.setValue(true)
		expect(sdk.taskVisibilityUpdate).not.toHaveBeenCalled()
		sdk.taskVisibilityUpdate.mockResolvedValue({data: {restricted: false}})
		await wrapper.find('form').trigger('submit')
		await flushPromises()
		expect(sdk.taskVisibilityUpdate).toHaveBeenCalledWith({path: {task: 7}, body: {restricted: false, user_ids: [], team_ids: []}})
	})

	it('keeps current responsible people when a public task becomes private', async () => {
		const wrapper = editor(normalizeAudience({restricted: false}), [{id: 5, name: 'Анна'}])
		await wrapper.findAll('input[type="radio"]')[1]!.setValue(true)
		expect(wrapper.findAllComponents({name: 'Multiselect'})[0]!.props('modelValue')).toEqual([{id: 5, name: 'Анна', username: undefined}])
	})
})
