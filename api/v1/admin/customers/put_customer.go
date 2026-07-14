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

	"github.com/billcycle/billcycle/middlewares"
	"github.com/billcycle/billcycle/middlewares/response"
)

// putCustomer saves the form over a customer. Their slug stays as it was,
// whatever their name becomes.
func (h *Handler) putCustomer(c *gin.Context) {
	var req customerRequest
	if !response.Bind(c, &req) {
		return
	}
	p, _ := middlewares.Staff(c)
	saved, err := h.customers.Change(c.Request.Context(), p.Actor(), c.Param("slug"), req.input())
	if err != nil {
		response.Fail(c, err)
		return
	}
	out, err := h.customerOf(c.Request.Context(), saved)
	if err != nil {
		response.Fail(c, err)
		return
	}
	response.OK(c, out)
}
