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

package payments

import (
	"github.com/gin-gonic/gin"

	"github.com/billcycle/billcycle/middlewares"
	"github.com/billcycle/billcycle/middlewares/response"
)

// putAutopay turns a customer's autopay on with the support code they read
// back (codeRequest), and answers with it as staff see it, on. A wrong code
// is a 422 with the tries left in its details; a code that no longer works
// is a 410, and a new one is to be sent.
func (h *Handler) putAutopay(c *gin.Context) {
	var req codeRequest
	if !response.Bind(c, &req) {
		return
	}
	p, _ := middlewares.Staff(c)
	a, err := h.payments.EnterCode(c.Request.Context(), p.Actor(), c.Param("customer"), req.Code)
	if err != nil {
		response.Fail(c, err)
		return
	}
	h.autopay(c, a)
}
