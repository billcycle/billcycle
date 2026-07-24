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

// getPeople lists the customer's people for the page: the contact first,
// then by name.
func (h *Handler) getPeople(c *gin.Context) {
	p, _ := middlewares.Customer(c)
	_, all, err := h.customers.People(c.Request.Context(), p.Customer.Slug)
	if err != nil {
		response.Fail(c, err)
		return
	}
	out := make([]personResponse, 0, len(all))
	for _, one := range all {
		out = append(out, newPersonResponse(one, p.Person.ID))
	}
	response.Items(c, out)
}
