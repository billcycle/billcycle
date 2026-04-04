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

package dev

import (
	"github.com/gin-gonic/gin"

	"github.com/billcycle/billcycle/middlewares/response"
)

// putOutage puts the stand-in out of BillCycle's reach, or back in it
// (devpay.Provider.SetDown): while it is out, paying, refunding and applying
// payment events fail as they would with Stripe's API out of reach, and
// what is done at the stand-in itself still tells BillCycle.
func (h *Handler) putOutage(c *gin.Context) {
	var req outageRequest
	if !response.Bind(c, &req) {
		return
	}
	h.bank.SetDown(req.On)
	response.NoContent(c)
}
