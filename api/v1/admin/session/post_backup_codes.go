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

	"github.com/billcycle/billcycle/middlewares"
	"github.com/billcycle/billcycle/middlewares/response"
)

// postBackupCodes takes one of the person's backup codes in place of a code
// from the app, typed after the password while two-step sign-in is on, and
// lets the session in. The answer's two-step sign-in says how many of the
// codes are left, for the page to say.
func (h *Handler) postBackupCodes(c *gin.Context) {
	var req codeRequest
	if !response.Bind(c, &req) {
		return
	}
	p, _ := middlewares.Staff(c)
	out, err := h.staff.UseBackupCode(c.Request.Context(), p, req.Code, client(c))
	if err != nil {
		response.Fail(c, err)
		return
	}
	if body, ok := h.answer(c, out); ok {
		response.Created(c, body)
	}
}
