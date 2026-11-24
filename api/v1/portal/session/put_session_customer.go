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
	"github.com/gin-gonic/gin"

	"github.com/billcycle/billcycle/middlewares"
	"github.com/billcycle/billcycle/middlewares/response"
)

// putSessionCustomer opens another of the customers the person signed in may
// sign in for, in the session they have, and says who is signed in now, as
// GET /portal/session does.
func (h *Handler) putSessionCustomer(c *gin.Context) {
	var req switchRequest
	if !response.Bind(c, &req) {
		return
	}
	p, _ := middlewares.Customer(c)
	now, err := h.portal.Switch(c.Request.Context(), p, req.Slug)
	if err != nil {
		response.Fail(c, err)
		return
	}
	about, err := h.portal.About(c.Request.Context(), now)
	if err != nil {
		response.Fail(c, err)
		return
	}
	response.OK(c, h.newSessionResponse(now, about))
}
