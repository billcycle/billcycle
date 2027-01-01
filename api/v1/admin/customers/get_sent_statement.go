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

	"github.com/billcycle/billcycle/middlewares/response"
)

// getSentStatement is a statement the customer was emailed, as the PDF they
// have: shown in the browser, or saved under its file's name with
// ?download=1.
func (h *Handler) getSentStatement(c *gin.Context) {
	id, ok := response.PathID(c, "id")
	if !ok {
		return
	}
	found, err := h.customers.Get(c.Request.Context(), c.Param("slug"))
	if err != nil {
		response.Fail(c, err)
		return
	}
	f, err := h.invoices.SentStatement(c.Request.Context(), found.ID, id)
	if err != nil {
		response.Fail(c, err)
		return
	}
	response.File(c, "application/pdf", f.Name, f.Data, c.Query("download") == "1")
}
