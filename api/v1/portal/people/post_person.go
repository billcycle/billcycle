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

package people

import (
	"github.com/gin-gonic/gin"

	"github.com/billcycle/billcycle/middlewares"
	"github.com/billcycle/billcycle/middlewares/response"
)

// postPerson adds somebody to the customer's people, as Add someone sends
// them, inviting them when they can sign in, and answers with them as the
// page lists them.
func (h *Handler) postPerson(c *gin.Context) {
	var req personRequest
	if !response.Bind(c, &req) {
		return
	}
	p, _ := middlewares.Customer(c)
	added, err := h.customers.AddOwnPerson(c.Request.Context(), p.Actor(), p.Customer.Slug, req.input())
	if err != nil {
		response.Fail(c, err)
		return
	}
	response.Created(c, newPersonResponse(*added, p.Person.ID))
}
