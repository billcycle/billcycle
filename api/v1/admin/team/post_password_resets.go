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
	"time"

	"github.com/gin-gonic/gin"

	"github.com/billcycle/billcycle/middlewares"
	"github.com/billcycle/billcycle/middlewares/response"
	"github.com/billcycle/billcycle/services/staff"
)

// postPasswordResets emails somebody a link to choose a new password. Their
// password works until they use it, and nobody is signed out before then.
func (h *Handler) postPasswordResets(c *gin.Context) {
	id, ok := response.PathID(c, "id")
	if !ok {
		return
	}
	p, _ := middlewares.Staff(c)
	a, err := h.staff.SendReset(c.Request.Context(), p, id)
	if err != nil {
		response.Fail(c, err)
		return
	}
	response.Created(c, resetSentResponse{
		Member: newMemberResponse(a, time.Now()), SentTo: a.Email, Minutes: int(staff.ResetFor / time.Minute),
	})
}
