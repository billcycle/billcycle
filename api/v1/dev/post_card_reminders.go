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

package dev

import (
	"github.com/gin-gonic/gin"

	"github.com/billcycle/billcycle/middlewares/response"
)

// postCardReminders sends now the reminders of saved cards about to run out
// that the morning's run would send (payments.Service.RemindExpiring),
// whatever the hour, and says how many saved cards end this month: the
// card expiry worker's run, made when it is asked for rather than at nine.
func (h *Handler) postCardReminders(c *gin.Context) {
	ending, err := h.payments.RemindExpiring(c.Request.Context())
	if err != nil {
		response.Fail(c, err)
		return
	}
	response.OK(c, expiryResponse{Ending: ending})
}
