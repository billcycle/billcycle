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

// postCancel cancels one of the signed-in customer's subscriptions, for the
// reason they give, if any: it runs to the end of the period invoiced, then
// ends. They and staff are emailed. It answers with the page as it is then.
func (h *Handler) postCancel(c *gin.Context) {
	id, ok := response.PathID(c, "id")
	if !ok {
		return
	}
	var req cancelRequest
	if !response.Bind(c, &req) {
		return
	}
	p, _ := middlewares.Customer(c)
	if err := h.subscriptions.Cancel(c.Request.Context(), p.Actor(), p.Customer, id, req.Reason); err != nil {
		response.Fail(c, err)
		return
	}
	h.page(c, p.Customer, id)
}
