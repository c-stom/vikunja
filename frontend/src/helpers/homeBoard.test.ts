import {describe, expect, it, vi} from 'vitest'
import {resolveHomeBoard} from './homeBoard'

const settings = {home_project_id: 12, home_view_id: 48}
const project = () => ({is_archived: false, views: [{id: 48, view_kind: 'kanban' as const}]})

describe('home board destination', () => {
	it('uses the exact saved Kanban view', async () => {
		const load = vi.fn().mockResolvedValue(project())
		expect(await resolveHomeBoard(settings, load)).toEqual({
			name: 'project.view', params: {projectId: 12, viewId: 48}, replace: true,
		})
		expect(load).toHaveBeenCalledWith(12)
	})

	it.each([
		{home_project_id: null, home_view_id: null},
		{home_project_id: -1, home_view_id: 48},
		{home_project_id: 12, home_view_id: null},
		{home_project_id: 1.5, home_view_id: 48},
	])('ignores absent or invalid preferences: %o', async preference => {
		const load = vi.fn()
		expect(await resolveHomeBoard(preference, load)).toBeNull()
		expect(load).not.toHaveBeenCalled()
	})

	it('falls back when access is lost or the request fails', async () => {
		expect(await resolveHomeBoard(settings, vi.fn().mockRejectedValue(new Error('unavailable')))).toBeNull()
	})

	it('falls back when the selected view is deleted or no longer a board', async () => {
		for (const views of [[], [{id: 48, view_kind: 'list' as const}], [{id: 49, view_kind: 'kanban' as const}]]) {
			expect(await resolveHomeBoard(settings, async () => ({is_archived: false, views}))).toBeNull()
		}
	})

	it('falls back for an archived project', async () => {
		expect(await resolveHomeBoard(settings, async () => ({...project(), is_archived: true}))).toBeNull()
	})
})
