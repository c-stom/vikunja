import {test, expect} from '../../support/fixtures'
import {ProjectFactory} from '../../factories/project'
import {UserFactory} from '../../factories/user'
import {UserProjectFactory} from '../../factories/users_project'
import {TaskFactory} from '../../factories/task'
import {BucketFactory} from '../../factories/bucket'
import {TaskBucketFactory} from '../../factories/task_buckets'
import {TaskAssigneeFactory} from '../../factories/task_assignee'
import {createDefaultViews} from '../project/prepareProjects'

// The logged-in fixture user is employee 1; user 2 owns the project.
test('Employee can complete assigned work and edit a self-managed task', async ({authenticatedPage: page, apiContext, userToken}) => {
	await UserFactory.create(1, {id: 2, username: 'manager'}, false)
	await ProjectFactory.create(1, {owner_id: 2})
	await createDefaultViews(1)
	await UserProjectFactory.create(1, {project_id: 1, user_id: 1, permission: 3})
	await TaskFactory.create(1, {id: 1, title: 'Manager assigned', created_by_id: 2})
	await TaskAssigneeFactory.create(1, {task_id: 1, user_id: 1})
	await page.goto('/tasks/1')
	await expect(page.locator('.task-view h1')).not.toHaveAttribute('contenteditable', 'true')
	await expect(page.locator('.button--mark-done')).toBeVisible()
	await page.locator('.button--mark-done').click()
	await page.reload()
	await expect(page.locator('.button--mark-done')).toContainText('Mark as undone')
	const stored = await apiContext.get('tasks/1', {headers: {Authorization: `Bearer ${userToken}`}})
	expect((await stored.json()).done).toBe(true)
	const created = await apiContext.put('projects/1/tasks', {
		headers: {Authorization: `Bearer ${userToken}`},
		data: {title: 'My task'},
	})
	expect(created.ok()).toBe(true)
	const task = await created.json()
	expect(task.self_managed_by_id).toBe(1)
	expect(task.assignees.map((user: {id: number}) => user.id)).toEqual([1])
	await page.goto(`/tasks/${task.id}`)
	await expect(page.locator('.task-view h1')).toHaveAttribute('contenteditable', 'true')
	await page.locator('.task-view h1').fill('My edited task')
	await page.locator('.task-view h1').press('Tab')
	await expect.poll(async () => {
		const response = await apiContext.get(`tasks/${task.id}`, {headers: {Authorization: `Bearer ${userToken}`}})
		return (await response.json()).title
	}).toBe('My edited task')
	await page.reload()
	await expect(page.locator('.task-view h1')).toHaveText('My edited task')
})


test('Employee can move an assigned card but cannot configure buckets or drag other work', async ({authenticatedPage: page}) => {
 await UserFactory.create(1, {id: 2, username: 'manager'}, false)
 await ProjectFactory.create(1, {owner_id: 2})
 await createDefaultViews(1)
 await UserProjectFactory.create(1, {project_id: 1, user_id: 1, permission: 3})
 await BucketFactory.create(2, {project_view_id: 4, title: (i: number) => `Stage ${i}`, position: (i: number) => i * 100})
 await TaskFactory.create(1, {id: 1, title: 'Assigned card', created_by_id: 2})
 await TaskFactory.create(1, {id: 2, title: 'Other card', created_by_id: 2}, false)
 await TaskAssigneeFactory.create(1, {task_id: 1, user_id: 1})
 await TaskBucketFactory.create(1, {task_id: 1, bucket_id: 1, project_view_id: 4})
 await TaskBucketFactory.create(1, {task_id: 2, bucket_id: 1, project_view_id: 4}, false)
 await page.goto('/projects/1/4')
 await expect(page.locator('.bucket-header .dropdown.options')).toHaveCount(0)
 await expect(page.locator('.task-item.task-readonly')).toContainText('Other card')
 const assigned = page.locator('.kanban .tasks .task').filter({hasText: 'Assigned card'}).first()
 const target = page.locator('.kanban .bucket:nth-child(2) .tasks')
 await assigned.dragTo(target)
 await expect(target).toContainText('Assigned card')
 await page.reload()
 await expect(page.locator('.kanban .bucket:nth-child(2) .tasks')).toContainText('Assigned card')
 await expect(page.locator('.kanban .bucket:nth-child(1) .tasks')).toContainText('Other card')
})
