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
	"time"

	"code.vikunja.io/api/pkg/db"
	"github.com/stretchr/testify/require"
)

func TestBoardEmptyFieldFilters(t *testing.T) {
	db.LoadAndAssertFixtures(t)
	s := db.NewSession()
	defer s.Close()
	dated := &Task{Title: "dated and assigned", ProjectID: 1, Index: 90001, DueDate: time.Date(2026, 12, 1, 12, 0, 0, 0, time.UTC)}
	undated := &Task{Title: "undated and unassigned", ProjectID: 1, Index: 90002}
	_, err := s.Insert(dated, undated)
	require.NoError(t, err)
	_, err = s.Insert(&TaskAssginee{TaskID: dated.ID, UserID: 1})
	require.NoError(t, err)
	for _, query := range []string{`assignees = ""`, `due_date = "0001-01-01T00:00:00Z"`, `assignees = "" && due_date = "0001-01-01T00:00:00Z"`} {
		t.Run(query, func(t *testing.T) {
			filters, err := getTaskFiltersFromFilterString(query, "Europe/Moscow")
			require.NoError(t, err)
			condition, err := convertFiltersToDBFilterCond(filters, false)
			require.NoError(t, err)
			tasks := []*Task{}
			require.NoError(t, s.In("tasks.id", dated.ID, undated.ID).Where(condition).Find(&tasks))
			require.Len(t, tasks, 1)
			require.Equal(t, undated.ID, tasks[0].ID)
		})
	}
}
