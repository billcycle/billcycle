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

package session

import (
	"github.com/gin-gonic/gin"

	"github.com/billcycle/billcycle/middlewares/response"
)

// postPasswordResetChecks reads a reset link, for the page it opens to say
// whose password it chooses or that it no longer works, and checks the
// password typed so far against the rules the page cannot check itself. It
// changes nothing, and the link still works after.
func (h *Handler) postPasswordResetChecks(c *gin.Context) {
	var req resetUseRequest
	if !response.Bind(c, &req) {
		return
	}
	got, err := h.staff.CheckReset(c.Request.Context(), req.Token, req.Password, client(c))
	if err != nil {
		response.Fail(c, err)
		return
	}
	response.OK(c, resetCheckResponse{
		Name: got.Staff.Name, Username: got.Staff.Username, Role: got.Staff.Role, ExpiresAt: got.ExpiresAt,
		passwordRulesResponse: newPasswordRulesResponse(got.Rules), IsCommon: got.Common,
	})
}
