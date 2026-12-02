import {describe, expect, it} from 'vitest'
import {boardDateRange, boardQuickQuery, combineBoardFilters, readBoardUsers, readBoardDeadline, readBoardPeople} from './boardFilters'

describe('everyday board filters', () => {
	it('combines multiple people with OR and deadline with AND without changing advanced grouping', () => {
		const quick = boardQuickQuery('selected', ['anna', 'ivan'], undefined, 'today', null)
		expect(quick).toBe('assignees in anna, ivan && due_date >= now/d && due_date < now/d+1d')
		expect(combineBoardFilters('priority = 1 || priority = 2', quick)).toBe(`(priority = 1 || priority = 2) && (${quick})`)
	})
	it('overdue excludes undated and completed work, while today does not exclude completed work', () => {
		expect(boardQuickQuery('any', [], undefined, 'overdue', null)).toContain('done = false && due_date > "0001-01-02T00:00:00Z"')
		expect(boardQuickQuery('me', [], 'anna', 'today', null)).not.toContain('done')
	})
	it('uses explicit empty conditions without globally including nulls', () => {
		expect(boardQuickQuery('none', [], undefined, 'none', null)).toBe('assignees = "" && due_date = "0001-01-01T00:00:00Z"')
	})
	it('restores URL selections and rejects unsafe usernames and unsupported modes', () => {
		expect(readBoardUsers('["anna", "a||b", "anna", 5, "ivan"]')).toEqual(['anna', 'ivan'])
		expect(readBoardUsers('broken')).toEqual([])
		expect(readBoardDeadline('bad')).toBe('any')
		expect(readBoardPeople('none')).toBe('none')
	})
	it('uses half-open local midnight boundaries across spring DST', () => {
		expect(boardDateRange('2026-03-29', '2026-03-29', 'Europe/Berlin')).toEqual({from: '2026-03-28T23:00:00.000Z', to: '2026-03-29T22:00:00.000Z'})
	})
	it('uses half-open local midnight boundaries across autumn DST', () => {
		expect(boardDateRange('2026-10-25', '2026-10-25', 'Europe/Berlin')).toEqual({from: '2026-10-24T22:00:00.000Z', to: '2026-10-25T23:00:00.000Z'})
	})
	it('rejects invalid and reversed ranges instead of normalizing a different date', () => {
		expect(boardDateRange('2026-02-30', '2026-03-01', 'Europe/Moscow')).toBeNull()
		expect(boardDateRange('2026-04-02', '2026-04-01', 'Europe/Moscow')).toBeNull()
		expect(boardQuickQuery('any', [], undefined, 'custom', null)).toBe('')
	})
})
