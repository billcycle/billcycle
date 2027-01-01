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

	"github.com/billcycle/billcycle/middlewares/response"
)

// postEmailTemplatePreview writes the template as it is typed, unsaved, for
// the editor's preview: refused with 422, naming the part and the line, as a
// save would be. It changes nothing, so whoever may read the templates may
// preview one.
func (h *Handler) postEmailTemplatePreview(c *gin.Context) {
	var req draftRequest
	if !response.Bind(c, &req) {
		return
	}
	got, err := h.templates.Preview(c.Request.Context(), c.Param("kind"), req.language(), req.draft(), req.Sample)
	if err != nil {
		response.Fail(c, err)
		return
	}
	response.OK(c, previewResponse{Subject: got.Subject, HTML: got.HTML})
}
