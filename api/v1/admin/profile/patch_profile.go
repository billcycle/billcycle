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
	"github.com/billcycle/billcycle/services/staff"
)

// patchProfile changes the name and email of whoever is signed in, and the
// time zone and language admin is in for them. Another email address needs
// the password typed lately, which the service asks for: it depends on what
// is sent, so the route cannot.
func (h *Handler) patchProfile(c *gin.Context) {
	var req profileRequest
	if !response.Bind(c, &req) {
		return
	}
	p, _ := middlewares.Staff(c)
	a, err := h.staff.UpdateProfile(c.Request.Context(), p,
		staff.Profile{Name: req.Name, Email: req.Email, TimeZone: req.TimeZone, Language: req.Language})
	if err != nil {
		response.Fail(c, err)
		return
	}
	response.OK(c, newProfileResponse(a))
}
