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
)

// The most entries a customer's Activity card asks for, and how many it gets
// when it does not say: the Overview's card shows four, and the Notes tab's
// a screenful.
const (
	defaultEntries = 20
	maxEntries     = 100
)

// getActivity is what happened with a customer, newest first: limit entries,
// clamped to 1 to 100.
func (h *Handler) getActivity(c *gin.Context) {
	limit := min(max(response.QueryInt(c, "limit", defaultEntries), 1), maxEntries)
	ctx := c.Request.Context()
	found, err := h.customers.Get(ctx, c.Param("slug"))
	if err != nil {
		response.Fail(c, err)
		return
	}
	entries, err := h.customers.Activity(ctx, found.ID, limit)
	if err != nil {
		response.Fail(c, err)
		return
	}
	items := make([]entryResponse, 0, len(entries))
	for i := range entries {
		items = append(items, newEntryResponse(&entries[i]))
	}
	response.Items(c, items)
}
