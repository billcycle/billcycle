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

// postEnd ends a subscription now, or sets its end for later: after its next
// run, or on a day, today or later, its runs until then made as ever. With
// email, its customer is told. It answers with the page as it is now. One
// ended already is refused with 409; a when or a day it cannot read, with
// 422.
func (h *Handler) postEnd(c *gin.Context) {
	id, ok := response.PathID(c, "id")
	if !ok {
		return
	}
	var req endRequest
	if !response.Bind(c, &req) {
		return
	}
	p, _ := middlewares.Staff(c)
	if err := h.subscriptions.End(c.Request.Context(), p.Actor(), id, req.When, req.On, req.Email); err != nil {
		response.Fail(c, err)
		return
	}
	h.page(c, id)
}
