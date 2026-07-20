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

package session

import (
	"github.com/gin-gonic/gin"

	"github.com/billcycle/billcycle/middlewares"
	"github.com/billcycle/billcycle/middlewares/response"
	"github.com/billcycle/billcycle/models"
)

// getAccounts lists the customers the person signed in may sign in for, by
// name, with where each stands, for Choose an account and the switcher.
func (h *Handler) getAccounts(c *gin.Context) {
	p, _ := middlewares.Customer(c)
	all, err := h.portal.Accounts(c.Request.Context(), p)
	if err != nil {
		response.Fail(c, err)
		return
	}
	cs := make([]models.Customer, 0, len(all))
	for _, a := range all {
		cs = append(cs, a.Customer)
	}
	standings, err := h.invoices.Standings(c.Request.Context(), cs)
	if err != nil {
		response.Fail(c, err)
		return
	}
	response.Items(c, newAccountResponses(p, all, standings))
}
