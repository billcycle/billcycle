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

	"github.com/billcycle/billcycle/middlewares/response"
)

// deleteSessionCurrent signs this browser out of the portal: 204 whether or
// not it was signed in, so that signing out always leaves it signed out.
//
// For staff viewing the portal it stops the view, and only the view: a
// session the browser has of its own is left as it was, to be seen again
// when the view's cookie is gone. A view that had already ended is no view
// to stop, and the browser's own session is signed out, as it is the one
// the page was showing.
//
// Each is ended by its cookie's token, not by whose the request was found
// to be, which a database failing as the request came in leaves unknown.
// One that cannot be ended answers 500 with its cookie kept, so that
// signing out can be tried again rather than leave a session working that
// the browser no longer knows of.
func (h *Handler) deleteSessionCurrent(c *gin.Context) {
	ctx := c.Request.Context()
	if token := h.cookies.CustomerView(c); token != "" {
		viewing, err := h.portal.SignOut(ctx, token)
		if err != nil {
			response.Fail(c, err)
			return
		}
		h.cookies.ClearCustomerView(c)
		if viewing {
			response.NoContent(c)
			return
		}
	}
	if _, err := h.portal.SignOut(ctx, h.cookies.CustomerSession(c)); err != nil {
		response.Fail(c, err)
		return
	}
	h.cookies.ClearCustomerSession(c)
	response.NoContent(c)
}
