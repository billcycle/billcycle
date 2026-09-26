// Copyright 2026 The BillCycle Authors
// Licensed under the Apache License, Version 2.0 (the "License");
// you may not use this file except in compliance with the License.
// You may obtain a copy of the License at
//
// http://www.apache.org/licenses/LICENSE-2.0
//
// Unless required by applicable law or agreed to in writing, software
// distributed under the License is distributed on an "AS IS" BASIS,
// WITHOUT WARRANTIES OR CONDITIONS OF ANY KIND, either express or implied.
// See the License for the specific language governing permissions and
// limitations under the License.

package team

import (
	"github.com/gin-gonic/gin"

	"github.com/billcycle/billcycle/middlewares/response"
	"github.com/billcycle/billcycle/services/staff"
)

// getRoles is what each role allows, for the Roles page to draw from the
// rules the server keeps rather than a copy of them, and the directory's
// groups that give each.
func (h *Handler) getRoles(c *gin.Context) {
	out := rolesResponse{}
	for _, role := range staff.Roles {
		out.Roles = append(out.Roles, roleResponse{Role: role, Permissions: permissionNames(staff.RolePermissions(role))})
	}
	for _, a := range staff.Areas {
		out.Areas = append(out.Areas, areaResponse{Area: a.Name, Permissions: permissionNames(a.Permissions)})
	}
	joining := h.staff.Joining()
	out.Directory = joiningResponse{On: joining.On, Groups: []groupResponse{}}
	for _, g := range joining.Groups {
		out.Directory.Groups = append(out.Directory.Groups, groupResponse{DN: g.DN, Role: g.Role})
	}
	response.OK(c, out)
}
