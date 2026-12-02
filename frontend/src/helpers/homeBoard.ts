import type {RouteLocationRaw} from 'vue-router'
import type {FrontendSettings} from '@/helpers/userSettings'
import type {ProjectResponse} from '@/client/queries/projects'

// Revalidate the saved destination: projects and views may have been removed,
// changed to another view kind, archived, or become inaccessible.
export async function resolveHomeBoard(
	settings: Pick<FrontendSettings, 'home_project_id' | 'home_view_id'>,
	loadProject: (id: number) => Promise<Pick<ProjectResponse, 'is_archived' | 'views'>>,
): Promise<RouteLocationRaw | null> {
	const projectId = settings.home_project_id
	const viewId = settings.home_view_id
	if (!Number.isSafeInteger(projectId) || !projectId || projectId < 1 ||
		!Number.isSafeInteger(viewId) || !viewId || viewId < 1) {
		return null
	}
	try {
		const project = await loadProject(projectId)
		if (project.is_archived || !project.views.some(view => view.id === viewId && view.view_kind === 'kanban')) {
			return null
		}
		return {name: 'project.view', params: {projectId, viewId}, replace: true}
	} catch {
		// Keep the app usable if the board is unavailable; leave the preference
		// intact so a temporary connection error does not erase it.
		return null
	}
}
