import {describe, expect, it} from 'vitest'
import {canCreateSimpleTask, chooseCreationProject, creationDay, creationDeadline} from './simpleTaskCreate'
import type {ProjectResponse} from '@/client/queries/projects'

const project = (id: number, permission = 2) => ({id, max_permission: permission, is_archived: false}) as ProjectResponse

describe('simple task creation', () => {
	it('uses a writable context before account defaults, skipping pseudo and read-only projects', () => {
		expect(chooseCreationProject([project(1), project(2), project(3, 0)], [-1, 3, 2, 1])?.id).toBe(2)
		expect(chooseCreationProject([project(1), project(2)], [])).toBeUndefined()
		expect(chooseCreationProject([project(1)], [])?.id).toBe(1)
		expect(canCreateSimpleTask(project(2, 3))).toBe(true)
		expect(canCreateSimpleTask({...project(1), is_archived: true})).toBe(false)
	})

	it('uses the account timezone for today, tomorrow and deadline time', () => {
		const now = new Date('2026-12-01T22:30:00Z')
		expect(creationDay('Europe/Moscow', false, now)).toBe('2026-12-02')
		expect(creationDay('Europe/Moscow', true, now)).toBe('2026-12-03')
		expect(creationDeadline('2026-12-02', 'Europe/Moscow')).toBe('2026-12-02T14:00:00.000Z')
		expect(creationDeadline('2026-12-02', 'Europe/Moscow', '09:30')).toBe('2026-12-02T06:30:00.000Z')
	})

	it('recalculates the offset across a daylight-saving boundary', () => {
		expect(creationDeadline('2026-03-07', 'America/New_York')).toBe('2026-03-07T22:00:00.000Z')
		expect(creationDeadline('2026-03-08', 'America/New_York')).toBe('2026-03-08T21:00:00.000Z')
	})

	it('supports no deadline and rejects invalid calendar dates', () => {
		expect(creationDeadline('', 'UTC')).toBeUndefined()
		expect(() => creationDeadline('2026-02-31', 'UTC')).toThrow('Invalid deadline')
	})
})
