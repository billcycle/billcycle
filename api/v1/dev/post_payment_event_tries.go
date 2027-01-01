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

// postPaymentEventTries tries each payment event waiting for its next try
// now, as if its wait had passed (payments.Service.HurryEvents), and says how
// many were tried: called until an event's tries run out, it waits for staff
// as the drawing's does, half an hour sooner.
func (h *Handler) postPaymentEventTries(c *gin.Context) {
	pass, err := h.payments.HurryEvents(c.Request.Context())
	if err != nil {
		response.Fail(c, err)
		return
	}
	response.OK(c, triesResponse{Tried: pass.Tried})
}
