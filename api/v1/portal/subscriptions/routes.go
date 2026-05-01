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

package subscriptions

import "github.com/gin-gonic/gin"

// RegisterRoutes adds a customer's subscriptions, which need them signed in
// to read, and acting for themselves to cancel, keep or ask to change: staff
// viewing the portal as the customer decide nothing for them.
func RegisterRoutes(customer, acting *gin.RouterGroup, h *Handler) {
	customer.GET("/subscriptions", h.getSubscriptions)
	customer.GET("/subscriptions/:id", h.getSubscription)
	acting.POST("/subscriptions/:id/cancel", h.postCancel)
	acting.POST("/subscriptions/:id/keep", h.postKeep)
	acting.POST("/subscriptions/:id/change", h.postChange)
}
