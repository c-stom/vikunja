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

package migration

import (
	"testing"

	"code.vikunja.io/api/pkg/db"
	"github.com/stretchr/testify/require"
)

type notificationBeforeTaskVisibility struct {
	ID           int64  `xorm:"bigint autoincr not null unique pk"`
	Name         string `xorm:"varchar(250) index not null"`
	Notification string `xorm:"TEXT not null"`
}

func (notificationBeforeTaskVisibility) TableName() string { return "notifications" }

func TestTaskVisibilityMigration(t *testing.T) {
	x, err := db.CreateTestEngine()
	require.NoError(t, err)
	beans := []any{taskBeforeEmployee{}, notificationBeforeTaskVisibility{}, taskVisibilityUsers20261202140143{}, taskVisibilityTeams20261202140143{}}
	require.NoError(t, x.DropTables(beans...))
	t.Cleanup(func() { require.NoError(t, x.DropTables(beans...)) })
	require.NoError(t, x.Sync2(taskBeforeEmployee{}, notificationBeforeTaskVisibility{}))
	_, err = x.Insert(&taskBeforeEmployee{ID: 1, Title: "Legacy", ProjectID: 1, Index: 1})
	require.NoError(t, err)
	for _, row := range []notificationBeforeTaskVisibility{
		{ID: 1, Name: "task.created", Notification: `{"task":{"id":1}}`},
		{ID: 2, Name: "task.comment", Notification: `{}`},
		{ID: 3, Name: "team.member.added", Notification: `{}`},
	} {
		_, err = x.Insert(&row)
		require.NoError(t, err)
	}
	before, err := x.DBMetas()
	require.NoError(t, err)
	for _, m := range migrations {
		if m.ID == "20261202140143" {
			require.NoError(t, m.Migrate(x))
		}
	}
	after, err := x.DBMetas()
	require.NoError(t, err)
	for _, old := range before {
		for _, fresh := range after {
			if old.Name == fresh.Name {
				for name, index := range old.Indexes {
					require.Equal(t, index, fresh.Indexes[name])
				}
			}
		}
	}
	legacy := tasks20261202140143{}
	has, err := x.Table("tasks").Where("id = ?", 1).Get(&legacy)
	require.NoError(t, err)
	require.True(t, has)
	require.False(t, legacy.Restricted)
	for id, want := range map[int64]int64{1: 1, 2: -1, 3: 0} {
		row := notifications20261202140143{}
		has, err = x.Table("notifications").Where("id = ?", id).Get(&row)
		require.NoError(t, err)
		require.True(t, has)
		require.Equal(t, want, row.TaskID)
	}
}
