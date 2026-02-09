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

package counters

import (
	"github.com/gin-gonic/gin"

	"github.com/billcycle/billcycle/middlewares/response"
)

// getCounters lists every count as it stands now, in the order the page
// shows them. A kind that has numbered nothing yet is listed at 1, and a
// count last moved in an earlier year as the new year leaves it.
func (h *Handler) getCounters(c *gin.Context) {
	counts, err := h.counters.Counts(c.Request.Context())
	if err != nil {
		response.Fail(c, err)
		return
	}
	items := make([]countResponse, 0, len(counts))
	for _, count := range counts {
		items = append(items, newCountResponse(count))
	}
	response.Items(c, items)
}
