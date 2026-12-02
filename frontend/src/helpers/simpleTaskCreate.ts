import dayjs from 'dayjs'
import utc from 'dayjs/plugin/utc'
import timezone from 'dayjs/plugin/timezone'
import {PERMISSIONS} from '@/constants/permissions'
import type {ProjectResponse} from '@/client/queries/projects'

dayjs.extend(utc)
dayjs.extend(timezone)

export function canCreateSimpleTask(project: Pick<ProjectResponse, 'id' | 'is_archived' | 'max_permission'>) {
	return project.id > 0 && !project.is_archived && [PERMISSIONS.ADMIN, PERMISSIONS.READ_WRITE, PERMISSIONS.EMPLOYEE].some(permission => permission === project.max_permission)
}

export function chooseCreationProject(projects: ProjectResponse[], preferredIds: (number | null | undefined)[]): ProjectResponse | undefined {
	const available = projects.filter(canCreateSimpleTask)
	for (const id of preferredIds) {
		const match = available.find(project => project.id === id)
		if (match) return match
	}
	return available.length === 1 ? available[0] : undefined
}

export function creationDay(zone: string, tomorrow = false, now = new Date()): string {
	return dayjs(now).tz(zone).add(tomorrow ? 1 : 0, 'day').format('YYYY-MM-DD')
}

export function creationDueTime(value?: string): string {
	return value && /^([01]\d|2[0-3]):[0-5]\d$/.test(value) ? value : '17:00'
}

export function creationDeadline(day: string, zone: string, time?: string): string | undefined {
	if (!day) return undefined
	if (!/^\d{4}-\d{2}-\d{2}$/.test(day)) throw new Error('Invalid deadline')
	const date = dayjs.tz(`${day} ${creationDueTime(time)}`, zone)
	if (!date.isValid() || date.format('YYYY-MM-DD') !== day) throw new Error('Invalid deadline')
	return date.toISOString()
}
