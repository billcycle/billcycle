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

// putPerson saves Edit over one of the customer's people: what they can do
// and get by email, and their name while it is the customer's to change. It
// answers with them as the page lists them.
func (h *Handler) putPerson(c *gin.Context) {
	id, ok := response.PathID(c, "id")
	if !ok {
		return
	}
	var req personRequest
	if !response.Bind(c, &req) {
		return
	}
	p, _ := middlewares.Customer(c)
	changed, err := h.customers.ChangeOwnPerson(c.Request.Context(), p.Actor(), p.Customer.Slug, p.Person.ID, id,
		req.input())
	if err != nil {
		response.Fail(c, err)
		return
	}
	response.OK(c, newPersonResponse(*changed, p.Person.ID))
}
