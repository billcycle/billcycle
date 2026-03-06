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

// deleteSessionCurrent signs this browser out of the portal: 204 whether or
// not it was signed in, so that signing out always leaves it signed out.
//
// For staff viewing the portal it stops the view, and only the view: a
// session the browser has of its own is left as it was, to be seen again
// when the view's cookie is gone.
func (h *Handler) deleteSessionCurrent(c *gin.Context) {
	p, ok := middlewares.Customer(c)
	if ok {
		if err := h.portal.SignOut(c.Request.Context(), p); err != nil {
			response.Fail(c, err)
			return
		}
	}
	switch {
	case ok && p.Viewing():
		h.cookies.ClearCustomerView(c)
	case ok:
		h.cookies.ClearCustomerSession(c)
	default:
		h.cookies.ClearCustomerView(c)
		h.cookies.ClearCustomerSession(c)
	}
	response.NoContent(c)
}
