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
)

// postSignInLink emails a customer's contact a link to sign in to the
// portal, as the customer's form's Send a sign-in link does, and answers
// with the customer as it then stands, invited if they had not signed in.
func (h *Handler) postSignInLink(c *gin.Context) {
	p, _ := middlewares.Staff(c)
	sent, err := h.portal.SendLink(c.Request.Context(), p.Actor(), c.Param("slug"), 0)
	if err != nil {
		response.Fail(c, err)
		return
	}
	out, err := h.customerOf(c.Request.Context(), sent)
	if err != nil {
		response.Fail(c, err)
		return
	}
	response.OK(c, out)
}
