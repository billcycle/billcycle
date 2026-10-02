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
)

// deleteTwoStep resets somebody's two-step sign-in, for a lost phone: they
// are signed out everywhere, and set it up again at their next sign-in. No
// email goes: whoever resets it tells them. Nothing changes for somebody who
// has not set it up.
func (h *Handler) deleteTwoStep(c *gin.Context) {
	id, ok := response.PathID(c, "id")
	if !ok {
		return
	}
	p, _ := middlewares.Staff(c)
	reset, err := h.staff.ResetTwoStep(c.Request.Context(), p, id)
	if err != nil {
		response.Fail(c, err)
		return
	}
	response.OK(c, twoStepResetResponse{Member: newMemberResponse(&reset.Staff, time.Now()), SignedOut: reset.SignedOut})
}
