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

	"github.com/billcycle/billcycle/middlewares/response"
)

// getInvoicesPDFs is the sent invoices with the numbers given
// (?number=INV-2026-0001&number=INV-2026-0002) as their PDFs in one zip,
// saved under its name: what the list's Download PDFs downloads.
func (h *Handler) getInvoicesPDFs(c *gin.Context) {
	f, err := h.invoices.PDFs(c.Request.Context(), c.QueryArray("number"))
	if err != nil {
		response.Fail(c, err)
		return
	}
	response.File(c, "application/zip", f.Name, f.Data, true)
}
