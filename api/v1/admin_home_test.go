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
	"fmt"
	"net/http"
	"slices"
	"testing"
	"time"

	"github.com/billcycle/billcycle/config"
	"github.com/billcycle/billcycle/models"
	"github.com/billcycle/billcycle/services/payments"
	"github.com/billcycle/billcycle/testsupport"
)

type homeBody struct {
	BusinessName string `json:"business_name"`
	Currency     string `json:"currency"`
	TimeZone     string `json:"time_zone"`
	Setup        struct {
		Business   bool   `json:"business"`
		Payments   bool   `json:"payments"`
		Cards      bool   `json:"cards"`
		Provider   string `json:"provider"`
		Live       bool   `json:"live"`
		Keys       bool   `json:"keys"`
		PayPal     bool   `json:"paypal"`
		PayPalLive bool   `json:"paypal_live"`
		Mail       bool   `json:"mail"`
		From       string `json:"from"`
		Tested     bool   `json:"tested"`
		Team       int    `json:"team"`
		Customers  int    `json:"customers"`
	} `json:"setup"`
	Today   string `json:"today"`
	Billed  bool   `json:"billed"`
	Figures struct {
		Outstanding      countedBody   `json:"outstanding"`
		Overdue          countedBody   `json:"overdue"`
		OldestDays       int           `json:"oldest_days"`
		Collected        countedBody   `json:"collected"`
		ByMonth          []int64       `json:"by_month"`
		CollectedByMonth []int64       `json:"collected_by_month"`
		Aging            []countedBody `json:"aging"`
		Others           []struct {
			Currency    string `json:"currency"`
			Outstanding int64  `json:"outstanding"`
			Overdue     int64  `json:"overdue"`
			Billed      int64  `json:"billed"`
			Collected   int64  `json:"collected"`
		} `json:"others"`
		Recurring struct {
			Monthly int64     `json:"monthly"`
			Active  int64     `json:"active"`
			Autopay int64     `json:"autopay"`
			Others  []sumBody `json:"others"`
		} `json:"recurring"`
	} `json:"figures"`
	Runs []struct {
		On      string    `json:"on"`
		Count   int       `json:"count"`
		Amounts []sumBody `json:"amounts"`
		Charged int       `json:"charged"`
	} `json:"runs"`
	Attention struct {
		Overdue []struct {
			Number    string    `json:"number"`
			Customer  namedBody `json:"customer"`
			Currency  string    `json:"currency"`
			Total     int64     `json:"total"`
			DueOn     string    `json:"due_on"`
			Days      int       `json:"days"`
			Reminders int       `json:"reminders"`
		} `json:"overdue"`
		MoreOverdue int `json:"more_overdue"`
		LateFees    []struct {
			Number   string    `json:"number"`
			Customer namedBody `json:"customer"`
			Currency string    `json:"currency"`
			Amount   int64     `json:"amount"`
			AddedOn  string    `json:"added_on"`
			Days     int       `json:"days"`
		} `json:"late_fees"`
		MoreLateFees int `json:"more_late_fees"`
		NotSent      []struct {
			InvoiceID uint64    `json:"invoice_id"`
			Customer  namedBody `json:"customer"`
			Problem   string    `json:"problem"`
			FailedAt  time.Time `json:"failed_at"`
		} `json:"not_sent"`
		Disputed []struct {
			Number     string    `json:"number"`
			Customer   namedBody `json:"customer"`
			Currency   string    `json:"currency"`
			Amount     int64     `json:"amount"`
			Provider   string    `json:"provider"`
			DisputedAt time.Time `json:"disputed_at"`
		} `json:"disputed"`
		MoreDisputed int `json:"more_disputed"`
		LostDisputes []struct {
			Number   string    `json:"number"`
			Customer namedBody `json:"customer"`
			Currency string    `json:"currency"`
			Amount   int64     `json:"amount"`
			Provider string    `json:"provider"`
			LostOn   string    `json:"lost_on"`
		} `json:"lost_disputes"`
		MoreLostDisputes int `json:"more_lost_disputes"`
		DisputeNotes     []struct {
			Kind     string    `json:"kind"`
			Number   string    `json:"number"`
			Customer namedBody `json:"customer"`
			Currency string    `json:"currency"`
			Amount   int64     `json:"amount"`
			Provider string    `json:"provider"`
			At       time.Time `json:"at"`
		} `json:"dispute_notes"`
		MoreDisputeNotes int `json:"more_dispute_notes"`
		Cancelled        []struct {
			Subscription struct {
				ID         uint64 `json:"id"`
				Name       string `json:"name"`
				Currency   string `json:"currency"`
				Amount     int64  `json:"amount"`
				EveryCount int    `json:"every_count"`
				EveryUnit  string `json:"every_unit"`
				OnDay      int    `json:"on_day"`
			} `json:"subscription"`
			Customer namedBody `json:"customer"`
			EndsOn   string    `json:"ends_on"`
			Owed     *struct {
				Number string `json:"number"`
				RunOn  string `json:"run_on"`
			} `json:"owed"`
		} `json:"cancelled"`
		MoreCancelled int `json:"more_cancelled"`
		Clearing      []struct {
			Number    string    `json:"number"`
			Customer  namedBody `json:"customer"`
			Currency  string    `json:"currency"`
			Amount    int64     `json:"amount"`
			Bank      string    `json:"bank"`
			Last4     string    `json:"last4"`
			StartedOn string    `json:"started_on"`
		} `json:"clearing"`
		MoreClearing int `json:"more_clearing"`
		Autopay      []struct {
			Number   string    `json:"number"`
			Customer namedBody `json:"customer"`
			Currency string    `json:"currency"`
			Amount   int64     `json:"amount"`
			State    string    `json:"state"`
			Tries    int       `json:"tries"`
			Next     string    `json:"next"`
			Paused   bool      `json:"paused"`
		} `json:"autopay"`
		MoreAutopay int `json:"more_autopay"`
	} `json:"attention"`
}

// countedBody is a sum of invoices or payments and how many there are.
type countedBody struct {
	Total int64 `json:"total"`
	Count int   `json:"count"`
}

// Home says how far setting BillCycle up has come, each step done as it is
// taken on the settings pages. Mail goes to the log here, as in development,
// so that a test goes through without a mail server.
func TestHome(t *testing.T) {
	a := newAPIFor(t, config.Config{App: config.AppConfig{PublicURL: "http://localhost:8080", MailSender: config.MailLog}})
	a.member("sortiz", "Sam Ortiz", models.RoleAdmin, samPassword)
	sam := a.signIn("sortiz", samPassword, computerUA)
	home := func() homeBody {
		t.Helper()
		rec := a.do(request{method: http.MethodGet, path: "/api/v1/admin/home", cookie: sam})
		expect(t, rec, http.StatusOK, "")
		return decode[homeBody](t, rec)
	}

	// The first start: the first Admin, and nothing else. Mail has no
	// address to send from yet, and neither Stripe nor PayPal any keys.
	h := home()
	if s := h.Setup; h.BusinessName != "" || h.Currency != "USD" || h.TimeZone != "UTC" ||
		s.Business || s.Payments || s.Cards || s.Provider != "stripe" || s.Live || s.Keys || s.PayPal ||
		s.PayPalLive || s.Mail || s.From != "" || s.Tested || s.Team != 1 || s.Customers != 0 {
		t.Fatalf("at the first start: %+v", h)
	}

	// The business, which mail is from until Sending mail says otherwise.
	expect(t, a.do(request{method: http.MethodPatch, path: "/api/v1/admin/settings/general", cookie: sam,
		body: map[string]any{
			"business_name": "Fjord Works", "billing_email": "billing@fjord.example", "time_zone": "America/New_York",
		}}), http.StatusOK, "")
	h = home()
	if s := h.Setup; h.BusinessName != "Fjord Works" || h.TimeZone != "America/New_York" ||
		!s.Business || !s.Mail || s.From != "billing@fjord.example" || s.Tested {
		t.Fatalf("with the business: %+v", h)
	}

	// A test that goes through.
	expect(t, a.do(request{method: http.MethodPost, path: "/api/v1/admin/settings/mail/tests", cookie: sam,
		body: map[string]any{"to": "sam@fjord.example", "settings": map[string]any{}}}), http.StatusOK, "")
	if s := home().Setup; !s.Tested {
		t.Fatalf("after a test: %+v", s)
	}

	// Somebody else to sign in, and somebody turned off, who is not counted.
	a.member("lchen", "Lee Chen", models.RoleBilling, leePassword)
	gone := a.member("pmoss", "Pat Moss", models.RoleStaff, patPassword)
	if err := a.db.Model(gone).Update("disabled", true).Error; err != nil {
		t.Fatal(err)
	}
	if s := home().Setup; s.Team != 2 {
		t.Fatalf("with the team: %+v", s)
	}

	// The first customer, added by hand, which brings the customers in.
	expect(t, a.do(request{method: http.MethodPost, path: "/api/v1/admin/customers", cookie: sam, body: harborPine()}),
		http.StatusCreated, "")
	if s := home().Setup; s.Customers != 1 {
		t.Fatalf("with a customer: %+v", s)
	}

	// On a development server the stand-ins take payments by card and from
	// PayPal accounts alike, whatever keys are saved.
	dev := newAPIFor(t, config.Config{App: config.AppConfig{
		PublicURL: "http://localhost:8080", MailSender: config.MailLog, BillingProvider: config.ProviderDev,
	}})
	dev.member("sortiz", "Sam Ortiz", models.RoleAdmin, samPassword)
	rec := dev.do(request{method: http.MethodGet, path: "/api/v1/admin/home",
		cookie: dev.signIn("sortiz", samPassword, computerUA)})
	expect(t, rec, http.StatusOK, "")
	if s := decode[homeBody](t, rec).Setup; !s.Payments || !s.Cards || s.Provider != "dev" || !s.PayPal {
		t.Fatalf("on a development server: %+v", s)
	}
}

// Once an invoice has gone, home adds up what is owed, what was billed this
// year and what was collected in the business's currency, any other counted
// apart, and lists what needs somebody: an invoice far overdue, with the
// reminders it was sent, a scheduled send that could not be made, a payment
// disputed, and a bank payment clearing.
func TestHomeOnANormalDay(t *testing.T) {
	a := newAPI(t, "http://localhost:8080")
	sam := billing(t, a)
	home := func() homeBody {
		t.Helper()
		rec := a.do(request{method: http.MethodGet, path: "/api/v1/admin/home", cookie: sam})
		expect(t, rec, http.StatusOK, "")
		return decode[homeBody](t, rec)
	}
	today := time.Now().UTC()

	// Before anything is sent it is the first day: nothing is added up, and
	// the lists are empty rather than missing.
	h := home()
	if f := h.Figures; h.Billed || h.Today != today.Format(time.DateOnly) || f.Outstanding != (countedBody{}) ||
		len(f.ByMonth) != 12 || len(f.CollectedByMonth) != 12 || len(f.Aging) != 5 || f.Others == nil ||
		h.Attention.Overdue == nil || h.Attention.LateFees == nil || h.Attention.NotSent == nil ||
		h.Attention.Disputed == nil || h.Attention.LostDisputes == nil || h.Attention.DisputeNotes == nil ||
		h.Attention.Clearing == nil || h.Attention.Autopay == nil {
		t.Fatalf("before anything is sent: %+v", h)
	}

	// An invoice due in its fifteen days; one long overdue and reminded
	// once; and one in another currency, which a customer who chose it
	// would have. That is written in here, as how it came to be is not
	// what is tested.
	due, late, cad := sentDraft(t, a, sam), sentDraft(t, a, sam), sentDraft(t, a, sam)
	lateOn := today.AddDate(0, 0, -45).Format(time.DateOnly)
	if err := a.db.Model(&models.Invoice{}).Where("id = ?", late.ID).Update("due_on", lateOn).Error; err != nil {
		t.Fatal(err)
	}
	expect(t, a.do(request{method: http.MethodPost, path: "/api/v1/admin/invoices/" + late.Number + "/reminders",
		cookie: sam}), http.StatusOK, "")
	if err := a.db.Model(&models.Invoice{}).Where("id = ?", cad.ID).Update("currency", "CAD").Error; err != nil {
		t.Fatal(err)
	}
	// A late fee the long overdue one had two days ago, written in alone, so
	// that the figures are as they were.
	feeOn := today.AddDate(0, 0, -2).Format(time.DateOnly)
	if err := a.db.Create(&models.LateFee{
		InvoiceID: late.ID, FeeNo: 1, AddedOn: feeOn, AddedAt: today, Base: late.Total, Rate: 1500, Smallest: 2500,
		Amount: 2500, Taxes: []models.LateFeeTax{}, Total: 2500,
	}).Error; err != nil {
		t.Fatal(err)
	}

	// A draft scheduled to go, whose send could not be made when it fell
	// due, as the worker would have found it.
	draft := decode[draftBody](t, a.do(request{method: http.MethodPost, path: "/api/v1/admin/invoices", cookie: sam,
		body: redesignBody("kestrel-law")}))
	expect(t, a.do(request{method: http.MethodPost, path: fmt.Sprintf("/api/v1/admin/invoices/drafts/%d/schedule", draft.ID),
		cookie: sam, body: scheduleBody(today.AddDate(0, 0, 1).Format(time.DateOnly)+"T08:00",
			fmt.Sprintf("INV-%s-0004", today.Format("2006")), "billing@kestrel.example")}), http.StatusOK, "")
	failedAt := time.Now().UTC().Truncate(time.Second)
	problem := "Kestrel Law is archived, so nothing is sent to them."
	if err := a.db.Model(&models.ScheduledSend{}).Where("invoice_id = ?", draft.ID).
		Updates(map[string]any{"failed_at": failedAt, "problem": problem}).Error; err != nil {
		t.Fatal(err)
	}

	// A check towards the invoice not yet due, which is what was collected,
	// and leaves the rest of that invoice owed.
	rec := a.do(request{method: http.MethodPost, path: "/api/v1/admin/payments", cookie: sam,
		body: checkBody(5000, due.Number, 5000)})
	expect(t, rec, http.StatusCreated, "")
	paid := decode[paymentBody](t, rec)

	// The payment disputed an hour ago, as one by card with its fee would
	// be, which the trail says the provider told of. That is written in here
	// too.
	var p models.Payment
	if err := a.db.Where("number = ?", paid.Number).Take(&p).Error; err != nil {
		t.Fatal(err)
	}
	if err := a.db.Model(&p).Updates(map[string]any{
		"status": models.PaymentDisputed, "fee": 150, "provider": "stripe",
	}).Error; err != nil {
		t.Fatal(err)
	}
	disputedAt := time.Now().UTC().Add(-time.Hour).Truncate(time.Second)
	if err := a.db.Create(&models.Activity{
		OccurredAt: disputedAt, ActorKind: models.ActorSystem, ActorName: "Stripe", Action: payments.ActionDisputed,
		Details: "{}", CustomerID: &p.CustomerID, SubjectKind: models.SubjectPayment, SubjectID: &p.ID,
	}).Error; err != nil {
		t.Fatal(err)
	}

	// An earlier dispute of its card fee, lost ten minutes ago, which took
	// the fee back as a refund Stripe made. That is written in too.
	lostAt := time.Now().UTC().Add(-10 * time.Minute).Truncate(time.Second)
	if err := a.db.Create(&models.Refund{
		PaymentID: p.ID, Amount: 150, Fee: 150, Reason: models.RefundDisputeLost, ProviderRefund: "du_1",
		RefundedOn: lostAt.Format(time.DateOnly), RefundedBy: "Stripe", CreatedAt: lostAt,
	}).Error; err != nil {
		t.Fatal(err)
	}

	// Another dispute of it, lost five minutes ago for $1.50 more than was
	// left of it, so that $50.00 was recorded lost, all that was left, which
	// the trail says. That is written in too.
	notedAt := time.Now().UTC().Add(-5 * time.Minute).Truncate(time.Second)
	if err := a.db.Create(&models.Activity{
		OccurredAt: notedAt, ActorKind: models.ActorSystem, ActorName: "Stripe", Action: payments.ActionDisputeOver,
		Details:    `{"amount": 5150, "currency": "USD", "left": 5000, "over": 150, "dispute": "du_2"}`,
		CustomerID: &p.CustomerID, SubjectKind: models.SubjectPayment, SubjectID: &p.ID,
	}).Error; err != nil {
		t.Fatal(err)
	}

	// A bank payment Kestrel Law started two days ago, which its bank has
	// yet to clear, and which pays nothing until it does: it is written in
	// as well, towards no invoice, so that the figures are as they were.
	startedOn := today.AddDate(0, 0, -2).Format(time.DateOnly)
	if err := a.db.Create(&models.Payment{
		Number: "PAY-2026-9001", CustomerID: p.CustomerID, Status: models.PaymentPending,
		Method: models.MethodBankAccount, Amount: 65000, Currency: "USD", ReceivedOn: startedOn,
		CreatedAt: today, UpdatedAt: today, Provider: "stripe", BankName: "Ledyard Bank", Last4: "3307",
	}).Error; err != nil {
		t.Fatal(err)
	}

	// Autopay declined the invoice not yet due twice, three days ago and
	// today, and tries again a week after the first, by the retry days
	// Settings sets at first. That is written in too, with the card it
	// charges.
	a.chargesCard(t, p.CustomerID)
	if err := a.db.Model(&models.Invoice{}).Where("id = ?", due.ID).Updates(map[string]any{
		"autopay_state": models.AutopayRetrying, "autopay_tries": 2,
		"autopay_first_on": today.AddDate(0, 0, -3).Format(time.DateOnly), "autopay_last_on": today.Format(time.DateOnly),
	}).Error; err != nil {
		t.Fatal(err)
	}

	h = home()
	f := h.Figures
	byMonth, collectedByMonth := make([]int64, 12), make([]int64, 12)
	byMonth[today.Month()-1], collectedByMonth[today.Month()-1] = due.Total+late.Total, 5000
	owed := due.Total - 5000
	if !h.Billed || f.Outstanding != (countedBody{owed + late.Total, 2}) || f.Overdue != (countedBody{late.Total, 1}) ||
		f.OldestDays != 45 || f.Collected != (countedBody{5000, 1}) || !slices.Equal(f.ByMonth, byMonth) ||
		!slices.Equal(f.CollectedByMonth, collectedByMonth) ||
		!slices.Equal(f.Aging, []countedBody{{owed, 1}, {}, {late.Total, 1}, {}, {}}) ||
		len(f.Others) != 1 || f.Others[0].Currency != "CAD" || f.Others[0].Outstanding != cad.Total ||
		f.Others[0].Overdue != 0 || f.Others[0].Billed != cad.Total || f.Others[0].Collected != 0 {
		t.Fatalf("figures: %+v", f)
	}
	kestrel := namedBody{Slug: "kestrel-law", Name: "Kestrel Law"}
	if o := h.Attention.Overdue; len(o) != 1 || o[0].Number != late.Number || o[0].Customer != kestrel ||
		o[0].Currency != "USD" || o[0].Total != late.Total || o[0].DueOn != lateOn || o[0].Days != 45 ||
		o[0].Reminders != 1 || h.Attention.MoreOverdue != 0 {
		t.Fatalf("far overdue: %+v", h.Attention)
	}
	if l := h.Attention.LateFees; len(l) != 1 || l[0].Number != late.Number || l[0].Customer != kestrel ||
		l[0].Currency != "USD" || l[0].Amount != 2500 || l[0].AddedOn != feeOn || l[0].Days != 45 ||
		h.Attention.MoreLateFees != 0 {
		t.Fatalf("late fees: %+v", h.Attention)
	}
	if n := h.Attention.NotSent; len(n) != 1 || n[0].InvoiceID != draft.ID || n[0].Customer != kestrel ||
		n[0].Problem != problem || !n[0].FailedAt.Equal(failedAt) {
		t.Fatalf("not sent: %+v", h.Attention)
	}
	if d := h.Attention.Disputed; len(d) != 1 || d[0].Number != paid.Number || d[0].Customer != kestrel ||
		d[0].Currency != "USD" || d[0].Amount != 5150 || d[0].Provider != "stripe" ||
		!d[0].DisputedAt.Equal(disputedAt) || h.Attention.MoreDisputed != 0 {
		t.Fatalf("disputed: %+v", h.Attention)
	}
	if l := h.Attention.LostDisputes; len(l) != 1 || l[0].Number != paid.Number || l[0].Customer != kestrel ||
		l[0].Currency != "USD" || l[0].Amount != 150 || l[0].Provider != "stripe" ||
		l[0].LostOn != lostAt.Format(time.DateOnly) ||
		h.Attention.MoreLostDisputes != 0 {
		t.Fatalf("lost disputes: %+v", h.Attention)
	}
	if n := h.Attention.DisputeNotes; len(n) != 1 || n[0].Kind != payments.NoteOver || n[0].Number != paid.Number ||
		n[0].Customer != kestrel || n[0].Currency != "USD" || n[0].Amount != 5000 || n[0].Provider != "stripe" ||
		!n[0].At.Equal(notedAt) || h.Attention.MoreDisputeNotes != 0 {
		t.Fatalf("dispute notes: %+v", h.Attention)
	}
	if c := h.Attention.Clearing; len(c) != 1 || c[0].Number != "PAY-2026-9001" || c[0].Customer != kestrel ||
		c[0].Currency != "USD" || c[0].Amount != 65000 || c[0].Bank != "Ledyard Bank" || c[0].Last4 != "3307" ||
		c[0].StartedOn != startedOn || h.Attention.MoreClearing != 0 {
		t.Fatalf("clearing: %+v", h.Attention)
	}
	if ap := h.Attention.Autopay; len(ap) != 1 || ap[0].Number != due.Number || ap[0].Customer != kestrel ||
		ap[0].Currency != "USD" || ap[0].Amount != owed || ap[0].State != models.AutopayRetrying || ap[0].Tries != 2 ||
		ap[0].Next != today.AddDate(0, 0, 4).Format(time.DateOnly) || ap[0].Paused || h.Attention.MoreAutopay != 0 {
		t.Fatalf("autopay: %+v", h.Attention)
	}
}

// On a normal day home adds up monthly recurring from the subscriptions
// active, one its customer cancelled among them until it ends, with how many
// autopay charges; lists the next days subscriptions run on, with what they
// bill before tax and how many autopay charges; and lists the one cancelled,
// with the invoice it leaves to pay. On the first day there is none of it.
func TestHomeCountsTheSubscriptions(t *testing.T) {
	a := standIn(t)
	sam := billing(t, a)
	expect(t, a.do(request{method: http.MethodPost, path: "/api/v1/admin/customers", cookie: sam, body: harborPine()}),
		http.StatusCreated, "")
	home := func() homeBody {
		t.Helper()
		rec := a.do(request{method: http.MethodGet, path: "/api/v1/admin/home", cookie: sam})
		expect(t, rec, http.StatusOK, "")
		return decode[homeBody](t, rec)
	}
	subscribe := func(customer, start string) subscriptionBody {
		t.Helper()
		rec := a.do(request{method: http.MethodPost, path: "/api/v1/admin/subscriptions", cookie: sam,
			body: careBody(customer, start)})
		expect(t, rec, http.StatusCreated, "")
		return decode[subscriptionBody](t, rec)
	}
	kestrel, harbor := subscribe("kestrel-law", firstOfMonths(1)), subscribe("harbor-pine-dental", firstOfMonths(2))
	if h := home(); h.Billed || h.Runs == nil || len(h.Runs) != 0 || h.Figures.Recurring.Active != 0 ||
		h.Figures.Recurring.Others == nil || h.Attention.Cancelled == nil || len(h.Attention.Cancelled) != 0 {
		t.Fatalf("on the first day: runs %+v, recurring %+v, cancelled %+v", h.Runs, h.Figures.Recurring,
			h.Attention.Cancelled)
	}

	// Kestrel's starts now, which bills them; they turn autopay on, which
	// it charges, and cancel it, which leaves its invoice to pay.
	rec := a.do(request{method: http.MethodPost, cookie: sam,
		path: fmt.Sprintf("/api/v1/admin/subscriptions/%d/run-now", kestrel.ID)})
	expect(t, rec, http.StatusOK, "")
	started := decode[subscriptionPageBody](t, rec)
	a.kestrelTurnsOnAutopay(t)
	expect(t, a.do(request{method: http.MethodPost, cookie: a.kestrelSignedIn(), body: map[string]any{},
		path: fmt.Sprintf("/api/v1/portal/subscriptions/%d/cancel", kestrel.ID)}), http.StatusOK, "")

	h := home()
	if r := h.Figures.Recurring; !h.Billed || r.Monthly != kestrel.Monthly || r.Active != 1 || r.Autopay != 1 ||
		r.Others == nil || len(r.Others) != 0 {
		t.Fatalf("monthly recurring: %+v", r)
	}
	// Only Harbor's runs are to come, each month from its start, emailed to
	// pay.
	if len(h.Runs) != 4 {
		t.Fatalf("the next runs: %+v", h.Runs)
	}
	for i, run := range h.Runs {
		if want := firstOfMonths(2 + i); run.On != want || run.Count != 1 || run.Charged != 0 ||
			!slices.Equal(run.Amounts, []sumBody{{Currency: "USD", Amount: harbor.Amount}}) {
			t.Errorf("run %d: %+v, want one on %s", i, run, want)
		}
	}
	ends := time.Date(time.Now().UTC().Year(), time.Now().UTC().Month()+1, 0, 0, 0, 0, 0, time.UTC).
		Format(time.DateOnly)
	c := h.Attention.Cancelled
	if len(c) != 1 || h.Attention.MoreCancelled != 0 || c[0].Subscription.ID != kestrel.ID ||
		c[0].Subscription.Name != "Managed IT" || c[0].Subscription.Currency != "USD" ||
		c[0].Subscription.Amount != kestrel.Amount || c[0].Subscription.EveryCount != 1 ||
		c[0].Subscription.EveryUnit != models.EveryMonths || c[0].Subscription.OnDay != 1 ||
		c[0].Customer != (namedBody{Slug: "kestrel-law", Name: "Kestrel Law"}) || c[0].EndsOn != ends ||
		c[0].Owed == nil || started.Invoices[0].Number == nil || c[0].Owed.Number != *started.Invoices[0].Number ||
		c[0].Owed.RunOn != started.Invoices[0].RunOn {
		t.Fatalf("cancelled: %+v, %d more", c, h.Attention.MoreCancelled)
	}
}

// Home is read whole or not at all: a database that fails answers 500 rather
// than a page that says less has been done, or is owed, than has or is.
func TestHomeWhenTheDatabaseFails(t *testing.T) {
	a := newAPI(t, "http://localhost:8080")
	sam := billing(t, a)
	// An invoice far overdue, which autopay gave up on after its last try,
	// so that every question home asks is asked.
	late := sentDraft(t, a, sam)
	if err := a.db.Model(&models.Invoice{}).Where("id = ?", late.ID).Updates(map[string]any{
		"due_on": time.Now().UTC().AddDate(0, 0, -45).Format(time.DateOnly), "autopay_state": models.AutopayKeptDue,
		"autopay_tries": 4,
	}).Error; err != nil {
		t.Fatal(err)
	}
	tests := []struct {
		name  string
		fault testsupport.Fault
	}{
		{"the last test of mail", testsupport.Fault{Op: testsupport.Query, Table: "activity"}},
		// The session check's own read of staff comes first, and is let
		// through.
		{"the team", testsupport.Fault{Op: testsupport.Query, Table: "staff", After: 1}},
		// Whether anything was sent is a statement of the query kind; what
		// is owed and what was billed are read with the customer joined, of
		// the row kind, as are the sends not made and the reminders counted.
		{"whether an invoice was sent", testsupport.Fault{Op: testsupport.Query, Table: "invoices"}},
		{"the invoices owed", testsupport.Fault{Op: testsupport.Row, Table: "invoices"}},
		{"the invoices billed", testsupport.Fault{Op: testsupport.Row, Table: "invoices", After: 1}},
		{"the money that came in", testsupport.Fault{Op: testsupport.Row, Table: "payments"}},
		{"the sends not made", testsupport.Fault{Op: testsupport.Row, Table: "scheduled_sends"}},
		{"the late fees added", testsupport.Fault{Op: testsupport.Row, Table: "late_fees"}},
		// The payments disputed, and what disputes' ends told staff to
		// look into, are found from the trail before the reminders are
		// counted from it.
		{"the payments disputed", testsupport.Fault{Op: testsupport.Row, Table: "activity"}},
		{"what disputes left to look into", testsupport.Fault{Op: testsupport.Row, Table: "activity", After: 1}},
		// The bank payments clearing are read after the money that came in.
		{"the bank payments clearing", testsupport.Fault{Op: testsupport.Row, Table: "payments", After: 1}},
		// The invoices autopay could not charge are found after whether an
		// invoice was sent, and then whose they are.
		{"the invoices autopay could not charge", testsupport.Fault{Op: testsupport.Query, Table: "invoices", After: 1}},
		// The customers are counted for setup first.
		{"the customers counted", testsupport.Fault{Op: testsupport.Query, Table: "customers"}},
		{"whose they are", testsupport.Fault{Op: testsupport.Query, Table: "customers", After: 1}},
		{"the reminders sent", testsupport.Fault{Op: testsupport.Row, Table: "activity", After: 2}},
		// Monthly recurring is added up by the database, of the row kind;
		// its figures then read the cancelled ones and the next run, of the
		// query kind, before the next runs and the cancelled are read.
		{"monthly recurring", testsupport.Fault{Op: testsupport.Row, Table: "subscriptions"}},
		{"the next runs", testsupport.Fault{Op: testsupport.Query, Table: "subscriptions", After: 2}},
		{"the subscriptions cancelled", testsupport.Fault{Op: testsupport.Query, Table: "subscriptions", After: 3}},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			testsupport.Fail(t, a.db, tt.fault)
			failed(t, a.do(request{method: http.MethodGet, path: "/api/v1/admin/home", cookie: sam}))
		})
	}
	expect(t, a.do(request{method: http.MethodGet, path: "/api/v1/admin/home", cookie: sam}), http.StatusOK, "")
}
