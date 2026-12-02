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
	"reflect"
	"time"

	"code.vikunja.io/api/pkg/user"
	"code.vikunja.io/api/pkg/web"
	"xorm.io/xorm"
)

type TaskCapabilities struct {
	Edit        bool `json:"edit" doc:"May edit task attributes."`
	Status      bool `json:"status" doc:"May change completion and Kanban placement."`
	Delete      bool `json:"delete" doc:"May soft-delete and duplicate this task."`
	Assign      bool `json:"assign" doc:"May change assignees."`
	Participate bool `json:"participate" doc:"May comment, react, attach files and manage reminders."`
	MoveProject bool `json:"move_project" doc:"May move this task to another writable project."`
}

type taskOperation int

const (
	taskEdit taskOperation = iota
	taskStatus
	taskParticipate
	taskAssign
	taskDelete
)

func (t *Task) taskCapabilities(s *xorm.Session, a web.Auth) (*TaskCapabilities, error) {
	c := &TaskCapabilities{}
	if t.Restricted {
		can, err := t.canReadVisibility(s, a)
		if err != nil || !can {
			return c, err
		}
	}
	p := &Project{ID: t.ProjectID}
	can, err := p.CanWrite(s, a)
	if err != nil {
		return c, err
	}
	if can {
		return &TaskCapabilities{
			Edit:        true,
			Status:      true,
			Delete:      true,
			Assign:      true,
			Participate: true,
			MoveProject: !t.Restricted,
		}, nil
	}
	if _, ok := a.(*user.User); !ok {
		return c, nil
	}
	can, permission, err := p.CanRead(s, a)
	if err != nil || !can || Permission(permission) != PermissionEmployee {
		return c, err
	}
	if err = p.CheckIsArchived(s); err != nil {
		return c, err
	}
	assignees := t.Assignees
	if !t.assigneesLoaded {
		loaded, err := getRawTaskAssigneesForTasks(s, []int64{t.ID})
		if err != nil {
			return c, err
		}
		assignees = make([]*user.User, 0, len(loaded))
		for _, u := range loaded {
			assignees = append(assignees, &u.User)
		}
	}
	for _, u := range assignees {
		if u.ID == a.GetID() {
			c.Status = true
			c.Participate = true
		}
	}
	c.Edit = c.Status && len(assignees) == 1 && t.SelfManagedByID == a.GetID()
	c.Delete = c.Edit
	return c, nil
}

func (t *Task) allowsTaskOperation(s *xorm.Session, a web.Auth, op taskOperation) (bool, error) {
	stored, err := getTaskByIDForAuth(s, a, t.ID)
	if err != nil {
		return false, err
	}
	return stored.allowsStoredTaskOperation(s, a, op)
}
func (t *Task) allowsStoredTaskOperation(s *xorm.Session, a web.Auth, op taskOperation) (bool, error) {
	c, err := t.taskCapabilities(s, a)
	if err != nil {
		return false, err
	}
	switch op {
	case taskEdit:
		return c.Edit, nil
	case taskStatus:
		return c.Status, nil
	case taskParticipate:
		return c.Participate, nil
	case taskAssign:
		return c.Assign, nil
	case taskDelete:
		return c.Delete, nil
	}
	return false, nil
}

// Validate client changes before recurrence and bucket synchronization derive additional writes.
func (t *Task) authorizeTaskChanges(s *xorm.Session, a web.Auth, old *Task, fields []string) error {
	c, err := old.taskCapabilities(s, a)
	if err != nil {
		return err
	}
	if c.Assign {
		if t.ProjectID != old.ProjectID {
			can, err := (&Project{ID: t.ProjectID}).CanWrite(s, a)
			if err != nil {
				return err
			}
			if !can {
				return ErrGenericForbidden{}
			}
		}
		t.SelfManagedByID = old.SelfManagedByID
		return nil
	}
	if !c.Status {
		return ErrGenericForbidden{}
	}
	if t.SelfManagedByID != 0 && t.SelfManagedByID != old.SelfManagedByID {
		return ErrGenericForbidden{}
	}
	t.SelfManagedByID = old.SelfManagedByID
	selected := map[string]bool{}
	for _, f := range fields {
		selected[f] = true
	}
	// These are the persisted client-editable task attributes; additions must opt in here.
	attrs := map[string][2]interface{}{
		"title":                     {t.Title, old.Title},
		"description":               {t.Description, old.Description},
		"due_date":                  {t.DueDate, old.DueDate},
		"start_date":                {t.StartDate, old.StartDate},
		"end_date":                  {t.EndDate, old.EndDate},
		"priority":                  {t.Priority, old.Priority},
		"hex_color":                 {t.HexColor, old.HexColor},
		"percent_done":              {t.PercentDone, old.PercentDone},
		"repeat_after":              {t.RepeatAfter, old.RepeatAfter},
		"repeat_mode":               {t.RepeatMode, old.RepeatMode},
		"cover_image_attachment_id": {t.CoverImageAttachmentID, old.CoverImageAttachmentID},
	}
	if !c.Edit {
		for name, pair := range attrs {
			if (len(fields) == 0 || selected[name]) && !taskAttributeEqual(pair[0], pair[1]) {
				return ErrGenericForbidden{}
			}
		}
	}
	if t.ProjectID != old.ProjectID {
		return ErrGenericForbidden{}
	}
	if len(fields) == 0 || selected["assignees"] {
		current, err := getRawTaskAssigneesForTasks(s, []int64{old.ID})
		if err != nil {
			return err
		}
		ids := map[int64]bool{}
		for _, u := range current {
			ids[u.ID] = true
		}
		if len(t.Assignees) != len(ids) {
			return ErrGenericForbidden{}
		}
		for _, u := range t.Assignees {
			if u == nil || !ids[u.ID] {
				return ErrGenericForbidden{}
			}
		}
	}
	return nil
}

func (t *Task) clearSelfManagement(s *xorm.Session) error {
	t.SelfManagedByID = 0
	_, err := s.ID(t.ID).Cols("self_managed_by_id").Update(t)
	return err
}

func initializeTaskOwnership(s *xorm.Session, a web.Auth, p *Project, tasks []*Task) (bool, error) {
	can, err := (&Task{ProjectID: p.ID}).CanCreate(s, a)
	if err != nil {
		return false, err
	}
	if !can {
		return false, ErrGenericForbidden{}
	}
	_, permission, err := p.CanRead(s, a)
	if err != nil {
		return false, err
	}
	employee := Permission(permission) == PermissionEmployee
	for _, task := range tasks {
		task.SelfManagedByID = 0
		if !employee {
			continue
		}
		if len(task.Assignees) > 1 {
			return false, ErrGenericForbidden{}
		}
		for _, u := range task.Assignees {
			if u == nil || u.ID != a.GetID() {
				return false, ErrGenericForbidden{}
			}
		}
		task.SelfManagedByID = a.GetID()
		task.Assignees = []*user.User{{ID: a.GetID()}}
	}
	return employee, nil
}

func taskAttributeEqual(left, right any) bool {
	if date, ok := left.(time.Time); ok {
		other, ok := right.(time.Time)
		return ok && date.Equal(other)
	}
	return reflect.DeepEqual(left, right)
}
