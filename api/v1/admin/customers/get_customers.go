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

package customers

import (
	"github.com/gin-gonic/gin"

	"github.com/billcycle/billcycle/middlewares/response"
	custsvc "github.com/billcycle/billcycle/services/customers"
)

// getCustomers lists the customers. status is archived for the Archived tab,
// or left out for the customers on the lists; q is found in the name, the
// contact or the email; portal is visited, invited or never, how far their
// contacts have come into the portal; sort is name (the default) or newest.
// With the page come each tab's count.
func (h *Handler) getCustomers(c *gin.Context) {
	limit, offset := response.PageParams(c)
	ctx := c.Request.Context()
	list, total, err := h.customers.List(ctx, custsvc.ListOptions{
		Status: c.Query("status"), Query: c.Query("q"), Portal: c.Query("portal"), Sort: c.Query("sort"),
		Limit: limit, Offset: offset,
	})
	if err != nil {
		response.Fail(c, err)
		return
	}
	counts, err := h.customers.Counts(ctx)
	if err != nil {
		response.Fail(c, err)
		return
	}
	items := make([]customerResponse, 0, len(list))
	for i := range list {
		items = append(items, newCustomerResponse(&list[i]))
	}
	response.OK(c, customersResponse{
		Page:   response.Page[customerResponse]{Items: items, Total: total, Limit: limit, Offset: offset},
		Counts: countsResponse{All: counts.All, Archived: counts.Archived},
	})
}
