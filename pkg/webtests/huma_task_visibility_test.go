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
	"code.vikunja.io/api/pkg/user"
	"github.com/stretchr/testify/require"
)

func TestHumaTaskVisibility(t *testing.T) {
	e, err := setupTestEnv()
	require.NoError(t, err)
	owner := humaTokenFor(t, &testuser1)
	other := humaTokenFor(t, &testuser2)
	s := db.NewSession()
	_, err = s.Insert(&models.ProjectUser{ProjectID: 1, UserID: 2, Permission: models.PermissionEmployee})
	require.NoError(t, err)
	require.NoError(t, s.Commit())
	require.NoError(t, s.Close())
	create := humaRequest(t, e, http.MethodPost, "/api/v2/projects/1/tasks", `{"title":"Private via API","visibility":{"restricted":true,"user_ids":[2],"team_ids":[]}}`, owner, "")
	require.Equal(t, http.StatusCreated, create.Code, create.Body.String())
	var task models.Task
	require.NoError(t, json.Unmarshal(create.Body.Bytes(), &task))
	require.Positive(t, task.ID)
	require.True(t, task.Restricted)
	path := fmt.Sprintf("/api/v2/tasks/%d/visibility", task.ID)
	read := humaRequest(t, e, http.MethodGet, path, "", owner, "")
	require.Equal(t, http.StatusOK, read.Code, read.Body.String())
	require.Equal(t, http.StatusOK, humaRequest(t, e, http.MethodGet, fmt.Sprintf("/api/v2/tasks/%d", task.ID), "", other, "").Code)
	require.Equal(t, http.StatusForbidden, humaRequest(t, e, http.MethodPut, path, `{"restricted":false,"user_ids":[],"team_ids":[]}`, other, "").Code)
	update := humaRequest(t, e, http.MethodPut, path, `{"restricted":true,"user_ids":[],"team_ids":[]}`, owner, "")
	require.Equal(t, http.StatusOK, update.Code, update.Body.String())
	require.Equal(t, http.StatusNotFound, humaRequest(t, e, http.MethodGet, fmt.Sprintf("/api/v2/tasks/%d", task.ID), "", other, "").Code)
	// Legacy v1 reads use the same model authorization.
	require.Equal(t, http.StatusNotFound, humaRequest(t, e, http.MethodGet, fmt.Sprintf("/api/v1/tasks/%d", task.ID), "", other, "").Code)
	patch := humaRequest(t, e, http.MethodPatch, path, `{"restricted":false}`, owner, "application/merge-patch+json")
	require.Equal(t, http.StatusOK, patch.Code, patch.Body.String())
	require.Equal(t, http.StatusOK, humaRequest(t, e, http.MethodGet, fmt.Sprintf("/api/v2/tasks/%d", task.ID), "", other, "").Code)
}

func TestHumaTaskCreateAtomicAudienceAndAssignees(t *testing.T) {
	e, err := setupTestEnv()
	require.NoError(t, err)
	owner := humaTokenFor(t, &testuser1)
	s := db.NewSession()
	for _, id := range []int64{2, 3} {
		_, err = s.Insert(&models.ProjectUser{ProjectID: 1, UserID: id, Permission: models.PermissionEmployee})
		require.NoError(t, err)
	}
	require.NoError(t, s.Commit())
	require.NoError(t, s.Close())
	rec := humaRequest(t, e, http.MethodPost, "/api/v2/projects/1/tasks", `{"title":"tomorrow +IT @anna","due_date":"2026-12-03T14:00:00Z","assignees":[{"id":2}],"visibility":{"restricted":true,"user_ids":[],"team_ids":[]}}`, owner, "")
	require.Equal(t, http.StatusCreated, rec.Code, rec.Body.String())
	var task models.Task
	require.NoError(t, json.Unmarshal(rec.Body.Bytes(), &task))
	require.Equal(t, "tomorrow +IT @anna", task.Title)
	require.True(t, task.Restricted)
	require.Len(t, task.Assignees, 1)
	require.EqualValues(t, 2, task.Assignees[0].ID)
	require.Equal(t, http.StatusOK, humaRequest(t, e, http.MethodGet, fmt.Sprintf("/api/v2/tasks/%d", task.ID), "", humaTokenFor(t, &testuser2), "").Code)
	require.Equal(t, http.StatusNotFound, humaRequest(t, e, http.MethodGet, fmt.Sprintf("/api/v2/tasks/%d", task.ID), "", humaTokenFor(t, &user.User{ID: 3, Username: "user3", Issuer: "local"}), "").Code)
	failed := humaRequest(t, e, http.MethodPost, "/api/v2/projects/1/tasks", `{"title":"Must roll back atomic creation","assignees":[{"id":999999}],"visibility":{"restricted":true}}`, owner, "")
	require.Equal(t, http.StatusNotFound, failed.Code, failed.Body.String())
	verify := db.NewSession()
	defer verify.Close()
	count, err := verify.Where("title = ?", "Must roll back atomic creation").Count(&models.Task{})
	require.NoError(t, err)
	require.Zero(t, count)
}
