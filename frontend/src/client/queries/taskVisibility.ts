import {queryOptions, useMutation} from '@tanstack/vue-query'
import {taskVisibilityRead, taskVisibilityUpdate, type TaskVisibility, type TaskVisibilityWritable} from '@/client/generated'
import {contextMutationOptions} from './contextMutation'
import {invalidateTaskMembership, mapTaskEverywhere} from './taskCache'
import {i18n} from '@/i18n'

export const taskVisibilityKeys = {
	all: ['task-visibility'] as const,
	detail: (taskId: number) => ['task-visibility', taskId] as const,
}

export type TaskAudience = {
 [K in 'restricted' | 'user_ids' | 'team_ids' | 'users' | 'teams']: NonNullable<TaskVisibility[K]>
}

export function normalizeAudience(audience: TaskVisibility): TaskAudience {
	return {
		restricted: audience.restricted ?? false,
		user_ids: audience.user_ids ?? [],
		team_ids: audience.team_ids ?? [],
		users: audience.users ?? [],
		teams: audience.teams ?? [],
	}
}

export function taskVisibilityQuery(taskId: number) {
	return queryOptions({
		queryKey: taskVisibilityKeys.detail(taskId),
		queryFn: async ({signal}) => normalizeAudience((await taskVisibilityRead({path: {task: taskId}, signal})).data),
		enabled: taskId > 0,
		meta: {handlesError: true},
	})
}

export function updateTaskVisibilityMutationOptions() {
	return contextMutationOptions({
		mutationFn: async ({taskId, audience}: {taskId: number, audience: TaskVisibilityWritable}) =>
			normalizeAudience((await taskVisibilityUpdate({path: {task: taskId}, body: audience})).data),
		onSuccess: (audience, {taskId}, client) => {
			client.setQueryData(taskVisibilityKeys.detail(taskId), audience)
			mapTaskEverywhere(client, taskId, task => ({
				...task,
				restricted: audience.restricted,
				capabilities: task.capabilities && {
					...task.capabilities,
					move_project: !audience.restricted && Boolean(task.capabilities.assign),
				},
			}))
		},
		onSettled: async ({taskId}, client) => {
			await Promise.all([
				client.invalidateQueries({queryKey: taskVisibilityKeys.detail(taskId), exact: true}),
				invalidateTaskMembership(client, taskId, 'active'),
			])
		},
		successMessage: () => i18n.global.t('task.visibility.saved'),
		// The editor keeps its draft and presents a translated inline error.
		toastError: () => false,
	})
}

export function useUpdateTaskVisibilityMutation() {
	return useMutation(updateTaskVisibilityMutationOptions())
}
