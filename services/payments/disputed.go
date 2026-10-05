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
	"encoding/json"
	"fmt"
	"time"

	"github.com/billcycle/billcycle/models"
)

// Disputed is a payment the card holder's bank disputed, or whose payer
// asked PayPal for it back, as Home lists it for staff to answer at the
// provider: its number, whose it is, what was charged, who took it, and when
// the provider told BillCycle of the dispute.
type Disputed struct {
	Number   string
	Slug     string
	Customer string
	Currency string
	// Amount is what was charged, the card or PayPal fee with it: a dispute
	// asks for the whole charge back.
	Amount     int64
	Provider   string
	DisputedAt time.Time
}

// disputedRow is a Disputed as the query reads it, the charge in its two
// parts.
type disputedRow struct {
	Number     string
	Slug       string
	Customer   string
	Currency   string
	Amount     int64
	Fee        int64
	Provider   string
	DisputedAt time.Time
}

// Disputed lists the payments whose disputes arrived at since or later and
// are disputed still, the latest dispute first. They are found from the
// trail's entries (applyDispute), which say when each dispute came, as the
// payment itself does not. A payment disputed twice, as one is when an
// inquiry closes and a chargeback of the same charge follows, is listed
// once, by its latest dispute.
func (s *Service) Disputed(ctx context.Context, since time.Time) ([]Disputed, error) {
	var rows []disputedRow
	if err := s.db.WithContext(ctx).Table("activity").
		Select("payments.number, customers.slug, customers.name AS customer, payments.currency, payments.amount, "+
			"payments.fee, payments.provider, activity.occurred_at AS disputed_at").
		Joins("JOIN payments ON payments.id = activity.subject_id").
		Joins("JOIN customers ON customers.id = payments.customer_id").
		Where("activity.action = ? AND activity.subject_kind = ? AND activity.occurred_at >= ? AND payments.status = ?",
			ActionDisputed, models.SubjectPayment, since.UTC(), models.PaymentDisputed).
		Order("activity.occurred_at DESC").Order("activity.id DESC").
		Scan(&rows).Error; err != nil {
		return nil, fmt.Errorf("find the payments disputed lately: %w", err)
	}
	out, listed := make([]Disputed, 0, len(rows)), map[string]bool{}
	for _, r := range rows {
		if listed[r.Number] {
			continue
		}
		listed[r.Number] = true
		out = append(out, Disputed{
			Number: r.Number, Slug: r.Slug, Customer: r.Customer, Currency: r.Currency, Amount: r.Amount + r.Fee,
			Provider: r.Provider, DisputedAt: r.DisputedAt.UTC(),
		})
	}
	return out, nil
}

// LostDispute is a payment whose dispute was lost, as Home lists it for staff
// to follow up, the invoices it paid owed again: its number, whose it is,
// what the dispute took back, the provider it came through, and the day the
// loss was recorded on, where the business is, as YYYY-MM-DD.
type LostDispute struct {
	Number   string
	Slug     string
	Customer string
	Currency string
	Amount   int64
	Provider string
	LostOn   string
}

// LostDisputes lists the payments whose disputes were lost on the day since,
// as YYYY-MM-DD where the business is, or later, the latest first. They are
// found from the refunds the disputes made (disputeLost), by the day each
// was made on, as Home counts its days, and not by the moment it was
// written: a refund an import brought in was written as it came, whatever
// day it was made on. A loss reversed since is money that came back, which
// Home tells of apart (DisputeNotes), and is not listed.
func (s *Service) LostDisputes(ctx context.Context, since string) ([]LostDispute, error) {
	rows := []LostDispute{}
	if err := s.db.WithContext(ctx).Table("refunds").
		Select("payments.number, customers.slug, customers.name AS customer, payments.currency, refunds.amount, "+
			"payments.provider, refunds.refunded_on AS lost_on").
		Joins("JOIN payments ON payments.id = refunds.payment_id").
		Joins("JOIN customers ON customers.id = payments.customer_id").
		Where("refunds.reason = ? AND refunds.refunded_on >= ? AND refunds.reversed_on = ?",
			models.RefundDisputeLost, since, "").
		Order("refunds.refunded_on DESC").Order("refunds.id DESC").
		Scan(&rows).Error; err != nil {
		return nil, fmt.Errorf("find the disputes lost lately: %w", err)
	}
	return rows, nil
}

// The kinds of DisputeNote: a lost dispute reversed, whose money BillCycle
// put back on the payment and its invoices, or left to staff to record by
// hand as its invoices changed since; a dispute lost for more than was left
// of the payment, which staff check at the provider, as it usually gives
// back what was refunded before; and one lost in a currency other than the
// payment's.
const (
	NoteReversed       = "reversed"
	NoteReversedByHand = "reversed_by_hand"
	NoteOver           = "over"
	NoteCurrency       = "currency"
)

// DisputeNote is what a dispute's end told staff to look into, as Home lists
// it: its Kind, the payment's number and whose it is, the provider it came
// through, when the provider told of it, and an amount: what came back of a
// lost dispute reversed, what BillCycle recorded lost of a dispute lost for
// more than was left of the payment, all that was left, and the whole of
// one lost in another currency, in Currency.
type DisputeNote struct {
	Kind     string
	Number   string
	Slug     string
	Customer string
	Currency string
	Amount   int64
	Provider string
	At       time.Time
}

// DisputeNotes lists what disputes' ends told staff to look into at since or
// later, the latest first. They are found from the trail's entries
// (lossReversed, noteLoss), whose details hold what each says, while each
// is the last word on its dispute (lastWord): a note a later entry about the
// same dispute takes the place of, as a late win does a loss's, is left
// out.
func (s *Service) DisputeNotes(ctx context.Context, since time.Time) ([]DisputeNote, error) {
	var rows []struct {
		PaymentID uint64
		Action    string
		Number    string
		Slug      string
		Customer  string
		Provider  string
		Details   string
		At        time.Time
	}
	if err := s.db.WithContext(ctx).Table("activity").
		Select("activity.subject_id AS payment_id, activity.action, payments.number, customers.slug, "+
			"customers.name AS customer, payments.provider, activity.details, activity.occurred_at AS at").
		Joins("JOIN payments ON payments.id = activity.subject_id").
		Joins("JOIN customers ON customers.id = payments.customer_id").
		Where("activity.action IN ? AND activity.subject_kind = ? AND activity.occurred_at >= ?", disputeWords,
			models.SubjectPayment, since.UTC()).
		Order("activity.occurred_at DESC").Order("activity.id DESC").
		Scan(&rows).Error; err != nil {
		return nil, fmt.Errorf("find what disputes told staff to look into lately: %w", err)
	}
	type about struct {
		payment uint64
		dispute string
	}
	out, heard := make([]DisputeNote, 0, len(rows)), map[about]bool{}
	for _, r := range rows {
		of, w := disputeSaid(r.Action, r.Details)
		if w.action == "" || heard[about{r.PaymentID, of}] {
			continue
		}
		heard[about{r.PaymentID, of}] = true
		// The details are what lossReversed and noteLoss wrote, which always
		// read back; one that did not would show as nothing came of it.
		var said struct {
			Amount   int64  `json:"amount"`
			Left     int64  `json:"left"`
			Currency string `json:"currency"`
		}
		_ = json.Unmarshal([]byte(r.Details), &said)
		n := DisputeNote{
			Number: r.Number, Slug: r.Slug, Customer: r.Customer, Currency: said.Currency, Amount: said.Amount,
			Provider: r.Provider, At: r.At.UTC(),
		}
		switch {
		case r.Action == ActionDisputeOver:
			n.Kind, n.Amount = NoteOver, said.Left
		case r.Action == ActionDisputeCurrency:
			n.Kind = NoteCurrency
		case r.Action != ActionDisputeReversed:
			continue
		case w.settled:
			n.Kind = NoteReversed
		default:
			n.Kind = NoteReversedByHand
		}
		out = append(out, n)
	}
	return out, nil
}
