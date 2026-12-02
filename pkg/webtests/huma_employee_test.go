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

package webtests

import (
	"encoding/json"
	"fmt"
	"net/http"
	"testing"

	"code.vikunja.io/api/pkg/db"
	"code.vikunja.io/api/pkg/models"
	"github.com/stretchr/testify/require"
)

func TestEmployeeTaskV2(t *testing.T) {
	e, err := setupTestEnv()
	require.NoError(t, err)
	manager := humaTokenFor(t, &testuser1)
	employee := humaTokenFor(t, &testuser2)
	share := humaRequest(t, e, http.MethodPost, "/api/v2/projects/1/users", `{"username":"user2","permission":3}`, manager, "")
	require.Equal(t, http.StatusCreated, share.Code, share.Body.String())
	created := humaRequest(t, e, http.MethodPost, "/api/v2/projects/1/tasks", `{"title":"Employee task"}`, employee, "")
	require.Equal(t, http.StatusCreated, created.Code, created.Body.String())
	task := models.Task{}
	require.NoError(t, json.Unmarshal(created.Body.Bytes(), &task))
	require.Equal(t, int64(2), task.SelfManagedByID)
	require.Len(t, task.Assignees, 1)
	path := fmt.Sprintf("/api/v2/tasks/%d", task.ID)
	own := humaRequest(t, e, http.MethodPatch, path, `{"priority":5}`, employee, "application/merge-patch+json")
	require.Equal(t, http.StatusOK, own.Code, own.Body.String())
	shorthand := humaRequest(t, e, http.MethodPatch, path, `{priority: 4}`, employee, "application/merge-patch+shorthand")
	require.Equal(t, http.StatusOK, shorthand.Code, shorthand.Body.String())
	assignment := humaRequest(t, e, http.MethodPost, "/api/v2/tasks/1/assignees", `{"user_id":2}`, manager, "")
	require.Equal(t, http.StatusCreated, assignment.Code, assignment.Body.String())
	mixed := humaRequest(t, e, http.MethodPatch, "/api/v2/tasks/1", `{"done":true,"priority":5}`, employee, "application/merge-patch+json")
	require.Equal(t, http.StatusForbidden, mixed.Code, mixed.Body.String())
	db.AssertExists(t, "tasks", map[string]interface{}{"id": 1, "done": false}, false)
	status := humaRequest(t, e, http.MethodPatch, "/api/v2/tasks/1", `[{"op":"replace","path":"/done","value":true}]`, employee, "application/json-patch+json")
	require.Equal(t, http.StatusOK, status.Code, status.Body.String())
	db.AssertExists(t, "tasks", map[string]interface{}{"id": 1, "done": true}, false)
	moved := humaRequest(t, e, http.MethodPut, "/api/v2/projects/1/views/4/buckets/1/tasks", `{"task_id":1}`, employee, "")
	require.Equal(t, http.StatusOK, moved.Code, moved.Body.String())
	db.AssertExists(t, "task_buckets", map[string]interface{}{"task_id": 1, "bucket_id": 1, "project_view_id": 4}, false)
	otherMove := humaRequest(t, e, http.MethodPut, "/api/v2/projects/1/views/4/buckets/3/tasks", `{"task_id":2}`, employee, "")
	require.Equal(t, http.StatusForbidden, otherMove.Code, otherMove.Body.String())
	invalid := humaRequest(t, e, http.MethodPatch, "/api/v2/tasks/1", `{"reminders":[null]}`, employee, "application/merge-patch+json")
	require.Equal(t, http.StatusBadRequest, invalid.Code, invalid.Body.String())
	deleted := humaRequest(t, e, http.MethodDelete, "/api/v2/tasks/1", "", employee, "")
	require.Equal(t, http.StatusForbidden, deleted.Code, deleted.Body.String())
	delegated := humaRequest(t, e, http.MethodPost, "/api/v2/tasks/1/assignees", `{"user_id":1}`, employee, "")
	require.Equal(t, http.StatusForbidden, delegated.Code, delegated.Body.String())
}
