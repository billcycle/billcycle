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

package portal

import (
	"context"
	"fmt"
	"time"

	"gorm.io/gorm"

	"github.com/billcycle/billcycle/apierr"
	"github.com/billcycle/billcycle/db"
	"github.com/billcycle/billcycle/models"
	"github.com/billcycle/billcycle/services/audit"
	"github.com/billcycle/billcycle/services/settings"
)

// ActionAutopayLinkSent is the trail's name for a link staff sent a
// customer's contact to turn autopay on themselves, from a subscription's
// form, on the customer's Activity with the subscription it opens.
const ActionAutopayLinkSent = "portal.autopay_link_sent"

// SendAutopayLink emails the contact of the customer whose address name is
// slug a link that signs them in to the portal and opens the page of their
// subscription whose ID is id, where they turn autopay on, as by, a member
// of staff, sends it from the subscription's form: for a customer who asks
// for autopay and would rather turn it on themselves than read a support
// code back. It answers with the address the link went to.
//
// The link is the sign-in email's in all but what it opens and says: it
// works once, as long as a sign-in link, and counts with them against the
// bound on links to one address. None is sent for a subscription that has
// ended, which autopay has nothing of to pay, to a customer archived, who
// cannot sign in, to one whose autopay is on already, or while Settings ›
// Customer portal does not let customers turn autopay on, as the page the
// link opens would refuse them. One whose autopay is paused, waiting for
// another method, may be sent one, whatever paused it.
func (s *Service) SendAutopayLink(ctx context.Context, by audit.Actor, slug string, id uint64) (string, error) {
	now := s.now()
	sent := ""
	// The link is counted once, however many times the transaction is
	// tried, as a sign-in link staff send is.
	taken := false
	err := db.WithTx(ctx, s.db, db.DefaultRetries, func(tx *gorm.DB) error {
		var c models.Customer
		if err := db.LockForUpdate(tx.WithContext(ctx)).Where("slug = ?", slug).Limit(1).Find(&c).Error; err != nil {
			return fmt.Errorf("read the customer: %w", err)
		}
		var sub models.Subscription
		if c.ID != 0 {
			if err := tx.WithContext(ctx).Where("id = ? AND customer_id = ?", id, c.ID).Limit(1).Find(&sub).
				Error; err != nil {
				return fmt.Errorf("read subscription %d: %w", id, err)
			}
		}
		switch {
		case sub.ID == 0:
			return apierr.NotFound("%s has no subscription %d.", slug, id)
		case sub.Status == models.SubscriptionEnded:
			return apierr.Conflict("%s has ended, so autopay has nothing of it to pay.", sub.Name)
		case c.Archived():
			return apierr.Conflict("%s is archived, so their contact cannot sign in to the portal. Bring them back first.",
				c.Name)
		}
		if on, err := s.autopayOn(ctx, tx, c); err != nil {
			return err
		} else if on {
			return apierr.AutopayOn("Autopay is on for %s already.", c.Name)
		}
		if !s.rules().Allows(settings.SwitchAutopay) {
			return apierr.Conflict("%s can't turn autopay on in the portal now: Settings › Customer portal does not "+
				"let customers do it.", c.Name)
		}
		m, err := contactOf(ctx, tx, &c)
		if err != nil {
			return err
		}
		if !taken {
			if !s.limits.Take("portal-link:email:"+m.Person.EmailKey, linksPerAddress, linkWindow) {
				return apierr.RateLimited("%d sign-in links have gone to %s in the last %d minutes. Wait a few minutes "+
					"before sending another.", linksPerAddress, m.Person.Email, int(linkWindow/time.Minute))
			}
			taken = true
		}
		to := &linkTo{path: fmt.Sprintf("/subscriptions/%d", sub.ID), params: map[string]any{"subscription": sub.Name}}
		if err := s.queueLink(ctx, tx, &m.Person, &c, models.SignInAutopay, by.Name, to, false, now); err != nil {
			return err
		}
		sent = m.Person.Email
		return s.invited(ctx, tx, by, &c, m, ActionAutopayLinkSent, map[string]any{"subscription": sub.Name}, now)
	})
	if err != nil {
		return "", err
	}
	s.log.Info("autopay link sent by staff", "customer", slug, "subscription", id)
	return sent, nil
}

// autopayOn reports whether customer c's autopay is on now, charging a method
// of theirs, read through tx, as the payments say (Autopay).
func (s *Service) autopayOn(ctx context.Context, tx *gorm.DB, c models.Customer) (bool, error) {
	if s.autopay == nil {
		return false, nil
	}
	charged, err := s.autopay.AutopayMethodsIn(ctx, tx, c)
	_, on := charged[c.ID]
	return on, err
}
