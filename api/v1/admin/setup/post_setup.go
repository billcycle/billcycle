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

package setup

import (
	"github.com/gin-gonic/gin"

	"github.com/billcycle/billcycle/middlewares/response"
	"github.com/billcycle/billcycle/services/staff"
)

// postSetup makes the first Admin, with the password they chose. It signs
// nobody in: the page signs in with the username and password just typed,
// as anybody does, so that one route alone starts sessions.
func (h *Handler) postSetup(c *gin.Context) {
	var req firstAdminRequest
	if !response.Bind(c, &req) {
		return
	}
	a, err := h.staff.FirstAdmin(c.Request.Context(),
		staff.NewMember{Name: req.Name, Username: req.Username, Email: req.Email}, req.Password)
	if err != nil {
		response.Fail(c, err)
		return
	}
	response.Created(c, firstAdminResponse{Username: a.Username})
}
