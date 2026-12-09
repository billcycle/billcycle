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

	"github.com/billcycle/billcycle/middlewares"
	"github.com/billcycle/billcycle/middlewares/response"
	"github.com/billcycle/billcycle/services/mail"
)

// putEmailTemplate saves the kind's template in the language, in place of
// the one before it or BillCycle's own, and answers with it as the editor
// opens it again. A template that is refused is answered with 422, naming
// the part and the line.
func (h *Handler) putEmailTemplate(c *gin.Context) {
	if err := h.mayChange(c); err != nil {
		response.Fail(c, err)
		return
	}
	var req saveRequest
	if !response.Bind(c, &req) {
		return
	}
	p, _ := middlewares.Staff(c)
	got, err := h.templates.Save(c.Request.Context(), p.Actor(), c.Param("kind"), c.Param("language"),
		mail.Draft{Subject: req.Subject, HTML: req.HTML})
	if err != nil {
		response.Fail(c, err)
		return
	}
	response.OK(c, newTemplateResponse(response.Locale(c), got))
}
