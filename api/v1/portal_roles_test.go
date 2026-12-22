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

package v1_test

import (
	"net/http"
	"regexp"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/billcycle/billcycle/models"
	"github.com/billcycle/billcycle/services/people"
	"github.com/billcycle/billcycle/services/portal"
)

// portalRoute is a route of the portal that needs a session: what it needs
// (services/portal/roles.go), and the roles that have it, as the customer's
// People tab explains them.
type portalRoute struct {
	route string
	can   portal.Capability
	who   string
}

// theRoleTable is every route of the portal that needs a session, with the
// roles that may use it. It is written out by hand, so that a route added,
// or moved to another group, is a line here too, made on purpose.
var theRoleTable = []portalRoute{
	{"GET /api/v1/portal/overview", portal.SeeInvoices, "owner pays quotes"},
	{"GET /api/v1/portal/invoices", portal.SeeInvoices, "owner pays quotes"},
	{"GET /api/v1/portal/invoices/:number", portal.SeeInvoices, "owner pays quotes"},
	{"GET /api/v1/portal/invoices/:number/pdf", portal.SeeInvoices, "owner pays quotes"},
	{"GET /api/v1/portal/statement", portal.SeeInvoices, "owner pays quotes"},
	{"GET /api/v1/portal/statements/:id", portal.SeeInvoices, "owner pays quotes"},
	{"GET /api/v1/portal/credit-notes/:number/pdf", portal.SeeInvoices, "owner pays quotes"},
	{"GET /api/v1/portal/pay", portal.Pay, "owner pays"},
	{"POST /api/v1/portal/payments", portal.Pay, "owner pays"},
	{"POST /api/v1/portal/payments/credit", portal.Pay, "owner pays"},
	{"POST /api/v1/portal/payments/:reference/returns", portal.Pay, "owner pays"},
	{"GET /api/v1/portal/payments", portal.SeePayments, "owner pays"},
	{"GET /api/v1/portal/payments/:number", portal.SeePayments, "owner pays"},
	{"GET /api/v1/portal/payments/:number/receipt", portal.SeePayments, "owner pays"},
	{"GET /api/v1/portal/subscriptions", portal.SeeSubscriptions, "owner pays"},
	{"GET /api/v1/portal/subscriptions/:id", portal.SeeSubscriptions, "owner pays"},
	{"GET /api/v1/portal/autopay", portal.SeeSubscriptions, "owner pays"},
	{"GET /api/v1/portal/quotes", portal.AnswerQuotes, "owner quotes"},
	{"GET /api/v1/portal/quotes/waiting", portal.AnswerQuotes, "owner quotes"},
	{"GET /api/v1/portal/quotes/:number", portal.AnswerQuotes, "owner quotes"},
	{"GET /api/v1/portal/quotes/:number/pdf", portal.AnswerQuotes, "owner quotes"},
	{"POST /api/v1/portal/quotes/:number/approve", portal.AnswerQuotes, "owner quotes"},
	{"POST /api/v1/portal/quotes/:number/decline", portal.AnswerQuotes, "owner quotes"},
	{"GET /api/v1/portal/payment-methods", portal.ManageMethods, "owner"},
	{"POST /api/v1/portal/payment-methods", portal.ManageMethods, "owner"},
	{"POST /api/v1/portal/payment-methods/setups/:setup", portal.ManageMethods, "owner"},
	{"DELETE /api/v1/portal/payment-methods/:id", portal.ManageMethods, "owner"},
	{"PUT /api/v1/portal/autopay", portal.ManageMethods, "owner"},
	{"DELETE /api/v1/portal/autopay", portal.ManageMethods, "owner"},
	{"GET /api/v1/portal/account", portal.ManageAccount, "owner"},
	{"PUT /api/v1/portal/account/company", portal.ManageAccount, "owner"},
	{"POST /api/v1/portal/account/addresses", portal.ManageAccount, "owner"},
	{"DELETE /api/v1/portal/account/addresses/:email", portal.ManageAccount, "owner"},
	{"PUT /api/v1/portal/account/currency", portal.ManageAccount, "owner"},
	{"PUT /api/v1/portal/account/language", portal.ManageAccount, "owner"},
	{"GET /api/v1/portal/people", portal.ManageAccount, "owner"},
	{"POST /api/v1/portal/people", portal.ManageAccount, "owner"},
	{"PUT /api/v1/portal/people/:id", portal.ManageAccount, "owner"},
	{"DELETE /api/v1/portal/people/:id", portal.ManageAccount, "owner"},
	{"POST /api/v1/portal/subscriptions/:id/cancel", portal.ManageAccount, "owner"},
	{"POST /api/v1/portal/subscriptions/:id/keep", portal.ManageAccount, "owner"},
	{"POST /api/v1/portal/subscriptions/:id/change", portal.ManageAccount, "owner"},
	{"GET /api/v1/portal/signing-in", portal.OwnSignIn, "owner pays quotes"},
	{"PUT /api/v1/portal/signing-in/password", portal.OwnSignIn, "owner pays quotes"},
	{"DELETE /api/v1/portal/signing-in/password", portal.OwnSignIn, "owner pays quotes"},
	{"POST /api/v1/portal/signing-in/password/checks", portal.OwnSignIn, "owner pays quotes"},
	{"DELETE /api/v1/portal/signing-in/sessions", portal.OwnSignIn, "owner pays quotes"},
	{"DELETE /api/v1/portal/signing-in/sessions/:id", portal.OwnSignIn, "owner pays quotes"},
	{"GET /api/v1/portal/emails", portal.OwnSignIn, "owner pays quotes"},
	{"GET /api/v1/portal/emails/:id", portal.OwnSignIn, "owner pays quotes"},
	{"PUT /api/v1/portal/emails/invoices", portal.OwnSignIn, "owner pays quotes"},
	{"PUT /api/v1/portal/emails/quotes", portal.OwnSignIn, "owner pays quotes"},
	{"PUT /api/v1/portal/emails/receipts", portal.OwnSignIn, "owner pays quotes"},
	{"PUT /api/v1/portal/emails/reminders", portal.OwnSignIn, "owner pays quotes"},
}

// forAnyone are the portal's routes every person signed in may use,
// whatever their role: who they are, and the customers they switch between;
// forVisitors are those that need no session.
var (
	forAnyone = []string{
		"GET /api/v1/portal/session", "GET /api/v1/portal/accounts", "PUT /api/v1/portal/session/customer",
	}
	forVisitors = []string{
		"POST /api/v1/portal/sign-in-links", "POST /api/v1/portal/sign-in-links/checks", "POST /api/v1/portal/sessions",
		"POST /api/v1/portal/views",
		"DELETE /api/v1/portal/sessions/current",
	}
)

// pathParams are what each route's parameters are filled with: nothing
// there is, so that a route a role may use answers what it answers for
// nothing found, and changes nothing.
var pathParams = map[string]string{
	":number": "INV-2026-9999", ":id": "9999", ":email": "nobody@harborpine.example", ":setup": "seti_9999",
	":reference": "PAY-REF-9999",
}

// joins adds the person named name at email to customer c as role, as staff
// add them on the customer's People tab.
func (a *api) joins(c models.Customer, name, email, role string) *models.Person {
	a.t.Helper()
	now := time.Now()
	p, err := people.Make(a.t.Context(), a.db, name, email, now)
	if err != nil {
		a.t.Fatal(err)
	}
	if _, err := people.Join(a.t.Context(), a.db, c.ID, p, role, false, "Sam Ortiz", now); err != nil {
		a.t.Fatal(err)
	}
	return p
}

// personSignIn signs the person at email in to the portal with a link they
// ask for, which opens the customer with customerID, and returns the cookie.
func (a *api) personSignIn(customerID uint64, email string) *http.Cookie {
	a.t.Helper()
	rec := a.do(request{method: http.MethodPost, path: "/api/v1/portal/sessions",
		body: map[string]string{"token": a.askForLink(customerID, email)}})
	expect(a.t, rec, http.StatusCreated, "")
	return portalCookie(rec)
}

// Each role at a customer may use the routes its row of the table allows,
// and is refused the rest in its own words, naming what it lacks; Email only
// cannot sign in at all. Every route of the portal is in the table.
func TestWhatEachRoleMayDoInThePortal(t *testing.T) {
	a := newAPI(t, "http://localhost:8080")
	hp := a.harborCustomer()
	a.joins(hp, "Jamie Cole", "jamie@colebookkeeping.example", models.MemberPays)
	a.joins(hp, "Nora Fields", "nora@harborpine.example", models.MemberQuotes)
	a.joins(hp, "Front desk", "desk@harborpine.example", models.MemberEmail)
	signedIn := map[string]*http.Cookie{
		models.MemberOwner:  a.portalSignIn(hp),
		models.MemberPays:   a.personSignIn(hp.ID, "jamie@colebookkeeping.example"),
		models.MemberQuotes: a.personSignIn(hp.ID, "nora@harborpine.example"),
	}
	expect(t, a.do(request{method: http.MethodPost, path: "/api/v1/portal/sign-in-links",
		body: map[string]string{"email": "desk@harborpine.example"}}), http.StatusOK, "")
	if n := a.rows(&models.Email{}, "to_address = ?", "desk@harborpine.example"); n != 0 {
		t.Fatalf("%d emails to Email only, want no link sent", n)
	}

	t.Run("every route is in the table", func(t *testing.T) {
		listed := append(slices.Clone(forAnyone), forVisitors...)
		for _, r := range theRoleTable {
			listed = append(listed, r.route)
		}
		var routes []string
		for _, r := range a.r.Routes() {
			if strings.HasPrefix(r.Path, "/api/v1/portal/") {
				routes = append(routes, r.Method+" "+r.Path)
			}
		}
		for _, r := range routes {
			if !slices.Contains(listed, r) {
				t.Errorf("%s is not in the table", r)
			}
		}
		for _, r := range listed {
			if !slices.Contains(routes, r) {
				t.Errorf("%s is in the table, and no route", r)
			}
		}
	})

	param := regexp.MustCompile(`:[a-z]+`)
	for _, r := range theRoleTable {
		method, path, _ := strings.Cut(r.route, " ")
		path = param.ReplaceAllStringFunc(path, func(p string) string { return pathParams[p] })
		for _, role := range []string{models.MemberOwner, models.MemberPays, models.MemberQuotes} {
			t.Run(role+" "+r.route, func(t *testing.T) {
				rec := a.do(request{method: method, path: path, body: map[string]any{}, cookie: signedIn[role]})
				refused := rec.Code == http.StatusForbidden && decode[errorBody](t, rec).Details["can"] != nil
				switch allowed := slices.Contains(strings.Fields(r.who), role); {
				case allowed && refused:
					t.Fatalf("refused: %s", rec.Body)
				case allowed:
					return
				case !refused:
					t.Fatalf("status %d, want refused: %s", rec.Code, rec.Body)
				}
				e := decode[errorBody](t, rec)
				if e.Code != "forbidden" || e.Details["can"] != string(r.can) || e.Details["role"] != role {
					t.Fatalf("refused with %s, want %s lacking %s", rec.Body, role, r.can)
				}
			})
		}
	}
	for _, r := range forAnyone {
		method, path, _ := strings.Cut(r, " ")
		for _, cookie := range signedIn {
			rec := a.do(request{method: method, path: path, body: map[string]string{"slug": hp.Slug}, cookie: cookie})
			expect(t, rec, http.StatusOK, "")
		}
	}

	// The words are the role's own.
	rec := a.do(request{method: http.MethodGet, path: "/api/v1/portal/payment-methods", cookie: signedIn[models.MemberPays]})
	if e := decode[errorBody](t, rec); e.Error != "Your sign-in lets you see and pay invoices, but not change payment methods." {
		t.Errorf("Pays invoices on Payment methods is told %q", e.Error)
	}
	rec = a.do(request{method: http.MethodGet, path: "/api/v1/portal/payments", cookie: signedIn[models.MemberQuotes]})
	if e := decode[errorBody](t, rec); e.Error !=
		"Your sign-in lets you see invoices and quotes, and approve or decline quotes, but not see payments and receipts." {
		t.Errorf("Approves quotes on Payments is told %q", e.Error)
	}
}
