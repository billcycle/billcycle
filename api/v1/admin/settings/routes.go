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

package settings

import "github.com/gin-gonic/gin"

// RegisterRoutes adds the settings. see may read every one, what Settings ›
// Customer portal says beside its own, and the check of the domain email is
// from, which Sending mail shows; billing may change the
// business's own (Settings › General), how it looks to its customers, and
// the pictures it uploads for that (Settings › Branding), how its invoices
// are numbered and drawn (Settings › Invoices & quotes), how it charges tax
// (Settings › Taxes), when reminders go (Settings › Late fees) and what its
// customers can do in the portal (Settings › Customer portal); payments may
// change how customers pay (Settings › Payments, but for the providers'
// keys) and how autopay charges them (Settings › Autopay & retries);
// providers may change how mail is sent (Settings › Sending mail), which
// decides where every email, a password reset link among them, goes, and the
// payment providers' keys, which decide where the money goes, and try either
// before saving, and check the domain email is from again; team may change how staff sign in (Settings › Staff
// sign-in), as it may change who they are, and test the directory before
// saving; server may change how the server logs (Settings › Server).
// revoke, billing with the password typed lately, may stop every link sent
// to customers at once (Customer portal's Revoke every link), which cannot
// be undone. A section's path is its name as an address writes it, with
// hyphens: late_fees is /settings/late-fees.
func RegisterRoutes(see, billing, revoke, payments, providers, team, server *gin.RouterGroup, h *Handler) {
	see.GET("/settings", h.getSettings)
	see.GET("/settings/portal/facts", h.getPortalFacts)
	see.GET("/settings/signin/facts", h.getSignInFacts)
	billing.PATCH("/settings/general", h.patchGeneral)
	billing.PATCH("/settings/branding", h.patchBranding)
	billing.POST("/settings/branding/files", h.postBrandingFiles)
	billing.PATCH("/settings/invoicing", h.patchInvoicing)
	billing.PATCH("/settings/taxes", h.patchTaxes)
	billing.PATCH("/settings/late-fees", h.patchLateFees)
	billing.PATCH("/settings/portal", h.patchPortal)
	revoke.POST("/settings/portal/revocations", h.postPortalRevocations)
	payments.PATCH("/settings/payments", h.patchPayments)
	payments.PATCH("/settings/autopay", h.patchAutopay)
	providers.PATCH("/settings/mail", h.patchMail)
	providers.POST("/settings/mail/tests", h.postMailTests)
	providers.POST("/settings/mail/bounces/tests", h.postMailBouncesTests)
	see.GET("/settings/mail/domain", h.getMailDomain)
	providers.POST("/settings/mail/domain/checks", h.postMailDomainChecks)
	providers.PATCH("/settings/stripe", h.patchStripe)
	providers.POST("/settings/stripe/checks", h.postStripeChecks)
	providers.PATCH("/settings/paypal", h.patchPayPal)
	providers.POST("/settings/paypal/checks", h.postPayPalChecks)
	team.PATCH("/settings/signin", h.patchSignIn)
	team.POST("/settings/signin/directory-tests", h.postSignInDirectoryTests)
	server.PATCH("/settings/server", h.patchServer)
}
