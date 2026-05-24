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

package search

import (
	"github.com/gin-gonic/gin"

	"github.com/billcycle/billcycle/middlewares/response"
)

// getSearchOpened says what each record the browser remembers being opened
// lately is now: r, once for each, is customer:<slug>, invoice:<id>,
// quote:<number> or payment:<number>, the latest first.
func (h *Handler) getSearchOpened(c *gin.Context) {
	l, err := h.search.Opened(c.Request.Context(), c.QueryArray("r"))
	if err != nil {
		response.Fail(c, err)
		return
	}
	response.OK(c, newOpenedResponse(&l))
}
