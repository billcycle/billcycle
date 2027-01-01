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

package paymentevents

import "github.com/gin-gonic/gin"

// RegisterRoutes adds Payment events. see may read every event, how many
// failed that nobody has dealt with, and one event with its tries and what
// the provider sent; resend may deal with one that failed, by replaying it or
// marking it handled. An event is named by the provider's ID for it.
func RegisterRoutes(see, resend *gin.RouterGroup, h *Handler) {
	see.GET("/payment-events", h.getPaymentEvents)
	see.GET("/payment-events/failed", h.getFailed)
	see.GET("/payment-events/:event", h.getPaymentEvent)
	resend.POST("/payment-events/:event/replays", h.postPaymentEventReplays)
	resend.PUT("/payment-events/:event/handled", h.putPaymentEventHandled)
}
