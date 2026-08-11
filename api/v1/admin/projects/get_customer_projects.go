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

package projects

import (
	"github.com/gin-gonic/gin"

	"github.com/billcycle/billcycle/middlewares/response"
)

// getCustomerProjects is every project of one customer, for their page's
// Projects tab, in the list's order, each with the time logged on it. A
// customer has a handful, so they come at once rather than a page at a
// time.
func (h *Handler) getCustomerProjects(c *gin.Context) {
	ctx := c.Request.Context()
	list, err := h.projects.ForCustomer(ctx, c.Param("slug"))
	if err != nil {
		response.Fail(c, err)
		return
	}
	items, err := h.newProjectResponses(ctx, list)
	if err != nil {
		response.Fail(c, err)
		return
	}
	response.Items(c, items)
}
