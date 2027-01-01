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

package setup

import (
	"github.com/gin-gonic/gin"

	"github.com/billcycle/billcycle/db"
	"github.com/billcycle/billcycle/middlewares/response"
)

// getSetup says how setup stands: whether BillCycle has an account, and if
// not, whether the setup page may still make the first, and until when.
//
// It stays open to anybody for good: admin asks it before showing a sign-in
// form, so that a new install offers setup rather than a form nothing will
// get through. Once an account exists it says only that, which anybody
// trying to sign in would find out anyway. The database is named only while
// the page may make the first Admin, which is more than naming it.
func (h *Handler) getSetup(c *gin.Context) {
	required, err := h.staff.SetupRequired(c.Request.Context())
	if err != nil {
		response.Fail(c, err)
		return
	}
	out := setupResponse{Required: required}
	if !required {
		response.OK(c, out)
		return
	}
	until := h.staff.SetupOpenUntil()
	out.OpenUntil = &until
	if out.Closed = !h.staff.SetupOpen(); !out.Closed {
		d := h.status.Database(c.Request.Context())
		out.Database = &databaseResponse{Engine: d.Engine, Name: d.Name, Host: d.Where}
		if d.Engine == db.SQLite {
			out.Database.Host = ""
		}
	}
	response.OK(c, out)
}
