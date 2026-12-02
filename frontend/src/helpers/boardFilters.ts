import dayjs from 'dayjs'
import utc from 'dayjs/plugin/utc'
import timezone from 'dayjs/plugin/timezone'
import {isSimpleUsername} from './simpleFilter'

dayjs.extend(utc)
dayjs.extend(timezone)

export const deadlineChoices = ['any', 'overdue', 'today', 'week', 'none', 'custom'] as const
export type BoardDeadline = typeof deadlineChoices[number]
export type BoardPeople = 'any' | 'me' | 'selected' | 'none'

export function readBoardPeople(value: unknown): BoardPeople {
	return ['me', 'selected', 'none'].includes(String(value)) ? value as BoardPeople : 'any'
}
export function readBoardDeadline(value: unknown): BoardDeadline {
	return deadlineChoices.includes(value as BoardDeadline) ? value as BoardDeadline : 'any'
}
export function readBoardUsers(value: unknown): string[] {
	try {
		const users: unknown = JSON.parse(String(value))
		return Array.isArray(users) ? [...new Set(users.filter((u): u is string => typeof u === 'string' && isSimpleUsername(u)))] : []
	} catch {
		return []
	}
}

// Parse each midnight independently: adding 24 hours would cross DST incorrectly.
export function boardDateRange(from: string, to: string, zone: string): {from: string, to: string} | null {
	if (![from, to].every(d => /^\d{4}-\d{2}-\d{2}$/.test(d)) || from > to) return null
	const start = dayjs.tz(`${from} 00:00`, zone)
	const endDay = dayjs(`${to}T12:00:00`).add(1, 'day').format('YYYY-MM-DD')
	const end = dayjs.tz(`${endDay} 00:00`, zone)
	if (!start.isValid() || start.format('YYYY-MM-DD') !== from || dayjs(to).format('YYYY-MM-DD') !== to) return null
	return {from: start.toISOString(), to: end.toISOString()}
}

export function boardQuickQuery(people: BoardPeople, users: string[], me: string | undefined,
	deadline: BoardDeadline, range: {from: string, to: string} | null): string {
	const clauses: string[] = []
	const names = (people === 'me' ? [me ?? ''] : people === 'selected' ? users : []).filter(isSimpleUsername)
	if (people === 'none') clauses.push('assignees = ""')
	else if (names.length) clauses.push(`assignees in ${names.join(', ')}`)
	if (deadline === 'overdue') clauses.push('done = false', 'due_date > "0001-01-02T00:00:00Z"', 'due_date < now')
	if (deadline === 'today') clauses.push('due_date >= now/d', 'due_date < now/d+1d')
	if (deadline === 'week') clauses.push('due_date >= now/d', 'due_date < now/d+7d')
	if (deadline === 'none') clauses.push('due_date = "0001-01-01T00:00:00Z"')
	if (deadline === 'custom' && range) clauses.push(`due_date >= "${range.from}"`, `due_date < "${range.to}"`)
	return clauses.join(' && ')
}

export function combineBoardFilters(advanced: string, quick: string): string {
	return advanced && quick ? `(${advanced}) && (${quick})` : advanced || quick
}
