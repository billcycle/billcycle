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

package session

import (
	"time"

	"github.com/gin-gonic/gin"

	"github.com/billcycle/billcycle/middlewares/response"
	"github.com/billcycle/billcycle/services/portal"
)

// postSignInLinks emails a link to sign in to the contact with the address,
// if there is one who may sign in. The answer is the same whether a link was
// sent or not, so that the sign-in page says nothing of who is a customer.
func (h *Handler) postSignInLinks(c *gin.Context) {
	var req linkRequest
	if !response.Bind(c, &req) {
		return
	}
	if err := h.portal.AskLink(c.Request.Context(), req.Email, req.Remember, client(c)); err != nil {
		response.Fail(c, err)
		return
	}
	response.OK(c, linkAskedResponse{Minutes: int(portal.LinkFor / time.Minute)})
}
