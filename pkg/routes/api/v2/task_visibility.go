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

package apiv2

import (
	"context"

	"code.vikunja.io/api/pkg/models"
	"code.vikunja.io/api/pkg/web/handler"
	"github.com/danielgtaylor/huma/v2"
)

func init() { AddRouteRegistrar(RegisterTaskVisibilityRoutes) }
func RegisterTaskVisibilityRoutes(api huma.API) {
	Register(api, huma.Operation{OperationID: "task-visibility-read", Summary: "Get a task audience", Description: "Only project administrators may inspect the audience. Restricted tasks still require project access; teams grant access through current membership.", Method: "GET", Path: "/tasks/{task}/visibility", Tags: []string{"tasks"}}, taskVisibilityRead)
	Register(api, huma.Operation{OperationID: "task-visibility-update", Summary: "Replace a task audience", Description: "Requires project administration. Atomically replaces visibility and all user/team grants. This does not assign responsibility or grant project membership. Assigned users must remain able to see the task.", Method: "PUT", Path: "/tasks/{task}/visibility", Tags: []string{"tasks"}}, taskVisibilityUpdate)
}
func taskVisibilityRead(ctx context.Context, in *struct {
	Task int64 `path:"task"`
}) (*singleBody[models.TaskVisibility], error) {
	a, err := authFromCtx(ctx)
	if err != nil {
		return nil, err
	}
	audience := &models.TaskVisibility{TaskID: in.Task}
	if _, err := handler.DoReadOne(ctx, audience, a); err != nil {
		return nil, translateDomainError(err)
	}
	return &singleBody[models.TaskVisibility]{Body: audience}, nil
}
func taskVisibilityUpdate(ctx context.Context, in *struct {
	Task int64 `path:"task"`
	Body models.TaskVisibility
}) (*singleBody[models.TaskVisibility], error) {
	a, err := authFromCtx(ctx)
	if err != nil {
		return nil, err
	}
	in.Body.TaskID = in.Task
	if err := handler.DoUpdate(ctx, &in.Body, a); err != nil {
		return nil, translateDomainError(err)
	}
	return &singleBody[models.TaskVisibility]{Body: &in.Body}, nil
}
