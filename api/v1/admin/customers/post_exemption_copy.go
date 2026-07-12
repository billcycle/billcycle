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
	"github.com/billcycle/billcycle/services/files"
)

// postExemptionCopy keeps a file chosen on a customer's form as a copy of
// their tax exemption certificate, sent as the form's file: a PDF, or a PNG
// or JPEG picture. It stays unkept, and served to nobody, until the customer
// is saved naming it (exemption_copy), which keeps it. It is asked of no
// customer in particular, as a new customer's form attaches one before
// there is a customer to name.
func (h *Handler) postExemptionCopy(c *gin.Context) {
	up, ok := response.Upload(c, files.MaxCopy)
	if !ok {
		return
	}
	p, _ := middlewares.Staff(c)
	f, err := h.customers.UploadCopy(c.Request.Context(), p.Actor(), up.Name, up.Data)
	if err != nil {
		response.Fail(c, err)
		return
	}
	response.Created(c, newCopyResponse(f))
}
