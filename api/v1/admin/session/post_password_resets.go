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
	"time"

	"github.com/gin-gonic/gin"

	"github.com/billcycle/billcycle/middlewares/response"
	"github.com/billcycle/billcycle/services/staff"
)

// postPasswordResets emails a link to choose a new password to the account
// with the username, if it can use one. The answer is the same whether a
// link was sent or not, so that "Forgot your password?" says nothing of who
// has an account.
func (h *Handler) postPasswordResets(c *gin.Context) {
	var req resetRequest
	if !response.Bind(c, &req) {
		return
	}
	if err := h.staff.RequestReset(c.Request.Context(), req.Username, client(c)); err != nil {
		response.Fail(c, err)
		return
	}
	response.OK(c, resetRequestedResponse{Minutes: int(staff.ResetFor / time.Minute)})
}
