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

package profile

import (
	"github.com/gin-gonic/gin"

	"github.com/billcycle/billcycle/middlewares"
	"github.com/billcycle/billcycle/middlewares/response"
)

// getSessions lists where whoever is signed in is signed in, the newest
// first, marking this one.
func (h *Handler) getSessions(c *gin.Context) {
	p, _ := middlewares.Staff(c)
	rows, err := h.staff.Sessions(c.Request.Context(), p)
	if err != nil {
		response.Fail(c, err)
		return
	}
	response.Items(c, newSessionResponses(rows, p.Session.ID))
}
