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

	"github.com/billcycle/billcycle/middlewares"
	"github.com/billcycle/billcycle/middlewares/response"
)

// postSkip skips an active subscription's next run: no invoice is made for
// it, and its schedule moves on to the run after. With email, its customer
// is told which month is skipped. It answers with the page as it is now. One
// not active, or whose next run is its last, is refused with 409.
func (h *Handler) postSkip(c *gin.Context) {
	id, ok := response.PathID(c, "id")
	if !ok {
		return
	}
	var req skipRequest
	if !response.Bind(c, &req) {
		return
	}
	p, _ := middlewares.Staff(c)
	if err := h.subscriptions.Skip(c.Request.Context(), p.Actor(), id, req.Email, req.Why); err != nil {
		response.Fail(c, err)
		return
	}
	h.page(c, id)
}
