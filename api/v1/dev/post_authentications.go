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

package dev

import (
	"github.com/gin-gonic/gin"

	"github.com/billcycle/billcycle/middlewares/response"
)

// postAuthentications answers for the customer's bank: the payment waiting
// with the client secret is approved, and goes through, or refused, and
// fails. A secret nothing waits with is not found, and one whose payment no
// longer waits is a conflict.
func (h *Handler) postAuthentications(c *gin.Context) {
	var req authenticationRequest
	if !response.Bind(c, &req) {
		return
	}
	if err := h.bank.Authenticate(c.Request.Context(), req.ClientSecret, req.Approve); err != nil {
		response.Fail(c, err)
		return
	}
	response.NoContent(c)
}
