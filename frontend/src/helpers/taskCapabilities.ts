import type {Task} from '@/client/generated'

export function taskAllows(task: Task, action: 'edit' | 'status' | 'delete' | 'assign' | 'participate' | 'move_project'): boolean {
	return task.capabilities?.[action] === true
}
