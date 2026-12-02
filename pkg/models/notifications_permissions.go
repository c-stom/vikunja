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
	"code.vikunja.io/api/pkg/notifications"
	"code.vikunja.io/api/pkg/user"
	"code.vikunja.io/api/pkg/web"

	"xorm.io/builder"
	"xorm.io/xorm"
)

func (n *ReminderDueNotification) ProjectID() int64 { return notificationProjectID(n.Task, n.Project) }

func (n *TaskCommentNotification) ProjectID() int64 { return notificationProjectID(n.Task, n.Project) }

func (n *TaskAssignedNotification) ProjectID() int64 { return notificationProjectID(n.Task, n.Project) }

func (n *TaskDeletedNotification) ProjectID() int64 { return notificationProjectID(n.Task, nil) }

func (n *TaskCreatedNotification) ProjectID() int64 { return notificationProjectID(n.Task, n.Project) }

func (n *UserMentionedInTaskNotification) ProjectID() int64 {
	return notificationProjectID(n.Task, n.Project)
}

func (n *ProjectCreatedNotification) ProjectID() int64 { return notificationProjectID(nil, n.Project) }

func (n *TeamMemberAddedNotification) ProjectID() int64 { return 0 }

func (n *APITokenExpiringWeekNotification) ProjectID() int64 { return 0 }

func (n *APITokenExpiringDayNotification) ProjectID() int64 { return 0 }

func notificationProjectID(t *Task, p *Project) int64 {
	if p != nil && p.ID > 0 {
		return p.ID
	}
	if t != nil && t.ProjectID > 0 {
		return t.ProjectID
	}
	return notifications.ProjectIDUnresolved
}

// NotificationProjectFilter restricts stored notifications to the ones the
// caller may read. No isInstanceAdmin bypass on purpose: admin says nothing
// about whether they may still read a project they were removed from.
func NotificationProjectFilter(s *xorm.Session, a web.Auth) (builder.Cond, error) {
	if isLinkShare(a) {
		// The empty slice is load-bearing: builder.In with no argument is not a
		// valid cond and gets dropped, matching every row.
		return builder.In("project_id", []int64{}), nil
	}

	accessible, err := accessibleProjectIDsCond(s, a, "project_id")
	if err != nil {
		return nil, err
	}

	visibleTasks, err := readableTasksCond(s, a)
	if err != nil {
		return nil, err
	}
	taskFilter := builder.Or(builder.Eq{"notifications.task_id": 0}, builder.In("notifications.task_id", builder.Select("tasks.id").From("tasks").Where(visibleTasks)))
	// The unresolved sentinel is negative, so it matches neither arm.
	return builder.And(taskFilter, builder.Or(
		builder.Eq{"project_id": 0},
		accessible,
	)), nil
}

// CanReadNotification is NotificationProjectFilter for a single loaded row.
func CanReadNotification(s *xorm.Session, a web.Auth, dbn *notifications.DatabaseNotification) (bool, error) {
	if isLinkShare(a) {
		return false, nil
	}
	if dbn.TaskID != 0 {
		return canNotifyTask(s, dbn.TaskID, a.GetID())
	}
	if dbn.ProjectID == 0 {
		return true, nil
	}
	if dbn.ProjectID < 0 {
		return false, nil
	}

	accessible, err := accessibleProjectIDsCond(s, a, "id")
	if err != nil {
		return false, err
	}

	count, err := s.
		Where(builder.And(
			builder.Eq{"id": dbn.ProjectID},
			accessible,
		)).
		Count(&Project{})
	return count > 0, err
}

// A link share owns no notifications; accessibleProjectIDsCond would hand it
// every row of the project it is shared on.
func isLinkShare(a web.Auth) bool {
	_, is := a.(*LinkSharing)
	return is
}

// TaskID and CanNotify let storage and delivery apply the current task policy.
func notificationTaskID(t *Task) int64 {
	if t == nil {
		return -1
	}
	return t.ID
}
func canNotifyTask(s *xorm.Session, id, userID int64) (bool, error) {
	if id <= 0 {
		return false, nil
	}
	task := &Task{ID: id}
	return task.canReadVisibility(s, &user.User{ID: userID})
}
func (n *ReminderDueNotification) TaskID() int64 { return notificationTaskID(n.Task) }
func (n *ReminderDueNotification) CanNotify(s *xorm.Session, userID int64) (bool, error) {
	return canNotifyTask(s, n.TaskID(), userID)
}
func (n *TaskCommentNotification) TaskID() int64 { return notificationTaskID(n.Task) }
func (n *TaskCommentNotification) CanNotify(s *xorm.Session, userID int64) (bool, error) {
	return canNotifyTask(s, n.TaskID(), userID)
}
func (n *TaskAssignedNotification) TaskID() int64 { return notificationTaskID(n.Task) }
func (n *TaskAssignedNotification) CanNotify(s *xorm.Session, userID int64) (bool, error) {
	return canNotifyTask(s, n.TaskID(), userID)
}
func (n *TaskDeletedNotification) TaskID() int64 { return notificationTaskID(n.Task) }
func (n *TaskDeletedNotification) CanNotify(s *xorm.Session, userID int64) (bool, error) {
	return canNotifyTask(s, n.TaskID(), userID)
}
func (n *TaskCreatedNotification) TaskID() int64 { return notificationTaskID(n.Task) }
func (n *TaskCreatedNotification) CanNotify(s *xorm.Session, userID int64) (bool, error) {
	return canNotifyTask(s, n.TaskID(), userID)
}
func (n *UserMentionedInTaskNotification) TaskID() int64 { return notificationTaskID(n.Task) }
func (n *UserMentionedInTaskNotification) CanNotify(s *xorm.Session, userID int64) (bool, error) {
	return canNotifyTask(s, n.TaskID(), userID)
}

func (n *UndoneTaskOverdueNotification) CanNotify(s *xorm.Session, userID int64) (bool, error) {
	return canNotifyTask(s, notificationTaskID(n.Task), userID)
}
func (n *UndoneTasksOverdueNotification) CanNotify(s *xorm.Session, userID int64) (bool, error) {
	for _, group := range []map[int64]*Task{n.Assigned, n.Followed} {
		for id := range group {
			can, err := canNotifyTask(s, id, userID)
			if err != nil || !can {
				return can, err
			}
		}
	}
	return true, nil
}
