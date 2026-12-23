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

// postSubscriptionRuns makes now every subscription run due today or before,
// whatever the hour (subscriptions.Service.RunDue), sending the invoices of
// those that send themselves, and says how many it made and sent: the
// day's run, made when it is asked for rather than at its time.
func (h *Handler) postSubscriptionRuns(c *gin.Context) {
	pass, err := h.subscriptions.RunDue(c.Request.Context(), h.subscriptions.Today())
	if err != nil {
		response.Fail(c, err)
		return
	}
	response.OK(c, runsResponse{Made: pass.Made, Sent: pass.Sent})
}
