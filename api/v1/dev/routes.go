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

import "github.com/gin-gonic/gin"

// RegisterSiteRoutes adds the stand-in's bank to site, the site's own group
// with no credential, as a bank's window has none of BillCycle's, and the two
// of PayPal's stand-in's approval page, as PayPal's page has none either.
func RegisterSiteRoutes(site *gin.RouterGroup, h *Handler) {
	site.POST("/dev/authentications", h.postAuthentications)
	site.GET("/dev/paypal/:token", h.getPayPal)
	site.POST("/dev/paypal/:token/answers", h.postPayPalAnswers)
}

// RegisterAdminRoutes adds what admin does with the stand-ins: their dashboard
// to dashboard, for whoever holds the provider's keys, with settling a capture
// PayPal's held back and taking a saved method off; the hurrying of the
// events' tries to replay, for whoever may replay an event; the runs, the
// card reminders and the morning's late fees and reminders to send, for
// whoever may set subscriptions up and send reminders; autopay's charges to
// charge, for whoever may charge a saved card; and the milestones' run to
// bill, for whoever may invoice a project's work.
func RegisterAdminRoutes(dashboard, replay, send, charge, bill *gin.RouterGroup, h *Handler) {
	dashboard.POST("/dev/payments/:number/events", h.postPaymentEvents)
	dashboard.POST("/dev/paypal/:token/events", h.postPayPalEvents)
	dashboard.POST("/dev/payment-methods/:id/events", h.postPaymentMethodEvents)
	dashboard.PUT("/dev/outage", h.putOutage)
	replay.POST("/dev/payment-events/tries", h.postPaymentEventTries)
	send.POST("/dev/subscriptions/runs", h.postSubscriptionRuns)
	send.POST("/dev/cards/reminders", h.postCardReminders)
	send.POST("/dev/reminders", h.postReminders)
	charge.POST("/dev/autopay", h.postAutopay)
	bill.POST("/dev/milestones/runs", h.postMilestoneRuns)
}
