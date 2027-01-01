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

package subscriptions

import (
	"github.com/gin-gonic/gin"

	"github.com/billcycle/billcycle/middlewares/response"
)

// postWorkOut works out the editor as it stands, saving nothing: what each
// line comes to, what each invoice bills before tax, and the next three runs
// of a subscription starting on the day typed. The editor sends it as the
// lines and the schedule are typed, so that its figures and dates are the
// server's. A part that cannot be kept is refused as saving it would be.
func (h *Handler) postWorkOut(c *gin.Context) {
	var req subscriptionRequest
	if !response.Bind(c, &req) {
		return
	}
	worked, err := h.subscriptions.WorkOut(c.Request.Context(), req.input())
	if err != nil {
		response.Fail(c, err)
		return
	}
	response.OK(c, workedResponse{Lines: worked.Lines, Amount: worked.Amount, Next: runsOf(worked.Next)})
}
