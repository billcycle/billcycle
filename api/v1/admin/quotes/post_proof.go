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

package quotes

import (
	"github.com/gin-gonic/gin"

	"github.com/billcycle/billcycle/middlewares"
	"github.com/billcycle/billcycle/middlewares/response"
	"github.com/billcycle/billcycle/services/files"
)

// postProof keeps a file chosen in Approve for them as the proof of the yes
// it records, sent as the form's file: the email it came in, saved as a
// .eml, or the page they signed, as a PDF or a picture. It stays unkept, and
// served to nobody, until the approval is recorded naming it (proof), which
// keeps it with the decision. Only a quote waiting on its customer takes
// one; any other is a 409.
func (h *Handler) postProof(c *gin.Context) {
	up, ok := response.Upload(c, files.MaxCopy)
	if !ok {
		return
	}
	p, _ := middlewares.Staff(c)
	f, err := h.quotes.Proof(c.Request.Context(), p.Actor(), c.Param("number"), up.Name, up.Data)
	if err != nil {
		response.Fail(c, err)
		return
	}
	response.Created(c, newProofResponse(f))
}
