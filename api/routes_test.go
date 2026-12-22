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

package api_test

import (
	"context"
	"database/sql"
	"errors"
	"io"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"slices"
	"sort"
	"strings"
	"testing"

	"github.com/gin-gonic/gin"
	"gorm.io/gorm"

	"github.com/billcycle/billcycle/api"
	"github.com/billcycle/billcycle/api/metrics"
	"github.com/billcycle/billcycle/config"
	"github.com/billcycle/billcycle/migrations"
	"github.com/billcycle/billcycle/services/earlier"
	"github.com/billcycle/billcycle/services/payments/devpay"
	"github.com/billcycle/billcycle/services/payments/devpaypal"
	"github.com/billcycle/billcycle/services/staff"
	"github.com/billcycle/billcycle/testsupport"
)

func newRouter(t *testing.T) *gin.Engine {
	t.Helper()
	gin.SetMode(gin.TestMode)

	log := slog.New(slog.NewTextHandler(io.Discard, nil))
	d := api.Deps{
		Config: config.Load(config.Build{}),
		Log:    log,
	}
	gdb := testsupport.OpenDB(t)
	if err := migrations.Run(gdb); err != nil {
		t.Fatalf("migrate: %v", err)
	}
	d.DB = gdb
	d.Staff = staff.New(gdb, staff.Options{}, log)
	// The earlier links an import kept, of which there are none here.
	d.Earlier = earlier.New(gdb, nil)

	r := gin.New()
	api.RegisterAPI(r, d)
	api.RegisterFallback(r, d)
	return r
}

// TestRouteTable asserts the complete set of routes. A new endpoint needs a
// line here, which is the point: adding a route is a decision someone should
// see in review, including which tier it was registered on.
func TestRouteTable(t *testing.T) {
	want := []string{
		"DELETE /api/v1/admin/custom-fields/:id",
		"DELETE /api/v1/admin/customers/:slug/archive",
		"DELETE /api/v1/admin/customers/:slug/people/:id",
		"DELETE /api/v1/admin/email-templates/:kind/:language",
		"DELETE /api/v1/admin/imports/:id",
		"DELETE /api/v1/admin/invoices/:number/late-fees/:fee",
		"DELETE /api/v1/admin/invoices/drafts/:id",
		"DELETE /api/v1/admin/invoices/drafts/:id/schedule",
		"DELETE /api/v1/admin/payments/autopay/:customer",
		"DELETE /api/v1/admin/payments/methods/:customer/:id",
		"DELETE /api/v1/admin/products/:slug/archive",
		"DELETE /api/v1/admin/profile/sessions",
		"DELETE /api/v1/admin/profile/sessions/:id",
		"DELETE /api/v1/admin/projects/:id/tasks/:task",
		"DELETE /api/v1/admin/quotes/:number",
		"DELETE /api/v1/admin/sessions/current",
		"DELETE /api/v1/admin/taxes/eu/:country/rates",
		"DELETE /api/v1/admin/taxes/rates/:id",
		"DELETE /api/v1/admin/taxes/regions/:id",
		"DELETE /api/v1/admin/team/:id/lock",
		"DELETE /api/v1/admin/team/:id/two-step",
		"DELETE /api/v1/admin/time/:id",
		"DELETE /api/v1/admin/timers/:id",
		"DELETE /api/v1/portal/account/addresses/:email",
		"DELETE /api/v1/portal/autopay",
		"DELETE /api/v1/portal/payment-methods/:id",
		"DELETE /api/v1/portal/people/:id",
		"DELETE /api/v1/portal/sessions/current",
		"DELETE /api/v1/portal/signing-in/password",
		"DELETE /api/v1/portal/signing-in/sessions",
		"DELETE /api/v1/portal/signing-in/sessions/:id",
		"GET /api/v1/admin/activity",
		"GET /api/v1/admin/activity/:id",
		"GET /api/v1/admin/activity/choices",
		"GET /api/v1/admin/business",
		"GET /api/v1/admin/counters",
		"GET /api/v1/admin/credit-notes",
		"GET /api/v1/admin/credit-notes/:number",
		"GET /api/v1/admin/credit-notes/:number/pdf",
		"GET /api/v1/admin/credit-notes/credit",
		"GET /api/v1/admin/custom-fields",
		"GET /api/v1/admin/customers",
		"GET /api/v1/admin/customers/:slug",
		"GET /api/v1/admin/customers/:slug/account",
		"GET /api/v1/admin/customers/:slug/activity",
		"GET /api/v1/admin/customers/:slug/notes",
		"GET /api/v1/admin/customers/:slug/people",
		"GET /api/v1/admin/customers/:slug/projects",
		"GET /api/v1/admin/customers/:slug/statement",
		"GET /api/v1/admin/customers/:slug/statement/outgoing",
		"GET /api/v1/admin/customers/:slug/statements/:id",
		"GET /api/v1/admin/customers/choices",
		"GET /api/v1/admin/customers/statements/outgoing",
		"GET /api/v1/admin/email-templates",
		"GET /api/v1/admin/email-templates/:kind",
		"GET /api/v1/admin/email-templates/:kind/samples",
		"GET /api/v1/admin/emails",
		"GET /api/v1/admin/emails/:id",
		"GET /api/v1/admin/emails/:id/message",
		"GET /api/v1/admin/emails/coming-up",
		"GET /api/v1/admin/emails/coming-up/invoices/:id",
		"GET /api/v1/admin/emails/coming-up/quotes/:number",
		"GET /api/v1/admin/emails/coming-up/reminders/:number/:day",
		"GET /api/v1/admin/emails/coming-up/runs/:id/:day",
		"GET /api/v1/admin/emails/failed",
		"GET /api/v1/admin/exports",
		"GET /api/v1/admin/exports/:id",
		"GET /api/v1/admin/exports/:id/file",
		"GET /api/v1/admin/files/:id",
		"GET /api/v1/admin/home",
		"GET /api/v1/admin/import-samples/:name",
		"GET /api/v1/admin/imports",
		"GET /api/v1/admin/imports/:id",
		"GET /api/v1/admin/invoices",
		"GET /api/v1/admin/invoices/:number",
		"GET /api/v1/admin/invoices/:number/email",
		"GET /api/v1/admin/invoices/:number/pdf",
		"GET /api/v1/admin/invoices/choices",
		"GET /api/v1/admin/invoices/drafts/:id",
		"GET /api/v1/admin/invoices/drafts/:id/email",
		"GET /api/v1/admin/invoices/overdue",
		"GET /api/v1/admin/invoices/pdfs",
		"GET /api/v1/admin/payment-events",
		"GET /api/v1/admin/payment-events/:event",
		"GET /api/v1/admin/payment-events/failed",
		"GET /api/v1/admin/payments",
		"GET /api/v1/admin/payments/:number",
		"GET /api/v1/admin/payments/:number/receipt",
		"GET /api/v1/admin/payments/autopay/:customer",
		"GET /api/v1/admin/payments/choices",
		"GET /api/v1/admin/payments/credit/:customer",
		"GET /api/v1/admin/payments/methods/:customer",
		"GET /api/v1/admin/payments/open/:customer",
		"GET /api/v1/admin/payments/refunds",
		"GET /api/v1/admin/payments/tries",
		"GET /api/v1/admin/payments/tries/:invoice",
		"GET /api/v1/admin/payments/tries/:invoice/:attempt",
		"GET /api/v1/admin/products",
		"GET /api/v1/admin/products/:slug",
		"GET /api/v1/admin/profile/notices",
		"GET /api/v1/admin/profile/sessions",
		"GET /api/v1/admin/projects",
		"GET /api/v1/admin/projects/:id",
		"GET /api/v1/admin/projects/:id/unbilled",
		"GET /api/v1/admin/projects/choices",
		"GET /api/v1/admin/quotes",
		"GET /api/v1/admin/quotes/:number",
		"GET /api/v1/admin/quotes/:number/outgoing",
		"GET /api/v1/admin/quotes/:number/pdf",
		"GET /api/v1/admin/quotes/choices",
		"GET /api/v1/admin/quotes/waiting",
		"GET /api/v1/admin/reports/aging",
		"GET /api/v1/admin/reports/fees",
		"GET /api/v1/admin/reports/methods",
		"GET /api/v1/admin/reports/mrr",
		"GET /api/v1/admin/reports/revenue",
		"GET /api/v1/admin/reports/tax",
		"GET /api/v1/admin/reports/time",
		"GET /api/v1/admin/roles",
		"GET /api/v1/admin/search",
		"GET /api/v1/admin/search/opened",
		"GET /api/v1/admin/server",
		"GET /api/v1/admin/session",
		"GET /api/v1/admin/settings",
		"GET /api/v1/admin/settings/mail/domain",
		"GET /api/v1/admin/settings/portal/facts",
		"GET /api/v1/admin/settings/signin/facts",
		"GET /api/v1/admin/setup",
		"GET /api/v1/admin/subscriptions",
		"GET /api/v1/admin/subscriptions/:id",
		"GET /api/v1/admin/subscriptions/failing",
		"GET /api/v1/admin/taxes",
		"GET /api/v1/admin/taxes/place",
		"GET /api/v1/admin/team",
		"GET /api/v1/admin/time",
		"GET /api/v1/admin/time/choices",
		"GET /api/v1/admin/time/days/:date",
		"GET /api/v1/admin/timers",
		"GET /api/v1/business",
		"GET /api/v1/links/:token",
		"GET /api/v1/links/:token/pdf",
		"GET /api/v1/links/:token/receipts/:number",
		"GET /api/v1/portal/account",
		"GET /api/v1/portal/accounts",
		"GET /api/v1/portal/autopay",
		"GET /api/v1/portal/credit-notes/:number/pdf",
		"GET /api/v1/portal/emails",
		"GET /api/v1/portal/emails/:id",
		"GET /api/v1/portal/invoices",
		"GET /api/v1/portal/invoices/:number",
		"GET /api/v1/portal/invoices/:number/pdf",
		"GET /api/v1/portal/overview",
		"GET /api/v1/portal/pay",
		"GET /api/v1/portal/payment-methods",
		"GET /api/v1/portal/payments",
		"GET /api/v1/portal/payments/:number",
		"GET /api/v1/portal/payments/:number/receipt",
		"GET /api/v1/portal/people",
		"GET /api/v1/portal/quotes",
		"GET /api/v1/portal/quotes/:number",
		"GET /api/v1/portal/quotes/:number/pdf",
		"GET /api/v1/portal/quotes/waiting",
		"GET /api/v1/portal/session",
		"GET /api/v1/portal/signing-in",
		"GET /api/v1/portal/statement",
		"GET /api/v1/portal/statements/:id",
		"GET /api/v1/portal/subscriptions",
		"GET /api/v1/portal/subscriptions/:id",
		"GET /api/v1/quote-links/:token",
		"GET /api/v1/quote-links/:token/pdf",
		"GET /api/v1/receipt-links/:token",
		"GET /api/v1/receipt-links/:token/pdf",
		"GET /brand/:name",
		"GET /health",
		"PATCH /api/v1/admin/customers/:slug/notes/:id",
		"PATCH /api/v1/admin/profile",
		"PATCH /api/v1/admin/settings/autopay",
		"PATCH /api/v1/admin/settings/branding",
		"PATCH /api/v1/admin/settings/general",
		"PATCH /api/v1/admin/settings/invoicing",
		"PATCH /api/v1/admin/settings/late-fees",
		"PATCH /api/v1/admin/settings/mail",
		"PATCH /api/v1/admin/settings/payments",
		"PATCH /api/v1/admin/settings/paypal",
		"PATCH /api/v1/admin/settings/portal",
		"PATCH /api/v1/admin/settings/server",
		"PATCH /api/v1/admin/settings/signin",
		"PATCH /api/v1/admin/settings/stripe",
		"PATCH /api/v1/admin/settings/taxes",
		"PATCH /api/v1/admin/team/:id",
		"POST /api/v1/admin/credit-notes",
		"POST /api/v1/admin/credit-notes/:number/refund",
		"POST /api/v1/admin/credit-notes/:number/send",
		"POST /api/v1/admin/credit-notes/refunded",
		"POST /api/v1/admin/credit-notes/work-out",
		"POST /api/v1/admin/custom-fields",
		"POST /api/v1/admin/customers",
		"POST /api/v1/admin/customers/:slug/notes",
		"POST /api/v1/admin/customers/:slug/people",
		"POST /api/v1/admin/customers/:slug/people/:id/sign-in-links",
		"POST /api/v1/admin/customers/:slug/sign-in-links",
		"POST /api/v1/admin/customers/:slug/statements",
		"POST /api/v1/admin/customers/:slug/views",
		"POST /api/v1/admin/customers/checks",
		"POST /api/v1/admin/customers/exemption-copies",
		"POST /api/v1/admin/customers/invitations",
		"POST /api/v1/admin/customers/statements",
		"POST /api/v1/admin/email-templates/:kind/previews",
		"POST /api/v1/admin/email-templates/:kind/tests",
		"POST /api/v1/admin/emails/:id/resend",
		"POST /api/v1/admin/exports/accountant",
		"POST /api/v1/admin/exports/everything",
		"POST /api/v1/admin/first-password/checks",
		"POST /api/v1/admin/imports",
		"POST /api/v1/admin/imports/:id/dry-runs",
		"POST /api/v1/admin/imports/:id/reversals",
		"POST /api/v1/admin/imports/:id/runs",
		"POST /api/v1/admin/invoices",
		"POST /api/v1/admin/invoices/:number/link",
		"POST /api/v1/admin/invoices/:number/reminders",
		"POST /api/v1/admin/invoices/:number/send",
		"POST /api/v1/admin/invoices/drafts/:id/schedule",
		"POST /api/v1/admin/invoices/drafts/:id/send",
		"POST /api/v1/admin/invoices/drafts/:id/time",
		"POST /api/v1/admin/invoices/overdue/reminders",
		"POST /api/v1/admin/invoices/reminders",
		"POST /api/v1/admin/invoices/work-out",
		"POST /api/v1/admin/password-resets",
		"POST /api/v1/admin/password-resets/checks",
		"POST /api/v1/admin/password-resets/confirmations",
		"POST /api/v1/admin/payment-events/:event/replays",
		"POST /api/v1/admin/payments",
		"POST /api/v1/admin/payments/:number/credit",
		"POST /api/v1/admin/payments/:number/refunds",
		"POST /api/v1/admin/payments/autopay/:customer/code",
		"POST /api/v1/admin/payments/autopay/:customer/links",
		"POST /api/v1/admin/payments/charges",
		"POST /api/v1/admin/payments/credit",
		"POST /api/v1/admin/payments/methods/:customer/requests",
		"POST /api/v1/admin/payments/tries/:invoice",
		"POST /api/v1/admin/payments/tries/:invoice/card-requests",
		"POST /api/v1/admin/products",
		"POST /api/v1/admin/projects",
		"POST /api/v1/admin/projects/:id/invoices",
		"POST /api/v1/admin/projects/:id/milestones/:milestone/invoices",
		"POST /api/v1/admin/projects/:id/tasks",
		"POST /api/v1/admin/quotes",
		"POST /api/v1/admin/quotes/:number/approve",
		"POST /api/v1/admin/quotes/:number/proofs",
		"POST /api/v1/admin/quotes/:number/reminders",
		"POST /api/v1/admin/quotes/:number/rest",
		"POST /api/v1/admin/quotes/:number/send",
		"POST /api/v1/admin/quotes/:number/start",
		"POST /api/v1/admin/quotes/work-out",
		"POST /api/v1/admin/sessions",
		"POST /api/v1/admin/sessions/current/backup-codes",
		"POST /api/v1/admin/sessions/current/codes",
		"POST /api/v1/admin/sessions/current/confirmations",
		"POST /api/v1/admin/settings/branding/files",
		"POST /api/v1/admin/settings/mail/bounces/tests",
		"POST /api/v1/admin/settings/mail/domain/checks",
		"POST /api/v1/admin/settings/mail/tests",
		"POST /api/v1/admin/settings/paypal/checks",
		"POST /api/v1/admin/settings/portal/revocations",
		"POST /api/v1/admin/settings/signin/directory-tests",
		"POST /api/v1/admin/settings/stripe/checks",
		"POST /api/v1/admin/setup",
		"POST /api/v1/admin/setup/checks",
		"POST /api/v1/admin/subscriptions",
		"POST /api/v1/admin/subscriptions/:id/end",
		"POST /api/v1/admin/subscriptions/:id/keep",
		"POST /api/v1/admin/subscriptions/:id/pause",
		"POST /api/v1/admin/subscriptions/:id/resume",
		"POST /api/v1/admin/subscriptions/:id/run-now",
		"POST /api/v1/admin/subscriptions/:id/skip",
		"POST /api/v1/admin/subscriptions/work-out",
		"POST /api/v1/admin/taxes/eu/:country/rates",
		"POST /api/v1/admin/taxes/rates",
		"POST /api/v1/admin/taxes/regions",
		"POST /api/v1/admin/taxes/regions/:id/rates",
		"POST /api/v1/admin/team",
		"POST /api/v1/admin/team/:id/password-resets",
		"POST /api/v1/admin/team/:id/temporary-password",
		"POST /api/v1/admin/time",
		"POST /api/v1/admin/timers",
		"POST /api/v1/admin/two-step/backup-codes",
		"POST /api/v1/admin/two-step/setups",
		"POST /api/v1/links/:token/payments",
		"POST /api/v1/links/:token/payments/:reference/returns",
		"POST /api/v1/links/:token/renewals",
		"POST /api/v1/portal/account/addresses",
		"POST /api/v1/portal/payment-methods",
		"POST /api/v1/portal/payment-methods/setups/:setup",
		"POST /api/v1/portal/payments",
		"POST /api/v1/portal/payments/:reference/returns",
		"POST /api/v1/portal/payments/credit",
		"POST /api/v1/portal/people",
		"POST /api/v1/portal/quotes/:number/approve",
		"POST /api/v1/portal/quotes/:number/decline",
		"POST /api/v1/portal/sessions",
		"POST /api/v1/portal/sign-in-links",
		"POST /api/v1/portal/sign-in-links/checks",
		"POST /api/v1/portal/signing-in/password/checks",
		"POST /api/v1/portal/subscriptions/:id/cancel",
		"POST /api/v1/portal/subscriptions/:id/change",
		"POST /api/v1/portal/subscriptions/:id/keep",
		"POST /api/v1/portal/views",
		"POST /api/v1/quote-links/:token/approve",
		"POST /api/v1/quote-links/:token/decline",
		"POST /api/v1/quote-links/:token/renewals",
		"POST /api/v1/webhooks/:provider",
		"PUT /api/v1/admin/counters/:kind",
		"PUT /api/v1/admin/credit-notes/:number/void",
		"PUT /api/v1/admin/custom-fields/:id",
		"PUT /api/v1/admin/customers/:slug",
		"PUT /api/v1/admin/customers/:slug/archive",
		"PUT /api/v1/admin/customers/:slug/people/:id",
		"PUT /api/v1/admin/email-templates/:kind/:language",
		"PUT /api/v1/admin/emails/:id/handled",
		"PUT /api/v1/admin/first-password",
		"PUT /api/v1/admin/invoices/:number/void",
		"PUT /api/v1/admin/invoices/drafts/:id",
		"PUT /api/v1/admin/payment-events/:event/handled",
		"PUT /api/v1/admin/payments/autopay/:customer",
		"PUT /api/v1/admin/products/:slug",
		"PUT /api/v1/admin/products/:slug/archive",
		"PUT /api/v1/admin/profile/notices",
		"PUT /api/v1/admin/profile/password",
		"PUT /api/v1/admin/projects/:id",
		"PUT /api/v1/admin/projects/:id/tasks/:task",
		"PUT /api/v1/admin/quotes/:number",
		"PUT /api/v1/admin/subscriptions/:id",
		"PUT /api/v1/admin/taxes/rates/:id",
		"PUT /api/v1/admin/taxes/regions/:id",
		"PUT /api/v1/admin/time/:id",
		"PUT /api/v1/admin/two-step",
		"PUT /api/v1/portal/account/company",
		"PUT /api/v1/portal/account/currency",
		"PUT /api/v1/portal/account/language",
		"PUT /api/v1/portal/autopay",
		"PUT /api/v1/portal/emails/invoices",
		"PUT /api/v1/portal/emails/quotes",
		"PUT /api/v1/portal/emails/receipts",
		"PUT /api/v1/portal/emails/reminders",
		"PUT /api/v1/portal/people/:id",
		"PUT /api/v1/portal/session/customer",
		"PUT /api/v1/portal/signing-in/password",
	}

	var got []string
	for _, r := range newRouter(t).Routes() {
		// UI routes depend on whether the SPA was built; they are covered by
		// the ui package's own tests.
		if r.Path == "/favicon.ico" || r.Path == "/robots.txt" {
			continue
		}
		got = append(got, r.Method+" "+r.Path)
	}
	sort.Strings(got)

	if strings.Join(got, "\n") != strings.Join(want, "\n") {
		t.Fatalf("route table changed:\n got: %v\nwant: %v", got, want)
	}
}

// With admin at an address of its own, each listener has its own side's routes
// and none of the other's: the site has no admin to ask, and admin nothing of
// the portal's, the links' or the payment providers'. Between them they have
// every route there is, /health and the files of the interface both.
func TestEachListenersRoutes(t *testing.T) {
	log := testsupport.Logger()
	routes := func(part api.Part) map[string]bool {
		r := gin.New()
		d := api.Deps{
			Part: part, Config: config.Load(config.Build{}), Log: log, Metrics: metrics.NewRegistry("test"),
			DevPay: devpay.New(devpay.Options{}, log), DevPayPal: devpaypal.New(devpaypal.Options{}, log),
		}
		api.RegisterAPI(r, d)
		api.RegisterFallback(r, d)
		found := map[string]bool{}
		for _, route := range r.Routes() {
			found[route.Method+" "+route.Path] = true
		}
		return found
	}
	both, site, admin := routes(api.Both), routes(api.SiteOnly), routes(api.AdminOnly)
	shared := []string{"GET /health", "GET /brand/:name", "GET /favicon.ico", "GET /robots.txt"}
	for route := range both {
		admins := strings.Contains(route, " /api/v1/admin/")
		wantSite, wantAdmin := !admins, admins || slices.Contains(shared, route)
		if site[route] != wantSite || admin[route] != wantAdmin {
			t.Errorf("%s: on the site %v, on admin's %v; want %v, %v", route, site[route], admin[route], wantSite, wantAdmin)
		}
	}
	if len(site) == 0 || len(admin) == 0 {
		t.Fatalf("%d routes on the site, %d on admin's", len(site), len(admin))
	}
	for route := range site {
		if !both[route] {
			t.Errorf("%s is on the site alone", route)
		}
	}
	for route := range admin {
		if !both[route] {
			t.Errorf("%s is on admin's alone", route)
		}
	}
}

// The development stand-ins' bank, approval page and dashboards are routes
// of their own, there only when the stand-ins take the payments: a server
// with any other provider has no such addresses, which the route table above
// shows.
func TestTheStandInsRoutesAreMountedWithIt(t *testing.T) {
	log := testsupport.Logger()
	r := gin.New()
	api.RegisterAPI(r, api.Deps{
		Config: config.Load(config.Build{}), Log: log, DevPay: devpay.New(devpay.Options{}, log),
		DevPayPal: devpaypal.New(devpaypal.Options{}, log),
	})
	found := map[string]bool{}
	for _, route := range r.Routes() {
		found[route.Method+" "+route.Path] = true
	}
	for _, want := range []string{
		"POST /api/v1/dev/authentications",
		"GET /api/v1/dev/paypal/:token",
		"POST /api/v1/dev/paypal/:token/answers",
		"POST /api/v1/admin/dev/payments/:number/events",
		"POST /api/v1/admin/dev/paypal/:token/events",
		"POST /api/v1/admin/dev/payment-methods/:id/events",
		"PUT /api/v1/admin/dev/outage",
		"POST /api/v1/admin/dev/payment-events/tries",
		"POST /api/v1/admin/dev/subscriptions/runs",
		"POST /api/v1/admin/dev/cards/reminders",
		"POST /api/v1/admin/dev/reminders",
		"POST /api/v1/admin/dev/autopay",
		"POST /api/v1/admin/dev/milestones/runs",
	} {
		if !found[want] {
			t.Errorf("no %s on a server whose payments the stand-in takes", want)
		}
	}
}

func TestHealth(t *testing.T) {
	rec := do(newRouter(t), http.MethodGet, "/health", "")
	if rec.Code != http.StatusOK || !strings.Contains(rec.Body.String(), `"status":"ok"`) {
		t.Fatalf("health = %d %s", rec.Code, rec.Body)
	}
	if rec.Header().Get("Cache-Control") != "no-store" {
		t.Fatal("/health must never be cached")
	}
}

// Each way the database can be missing is reported as degraded with a 503, so a load
// balancer stops sending customers to a server that cannot answer them, and says
// which way, because a database never configured and one gone away are different
// mornings.
func TestHealthReportsADegradedDatabase(t *testing.T) {
	closed := testsupport.OpenDB(t)
	pool, err := closed.DB()
	if err != nil {
		t.Fatal(err)
	}
	if err := pool.Close(); err != nil {
		t.Fatal(err)
	}

	// A handle on a pool that wraps another and cannot reach it, as a
	// wrapper whose database has gone would be: gorm cannot hand back a pool
	// to ping.
	unwrapped := &gorm.DB{Config: &gorm.Config{ConnPool: lostPool{}}}

	for name, tc := range map[string]struct {
		db   *gorm.DB
		want string
	}{
		"none":   {nil, `"database":"not configured"`},
		"no way": {unwrapped, `"database":"unavailable"`},
		"closed": {closed, `"database":"unreachable"`},
	} {
		t.Run(name, func(t *testing.T) {
			r := gin.New()
			api.RegisterAPI(r, api.Deps{Config: config.Load(config.Build{}), Log: testsupport.Logger(), DB: tc.db})

			rec := do(r, http.MethodGet, "/health", "")
			if rec.Code != http.StatusServiceUnavailable || !strings.Contains(rec.Body.String(), `"status":"degraded"`) ||
				!strings.Contains(rec.Body.String(), tc.want) {
				t.Fatalf("health = %d %s, want 503, degraded and %s", rec.Code, rec.Body, tc.want)
			}
		})
	}
}

// lostPool is a connection pool that wraps a database/sql one and can no
// longer say which. Its statement methods are never reached: /health asks for
// the pool, and stops there.
type lostPool struct{ gorm.ConnPool }

func (lostPool) GetDBConn() (*sql.DB, error) {
	return nil, errors.New("the pool behind this one has gone")
}

// With a registry, /metrics is served, behind the token when one is set:
// what the server counts says how busy it is and with what, which is
// nobody's business but whoever runs it.
func TestMetricsAreServedBehindTheToken(t *testing.T) {
	cfg := config.Load(config.Build{})
	cfg.Server.MetricsToken = "a-scrape-token-of-its-own"
	r := gin.New()
	api.RegisterAPI(r, api.Deps{Config: cfg, Log: testsupport.Logger(), Metrics: metrics.NewRegistry("test")})

	rec := do(r, http.MethodGet, "/metrics", "")
	if rec.Code != http.StatusUnauthorized || !strings.Contains(rec.Body.String(), `"code":"unauthorized"`) {
		t.Fatalf("/metrics without the token = %d %s, want 401 unauthorized", rec.Code, rec.Body)
	}
	req := httptest.NewRequestWithContext(t.Context(), http.MethodGet, "/metrics", nil)
	req.Header.Set("Authorization", "Bearer a-scrape-token-of-its-own")
	rec = httptest.NewRecorder()
	r.ServeHTTP(rec, req)
	if rec.Code != http.StatusOK || !strings.Contains(rec.Body.String(), "billcycle_build_info") {
		t.Fatalf("/metrics with the token = %d %.200s, want the metrics", rec.Code, rec.Body)
	}
}

func TestUnknownAPIPathIsAJSON404(t *testing.T) {
	rec := do(newRouter(t), http.MethodGet, "/api/v1/nope", "")
	if rec.Code != http.StatusNotFound || !strings.Contains(rec.Body.String(), `"code":"not_found"`) {
		t.Fatalf("unknown API path must 404 as JSON, got %d %s", rec.Code, rec.Body)
	}
}

func do(r http.Handler, method, path, body string) *httptest.ResponseRecorder {
	req := httptest.NewRequestWithContext(context.Background(), method, path, strings.NewReader(body))
	if body != "" {
		req.Header.Set("Content-Type", "application/json")
	}
	rec := httptest.NewRecorder()
	r.ServeHTTP(rec, req)
	return rec
}
