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

package business

import (
	"github.com/gin-gonic/gin"

	"github.com/billcycle/billcycle/middlewares"
	"github.com/billcycle/billcycle/middlewares/response"
)

// getBusiness is the business's name, its billing email and phone, and its
// time zone and languages, as the settings stand now, the version of
// BillCycle, where customers sign in, how the business looks, what customers
// can do in the portal, the portal's notice while it shows, and whether
// customers can pay online. A look that cannot be read is left out rather
// than failing the rest, which every page needs: the page is BillCycle's.
func (h *Handler) getBusiness(c *gin.Context) {
	now := h.settings.Current()
	general := now.General
	out := businessResponse{
		Name:     general.BusinessName,
		Email:    general.BillingEmail,
		Phone:    general.Phone,
		Version:  h.version,
		Site:     h.site,
		TimeZone: general.TimeZone,
		Language: general.Language, Languages: general.Written(),
		Portal: newPortalResponse(now.Portal),
		Notice: h.settings.Notice(),
		CanPay: h.payments.CanPay(),
	}
	if b, err := h.brand.Current(c.Request.Context()); err == nil {
		out.Brand = newBrandResponse(b)
	} else {
		middlewares.Logger(c).Warn("the business's look could not be read for the foot", "error", err)
	}
	response.OK(c, out)
}
