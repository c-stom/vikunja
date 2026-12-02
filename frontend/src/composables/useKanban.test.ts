import {describe, expect, it, vi} from 'vitest'
import {defineComponent, ref} from 'vue'
import {flushPromises, mount} from '@vue/test-utils'
import {QueryClient, VueQueryPlugin} from '@tanstack/vue-query'
import {useKanban} from './useKanban'

const data = {buckets: [{id: 1, title: 'Visible board', tasks: []}], pages: {1: 1}}
vi.mock('@/client/queries/kanban', () => ({kanbanQuery: (project: number, view: number, params: unknown) => ({
	queryKey: ['kanban', project, view, params], queryFn: () => new Promise(() => {}),
})}))

describe('board filter loading', () => {
	it('keeps old cards during a filter fetch but clears them on a project change', async () => {
		const client = new QueryClient({defaultOptions: {queries: {retry: false}}})
		const project = ref(1)
		const params = ref({filter: ''})
		client.setQueryData(['kanban', 1, 1, {filter: ''}], data)
		let board!: ReturnType<typeof useKanban>
		const wrapper = mount(defineComponent({setup() {board = useKanban(project, 1, params); return () => null}}), {
			global: {plugins: [[VueQueryPlugin, {queryClient: client}]]},
		})
		await flushPromises()
		expect(board.buckets.value[0].title).toBe('Visible board')
		params.value = {filter: 'done = false'}
		await flushPromises()
		expect(board.isPlaceholderData.value).toBe(true)
		expect(board.buckets.value[0].title).toBe('Visible board')
		project.value = 2
		await flushPromises()
		expect(board.isPlaceholderData.value).toBe(false)
		expect(board.buckets.value).toEqual([])
		wrapper.unmount()
		client.clear()
	})
})
