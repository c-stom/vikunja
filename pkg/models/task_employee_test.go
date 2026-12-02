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
	"testing"

	"code.vikunja.io/api/pkg/db"
	"code.vikunja.io/api/pkg/user"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestEmployeeTaskAuthorization(t *testing.T) {
	db.LoadAndAssertFixtures(t)
	s := db.NewSession()
	defer s.Close()
	actor := &user.User{ID: 2}
	_, err := s.Insert(&ProjectUser{ProjectID: 1, UserID: 2, Permission: PermissionEmployee})
	require.NoError(t, err)
	personal := &Task{ProjectID: 1, Title: "Employee personal task"}
	can, err := personal.CanCreate(s, actor)
	require.NoError(t, err)
	require.True(t, can)
	require.NoError(t, personal.Create(s, actor))
	assert.Equal(t, actor.ID, personal.SelfManagedByID)
	require.Len(t, personal.Assignees, 1)
	assert.Equal(t, actor.ID, personal.Assignees[0].ID)
	c, err := personal.taskCapabilities(s, actor)
	require.NoError(t, err)
	assert.True(t, c.Edit)
	assert.True(t, c.Delete)
	assert.True(t, c.Status)
	assert.False(t, c.Assign)
	assert.False(t, c.MoveProject)
	old, err := GetTaskByIDSimple(s, personal.ID)
	require.NoError(t, err)
	changed := old
	changed.Title = "Own edit"
	require.NoError(t, changed.authorizeTaskChanges(s, actor, &old, []string{"title"}))
	controlled := &Task{ProjectID: 1, Title: "Manager assignment", Assignees: []*user.User{actor}}
	require.NoError(t, controlled.Create(s, &user.User{ID: 1}))
	old, err = GetTaskByIDSimple(s, controlled.ID)
	require.NoError(t, err)
	c, err = old.taskCapabilities(s, actor)
	require.NoError(t, err)
	assert.True(t, c.Status)
	assert.True(t, c.Participate)
	assert.False(t, c.Edit)
	assert.False(t, c.Delete)
	changed = old
	changed.Done = true
	require.NoError(t, changed.authorizeTaskChanges(s, actor, &old, []string{"done"}))
	changed.Priority = 5
	require.Error(t, changed.authorizeTaskChanges(s, actor, &old, []string{"done", "priority"}))
	can, err = controlled.CanDelete(s, actor)
	require.NoError(t, err)
	assert.False(t, can)
	unrelated := &Task{ProjectID: 1, Title: "Someone else's task"}
	require.NoError(t, unrelated.Create(s, &user.User{ID: 1}))
	c, err = unrelated.taskCapabilities(s, actor)
	require.NoError(t, err)
	assert.False(t, c.Status)
	assert.False(t, c.Participate)
	forbidden := &Task{ProjectID: 1, Title: "Delegation", Assignees: []*user.User{{ID: 1}}}
	require.Error(t, forbidden.Create(s, actor))
}

func TestEmployeePermissionRanking(t *testing.T) {
	db.LoadAndAssertFixtures(t)
	s := db.NewSession()
	defer s.Close()
	_, err := s.Insert(&ProjectUser{ProjectID: 6, UserID: 1, Permission: PermissionEmployee})
	require.NoError(t, err)
	access, err := getProjectAccessForUser(s, 1)
	require.NoError(t, err)
	permission, has := access.permission(6)
	require.True(t, has)
	assert.Equal(t, PermissionEmployee, permission)
	p := &Project{ID: 6}
	can, err := p.CanWrite(s, &user.User{ID: 1})
	require.NoError(t, err)
	assert.False(t, can)
	assert.Less(t, PermissionEmployee.rank(), PermissionWrite.rank())
	assert.Less(t, PermissionWrite.rank(), PermissionAdmin.rank())
}

func TestEmployeeAttributeMatrix(t *testing.T) {
	db.LoadAndAssertFixtures(t)
	s := db.NewSession()
	defer s.Close()
	actor := &user.User{ID: 2}
	manager := &user.User{ID: 1}
	_, err := s.Insert(&ProjectUser{ProjectID: 1, UserID: actor.ID, Permission: PermissionEmployee})
	require.NoError(t, err)
	own := &Task{ProjectID: 1, Title: "Self-managed"}
	require.NoError(t, own.Create(s, actor))
	assigned := &Task{ProjectID: 1, Title: "Controlled", Assignees: []*user.User{actor}}
	require.NoError(t, assigned.Create(s, manager))
	other := &Task{ProjectID: 1, Title: "Other"}
	require.NoError(t, other.Create(s, manager))
	changes := []struct {
		name   string
		change func(*Task)
	}{
		{"title", func(t *Task) { t.Title = "changed" }},
		{"description", func(t *Task) { t.Description = "changed" }},
		{"priority", func(t *Task) { t.Priority = 5 }},
		{"percent_done", func(t *Task) { t.PercentDone = 0.5 }},
		{"hex_color", func(t *Task) { t.HexColor = "123456" }},
		{"repeat_after", func(t *Task) { t.RepeatAfter = 86400 }},
		{"repeat_mode", func(t *Task) { t.RepeatMode = TaskRepeatModeMonth }},
		{"cover_image_attachment_id", func(t *Task) { t.CoverImageAttachmentID = 99 }},
		{"done", func(t *Task) { t.Done = true }},
	}
	for _, task := range []*Task{own, assigned, other} {
		old, err := GetTaskByIDSimple(s, task.ID)
		require.NoError(t, err)
		for _, change := range changes {
			t.Run(task.Title+"/"+change.name, func(t *testing.T) {
				next := old
				change.change(&next)
				err := next.authorizeTaskChanges(s, actor, &old, []string{change.name})
				if task.ID == own.ID || task.ID == assigned.ID && change.name == "done" {
					require.NoError(t, err)
				} else {
					require.Error(t, err)
				}
				next = old
				change.change(&next)
				require.NoError(t, next.authorizeTaskChanges(s, manager, &old, []string{change.name}))
			})
		}
		can, _, err := task.CanRead(s, actor)
		require.NoError(t, err)
		require.True(t, can)
		can, err = task.CanDelete(s, actor)
		require.NoError(t, err)
		assert.Equal(t, task.ID == own.ID, can)
	}
}

func TestEmployeeManagementTakeover(t *testing.T) {
	db.LoadAndAssertFixtures(t)
	s := db.NewSession()
	defer s.Close()
	employee := &user.User{ID: 2}
	manager := &user.User{ID: 1}
	_, err := s.Insert(&ProjectUser{ProjectID: 1, UserID: employee.ID, Permission: PermissionEmployee})
	require.NoError(t, err)
	task := &Task{Title: "Personal", ProjectID: 1}
	require.NoError(t, task.Create(s, employee))
	edit := &BulkTask{TaskIDs: []int64{task.ID}, Fields: []string{"title"}, Values: &Task{Title: "Manager correction"}}
	require.NoError(t, edit.Update(s, manager))
	stored, err := GetTaskByIDSimple(s, task.ID)
	require.NoError(t, err)
	assert.Equal(t, employee.ID, stored.SelfManagedByID)
	require.NoError(t, (&TaskAssginee{TaskID: task.ID, UserID: manager.ID}).Delete(s, manager))
	unchanged, err := GetTaskByIDSimple(s, task.ID)
	require.NoError(t, err)
	require.Equal(t, employee.ID, unchanged.SelfManagedByID, "a no-op unassignment must not transfer control")
	assignment := &BulkAssignees{TaskID: task.ID, Assignees: []*user.User{manager}}
	require.NoError(t, assignment.Create(s, manager))
	assignment.Assignees = []*user.User{employee}
	require.NoError(t, assignment.Create(s, manager))
	stored, err = GetTaskByIDSimple(s, task.ID)
	require.NoError(t, err)
	require.Zero(t, stored.SelfManagedByID)
	c, err := stored.taskCapabilities(s, employee)
	require.NoError(t, err)
	require.True(t, c.Status)
	require.False(t, c.Edit)
	require.False(t, c.Delete)
}

func TestEmployeeSharedLabel(t *testing.T) {
	db.LoadAndAssertFixtures(t)
	s := db.NewSession()
	defer s.Close()
	actor := &user.User{ID: 2}
	_, err := s.Insert(&ProjectUser{ProjectID: 1, UserID: actor.ID, Permission: PermissionEmployee})
	require.NoError(t, err)
	label := &Label{Title: "Employee label"}
	require.NoError(t, label.Create(s, actor))
	can, err := label.CanUpdate(s, actor)
	require.NoError(t, err)
	require.True(t, can)
	_, err = s.Insert(&LabelTask{TaskID: 1, LabelID: label.ID})
	require.NoError(t, err)
	can, err = label.CanUpdate(s, actor)
	require.NoError(t, err)
	require.False(t, can)
	can, err = label.CanDelete(s, actor)
	require.NoError(t, err)
	require.False(t, can)
	can, permission, err := label.CanRead(s, actor)
	require.NoError(t, err)
	require.True(t, can)
	require.Equal(t, int(PermissionRead), permission)
}

func TestEmployeeRecurringCompletion(t *testing.T) {
	db.LoadAndAssertFixtures(t)
	s := db.NewSession()
	defer s.Close()
	actor := &user.User{ID: 2}
	_, err := s.Insert(&ProjectUser{ProjectID: 1, UserID: 2, Permission: PermissionEmployee})
	require.NoError(t, err)
	task := &Task{ProjectID: 1, Title: "Recurring assigned work", RepeatAfter: 86400, Assignees: []*user.User{actor}}
	require.NoError(t, task.Create(s, &user.User{ID: 1}))
	update := &BulkTask{TaskIDs: []int64{task.ID}, Fields: []string{"done"}, Values: &Task{Done: true}}
	require.NoError(t, update.Update(s, actor))
	stored, err := GetTaskByIDSimple(s, task.ID)
	require.NoError(t, err)
	require.False(t, stored.Done)
	require.Zero(t, stored.SelfManagedByID)
	require.Equal(t, int64(86400), stored.RepeatAfter)
}
