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

package imports

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"slices"
	"strings"
	"testing"
	"time"

	"gorm.io/gorm"

	"github.com/billcycle/billcycle/models"
	"github.com/billcycle/billcycle/services/imports/importfile"
	"github.com/billcycle/billcycle/services/links"
	mailer "github.com/billcycle/billcycle/services/mail"
	"github.com/billcycle/billcycle/services/quotes"
	"github.com/billcycle/billcycle/services/secrets"
	"github.com/billcycle/billcycle/testsupport"
)

// quoteOf is the file's quote with id.
func quoteOf(t *testing.T, f *importfile.File, id string) *importfile.Quote {
	t.Helper()
	for i := range f.Quotes {
		if f.Quotes[i].ID == id {
			return &f.Quotes[i]
		}
	}
	t.Fatalf("no quote %s", id)
	return nil
}

// quotesOf are the quotes tx holds, by their numbers.
func quotesOf(t *testing.T, tx *gorm.DB) map[string]models.Quote {
	t.Helper()
	var qs []models.Quote
	if err := tx.Order("id").Find(&qs).Error; err != nil {
		t.Fatal(err)
	}
	out := map[string]models.Quote{}
	for _, q := range qs {
		out[q.Number] = q
	}
	return out
}

func TestWriteTheSamplesQuotes(t *testing.T) {
	l := newLab(t)
	l.workOut(t, Sample(), Choices{}, func(tx *gorm.DB, _ *work) {
		qs := quotesOf(t, tx)
		if len(qs) != 5 {
			t.Fatalf("%d quotes", len(qs))
		}
		var alex models.Staff
		tx.Where("username = ?", "alex").Take(&alex)
		// Each as the file has it, sent once unless it is a draft, and a
		// sent one that names no addresses sent where a new quote to its
		// customer goes.
		for _, tc := range []struct {
			number, status string
			version        int
			sendTo         []string
			subtotal, tax  int64
			total, monthly int64
			once, monthly2 string
		}{
			{"QUO-2026-0004", models.QuoteApproved, 1, []string{"ap@copperline.example"}, 54000, 0, 54000, 117000,
				models.QuoteOnceSubscription, models.QuoteMonthlyOwn},
			{"QUO-2026-0005", models.QuoteApproved, 1, []string{"frontdesk@juniperridge.example"}, 45000, 0, 45000, 0,
				models.QuoteOnceInvoice, models.QuoteMonthlyOwn},
			{"QUO-2026-0006", models.QuoteDeclined, 1, []string{"friends@mapletonlibrary.example"}, 201500, 0,
				201500, 2500, models.QuoteOnceInvoice, models.QuoteMonthlyOwn},
			{"QUO-2026-0007", models.QuotePending, 1,
				[]string{"office@harborpine.example", "lena.fields@harborpine.example"}, 124000, 6820, 130820, 0,
				models.QuoteOnceInvoice, models.QuoteMonthlyOwn},
			{"QUO-2026-0008", models.QuoteDraft, 0, []string{}, 100000, 0, 100000, 19500, models.QuoteOnceInvoice,
				models.QuoteMonthlyOwn},
		} {
			q := qs[tc.number]
			if q.Status != tc.status || q.Version != tc.version || !slices.Equal(q.SendTo, tc.sendTo) ||
				q.Subtotal != tc.subtotal || q.TaxTotal != tc.tax || q.Total != tc.total ||
				q.MonthlyTotal != tc.monthly || q.OneTimeAs != tc.once || q.MonthlyAs != tc.monthly2 ||
				q.PreparedByID != alex.ID || q.CreatedBy != "Alex Rivera" || q.Deposit != 0 ||
				(q.SubscriptionID != nil) != (tc.number == "QUO-2026-0004") {
				t.Errorf("%s: %+v", tc.number, q)
			}
		}
		// The approved quote that started Copperline's managed IT names
		// the subscription it started, as approving it does.
		var started models.Subscription
		tx.Where("name = ?", "Managed IT, per seat").Take(&started)
		if id := qs["QUO-2026-0004"].SubscriptionID; id == nil || *id != started.ID || started.QuoteID == nil ||
			*started.QuoteID != qs["QUO-2026-0004"].ID {
			t.Errorf("QUO-2026-0004 started %v, which names %v", id, started.QuoteID)
		}
		draft := qs["QUO-2026-0008"]
		if draft.SentAt != nil || draft.SentBy != "" || draft.ViewedAt != nil {
			t.Errorf("the draft: %+v", draft)
		}
		harbor := qs["QUO-2026-0007"]
		if harbor.SentAt == nil || !harbor.SentAt.Equal(time.Date(2026, 12, 2, 15, 30, 0, 0, time.UTC)) ||
			harbor.SentBy != "Alex Rivera" || harbor.ViewedAt == nil || harbor.Title != "Workstation refresh, front desk" ||
			harbor.IssuedOn != "2026-12-02" || harbor.ValidUntil != "2027-01-01" {
			t.Errorf("QUO-2026-0007: %+v", harbor)
		}
		var taxed []models.QuoteTax
		tx.Where("quote_id = ?", harbor.ID).Find(&taxed)
		if len(taxed) != 1 || taxed[0].Name != "Maine sales tax" || taxed[0].Rate != 5500 || taxed[0].Base != 124000 ||
			taxed[0].Amount != 6820 {
			t.Errorf("QUO-2026-0007's taxes: %+v", taxed)
		}
		var lines []models.QuoteLine
		tx.Where("quote_id = ?", qs["QUO-2026-0006"].ID).Order("line_no").Find(&lines)
		if len(lines) != 4 || lines[0].ProductID == nil || lines[1].ProductID != nil || lines[1].Quantity != 4000 ||
			lines[1].UnitPrice != 21000 || lines[3].Monthly != true || lines[2].Monthly || lines[3].Amount != 2500 {
			t.Errorf("QUO-2026-0006's lines: %+v", lines)
		}
		var firewall models.Product
		tx.Where("sku = ?", "FW-60").Take(&firewall)
		if *lines[0].ProductID != firewall.ID {
			t.Errorf("the line names product %d, not %d", *lines[0].ProductID, firewall.ID)
		}

		// Each answer as it was given: online, with what the customer
		// typed and agreed to, or to staff, with who recorded it.
		var answers []models.QuoteDecision
		tx.Order("quote_id").Find(&answers)
		byQuote := map[uint64]models.QuoteDecision{}
		for _, d := range answers {
			byQuote[d.QuoteID] = d
		}
		if len(answers) != 3 {
			t.Fatalf("%d answers", len(answers))
		}
		portal := byQuote[qs["QUO-2026-0004"].ID]
		if portal.Answer != models.QuoteApproved || portal.Version != 1 || portal.Through != models.QuoteThroughPortal ||
			portal.ByName != "Marcus Bell" || portal.TypedName != "Marcus Bell" || portal.GivenOn != "2026-12-02" ||
			!portal.DecidedAt.Equal(time.Date(2026, 12, 2, 15, 48, 0, 0, time.UTC)) || portal.RecordedBy != "" ||
			portal.RecordedByID != nil || portal.IPAddress != "198.51.100.7" ||
			!strings.HasPrefix(portal.Terms, "By approving") || portal.GivenAs != "" {
			t.Errorf("QUO-2026-0004's answer: %+v", portal)
		}
		link := byQuote[qs["QUO-2026-0005"].ID]
		if link.Through != models.QuoteThroughLink || link.ByName != "Dr. Elena Park" || link.TypedName != "Elena Park" {
			t.Errorf("QUO-2026-0005's answer: %+v", link)
		}
		staff := byQuote[qs["QUO-2026-0006"].ID]
		if staff.Answer != models.QuoteDeclined || staff.Through != models.QuoteThroughStaff ||
			staff.GivenAs != models.QuoteGivenPhone || staff.RecordedBy != "Alex Rivera" || staff.RecordedByID == nil ||
			*staff.RecordedByID != alex.ID || staff.Reason != "The board moved it to next year's budget." ||
			staff.TypedName != "" || staff.Terms != "" {
			t.Errorf("QUO-2026-0006's answer: %+v", staff)
		}
	})
}

// A quote recorded by someone not on Team is recorded by the importing
// Admin, as every record that names them is, and one with nothing billed
// every month is kept as the editor keeps it: nothing to add to, or to
// bill once with.
func TestQuotesAsTheEditorKeepsThem(t *testing.T) {
	l := newLab(t)
	f := sample(t)
	quoteOf(t, f, "q-mapleton-wifi").Decision.RecordedBy = "sortiz"
	juniper := quoteOf(t, f, "q-juniper-cabling")
	juniper.OneTimeAs, juniper.MonthlyAs = models.QuoteOnceSubscription, models.QuoteMonthlyAdd
	l.workOut(t, fileOf(t, f), Choices{}, func(tx *gorm.DB, _ *work) {
		qs := quotesOf(t, tx)
		if q := qs["QUO-2026-0005"]; q.OneTimeAs != models.QuoteOnceInvoice || q.MonthlyAs != models.QuoteMonthlyOwn {
			t.Errorf("QUO-2026-0005 bills once as %s, monthly as %s", q.OneTimeAs, q.MonthlyAs)
		}
		var d models.QuoteDecision
		tx.Where("quote_id = ?", qs["QUO-2026-0006"].ID).Take(&d)
		if d.RecordedBy != "Alex Rivera" || d.RecordedByID == nil || *d.RecordedByID != *l.alex.ID {
			t.Errorf("recorded by %q (%v)", d.RecordedBy, d.RecordedByID)
		}
	})
}

func TestQuotesThatStopTheImport(t *testing.T) {
	for _, tc := range []struct {
		name   string
		change func(f *importfile.File)
		says   string
	}{
		{"a number another quote has", func(f *importfile.File) {
			f.Quotes[1].Number = strings.ToLower(f.Quotes[0].Number)
		}, "quotes.jsonl, line 2, q-juniper-cabling: its number is that of q-copperline-it, on line 1"},
		{"too many addresses", func(f *importfile.File) {
			for i := range 20 {
				f.Quotes[0].SendTo = append(f.Quotes[0].SendTo, strings.Repeat("b", i+1)+"@copperline.example")
			}
		}, "send_to has 21 addresses, and quotes go to 20 at most."},
		{"another currency than its customer's", func(f *importfile.File) { f.Quotes[0].Currency = "CAD" },
			"currency is CAD, and Copperline Logistics is billed in USD."},
		{"valid before it is dated", func(f *importfile.File) { f.Quotes[0].ValidUntil = "2026-11-15" },
			"valid_until is before issued_on: a quote is valid until the day it is dated, or later."},
		{"a draft sent", func(f *importfile.File) {
			quoteOf(t, f, "q-bluebird-second").SentAt = "2026-12-03T17:00:00-05:00"
		}, "sent_at is given, and a draft was never sent."},
		{"a draft viewed", func(f *importfile.File) {
			quoteOf(t, f, "q-bluebird-second").ViewedAt = "2026-12-03T17:00:00-05:00"
		}, "viewed_at is given, and a draft was never sent."},
		{"sent_at missing", func(f *importfile.File) { quoteOf(t, f, "q-harbor-refresh").SentAt = "" },
			"sent_at is missing: every quote but a draft was sent."},
		{"an approved quote with no answer", func(f *importfile.File) { f.Quotes[0].Decision = nil },
			"decision is missing: an approved quote says who answered it, and how."},
		{"a pending quote answered", func(f *importfile.File) {
			quoteOf(t, f, "q-harbor-refresh").Decision = f.Quotes[0].Decision
		}, "decision is given, and only an approved or declined quote has one."},
		{"an answer to staff, not saying how", func(f *importfile.File) {
			quoteOf(t, f, "q-mapleton-wifi").Decision.GivenAs = ""
		}, "decision.given_as is missing: an answer given to staff says how it was given."},
		{"an answer online, saying how", func(f *importfile.File) {
			quoteOf(t, f, "q-juniper-cabling").Decision.GivenAs = models.QuoteGivenEmail
		}, "decision.given_as is given, and only an answer given to staff has one."},
		{"an answer online, recorded", func(f *importfile.File) { f.Quotes[0].Decision.RecordedBy = "alex" },
			"decision.recorded_by is given, and only an answer given to staff was recorded by someone."},
		{"a reason to approve", func(f *importfile.File) { f.Quotes[0].Decision.Reason = "Why not" },
			"decision.reason is given, and only a declined quote has one."},
		{"answered before it was offered", func(f *importfile.File) { f.Quotes[0].Decision.GivenOn = "2026-11-01" },
			"decision.given_on is before issued_on: a quote is answered once it is offered."},
		{"too many lines", func(f *importfile.File) {
			for range 200 {
				f.Quotes[0].Lines = append(f.Quotes[0].Lines, f.Quotes[0].Lines[0])
			}
		}, "it has 202 lines, and a quote has 200 at most."},
		{"an item for nothing", func(f *importfile.File) { f.Quotes[0].Lines[0].Description = "" },
			"lines[1].description is missing: every item says what it is for."},
		{"lines that do not add up", func(f *importfile.File) {
			quoteOf(t, f, "q-juniper-cabling").Lines[0].Amount = "449.99"
		}, "quotes.jsonl, line 2, q-juniper-cabling: its lines come to 449.99, not its subtotal of 450.00."},
		{"taxes that do not add up", func(f *importfile.File) { quoteOf(t, f, "q-harbor-refresh").Tax = "68.00" },
			"its taxes come to 68.20, not its tax of 68.00."},
		{"a total that does not add up", func(f *importfile.File) {
			quoteOf(t, f, "q-harbor-refresh").Total = "1308.00"
		}, "its subtotal and tax come to 1308.20, not its total of 1308.00."},
		{"monthly lines that do not add up", func(f *importfile.File) { f.Quotes[0].MonthlyTotal = "1100.00" },
			"its lines billed every month come to 1170.00, not its monthly_total of 1100.00."},
		{"a monthly total below 0", func(f *importfile.File) {
			f.Quotes[0].Lines[1] = importfile.QuoteLine{Line: importfile.Line{
				Kind: models.LineDiscount, DiscountAmount: "10.00", Amount: "-10.00",
			}, Monthly: true}
			f.Quotes[0].MonthlyTotal = "-10.00"
		}, "monthly_total is below 0."},
		{"an amount with too many places", func(f *importfile.File) { f.Quotes[0].MonthlyTotal = "1170.001" },
			"monthly_total has more places than USD has."},
	} {
		t.Run(tc.name, func(t *testing.T) {
			l := newLab(t)
			f := sample(t)
			tc.change(f)
			w := l.workOut(t, fileOf(t, f), Choices{}, func(*gorm.DB, *work) { t.Error("written") })
			if got := said(w); !strings.Contains(got, tc.says) {
				t.Errorf("problems:\n%s\nwant %q", got, tc.says)
			}
		})
	}
}

// An item on a quote whose amount is not its quantity times its price is
// kept as written, as an invoice's is, and the dry run says so.
func TestAQuotesItemAmountWorthKnowing(t *testing.T) {
	l := newLab(t)
	f := sample(t)
	q := quoteOf(t, f, "q-juniper-cabling")
	q.Lines[0].Quantity = "2"
	w := l.workOut(t, fileOf(t, f), Choices{}, nil)
	x := warning(w, WarnItemAmounts)
	if x == nil || len(x.Examples) == 0 || x.Examples[0]["number"] != "QUO-2026-0005" {
		t.Fatalf("warning %+v", x)
	}
}

func TestWritingQuotesFails(t *testing.T) {
	for _, tc := range []struct {
		name  string
		fault testsupport.Fault
	}{
		{"a quote", testsupport.Fault{Op: testsupport.Create, Table: "quotes"}},
		{"where a quote went", testsupport.Fault{Op: testsupport.Query, Table: "customer_people"}},
		// After the read of the fields set by hand, which the file's are
		// written after.
		{"what a sent quote says", testsupport.Fault{Op: testsupport.Query, Table: "custom_fields", After: 1}},
		{"freezing it", testsupport.Fault{Op: testsupport.Update, Table: "quotes"}},
		{"the lines", testsupport.Fault{Op: testsupport.Create, Table: "quote_lines"}},
		{"the taxes", testsupport.Fault{Op: testsupport.Create, Table: "quote_taxes"}},
		{"the answers", testsupport.Fault{Op: testsupport.Create, Table: "quote_decisions"}},
		{"reading the lines back", testsupport.Fault{Op: testsupport.Query, Table: "quote_lines"}},
		{"reading the taxes back", testsupport.Fault{Op: testsupport.Query, Table: "quote_taxes"}},
		{"reading the answers back", testsupport.Fault{Op: testsupport.Query, Table: "quote_decisions"}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			l := newLab(t)
			testsupport.Fail(t, l.db, tc.fault)
			if _, err := l.tryWorkOut(Sample(), Choices{}, nil); !errors.Is(err, testsupport.ErrInjected) {
				t.Errorf("err = %v, want the injected failure", err)
			}
		})
	}
}

// queued is an outbox that keeps what it is given to send.
type queued []mailer.Message

func (q *queued) Queue(_ context.Context, _ *gorm.DB, m mailer.Message) error {
	*q = append(*q, m)
	return nil
}

// A quote waiting on its customer whose reminder's day came on the day of
// the import or before is taken as reminded at the import, which the dry
// run counts, and the morning's pass after it reminds of none of them; one
// whose day is the morning after is reminded of then, and the sample's own
// on its day.
func TestQuoteRemindersAfterAnImport(t *testing.T) {
	l := newLab(t)
	f := sample(t)
	harbor := quoteOf(t, f, "q-harbor-refresh")
	total := int64(431320)
	for i, tc := range []struct{ until, sent string }{
		// Its reminder's day was Dec 5, before the import.
		{"2026-12-12", ""},
		// Dec 8, the import's own day.
		{"2026-12-15", ""},
		// Dec 9, the morning after.
		{"2026-12-16", ""},
		// Sent in its last week, so never reminded of.
		{"2026-12-13", "2026-12-07T10:00:00-05:00"},
		// Run out already.
		{"2026-12-07", ""},
	} {
		q := *harbor
		q.ID, q.Number, q.ValidUntil = fmt.Sprintf("q-harbor-%d", i+1), fmt.Sprintf("QUO-2026-%04d", 101+i), tc.until
		q.EarlierLinks = nil
		if tc.sent != "" {
			q.SentAt, q.ViewedAt = tc.sent, ""
		}
		f.Quotes = append(f.Quotes, q)
		total += 130820
	}
	f.Manifest.Totals.Quotes["USD"] = importfile.QuoteTotals{Total: importfile.MoneyOf(total, "USD")}
	data := fileOf(t, f)

	w := l.workOut(t, data, Choices{}, nil)
	if x := warning(w, WarnQuoteReminders); x == nil || x.Count != 2 {
		t.Errorf("reminders: %+v", x)
	}
	l.importedFrom(t, data)
	reminded := func() []string {
		var numbers []string
		if err := l.db.Model(&models.Quote{}).Where("reminded_at IS NOT NULL").Order("number").
			Pluck("number", &numbers).Error; err != nil {
			t.Fatal(err)
		}
		return numbers
	}
	if got := reminded(); !slices.Equal(got, []string{"QUO-2026-0101", "QUO-2026-0102"}) {
		t.Errorf("taken as reminded: %v", got)
	}

	keys, err := secrets.New(bytes.Repeat([]byte("k"), secrets.MinKeySize))
	if err != nil {
		t.Fatal(err)
	}
	for _, tc := range []struct {
		name   string
		at     time.Time
		number string
	}{
		{"the morning after", time.Date(2026, 12, 9, 12, 0, 0, 0, time.UTC), "QUO-2026-0103"},
		{"the sample's own day", time.Date(2026, 12, 25, 12, 0, 0, 0, time.UTC), "QUO-2026-0007"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			clock := func() time.Time { return tc.at }
			var sent queued
			qs := quotes.New(l.db, l.rules, quotes.Needs{
				Links: links.New(l.db, keys, "https://billing.northwind.example", clock, nil), Outbox: &sent,
			}, quotes.Options{Now: clock}, testsupport.Logger())
			n, err := qs.RemindDue(context.Background())
			if err != nil || n != 1 || len(sent) == 0 || sent[0].Template != mailer.TemplateQuoteReminder {
				t.Fatalf("reminded of %d (%v): %+v", n, err, sent)
			}
			var q models.Quote
			if err := l.db.Where("number = ?", tc.number).Take(&q).Error; err != nil {
				t.Fatal(err)
			}
			if sent[0].Document == nil || sent[0].Document.ID != q.ID || q.RemindedAt == nil ||
				!q.RemindedAt.Equal(tc.at) {
				t.Errorf("reminded of %+v, not %s (%+v)", sent[0].Document, tc.number, q.RemindedAt)
			}
		})
	}
}
