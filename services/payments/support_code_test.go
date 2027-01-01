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

package payments_test

import (
	"errors"
	"fmt"
	"net/http"
	"regexp"
	"strings"
	"testing"
	"time"

	"github.com/billcycle/billcycle/apierr"
	"github.com/billcycle/billcycle/models"
	"github.com/billcycle/billcycle/services/audit"
	"github.com/billcycle/billcycle/services/payments"
	"github.com/billcycle/billcycle/testsupport"
)

// coding is the paying world's service through prov, with Settings letting
// staff turn autopay on with a support code, and the codes kept under the
// world's keys.
func coding(t *testing.T, w *world, prov payments.Online) *payments.Service {
	t.Helper()
	paying(t, w, prov) // for the paying world's settings, which it sets
	w.rules.v.Autopay.SupportCode = true
	return payments.New(w.db, w.rules, w.counts, w.receipts, payments.Options{
		Cards: prov, PayPage: payPage, MethodsPage: methodsPage, Now: func() time.Time { return w.clock },
		Codes: w.keys,
	}, testsupport.Logger())
}

// harborCodes is Harbor, whose contact Dana Whitlock saved a Visa in the
// portal, with a subscription running and one ended, and the service staff
// turn autopay on through with a support code.
func harborCodes(t *testing.T, w *world) (models.Customer, models.PaymentMethod, *payments.Service) {
	t.Helper()
	harbor, _, _ := harborOwes(t, w)
	if err := w.db.Model(&harbor).UpdateColumn("contact", "Dana Whitlock").Error; err != nil {
		t.Fatal(err)
	}
	svc := coding(t, w, stand())
	visa := w.save(t, svc, harbor, models.MethodCard, card(cardPays))
	harbor = w.customerNow(t, harbor)
	w.subscribe(t, harbor, "Website care", models.SubscriptionActive)
	w.subscribe(t, harbor, "Old hosting", models.SubscriptionEnded)
	return harbor, visa, svc
}

// codeSent is the last support code emailed, as the email shows it ("481
// 207"), failing the test if none was.
func (w *world) codeSent(t *testing.T) string {
	t.Helper()
	mail := w.outbox(t)
	for i := len(mail) - 1; i >= 0; i-- {
		if mail[i].Template == "support_code" {
			code, _ := mail[i].Params["code"].(string)
			return code
		}
	}
	t.Fatal("no support code was emailed")
	return ""
}

// codesOf are customer c's support codes, the first first.
func (w *world) codesOf(t *testing.T, c models.Customer) []models.SupportCode {
	t.Helper()
	var out []models.SupportCode
	if err := w.db.Where("customer_id = ?", c.ID).Order("id").Find(&out).Error; err != nil {
		t.Fatal(err)
	}
	return out
}

// otherThan is a code that is not code.
func otherThan(code string) string {
	if code == "000 000" {
		return "111 111"
	}
	return "000 000"
}

// refused fails the test unless err is the client error with code and status
// that says says.
func refused(t *testing.T, err error, code apierr.Code, status int, says string) *apierr.Error {
	t.Helper()
	e, ok := apierr.As(err)
	if !ok || e.Code != code || e.Status != status || !strings.Contains(e.Message, says) {
		t.Fatalf("got %v, want %s (%d) saying %q", err, code, status, says)
	}
	return e
}

// Staff turn a customer's autopay on with the support code BillCycle emails
// their account owner, which the customer reads back: what it turns on with
// is offered before it is sent, and kept with it; the code is kept only as
// its keyed hash, and works once; a wrong one says so, and the right one,
// typed with a space or a dash, turns autopay on as the portal does, under
// an agreement that says it was given with a code and names who took it.
func TestTurningAutopayOnWithASupportCode(t *testing.T) {
	w := newWorld(t)
	harbor, visa, svc := harborCodes(t, w)
	words := agreeTo("Visa ••4242", "on the day it is issued", agreeFee)

	a, err := svc.AutopayFor(t.Context(), harbor.Slug)
	if err != nil {
		t.Fatal(err)
	}
	if !a.CodesOn || a.Code != nil || a.ByCode == nil || a.ByCode.Method.ID != visa.ID ||
		a.ByCode.ChargeOn != models.ChargeOnIssued || a.ByCode.Fixed || a.ByCode.Words != words {
		t.Fatalf("before a code, staff see %+v, offered %+v", a, a.ByCode)
	}

	a, err = svc.SendCode(t.Context(), sam, harbor.Slug)
	if err != nil {
		t.Fatal(err)
	}
	until := now.Add(payments.CodeLasts)
	if a.Status != models.AutopayOff || a.Code == nil || a.Code.SentTo != harbor.Email ||
		!a.Code.ExpiresAt.Equal(until) || a.Code.AskedBy != "Sam Ortiz" || a.Code.MethodID != visa.ID ||
		a.Code.ChargeOn != models.ChargeOnIssued || a.Code.Words != words {
		t.Fatalf("sent, staff see the code %+v", a.Code)
	}
	code := w.codeSent(t)
	if !regexp.MustCompile(`^\d{3} \d{3}$`).MatchString(code) {
		t.Fatalf("the code emailed is %q", code)
	}
	mail := w.outbox(t)
	sent := mail[len(mail)-1]
	// 8 PM in UTC is 3 PM in New York, where the business is.
	if sent.ToAddress != harbor.Email || sent.ToName != "Dana Whitlock" || sent.Params["first"] != "Dana" ||
		sent.Params["customer"] != harbor.Name || sent.Params["minutes"] != float64(30) ||
		sent.Params["until"] != "3:30 PM" || sent.Params["until_day"] != "3:30 PM, Dec 8" ||
		sent.Params["asked_by"] != "Sam Ortiz" || sent.ExpiresAt == nil || !sent.ExpiresAt.Equal(until) {
		t.Fatalf("emailed %+v", sent)
	}
	kept := w.codesOf(t, harbor)
	digits := strings.ReplaceAll(code, " ", "")
	if len(kept) != 1 || kept[0].Hash != w.keys.HashCode(harbor.ID, digits) {
		t.Fatalf("kept %+v, not the code's keyed hash", kept)
	}
	trail := w.trailOf(t, payments.ActionCodeSent)
	if len(trail) != 1 || trail[0].ActorName != "Sam Ortiz" || detailsOf(t, trail[0])["to"] != harbor.Email {
		t.Fatalf("the trail has %+v", trail)
	}

	_, err = svc.EnterCode(t.Context(), sam, harbor.Slug, otherThan(code))
	e := refused(t, err, apierr.CodeSupportCodeWrong, http.StatusUnprocessableEntity,
		"That is not the code. It can be tried 4 more times.")
	if e.Details["field"] != "code" || e.Details["tries_left"] != 4 {
		t.Errorf("a wrong code's details are %v", e.Details)
	}
	if got := w.customerNow(t, harbor).Autopay; got != models.AutopayOff {
		t.Fatalf("a wrong code left autopay %s", got)
	}

	w.clock = now.Add(4 * time.Minute)
	a, err = svc.EnterCode(t.Context(), sam, harbor.Slug, " "+strings.Replace(code, " ", "-", 1)+" ")
	if err != nil {
		t.Fatal(err)
	}
	if a.Status != models.AutopayOn || a.Method == nil || a.Method.ID != visa.ID || a.Agreement == nil ||
		a.Agreement.How != models.AgreedByCode || a.Agreement.AgreedBy != "Sam Ortiz" || a.Agreement.Words != words ||
		a.Agreement.From != "" || a.Code != nil || a.ByCode != nil {
		t.Fatalf("the right code, staff see %+v", a)
	}
	if got := w.charging(t, harbor); strings.Join(got, ", ") != "Website care" {
		t.Errorf("autopay charges %q", got)
	}
	if kept := w.codesOf(t, harbor); kept[0].UsedAt == nil || !kept[0].UsedAt.Equal(w.clock) || kept[0].Tries != 1 {
		t.Errorf("the code used is kept as %+v", kept[0])
	}
	mail = w.outbox(t)
	on := mail[len(mail)-1]
	if on.Template != "autopay_on" || on.ToAddress != harbor.Email || on.Params["how"] != models.AgreedByCode ||
		on.Params["staff"] != "Sam Ortiz" || on.Params["change"] != "on" {
		t.Fatalf("mailed %+v", on)
	}
	trail = w.trailOf(t, payments.ActionAutopayOn)
	if len(trail) != 1 || trail[0].ActorName != "Sam Ortiz" {
		t.Fatalf("the trail has %+v", trail)
	}
	if says := detailsOf(t, trail[0]); says["how"] != models.AgreedByCode || says["read_by"] != "Dana Whitlock" {
		t.Errorf("the trail says %v", says)
	}

	// The code worked once; autopay on, none is sent.
	_, err = svc.EnterCode(t.Context(), sam, harbor.Slug, code)
	refused(t, err, apierr.CodeAutopayOn, http.StatusConflict, "Autopay is on for Harbor Pine Dental already.")
	_, err = svc.SendCode(t.Context(), sam, harbor.Slug)
	refused(t, err, apierr.CodeAutopayOn, http.StatusConflict, "Autopay is on for Harbor Pine Dental already.")
}

// A support code is sent only while Settings lets staff turn autopay on with
// one, to a customer whose autopay is not on, who has an address for it to
// go to and a card or bank account autopay can charge that has not run
// out; and only a few an hour. A customer nobody is is not found.
func TestSendingASupportCodeRefused(t *testing.T) {
	tests := []struct {
		name   string
		then   func(t *testing.T, w *world, harbor models.Customer, svc *payments.Service)
		slug   string
		code   apierr.Code
		status int
		says   string
	}{
		{
			name: "Settings does not let staff",
			then: func(_ *testing.T, w *world, _ models.Customer, _ *payments.Service) {
				w.rules.v.Autopay.SupportCode = false
			},
			code: apierr.CodeSupportCodesOff, status: http.StatusConflict, says: "does not let staff",
		},
		{
			name: "autopay on already",
			then: func(t *testing.T, w *world, harbor models.Customer, svc *payments.Service) {
				in := payments.AutopayChoice{ChargeOn: models.ChargeOnIssued,
					Words: agreeTo("Visa ••4242", "on the day it is issued", agreeFee)}
				m := w.codesMethod(t, harbor)
				if _, err := svc.TurnOnAutopay(t.Context(), audit.Contact(harbor), harbor, m.ID, in); err != nil {
					t.Fatal(err)
				}
			},
			code: apierr.CodeAutopayOn, status: http.StatusConflict, says: "Autopay is on for Harbor Pine Dental",
		},
		{
			name: "no address",
			then: func(t *testing.T, w *world, harbor models.Customer, _ *payments.Service) {
				if err := w.db.Model(&harbor).UpdateColumn("email", "").Error; err != nil {
					t.Fatal(err)
				}
			},
			code: apierr.CodeNoOwnerAddress, status: http.StatusConflict, says: "has no email address",
		},
		{
			name: "nothing saved",
			then: func(t *testing.T, w *world, _ models.Customer, _ *payments.Service) {
				if err := w.db.Where("1 = 1").Delete(&models.PaymentMethod{}).Error; err != nil {
					t.Fatal(err)
				}
			},
			code: apierr.CodeNoAutopayMethod, status: http.StatusConflict, says: "no saved card or bank account",
		},
		{
			name: "only a card that ran out",
			then: func(t *testing.T, w *world, _ models.Customer, _ *payments.Service) {
				if err := w.db.Model(&models.PaymentMethod{}).Where("1 = 1").
					Updates(map[string]any{"exp_month": 11, "exp_year": 2026}).Error; err != nil {
					t.Fatal(err)
				}
			},
			code: apierr.CodeNoAutopayMethod, status: http.StatusConflict, says: "no saved card or bank account",
		},
		{
			name: "nobody", slug: "nobody",
			code: apierr.CodeNotFound, status: http.StatusNotFound, says: `There is no customer "nobody".`,
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			w := newWorld(t)
			harbor, _, svc := harborCodes(t, w)
			if tt.then != nil {
				tt.then(t, w, harbor, svc)
			}
			slug := harbor.Slug
			if tt.slug != "" {
				slug = tt.slug
			}
			_, err := svc.SendCode(t.Context(), sam, slug)
			refused(t, err, tt.code, tt.status, tt.says)
			if kept := w.codesOf(t, harbor); len(kept) != 0 {
				t.Errorf("a code refused was kept: %+v", kept)
			}
		})
	}

	t.Run("too many in an hour", func(t *testing.T) {
		w := newWorld(t)
		harbor, _, svc := harborCodes(t, w)
		for range 5 {
			if _, err := svc.SendCode(t.Context(), sam, harbor.Slug); err != nil {
				t.Fatal(err)
			}
		}
		_, err := svc.SendCode(t.Context(), sam, harbor.Slug)
		refused(t, err, apierr.CodeRateLimited, http.StatusTooManyRequests,
			"5 codes were sent to Harbor Pine Dental in the last hour.")
		// Each code ended the one before it.
		kept := w.codesOf(t, harbor)
		for i, k := range kept {
			if (k.EndedAt != nil) != (i < len(kept)-1) {
				t.Errorf("code %d of %d ended at %v", i+1, len(kept), k.EndedAt)
			}
		}
	})
}

// codesMethod is the saved method customer c's codes are for: their only
// one.
func (w *world) codesMethod(t *testing.T, c models.Customer) models.PaymentMethod {
	t.Helper()
	var m models.PaymentMethod
	if err := w.db.Where("customer_id = ?", c.ID).Take(&m).Error; err != nil {
		t.Fatal(err)
	}
	return m
}

// A code stops working after 30 minutes, after the fifth wrong try, and
// once another is sent; it no longer turns autopay on once the card it was
// sent for is gone or ran out, or the words it was sent with changed; and
// one never sent never worked. Each says to send a new one, and leaves
// autopay off. What is typed must be six digits.
func TestASupportCodeThatNoLongerWorks(t *testing.T) {
	tests := []struct {
		name string
		// then is what happens after the code is sent, and answers what is
		// typed for it.
		then   func(t *testing.T, w *world, harbor models.Customer, svc *payments.Service, code string) string
		unsent bool
		want   apierr.Code
		status int
		says   string
	}{
		{
			name: "30 minutes on",
			then: func(_ *testing.T, w *world, _ models.Customer, _ *payments.Service, code string) string {
				w.clock = now.Add(payments.CodeLasts)
				return code
			},
			want: apierr.CodeSupportCodeExpired, status: http.StatusGone, says: "The code no longer works.",
		},
		{
			name: "five wrong tries",
			then: func(t *testing.T, _ *world, harbor models.Customer, svc *payments.Service, code string) string {
				for i := range payments.CodeTries {
					_, err := svc.EnterCode(t.Context(), sam, harbor.Slug, otherThan(code))
					if i < payments.CodeTries-1 {
						left := []string{"4 more times", "3 more times", "2 more times", "1 more time"}[i]
						refused(t, err, apierr.CodeSupportCodeWrong, http.StatusUnprocessableEntity, left)
						continue
					}
					refused(t, err, apierr.CodeSupportCodeExpired, http.StatusGone, "it was the last try")
				}
				return code
			},
			want: apierr.CodeSupportCodeExpired, status: http.StatusGone, says: "The code no longer works.",
		},
		{
			name: "another sent",
			then: func(t *testing.T, w *world, harbor models.Customer, svc *payments.Service, code string) string {
				if _, err := svc.SendCode(t.Context(), sam, harbor.Slug); err != nil {
					t.Fatal(err)
				}
				if kept := w.codesOf(t, harbor); kept[0].EndedAt == nil {
					t.Error("the first code was not ended")
				}
				if w.codeSent(t) == code {
					return otherThan(code) // the same digits again, one in a million
				}
				return code
			},
			want: apierr.CodeSupportCodeWrong, status: http.StatusUnprocessableEntity, says: "That is not the code.",
		},
		{
			name: "its card gone",
			then: func(t *testing.T, w *world, _ models.Customer, _ *payments.Service, code string) string {
				if err := w.db.Where("1 = 1").Delete(&models.PaymentMethod{}).Error; err != nil {
					t.Fatal(err)
				}
				return code
			},
			want: apierr.CodeSupportCodeExpired, status: http.StatusGone, says: "can no longer be charged",
		},
		{
			name: "its card ran out",
			then: func(t *testing.T, w *world, _ models.Customer, _ *payments.Service, code string) string {
				w.clock = now.AddDate(5, 0, 0) // the Visa runs out at the end of 2030
				if err := w.db.Model(&models.SupportCode{}).Where("1 = 1").
					UpdateColumn("expires_at", w.clock.Add(time.Minute)).Error; err != nil {
					t.Fatal(err)
				}
				return code
			},
			want: apierr.CodeSupportCodeExpired, status: http.StatusGone, says: "can no longer be charged",
		},
		{
			name: "its words changed",
			then: func(_ *testing.T, w *world, _ models.Customer, _ *payments.Service, code string) string {
				w.rules.v.Autopay.Agreement = "Fjord Works charges your card for each invoice."
				return code
			},
			want: apierr.CodeSupportCodeExpired, status: http.StatusGone, says: "has changed since the code was sent",
		},
		{
			name: "never sent", unsent: true,
			then: func(_ *testing.T, _ *world, _ models.Customer, _ *payments.Service, _ string) string {
				return "481 207"
			},
			want: apierr.CodeSupportCodeExpired, status: http.StatusGone, says: "The code no longer works.",
		},
		{
			name: "five digits",
			then: func(_ *testing.T, _ *world, _ models.Customer, _ *payments.Service, code string) string {
				return code[:5]
			},
			want: apierr.CodeValidation, status: http.StatusUnprocessableEntity, says: "Type the 6 digits they read you.",
		},
		{
			name: "letters",
			then: func(_ *testing.T, _ *world, _ models.Customer, _ *payments.Service, _ string) string {
				return "48I 2O7"
			},
			want: apierr.CodeValidation, status: http.StatusUnprocessableEntity, says: "Type the 6 digits they read you.",
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			w := newWorld(t)
			harbor, _, svc := harborCodes(t, w)
			code := ""
			if !tt.unsent {
				if _, err := svc.SendCode(t.Context(), sam, harbor.Slug); err != nil {
					t.Fatal(err)
				}
				code = w.codeSent(t)
			}
			typed := tt.then(t, w, harbor, svc, code)
			_, err := svc.EnterCode(t.Context(), sam, harbor.Slug, typed)
			refused(t, err, tt.want, tt.status, tt.says)
			if got := w.customerNow(t, harbor).Autopay; got != models.AutopayOff {
				t.Errorf("autopay is %s", got)
			}
			if len(w.agreementsOf(t, harbor)) != 0 {
				t.Error("an agreement was kept")
			}
		})
	}

	t.Run("for nobody", func(t *testing.T) {
		w := newWorld(t)
		_, _, svc := harborCodes(t, w)
		_, err := svc.EnterCode(t.Context(), sam, "nobody", "481 207")
		refused(t, err, apierr.CodeNotFound, http.StatusNotFound, "There is no customer")
	})
}

// Codes kept under a key made for one service, built without one, work
// through it, and not through another: a restart ends every code sent.
func TestSupportCodesWithoutAKey(t *testing.T) {
	w := newWorld(t)
	harbor, _, _ := harborCodes(t, w)
	prov := stand()
	first := paying(t, w, prov)
	w.rules.v.Autopay.SupportCode = true
	if _, err := first.SendCode(t.Context(), sam, harbor.Slug); err != nil {
		t.Fatal(err)
	}
	code := w.codeSent(t)
	_, err := paying(t, w, prov).EnterCode(t.Context(), sam, harbor.Slug, code)
	refused(t, err, apierr.CodeSupportCodeWrong, http.StatusUnprocessableEntity, "That is not the code.")
	// A customer who names no contact is who read the code back.
	if err := w.db.Model(&harbor).UpdateColumn("contact", "").Error; err != nil {
		t.Fatal(err)
	}
	if _, err := first.EnterCode(t.Context(), sam, harbor.Slug, code); err != nil {
		t.Fatal(err)
	}
	if trail := w.trailOf(t, payments.ActionAutopayOn); len(trail) != 1 ||
		detailsOf(t, trail[0])["read_by"] != harbor.Name {
		t.Errorf("the trail has %+v", trail)
	}
}

// The clean-up deletes the codes that no longer work, used, ended or past
// their time, and keeps the one that still does.
func TestClearingSupportCodes(t *testing.T) {
	w := newWorld(t)
	harbor, visa, svc := harborCodes(t, w)
	used, ended := now.Add(-time.Minute), now.Add(-2*time.Minute)
	for _, k := range []models.SupportCode{
		{Hash: "used", ExpiresAt: now.Add(time.Minute), UsedAt: &used},
		{Hash: "ended", ExpiresAt: now.Add(time.Minute), EndedAt: &ended},
		{Hash: "ran out", ExpiresAt: now},
		{Hash: "works", ExpiresAt: now.Add(time.Minute)},
	} {
		k.CustomerID, k.SentTo, k.AskedBy, k.MethodID = harbor.ID, harbor.Email, "Sam Ortiz", visa.ID
		k.ChargeOn, k.Words, k.CreatedAt = models.ChargeOnIssued, "Words.", now.Add(-time.Hour)
		if err := w.db.Create(&k).Error; err != nil {
			t.Fatal(err)
		}
	}
	if err := svc.ClearCodes(t.Context()); err != nil {
		t.Fatal(err)
	}
	if kept := w.codesOf(t, harbor); len(kept) != 1 || kept[0].Hash != "works" {
		t.Errorf("kept %+v", kept)
	}
	if err := svc.ClearCodes(t.Context()); err != nil {
		t.Fatal(err)
	}
}

// Sending a code, taking one, seeing what one is for, and clearing them
// away, failed, is an error that says what was being done, and leaves
// autopay off.
func TestSupportCodesThatFail(t *testing.T) {
	type step int
	const (
		sending step = iota
		entering
		enteringWrong
		enteringForGone
		clearing
	)
	tests := []struct {
		name  string
		step  step
		fault testsupport.Fault
		says  string
	}{
		{"finding the customer", sending, testsupport.Fault{Op: testsupport.Query, Table: "customers"},
			"find the customer"},
		{"listing the methods", sending, testsupport.Fault{Op: testsupport.Query, Table: "payment_methods"},
			"list the saved payment methods"},
		{"locking the customer to send", sending,
			testsupport.Fault{Op: testsupport.Query, Table: "customers", After: 1}, "lock customer {customer}"},
		{"ending the codes before", sending, testsupport.Fault{Op: testsupport.Update, Table: "support_codes"},
			"end customer {customer}'s earlier support codes"},
		{"keeping the code", sending, testsupport.Fault{Op: testsupport.Create, Table: "support_codes"},
			"keep customer {customer}'s support code"},
		{"queueing its email", sending, testsupport.Fault{Op: testsupport.Create, Table: "emails"}, ""},
		{"logging it", sending, testsupport.Fault{Op: testsupport.Create, Table: "activity"}, ""},
		{"reading it back", sending, testsupport.Fault{Op: testsupport.Query, Table: "support_codes"},
			"read customer {customer}'s support code"},
		{"locking the customer to take it", entering,
			testsupport.Fault{Op: testsupport.Query, Table: "customers", After: 1}, "lock customer {customer}"},
		{"finding the code", entering, testsupport.Fault{Op: testsupport.Query, Table: "support_codes"},
			"read customer {customer}'s support code"},
		{"reading its method", entering, testsupport.Fault{Op: testsupport.Query, Table: "payment_methods"},
			"read saved payment method {method}"},
		{"using it", entering, testsupport.Fault{Op: testsupport.Update, Table: "support_codes"},
			"use support code {code}"},
		{"counting a wrong try", enteringWrong, testsupport.Fault{Op: testsupport.Update, Table: "support_codes"},
			"count a wrong try at support code {code}"},
		{"ending it for a gone card", enteringForGone,
			testsupport.Fault{Op: testsupport.Update, Table: "support_codes"}, "end support code {code}"},
		{"clearing them away", clearing, testsupport.Fault{Op: testsupport.Delete, Table: "support_codes"},
			"delete the support codes that no longer work"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			w := newWorld(t)
			harbor, visa, svc := harborCodes(t, w)
			// What the failure says names the customer, the card and the
			// code by the IDs the database gave them.
			code, ids := "", []string{"{customer}", fmt.Sprint(harbor.ID), "{method}", fmt.Sprint(visa.ID)}
			if tt.step != sending {
				if _, err := svc.SendCode(t.Context(), sam, harbor.Slug); err != nil {
					t.Fatal(err)
				}
				code = w.codeSent(t)
				ids = append(ids, "{code}", fmt.Sprint(w.codesOf(t, harbor)[0].ID))
			}
			says := strings.NewReplacer(ids...).Replace(tt.says)
			switch tt.step {
			case enteringWrong:
				code = otherThan(code)
			case enteringForGone:
				if err := w.db.Where("1 = 1").Delete(&models.PaymentMethod{}).Error; err != nil {
					t.Fatal(err)
				}
			}
			testsupport.Fail(t, w.db, tt.fault)
			var err error
			switch tt.step {
			case sending:
				_, err = svc.SendCode(t.Context(), sam, harbor.Slug)
			case clearing:
				err = svc.ClearCodes(t.Context())
			default:
				_, err = svc.EnterCode(t.Context(), sam, harbor.Slug, code)
			}
			if !errors.Is(err, testsupport.ErrInjected) || !strings.Contains(err.Error(), says) {
				t.Fatalf("got %v, want the failure, saying %q", err, says)
			}
			if _, ok := apierr.As(err); ok {
				t.Errorf("the failure %v reads as the client's fault", err)
			}
			if tt.fault.Table == "customers" {
				return // the customer can no longer be read
			}
			if got := w.customerNow(t, harbor).Autopay; got != models.AutopayOff {
				t.Errorf("a failure left autopay %s", got)
			}
		})
	}
}

// Settings › Autopay & retries says when staff last turned autopay on with
// a support code, by whom and for whom: nothing before the first, and the
// latest after; reading it, failed, says what was being read.
func TestTheLastSupportCodeUsed(t *testing.T) {
	w := newWorld(t)
	harbor, _, svc := harborCodes(t, w)
	if used, err := svc.LastCodeUsed(t.Context()); err != nil || used != nil {
		t.Fatalf("before any, LastCodeUsed = %+v, %v", used, err)
	}
	if _, err := svc.SendCode(t.Context(), sam, harbor.Slug); err != nil {
		t.Fatal(err)
	}
	w.clock = now.Add(time.Minute)
	if _, err := svc.EnterCode(t.Context(), sam, harbor.Slug, w.codeSent(t)); err != nil {
		t.Fatal(err)
	}
	used, err := svc.LastCodeUsed(t.Context())
	if err != nil || used == nil || used.By != "Sam Ortiz" || used.Customer.ID != harbor.ID || !used.At.Equal(w.clock) {
		t.Fatalf("LastCodeUsed = %+v, %v", used, err)
	}

	for _, tt := range []struct {
		name  string
		fault testsupport.Fault
		says  string
	}{
		{"the agreement", testsupport.Fault{Op: testsupport.Query, Table: "autopay_agreements"},
			"read the last autopay turned on with a support code"},
		{"its customer", testsupport.Fault{Op: testsupport.Query, Table: "customers"},
			fmt.Sprintf("read customer %d", harbor.ID)},
	} {
		t.Run(tt.name, func(t *testing.T) {
			testsupport.Fail(t, w.db, tt.fault)
			if _, err := svc.LastCodeUsed(t.Context()); !errors.Is(err, testsupport.ErrInjected) ||
				!strings.Contains(err.Error(), tt.says) {
				t.Errorf("got %v, want the failure, saying %q", err, tt.says)
			}
		})
	}
}
