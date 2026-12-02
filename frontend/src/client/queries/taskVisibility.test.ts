import {QueryClient} from '@tanstack/vue-query'
import {beforeEach, describe, expect, it, vi} from 'vitest'

const sdk = vi.hoisted(() => ({taskVisibilityRead: vi.fn(), taskVisibilityUpdate: vi.fn(), taskAssigneesCreate: vi.fn()}))
const session = vi.hoisted(() => ({epoch: 1}))
vi.mock('@/client/generated', () => sdk)
vi.mock('@/message', () => ({error: vi.fn(), success: vi.fn()}))
vi.mock('@/i18n', () => ({i18n: {global: {t: (key: string) => key}}}))
vi.mock('@/client/requestContext', () => ({
 captureClientRequestContext: () => ({epoch: session.epoch}),
 assertClientRequestContext: (request: {epoch: number}) => { if (request.epoch !== session.epoch) throw new DOMException('Session changed', 'AbortError') },
 isClientRequestContextCurrent: (request: {epoch: number}) => request.epoch === session.epoch,
 isRequestContextAbort: (cause: {name?: string}) => cause?.name === 'AbortError',
}))

import {normalizeAudience, taskVisibilityKeys, taskVisibilityQuery, updateTaskVisibilityMutationOptions} from './taskVisibility'
import {normalizeTask, taskKeys} from './tasks'
import {kanbanKeys, normalizeBucket, type BoardData} from './kanban'
import {addTaskAssigneeMutationOptions} from './taskMutations'

let client: QueryClient
beforeEach(() => {
	vi.resetAllMocks()
	session.epoch = 1
	client = new QueryClient({defaultOptions: {queries: {retry: false}, mutations: {retry: false}}})
})

describe('task audiences', () => {
	it('reads the audience by task, with cancellation', async () => {
		sdk.taskVisibilityRead.mockResolvedValue({data: {restricted: true, user_ids: [2]}})
		expect(await client.fetchQuery(taskVisibilityQuery(7))).toEqual(normalizeAudience({restricted: true, user_ids: [2]}))
		expect(sdk.taskVisibilityRead).toHaveBeenCalledWith({path: {task: 7}, signal: expect.any(AbortSignal)})
	})

	it('updates detail, nested references and a scrolled board without resetting its pages', async () => {
		const task = normalizeTask({id: 7, project_id: 1, restricted: false, capabilities: {assign: true, move_project: true}})
		const nested = normalizeTask({id: 9, project_id: 1, related_tasks: {related: [task]}})
		client.setQueryData(taskKeys.detail(7), task)
		client.setQueryData(taskKeys.allList({project: 1}), [nested])
		const key = kanbanKeys.board(1, 3)
		client.setQueryData<BoardData>(key, {buckets: [normalizeBucket({id: 4, count: 40, tasks: [task]})], pages: {4: 2}})
		sdk.taskVisibilityUpdate.mockResolvedValue({data: {restricted: true, user_ids: [2], users: [{id: 2, name: 'Пётр'}]}})
		await client.getMutationCache().build(client, updateTaskVisibilityMutationOptions()).execute({taskId: 7, audience: {restricted: true, user_ids: [2], team_ids: []}})
		expect(sdk.taskVisibilityUpdate).toHaveBeenCalledWith({path: {task: 7}, body: {restricted: true, user_ids: [2], team_ids: []}})
		expect(client.getQueryData(taskKeys.detail(7))).toMatchObject({restricted: true, capabilities: {move_project: false}})
		expect(client.getQueryData(taskKeys.allList({project: 1}))).toMatchObject([{related_tasks: {related: [{id: 7, restricted: true}]}}])
		expect(client.getQueryData(key)).toMatchObject({pages: {4: 2}, buckets: [{count: 40, tasks: [{id: 7, restricted: true}]}]})
		expect(client.getQueryData(taskVisibilityKeys.detail(7))).toMatchObject({user_ids: [2], users: [{name: 'Пётр'}]})
	})

	it('does not optimistically claim access changed after a failed save', async () => {
		const prior = normalizeAudience({restricted: true, user_ids: [2]})
		client.setQueryData(taskVisibilityKeys.detail(7), prior)
		sdk.taskVisibilityUpdate.mockRejectedValue(new Error('offline'))
		await expect(client.getMutationCache().build(client, updateTaskVisibilityMutationOptions()).execute({taskId: 7, audience: {restricted: false}})).rejects.toThrow('offline')
		expect(client.getQueryData(taskVisibilityKeys.detail(7))).toEqual(prior)
	})

	it('rejects a late response from a previous login', async () => {
		sdk.taskVisibilityUpdate.mockImplementation(async () => {
			session.epoch++
			return {data: {restricted: false}}
		})
		await expect(client.getMutationCache().build(client, updateTaskVisibilityMutationOptions()).execute({taskId: 7, audience: {restricted: false}})).rejects.toMatchObject({name: 'AbortError'})
		expect(client.getQueryData(taskVisibilityKeys.detail(7))).toBeUndefined()
	})

	it('marks the audience stale when an assignment grants access', async () => {
		client.setQueryData(taskVisibilityKeys.detail(7), normalizeAudience({restricted: true}))
		sdk.taskAssigneesCreate.mockResolvedValue({data: {user_id: 2}})
		await client.getMutationCache().build(client, addTaskAssigneeMutationOptions()).execute({taskId: 7, user: {id: 2}})
		expect(client.getQueryState(taskVisibilityKeys.detail(7))?.isInvalidated).toBe(true)
	})
})
