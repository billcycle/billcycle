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

package documents

import (
	"bytes"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/billcycle/billcycle/models"
)

// quote is the drawing's quote to Harbor & Pine Dental: three lines billed
// once, the firewall taxed at Maine's rate, and six more seats of Managed IT
// every month, typed second, with a note.
func quote() Quote {
	return Quote{
		Business: models.SentBusiness{
			Name: "Fjord Works", Address: "200 Main Street, Suite 4\nSpringfield, VT 05156",
			Email: "billing@fjord.example", Phone: "(802) 555-0142", DateFormat: "month_day_year",
		},
		Customer: models.SentCustomer{
			Name: "Harbor & Pine Dental", Contact: "Dana Whitlock", City: "Portland", Region: "ME",
			Email: "office@harborpine.example",
		},
		Language: "en",
		Quote: models.Quote{
			Number: "QUO-2026-0090", Status: models.QuoteDraft, Title: "Second office: network, phones and website",
			IssuedOn: "2026-11-30", ValidUntil: "2026-12-30", Currency: "USD", Note: "Prices hold until the opening.",
			Subtotal: 909000, TaxTotal: 4895, Total: 913895, MonthlyTotal: 39000,
			CreatedAt: time.Date(2026, 11, 30, 15, 0, 0, 0, time.UTC),
		},
		Lines: []models.QuoteLine{
			{LineNo: 1, Kind: models.LineItem, Description: "Network and phone setup, second office",
				Details: "Cabling, switches, wireless and six desk phones", Quantity: 1000, UnitPrice: 680000,
				Amount: 680000},
			{LineNo: 2, Kind: models.LineItem, Description: "Managed IT, per seat",
				Details: "Six more seats, added to your Managed IT from the opening", Quantity: 6000, UnitPrice: 6500,
				Amount: 39000, Monthly: true},
			{LineNo: 3, Kind: models.LineItem, Description: "Firewall appliance", Quantity: 1000, UnitPrice: 89000,
				Taxable: true, Amount: 89000},
			{LineNo: 4, Kind: models.LineItem, Description: "Website: second location page and booking",
				Quantity: 1000, UnitPrice: 140000, Amount: 140000},
		},
		Taxes: []models.QuoteTax{
			{LineNo: 1, Kind: "state", Region: "ME", Rate: 5500, Base: 89000, Amount: 4895},
			{LineNo: 2, Kind: "local", Region: "ME", Town: "Portland", Rate: 0, Base: 0, Amount: 0},
		},
		ShowRates: true,
	}
}

// quotePages is q laid out on its pages, as Quote draws them.
func quotePages(t *testing.T, q Quote, opt Options) []page {
	t.Helper()
	sh, pp := service(t).quoteLayout(q, opt)
	return sh.paginate(pp)
}

func TestQuote(t *testing.T) {
	f, err := service(t).Quote(quote(), stamped)
	if err != nil {
		t.Fatal(err)
	}
	if f.Name != "QUO-2026-0090 Harbor & Pine Dental.pdf" || f.Pages != 1 || !bytes.HasPrefix(f.Data, []byte("%PDF-")) ||
		!bytes.Contains(f.Data, []byte("/Title <"+pdfString("Quote QUO-2026-0090")+">")) {
		t.Errorf("the quote is %q, %d pages", f.Name, f.Pages)
	}
	pages := quotePages(t, quote(), stamped)
	got := saidOn(pages)
	for _, want := range [][]string{
		{"Quote", "Quote", "QUO-2026-0090", "Date", "Nov 30, 2026", "Valid until", "Dec 30, 2026"},
		{"Prepared for", "Harbor & Pine Dental", "Dana Whitlock", "Portland, ME", "office@harborpine.example"},
		{"For", "Second office: network, phones and website"},
		{"Description", "Qty", "Rate", "Tax", "Amount"},
		{"One-time", "Network and phone setup, second office", "Cabling, switches, wireless and six desk phones",
			"1", "$6,800.00", "—", "$6,800.00", "Firewall appliance", "1", "$890.00", "5.5%", "$890.00"},
		{"Website: second location page and booking", "1", "$1,400.00", "—", "$1,400.00", "Every month",
			"Managed IT, per seat", "Six more seats, added to your Managed IT from the opening", "6", "$65.00/mo",
			"—", "$390.00/mo"},
		{"Subtotal", "$9,090.00", "Maine sales tax 5.5% on $890.00", "$48.95", "One-time total", "$9,138.95",
			"Then every month", "$390.00", "Prices hold until the opening."},
		{"Questions", "billing@fjord.example · (802) 555-0142", "Fjord Works · Quote QUO-2026-0090 · Page 1 of 1"},
	} {
		if !follows(got, want...) {
			t.Errorf("the quote does not say %q in\n%q", want, got)
		}
	}
	// A draft is stamped nothing, though Settings stamps documents.
	if s := pages[0].stamps; len(s) != 0 {
		t.Errorf("the draft is stamped %+v", s)
	}
}

// A quote of one kind of line has no heads over them: one billed only once
// says nothing of a month, and one billed only every month still says what
// it comes to once, which is nothing. A discount shows its percent, or
// nothing as its rate when it is an amount; with the rates not printed,
// there is no Tax column; and a customer who pays no tax pays none on a
// taxable line.
func TestQuoteOfOneKind(t *testing.T) {
	once := quote()
	once.Lines = slices.Delete(once.Lines, 1, 2)
	once.Lines = append(once.Lines,
		models.QuoteLine{Kind: models.LineDiscount, Description: "Opening discount", DiscountPercent: 10000,
			Amount: -90900},
		models.QuoteLine{Kind: models.LineDiscount, Description: "Loyalty", DiscountAmount: 5000, Amount: -5000})
	once.Quote.MonthlyTotal, once.ShowRates = 0, false
	got := saidOn(quotePages(t, once, stamped))
	said := strings.Join(got, " | ")
	for _, gone := range []string{"One-time |", "Every month", "Then every month", "Tax |"} {
		if strings.Contains(said, gone) {
			t.Errorf("the quote billed once says %q: %s", gone, said)
		}
	}
	for _, want := range [][]string{
		{"Opening discount", "10%", "\u2212$909.00"},
		{"Loyalty", "\u2212$50.00"},
	} {
		if !follows(got, want...) {
			t.Errorf("the quote does not say %q in\n%q", want, got)
		}
	}

	monthly := quote()
	monthly.Lines, monthly.Taxes = monthly.Lines[1:2], nil
	monthly.Lines[0].Taxable = true
	monthly.Quote.Subtotal, monthly.Quote.TaxTotal, monthly.Quote.Total = 0, 0, 0
	got = saidOn(quotePages(t, monthly, stamped))
	if strings.Contains(strings.Join(got, " | "), "One-time |") {
		t.Errorf("the quote billed only every month has a head for what is billed once: %q", got)
	}
	for _, want := range [][]string{
		{"Every month", "Managed IT, per seat", "Six more seats, added to your Managed IT from the opening", "6",
			"$65.00/mo", "—", "$390.00/mo"},
		{"Subtotal", "$0.00", "One-time total", "$0.00", "Then every month", "$390.00"},
	} {
		if !follows(got, want...) {
			t.Errorf("the quote does not say %q in\n%q", want, got)
		}
	}
}

// A quote asking for a deposit says so under its totals, as a share of the
// one-time total; one that invoices all of it on approval says nothing of a
// deposit, whatever it kept of one.
func TestQuoteWithADeposit(t *testing.T) {
	tests := []struct {
		name string
		as   string
		want bool
	}{
		{"the deposit invoice", models.QuoteOnceDeposit, true},
		{"all of it at once", models.QuoteOnceInvoice, false},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			q := quote()
			q.Quote.OneTimeAs, q.Quote.DepositPercent, q.Quote.Deposit = tt.as, 25, 228474
			got := saidOn(quotePages(t, q, stamped))
			if said := follows(got, "One-time total", "$9,138.95", "Then every month", "$390.00",
				"Deposit on approval, 25%", "$2,284.74"); said != tt.want {
				t.Errorf("the deposit is said %v, want %v, in\n%q", said, tt.want, got)
			}
		})
	}
}

// A quote whose PDF cannot be written says which.
func TestQuoteThatCannotBeDrawn(t *testing.T) {
	sh, pp := service(t).quoteLayout(quote(), stamped)
	tiny := frameMark{w: 4, h: 4, radius: 6, ink: inkBorder}
	if _, err := sh.file([]page{{frames: []frameMark{tiny}}}, pp); err == nil ||
		!strings.Contains(err.Error(), "draw quote QUO-2026-0090") {
		t.Errorf("file = %v", err)
	}
}

// A quote in a language there is no catalog for is drawn in English, and on
// Letter when the paper named is none known.
func TestQuoteFallsBack(t *testing.T) {
	q := quote()
	q.Language = "tlh"
	sh, pp := service(t).quoteLayout(q, Options{Paper: "scroll"})
	if sh.lang != fallback || pp != papers[PaperLetter] {
		t.Errorf("drawn in %q on %+v", sh.lang, pp)
	}
	q.Quote.Title, q.Quote.Note, q.Business.Email, q.Business.Phone = "", " ", "", ""
	got := saidOn(quotePages(t, q, Options{}))
	if !follows(got, "Prepared for", "Harbor & Pine Dental") || slices.Contains(got, "For") ||
		slices.Contains(got, "Questions") {
		t.Errorf("the quote says %q", got)
	}
}

// A quote sent is stamped with where it stands, when Settings stamps
// documents; one that ran out says so in its notes, with where to ask for a
// new one when the business has an address.
func TestQuoteStamped(t *testing.T) {
	declined := &models.QuoteDecision{Answer: models.QuoteDeclined, GivenOn: "2026-12-04"}
	tests := []struct {
		name     string
		standing string
		email    string
		edit     func(*Quote)
		opt      Options
		stamps   int
		want     []string
	}{
		{"waiting", models.QuotePending, "billing@fjord.example", func(q *Quote) { q.Site = "billing.fjord.example" },
			stamped, 1, []string{"Approving", "Approve or decline online with the link in your email,",
				"or in your account at billing.fjord.example. Approving", "starts the work."}},
		{"unstamped", models.QuotePending, "billing@fjord.example", nil, Options{}, 0, nil},
		{"waiting, its link only to read", models.QuotePending, "billing@fjord.example", func(q *Quote) {
			q.Site, q.LinkReads = "billing.fjord.example", true
		}, stamped, 1, []string{"Approving", "Approve or decline online in your account at",
			"billing.fjord.example. Approving starts the work."}},
		{"waiting, answered nowhere online", models.QuotePending, "billing@fjord.example", func(q *Quote) {
			q.LinkReads = true
		}, stamped, 1, []string{"Approving", "To approve or decline, write to billing@fjord.example.",
			"Approving starts the work."}},
		{"waiting, answered nowhere, with nowhere to write", models.QuotePending, "", func(q *Quote) {
			q.LinkReads = true
		}, stamped, 1, []string{"Approving", "Approving starts the work."}},
		{"waiting for a deposit", models.QuotePending, "", func(q *Quote) {
			q.Quote.OneTimeAs, q.Quote.Deposit = models.QuoteOnceDeposit, 228474
		}, stamped, 1, []string{"Approving", "Approve or decline online with the link in your email.",
			"Approving starts the work and sends the deposit", "invoice."}},
		{"waiting to be invoiced", models.QuotePending, "", func(q *Quote) {
			q.Quote.OneTimeAs = models.QuoteOnceInvoice
		}, stamped, 1, []string{"Approving", "Approve or decline online with the link in your email.",
			"Approving starts the work and sends the invoice."}},
		{"run out", models.QuoteExpired, "billing@fjord.example", nil, stamped, 1,
			[]string{"Expired", "On December 30, 2026. Ask at billing@fjord.example", "for a new quote."}},
		{"run out, with nowhere to ask", models.QuoteExpired, "", nil, stamped, 1,
			[]string{"Expired", "On December 30, 2026."}},
		{"declined", models.QuoteDeclined, "billing@fjord.example", func(q *Quote) { q.Decision = declined }, stamped,
			1, []string{"Declined", "On December 4, 2026. Ask at billing@fjord.example", "for a new quote."}},
		{"declined before answers were kept", models.QuoteDeclined, "", nil, stamped, 1, nil},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			q := quote()
			q.Quote.Status, q.Standing, q.Business.Email = models.QuotePending, tt.standing, tt.email
			if tt.edit != nil {
				tt.edit(&q)
			}
			pages := quotePages(t, q, tt.opt)
			if n := len(pages[0].stamps); n != tt.stamps {
				t.Errorf("%d stamps, want %d", n, tt.stamps)
			}
			// Waiting and declined are the brand kit's stamps, as on screen;
			// one that ran out is its word in the frame.
			if art, _ := stampFiles.ReadFile("stamps/" + tt.standing + ".png"); tt.stamps == 1 && !bytes.Equal(pages[0].stamps[0].art, art) {
				t.Errorf("stamped with %d bytes of art, want %d", len(pages[0].stamps[0].art), len(art))
			}
			got := saidOn(pages)
			if tt.want != nil && !follows(got, tt.want...) {
				t.Errorf("the quote does not say %q in\n%q", tt.want, got)
			}
			if tt.want == nil && (slices.Contains(got, "Expired") || slices.Contains(got, "Declined")) {
				t.Errorf("the quote says it ran out or was declined: %q", got)
			}
		})
	}
}

func TestQuoteApproved(t *testing.T) {
	iPhone := "Mozilla/5.0 (iPhone; CPU iPhone OS 18_1 like Mac OS X) AppleWebKit/605.1.15 (KHTML, like Gecko) " +
		"Version/18.1 Mobile/15E148 Safari/604.1"
	numbered := func(n string) *string { return &n }
	online := func(through, ua, ip string) *models.QuoteDecision {
		return &models.QuoteDecision{
			Answer: models.QuoteApproved, Through: through, ByName: "Dana Whitlock", GivenOn: "2026-12-06",
			DecidedAt: time.Date(2026, 12, 6, 10, 14, 0, 0, time.UTC), TypedName: "Dana Whitlock",
			Terms:     "Approving this quote accepts the work.\nWhat approving starts is listed with it.",
			IPAddress: ip, UserAgent: ua,
		}
	}
	tests := []struct {
		name string
		edit func(*Quote)
		want [][]string
		not  []string
	}{
		{"from the link", func(q *Quote) {
			q.Quote.OneTimeAs, q.Quote.DepositPercent = models.QuoteOnceDeposit, 25
			q.Decision = online(models.QuoteThroughLink, iPhone, "203.0.113.48")
			q.Started = &QuoteStarted{Subscription: "Managed IT & website care", Invoices: []models.Invoice{
				{Number: numbered("INV-2026-0150"), Total: 228474, QuotePart: models.QuotePartDeposit},
			}}
		}, [][]string{
			{"Approved", "Dana Whitlock of Harbor & Pine Dental approved it",
				"from the emailed link on December 6, 2026 at 10:14", "AM, by typing their name and agreeing to Fjord",
				"Works's terms.", "What it started", "$390.00 a month added to the Managed IT & website",
				"care subscription. Deposit invoice INV-2026-0150, for", "$2,284.74, 25% of the one-time total. The rest,",
				"$6,854.21, invoiced when the work is done.", "Signed",
				"“Dana Whitlock”, typed in Safari on an iPhone, from IP", "address 203.0.113.48.", "Questions"},
			{"Terms agreed to", "Approving this quote accepts the work.", "What approving starts is listed with it.",
				"Fjord Works · Quote QUO-2026-0090 · Page 2 of 2"},
		}, nil},
		{"in the portal", func(q *Quote) {
			q.Quote.OneTimeAs = models.QuoteOnceInvoice
			q.Decision = online(models.QuoteThroughPortal, "", "203.0.113.48")
			q.Started = &QuoteStarted{Subscription: "Managed IT", Made: true, From: "2027-01-01",
				Invoices: []models.Invoice{{Number: numbered("INV-2026-0151"), Total: 913895,
					QuotePart: models.QuotePartOneTime}}}
		}, [][]string{{"Approved", "Dana Whitlock of Harbor & Pine Dental approved it in",
			"the portal on December 6, 2026 at 10:14 AM, by", "typing their name and agreeing to Fjord Works's",
			"terms.", "What it started", "The Managed IT subscription, at $390.00 a month",
			"from January 1, 2027. Invoice INV-2026-0151, for the", "one-time total, $9,138.95.", "Signed",
			"“Dana Whitlock”, typed from IP address 203.0.113.48."}}, nil},
		// What it bills once, billed with the subscription's first invoice,
		// is said with the subscription, and the invoice that bills it with
		// the first month is not said again.
		{"billed with its own subscription", func(q *Quote) {
			q.Quote.OneTimeAs = models.QuoteOnceSubscription
			q.Decision = online(models.QuoteThroughPortal, "", "")
			q.Started = &QuoteStarted{Subscription: "Managed IT", Made: true, From: "2027-01-01",
				Invoices: []models.Invoice{{Number: numbered("INV-2027-0001"), Total: 952895,
					QuotePart: models.QuotePartOneTime}}, MonthlyFrom: "2027-01-01", OnceOn: "2027-01-01"}
		}, [][]string{
			{"Network and phone setup, second office", "Cabling, switches, wireless and six desk phones",
				"Billed with the first invoice, Jan 1"},
			{"Firewall appliance", "Billed with the first invoice, Jan 1"},
			{"Managed IT, per seat", "Six more seats, added to your Managed IT from the opening",
				"Monthly, from Jan 1, 2027"},
			{"What it started", "The Managed IT subscription, at $390.00 a month",
				"from January 1, 2027, with Network and phone setup,", "second office and 2 more ($9,090.00) on the first",
				"invoice.", "Signed"},
		}, []string{"INV-2027-0001"}},
		{"billed with the next invoice", func(q *Quote) {
			q.Quote.OneTimeAs = models.QuoteOnceSubscription
			q.Decision = online(models.QuoteThroughPortal, "", "")
			q.Lines = slices.DeleteFunc(slices.Clone(q.Lines), func(l models.QuoteLine) bool {
				return !l.Monthly && l.Description != q.Lines[0].Description
			})
			q.Quote.Subtotal = 680000
			q.Started = &QuoteStarted{Subscription: "Managed IT & website care", MonthlyFrom: "2027-02-01",
				OnceOn: "2027-02-01"}
		}, [][]string{
			{"Cabling, switches, wireless and six desk phones", "Billed with the next invoice, Feb 1"},
			{"Six more seats, added to your Managed IT from the opening", "Monthly, from Feb 1, 2027"},
			{"What it started", "$390.00 a month added to the Managed IT & website",
				"care subscription, with Network and phone setup,", "second office ($6,800.00) on its next invoice.",
				"Signed"},
		}, nil},
		{"billing nothing once", func(q *Quote) {
			q.Quote.OneTimeAs = models.QuoteOnceSubscription
			q.Decision = online(models.QuoteThroughPortal, "", "")
			q.Lines = slices.DeleteFunc(slices.Clone(q.Lines), func(l models.QuoteLine) bool { return !l.Monthly })
			q.Started = &QuoteStarted{Subscription: "Managed IT", Made: true, From: "2027-01-01"}
		}, [][]string{{"What it started", "The Managed IT subscription, at $390.00 a month",
			"from January 1, 2027.", "Signed"}}, nil},
		{"on a computer that names no browser", func(q *Quote) {
			q.Quote.OneTimeAs = models.QuoteOnceLater
			q.Decision = online(models.QuoteThroughLink, "Mozilla/5.0 (Windows NT 10.0; Win64; x64)", "")
			q.Started = &QuoteStarted{}
		}, [][]string{{"What it started", "The one-time total, $9,138.95, invoiced when the", "work is done.", "Signed",
			"“Dana Whitlock”, typed in a browser on Windows."}}, nil},
		{"in a browser alone", func(q *Quote) {
			q.Decision = online(models.QuoteThroughLink, "Mozilla/5.0 Firefox/133.0", "")
			q.Started = &QuoteStarted{Invoices: []models.Invoice{{Total: 913895, QuotePart: models.QuotePartOneTime}}}
		}, [][]string{{"What it started", "An invoice for the one-time total, $9,138.95.", "Signed",
			"“Dana Whitlock”, typed in Firefox."}}, nil},
		{"named alone", func(q *Quote) {
			q.Quote.OneTimeAs, q.Quote.DepositPercent = models.QuoteOnceDeposit, 100
			q.Decision = online(models.QuoteThroughLink, "", "")
			q.Decision.Terms = ""
			q.Started = &QuoteStarted{Invoices: []models.Invoice{{Total: 913895, QuotePart: models.QuotePartDeposit}}}
		}, [][]string{{"What it started", "A deposit invoice for $9,138.95, 100% of the one-time", "total.", "Signed",
			"“Dana Whitlock”.", "Questions"}}, []string{"The rest,", "Terms agreed to"}},
		// Approved before the business had a name, it is the terms that
		// were agreed to, with no gap where the name would be; and the
		// foot starts with the quote.
		{"from the link, the business unnamed", func(q *Quote) {
			q.Business.Name = ""
			q.Decision = online(models.QuoteThroughLink, "", "")
			q.Started = &QuoteStarted{}
		}, [][]string{
			{"Approved", "Dana Whitlock of Harbor & Pine Dental approved it",
				"from the emailed link on December 6, 2026 at 10:14",
				"AM, by typing their name and agreeing to the terms.", "Signed"},
			{"Quote QUO-2026-0090 · Page 2 of 2"},
		}, nil},
		// The link staff copied was never emailed by BillCycle, so the copy
		// does not say it was.
		{"from the link staff copied", func(q *Quote) {
			q.Decision, q.StaffLink = online(models.QuoteThroughLink, "", ""), true
			q.Started = &QuoteStarted{}
		}, [][]string{{"Approved", "Dana Whitlock of Harbor & Pine Dental approved it",
			"from the quote's link on December 6, 2026 at 10:14",
			"AM, by typing their name and agreeing to Fjord", "Works's terms.", "Signed"}}, []string{"emailed"}},
		{"from the link staff copied, the business unnamed", func(q *Quote) {
			q.Business.Name = ""
			q.Decision, q.StaffLink = online(models.QuoteThroughLink, "", ""), true
			q.Started = &QuoteStarted{}
		}, [][]string{{"Approved", "Dana Whitlock of Harbor & Pine Dental approved it",
			"from the quote's link on December 6, 2026 at 10:14",
			"AM, by typing their name and agreeing to the terms.", "Signed"}}, []string{"emailed"}},
		{"in the portal, the business unnamed", func(q *Quote) {
			q.Business.Name = ""
			q.Decision = online(models.QuoteThroughPortal, "", "")
			q.Started = &QuoteStarted{}
		}, [][]string{{"Approved", "Dana Whitlock of Harbor & Pine Dental approved it in",
			"the portal on December 6, 2026 at 10:14 AM, by", "typing their name and agreeing to the terms.",
			"Signed"}}, nil},
		{"by staff", func(q *Quote) {
			q.Decision = &models.QuoteDecision{
				Answer: models.QuoteApproved, Through: models.QuoteThroughStaff, ByName: "Dana Whitlock",
				GivenOn: "2026-12-14", GivenAs: models.QuoteGivenPhone,
			}
		}, [][]string{{"Approved", "Dana Whitlock approved it on December 14, 2026.", "Thank you.", "Questions"}},
			[]string{"What it started", "Signed", "Terms agreed to"}},
		{"before answers were kept", func(q *Quote) { q.Started = &QuoteStarted{} }, nil,
			[]string{"Approved", "What it started", "Signed", "Terms agreed to"}},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			q := quote()
			q.Quote.Status, q.Standing = models.QuoteApproved, models.QuoteApproved
			tt.edit(&q)
			pages := quotePages(t, q, stamped)
			approved, _ := stampFiles.ReadFile("stamps/approved.png")
			if s := pages[0].stamps; len(s) != 1 || !bytes.Equal(s[0].art, approved) {
				t.Errorf("stamped %d times, not with the brand kit's Approved", len(s))
			}
			got := saidOn(pages)
			for _, want := range tt.want {
				if !follows(got, want...) {
					t.Errorf("the quote does not say %q in\n%q", want, got)
				}
			}
			for _, not := range tt.not {
				if slices.Contains(got, not) {
					t.Errorf("the quote says %q: %q", not, got)
				}
			}
		})
	}
}
