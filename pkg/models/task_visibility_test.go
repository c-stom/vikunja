// Vikunja is a to-do list application to facilitate your life.
// Copyright 2018-present Vikunja and contributors. All rights reserved.
//
// This program is free software: you can redistribute it and/or modify
// it under the terms of the GNU Affero General Public License as published by
// the Free Software Foundation, either version 3 of the License, or
// (at your option) any later version.
//
// This program is distributed in the hope that it will be useful,
// but WITHOUT ANY WARRANTY; without even the implied warranty of
// MERCHANTABILITY or FITNESS FOR A PARTICULAR PURPOSE.  See the
// GNU Affero General Public License for more details.
//
// You should have received a copy of the GNU Affero General Public License
// along with this program.  If not, see <https://www.gnu.org/licenses/>.

package models

import (
	"encoding/json"
	"testing"

	"code.vikunja.io/api/pkg/db"
	"code.vikunja.io/api/pkg/notifications"
	"code.vikunja.io/api/pkg/user"
	"github.com/stretchr/testify/require"
	"xorm.io/builder"
	"xorm.io/xorm"
)

func visibilityFixture(t *testing.T) (*xorm.Session, *Project, *Task) {
	t.Helper()
	db.LoadAndAssertFixtures(t)
	s := db.NewSession()
	t.Cleanup(func() { _ = s.Close() })
	p := &Project{Title: "Business"}
	require.NoError(t, p.Create(s, &user.User{ID: 1}))
	for _, share := range []*ProjectUser{
		{ProjectID: p.ID, UserID: 2, Permission: PermissionEmployee},
		{ProjectID: p.ID, UserID: 3, Permission: PermissionWrite},
		{ProjectID: p.ID, UserID: 4, Permission: PermissionAdmin},
	} {
		_, err := s.Insert(share)
		require.NoError(t, err)
	}
	task := &Task{Title: "Confidential", ProjectID: p.ID, Visibility: &TaskVisibility{Restricted: true, UserIDs: []int64{2, 2}}}
	require.NoError(t, task.Create(s, &user.User{ID: 1}))
	require.Equal(t, []int64{2}, task.Visibility.UserIDs, "the returned audience is canonical even with duplicate input")
	return s, p, task
}

func TestTaskVisibilityAuthorization(t *testing.T) {
	s, p, task := visibilityFixture(t)
	for _, id := range []int64{1, 2, 4} {
		can, _, err := (&Task{ID: task.ID}).CanRead(s, &user.User{ID: id})
		require.NoError(t, err)
		require.True(t, can)
	}
	_, _, err := (&Task{ID: task.ID}).CanRead(s, &user.User{ID: 3})
	require.True(t, IsErrTaskDoesNotExist(err))
	_, _, err = (&Task{ID: task.ID}).CanRead(s, &LinkSharing{ProjectID: p.ID, Permission: PermissionAdmin})
	require.True(t, IsErrTaskDoesNotExist(err))
	can, err := task.CanWrite(s, &user.User{ID: 2})
	require.NoError(t, err)
	require.False(t, can, "an audience grant is not assignment or edit permission")
	for _, id := range []int64{2, 3} {
		v := &TaskVisibility{TaskID: task.ID}
		allowed, err := v.CanUpdate(s, &user.User{ID: id})
		if id == 3 {
			require.True(t, IsErrTaskDoesNotExist(err))
		} else {
			require.NoError(t, err)
		}
		require.False(t, allowed)
	}
	v := &TaskVisibility{TaskID: task.ID}
	require.NoError(t, v.ReadOne(s, &user.User{ID: 4}))
	require.Equal(t, []int64{2}, v.UserIDs)
	require.Len(t, v.Users, 1)
	require.NotEmpty(t, v.Users[0].Username)
	// Raw read-only metadata cannot widen visibility through a normal update.
	edit := &Task{ID: task.ID, Title: "Changed", ProjectID: p.ID}
	require.NoError(t, edit.Update(s, &user.User{ID: 1}))
	stored, err := GetTaskSimple(s, &Task{ID: task.ID})
	require.NoError(t, err)
	require.True(t, stored.Restricted)
}

func TestTaskVisibilityDynamicGroups(t *testing.T) {
	s, p, task := visibilityFixture(t)
	v := &TaskVisibility{TaskID: task.ID, Restricted: true, TeamIDs: []int64{1}}
	require.NoError(t, v.Update(s, &user.User{ID: 1}))
	can, _, err := (&Task{ID: task.ID}).CanRead(s, &user.User{ID: 2})
	require.NoError(t, err)
	require.True(t, can)
	_, err = s.Insert(&TeamMember{TeamID: 1, UserID: 3})
	require.NoError(t, err)
	can, _, err = (&Task{ID: task.ID}).CanRead(s, &user.User{ID: 3})
	require.NoError(t, err)
	require.True(t, can)
	_, err = s.Where("team_id = ? AND user_id = ?", 1, 2).Delete(&TeamMember{})
	require.NoError(t, err)
	_, _, err = (&Task{ID: task.ID}).CanRead(s, &user.User{ID: 2})
	require.True(t, IsErrTaskDoesNotExist(err))
	// A team audience alone does not grant project access.
	_, err = s.Insert(&TeamMember{TeamID: 1, UserID: 5})
	require.NoError(t, err)
	_, _, err = (&Task{ID: task.ID}).CanRead(s, &user.User{ID: 5})
	require.True(t, IsErrTaskDoesNotExist(err))
	// A direct grant survives leaving the team.
	v.UserIDs = []int64{2}
	require.NoError(t, v.Update(s, &user.User{ID: 1}))
	can, _, err = (&Task{ID: task.ID}).CanRead(s, &user.User{ID: 2})
	require.NoError(t, err)
	require.True(t, can)
	_, err = s.Where("project_id = ? AND user_id = ?", p.ID, 2).Delete(&ProjectUser{})
	require.NoError(t, err)
	db.Forget(s, "project-access-2")
	_, _, err = (&Task{ID: task.ID}).CanRead(s, &user.User{ID: 2})
	require.True(t, IsErrTaskDoesNotExist(err))
}

func TestTaskVisibilityQueriesAndSecondaryData(t *testing.T) {
	s, p, hidden := visibilityFixture(t)
	public := &Task{Title: "Public", ProjectID: p.ID}
	require.NoError(t, public.Create(s, &user.User{ID: 1}))
	require.NoError(t, (&TaskRelation{TaskID: public.ID, OtherTaskID: hidden.ID, RelationKind: RelationKindRelated}).Create(s, &user.User{ID: 1}))
	viewer := &user.User{ID: 3}
	collection := &TaskCollection{ProjectID: p.ID}
	result, count, total, err := collection.ReadAll(s, viewer, "", 1, 1)
	require.NoError(t, err)
	require.Equal(t, 1, count)
	require.EqualValues(t, 1, total)
	require.Equal(t, public.ID, result.([]*Task)[0].ID)
	collection.Search = hidden.Title
	_, count, total, err = collection.ReadAll(s, viewer, hidden.Title, 1, 10)
	require.NoError(t, err)
	require.Zero(t, count)
	require.Zero(t, total)
	loaded := &Task{ID: public.ID}
	require.NoError(t, loaded.ReadOne(s, viewer))
	require.Empty(t, loaded.RelatedTasks)
	require.True(t, IsErrTaskDoesNotExist((&Task{ID: hidden.ID}).ReadOne(s, viewer)))
	// Attachment, subscription, and UID lookup paths must honor the same policy.
	can, _, err := (&TaskAttachment{TaskID: hidden.ID}).CanRead(s, viewer)
	require.True(t, IsErrTaskDoesNotExist(err))
	require.False(t, can)
	tasks, err := GetTasksByUIDs(s, []string{hidden.UID, public.UID}, viewer)
	require.NoError(t, err)
	require.Len(t, tasks, 1)
	cond, err := readableTasksCond(s, viewer)
	require.NoError(t, err)
	n, err := s.Where(builder.And(cond, builder.Eq{"tasks.project_id": p.ID})).Count(&Task{})
	require.NoError(t, err)
	require.EqualValues(t, 1, n)
}

func TestTaskVisibilityNotificationsAndTrash(t *testing.T) {
	s, _, task := visibilityFixture(t)
	for _, id := range []int64{2, 3} {
		n := &TaskCreatedNotification{Task: task}
		can, err := n.CanNotify(s, id)
		require.NoError(t, err)
		require.Equal(t, id == 2, can)
		payload, err := json.Marshal(n)
		require.NoError(t, err)
		_, err = s.Insert(&notifications.DatabaseNotification{NotifiableID: id, TaskID: task.ID, ProjectID: task.ProjectID, Name: n.Name(), Notification: json.RawMessage(payload)})
		require.NoError(t, err)
		filter, err := NotificationProjectFilter(s, &user.User{ID: id})
		require.NoError(t, err)
		_, _, total, err := notifications.GetNotificationsForUser(s, id, builder.And(filter, builder.Eq{"notifications.task_id": task.ID}), 100, 0)
		require.NoError(t, err)
		if id == 3 {
			require.Zero(t, total)
		} else {
			require.Positive(t, total)
		}
	}
	require.NoError(t, task.Delete(s, &user.User{ID: 1}))
	_, _, err := (&Task{ID: task.ID}).CanRead(s, &user.User{ID: 3})
	require.True(t, IsErrTaskDoesNotExist(err))
	_, _, err = (&Task{ID: task.ID}).CanRead(s, &user.User{ID: 2})
	require.True(t, IsErrTaskIsInTrash(err))
}

func TestTaskVisibilityAssignmentsAndCopies(t *testing.T) {
	s, p, task := visibilityFixture(t)
	owner := &user.User{ID: 1}
	require.NoError(t, (&TaskAssginee{TaskID: task.ID, UserID: 3}).Create(s, owner))
	can, _, err := (&Task{ID: task.ID}).CanRead(s, &user.User{ID: 3})
	require.NoError(t, err)
	require.True(t, can)
	// An audience replacement cannot leave a responsible person without access.
	v := &TaskVisibility{TaskID: task.ID, Restricted: true, UserIDs: []int64{2}}
	require.Error(t, v.Update(s, owner))
	duplicate := &TaskDuplicate{TaskID: task.ID}
	require.NoError(t, duplicate.Create(s, owner))
	require.True(t, duplicate.Task.Restricted)
	can, _, err = (&Task{ID: duplicate.Task.ID}).CanRead(s, &user.User{ID: 3})
	require.NoError(t, err)
	require.True(t, can)
	_, _, err = (&Task{ID: duplicate.Task.ID}).CanRead(s, &user.User{ID: 5})
	require.True(t, IsErrTaskDoesNotExist(err))
	move := &Task{ID: task.ID, ProjectID: p.ID + 1}
	require.Error(t, move.Update(s, owner))
}

func TestTaskVisibilityInheritedAccessAndSubtasks(t *testing.T) {
	s, p, _ := visibilityFixture(t)
	owner := &user.User{ID: 1}
	childProject := &Project{Title: "Child", ParentProjectID: &p.ID}
	require.NoError(t, childProject.Create(s, owner))
	parent := &Task{Title: "Hidden parent", ProjectID: childProject.ID, Visibility: &TaskVisibility{Restricted: true, UserIDs: []int64{2}}}
	require.NoError(t, parent.Create(s, owner))
	can, _, err := (&Task{ID: parent.ID}).CanRead(s, &user.User{ID: 4})
	require.NoError(t, err)
	require.True(t, can, "inherited project administrators can read restricted tasks")
	can, _, err = (&Task{ID: parent.ID}).CanRead(s, &user.User{ID: 2})
	require.NoError(t, err)
	require.True(t, can, "direct task grants work with inherited project membership")
	child := &Task{Title: "Visible child", ProjectID: childProject.ID}
	require.NoError(t, child.Create(s, owner))
	require.NoError(t, (&TaskRelation{TaskID: child.ID, OtherTaskID: parent.ID, RelationKind: RelationKindParenttask}).Create(s, owner))
	collection := &TaskCollection{ProjectID: childProject.ID, Expand: []TaskCollectionExpandable{TaskCollectionExpandSubtasks}}
	result, count, total, err := collection.ReadAll(s, &user.User{ID: 3}, "", 1, 10)
	require.NoError(t, err)
	require.Equal(t, 1, count)
	require.EqualValues(t, 1, total)
	require.Equal(t, child.ID, result.([]*Task)[0].ID, "a hidden parent must not hide a visible child")
}
