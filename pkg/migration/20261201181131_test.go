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

package migration

import (
	"testing"

	"code.vikunja.io/api/pkg/db"
	"github.com/stretchr/testify/require"
)

type taskBeforeEmployee struct {
	ID        int64  `xorm:"bigint autoincr not null unique pk"`
	Title     string `xorm:"TEXT not null"`
	ProjectID int64  `xorm:"bigint INDEX not null unique(tasks_project_index)"`
	Index     int64  `xorm:"bigint not null default 0 unique(tasks_project_index)"`
}

func (taskBeforeEmployee) TableName() string { return "tasks" }
func TestTaskSelfManagementMigration(t *testing.T) {
	x, err := db.CreateTestEngine()
	require.NoError(t, err)
	require.NoError(t, x.DropTables(taskBeforeEmployee{}))
	t.Cleanup(func() { require.NoError(t, x.DropTables(taskBeforeEmployee{})) })
	require.NoError(t, x.Sync2(taskBeforeEmployee{}))
	_, err = x.Insert(&taskBeforeEmployee{ID: 1, Title: "Legacy", ProjectID: 1, Index: 1})
	require.NoError(t, err)
	before, err := x.DBMetas()
	require.NoError(t, err)
	require.NoError(t, partialSync(x, tasks20261201181131{}))
	after, err := x.DBMetas()
	require.NoError(t, err)
	for _, a := range after {
		if a.Name != "tasks" {
			continue
		}
		for _, b := range before {
			if b.Name != "tasks" {
				continue
			}
			for name, index := range b.Indexes {
				require.Equal(t, index, a.Indexes[name])
			}
		}
	}
	row := tasks20261201181131{}
	has, err := x.Table("tasks").Where("id = ?", 1).Get(&row)
	require.NoError(t, err)
	require.True(t, has)
	require.Zero(t, row.SelfManagedByID)
}
