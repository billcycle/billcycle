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
	"github.com/billcycle/billcycle/services/portal"
)

// postSessions signs in with a link's token, or else with an email and
// password, and sets the session's cookie, to last as long as the session
// on a device the person ticked as their own, and until the browser closes
// on any other. The answer says which page the link opens, when it opens
// one, and whether the person is to choose which of their customers to
// open.
func (h *Handler) postSessions(c *gin.Context) {
	var req signInRequest
	if !response.Bind(c, &req) {
		return
	}
	var (
		in  *portal.SignedIn
		err error
	)
	if req.Token != "" {
		in, err = h.portal.SignInWithLink(c.Request.Context(), req.Token, client(c))
	} else {
		in, err = h.portal.SignInWithPassword(c.Request.Context(), req.Email, req.Password, req.Remember, client(c))
	}
	if err != nil {
		response.Fail(c, err)
		return
	}
	h.cookies.SetCustomerSession(c, in.Token, h.portal.CookieFor(&in.Session))
	// Signed in, the session stands whatever comes next: what the frame says
	// of it is asked again with GET /portal/session should it fail here.
	about, err := h.portal.About(c.Request.Context(), &in.Principal)
	if err != nil {
		response.Fail(c, err)
		return
	}
	response.Created(c, signedInResponse{
		sessionResponse: h.newSessionResponse(&in.Principal, about), Opens: in.Opens, Choose: in.Choose,
	})
}
