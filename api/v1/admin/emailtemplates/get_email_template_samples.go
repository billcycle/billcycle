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

// getEmailTemplateSamples lists the kind's last sendings, the newest first,
// that Preview with offers to fill the template in from.
func (h *Handler) getEmailTemplateSamples(c *gin.Context) {
	samples, err := h.templates.Samples(c.Request.Context(), c.Param("kind"))
	if err != nil {
		response.Fail(c, err)
		return
	}
	out := make([]sampleResponse, 0, len(samples))
	for _, s := range samples {
		out = append(out, sampleResponse{ID: s.ID, At: s.At, To: s.To, Customer: s.Customer, Number: s.Number})
	}
	response.Items(c, out)
}
