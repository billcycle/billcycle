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

// deleteSessionCurrent signs this browser out of admin: 204 whether or not it
// was signed in, so that signing out always leaves it signed out.
//
// The session is ended by its cookie's token, not by who the request was
// found to be, which a database failing as the request came in leaves
// unknown. A session that cannot be ended answers 500 with its cookie kept,
// so that signing out can be tried again rather than leave a session
// working that the browser no longer knows of.
//
// A view of the portal started from admin goes with it: left to run out its
// hour, it would show a customer's portal to whoever used the browser next.
func (h *Handler) deleteSessionCurrent(c *gin.Context) {
	if err := h.staff.SignOut(c.Request.Context(), h.cookies.StaffSession(c)); err != nil {
		response.Fail(c, err)
		return
	}
	h.cookies.ClearStaffSession(c)
	h.cookies.ClearCustomerView(c)
	response.NoContent(c)
}
