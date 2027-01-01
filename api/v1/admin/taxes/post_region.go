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

// postRegion lists a place with its taxes, charged from today, and answers
// with the page. One listed already is refused with 409.
func (h *Handler) postRegion(c *gin.Context) {
	var req regionRequest
	if !response.Bind(c, &req) {
		return
	}
	p, _ := middlewares.Staff(c)
	if _, err := h.taxes.AddRegion(c.Request.Context(), p.Actor(), taxsvc.RegionInput{
		Country: req.Country, Region: req.Region, Taxes: charged(req.Taxes), Locals: locals(req.Locals),
		ReverseCharge: req.ReverseCharge,
	}); err != nil {
		response.Fail(c, err)
		return
	}
	h.answer(c, http.StatusCreated)
}
