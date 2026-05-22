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

package quotes

import (
	"github.com/gin-gonic/gin"

	"github.com/billcycle/billcycle/middlewares"
	"github.com/billcycle/billcycle/middlewares/response"
)

// deleteQuote throws the draft numbered number away, its lines and taxes
// with it; its number is not given again. A quote sent since is refused with
// 409: a sent quote is kept.
func (h *Handler) deleteQuote(c *gin.Context) {
	p, _ := middlewares.Staff(c)
	if err := h.quotes.Delete(c.Request.Context(), p.Actor(), c.Param("number")); err != nil {
		response.Fail(c, err)
		return
	}
	response.NoContent(c)
}
