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
	portalsvc "github.com/billcycle/billcycle/services/portal"
)

// postView starts staff's view of the portal as a customer's contact sees
// it, for View as customer and Open the portal, and sets its cookie: the
// browser then opens the portal, which reads it. Admin and the portal are
// one site, so the token goes no further than the cookie.
func (h *Handler) postView(c *gin.Context) {
	p, _ := middlewares.Staff(c)
	v, err := h.portal.View(c.Request.Context(), p.Actor(), c.Param("slug"),
		portalsvc.Client{IP: c.ClientIP(), UserAgent: c.Request.UserAgent()})
	if err != nil {
		response.Fail(c, err)
		return
	}
	h.cookies.SetCustomerView(c, v.Token)
	response.Created(c, viewResponse{EndsAt: v.Session.ExpiresAt})
}
