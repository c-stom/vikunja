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
	"encoding/json"

	"src.techknowlogick.com/xormigrate"
	"xorm.io/xorm"
)

type tasks20261202140143 struct {
	Restricted bool `xorm:"not null default false"`
}

func (tasks20261202140143) TableName() string { return "tasks" }

type taskVisibilityUsers20261202140143 struct {
	ID     int64 `xorm:"bigint autoincr not null unique pk"`
	TaskID int64 `xorm:"bigint not null unique(task_visibility_user) index"`
	UserID int64 `xorm:"bigint not null unique(task_visibility_user) index"`
}

func (taskVisibilityUsers20261202140143) TableName() string { return "task_visibility_users" }

type taskVisibilityTeams20261202140143 struct {
	ID     int64 `xorm:"bigint autoincr not null unique pk"`
	TaskID int64 `xorm:"bigint not null unique(task_visibility_team) index"`
	TeamID int64 `xorm:"bigint not null unique(task_visibility_team) index"`
}

func (taskVisibilityTeams20261202140143) TableName() string { return "task_visibility_teams" }

type notifications20261202140143 struct {
	TaskID int64 `xorm:"bigint index not null default 0"`
}

func (notifications20261202140143) TableName() string { return "notifications" }

// Parse in Go rather than use dialect-specific JSON operators. Invalid payloads
// on task notifications fail closed with the unresolved sentinel.
func backfillTaskNotificationIDs20261202140143(tx *xorm.Engine) error {
	type row struct {
		ID           int64
		Name         string
		Notification string
	}
	var last int64
	for {
		rows := []row{}
		if err := tx.Table("notifications").Where("id > ?", last).OrderBy("id").Limit(500).Find(&rows); err != nil {
			return err
		}
		if len(rows) == 0 {
			return nil
		}
		for _, r := range rows {
			last = r.ID
			var payload struct {
				Task *struct {
					ID int64 `json:"id"`
				} `json:"task"`
			}
			if err := json.Unmarshal([]byte(r.Notification), &payload); err != nil {
				payload.Task = nil
			}
			id := int64(0)
			if payload.Task != nil {
				id = payload.Task.ID
				if id <= 0 {
					id = -1
				}
			}
			switch r.Name {
			case "task.reminder", "task.comment", "task.assigned", "task.deleted", "task.created", "task.mentioned":
				if id == 0 {
					id = -1
				}
			}
			if id != 0 {
				if _, err := tx.Table("notifications").Where("id = ?", r.ID).Update(map[string]any{"task_id": id}); err != nil {
					return err
				}
			}
		}
	}
}
func init() {
	migrations = append(migrations, &xormigrate.Migration{
		ID: "20261202140143", Description: "Add restricted task audiences without changing legacy access",
		Migrate: func(tx *xorm.Engine) error {
			if err := partialSync(tx, tasks20261202140143{}); err != nil {
				return err
			}
			//nolint:forbidigo // Both grant tables are new; no existing indexes can be dropped.
			if err := tx.Sync(taskVisibilityUsers20261202140143{}, taskVisibilityTeams20261202140143{}); err != nil {
				return err
			}
			if err := partialSync(tx, notifications20261202140143{}); err != nil {
				return err
			}
			return backfillTaskNotificationIDs20261202140143(tx)
		}, Rollback: func(tx *xorm.Engine) error { return nil },
	})
}
