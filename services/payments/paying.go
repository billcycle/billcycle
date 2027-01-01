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

package payments

import (
	"context"
	"errors"
	"fmt"
	"net/url"
	"strings"
	"time"

	"gorm.io/gorm"

	"github.com/billcycle/billcycle/apierr"
	"github.com/billcycle/billcycle/db"
	"github.com/billcycle/billcycle/models"
	"github.com/billcycle/billcycle/services/audit"
	"github.com/billcycle/billcycle/services/payments/provider"
	"github.com/billcycle/billcycle/utils"
)

// ActionPaidOnline is a payment a customer made online, through the payment
// provider, or staff charged to their saved card with their agreement, which
// its details say ("charged"): about the payment and concerning its
// customer, as a payment recorded by staff is.
const ActionPaidOnline = "payments.paid_online"

// OnlineChoice is a payment online as the customer makes it: what they
// chose, and what the payment provider's card field made of the card they
// gave, or which of their saved cards, bank accounts and PayPal accounts
// they pay with.
type OnlineChoice struct {
	Choice
	// Token is the confirmation token the provider's card field made of the
	// card: the card itself never reaches BillCycle.
	Token string
	// Saved is the ID of the customer's saved card, bank account or PayPal
	// account they pay with in place of one the field gave (Token); 0 for
	// none. What it is decides the way they pay, whatever the choice says.
	Saved uint64
	// SavedRefused is why whoever pays may not pay with a saved one, which
	// their role at the customer decides (services/portal/roles.go), or nil
	// when they may. A payment with one is refused with it.
	SavedRefused error
	// ReturnTo is the page a bank's own approval page sends the customer
	// back to, "" for the portal's Pay page: the page they paid on, which
	// the server says, never the browser (returnTo).
	ReturnTo string
	// From is the address the card came from, which a card declined counts
	// against (tryCard); "" counts it against the customer alone.
	From string
	// Through is where the customer pays from: an invoice's emailed link
	// (models.TryThroughLink) or the portal (models.TryThroughPortal), which
	// the try keeps for the trail of the payment it becomes to say.
	Through string
}

// Outcome is what came of a try at paying online: the try as it stands, and
// the payment it became, which is nil while the provider is still working on
// a card's (models.TryProcessing). A bank payment's is pending from the moment
// it starts until the bank confirms it, while its try stays processing.
type Outcome struct {
	Try     models.PaymentTry
	Payment *Found
}

// PayOnline pays what customer c chose online, by the card the provider's
// field gave, as by, who paid: the try is written down (Start), the provider
// is asked for the money with the try's reference as its idempotency key,
// and what it answers is landed (land).
//
// A card the bank declined is refused (apierr.PaymentFailed), and one whose
// bank wants the customer to approve the payment first is refused too
// (apierr.PaymentRequiresAction), with what the browser opens the approval
// with; the page asks again once it has (Returned). Either way the try is
// kept with what the provider said. A provider out of reach is a 503, and a
// card it cannot use as given a 422 (apierr.CardDetails), after which the
// card is typed in again. Either of those counts against the network the
// card came from and the customer, and once one has had too many, another
// card is refused before anything is tried (tryCard).
//
// Only one payment of an invoice is made at a time: while another is on its
// way, this one is refused (Start), and nothing is asked of the provider.
//
// A saved PayPal account is paid from as it is asked, with the customer
// never leaving the page, unless PayPal wants them on its page all the same,
// when they are sent there as with an account given on PayPal's page.
func (s *Service) PayOnline(ctx context.Context, by audit.Actor, c models.Customer, in OnlineChoice) (*Outcome, error) {
	token := strings.TrimSpace(in.Token)
	var saved *models.PaymentMethod
	switch {
	case in.Saved != 0 && in.SavedRefused != nil:
		return nil, in.SavedRefused
	case in.Saved != 0:
		m, err := s.Method(ctx, c.ID, in.Saved)
		if err != nil {
			return nil, err
		}
		saved, in.Method = &m, m.Kind
	case strings.TrimSpace(in.Method) == models.MethodPayPal:
		// PayPal's own page takes the payer's account, so nothing is typed
		// here.
		token = ""
	case token == "":
		return nil, invalid("token", "Type the card's details.")
	}
	if strings.TrimSpace(in.Method) == models.MethodPayPal && in.ReturnTo == "" && s.payPage == "" {
		// PayPal's page has to send the customer back to a page of the
		// server's, even from a saved account, should PayPal want them there.
		return nil, apierr.Unavailable("Payments can't be taken online just now. Try again later.")
	}
	card, err := s.tryCard(ctx, in.From, c)
	if err != nil {
		return nil, err
	}
	defer card.done()
	try, numbers, err := s.start(ctx, c, in.Choice, nil, in.Through)
	if err != nil {
		return nil, err
	}
	req := provider.Request{
		Reference: try.Reference, Amount: try.Gross(), Currency: try.Currency, Description: describe(numbers),
		Method: try.Method, ConfirmationToken: token, ReturnURL: s.returnTo(in.ReturnTo, try.Reference),
	}
	if saved != nil {
		// Paid for the provider's customer it is saved to, with the customer
		// there to approve it if their bank asks.
		req.ConfirmationToken, req.Customer, req.PaymentMethod = "", saved.ProviderCustomer, saved.ProviderMethod
	}
	if try.Method == models.MethodPayPal {
		// PayPal's page sends the customer back to the page they paid on,
		// whether they approved the payment there or gave up, which it is
		// told; and names the business they pay.
		req.CancelURL = req.ReturnURL + "&cancelled=1"
		req.Business = s.settings.Current().General.BusinessName
	}
	// The try went through its way's provider, which start found taking
	// payments.
	res, err := s.through(try.Method).Pay(ctx, req)
	if err != nil {
		if errors.Is(err, provider.ErrCardDetails) {
			card.declined()
		}
		refusal := s.unanswered(ctx, try, err)
		if saved != nil && errors.Is(err, provider.ErrNotFound) {
			// Taken off its customer at the provider, whose event will take it
			// off the list too.
			if saved.Kind == models.MethodPayPal {
				return nil, apierr.Conflict("That PayPal account is no longer saved. Pay another way.").Wrap(err)
			}
			return nil, apierr.Conflict("That card or bank account is no longer saved. Pay another way.").Wrap(err)
		}
		return nil, refusal
	}
	out, err := s.land(ctx, by, try.ID, res)
	if wasDeclined(err) {
		card.declined()
	}
	return out, err
}

// returnTo is where a bank's own approval page sends the customer back to,
// for the few banks whose approval is a page of theirs rather than a window
// over the page they paid on, and where PayPal's page always does: that
// page, told which payment to ask after; page when it is not the Pay page,
// the page an invoice's link opens. It is the server's to say, never the
// browser's, so that no request can have a bank or PayPal send a customer
// anywhere else. "" when the service was given no Pay page, and the provider
// then opens every approval over the page.
func (s *Service) returnTo(page, reference string) string {
	if page == "" {
		page = s.payPage
	}
	if page == "" {
		return ""
	}
	return page + "?paying=" + url.QueryEscape(reference)
}

// Returned is what came of customer c's try with reference, once the
// customer is back from approving it with their bank, or from PayPal's page,
// or the page asks again about one the provider was still working on: the
// provider the try went through is asked to finish the payment, which
// captures a PayPal payment the customer approved, and what it answers is
// landed as PayOnline lands an answer. A try that has had its outcome answers
// it again, without asking the provider. Only the customer's own try is
// found: a reference is never enough to finish anybody else's.
//
// PayPal declining the payment as it is captured counts against the
// customer, as a card declined does (countDeclined).
func (s *Service) Returned(ctx context.Context, by audit.Actor, c models.Customer, reference string) (*Outcome, error) {
	return s.returned(ctx, by, c, 0, reference)
}

// ReturnedFor is Returned for whoever pays the invoice with id from its
// link, which finds only a try that paid that invoice and nothing else, as
// the link's own do: whoever holds a link never finishes, nor reads what
// came of, a try that paid any other of the customer's invoices.
func (s *Service) ReturnedFor(ctx context.Context, by audit.Actor, c models.Customer, invoice uint64,
	reference string,
) (*Outcome, error) {
	return s.returned(ctx, by, c, invoice, reference)
}

// returned is Returned, of a try that paid the invoice with id invoice
// alone, unless it is 0.
func (s *Service) returned(ctx context.Context, by audit.Actor, c models.Customer, invoice uint64,
	reference string,
) (*Outcome, error) {
	var try models.PaymentTry
	q := s.db.WithContext(ctx).Where("reference = ? AND customer_id = ?", strings.TrimSpace(reference), c.ID)
	if invoice != 0 {
		paid := func(op string) *gorm.DB {
			return s.db.Model(&models.PaymentTryInvoice{}).Select("try_id").Where("invoice_id "+op+" ?", invoice)
		}
		q = q.Where("id IN (?)", paid("=")).Where("id NOT IN (?)", paid("<>"))
	}
	err := q.Take(&try).Error
	if errors.Is(err, gorm.ErrRecordNotFound) {
		return nil, apierr.NotFound("There is no such payment.")
	}
	if err != nil {
		return nil, fmt.Errorf("find the try: %w", err)
	}
	if try.Settled() {
		return s.settled(ctx, s.db, try)
	}
	if try.ProviderPayment == "" {
		// The provider never answered, so there is nothing of it to read
		// back: the customer pays again.
		return nil, apierr.Conflict("This payment was not taken. Pay again.")
	}
	from := s.named(try.Provider)
	if from == nil {
		return nil, apierr.Unavailable("Payments can't be taken online just now. Try again later.")
	}
	if try.Method == models.MethodPayPal {
		// PayPal takes the money only now, as it is asked to.
		if try, err = s.capturing(ctx, try.ID); err != nil {
			return nil, err
		}
		if try.Settled() {
			return s.settled(ctx, s.db, try)
		}
	}
	res, err := from.Complete(ctx, try.ProviderPayment)
	if err != nil {
		return nil, fromProvider(err)
	}
	if res.Reference != "" && res.Reference != try.Reference {
		return nil, fmt.Errorf("try %d: the provider's payment %s is for %q", try.ID, res.ID, res.Reference)
	}
	out, err := s.land(ctx, by, try.ID, res)
	if wasDeclined(err) && try.Method == models.MethodPayPal {
		s.countDeclined(c)
	}
	return out, err
}

// unanswered is what a customer is told when the provider did not say what
// became of the try, which is kept as it says. One the provider could not be
// reached for stays started, as whether it took the money is not known, and
// its payment events will say. One the provider refused failed, as nothing
// was charged, and keeps no other payment of its invoices waiting: its card
// can't be used as given, what was saved is no longer there, or what
// BillCycle asked was wrong, which is no fault of the customer's.
func (s *Service) unanswered(ctx context.Context, try models.PaymentTry, err error) error {
	code, why := codeRefused, ""
	switch {
	case errors.Is(err, provider.ErrCardDetails):
		code, why = codeCardDetails, apierr.English("The card details could not be used.")
	case errors.Is(err, provider.ErrNotFound) && try.Method == models.MethodPayPal:
		code, why = codeNotFound, string(paypalGone)
	case errors.Is(err, provider.ErrNotFound):
		code, why = codeNotFound, string(savedGone)
	}
	if code != codeCardDetails {
		s.log.Warn("payment try unanswered", "try", try.ID, "error", err)
	}
	if errors.Is(err, provider.ErrUnavailable) {
		return fromProvider(err)
	}
	now := s.now()
	if uerr := s.db.WithContext(ctx).Model(&models.PaymentTry{}).Where("id = ? AND status = ?", try.ID, models.TryStarted).
		Updates(map[string]any{
			"status": models.TryFailed, "failure_code": code, "failure_message": why, "updated_at": now,
		}).Error; uerr != nil {
		return fmt.Errorf("keep why try %d failed: %w", try.ID, uerr)
	}
	return fromProvider(err)
}

// The failure codes a try keeps when the provider did not get as far as
// charging anything: it could not use the card as its field gave it, had no
// such saved method any more, or refused the request itself.
const (
	codeCardDetails = "card_details"
	codeNotFound    = "not_found"
	codeRefused     = "refused"
)

// Why a saved method could not be charged when the provider did not get as
// far as asking its bank, kept as what the try failed for.
const (
	savedUnusable  apierr.Phrase = "The saved card or bank account could not be used."
	savedGone      apierr.Phrase = "The saved card or bank account is no longer there."
	paypalUnusable apierr.Phrase = "The saved PayPal account could not be used."
	paypalGone     apierr.Phrase = "The saved PayPal account is no longer there."
)

// fromProvider is what a customer is told of an error from the payment
// provider: out of reach is a 503 and a card it cannot use a 422, as either
// can be tried again; a payment it has no record of, which the development
// stand-in forgets when the server restarts, is paid again; anything else is
// BillCycle's mistake, a 500 with its cause in the log.
func fromProvider(err error) error {
	switch {
	case errors.Is(err, provider.ErrUnavailable):
		return apierr.Unavailable("The payment provider can't be reached just now. Try again in a minute.").Wrap(err)
	case errors.Is(err, provider.ErrCardDetails):
		return apierr.CardDetails("Those card details can't be used. Type them in again.").Wrap(err)
	case errors.Is(err, provider.ErrNotFound):
		return apierr.Conflict("The payment provider has no record of this payment. Pay again.").Wrap(err)
	}
	return fmt.Errorf("payment provider: %w", err)
}

// describe is what a payment is for, as the provider shows it to staff in
// its dashboard: the invoices' numbers.
func describe(numbers []string) string {
	if len(numbers) == 1 {
		return "Invoice " + numbers[0]
	}
	return "Invoices " + strings.Join(numbers, ", ")
}

// land keeps what the provider answered for the try with id, once: the try
// is locked, so that the customer's return and the provider's event, landing
// at the same moment, land it one after the other, and the second finds it
// settled and answers what it became.
//
// A payment that went through becomes a payment (collect); one the provider
// is still working on waits, but for one from a bank account, which becomes
// a payment at once, clearing (begin), and clears or comes back once the bank
// answers (settleBank); one the bank wants approved waits for that, and is
// refused with what the browser approves it with; one the bank declined, or
// that was called off, keeps why, and is refused. One that had ended so, and
// that the provider then says went through, is collected late (collectLate).
func (s *Service) land(ctx context.Context, by audit.Actor, id uint64, res provider.Result) (*Outcome, error) {
	var out *Outcome
	var refusal error
	err := db.WithTx(ctx, s.db, db.DefaultRetries, func(tx *gorm.DB) error {
		try, err := lockTry(ctx, tx, id)
		if err != nil {
			return err
		}
		out, refusal, err = s.landIn(ctx, tx, by, try, res)
		return err
	})
	if err != nil {
		return nil, err
	}
	if refusal != nil {
		return nil, refusal
	}
	return out, nil
}

// lockTry is the try with id, locked for the rest of tx. It is read before
// anything else in tx: on MySQL and MariaDB a transaction reads the database
// as it stood at its first plain read, so a try locked after one could be
// found settled by a payment the transaction cannot see, made by whoever
// held the lock it waited for.
func lockTry(ctx context.Context, tx *gorm.DB, id uint64) (models.PaymentTry, error) {
	var try models.PaymentTry
	if err := db.LockForUpdate(tx.WithContext(ctx)).Take(&try, id).Error; err != nil {
		return try, fmt.Errorf("find try %d: %w", id, err)
	}
	return try, nil
}

// landIn is land through tx, which its caller commits, of try, which the
// caller has locked (lockTry): the payment event worker lands a try in the
// transaction that applies the event. What the provider said is kept whether or not the
// customer is refused for it, so a refusal is not an error of the
// transaction's: it is answered beside it. A try staff charged is landed as
// theirs, whoever lands it (chargedBy).
func (s *Service) landIn(ctx context.Context, tx *gorm.DB, by audit.Actor, try models.PaymentTry,
	res provider.Result,
) (out *Outcome, refusal, err error) {
	if staff, ok := chargedBy(try); ok {
		by = staff
	}
	// What the provider kept of a payment the try became already, which it
	// may say only now: a bank payment's fee once the bank has answered, or
	// any payment's in an event that came after the customer's return.
	if err := s.keepKept(ctx, tx, try, res); err != nil {
		return nil, nil, err
	}
	// A bank payment still clearing is a payment already, whose try waits for
	// the bank's answer: it clears or comes back (settleBank).
	if try.Status == models.TryProcessing && try.PaymentID != nil {
		return s.settleBank(ctx, tx, try, res)
	}
	late := try.Settled() && try.PaymentID == nil && res.Status == provider.Succeeded
	if try.Settled() && !late {
		out, err := s.settled(ctx, tx, try)
		if _, ok := apierr.As(err); ok {
			return nil, err, nil
		}
		return out, nil, err
	}
	now := s.now()
	try.ProviderPayment, try.UpdatedAt = utils.Truncate(res.ID, 255), now
	if res.PayerEmail != "" {
		// Whose account it was, once the provider says: the payment the try
		// becomes keeps it (made), and a try that fails still says it.
		try.PayerEmail = utils.Truncate(res.PayerEmail, 255)
	}
	if late {
		out, err := s.collectLate(ctx, tx, by, try, res)
		return out, nil, err
	}
	switch res.Status {
	case provider.Succeeded:
		f, err := s.collect(ctx, tx, by, &try, res)
		if err != nil {
			return nil, nil, err
		}
		if err := s.autopayLanded(ctx, tx, try); err != nil {
			return nil, nil, err
		}
		return &Outcome{Try: try, Payment: f}, nil, nil
	case provider.Processing:
		// A bank payment is under way once the provider has asked the bank
		// for it, and takes days to clear: it is a payment from then on,
		// pending until the bank confirms it (begin). A card the provider is
		// still working on is nothing yet.
		if try.Method == models.MethodBankAccount {
			f, err := s.begin(ctx, tx, by, &try, res)
			if err != nil {
				return nil, nil, err
			}
			if err := s.autopayLanded(ctx, tx, try); err != nil {
				return nil, nil, err
			}
			return &Outcome{Try: try, Payment: f}, nil, nil
		}
		try.Status = models.TryProcessing
		out = &Outcome{Try: try}
	case provider.RequiresAction:
		if try.Autopay {
			// Nobody is there to approve a payment autopay makes, which the
			// provider is asked never to leave waiting: one that waits all
			// the same is declined, as the bank wanting the customer.
			try.Status, try.FailureCode = models.TryFailed, provider.CodeAuthenticationRequired
			refusal = declined(try)
			break
		}
		try.Status = models.TryRequiresAction
		if res.ApproveURL != "" {
			// Approved on the provider's own page, as a PayPal payment is,
			// which the browser goes to, and comes back from to the address
			// the try was made with. The page's address goes to the browser
			// alone: it is neither kept nor logged.
			refusal = apierr.PaymentRequiresAction("PayPal opens, to approve this payment.").
				WithDetails(map[string]any{"approve_url": res.ApproveURL, "reference": try.Reference})
			break
		}
		refusal = apierr.PaymentRequiresAction("Your bank wants you to approve this payment.").
			WithDetails(map[string]any{"client_secret": res.ClientSecret, "reference": try.Reference})
	case provider.Failed, provider.Canceled:
		try.Status = models.TryFailed
		if res.Status == provider.Canceled {
			try.Status = models.TryCanceled
		}
		try.FailureCode = utils.Truncate(res.FailureCode, 64)
		try.FailureMessage = utils.Truncate(res.FailureMessage, 500)
		refusal = declined(try)
	default:
		return nil, nil, fmt.Errorf("try %d: the provider answered %q, which is no state of a payment", try.ID, res.Status)
	}
	if err := keep(ctx, tx, try); err != nil {
		return nil, nil, err
	}
	if err := s.autopayLanded(ctx, tx, try); err != nil {
		return nil, nil, err
	}
	return out, refusal, nil
}

// keptOf is what the provider kept of the payment try became, as res says
// it, and the currency it kept it in: none until the provider says. A fee
// said without its currency is in the try's.
func keptOf(try models.PaymentTry, res provider.Result) (*int64, string) {
	if res.ProviderFee == nil {
		return nil, ""
	}
	fee, currency := *res.ProviderFee, strings.ToUpper(res.ProviderFeeCurrency)
	if currency == "" {
		currency = try.Currency
	}
	return &fee, utils.Truncate(currency, 3)
}

// keepKept keeps what the provider kept of the payment try became, as res
// says it, through tx, for a payment made before the provider said: one
// that has its fee already keeps it, as a provider's fee for a payment is
// what it was when the money moved, and a try that became no payment has
// nothing to keep it on.
func (s *Service) keepKept(ctx context.Context, tx *gorm.DB, try models.PaymentTry, res provider.Result) error {
	fee, currency := keptOf(try, res)
	if fee == nil || try.PaymentID == nil {
		return nil
	}
	if err := tx.WithContext(ctx).Model(&models.Payment{}).Where("id = ? AND provider_fee IS NULL", *try.PaymentID).
		Updates(map[string]any{"provider_fee": *fee, "provider_fee_currency": currency, "updated_at": s.now()}).
		Error; err != nil {
		return fmt.Errorf("keep what the provider kept of the payment try %d became: %w", try.ID, err)
	}
	return nil
}

// keep writes try's state, and what the provider said of it, through tx.
func keep(ctx context.Context, tx *gorm.DB, try models.PaymentTry) error {
	if err := tx.WithContext(ctx).Model(&models.PaymentTry{}).Where("id = ?", try.ID).Updates(map[string]any{
		"status": try.Status, "provider_payment": try.ProviderPayment, "failure_code": try.FailureCode,
		"failure_message": try.FailureMessage, "payment_id": try.PaymentID, "updated_at": try.UpdatedAt,
		"payer_email": try.PayerEmail,
	}).Error; err != nil {
		return fmt.Errorf("keep what came of try %d: %w", try.ID, err)
	}
	return nil
}

// settled is what a try that has had its outcome answers, read through tx:
// the payment it became, or its refusal again, as for a bank payment that
// came back, which is a payment that failed.
func (s *Service) settled(ctx context.Context, tx *gorm.DB, try models.PaymentTry) (*Outcome, error) {
	if try.PaymentID == nil || try.Status == models.TryFailed || try.Status == models.TryCanceled {
		return nil, declined(try)
	}
	var p models.Payment
	if err := tx.WithContext(ctx).Take(&p, *try.PaymentID).Error; err != nil {
		return nil, fmt.Errorf("find the payment try %d became: %w", try.ID, err)
	}
	f, err := s.with(ctx, tx, p)
	if err != nil {
		return nil, err
	}
	return &Outcome{Try: try, Payment: f}, nil
}

// declined is the refusal of a try the provider failed or called off, in the
// bank's words as the provider gave them, with the provider's code for the
// page to say it plainly, and the try's reference. Nothing was charged. A
// payment the bank, or PayPal, wants the customer to approve, which only a
// payment made with nobody there is refused for, is said in BillCycle's own
// words, to staff: the provider words that one for its developers ("ask
// them to return to your application").
func declined(try models.PaymentTry) error {
	said := apierr.Phrase(strings.TrimSpace(try.FailureMessage))
	switch {
	case try.FailureCode == provider.CodeAuthenticationRequired && try.Method == models.MethodPayPal:
		said = "PayPal wants the customer to approve this payment themselves."
	case try.FailureCode == provider.CodeAuthenticationRequired:
		said = "The bank wants the customer to approve this payment themselves."
	case said == "" && try.Status == models.TryCanceled:
		said = "The payment was called off."
	case said == "" && try.Method == models.MethodBankAccount:
		said = "Your bank returned the payment."
	case said == "" && try.Method == models.MethodPayPal:
		said = "PayPal declined the payment."
	case said == "":
		said = "Your card was declined."
	}
	return apierr.PaymentFailed("%s Nothing was charged.", said).
		WithDetails(map[string]any{"code": try.FailureCode, "reference": try.Reference})
}

// collect makes a payment of try, which the provider took, through tx: its
// number, what it paid of the invoices the try was for, the trail, the
// receipt emailed to every address the customer's invoices go to, and the
// try marked as having become it.
//
// Each invoice is paid what the try was for of it, up to what can still be
// paid of it now (lockedFor): one paid some other way since the customer
// chose it, or voided, takes less or nothing, and what no invoice takes
// stays on the payment as the customer's account credit, and is logged
// (made, detailsOf). The receipt says so, and goes even when no invoice took
// any of it.
func (s *Service) collect(ctx context.Context, tx *gorm.DB, by audit.Actor, try *models.PaymentTry,
	res provider.Result,
) (*Found, error) {
	m, err := s.made(ctx, tx, try, res, models.PaymentSucceeded)
	if err != nil {
		return nil, err
	}
	paid, err := pay(ctx, tx, m.p, m.invs, m.shares, m.now)
	if err != nil {
		return nil, err
	}
	details := s.detailsOf(m, paid)
	details["fee"], details["card"] = m.p.Fee, m.p.CardBrand
	if err := audit.Record(ctx, tx, m.now, audit.Event{
		Actor: by, Action: ActionPaidOnline, About: audit.Payment(m.p.ID, m.c.ID), Details: details,
	}); err != nil {
		return nil, err
	}
	if err := s.mailReceipt(ctx, tx, m.p, m.c, m.invs, m.shares); err != nil {
		return nil, err
	}
	try.Status, try.PaymentID = models.TrySucceeded, &m.p.ID
	if err := keep(ctx, tx, *try); err != nil {
		return nil, err
	}
	return s.readBack(ctx, tx, m.p.ID)
}

// collectLate is collect of try, which had ended without a payment, and which
// the provider now says went through, with what it said of it kept: one
// declined, which its customer then paid at the provider all the same, or one
// autopay gave up on when the provider never answered it (readyTry), though it
// had taken the money. The money is the customer's whatever BillCycle was
// told first, so it pays what the invoices the try was for still owe, and what
// they do not, all of it when another payment paid them meanwhile, is kept as
// the customer's account credit, with the receipt. It is logged as a warning,
// by the reference the provider knows the try by, for staff to look into: the
// customer may have paid twice.
//
// The try has become the payment, and says nothing more of a decline. One
// given up is still none of the tries autopay counts at its invoice, as the
// one made in its place has its number, and keeps the mark of that
// (codeUnanswered); and autopay's bookkeeping is left as it was, whichever
// try it is: the invoice, once it is paid, is tried no more.
func (s *Service) collectLate(ctx context.Context, tx *gorm.DB, by audit.Actor, try models.PaymentTry,
	res provider.Result,
) (*Outcome, error) {
	ended, code := try.Status, try.FailureCode
	if code != codeUnanswered {
		try.FailureCode = ""
	}
	try.FailureMessage = ""
	f, err := s.collect(ctx, tx, by, &try, res)
	if err != nil {
		return nil, err
	}
	s.log.Warn("a try that had ended went through at the payment provider all the same, and is collected",
		"try", try.ID, "reference", try.Reference, "ended", ended, "code", code, "payment", f.Payment.Number)
	return &Outcome{Try: try, Payment: f}, nil
}

// making is a payment online as it is made of a try (made): whose it is, the
// payment as written, the invoices it goes to, locked, with what each takes,
// when it was made, and whether staff charged it.
type making struct {
	c       models.Customer
	p       models.Payment
	invs    []models.Invoice
	shares  []Apply
	now     time.Time
	charged bool
	through string
}

// made writes the payment of try with status, through tx, as the provider
// took it or started taking it: its number, the day, what it was paid with,
// as the provider names it, and who charged it, for a try staff charged; and
// finds the invoices it goes to, locked, with what each takes (lockedFor),
// which its caller writes.
//
// What the payment is, and what it carried as a fee, is the try's, which the
// server worked out, and never what the provider says it took; a difference
// is logged loudly, as it can only be a mistake.
func (s *Service) made(ctx context.Context, tx *gorm.DB, try *models.PaymentTry, res provider.Result,
	status string,
) (making, error) {
	var m making
	if res.Amount != try.Gross() || !strings.EqualFold(res.Currency, try.Currency) {
		s.log.Error("payment provider took another amount than was asked", "try", try.ID,
			"asked", try.Gross(), "currency", try.Currency, "took", res.Amount, "took_currency", res.Currency)
	}
	if err := tx.WithContext(ctx).Take(&m.c, try.CustomerID).Error; err != nil {
		return m, fmt.Errorf("find the customer of try %d: %w", try.ID, err)
	}
	var err error
	if m.invs, m.shares, err = lockedFor(ctx, tx, *try); err != nil {
		return m, err
	}
	n, err := s.counters.Issue(ctx, tx, models.CounterPayment)
	if err != nil {
		return m, err
	}
	m.now = s.now()
	m.p = models.Payment{
		Number: n.Text, CustomerID: m.c.ID, Status: status, Method: try.Method, Amount: try.Amount,
		Fee: try.Fee, FeeRate: try.FeeRate, FeeFixed: try.FeeFixed, Currency: try.Currency, ReceivedOn: s.Today(),
		Provider: try.Provider, ProviderPayment: try.ProviderPayment, RecordedBy: try.ChargedBy,
		Unapplied: try.Amount - sumOf(m.shares), CreatedAt: m.now, UpdatedAt: m.now, Autopay: try.Autopay,
		PayerEmail: try.PayerEmail, ProviderCharge: utils.Truncate(res.ChargeID, 255),
	}
	m.p.ProviderFee, m.p.ProviderFeeCurrency = keptOf(*try, res)
	m.charged, m.through = try.ChargedBy != "", try.Through
	if res.Card != nil {
		m.p.CardBrand, m.p.Last4 = utils.Truncate(res.Card.Brand, 32), utils.Truncate(res.Card.Last4, 4)
	}
	if res.Bank != nil {
		m.p.BankName, m.p.Last4 = utils.Truncate(res.Bank.Name, 100), utils.Truncate(res.Bank.Last4, 4)
	}
	// A bank payment heard of first once it has gone through, its start
	// missed, cleared as it was made.
	if status == models.PaymentSucceeded && try.Method == models.MethodBankAccount {
		m.p.ClearedOn, m.p.ClearedAt = m.p.ReceivedOn, &m.now
	}
	if err := tx.WithContext(ctx).Create(&m.p).Error; err != nil {
		return m, fmt.Errorf("record the payment: %w", err)
	}
	return m, nil
}

// detailsOf is what the trail says of the payment m made, given what it
// says of each invoice: the payment, whose it is, its money and what it was
// paid with, whether staff charged it rather than the customer paying it,
// whether autopay did, where the customer paid from (through: an invoice's
// emailed link or the portal), and what of it went to no invoice, which
// stays on the payment as the customer's account credit
// (models.Payment.Unapplied). Money that went to none is logged too, as it
// means an invoice was paid twice over.
func (s *Service) detailsOf(m making, invoices []map[string]any) map[string]any {
	applied := sumOf(m.shares)
	out := map[string]any{
		"number": m.p.Number, "customer": m.c.Name, "amount": m.p.Amount, "currency": m.p.Currency,
		"method": m.p.Method, "last4": m.p.Last4, "invoices": invoices,
	}
	if m.charged {
		out["charged"] = true
	}
	if m.p.Autopay {
		out["autopay"] = true
	}
	if m.through != "" {
		out["through"] = m.through
	}
	if applied < m.p.Amount {
		out["unapplied"] = m.p.Amount - applied
		s.log.Warn("money paid online went to no invoice, and is kept as account credit", "payment", m.p.Number,
			"unapplied", m.p.Amount-applied, "currency", m.p.Currency)
	}
	return out
}

// readBack is the payment with id, read back through tx, as Record reads
// one, for the answer to be what the payment's pages say.
func (s *Service) readBack(ctx context.Context, tx *gorm.DB, id uint64) (*Found, error) {
	var kept models.Payment
	if err := tx.WithContext(ctx).Take(&kept, id).Error; err != nil {
		return nil, fmt.Errorf("read back the payment: %w", err)
	}
	return s.with(ctx, tx, kept)
}

// lockedFor is the invoices try was for that can still be paid something,
// locked for the rest of tx, in the order the try shared itself between them,
// with what each takes: what the try was for of it, up to what can be paid of
// it now (models.Invoice.Payable), which leaves out what a bank payment still
// clearing brings it.
func lockedFor(ctx context.Context, tx *gorm.DB, try models.PaymentTry) ([]models.Invoice, []Apply, error) {
	var rows []models.PaymentTryInvoice
	if err := tx.WithContext(ctx).Where("try_id = ?", try.ID).Order("id").Find(&rows).Error; err != nil {
		return nil, nil, fmt.Errorf("read what try %d was for: %w", try.ID, err)
	}
	ids := make([]uint64, len(rows))
	for i, r := range rows {
		ids[i] = r.InvoiceID
	}
	var found []models.Invoice
	if len(ids) > 0 {
		if err := db.LockForUpdate(tx.WithContext(ctx)).Where("id IN ?", ids).Order("id").Find(&found).Error; err != nil {
			return nil, nil, fmt.Errorf("find the invoices try %d was for: %w", try.ID, err)
		}
	}
	byID := make(map[uint64]models.Invoice, len(found))
	for _, inv := range found {
		byID[inv.ID] = inv
	}
	var invs []models.Invoice
	var shares []Apply
	for _, r := range rows {
		inv, ok := byID[r.InvoiceID]
		if !ok || inv.Status != models.InvoiceDue {
			continue
		}
		if share := min(r.Amount, inv.Payable()); share > 0 {
			invs = append(invs, inv)
			shares = append(shares, Apply{Number: numberOf(inv), Amount: share})
		}
	}
	return invs, shares, nil
}
