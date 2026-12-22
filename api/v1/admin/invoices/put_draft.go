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

package invoices

import (
	"github.com/gin-gonic/gin"

	"github.com/billcycle/billcycle/middlewares"
	"github.com/billcycle/billcycle/middlewares/response"
)

// putDraft saves the editor over a draft, its lines and taxes replaced and
// its totals worked out again. Saved as it was, nothing is written. An
// invoice sent since is refused with 409: it is kept as it was sent.
func (h *Handler) putDraft(c *gin.Context) {
	id, ok := response.PathID(c, "id")
	if !ok {
		return
	}
	var req invoiceRequest
	if !response.Bind(c, &req) {
		return
	}
	p, _ := middlewares.Staff(c)
	d, err := h.invoices.Change(c.Request.Context(), p.Actor(), id, req.input())
	if err != nil {
		response.Fail(c, err)
		return
	}
	response.OK(c, newDraftResponse(response.Locale(c), d, h.invoices.Local))
}
