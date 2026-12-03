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
	"strings"

	"github.com/gin-gonic/gin"

	"github.com/billcycle/billcycle/middlewares"
	"github.com/billcycle/billcycle/middlewares/response"
)

// postEURate sets the rate of VAT in a country of the European Union, by its
// two-letter code, from a day, in place of its standard rate, and answers with
// the page.
func (h *Handler) postEURate(c *gin.Context) {
	var req scheduleRequest
	if !response.Bind(c, &req) {
		return
	}
	p, _ := middlewares.Staff(c)
	if err := h.taxes.ScheduleEURate(c.Request.Context(), p.Actor(), euCountry(c), req.Rate, req.From); err != nil {
		response.Fail(c, err)
		return
	}
	h.answer(c, http.StatusCreated)
}

// euCountry is the country a request's path names.
func euCountry(c *gin.Context) string { return strings.ToUpper(c.Param("country")) }
