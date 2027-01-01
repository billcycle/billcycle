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

package emailtemplates

import (
	"github.com/gin-gonic/gin"

	"github.com/billcycle/billcycle/apierr"
	"github.com/billcycle/billcycle/middlewares"
	"github.com/billcycle/billcycle/middlewares/response"
)

// postEmailTemplateTest sends the template as it is typed, unsaved, to the
// signed-in member of staff's own address, and says what came of it: never
// to an address the request names, so that a test is only ever to whoever
// sent it. Sent or refused by the mail server, the answer is 200; with no
// address of their own, or nowhere for email to go, it is refused.
func (h *Handler) postEmailTemplateTest(c *gin.Context) {
	if err := h.mayChange(c); err != nil {
		response.Fail(c, err)
		return
	}
	var req draftRequest
	if !response.Bind(c, &req) {
		return
	}
	p, _ := middlewares.Staff(c)
	got, err := h.templates.Test(c.Request.Context(), p.Actor(), p.Staff.Email, c.Param("kind"), req.language(),
		req.draft(), req.Sample)
	if err != nil {
		response.Fail(c, err)
		return
	}
	response.OK(c, testResponse{To: got.To, Sent: got.Sent, Problem: apierr.Retold(response.Locale(c), got.Problem)})
}
