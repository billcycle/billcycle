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

// RegisterRoutes adds a customer's subscriptions: see may read them, cancel
// may cancel one while Settings › Customer portal lets customers cancel, and
// change may keep one cancelled after all, or ask to change one. The account
// owners decide each, and staff viewing the portal as them never do.
func RegisterRoutes(see, cancel, change *gin.RouterGroup, h *Handler) {
	see.GET("/subscriptions", h.getSubscriptions)
	see.GET("/subscriptions/:id", h.getSubscription)
	cancel.POST("/subscriptions/:id/cancel", h.postCancel)
	change.POST("/subscriptions/:id/keep", h.postKeep)
	change.POST("/subscriptions/:id/change", h.postChange)
}
