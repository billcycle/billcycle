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

	"github.com/billcycle/billcycle/middlewares"
	"github.com/billcycle/billcycle/middlewares/response"
)

// putCounter raises a count to the next number sent, skipping the numbers
// between, which Activity records as skipped on purpose. A number at or
// below where the count stands is refused, under the field, saying where
// that is.
func (h *Handler) putCounter(c *gin.Context) {
	var req raiseRequest
	if !response.Bind(c, &req) {
		return
	}
	p, _ := middlewares.Staff(c)
	raised, err := h.counters.Raise(c.Request.Context(), p.Actor(), c.Param("kind"), req.Next)
	if err != nil {
		response.Fail(c, err)
		return
	}
	response.OK(c, newCountResponse(raised))
}
