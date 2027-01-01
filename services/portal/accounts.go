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

	"gorm.io/gorm"

	"github.com/billcycle/billcycle/apierr"
	"github.com/billcycle/billcycle/db"
	"github.com/billcycle/billcycle/models"
	"github.com/billcycle/billcycle/services/people"
)

// Accounts are the customers the person signed in as p may sign in for, by
// name, each with their place there: what Choose an account and the
// switcher list. A person keeps the books of several customers with one
// sign-in, and each customer added them on its own. Staff viewing the portal
// as somebody see the one customer viewed: the view is of it alone.
func (s *Service) Accounts(ctx context.Context, p *Principal) ([]Account, error) {
	if p.Viewing() {
		return []Account{{Customer: p.Customer, Member: p.Member}}, nil
	}
	all, _, err := signable(ctx, s.db, p.Person.ID)
	if err != nil {
		return nil, err
	}
	return all, nil
}

// About is what the portal's frame says of a session beyond who is signed
// in and for whom.
type About struct {
	// Accounts is how many customers the person may sign in for, which the
	// frame offers to switch between once there are two.
	Accounts int
	// Contact is the customer's contact, who decides what each person can
	// do there, as the No access page names them, or nil when the customer
	// has none.
	Contact *models.Person
}

// About is what the frame says of the session p beyond who and for whom.
func (s *Service) About(ctx context.Context, p *Principal) (*About, error) {
	all, err := s.Accounts(ctx, p)
	if err != nil {
		return nil, err
	}
	out := &About{Accounts: len(all)}
	contact, err := people.ContactOf(ctx, s.db, p.Customer.ID)
	if err != nil {
		return nil, err
	}
	if contact != nil {
		out.Contact = &contact.Person
	}
	return out, nil
}

// Switch opens the portal of the customer whose address name is slug, one
// the person signed in as p may sign in for, in the session they have: their
// sign-in is theirs whichever customer is open. It notes the visit there,
// and the session lasts from now as using it does (lasting), and answers
// who is signed in, for the customer now open. Any other customer is not
// found, whether there is one or not; staff viewing the portal find none
// but the one viewed.
func (s *Service) Switch(ctx context.Context, p *Principal, slug string) (*Principal, error) {
	all, err := s.Accounts(ctx, p)
	if err != nil {
		return nil, err
	}
	var to *Account
	for i := range all {
		if all[i].Customer.Slug == slug {
			to = &all[i]
		}
	}
	switch {
	case to == nil:
		return nil, apierr.NotFound("You don't sign in for that customer.")
	case to.Customer.ID == p.Customer.ID:
		return p, nil
	}
	now := s.now()
	expires := now.Add(s.lasting(p.Session.Remember))
	err = db.WithTx(ctx, s.db, db.DefaultRetries, func(tx *gorm.DB) error {
		res := tx.WithContext(ctx).Model(&models.PortalSession{}).Where("id = ?", p.Session.ID).
			Updates(map[string]any{"customer_id": to.Customer.ID, "last_seen_at": now, "expires_at": expires})
		switch {
		case res.Error != nil:
			return fmt.Errorf("open the other customer: %w", res.Error)
		case res.RowsAffected == 0:
			// Signed out of meanwhile, on another device.
			return apierr.Unauthorized("Sign in to go on.")
		}
		return visited(ctx, tx, &to.Member, now)
	})
	if err != nil {
		return nil, err
	}
	sess := p.Session
	sess.CustomerID, sess.LastSeenAt, sess.ExpiresAt = to.Customer.ID, now, expires
	s.log.Info("switched customers in the portal", "from", p.Customer.Slug, "to", to.Customer.Slug,
		"person", p.Person.ID)
	return &Principal{Person: p.Person, Member: to.Member, Customer: to.Customer, Session: sess}, nil
}
