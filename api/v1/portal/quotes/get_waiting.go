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

// getWaiting is how many quotes wait for the signed-in customer and have not
// run out, which the side nav counts beside Quotes.
func (h *Handler) getWaiting(c *gin.Context) {
	p, _ := middlewares.Customer(c)
	n, err := h.quotes.WaitingFor(c.Request.Context(), p.Customer.ID)
	if err != nil {
		response.Fail(c, err)
		return
	}
	response.OK(c, waitingResponse{Count: n})
}
