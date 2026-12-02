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
	"code.vikunja.io/api/pkg/web"
	"xorm.io/xorm"
)

// CanDelete checks if a user can delete a task relation
func (rel *TaskRelation) CanDelete(s *xorm.Session, a web.Auth) (bool, error) {
	// A user can delete a relation if it can update the base task
	baseTask := &Task{ID: rel.TaskID}
	can, err := baseTask.CanWrite(s, a)
	if err != nil || !can {
		return false, err
	}

	// Deletion also changes the other task's relation set.
	otherTask := &Task{ID: rel.OtherTaskID}
	return rel.canAccessOtherTask(s, a, otherTask)
}

// CanCreate checks if a user can create a new relation between two relations
func (rel *TaskRelation) CanCreate(s *xorm.Session, a web.Auth) (bool, error) {
	// Check if the relation kind is valid
	if !rel.RelationKind.isValid() {
		return false, ErrInvalidRelationKind{Kind: rel.RelationKind}
	}

	// Needs have write access to the base task and at least read access to the other task
	baseTask := &Task{ID: rel.TaskID}
	has, err := baseTask.CanWrite(s, a)
	if err != nil || !has {
		return false, err
	}

	// We explicitly don't check if the two tasks are on the same project.
	otherTask := &Task{ID: rel.OtherTaskID}
	return rel.canAccessOtherTask(s, a, otherTask)
}

func (rel *TaskRelation) canAccessOtherTask(s *xorm.Session, a web.Auth, other *Task) (bool, error) {
	base, err := getTaskByIDForAuth(s, a, rel.TaskID)
	if err != nil {
		return false, err
	}
	capabilities, err := base.taskCapabilities(s, a)
	if err != nil {
		return false, err
	}
	if !capabilities.Assign {
		return other.CanWrite(s, a)
	}
	can, _, err := other.CanRead(s, a)
	return can, err
}
