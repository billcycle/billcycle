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

package customers_test

import (
	"maps"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/billcycle/billcycle/apierr"
	"github.com/billcycle/billcycle/models"
	"github.com/billcycle/billcycle/services/customers"
	"github.com/billcycle/billcycle/services/settings"
)

// several adds customers a minute apart, in the order given, and archives
// those whose name starts with "Old".
func several(t *testing.T, w *world, names ...string) {
	t.Helper()
	for i, name := range names {
		w.clock = now.Add(time.Duration(i) * time.Minute)
		in := customers.Input{
			Name: name, Contact: "Contact " + name, Email: strings.ToLower(strings.ReplaceAll(name, " ", ".")) + "@example.com",
		}
		c := w.add(t, in)
		if strings.HasPrefix(name, "Old") {
			if _, err := w.svc.Archive(t.Context(), admin, c.Slug); err != nil {
				t.Fatal(err)
			}
		}
	}
}

func names(list []models.Customer) []string {
	var out []string
	for _, c := range list {
		out = append(out, c.Name)
	}
	return out
}

// The list holds the customers on it, by name whatever the case or newest
// first, a page at a time with how many there are in all; the Archived tab
// holds the others. A search looks in the name, the contact, the email and
// the phone.
func TestList(t *testing.T) {
	w := newWorld(t, oneCurrency())
	several(t, w, "Birchwood Books", "juniper Ridge", "Old Mill Bakery", "Alder Dental Care", "Harbor Dental")
	if err := w.db.Model(&models.Customer{}).Where("name = ?", "Harbor Dental").Update("phone", "(207) 555-0186").
		Error; err != nil {
		t.Fatal(err)
	}
	byName := []string{"Alder Dental Care", "Birchwood Books", "Harbor Dental", "juniper Ridge"}
	tests := []struct {
		name  string
		opts  customers.ListOptions
		want  []string
		total int64
	}{
		{"by name", customers.ListOptions{Limit: 10}, byName, 4},
		{"by name, asked for", customers.ListOptions{Sort: customers.SortName, Limit: 10}, byName, 4},
		{"newest first", customers.ListOptions{Sort: customers.SortNewest, Limit: 10}, []string{"Harbor Dental", "Alder Dental Care", "juniper Ridge", "Birchwood Books"}, 4},
		{"a page", customers.ListOptions{Limit: 2, Offset: 1}, []string{"Birchwood Books", "Harbor Dental"}, 4},
		{"archived", customers.ListOptions{Status: customers.StatusArchived, Limit: 10}, []string{"Old Mill Bakery"}, 1},
		{"by name, searched", customers.ListOptions{Query: " dental ", Limit: 10}, []string{"Alder Dental Care", "Harbor Dental"}, 2},
		{"by contact", customers.ListOptions{Query: "contact birch", Limit: 10}, []string{"Birchwood Books"}, 1},
		{"by email", customers.ListOptions{Query: "juniper.ridge@", Limit: 10}, []string{"juniper Ridge"}, 1},
		{"by phone", customers.ListOptions{Query: "555-0186", Limit: 10}, []string{"Harbor Dental"}, 1},
		{"a search with a wildcard in it, taken as typed", customers.ListOptions{Query: "%", Limit: 10}, nil, 0},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			list, total, err := w.svc.List(t.Context(), tt.opts)
			if err != nil {
				t.Fatal(err)
			}
			if got := names(list); !slices.Equal(got, tt.want) || total != tt.total {
				t.Errorf("listed %q of %d, want %q of %d", got, total, tt.want, tt.total)
			}
		})
	}

	t.Run("an order there is none of", func(t *testing.T) {
		_, _, err := w.svc.List(t.Context(), customers.ListOptions{Sort: "oldest"})
		if e, _ := refusal(t, err); e.Code != apierr.CodeValidation || !strings.Contains(e.Message, `"oldest"`) {
			t.Errorf("List by oldest = %v, want it refused", err)
		}
	})
	t.Run("a status there is none of", func(t *testing.T) {
		_, _, err := w.svc.List(t.Context(), customers.ListOptions{Status: "late"})
		if e, _ := refusal(t, err); e.Code != apierr.CodeValidation || !strings.Contains(e.Message, `"late"`) {
			t.Errorf("List of those late = %v, want it refused", err)
		}
	})

	counts, err := w.svc.Counts(t.Context())
	if err != nil || counts != (customers.Counts{All: 4, Archived: 1}) {
		t.Errorf("Counts = %+v, %v, want 4 and 1 archived", counts, err)
	}
}

// The list filters customers by how far their people have come into the
// portal: visited, whether invited or not; invited and not signed in yet; or
// neither. Settings › Customer portal counts them the same way, leaving out
// the archived, as the list does.
func TestListByPortalUse(t *testing.T) {
	w := newWorld(t, oneCurrency())
	several(t, w, "Alder Dental Care", "Birchwood Books", "Harbor Dental", "juniper Ridge", "Old Mill Bakery")
	at := now.Add(-time.Hour)
	for name, columns := range map[string]map[string]any{
		"Alder Dental Care": {"visited_at": at},
		"Birchwood Books":   {"visited_at": at, "invited_at": at},
		"Harbor Dental":     {"invited_at": at},
		"Old Mill Bakery":   {"visited_at": at},
	} {
		of := w.db.Model(&models.Customer{}).Select("id").Where("name = ?", name)
		if err := w.db.Model(&models.Membership{}).Where("customer_id IN (?)", of).Updates(columns).Error; err != nil {
			t.Fatal(err)
		}
	}
	for _, tt := range []struct {
		portal string
		want   []string
	}{
		{"", []string{"Alder Dental Care", "Birchwood Books", "Harbor Dental", "juniper Ridge"}},
		{models.PortalVisited, []string{"Alder Dental Care", "Birchwood Books"}},
		{models.PortalInvited, []string{"Harbor Dental"}},
		{models.PortalNever, []string{"juniper Ridge"}},
	} {
		list, total, err := w.svc.List(t.Context(), customers.ListOptions{Portal: tt.portal, Limit: 10})
		if got := names(list); err != nil || !slices.Equal(got, tt.want) || total != int64(len(tt.want)) {
			t.Errorf("portal %q: %q of %d, %v, want %q", tt.portal, got, total, err, tt.want)
		}
	}
	_, _, err := w.svc.List(t.Context(), customers.ListOptions{Portal: "signed_in"})
	if e, _ := refusal(t, err); e.Code != apierr.CodeValidation || !strings.Contains(e.Message, `"signed_in"`) {
		t.Errorf("List of those signed in = %v, want it refused", err)
	}
	use, err := w.svc.PortalUse(t.Context())
	if want := (customers.PortalUse{Visited: 2, Invited: 1, Never: 1}); err != nil || use != want {
		t.Errorf("PortalUse = %+v, %v, want %+v", use, err, want)
	}
}

// The On autopay tab holds the customers on the lists whose autopay charges,
// on or paused waiting for another method, and the Autopay filter narrows any
// tab to them or to the rest. The methods autopay charges are read for those
// it charges with one.
func TestListByAutopay(t *testing.T) {
	w := newWorld(t, oneCurrency())
	several(t, w, "Alder Dental Care", "Birchwood Books", "Harbor Dental", "juniper Ridge", "Old Mill Bakery")
	visa := models.PaymentMethod{
		Provider: "dev", ProviderMethod: "pm_visa", Kind: models.MethodCard, CardBrand: "visa", Last4: "4242",
		ExpMonth: 12, ExpYear: 2030, SavedBy: "Dana", CreatedAt: now,
	}
	if err := w.db.Create(&visa).Error; err != nil {
		t.Fatal(err)
	}
	for name, columns := range map[string]map[string]any{
		"Alder Dental Care": {"autopay": models.AutopayOn, "autopay_method_id": visa.ID},
		"Harbor Dental":     {"autopay": models.AutopayPaused},
		// Off the lists, the archived are on no tab but their own.
		"Old Mill Bakery": {"autopay": models.AutopayOn},
	} {
		if err := w.db.Model(&models.Customer{}).Where("name = ?", name).Updates(columns).Error; err != nil {
			t.Fatal(err)
		}
	}
	for _, tt := range []struct {
		name string
		opts customers.ListOptions
		want []string
	}{
		{"the tab", customers.ListOptions{Status: customers.StatusAutopay}, []string{"Alder Dental Care", "Harbor Dental"}},
		{"on", customers.ListOptions{Autopay: customers.AutopayOn}, []string{"Alder Dental Care", "Harbor Dental"}},
		{"off", customers.ListOptions{Autopay: customers.AutopayOff}, []string{"Birchwood Books", "juniper Ridge"}},
		{"on, archived", customers.ListOptions{Status: customers.StatusArchived, Autopay: customers.AutopayOn},
			[]string{"Old Mill Bakery"}},
	} {
		tt.opts.Limit = 10
		list, total, err := w.svc.List(t.Context(), tt.opts)
		if got := names(list); err != nil || !slices.Equal(got, tt.want) || total != int64(len(tt.want)) {
			t.Errorf("%s: %q of %d, %v, want %q", tt.name, got, total, err, tt.want)
		}
	}
	_, _, err := w.svc.List(t.Context(), customers.ListOptions{Autopay: "paused"})
	if e, _ := refusal(t, err); e.Code != apierr.CodeValidation || !strings.Contains(e.Message, `"paused"`) {
		t.Errorf("List of those paused = %v, want it refused", err)
	}
	counts, err := w.svc.Counts(t.Context())
	if err != nil || counts != (customers.Counts{All: 4, Autopay: 2, Archived: 1}) {
		t.Errorf("Counts = %+v, %v, want 4, 2 on autopay and 1 archived", counts, err)
	}

	all, _, err := w.svc.List(t.Context(), customers.ListOptions{Limit: 10})
	if err != nil {
		t.Fatal(err)
	}
	methods, err := w.svc.AutopayMethods(t.Context(), all)
	if err != nil {
		t.Fatal(err)
	}
	if len(methods) != 1 {
		t.Fatalf("AutopayMethods = %+v, want Alder's card alone", methods)
	}
	for id, m := range methods {
		if id != all[0].ID || m.ID != visa.ID {
			t.Errorf("AutopayMethods = %d: %+v, want Alder's (%d) Visa", id, m, all[0].ID)
		}
	}
	if none, err := w.svc.AutopayMethods(t.Context(), all[1:2]); err != nil || len(none) != 0 {
		t.Errorf("AutopayMethods of Birchwood = %+v, %v, want none", none, err)
	}
}

// The list says whom autopay is failing for: the invoice it is retrying for
// each customer whose autopay charges, on or paused, with how many tries the
// bank declined and the day of the next, "" once the retry days leave none.
// Of two it retries for one customer, it is the one it tries next, one with
// a day before one without. An invoice it waits to charge, or one paid, is
// not failing, and a customer whose autopay is off has none.
func TestAutopayRetrying(t *testing.T) {
	st := oneCurrency()
	st.v.Autopay.RetryDays = "3,7,14"
	w := newWorld(t, st)
	several(t, w, "Alder Dental Care", "Birchwood Books", "Cedar Studio", "Harbor Dental", "Juniper Ridge")
	for name, on := range map[string]string{
		"Alder Dental Care": models.AutopayOn, "Birchwood Books": models.AutopayOn, "Cedar Studio": models.AutopayOn,
		"Harbor Dental": models.AutopayPaused,
	} {
		if err := w.db.Model(&models.Customer{}).Where("name = ?", name).Update("autopay", on).Error; err != nil {
			t.Fatal(err)
		}
	}
	// The customers are read as the list reads them, autopay and all.
	var all []models.Customer
	if err := w.db.Order("id").Find(&all).Error; err != nil {
		t.Fatal(err)
	}
	alder, birchwood, cedar, dental, juniper := all[0], all[1], all[2], all[3], all[4]
	// tried gives c an invoice in status that autopay is with as state, first
	// tried on first and last on last, tries times.
	tried := func(c models.Customer, status, state, first, last string, tries int) {
		t.Helper()
		w.invoiced(t, &c, status, "2026-12-31", "USD", 10000)
		var inv models.Invoice
		if err := w.db.Order("id DESC").Take(&inv).Error; err != nil {
			t.Fatal(err)
		}
		if err := w.db.Model(&inv).Updates(map[string]any{
			"autopay_state": state, "autopay_first_on": first, "autopay_last_on": last, "autopay_tries": tries,
			"autopay_on": "2026-11-01",
		}).Error; err != nil {
			t.Fatal(err)
		}
	}
	tried(alder, models.InvoiceDue, models.AutopayRetrying, "2026-12-01", "2026-12-01", 1)
	tried(alder, models.InvoiceDue, models.AutopayRetrying, "2026-11-25", "2026-11-28", 2)
	tried(birchwood, models.InvoiceDue, models.AutopayRetrying, "2026-11-01", "2026-11-15", 4)
	tried(birchwood, models.InvoiceDue, models.AutopayRetrying, "2026-12-06", "2026-12-06", 1)
	tried(cedar, models.InvoiceDue, models.AutopayRetrying, "2026-12-07", "2026-12-07", 1)
	tried(cedar, models.InvoiceDue, models.AutopayRetrying, "2026-11-01", "2026-11-15", 4)
	tried(dental, models.InvoiceDue, models.AutopayRetrying, "2026-11-01", "2026-11-15", 4)
	tried(dental, models.InvoiceDue, models.AutopayWaiting, "", "", 0)
	tried(dental, models.InvoicePaid, models.AutopayRetrying, "2026-12-01", "2026-12-01", 1)
	tried(juniper, models.InvoiceDue, models.AutopayRetrying, "2026-12-01", "2026-12-01", 1)

	got, err := w.svc.AutopayRetrying(t.Context(), all)
	want := map[uint64]customers.Retrying{
		alder.ID:     {Tries: 2, Next: "2026-12-02"},
		birchwood.ID: {Tries: 1, Next: "2026-12-09"},
		cedar.ID:     {Tries: 1, Next: "2026-12-10"},
		dental.ID:    {Tries: 4},
	}
	if err != nil || !maps.Equal(got, want) {
		t.Errorf("AutopayRetrying = %+v, %v, want %+v", got, err, want)
	}
	if none, err := w.svc.AutopayRetrying(t.Context(), all[4:]); err != nil || none == nil || len(none) != 0 {
		t.Errorf("AutopayRetrying of Juniper = %+v, %v, want none", none, err)
	}
}

// Settings › General says how many customers on the lists are billed in each
// currency and written to in each language, and Settings › Invoices & quotes
// how many are on each payment terms.
func TestInUse(t *testing.T) {
	w := newWorld(t, choosing())
	fifteen := 15
	for i, cur := range []string{"USD", "USD", "CAD", "CAD"} {
		in := customers.Input{Name: "Customer " + string(rune('A'+i)), Email: string(rune('a'+i)) + "@example.com", Currency: cur}
		if i == 0 {
			in.TermsDays = &fifteen
		}
		c := w.add(t, in)
		if i == 3 {
			if _, err := w.svc.Archive(t.Context(), admin, c.Slug); err != nil {
				t.Fatal(err)
			}
		}
	}
	got, err := w.svc.InUse(t.Context())
	if err != nil {
		t.Fatal(err)
	}
	if len(got.Currencies) != 2 || got.Currencies["USD"] != 2 || got.Currencies["CAD"] != 1 || len(got.Languages) != 1 || got.Languages["en"] != 3 {
		t.Errorf("in use %+v, want 2 in USD, 1 in CAD (the other archived), 3 in English", got)
	}
	if len(got.Terms) != 2 || got.Terms[15] != 1 || got.Terms[30] != 2 {
		t.Errorf("terms in use %v, want 1 on Net 15 and 2 on Net 30 (the other archived)", got.Terms)
	}
}

// The form offers the business's one currency, or those offered when
// customers choose, as the settings stand when it asks; the terms, the
// languages and the places a customer may have; whether an exempt customer
// needs a certificate number; when reminders go; and whether a new
// customer's contact is invited to the portal unless staff say not.
func TestChoices(t *testing.T) {
	st := oneCurrency()
	w := newWorld(t, st)
	got := w.svc.Choices()
	if !slices.Equal(got.Currencies, []string{"USD"}) || got.Choose || got.Currency != "USD" || got.Language != "en" ||
		!slices.Equal(got.Languages, []string{"en"}) || !slices.Equal(got.Terms, customers.TermsOffered()) ||
		got.TermsDays != 30 || len(got.Countries) != 249 || !slices.Contains(got.USRegions, "VT") ||
		got.AskCertificate || got.RemindBefore || got.RemindAfter == nil || len(got.RemindAfter) != 0 || got.Invite {
		t.Errorf("choices with one currency %+v", got)
	}
	st.v.LateFees = settings.LateFees{RemindBefore: true, RemindBeforeDays: 3, RemindAfter: "3,7,14"}
	if got := w.svc.Choices(); !got.RemindBefore || !slices.Equal(got.RemindAfter, []int{3, 7, 14}) {
		t.Errorf("reminders go before %t and after %v, want before, and 3, 7 and 14 days after", got.RemindBefore,
			got.RemindAfter)
	}
	st.v.Portal.Invite = true
	if !w.svc.Choices().Invite {
		t.Error("the form's invite does not start on as Settings › Customer portal has it")
	}
	st.v.Invoicing.PaymentTerms = 15
	if got := w.svc.Choices().TermsDays; got != 15 {
		t.Errorf("a new customer starts on %d days, want the 15 Settings › Invoices & quotes now gives", got)
	}
	st.v = asking().v
	if !w.svc.Choices().AskCertificate {
		t.Error("the form is not told a certificate number is needed")
	}
	st.v = choosing().v
	if got := w.svc.Choices(); !slices.Equal(got.Currencies, []string{"USD", "CAD"}) || !got.Choose {
		t.Errorf("choices when customers choose %+v", got)
	}
	// What one caller is given is its own.
	got.Languages[0] = "fr"
	if w.svc.Choices().Languages[0] != "en" {
		t.Error("a caller changed the languages offered")
	}
}
