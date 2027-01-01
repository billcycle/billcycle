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

package taxes

import (
	"net/http"

	"github.com/gin-gonic/gin"

	"github.com/billcycle/billcycle/middlewares"
	"github.com/billcycle/billcycle/middlewares/response"
	taxsvc "github.com/billcycle/billcycle/services/taxes"
)

// putRegion saves a listed place's taxes and its towns' rates, and answers
// with the page.
func (h *Handler) putRegion(c *gin.Context) {
	id, ok := response.PathID(c, "id")
	if !ok {
		return
	}
	var req regionEditRequest
	if !response.Bind(c, &req) {
		return
	}
	p, _ := middlewares.Staff(c)
	if _, err := h.taxes.EditRegion(c.Request.Context(), p.Actor(), id, taxsvc.RegionEdit{
		Taxes: charged(req.Taxes), Locals: locals(req.Locals), ReverseCharge: req.ReverseCharge,
	}); err != nil {
		response.Fail(c, err)
		return
	}
	h.answer(c, http.StatusOK)
}
