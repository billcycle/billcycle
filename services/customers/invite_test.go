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
	"context"
	"errors"
	"fmt"
	"slices"
	"testing"
	"time"

	"gorm.io/gorm"

	"github.com/billcycle/billcycle/migrations"
	"github.com/billcycle/billcycle/models"
	"github.com/billcycle/billcycle/services/audit"
	"github.com/billcycle/billcycle/services/customers"
	"github.com/billcycle/billcycle/services/people"
	"github.com/billcycle/billcycle/testsupport"
)

// inviter invites as the portal does, in the transaction it is given, which
// it shows by marking the contact invited there: the customer, and the
// contact as one of its people, are only there inside the transaction that
// adds them. It writes down whom it invited, and refuses with fail.
type inviter struct {
	got  []string
	fail error
}

func (i *inviter) Invite(ctx context.Context, tx *gorm.DB, by audit.Actor, c *models.Customer, now time.Time) error {
	if i.fail != nil {
		return i.fail
	}
	m, err := people.ContactOf(ctx, tx, c.ID)
	if err != nil || m == nil {
		return fmt.Errorf("the contact of %s is %v: %w", c.Slug, m, err)
	}
	if err := tx.WithContext(ctx).Model(&m.Membership).Update("invited_at", now).Error; err != nil {
		return err
	}
	i.got = append(i.got, by.Name+" invited "+m.Person.Email+" of "+c.Slug)
	return nil
}

func (i *inviter) InvitePerson(ctx context.Context, tx *gorm.DB, by audit.Actor, c *models.Customer, m *models.Member,
	now time.Time) error {
	if i.fail != nil {
		return i.fail
	}
	if err := tx.WithContext(ctx).Model(&m.Membership).Update("invited_at", now).Error; err != nil {
		return err
	}
	i.got = append(i.got, by.Name+" invited "+m.Person.Email+" of "+c.Slug)
	return nil
}

// newInvitingWorld is a world whose service invites through inv, or through
// nothing when inv is nil.
func newInvitingWorld(t *testing.T, inv customers.Inviter) *world {
	t.Helper()
	gdb := testsupport.OpenDB(t)
	if err := migrations.Run(gdb); err != nil {
		t.Fatal(err)
	}
	w := &world{db: gdb, clock: now}
	w.svc = customers.New(gdb, oneCurrency(), customers.Options{Inviter: inv, Now: func() time.Time { return w.clock }},
		testsupport.Logger())
	return w
}

// A customer added with the invitation asked for is invited by Sam in the
// transaction that adds it; one added without it, or changed with it, is
// not.
func TestAddingACustomerInvitesTheirContact(t *testing.T) {
	inv := &inviter{}
	w := newInvitingWorld(t, inv)
	in := harbor()
	in.Invite = true
	c := w.add(t, in)
	if !slices.Equal(inv.got, []string{"Sam Ortiz invited office@harborpine.example of harbor-pine-dental"}) {
		t.Fatalf("invited %q", inv.got)
	}
	if m, err := people.ContactOf(t.Context(), w.db, c.ID); err != nil || m.Membership.InvitedAt == nil ||
		!m.Membership.InvitedAt.Equal(now) {
		t.Fatalf("the contact invited: %+v, %v", m, err)
	}

	quiet := customers.Input{Name: "Birchwood Books", Email: "books@birchwood.example"}
	w.add(t, quiet)
	in.Phone = "(207) 555-0186"
	if _, err := w.svc.Change(t.Context(), admin, c.Slug, in); err != nil {
		t.Fatal(err)
	}
	if len(inv.got) != 1 {
		t.Fatalf("invited %q", inv.got)
	}
}

// An invitation that fails, or one asked for with nothing to send it, adds
// no customer and writes nothing on the trail, for the form to be saved
// again.
func TestAnInvitationThatFailsAddsNobody(t *testing.T) {
	for name, inv := range map[string]customers.Inviter{
		"the invitation failing": &inviter{fail: errors.New("the outbox is full")},
		"no inviter":             nil,
	} {
		t.Run(name, func(t *testing.T) {
			w := newInvitingWorld(t, inv)
			in := harbor()
			in.Invite = true
			if c, err := w.svc.Add(t.Context(), sam, in); err == nil {
				t.Fatalf("added %+v", c)
			}
			var n int64
			if err := w.db.Model(&models.Customer{}).Count(&n).Error; err != nil || n != 0 || len(w.entries(t)) != 0 {
				t.Fatalf("%d customers and %d entries left, %v", n, len(w.entries(t)), err)
			}
		})
	}
}
