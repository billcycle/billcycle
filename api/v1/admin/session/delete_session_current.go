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

// deleteSessionCurrent signs this browser out of admin: 204 whether or not it
// was signed in, so that signing out always leaves it signed out.
//
// A view of the portal started from admin goes with it: left to run out its
// hour, it would show a customer's portal to whoever used the browser next.
func (h *Handler) deleteSessionCurrent(c *gin.Context) {
	if p, ok := middlewares.Staff(c); ok {
		if err := h.staff.SignOut(c.Request.Context(), p); err != nil {
			response.Fail(c, err)
			return
		}
	}
	h.cookies.ClearStaffSession(c)
	h.cookies.ClearCustomerView(c)
	response.NoContent(c)
}
