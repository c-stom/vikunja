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
	"slices"
	"time"

	"code.vikunja.io/api/pkg/db"
	"code.vikunja.io/api/pkg/user"
	"code.vikunja.io/api/pkg/web"
	"xorm.io/builder"
	"xorm.io/xorm"
)

// Grants are separate from responsibility. Teams resolve current membership at read time.
type TaskVisibilityUser struct {
	ID     int64 `xorm:"bigint autoincr not null unique pk"`
	TaskID int64 `xorm:"bigint not null unique(task_visibility_user) index"`
	UserID int64 `xorm:"bigint not null unique(task_visibility_user) index"`
}

func (*TaskVisibilityUser) TableName() string { return "task_visibility_users" }

type TaskVisibilityTeam struct {
	ID     int64 `xorm:"bigint autoincr not null unique pk"`
	TaskID int64 `xorm:"bigint not null unique(task_visibility_team) index"`
	TeamID int64 `xorm:"bigint not null unique(task_visibility_team) index"`
}

func (*TaskVisibilityTeam) TableName() string { return "task_visibility_teams" }

// Audience display references deliberately omit email and account settings.
type TaskVisibilityPerson struct {
	ID       int64  `json:"id" doc:"The user id."`
	Name     string `json:"name" doc:"The user's display name, if set."`
	Username string `json:"username" doc:"The username, used when no display name is set."`
}
type TaskVisibilityGroup struct {
	ID   int64  `json:"id" doc:"The team id."`
	Name string `json:"name" doc:"The team's display name."`
}

// TaskVisibility is a full-replacement audience. Project access remains required.
type TaskVisibility struct {
	Users           []TaskVisibilityPerson `xorm:"-" json:"users" readOnly:"true" doc:"Display references for the selected users. Ignored on writes; user_ids controls access."`
	Teams           []TaskVisibilityGroup  `xorm:"-" json:"teams" readOnly:"true" doc:"Display references for the selected teams. Ignored on writes; team_ids controls access."`
	TaskID          int64                  `xorm:"-" json:"-" param:"task"`
	Restricted      bool                   `xorm:"-" json:"restricted" doc:"If true only project administrators and the selected audience may read the task. If false all project members may read it."`
	UserIDs         []int64                `xorm:"-" json:"user_ids" doc:"Users granted read access, in addition to project administrators. They must already have project access."`
	TeamIDs         []int64                `xorm:"-" json:"team_ids" doc:"Teams granted read access through their current membership. This does not grant project access or assign responsibility."`
	web.CRUDable    `xorm:"-" json:"-"`
	web.Permissions `xorm:"-" json:"-"`
}

// readableTasksCond applies project AND task access in SQL before paging/counting.
// Deleted rows are intentionally
// not excluded here so the same policy protects trash and stored notifications.
func readableTasksCond(s *xorm.Session, a web.Auth) (builder.Cond, error) {
	projectAccess, err := accessibleProjectIDsCond(s, a, "tasks.project_id")
	if err != nil {
		return nil, err
	}
	audience, err := taskAudienceCond(s, a, "tasks")
	return builder.And(projectAccess, audience), err
}

// Search already has an authorized project scope. Internal position repair may
// intentionally include public descendant tasks even when called by a link share.
// Preserve that scope while independently requiring project access for private work.
func taskAudienceCond(s *xorm.Session, a web.Auth, alias string) (builder.Cond, error) {
	public := builder.Eq{alias + ".restricted": false}
	if isLinkShare(a) {
		return public, nil
	}
	projectAccess, err := accessibleProjectIDsCond(s, a, alias+".project_id")
	if err != nil {
		return nil, err
	}
	admin, err := projectIDsWithPermissionCond(s, a, alias+".project_id", PermissionAdmin)
	if err != nil {
		return nil, err
	}
	direct := builder.In(alias+".id", builder.Select("task_id").From("task_visibility_users").Where(builder.Eq{"user_id": a.GetID()}))
	teams := builder.In(alias+".id", builder.Select("task_id").From("task_visibility_teams").Where(builder.In("team_id", builder.Select("team_id").From("team_members").Where(builder.Eq{"user_id": a.GetID()}))))
	return builder.Or(public, builder.And(projectAccess, builder.Or(admin, direct, teams))), nil
}

func (t *Task) canReadVisibility(s *xorm.Session, a web.Auth) (bool, error) {
	cond, err := readableTasksCond(s, a)
	if err != nil {
		return false, err
	}
	return s.Unscoped().Where(builder.And(builder.Eq{"tasks.id": t.ID}, cond)).Exist(&Task{})
}

func (v *TaskVisibility) CanRead(s *xorm.Session, a web.Auth) (bool, int, error) {
	if isLinkShare(a) {
		return false, 0, nil
	}
	// Audiences are management data, rather than a directory of other readers.
	t, err := getTaskByIDForAuth(s, a, v.TaskID)
	if err != nil {
		return false, 0, err
	}
	can, permission, err := (&Project{ID: t.ProjectID}).CanRead(s, a)
	return can && permission == int(PermissionAdmin), permission, err
}
func (v *TaskVisibility) CanUpdate(s *xorm.Session, a web.Auth) (bool, error) {
	can, _, err := v.CanRead(s, a)
	return can, err
}
func (v *TaskVisibility) ReadOne(s *xorm.Session, a web.Auth) error {
	can, _, err := v.CanRead(s, a)
	if err != nil {
		return err
	}
	if !can {
		return ErrGenericForbidden{}
	}
	t, err := getTaskByIDForAuth(s, a, v.TaskID)
	if err != nil {
		return err
	}
	v.Restricted = t.Restricted
	v.UserIDs = []int64{}
	v.TeamIDs = []int64{}
	if err := s.Table("task_visibility_users").Where("task_id = ?", v.TaskID).Cols("user_id").Find(&v.UserIDs); err != nil {
		return err
	}
	if err := s.Table("task_visibility_teams").Where("task_id = ?", v.TaskID).Cols("team_id").Find(&v.TeamIDs); err != nil {
		return err
	}
	return v.loadDisplayReferences(s)
}
func (v *TaskVisibility) Update(s *xorm.Session, a web.Auth) error {
	// Share the task-row write lock with assignments, edits, and moves.
	t, err := lockTaskForWrite(s, a, v.TaskID, taskAssign)
	if err != nil {
		return err
	}
	can, err := v.CanUpdate(s, a)
	if err != nil {
		return err
	}
	if !can {
		return ErrGenericForbidden{}
	}
	if err := v.validate(s, &t); err != nil {
		return err
	}
	if v.Restricted {
		assignees, err := getRawTaskAssigneesForTasks(s, []int64{v.TaskID})
		if err != nil {
			return err
		}
		for _, assignee := range assignees {
			can, permission, err := (&Project{ID: t.ProjectID}).CanRead(s, &assignee.User)
			if err != nil {
				return err
			}
			if can && permission == int(PermissionAdmin) {
				continue
			}
			if slices.Contains(v.UserIDs, assignee.ID) {
				continue
			}
			member, err := s.Where(builder.And(builder.Eq{"user_id": assignee.ID}, builder.In("team_id", v.TeamIDs))).Exist(&TeamMember{})
			if err != nil {
				return err
			}
			if !can || !member {
				return InvalidFieldErrorWithMessage([]string{"user_ids"}, "Unassign users before removing their access")
			}
		}
	}
	if err := v.store(s); err != nil {
		return err
	}
	db.Forget(s, taskMemoKey(v.TaskID))
	if err := updateProjectLastUpdated(s, &Project{ID: t.ProjectID}); err != nil {
		return err
	}
	return v.loadDisplayReferences(s)
}
func (v *TaskVisibility) validate(s *xorm.Session, t *Task) error {
	if len(v.UserIDs)+len(v.TeamIDs) > 1000 {
		return InvalidFieldErrorWithMessage([]string{"visibility"}, "At most 1000 audience entries are allowed")
	}
	if !v.Restricted && (len(v.UserIDs) > 0 || len(v.TeamIDs) > 0) {
		return InvalidFieldErrorWithMessage([]string{"visibility"}, "Project-visible tasks cannot have a restricted audience")
	}
	for _, id := range v.UserIDs {
		if id <= 0 {
			return InvalidFieldErrorWithMessage([]string{"user_ids"}, "User ids must be positive")
		}
		u, err := user.GetUserByID(s, id)
		if err != nil {
			return err
		}
		can, _, err := (&Project{ID: t.ProjectID}).CanRead(s, u)
		if err != nil {
			return err
		}
		if !can {
			return ErrGenericForbidden{}
		}
	}
	for _, id := range v.TeamIDs {
		if id <= 0 {
			return InvalidFieldErrorWithMessage([]string{"team_ids"}, "Team ids must be positive")
		}
		exists, err := s.ID(id).Exist(&Team{})
		if err != nil {
			return err
		}
		if !exists {
			return InvalidFieldErrorWithMessage([]string{"team_ids"}, "Team does not exist")
		}
	}
	return nil
}
func (v *TaskVisibility) store(s *xorm.Session) error {
	if _, err := s.Where("task_id = ?", v.TaskID).Delete(&TaskVisibilityUser{}); err != nil {
		return err
	}
	if _, err := s.Where("task_id = ?", v.TaskID).Delete(&TaskVisibilityTeam{}); err != nil {
		return err
	}
	if v.Restricted {
		slices.Sort(v.UserIDs)
		v.UserIDs = slices.Compact(v.UserIDs)
		for _, id := range v.UserIDs {
			if _, err := s.Insert(&TaskVisibilityUser{TaskID: v.TaskID, UserID: id}); err != nil {
				return err
			}
		}
		slices.Sort(v.TeamIDs)
		v.TeamIDs = slices.Compact(v.TeamIDs)
		for _, id := range v.TeamIDs {
			if _, err := s.Insert(&TaskVisibilityTeam{TaskID: v.TaskID, TeamID: id}); err != nil {
				return err
			}
		}
	}
	// Visibility edits invalidate task ETags. Restricted must be written even when false.
	_, err := s.ID(v.TaskID).Cols("restricted", "updated").Update(&Task{Restricted: v.Restricted, Updated: time.Now()})
	return err
}

func (t *Task) initializeVisibility(s *xorm.Session, a web.Auth, employee bool) error {
	v := t.Visibility
	if v != nil {
		v.Users = nil
		v.Teams = nil
	} // Display references are server-controlled.
	if employee {
		v = &TaskVisibility{Restricted: true, UserIDs: []int64{a.GetID()}}
	}
	if v == nil {
		t.Restricted = false
		return nil
	}
	if !employee {
		if isLinkShare(a) {
			return ErrGenericForbidden{}
		}
		can, permission, err := (&Project{ID: t.ProjectID}).CanRead(s, a)
		if err != nil {
			return err
		}
		if !can || permission != int(PermissionAdmin) {
			return ErrGenericForbidden{}
		}
	}
	if err := v.validate(s, t); err != nil {
		return err
	}
	t.Restricted = v.Restricted
	t.Visibility = v
	return nil
}

func (t *Task) grantAssigneeVisibility(s *xorm.Session, id int64) error {
	if !t.Restricted {
		return nil
	}
	has, err := s.Where("task_id = ? AND user_id = ?", t.ID, id).Exist(&TaskVisibilityUser{})
	if err != nil || has {
		return err
	}
	_, err = s.Insert(&TaskVisibilityUser{TaskID: t.ID, UserID: id})
	return err
}

func (v *TaskVisibility) loadDisplayReferences(s *xorm.Session) error {
	v.Users = []TaskVisibilityPerson{}
	v.Teams = []TaskVisibilityGroup{}
	if len(v.UserIDs) > 0 {
		if err := s.Table("users").Cols("id", "name", "username").In("id", v.UserIDs).Find(&v.Users); err != nil {
			return err
		}
	}
	if len(v.TeamIDs) > 0 {
		if err := s.Table("teams").Cols("id", "name").In("id", v.TeamIDs).Find(&v.Teams); err != nil {
			return err
		}
	}
	return nil
}
