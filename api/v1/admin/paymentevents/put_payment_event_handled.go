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

package paymentevents

import (
	"github.com/gin-gonic/gin"

	"github.com/billcycle/billcycle/middlewares"
	"github.com/billcycle/billcycle/middlewares/response"
)

// putPaymentEventHandled marks a payment event that ran out of tries dealt
// with some other way than replaying it, so that it leaves Failed, and
// answers with it, which says who dealt with it and when. One that did not
// fail, or that somebody dealt with already, is a 409.
func (h *Handler) putPaymentEventHandled(c *gin.Context) {
	p, _ := middlewares.Staff(c)
	found, err := h.payments.HandleEvent(c.Request.Context(), p.Actor(), c.Param("event"))
	if err != nil {
		response.Fail(c, err)
		return
	}
	response.OK(c, newEventDetailResponse(response.Locale(c), found))
}
