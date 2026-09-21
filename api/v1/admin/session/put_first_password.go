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

	"github.com/billcycle/billcycle/middlewares"
	"github.com/billcycle/billcycle/middlewares/response"
)

// putFirstPassword chooses a password in place of the temporary one the
// session was opened with, which stops working.
func (h *Handler) putFirstPassword(c *gin.Context) {
	var req firstPasswordRequest
	if !response.Bind(c, &req) {
		return
	}
	p, _ := middlewares.Staff(c)
	out, err := h.staff.ChoosePassword(c.Request.Context(), p, req.Password)
	if err != nil {
		response.Fail(c, err)
		return
	}
	response.OK(c, newSessionResponse(out, h.staff.Rules(), time.Now()))
}
