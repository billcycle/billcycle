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

package importfile

// Each type below is a record, or a part of one, as the file holds it. Its
// fields' tags say how each is read and written:
//
//   - json is the field's name in the file, with omitempty on every field
//     that may be left out, so that what is written leaves out what is not
//     there;
//   - import is its type as docs/import-file.md names it, with ",required"
//     on a field every record must give;
//   - words are the words a "one of" field may hold.
//
// A test reads the documentation's tables and holds them to these tags,
// both ways, so a field added here is documented, and a field documented
// is read. A field the tags do not name is not read: a file that gives one
// has a problem, never a field passed over.
//
// At is the line of its file a record is on, which the file does not hold.

// File is what an import file holds: its manifest, and its records, each
// kind in the order its file holds them. Each kind's field names it as the
// manifest's counts do and its member is named, in the order a file is read
// and written in.
type File struct {
	Manifest      Manifest       `json:"-"`
	Customers     []Customer     `kind:"customers"`
	Products      []Product      `kind:"products"`
	TaxRates      []TaxRate      `kind:"tax_rates"`
	CustomFields  []CustomField  `kind:"custom_fields"`
	Quotes        []Quote        `kind:"quotes"`
	Subscriptions []Subscription `kind:"subscriptions"`
	Invoices      []Invoice      `kind:"invoices"`
	Projects      []Project      `kind:"projects"`
	TimeEntries   []TimeEntry    `kind:"time_entries"`
	Payments      []Payment      `kind:"payments"`
	CreditNotes   []CreditNote   `kind:"credit_notes"`
	Refunds       []Refund       `kind:"refunds"`
}

// Manifest is manifest.json: what the file is, who wrote it and when, and
// what it holds, by which its import is checked.
type Manifest struct {
	Format    string         `json:"format" import:"text 64,required"`
	Version   int            `json:"version" import:"int,required"`
	WrittenBy string         `json:"written_by" import:"text 255,required"`
	WrittenAt string         `json:"written_at" import:"instant,required"`
	Counts    map[string]int `json:"counts" import:"object,required"`
	Totals    Totals         `json:"totals" import:"object,required"`
}

// Totals are what the file's records come to, by kind and then by
// currency, which BillCycle's own sums must equal once they are written.
type Totals struct {
	Invoices      map[string]InvoiceTotals      `json:"invoices,omitempty" import:"object"`
	Payments      map[string]PaymentTotals      `json:"payments,omitempty" import:"object"`
	CreditNotes   map[string]CreditNoteTotals   `json:"credit_notes,omitempty" import:"object"`
	Refunds       map[string]RefundTotals       `json:"refunds,omitempty" import:"object"`
	Quotes        map[string]QuoteTotals        `json:"quotes,omitempty" import:"object"`
	Subscriptions map[string]SubscriptionTotals `json:"subscriptions,omitempty" import:"object"`
	TimeEntries   TimeTotals                    `json:"time_entries,omitempty" import:"object"`
}

// InvoiceTotals are what the invoices in one currency come to: the total
// of those sent and not void, and what is still owed on those due, with
// how many are due.
type InvoiceTotals struct {
	Total       Money `json:"total" import:"money,required"`
	Outstanding Money `json:"outstanding" import:"money,required"`
	Open        int   `json:"open" import:"int,required"`
}

// PaymentTotals are what the payments in one currency come to, and what of
// it went to no invoice: the customers' account credit, and the money to
// give back to them.
type PaymentTotals struct {
	Amount    Money `json:"amount" import:"money,required"`
	Unapplied Money `json:"unapplied" import:"money,required"`
}

// CreditNoteTotals are what the credit notes in one currency that are not
// void come to, and what of them their customers still hold.
type CreditNoteTotals struct {
	Total  Money `json:"total" import:"money,required"`
	Unused Money `json:"unused" import:"money,required"`
}

// RefundTotals are what the refunds in one currency gave back, of the
// payments' own money, as their amounts say, the card fee given back with
// it left out, and of credit notes' credit.
type RefundTotals struct {
	Amount Money `json:"amount" import:"money,required"`
}

// QuoteTotals are what the quotes in one currency that were sent come to:
// those waiting on their customers, approved and declined, as a draft was
// never offered.
type QuoteTotals struct {
	Total Money `json:"total" import:"money,required"`
}

// TimeTotals are what the time entries come to, which are in no currency:
// their minutes, added up, whoever's they are and whatever they were on.
type TimeTotals struct {
	Minutes int `json:"minutes" import:"int,required"`
}

// SubscriptionTotals are what the subscriptions in one currency bill: what
// a run of each comes to before tax, added up, whatever its status, as the
// import may end one whose end passed or resume one whose pause did.
type SubscriptionTotals struct {
	Amount Money `json:"amount" import:"money,required"`
}

// Customer is a line of customers.jsonl.
type Customer struct {
	At               int      `json:"-"`
	ID               string   `json:"id" import:"id,required"`
	Name             string   `json:"name" import:"text 255,required"`
	Contact          Contact  `json:"contact" import:"object,required"`
	People           []Person `json:"people,omitempty" import:"list"`
	SendTo           []string `json:"send_to,omitempty" import:"list of email"`
	Phone            string   `json:"phone,omitempty" import:"text 64"`
	TaxID            string   `json:"tax_id,omitempty" import:"text 64"`
	Address          *Address `json:"address,omitempty" import:"object"`
	TermsDays        int      `json:"terms_days" import:"int,required"`
	Currency         string   `json:"currency" import:"text 3,required"`
	Language         string   `json:"language,omitempty" import:"text 16"`
	Since            string   `json:"since,omitempty" import:"day"`
	TaxExempt        bool     `json:"tax_exempt,omitempty" import:"bool"`
	ExemptionNumber  string   `json:"exemption_number,omitempty" import:"text 64"`
	ExemptionExpires string   `json:"exemption_expires,omitempty" import:"day"`
	RemindersOff     bool     `json:"reminders_off,omitempty" import:"bool"`
	LateFeesOff      bool     `json:"late_fees_off,omitempty" import:"bool"`
	FeesOff          bool     `json:"fees_off,omitempty" import:"bool"`
	ArchivedAt       string   `json:"archived_at,omitempty" import:"instant"`
	CreatedAt        string   `json:"created_at,omitempty" import:"instant"`
	AddedBy          string   `json:"added_by,omitempty" import:"user"`
	Notes            []Note   `json:"notes,omitempty" import:"list"`
	Fields           Fields   `json:"fields,omitempty" import:"fields"`
}

// Contact is the person a customer's documents are addressed to, who
// becomes the first of its people, as its owner.
type Contact struct {
	Name         string `json:"name" import:"text 255,required"`
	Email        string `json:"email" import:"email,required"`
	Title        string `json:"title,omitempty" import:"text 255"`
	HadLogin     bool   `json:"had_login,omitempty" import:"bool"`
	ReceiptsOff  bool   `json:"receipts_off,omitempty" import:"bool"`
	QuotesOff    bool   `json:"quotes_off,omitempty" import:"bool"`
	RemindersOff bool   `json:"reminders_off,omitempty" import:"bool"`
}

// Person is one more of a customer's people, with their part there.
type Person struct {
	Contact
	Role string `json:"role" import:"one of,required" words:"owner pays quotes email"`
}

// Address is where a customer is, as their documents print it.
type Address struct {
	Line1    string `json:"line1,omitempty" import:"text 255"`
	Line2    string `json:"line2,omitempty" import:"text 255"`
	City     string `json:"city,omitempty" import:"text 128"`
	Region   string `json:"region,omitempty" import:"text 64"`
	Postcode string `json:"postcode,omitempty" import:"text 32"`
	Country  string `json:"country,omitempty" import:"text 2"`
}

// Note is something staff wrote down about a customer.
type Note struct {
	Body      string `json:"body" import:"text 4000,required"`
	Pinned    bool   `json:"pinned,omitempty" import:"bool"`
	Author    string `json:"author,omitempty" import:"user"`
	WrittenAt string `json:"written_at" import:"instant,required"`
}

// Product is a line of products.jsonl.
type Product struct {
	At          int    `json:"-"`
	ID          string `json:"id" import:"id,required"`
	Name        string `json:"name" import:"text 255,required"`
	SKU         string `json:"sku,omitempty" import:"text 64"`
	Kind        string `json:"kind" import:"one of,required" words:"product service time recurring"`
	Unit        string `json:"unit,omitempty" import:"text 64"`
	Price       Money  `json:"price" import:"money,required"`
	Currency    string `json:"currency" import:"text 3,required"`
	Taxable     bool   `json:"taxable" import:"bool,required"`
	Description string `json:"description,omitempty" import:"text 2000"`
	ArchivedAt  string `json:"archived_at,omitempty" import:"instant"`
	CreatedAt   string `json:"created_at,omitempty" import:"instant"`
}

// TaxRate is a line of tax_rates.jsonl: a rate that documents' taxes name,
// which writes no row of its own.
type TaxRate struct {
	At   int    `json:"-"`
	ID   string `json:"id" import:"id,required"`
	Name string `json:"name" import:"text 255,required"`
	Rate Pct    `json:"rate" import:"pct,required"`
}

// Fields are what a record holds in custom fields, by each field's id in
// custom_fields.jsonl, as the field's type takes it: text as a string, yes
// or no as a bool, and several of a list as a list of strings. Whether each
// is of its field's type is the import's to check, which knows the fields.
type Fields map[string]any

// CustomField is a line of custom_fields.jsonl: something records of one
// kind hold that BillCycle has no place for of its own, and where it shows
// beyond staff's pages.
type CustomField struct {
	At            int      `json:"-"`
	ID            string   `json:"id" import:"id,required"`
	Record        string   `json:"record" import:"one of,required" words:"customer invoice quote payment"`
	Name          string   `json:"name" import:"chars 100,required"`
	Kind          string   `json:"kind" import:"one of,required" words:"text number date yes_no one_of several_of"`
	Choices       []string `json:"choices,omitempty" import:"list of text"`
	OnPDF         bool     `json:"on_pdf,omitempty" import:"bool"`
	InPortal      bool     `json:"in_portal,omitempty" import:"bool"`
	InEmails      bool     `json:"in_emails,omitempty" import:"bool"`
	CustomerEdits bool     `json:"customer_edits,omitempty" import:"bool"`
	Required      bool     `json:"required,omitempty" import:"bool"`
	// RequiredWhen is the yes-or-no field on customers whose yes alone
	// makes a required field required, as Settings › Custom fields says
	// it; "" for one required always.
	RequiredWhen string `json:"required_when,omitempty" import:"ref(custom_fields)"`
	AddedBy      string `json:"added_by,omitempty" import:"user"`
}

// Invoice is a line of invoices.jsonl: one sent, made by hand, by a
// subscription's run, or by a quote's approval.
type Invoice struct {
	At           int      `json:"-"`
	ID           string   `json:"id" import:"id,required"`
	Customer     string   `json:"customer" import:"ref(customers),required"`
	Status       string   `json:"status" import:"one of,required" words:"draft due paid void"`
	Number       string   `json:"number,omitempty" import:"text 64"`
	Title        string   `json:"title,omitempty" import:"text 255"`
	IssuedOn     string   `json:"issued_on" import:"day,required"`
	DueOn        string   `json:"due_on" import:"day,required"`
	TermsDays    int      `json:"terms_days" import:"int,required"`
	Currency     string   `json:"currency" import:"text 3,required"`
	SendTo       []string `json:"send_to,omitempty" import:"list of email"`
	Note         string   `json:"note,omitempty" import:"text 1000"`
	TermsText    string   `json:"terms_text,omitempty" import:"text 1000"`
	Lines        []Line   `json:"lines" import:"list,required"`
	Taxes        []Tax    `json:"taxes,omitempty" import:"list"`
	Subtotal     Money    `json:"subtotal" import:"money,required"`
	Tax          Money    `json:"tax" import:"money,required"`
	Total        Money    `json:"total" import:"money,required"`
	SentAt       string   `json:"sent_at,omitempty" import:"instant"`
	SentBy       string   `json:"sent_by,omitempty" import:"user"`
	VoidedAt     string   `json:"voided_at,omitempty" import:"instant"`
	VoidedBy     string   `json:"voided_by,omitempty" import:"user"`
	VoidReason   string   `json:"void_reason,omitempty" import:"text 1000"`
	RemindersOff bool     `json:"reminders_off,omitempty" import:"bool"`
	LateFeesOff  bool     `json:"late_fees_off,omitempty" import:"bool"`
	WaysOff      []string `json:"ways_off,omitempty" import:"list of text"`
	PartsOff     bool     `json:"parts_off,omitempty" import:"bool"`
	CreatedBy    string   `json:"created_by,omitempty" import:"user"`
	CreatedAt    string   `json:"created_at,omitempty" import:"instant"`
	Subscription string   `json:"subscription,omitempty" import:"ref(subscriptions)"`
	RunOn        string   `json:"run_on,omitempty" import:"day"`
	Quote        string   `json:"quote,omitempty" import:"ref(quotes)"`
	Project      string   `json:"project,omitempty" import:"ref(projects)"`
	EarlierLinks []string `json:"earlier_links,omitempty" import:"list of path"`
	// EarlierLinkHashes are earlier links by their hashes alone, as
	// BillCycle keeps them, and so as its export of everything gives them.
	EarlierLinkHashes []string `json:"earlier_link_hashes,omitempty" import:"list of hash"`
	// LateFeeRule is the late fee's rule it was sent under, which its
	// terms stated, and by which it takes its late fees; nil when it was
	// sent under none.
	LateFeeRule *LateFeeRule `json:"late_fee_rule,omitempty" import:"object"`
	// LateFees are the late fees added to it, the first added first, those
	// staff removed since among them, as BillCycle keeps them: Total counts
	// those standing, which Subtotal and Tax do not.
	LateFees []LateFee `json:"late_fees,omitempty" import:"list"`
	Fields   Fields    `json:"fields,omitempty" import:"fields"`
}

// Line is one of a document's lines: an item, or a discount on the lines
// above it.
type Line struct {
	Kind            string `json:"kind" import:"one of,required" words:"item discount"`
	Product         string `json:"product,omitempty" import:"ref(products)"`
	Description     string `json:"description,omitempty" import:"text 255"`
	Details         string `json:"details,omitempty" import:"text 2000"`
	Quantity        Qty    `json:"quantity,omitempty" import:"qty"`
	UnitPrice       Money  `json:"unit_price,omitempty" import:"money"`
	Taxable         bool   `json:"taxable" import:"bool,required"`
	DiscountPercent Pct    `json:"discount_percent,omitempty" import:"pct"`
	DiscountAmount  Money  `json:"discount_amount,omitempty" import:"money"`
	Amount          Money  `json:"amount" import:"money,required"`
}

// Tax is one of a document's taxes, in the order they apply.
type Tax struct {
	TaxRate string `json:"tax_rate" import:"ref(tax_rates),required"`
	Base    Money  `json:"base" import:"money,required"`
	Amount  Money  `json:"amount" import:"money,required"`
}

// LateFeeRule is the late fee's rule an invoice was sent under, as
// Settings › Late fees had it then: a percent of what it owes (Rate), and
// never less than the smallest fee (Smallest); the first After days after
// its due date, then one Every days after the last, Most standing at most.
type LateFeeRule struct {
	Rate     Pct   `json:"rate,omitempty" import:"pct"`
	Smallest Money `json:"smallest,omitempty" import:"money"`
	After    int   `json:"after" import:"int,required"`
	Every    int   `json:"every" import:"int,required"`
	Most     int   `json:"most" import:"int,required"`
}

// LateFee is one of an invoice's late fees: its place among them (Number),
// the day it was added and when, the rule's percent and smallest fee it was
// worked out by and what the percent was of (Base), the fee, the tax on it
// and the rates it was taxed at, and what it added to the invoice (Total);
// and, once staff removed it, when and who, as it then adds nothing.
type LateFee struct {
	Number    int          `json:"number" import:"int,required"`
	AddedOn   string       `json:"added_on" import:"day,required"`
	AddedAt   string       `json:"added_at,omitempty" import:"instant"`
	Base      Money        `json:"base,omitempty" import:"money"`
	Rate      Pct          `json:"rate,omitempty" import:"pct"`
	Smallest  Money        `json:"smallest,omitempty" import:"money"`
	Amount    Money        `json:"amount" import:"money,required"`
	Tax       Money        `json:"tax,omitempty" import:"money"`
	Taxes     []LateFeeTax `json:"taxes,omitempty" import:"list"`
	Total     Money        `json:"total" import:"money,required"`
	RemovedAt string       `json:"removed_at,omitempty" import:"instant"`
	RemovedBy string       `json:"removed_by,omitempty" import:"user"`
}

// LateFeeTax is one of the rates a late fee was taxed at, and what it came
// to.
type LateFeeTax struct {
	TaxRate string `json:"tax_rate" import:"ref(tax_rates),required"`
	Amount  Money  `json:"amount" import:"money,required"`
}

// Payment is a line of payments.jsonl.
type Payment struct {
	At          int          `json:"-"`
	ID          string       `json:"id" import:"id,required"`
	Customer    string       `json:"customer" import:"ref(customers),required"`
	Number      string       `json:"number,omitempty" import:"text 64"`
	Method      string       `json:"method" import:"one of,required" words:"check transfer cash other card bank_account paypal"`
	Reference   string       `json:"reference,omitempty" import:"text 200"`
	Amount      Money        `json:"amount" import:"money,required"`
	Currency    string       `json:"currency" import:"text 3,required"`
	ReceivedOn  string       `json:"received_on" import:"day,required"`
	Status      string       `json:"status" import:"one of,required" words:"succeeded part_refunded refunded"`
	RecordedBy  string       `json:"recorded_by,omitempty" import:"user"`
	CreatedAt   string       `json:"created_at,omitempty" import:"instant"`
	Allocations []Allocation `json:"allocations,omitempty" import:"list"`
	// StartedOn is the day a bank payment that cleared started, its money
	// having come in on ReceivedOn, the day it cleared, and ClearedAt the
	// moment it cleared: its page and its receipt say both days.
	StartedOn string `json:"started_on,omitempty" import:"day"`
	ClearedAt string `json:"cleared_at,omitempty" import:"instant"`
	// GiveBack is what of the money that went to no invoice staff marked to
	// give back to the customer as they recorded the payment, rather than
	// keep as their account credit, less what its refunds gave back of it
	// since: given, even as 0.00, it says that money was so marked.
	GiveBack Money `json:"give_back,omitempty" import:"money"`
	// Fee is the processing fee its customer paid on top of Amount, by card
	// or with PayPal, which went to no invoice, and FeeRate and FeeFixed the
	// terms it was worked out by, which its receipt names it by: given with
	// a fee above 0 alone, which gives one of them.
	Fee      Money `json:"fee,omitempty" import:"money"`
	FeeRate  Pct   `json:"fee_rate,omitempty" import:"pct"`
	FeeFixed Money `json:"fee_fixed,omitempty" import:"money"`
	// ProviderFee is what the payment provider kept of the payment as its
	// own fee, in ProviderFeeCurrency, which is its balance's and can be
	// other than the payment's: a cost, as DisputeFee is, which takes
	// nothing off the payment or its invoices.
	ProviderFee         Money  `json:"provider_fee,omitempty" import:"money"`
	ProviderFeeCurrency string `json:"provider_fee_currency,omitempty" import:"text 3"`
	// DisputeFee is what the payment provider kept for the payment's
	// disputes, in DisputeFeeCurrency, which is its balance's and can be
	// other than the payment's: a cost, which takes nothing off the
	// payment or its invoices.
	DisputeFee         Money  `json:"dispute_fee,omitempty" import:"money"`
	DisputeFeeCurrency string `json:"dispute_fee_currency,omitempty" import:"text 3"`
	Fields             Fields `json:"fields,omitempty" import:"fields"`
}

// Allocation is what of a payment went to one invoice: when it came, or,
// from the customer's account credit, when it was applied.
type Allocation struct {
	Invoice    string `json:"invoice" import:"ref(invoices),required"`
	Amount     Money  `json:"amount" import:"money,required"`
	FromCredit bool   `json:"from_credit,omitempty" import:"bool"`
	AppliedOn  string `json:"applied_on,omitempty" import:"day"`
	AppliedBy  string `json:"applied_by,omitempty" import:"user"`
}

// CreditNote is a line of credit_notes.jsonl: credit given to a customer
// against what they were billed, and where it went.
type CreditNote struct {
	At          int                    `json:"-"`
	ID          string                 `json:"id" import:"id,required"`
	Customer    string                 `json:"customer" import:"ref(customers),required"`
	Invoice     string                 `json:"invoice,omitempty" import:"ref(invoices)"`
	Number      string                 `json:"number" import:"text 64,required"`
	Status      string                 `json:"status" import:"one of,required" words:"open applied refunded void"`
	Reason      string                 `json:"reason" import:"chars 1000,required"`
	IssuedOn    string                 `json:"issued_on" import:"day,required"`
	Currency    string                 `json:"currency" import:"text 3,required"`
	Amount      Money                  `json:"amount" import:"money,required"`
	Taxable     bool                   `json:"taxable,omitempty" import:"bool"`
	Taxes       []Tax                  `json:"taxes,omitempty" import:"list"`
	Tax         Money                  `json:"tax" import:"money,required"`
	Total       Money                  `json:"total" import:"money,required"`
	IssuedBy    string                 `json:"issued_by,omitempty" import:"user"`
	IssuedAt    string                 `json:"issued_at,omitempty" import:"instant"`
	Allocations []CreditNoteAllocation `json:"allocations,omitempty" import:"list"`
	VoidedOn    string                 `json:"voided_on,omitempty" import:"day"`
	VoidedBy    string                 `json:"voided_by,omitempty" import:"user"`
}

// CreditNoteAllocation is what of a credit note's credit went to one
// invoice, and when.
type CreditNoteAllocation struct {
	Invoice   string `json:"invoice" import:"ref(invoices),required"`
	Amount    Money  `json:"amount" import:"money,required"`
	AppliedOn string `json:"applied_on" import:"day,required"`
	AppliedBy string `json:"applied_by,omitempty" import:"user"`
}

// Quote is a line of quotes.jsonl: work offered to a customer, with its
// answer once it has one.
type Quote struct {
	At           int         `json:"-"`
	ID           string      `json:"id" import:"id,required"`
	Customer     string      `json:"customer" import:"ref(customers),required"`
	Number       string      `json:"number" import:"text 64,required"`
	Status       string      `json:"status" import:"one of,required" words:"draft pending approved declined"`
	Title        string      `json:"title,omitempty" import:"text 255"`
	Note         string      `json:"note,omitempty" import:"text 1000"`
	IssuedOn     string      `json:"issued_on" import:"day,required"`
	ValidUntil   string      `json:"valid_until" import:"day,required"`
	Currency     string      `json:"currency" import:"text 3,required"`
	SendTo       []string    `json:"send_to,omitempty" import:"list of email"`
	PreparedBy   string      `json:"prepared_by,omitempty" import:"user"`
	Lines        []QuoteLine `json:"lines" import:"list,required"`
	Taxes        []Tax       `json:"taxes,omitempty" import:"list"`
	Subtotal     Money       `json:"subtotal" import:"money,required"`
	Tax          Money       `json:"tax" import:"money,required"`
	Total        Money       `json:"total" import:"money,required"`
	MonthlyTotal Money       `json:"monthly_total" import:"money,required"`
	OneTimeAs    string      `json:"one_time_as,omitempty" import:"one of" words:"invoice later subscription"`
	MonthlyAs    string      `json:"monthly_as,omitempty" import:"one of" words:"add own"`
	SentAt       string      `json:"sent_at,omitempty" import:"instant"`
	SentBy       string      `json:"sent_by,omitempty" import:"user"`
	ViewedAt     string      `json:"viewed_at,omitempty" import:"instant"`
	Decision     *Decision   `json:"decision,omitempty" import:"object"`
	CreatedBy    string      `json:"created_by,omitempty" import:"user"`
	CreatedAt    string      `json:"created_at,omitempty" import:"instant"`
	EarlierLinks []string    `json:"earlier_links,omitempty" import:"list of path"`
	// EarlierLinkHashes are as an invoice's are.
	EarlierLinkHashes []string `json:"earlier_link_hashes,omitempty" import:"list of hash"`
	Fields            Fields   `json:"fields,omitempty" import:"fields"`
}

// QuoteLine is one of a quote's lines: as an invoice's, billed once, or
// every month once the quote is approved.
type QuoteLine struct {
	Line
	Monthly bool `json:"monthly,omitempty" import:"bool"`
}

// Decision is a quote's answer: who gave it, how it came, and, for one
// given online, what they signed it with and from where.
type Decision struct {
	ByName      string `json:"by_name" import:"text 255,required"`
	CameThrough string `json:"came_through" import:"one of,required" words:"link portal staff"`
	GivenAs     string `json:"given_as,omitempty" import:"one of" words:"phone email in_person paper"`
	GivenOn     string `json:"given_on" import:"day,required"`
	DecidedAt   string `json:"decided_at" import:"instant,required"`
	RecordedBy  string `json:"recorded_by,omitempty" import:"user"`
	TypedName   string `json:"typed_name,omitempty" import:"text 255"`
	Terms       string `json:"terms,omitempty" import:"text 16000"`
	Reason      string `json:"reason,omitempty" import:"chars 1000"`
	IPAddress   string `json:"ip_address,omitempty" import:"text 45"`
	UserAgent   string `json:"user_agent,omitempty" import:"text 255"`
}

// Subscription is a line of subscriptions.jsonl: an invoice made again
// and again, on a schedule, from the same lines, for one customer, and
// where it stands.
type Subscription struct {
	At           int                `json:"-"`
	ID           string             `json:"id" import:"id,required"`
	Customer     string             `json:"customer" import:"ref(customers),required"`
	Name         string             `json:"name" import:"text 255,required"`
	Status       string             `json:"status" import:"one of,required" words:"scheduled active paused ended"`
	Currency     string             `json:"currency" import:"text 3,required"`
	EveryCount   int                `json:"every_count" import:"int,required"`
	EveryUnit    string             `json:"every_unit" import:"one of,required" words:"days weeks months years"`
	OnDay        int                `json:"on_day,omitempty" import:"int"`
	StartsOn     string             `json:"starts_on" import:"day,required"`
	NextRunOn    string             `json:"next_run_on,omitempty" import:"day"`
	EndsOn       string             `json:"ends_on,omitempty" import:"day"`
	EndsAfter    int                `json:"ends_after,omitempty" import:"int"`
	TermsDays    int                `json:"terms_days" import:"int,required"`
	SendItself   bool               `json:"send_itself" import:"bool,required"`
	Note         string             `json:"note,omitempty" import:"text 1000"`
	Lines        []SubscriptionLine `json:"lines" import:"list,required"`
	Amount       Money              `json:"amount" import:"money,required"`
	Runs         int                `json:"runs,omitempty" import:"int"`
	PausedOn     string             `json:"paused_on,omitempty" import:"day"`
	PausedUntil  string             `json:"paused_until,omitempty" import:"day"`
	PausedBy     string             `json:"paused_by,omitempty" import:"user"`
	EndedOn      string             `json:"ended_on,omitempty" import:"day"`
	CancelledAt  string             `json:"cancelled_at,omitempty" import:"instant"`
	CancelledBy  string             `json:"cancelled_by,omitempty" import:"text 255"`
	CancelReason string             `json:"cancel_reason,omitempty" import:"text 500"`
	CancelEndsOn string             `json:"cancel_ends_on,omitempty" import:"day"`
	Quote        string             `json:"quote,omitempty" import:"ref(quotes)"`
	CreatedBy    string             `json:"created_by,omitempty" import:"user"`
	CreatedAt    string             `json:"created_at,omitempty" import:"instant"`
}

// SubscriptionLine is one of a subscription's lines: as an invoice's,
// billed at each run, or by one run alone, from a day on, and added by a
// quote's approval.
type SubscriptionLine struct {
	Line
	Once     bool   `json:"once,omitempty" import:"bool"`
	StartsOn string `json:"starts_on,omitempty" import:"day"`
	Quote    string `json:"quote,omitempty" import:"ref(quotes)"`
}

// Refund is a line of refunds.jsonl: money given back from a payment, off
// the invoices it paid and the account credit it left, or a credit note's
// credit given back through it.
type Refund struct {
	At      int    `json:"-"`
	ID      string `json:"id" import:"id,required"`
	Payment string `json:"payment" import:"ref(payments),required"`
	Amount  Money  `json:"amount" import:"money,required"`
	// Fee is what of the card fee its payment carried on top went back
	// with it, besides Amount, what it gave back of the payment's own
	// money: a refund of the fee alone has an Amount of 0.
	Fee         Money              `json:"fee,omitempty" import:"money"`
	Reason      string             `json:"reason" import:"one of,required" words:"billed_by_mistake not_delivered customer_asked other dispute_lost credit_note at_provider"`
	Note        string             `json:"note,omitempty" import:"text 1000"`
	RefundedOn  string             `json:"refunded_on" import:"day,required"`
	RefundedBy  string             `json:"refunded_by,omitempty" import:"user"`
	CreatedAt   string             `json:"created_at,omitempty" import:"instant"`
	CreditNote  string             `json:"credit_note,omitempty" import:"ref(credit_notes)"`
	Allocations []RefundAllocation `json:"allocations,omitempty" import:"list"`
	// ReversedOn is the day the money a lost dispute took came back, for a
	// refund its loss made that the card holder's bank undid, by a late
	// win or a dispute withdrawn late, and ReversedAt the moment that was
	// recorded: the money is the payment's again, and came off no invoice.
	ReversedOn string `json:"reversed_on,omitempty" import:"day"`
	ReversedAt string `json:"reversed_at,omitempty" import:"instant"`
}

// RefundAllocation is what of a refund came off one invoice its payment
// paid.
type RefundAllocation struct {
	Invoice string `json:"invoice" import:"ref(invoices),required"`
	Amount  Money  `json:"amount" import:"money,required"`
}

// Project is a line of projects.jsonl: work done for a customer, billed by
// the hour or at a fixed price paid in milestones, or the business's own,
// internal, which bills nobody; with what there is to do.
type Project struct {
	At            int         `json:"-"`
	ID            string      `json:"id" import:"id,required"`
	Customer      string      `json:"customer,omitempty" import:"ref(customers)"`
	Name          string      `json:"name" import:"text 255,required"`
	Billing       string      `json:"billing" import:"one of,required" words:"hourly fixed internal"`
	Currency      string      `json:"currency,omitempty" import:"text 3"`
	Rate          Money       `json:"rate,omitempty" import:"money"`
	Product       string      `json:"product,omitempty" import:"ref(products)"`
	BudgetMinutes int         `json:"budget_minutes,omitempty" import:"int"`
	DueOn         string      `json:"due_on,omitempty" import:"day"`
	StartedOn     string      `json:"started_on" import:"day,required"`
	Lead          string      `json:"lead,omitempty" import:"user"`
	Status        string      `json:"status" import:"one of,required" words:"active done"`
	DoneAt        string      `json:"done_at,omitempty" import:"instant"`
	Quote         string      `json:"quote,omitempty" import:"ref(quotes)"`
	Tasks         []Task      `json:"tasks,omitempty" import:"list"`
	Milestones    []Milestone `json:"milestones,omitempty" import:"list"`
	CreatedBy     string      `json:"created_by,omitempty" import:"user"`
	CreatedAt     string      `json:"created_at,omitempty" import:"instant"`
}

// Task is one of a project's tasks: a piece of its work, ticked off once
// it is done.
type Task struct {
	ID     string `json:"id" import:"id,required"`
	Name   string `json:"name" import:"text 255,required"`
	Done   bool   `json:"done,omitempty" import:"bool"`
	DoneAt string `json:"done_at,omitempty" import:"instant"`
}

// Milestone is one of a fixed price's milestones: a part of the price,
// invoiced on its day or once what it waits for has happened, and the line
// of the invoice that billed it, once one has.
type Milestone struct {
	ID          string `json:"id" import:"id,required"`
	Name        string `json:"name" import:"text 255,required"`
	Amount      Money  `json:"amount" import:"money,required"`
	DueOn       string `json:"due_on,omitempty" import:"day"`
	WaitsFor    string `json:"waits_for,omitempty" import:"text 255"`
	Invoice     string `json:"invoice,omitempty" import:"ref(invoices)"`
	InvoiceLine int    `json:"invoice_line,omitempty" import:"int"`
}

// TimeEntry is a line of time_entries.jsonl: time somebody worked on a day,
// on a project, and one of its tasks or a fixed price's milestones, or on
// none; and the line of the invoice that billed it, once one has.
type TimeEntry struct {
	At          int    `json:"-"`
	ID          string `json:"id" import:"id,required"`
	Staff       string `json:"staff" import:"user,required"`
	Project     string `json:"project,omitempty" import:"ref(projects)"`
	Task        string `json:"task,omitempty" import:"id"`
	Milestone   string `json:"milestone,omitempty" import:"id"`
	WorkedOn    string `json:"worked_on" import:"day,required"`
	Minutes     int    `json:"minutes" import:"int,required"`
	Note        string `json:"note,omitempty" import:"chars 500"`
	Billable    bool   `json:"billable" import:"bool,required"`
	Invoice     string `json:"invoice,omitempty" import:"ref(invoices)"`
	InvoiceLine int    `json:"invoice_line,omitempty" import:"int"`
	CreatedBy   string `json:"created_by,omitempty" import:"user"`
	CreatedAt   string `json:"created_at,omitempty" import:"instant"`
}
