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
	"reflect"
	"strings"

	"code.vikunja.io/api/pkg/web"
	"github.com/asaskevich/govalidator"
	"github.com/danielgtaylor/shorthand/v2"
	jsonpatch "github.com/evanphx/json-patch/v5"
	"xorm.io/xorm"
)

// TaskPatch applies a partial mutation to the locked task, avoiding a stale GET/PUT merge.
type TaskPatch struct {
	TaskID      int64
	Patch       []byte
	ContentType string
	Prepare     func(*Task) error
	Unchanged   bool
	Task        *Task
	web.CRUDable
	web.Permissions
}

func (p *TaskPatch) CanUpdate(s *xorm.Session, a web.Auth) (bool, error) {
	return (&Task{ID: p.TaskID}).allowsTaskOperation(s, a, taskStatus)
}

func (p *TaskPatch) Update(s *xorm.Session, a web.Auth) error {
	tasks, views, err := lockViewsAndTasksForWrite(s, a, []int64{p.TaskID})
	if err != nil {
		return err
	}
	old := tasks[p.TaskID]
	full := old
	if err = addAssigneesToTasks(s, []int64{old.ID}, map[int64]*Task{old.ID: &full}); err != nil {
		return err
	}
	full.Reminders, err = getRemindersForTasks(s, []int64{old.ID})
	if err != nil {
		return err
	}
	full.IsFavorite, err = isFavorite(s, old.ID, a, FavoriteKindTask)
	if err != nil {
		return err
	}
	original, err := json.Marshal(full)
	if err != nil {
		return err
	}
	updated, err := p.applyPatch(original)
	if err != nil {
		return ErrInvalidTaskPatch{}
	}
	before := map[string]json.RawMessage{}
	after := map[string]json.RawMessage{}
	if json.Unmarshal(original, &before) != nil || json.Unmarshal(updated, &after) != nil || after == nil {
		return ErrInvalidTaskPatch{}
	}
	fields := []string{}
	writable := map[string]bool{}
	for _, name := range []string{"title", "description", "done", "due_date", "start_date", "end_date", "priority", "hex_color", "percent_done", "repeat_after", "repeat_mode", "is_favorite", "bucket_id", "project_id", "reminders", "cover_image_attachment_id", "assignees"} {
		writable[name] = true
	}
	for name, value := range after {
		if !taskPatchValuesEqual(value, before[name]) {
			if !writable[name] {
				return ErrInvalidTaskColumn{Column: name}
			}
			fields = append(fields, name)
		}
	}
	for name := range before {
		if _, exists := after[name]; !exists {
			if !writable[name] {
				return ErrInvalidTaskColumn{Column: name}
			}
			fields = append(fields, name)
		}
	}
	next := &Task{}
	if err = json.Unmarshal(updated, next); err != nil {
		return ErrInvalidTaskPatch{}
	}
	if err = validateTaskPatch(next); err != nil {
		return err
	}
	if p.Prepare != nil {
		if err = p.Prepare(next); err != nil {
			return err
		}
	}
	next.ID = p.TaskID
	if len(fields) > 0 {
		if err = next.updateSingleTaskInViews(s, a, fields, old, views); err != nil {
			return err
		}
	}
	if err = next.ReadOne(s, a); err != nil {
		return err
	}
	p.Unchanged = len(fields) == 0
	p.Task = next
	return nil
}

type ErrInvalidTaskPatch struct{}

func (ErrInvalidTaskPatch) Error() string { return "Invalid task patch" }
func (ErrInvalidTaskPatch) HTTPError() web.HTTPError {
	return web.HTTPError{HTTPCode: 400, Code: 0, Message: "Invalid task patch"}
}

func taskPatchValuesEqual(left, right json.RawMessage) bool {
	var a, b any
	if json.Unmarshal(left, &a) != nil || json.Unmarshal(right, &b) != nil {
		return false
	}
	return reflect.DeepEqual(a, b)
}

func validateTaskPatch(next *Task) error {
	if _, err := govalidator.ValidateStruct(next); err != nil {
		return ErrInvalidTaskPatch{}
	}
	for _, reminder := range next.Reminders {
		if reminder == nil {
			return ErrInvalidTaskPatch{}
		}
		if _, err := govalidator.ValidateStruct(reminder); err != nil {
			return ErrInvalidTaskPatch{}
		}
	}
	for _, assignee := range next.Assignees {
		if assignee == nil {
			return ErrInvalidTaskPatch{}
		}
	}

	return nil
}

func (p *TaskPatch) applyPatch(original []byte) ([]byte, error) {
	var updated []byte
	var err error
	switch strings.Split(p.ContentType, ";")[0] {
	case "application/json-patch+json":
		patch, decodeErr := jsonpatch.DecodePatch(p.Patch)
		if decodeErr != nil {
			return nil, ErrInvalidTaskPatch{}
		}
		updated, err = patch.Apply(original)
	case "application/merge-patch+json", "application/json", "":
		updated, err = jsonpatch.MergePatch(original, p.Patch)
	case "application/merge-patch+shorthand":
		var value any
		if err = json.Unmarshal(original, &value); err != nil {
			return nil, err
		}
		value, err = shorthand.Unmarshal(string(p.Patch), shorthand.ParseOptions{ForceStringKeys: true}, value)
		if err == nil {
			updated, err = json.Marshal(value)
		}
	default:
		return nil, ErrInvalidTaskPatch{}
	}

	return updated, err
}
