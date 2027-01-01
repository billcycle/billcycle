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
	"strings"

	"github.com/gin-gonic/gin"

	"github.com/billcycle/billcycle/middlewares/response"
	taxsvc "github.com/billcycle/billcycle/services/taxes"
	"github.com/billcycle/billcycle/utils"
)

// getPlace is what a customer at the place asked about would pay today:
// country is the two-letter code, region the state as typed (VT or
// Vermont), city the town, and tax_id their Tax ID, as the customer form has
// them.
func (h *Handler) getPlace(c *gin.Context) {
	country := strings.ToUpper(strings.TrimSpace(c.Query("country")))
	place := taxsvc.Place{
		Country: country, Region: utils.Region(country, c.Query("region")), City: c.Query("city"), TaxID: c.Query("tax_id"),
	}
	r, err := h.taxes.For(c.Request.Context(), place, false, h.taxes.Today())
	if err != nil {
		response.Fail(c, err)
		return
	}
	response.OK(c, newTaxResponse(r))
}
