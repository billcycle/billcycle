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

package activity

import (
	"time"

	"github.com/gin-gonic/gin"

	"github.com/billcycle/billcycle/apierr"
	"github.com/billcycle/billcycle/middlewares/response"
	activitysvc "github.com/billcycle/billcycle/services/activity"
)

// getActivity lists the trail, the newest first, a page at a time. who is a
// member of staff by username, @billcycle or @customers; area is sign_ins,
// settings or customers; customer is a customer's slug; q is found in who
// acted or in what the entry says; since is the earliest an entry happened,
// such as 2026-11-07T05:00:00Z, which the page works out. Each is left out
// for every entry.
func (h *Handler) getActivity(c *gin.Context) {
	limit, offset := response.PageParams(c)
	opts := activitysvc.ListOptions{
		Who: c.Query("who"), Area: c.Query("area"), Customer: c.Query("customer"), Query: c.Query("q"),
		Limit: limit, Offset: offset,
	}
	if raw := c.Query("since"); raw != "" {
		since, err := time.Parse(time.RFC3339, raw)
		if err != nil {
			response.Fail(c, apierr.BadRequest("since must be a time such as 2026-12-07T05:00:00Z, got %q", raw).Wrap(err))
			return
		}
		opts.Since = since
	}
	entries, total, err := h.activity.List(c.Request.Context(), opts)
	if err != nil {
		response.Fail(c, err)
		return
	}
	items := make([]entryResponse, 0, len(entries))
	for i := range entries {
		items = append(items, newEntryResponse(&entries[i]))
	}
	response.Paginated(c, items, total, limit, offset)
}
