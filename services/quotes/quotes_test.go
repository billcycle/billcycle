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

package quotes_test

import (
	"bytes"
	"fmt"
	"net/http"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/billcycle/billcycle/apierr"
	"github.com/billcycle/billcycle/models"
	"github.com/billcycle/billcycle/services/audit"
	"github.com/billcycle/billcycle/services/invoices"
	"github.com/billcycle/billcycle/services/quotes"
)

// said is a quote as a test reads it: its number, where it stands, its
// customer and currency, its days, what it is for, its totals and who
// prepared it; then each line's amount, with /mo on those billed every
// month and the product it came from; then each tax.
func said(o *quotes.One) string {
	q := o.Quote
	var lines, taxes []string
	for _, l := range o.Lines {
		x := fmt.Sprint(l.Amount)
		if l.Monthly {
			x += "/mo"
		}
		if l.ProductID != nil {
			x += " (" + o.Products[*l.ProductID] + ")"
		}
		lines = append(lines, x)
	}
	for _, x := range o.Taxes {
		taxes = append(taxes, fmt.Sprintf("%s %s/%s %d on %d = %d", x.Kind, x.Region, x.Town, x.Rate, x.Base, x.Amount))
	}
	return fmt.Sprintf("%s %s for %s in %s, %s to %s, %q to %v: %d + %d tax = %d once, %d a month; by %s; "+
		"lines %v; taxes %v; note %q", q.Number, q.Status, o.Customer.Name, q.Currency, q.IssuedOn, q.ValidUntil,
		q.Title, q.SendTo, q.Subtotal, q.TaxTotal, q.Total, q.MonthlyTotal, o.Preparer.Name, lines, taxes, q.Note)
}

// A quote saved for the first time is a draft, numbered from the quotes'
// count, in its customer's currency, with its one-time lines taxed where the
// customer is on the day it is dated and its monthly lines apart, before
// tax; whoever saves it prepared it unless the editor says otherwise.
func TestMakingAQuote(t *testing.T) {
	w := newWorld(t)
	c := w.customer(t, "Northwind Cycles", "Woodstock", "USD")
	w.product(t, "hosting", "Hosting", 15000)
	in := store(c)
	in.Lines[2].Product = "hosting"
	o := w.create(t, w.as("sam"), in)
	want := `QUO-2026-0001 draft for Northwind Cycles in USD, 2026-12-08 to 2027-01-07, "Online store" to ` +
		`[owner@northwind-cycles.example]: 364500 + 25515 tax = 390015 once, 15000 a month; by Sam Ortiz; ` +
		`lines [405000 -40500 15000/mo (hosting)]; taxes [state VT/ 6000 on 364500 = 21870 ` +
		`local VT/Woodstock 1000 on 364500 = 3645]; note "Prices hold for the year."`
	if got := said(o); got != want {
		t.Errorf("Create =\n%s\nwant\n%s", got, want)
	}
	if !slices.Equal(w.taxes.days, []string{today}) {
		t.Errorf("the rates were found for %v, want the day the quote is dated", w.taxes.days)
	}
	got, err := w.svc.Get(t.Context(), "QUO-2026-0001")
	if err != nil {
		t.Fatal(err)
	}
	if said(got) != want {
		t.Errorf("Get =\n%s\nwant it as it was made\n%s", said(got), want)
	}
	if !got.Quote.CreatedAt.Equal(now) || got.Quote.CreatedBy != "Sam Ortiz" {
		t.Errorf("made at %v by %q, want %v by Sam Ortiz", got.Quote.CreatedAt, got.Quote.CreatedBy, now)
	}
	if trail := w.trail(t); !slices.Equal(trail, []string{"quotes.draft_made QUO-2026-0001"}) {
		t.Errorf("trail = %v", trail)
	}
	var a models.Activity
	if err := w.db.Where("action = ?", quotes.ActionDraftMade).Take(&a).Error; err != nil {
		t.Fatal(err)
	}
	if a.CustomerID == nil || *a.CustomerID != c.ID || a.SubjectID == nil || *a.SubjectID != o.Quote.ID {
		t.Errorf("the entry is about %v, of customer %v; want quote %d of customer %d", a.SubjectID, a.CustomerID,
			o.Quote.ID, c.ID)
	}
}

// A quote takes its number at its first save, from a count of its own: one
// thrown away leaves a gap, as its number is never given again.
func TestQuotesAreNumberedAsTheyAreFirstSaved(t *testing.T) {
	w := newWorld(t)
	c := w.customer(t, "Northwind Cycles", "Woodstock", "USD")
	first := w.create(t, w.as("sam"), store(c))
	second := w.create(t, w.as("sam"), store(c))
	if err := w.svc.Delete(t.Context(), w.as("sam"), second.Quote.Number); err != nil {
		t.Fatal(err)
	}
	third := w.create(t, w.as("lee"), store(c))
	got := []string{first.Quote.Number, second.Quote.Number, third.Quote.Number}
	if want := []string{"QUO-2026-0001", "QUO-2026-0002", "QUO-2026-0003"}; !slices.Equal(got, want) {
		t.Errorf("numbers = %v, want %v", got, want)
	}
	if third.Preparer.Name != "Lee Park" {
		t.Errorf("prepared by %q, want whoever saved it, Lee Park", third.Preparer.Name)
	}
}

// Who prepared a quote is one of those who write quotes, with their account
// on; a quote keeps the one it has though they could not be chosen now.
func TestWhoPreparedAQuote(t *testing.T) {
	w := newWorld(t)
	c := w.customer(t, "Northwind Cycles", "Woodstock", "USD")
	tests := []struct {
		name string
		by   audit.Actor
		who  string
		want string
	}{
		{"whoever saves it", w.as("lee"), "", "Lee Park"},
		{"another who writes quotes", w.as("sam"), "lee", "Lee Park"},
		{"one who only views", w.as("sam"), "vic", "Vic Moss does not write quotes."},
		{"one whose account is off", w.as("sam"), "ana", "Ana Ruiz does not write quotes."},
		{"nobody", w.as("sam"), "nobody", "There is no member of staff 999."},
		{"BillCycle itself", audit.System, "", "Choose who prepared the quote."},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			in := store(c)
			in.PreparedBy = w.team[tt.who].ID
			if tt.who == "nobody" {
				in.PreparedBy = 999
			}
			o, err := w.svc.Create(t.Context(), tt.by, in)
			var got string
			if e, ok := apierr.As(err); ok && e.Details["field"] == "prepared_by" {
				got = e.Message
			} else if err == nil {
				got = o.Preparer.Name
			} else {
				t.Fatalf("Create = %v", err)
			}
			if got != tt.want {
				t.Errorf("Create = %q, want %q", got, tt.want)
			}
		})
	}
	t.Run("kept", func(t *testing.T) {
		in := store(c)
		in.PreparedBy = w.team["lee"].ID
		o := w.create(t, w.as("sam"), in)
		if err := w.db.Model(&models.Staff{}).Where("id = ?", in.PreparedBy).Update("disabled", true).Error; err != nil {
			t.Fatal(err)
		}
		in.Title = "Online store and hosting"
		changed, err := w.svc.Change(t.Context(), w.as("sam"), o.Quote.Number, in)
		if err != nil || changed.Preparer.Name != "Lee Park" {
			t.Fatalf("Change keeping a preparer since turned off = %v, %v", changed, err)
		}
		in.PreparedBy = w.team["ana"].ID
		if _, err := w.svc.Change(t.Context(), w.as("sam"), o.Quote.Number, in); err == nil {
			t.Error("Change to a preparer whose account is off was saved")
		}
	})
}

// What the editor cannot keep is refused, naming the field to fix, and
// nothing is saved.
func TestRefusingAQuote(t *testing.T) {
	w := newWorld(t)
	c := w.customer(t, "Northwind Cycles", "Woodstock", "USD")
	gone := w.customer(t, "Redtail Outfitters", "Woodstock", "USD")
	if err := w.db.Model(&gone).Update("archived_at", now).Error; err != nil {
		t.Fatal(err)
	}
	tests := []struct {
		name  string
		edit  func(*quotes.Input)
		field string
		says  string
	}{
		{"no customer", func(in *quotes.Input) { in.Customer = " " }, "customer", "Choose who the quote is for."},
		{"no such customer", func(in *quotes.Input) { in.Customer = "nobody" }, "customer", `There is no customer "nobody".`},
		{"an archived customer", func(in *quotes.Input) { in.Customer = gone.Slug }, "customer",
			"Redtail Outfitters is archived: bring them back to offer them work."},
		{"not an address", func(in *quotes.Input) { in.SendTo = []string{"owner"} }, "send_to",
			`"owner" is not an email address.`},
		{"too long an address", func(in *quotes.Input) {
			in.SendTo = []string{strings.Repeat("a", 64) + "@" + strings.Repeat("b", 250) + ".example"}
		}, "send_to", "That address is too long to be delivered to."},
		{"too many addresses", func(in *quotes.Input) {
			in.SendTo = nil
			for i := range models.MaxSendTo + 1 {
				in.SendTo = append(in.SendTo, fmt.Sprintf("a%d@example.com", i))
			}
		}, "send_to", fmt.Sprintf("A quote can go to %d addresses at most.", models.MaxSendTo)},
		{"a title not text", func(in *quotes.Input) { in.Title = "Online \xff store" }, "title", "That is not text."},
		{"too long a title", func(in *quotes.Input) { in.Title = strings.Repeat("a", 256) }, "title",
			"That is too long: 255 characters at most."},
		{"no date", func(in *quotes.Input) { in.IssuedOn = "" }, "issued_on", "The quote needs the day it is dated."},
		{"not a date", func(in *quotes.Input) { in.IssuedOn = "December 8" }, "issued_on",
			`"December 8" is not a date, written as 2026-12-31.`},
		{"no last day", func(in *quotes.Input) { in.ValidUntil = "" }, "valid_until",
			"Say the last day the quote can be approved."},
		{"a last day before its date", func(in *quotes.Input) { in.ValidUntil = "2026-12-07" }, "valid_until",
			"A quote is valid until the day it is dated, or later."},
		{"too long a note", func(in *quotes.Input) { in.Note = strings.Repeat("a", 1001) }, "note", ""},
		{"a discount every month", func(in *quotes.Input) { in.Lines[1].Monthly = true }, "lines.1.monthly",
			"A discount comes off what is billed once."},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			in := store(c)
			tt.edit(&in)
			_, err := w.svc.Create(t.Context(), w.as("sam"), in)
			e, ok := apierr.As(err)
			if !ok || e.Status != http.StatusUnprocessableEntity || e.Details["field"] != tt.field ||
				!strings.Contains(e.Message, tt.says) {
				t.Fatalf("Create = %v, want it refused on %s, saying %q", err, tt.field, tt.says)
			}
		})
	}
	var n int64
	if err := w.db.Model(&models.Quote{}).Count(&n).Error; err != nil || n != 0 {
		t.Errorf("%d quotes saved (%v), want none", n, err)
	}
}

// A draft is changed as the editor says, keeping its number; saved as it is,
// nothing is written, and the trail says only what changed it, with what it
// came to before when its totals moved.
func TestChangingADraft(t *testing.T) {
	w := newWorld(t)
	c := w.customer(t, "Northwind Cycles", "Woodstock", "USD")
	kestrel := w.customer(t, "Kestrel Law", "Burlington", "CAD")
	w.product(t, "hosting", "Hosting", 15000)
	w.product(t, "backups", "Backups", 15000)
	in := store(c)
	o := w.create(t, w.as("sam"), in)
	number := o.Quote.Number
	w.clock = now.Add(time.Hour)

	// Saved as it is, by whoever.
	again, err := w.svc.Change(t.Context(), w.as("lee"), number, in)
	if err != nil {
		t.Fatal(err)
	}
	if said(again) != said(o) || !again.Quote.UpdatedAt.Equal(now) {
		t.Errorf("Change with nothing changed =\n%s at %v\nwant it as it was\n%s at %v", said(again),
			again.Quote.UpdatedAt, said(o), now)
	}

	// Each of these is a change, though the totals are as they were: asking
	// for the signed copy too.
	for _, edit := range []func(*quotes.Input){
		func(in *quotes.Input) { in.SignedCopy = true },
		func(in *quotes.Input) { in.Lines[2].Product = "hosting" },
		func(in *quotes.Input) { in.Lines[2].Product = "backups" },
		func(in *quotes.Input) { in.Lines[2].Description = "Hosting, managed" },
		func(in *quotes.Input) {
			in.Lines = append(in.Lines, invoices.LineInput{Kind: models.LineItem, Description: "Advice", Quantity: 1000})
		},
	} {
		edit(&in)
		if _, err := w.svc.Change(t.Context(), w.as("sam"), number, in); err != nil {
			t.Fatal(err)
		}
	}

	// For another customer, elsewhere, in their currency.
	in.Customer, in.Title = kestrel.Slug, "Online store for Kestrel"
	changed, err := w.svc.Change(t.Context(), w.as("sam"), number, in)
	if err != nil {
		t.Fatal(err)
	}
	want := `QUO-2026-0001 draft for Kestrel Law in CAD, 2026-12-08 to 2027-01-07, "Online store for Kestrel" to ` +
		`[owner@northwind-cycles.example]: 364500 + 21870 tax = 386370 once, 15000 a month; by Sam Ortiz; ` +
		`lines [405000 -40500 15000/mo (backups) 0]; taxes [state VT/ 6000 on 364500 = 21870]; ` +
		`note "Prices hold for the year."`
	if got := said(changed); got != want || !changed.Quote.UpdatedAt.Equal(w.clock) {
		t.Errorf("Change =\n%s at %v\nwant\n%s at %v", got, changed.Quote.UpdatedAt, want, w.clock)
	}
	var lines, taxes int64
	w.db.Model(&models.QuoteLine{}).Count(&lines)
	w.db.Model(&models.QuoteTax{}).Count(&taxes)
	if lines != 4 || taxes != 1 {
		t.Errorf("%d lines and %d taxes kept, want the 4 and the 1 it has now", lines, taxes)
	}
	trail := w.trail(t)
	if len(trail) != 7 || trail[6] != "quotes.draft_changed QUO-2026-0001" {
		t.Errorf("trail = %v, want the draft made and changed six times", trail)
	}
	if !changed.Quote.SignedCopy {
		t.Error("the signed copy asked for is not kept")
	}
	var last models.Activity
	if err := w.db.Order("id DESC").Take(&last).Error; err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(last.Details, `"total_before":390015`) {
		t.Errorf("the last change says %s, want what the quote came to before", last.Details)
	}
}

// Only a draft is changed or thrown away: a quote sent is kept as it was
// sent. A number that names no quote is not found.
func TestOnlyADraftChanges(t *testing.T) {
	w := newWorld(t)
	c := w.customer(t, "Northwind Cycles", "Woodstock", "USD")
	o := w.create(t, w.as("sam"), store(c))
	w.stood(t, o.Quote.Number, models.QuotePending, "2027-01-07")
	tests := []struct {
		name   string
		do     func(number string) error
		number string
		status int
	}{
		{"changing a sent quote", func(n string) error {
			_, err := w.svc.Change(t.Context(), w.as("sam"), n, quotes.Input{})
			return err
		}, o.Quote.Number, http.StatusConflict},
		{"deleting a sent quote", func(n string) error { return w.svc.Delete(t.Context(), w.as("sam"), n) },
			o.Quote.Number, http.StatusConflict},
		{"changing no quote", func(n string) error {
			_, err := w.svc.Change(t.Context(), w.as("sam"), n, store(c))
			return err
		}, "QUO-2026-0099", http.StatusNotFound},
		{"deleting no quote", func(n string) error { return w.svc.Delete(t.Context(), w.as("sam"), n) },
			"QUO-2026-0099", http.StatusNotFound},
		{"opening no quote", func(n string) error {
			_, err := w.svc.Get(t.Context(), n)
			return err
		}, "QUO-2026-0099", http.StatusNotFound},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			e, ok := apierr.As(tt.do(tt.number))
			if !ok || e.Status != tt.status {
				t.Fatalf("got %v, want %d", e, tt.status)
			}
		})
	}
	if trail := w.trail(t); len(trail) != 1 {
		t.Errorf("trail = %v, want only the draft made", trail)
	}
}

// A draft thrown away goes with its lines and its taxes, and the trail names
// it by its number.
func TestDeletingADraft(t *testing.T) {
	w := newWorld(t)
	c := w.customer(t, "Northwind Cycles", "Woodstock", "USD")
	o := w.create(t, w.as("sam"), store(c))
	if err := w.svc.Delete(t.Context(), w.as("sam"), o.Quote.Number); err != nil {
		t.Fatal(err)
	}
	for _, m := range []any{&models.Quote{}, &models.QuoteLine{}, &models.QuoteTax{}} {
		var n int64
		if err := w.db.Model(m).Count(&n).Error; err != nil || n != 0 {
			t.Errorf("%T: %d left (%v)", m, n, err)
		}
	}
	want := []string{"quotes.draft_made QUO-2026-0001", "quotes.draft_deleted QUO-2026-0001"}
	if trail := w.trail(t); !slices.Equal(trail, want) {
		t.Errorf("trail = %v, want %v", trail, want)
	}
}

// The editor's totals are worked out as it is typed, saving nothing: before
// it has a customer without tax, and for one archived since as for anyone.
func TestWorkingAQuoteOut(t *testing.T) {
	w := newWorld(t)
	c := w.customer(t, "Northwind Cycles", "Woodstock", "USD")
	if err := w.db.Model(&c).Update("archived_at", now).Error; err != nil {
		t.Fatal(err)
	}
	tests := []struct {
		name string
		edit func(*quotes.Input)
		want string
	}{
		{"for a customer", func(*quotes.Input) {}, "364500 + 25515 = 390015, 15000 a month, none \"\""},
		{"for nobody yet", func(in *quotes.Input) { in.Customer = "" },
			"364500 + 0 = 364500, 15000 a month, none \"no_customer\""},
		{"for nobody there is", func(in *quotes.Input) { in.Customer = "nobody" }, "customer"},
		{"without what the totals do not need", func(in *quotes.Input) {
			in.ValidUntil, in.Title, in.SendTo = "", strings.Repeat("x", 300), []string{"dana@"}
		}, "364500 + 25515 = 390015, 15000 a month, none \"\""},
		{"of a day that cannot be kept", func(in *quotes.Input) { in.IssuedOn = "soon" }, "issued_on"},
		{"of a line that cannot be kept", func(in *quotes.Input) { in.Lines[1].Monthly = true }, "lines.1.monthly"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			in := store(c)
			tt.edit(&in)
			worked, err := w.svc.WorkOut(t.Context(), in)
			got := fmt.Sprintf("%d + %d = %d, %d a month, none %q", worked.Subtotal, worked.TaxTotal, worked.Total,
				worked.Monthly, worked.None)
			if e, ok := apierr.As(err); ok {
				got = fmt.Sprint(e.Details["field"])
			} else if err != nil {
				t.Fatal(err)
			}
			if got != tt.want {
				t.Errorf("WorkOut = %s, want %s", got, tt.want)
			}
		})
	}
	var n int64
	if err := w.db.Model(&models.Quote{}).Count(&n).Error; err != nil || n != 0 {
		t.Errorf("%d quotes saved (%v), want none", n, err)
	}
}

// The editor offers the customers on the lists and those who write quotes,
// and says what a new quote starts with.
func TestTheEditorsChoices(t *testing.T) {
	w := newWorld(t)
	w.customer(t, "Northwind Cycles", "Woodstock", "USD")
	gone := w.customer(t, "Redtail Outfitters", "Woodstock", "USD")
	w.customer(t, "Kestrel Law", "Burlington", "CAD")
	if err := w.db.Model(&gone).Update("archived_at", now).Error; err != nil {
		t.Fatal(err)
	}
	ch, err := w.svc.Choices(t.Context())
	if err != nil {
		t.Fatal(err)
	}
	var customers, team []string
	for _, c := range ch.Customers {
		customers = append(customers, c.Name)
	}
	for _, p := range ch.Preparers {
		team = append(team, p.Name)
	}
	got := fmt.Sprintf("%s +%d days, next %s, in %s, tax by %s (rates %t), from %s; for %v; by %v", ch.Today, ch.Days,
		ch.Next, ch.Currency, ch.TaxBy, ch.ShowRates, ch.Business.BusinessName, customers, team)
	want := "2026-12-08 +30 days, next QUO-2026-0001, in USD, tax by location (rates true), from Fjord Works; " +
		"for [Kestrel Law Northwind Cycles]; by [Lee Park Sam Ortiz]"
	if got != want {
		t.Errorf("Choices =\n%s\nwant\n%s", got, want)
	}
}

// A quote is drawn as its PDF as it stands, named as Settings names
// documents; a number that names no quote is not found.
func TestDrawingAQuote(t *testing.T) {
	w := newWorld(t)
	c := w.customer(t, "Northwind Cycles", "Woodstock", "USD")
	o := w.create(t, w.as("sam"), store(c))
	f, err := w.svc.PDF(t.Context(), o.Quote.Number)
	if err != nil {
		t.Fatal(err)
	}
	if f.Name != "QUO-2026-0001 Northwind Cycles.pdf" || f.Pages != 1 || !bytes.HasPrefix(f.Data, []byte("%PDF-")) {
		t.Errorf("PDF = %q, %d pages", f.Name, f.Pages)
	}
	if _, err := w.svc.PDF(t.Context(), "QUO-2026-0099"); err == nil {
		t.Error("a quote there is not was drawn")
	} else if e, ok := apierr.As(err); !ok || e.Status != http.StatusNotFound {
		t.Errorf("PDF of a quote there is not = %v, want it not found", err)
	}
}
