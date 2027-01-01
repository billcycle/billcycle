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
	"time"

	"gorm.io/gorm"

	"github.com/billcycle/billcycle/apierr"
	"github.com/billcycle/billcycle/db"
	"github.com/billcycle/billcycle/models"
	"github.com/billcycle/billcycle/services/audit"
	"github.com/billcycle/billcycle/services/payments/provider"
)

// An invoice has one payment on its way at a time, whoever makes it: the
// customer, whoever holds the invoice's link, staff, or autopay. Two made at
// once would each ask for all that is owed, and both would go through, as
// only BillCycle knows that they are for one invoice. So each looks for
// others first, with its invoices locked. One whose provider is being asked
// for the money is waited for, and the new one refused meanwhile
// (beingPaid); one left waiting, for an approval nobody has given yet, is
// called off to make way for the new one (onceClear).
const (
	// askedFor is how long a provider counts as being asked for a try's
	// money, from when it was: longer than its answer can take, 20 seconds a
	// request and three of those at the most, and no longer than a customer
	// waits who was told that the provider can't be reached, and to try again
	// in a minute. A try not answered by then was lost on its way, and keeps
	// nobody waiting: if it took money all the same, the provider's event
	// says so within moments.
	askedFor = 75 * time.Second
	// clearings is how many times over a payment has others make way for it
	// before it is refused itself, as more keep being started.
	clearings = 3
)

// codeReplaced is the failure code of a try called off to make way for
// another payment of its invoices, or as they were paid in the meantime.
const codeReplaced = "replaced"

// onItsWay is a try that has had no outcome yet, and the number of the
// invoice it is for, among those looked at.
type onItsWay struct {
	models.PaymentTry
	Invoice string `gorm:"column:invoice"`
}

// unsettled is the tries at the invoices with ids that have had no outcome
// yet, oldest first, read through tx: one is there once for each of the
// invoices it is for.
func unsettled(ctx context.Context, tx *gorm.DB, ids []uint64) ([]onItsWay, error) {
	var out []onItsWay
	if err := tx.WithContext(ctx).Model(&models.PaymentTry{}).
		Select("payment_tries.*, invoices.number AS invoice").
		Joins("JOIN payment_try_invoices ON payment_try_invoices.try_id = payment_tries.id").
		Joins("JOIN invoices ON invoices.id = payment_try_invoices.invoice_id").
		Where("invoices.id IN ? AND payment_tries.payment_id IS NULL AND payment_tries.status IN ?", ids,
			[]string{models.TryStarted, models.TryRequiresAction, models.TryProcessing}).
		Order("payment_tries.id").Order("payment_try_invoices.id").Find(&out).Error; err != nil {
		return nil, fmt.Errorf("find the payments on their way: %w", err)
	}
	return out, nil
}

// inTheWay is what keeps a payment from starting at now, among the tries at
// its invoices that have had no outcome yet: busy, the first whose provider
// is being asked for the money, which it waits for; or left, those left
// waiting, which make way for it. patience is how long it leaves others to
// themselves before that: 0 for a payment somebody is there to make, as it is
// what they want now, whatever they began before, and sweepAfter for
// autopay's, which can wait for a customer who may be approving theirs. A try
// its provider never answered (askedFor) is neither, as there is nothing of
// it to call off.
func inTheWay(tries []onItsWay, now time.Time, patience time.Duration) (busy *onItsWay, left []onItsWay) {
	for i, w := range tries {
		asked := w.Status == models.TryStarted && w.UpdatedAt.After(now.Add(-askedFor))
		switch {
		case asked || w.CreatedAt.After(now.Add(-patience)):
			return &tries[i], nil
		case w.ProviderPayment != "":
			left = append(left, w)
		}
	}
	return nil, left
}

// beingPaid refuses a payment of the invoice numbered number while another is
// on its way.
func beingPaid(number string) error {
	return apierr.Conflict("%s is being paid just now. Look again in a minute.", number)
}

// onceClear readies a payment with prepare, which writes nothing while it
// finds others left in its way, and answers those: they are called off
// (callOff), and prepare is asked again from the start, as one of them may
// turn out to have gone through, and have paid what the new one was to pay.
func (s *Service) onceClear(ctx context.Context, prepare func() (left []onItsWay, err error)) error {
	for round := 0; ; round++ {
		left, err := prepare()
		if err != nil || len(left) == 0 {
			return err
		}
		if round == clearings {
			return beingPaid(left[0].Invoice)
		}
		for _, w := range left {
			if err := s.callOff(ctx, w); err != nil {
				return err
			}
		}
	}
}

// callOff has w make way for another payment of its invoice. It is given up
// at its provider first, so that it takes no money should its customer
// approve it yet, and then here (giveUp). One that can't be given up any
// more, as it went through, and one its provider was still working on, or
// never answered for, is landed as it stands now. While the provider is
// still working on it, or can't be reached to say, the other payment is
// refused.
func (s *Service) callOff(ctx context.Context, w onItsWay) error {
	from := s.named(w.Provider)
	if !ready(from) {
		// Nothing can be asked of a provider this server takes no payments
		// through any more.
		_, err := s.giveUp(ctx, w.PaymentTry, codeReplaced)
		return err
	}
	if w.Status == models.TryRequiresAction {
		err := from.CancelPayment(ctx, w.ProviderPayment)
		if err == nil {
			_, err = s.giveUp(ctx, w.PaymentTry, codeReplaced)
			return err
		}
		if errors.Is(err, provider.ErrUnavailable) {
			return fromProvider(err)
		}
	}
	res, err := from.Payment(ctx, w.ProviderPayment)
	switch {
	case errors.Is(err, provider.ErrNotFound), err == nil && res.Status == provider.RequiresAction:
		_, err = s.giveUp(ctx, w.PaymentTry, codeReplaced)
		return err
	case err != nil:
		return fromProvider(err)
	}
	if err := s.landLeft(ctx, w.PaymentTry, res); err != nil {
		return err
	}
	if res.Status == provider.Processing {
		return apierr.Conflict("The payment provider is still working on a payment for %s. Look again later.", w.Invoice)
	}
	return nil
}

// giveUp calls off try, left waiting, with code to say why, and reports
// whether it did: not one landed since it was read, nor one whose provider is
// being asked for the money again. Nothing was charged, and a customer who
// comes back for it is told it was called off.
func (s *Service) giveUp(ctx context.Context, try models.PaymentTry, code string) (bool, error) {
	now := s.now()
	res := s.db.WithContext(ctx).Model(&models.PaymentTry{}).
		Where("id = ? AND status = ? AND payment_id IS NULL", try.ID, try.Status).
		Where("(status <> ? OR updated_at <= ?)", models.TryStarted, now.Add(-askedFor)).
		Updates(map[string]any{
			"status": models.TryCanceled, "failure_code": code, "failure_message": "", "updated_at": now,
		})
	if res.Error != nil {
		return false, fmt.Errorf("call off try %d: %w", try.ID, res.Error)
	}
	return res.RowsAffected == 1, nil
}

// landLeft lands try, which its customer left, as its provider answered it,
// with nobody there to be told: a refusal is the customer's to hear, should
// they come back, and the try keeps what the provider said all the same.
func (s *Service) landLeft(ctx context.Context, try models.PaymentTry, res provider.Result) error {
	var c models.Customer
	if err := s.db.WithContext(ctx).Take(&c, try.CustomerID).Error; err != nil {
		return fmt.Errorf("find the customer of try %d: %w", try.ID, err)
	}
	if _, err := s.land(ctx, audit.Contact(c), try.ID, res); err != nil {
		if _, ok := apierr.As(err); !ok {
			return err
		}
	}
	return nil
}

// capturing readies the PayPal try with id for PayPal to be asked for its
// money, which it takes only once asked (Complete), and answers it as it then
// stands. It counts as being asked from now on, so that no other payment of
// its invoices starts meanwhile. One that has had its outcome is settled, and
// PayPal is not to be asked: landed since it was read, called off for another
// payment, or called off here, as nothing is owed any more on what it was
// for.
func (s *Service) capturing(ctx context.Context, id uint64) (models.PaymentTry, error) {
	var try models.PaymentTry
	err := db.WithTx(ctx, s.db, db.DefaultRetries, func(tx *gorm.DB) error {
		var err error
		if try, err = lockTry(ctx, tx, id); err != nil {
			return err
		}
		if try.Settled() || try.Status == models.TryProcessing {
			return nil
		}
		_, shares, err := lockedFor(ctx, tx, try)
		if err != nil {
			return err
		}
		try.Status, try.UpdatedAt = models.TryStarted, s.now()
		if len(shares) == 0 {
			try.Status, try.FailureCode = models.TryCanceled, codeReplaced
		}
		return keep(ctx, tx, try)
	})
	return try, err
}
