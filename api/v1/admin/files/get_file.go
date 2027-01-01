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

package files

import (
	"github.com/gin-gonic/gin"

	"github.com/billcycle/billcycle/middlewares/response"
)

// getFile downloads the file :id, a kept proof or certificate, as an
// attachment of the type its bytes were found to be, under the name it was
// uploaded with. A brand picture, and a file nothing names yet, is a 404,
// as is a file that is not there.
//
// The answer carries a policy of its own, which lets nothing in it run or
// load, should a browser ever show it rather than save it.
func (h *Handler) getFile(c *gin.Context) {
	id, ok := response.PathID(c, "id")
	if !ok {
		return
	}
	f, err := h.files.Attachment(c.Request.Context(), id)
	if err != nil {
		response.Fail(c, err)
		return
	}
	c.Header("Content-Security-Policy", "default-src 'none'; sandbox")
	response.File(c, f.ContentType, f.Name, f.Content, true)
}
