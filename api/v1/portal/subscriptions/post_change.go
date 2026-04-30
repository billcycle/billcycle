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
	subsvc "github.com/billcycle/billcycle/services/subscriptions"
)

// postChange asks staff for a change to one of the signed-in customer's
// subscriptions, which emails each Admin and member of Billing. Nothing
// changes until staff change it.
func (h *Handler) postChange(c *gin.Context) {
	id, ok := response.PathID(c, "id")
	if !ok {
		return
	}
	var req changeRequest
	if !response.Bind(c, &req) {
		return
	}
	p, _ := middlewares.Customer(c)
	if err := h.subscriptions.AskForChange(c.Request.Context(), p.Actor(), p.Customer, id,
		subsvc.ChangeAsked{What: req.What, More: req.More, From: req.From}); err != nil {
		response.Fail(c, err)
		return
	}
	response.NoContent(c)
}
