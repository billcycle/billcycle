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

// postSignInLinkChecks says whom a sign-in link is for, for the page it
// opens to say before it signs anybody in, or that it no longer works, just
// as signing in with it does. It changes nothing, and the link still works
// after.
func (h *Handler) postSignInLinkChecks(c *gin.Context) {
	var req linkCheckRequest
	if !response.Bind(c, &req) {
		return
	}
	as, _ := middlewares.Customer(c)
	got, err := h.portal.CheckLink(c.Request.Context(), req.Token, as, client(c))
	if err != nil {
		response.Fail(c, err)
		return
	}
	response.OK(c, linkCheckResponse{
		Name: got.Person.Named(), Email: got.Email, Customer: got.Customer.Name, Choose: got.Choose, Asked: got.Asked,
		SignedIn: got.Same,
	})
}
