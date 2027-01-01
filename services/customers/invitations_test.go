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
	"slices"
	"strings"
	"testing"
	"time"

	"gorm.io/gorm"

	"github.com/billcycle/billcycle/apierr"
	"github.com/billcycle/billcycle/models"
	"github.com/billcycle/billcycle/services/audit"
	"github.com/billcycle/billcycle/services/customers"
	"github.com/billcycle/billcycle/testsupport"
)

// stopping invites as inviter does, until the invitation after the first
// n, which fails.
type stopping struct {
	inviter
	n int
}

func (s *stopping) Invite(ctx context.Context, tx *gorm.DB, by audit.Actor, c *models.Customer, now time.Time) error {
	if len(s.got) == s.n {
		return errors.New("the outbox is full")
	}
	return s.inviter.Invite(ctx, tx, by, c, now)
}

// neverInvited is a world of five customers, through inv: Alder Dental Care
// and juniper Ridge never invited to the portal; Birchwood Books whose
// contact visited it, Harbor Dental whose contact was invited, and Old Mill
// Bakery archived.
func neverInvited(t *testing.T, inv customers.Inviter) *world {
	t.Helper()
	w := newInvitingWorld(t, inv)
	several(t, w, "Alder Dental Care", "Birchwood Books", "Harbor Dental", "juniper Ridge", "Old Mill Bakery")
	at := now.Add(-time.Hour)
	for name, column := range map[string]string{"Birchwood Books": "visited_at", "Harbor Dental": "invited_at"} {
		of := w.db.Model(&models.Customer{}).Select("id").Where("name = ?", name)
		if err := w.db.Model(&models.Membership{}).Where("customer_id IN (?)", of).Update(column, at).Error; err != nil {
			t.Fatal(err)
		}
	}
	return w
}

// invitedAt are the customers whose contact the database says was invited
// at the world's clock, by name.
func (w *world) invitedAt(t *testing.T) []string {
	t.Helper()
	var out []string
	if err := w.db.Model(&models.Customer{}).Where("id IN (?)", w.db.Model(&models.Membership{}).Select("customer_id").
		Where("invited_at = ?", w.clock)).Order("name_key").Pluck("name", &out).Error; err != nil {
		t.Fatal(err)
	}
	return out
}

// Invite them to the portal invites every customer on the list, as its
// filters have it, by name: the contact of each one never invited, on the
// lists, that the search finds. Once they have been, the list holds nobody,
// and the same count is refused as a list that has changed.
func TestInvitingEveryCustomerOnTheList(t *testing.T) {
	never := customers.ListOptions{Portal: models.PortalNever}
	tests := []struct {
		name  string
		o     customers.ListOptions
		shown int64
		want  []string
	}{
		{"never signed in", never, 2, []string{"Alder Dental Care", "juniper Ridge"}},
		{"found by a search", customers.ListOptions{Portal: models.PortalNever, Query: "dental"}, 1,
			[]string{"Alder Dental Care"}},
		{"off autopay", customers.ListOptions{Portal: models.PortalNever, Autopay: customers.AutopayOff}, 2,
			[]string{"Alder Dental Care", "juniper Ridge"}},
		{"sorted otherwise, a page in", customers.ListOptions{Portal: models.PortalNever, Sort: customers.SortNewest,
			Limit: 1, Offset: 1}, 2, []string{"Alder Dental Care", "juniper Ridge"}},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			inv := &inviter{}
			w := neverInvited(t, inv)
			w.clock = now.Add(time.Hour)
			n, err := w.svc.InviteAll(t.Context(), sam, tt.o, tt.shown)
			if err != nil || n != len(tt.want) {
				t.Fatalf("InviteAll = %d, %v, want %d", n, err, len(tt.want))
			}
			var got []string
			for _, name := range tt.want {
				email := strings.ToLower(strings.ReplaceAll(name, " ", "."))
				got = append(got, "Sam Ortiz invited "+email+"@example.com of "+strings.ReplaceAll(strings.ToLower(name),
					" ", "-"))
			}
			if !slices.Equal(inv.got, got) {
				t.Errorf("invited %q, want %q", inv.got, got)
			}
			if at := w.invitedAt(t); !slices.Equal(at, tt.want) {
				t.Errorf("the database has %q invited, want %q", at, tt.want)
			}
			_, err = w.svc.InviteAll(t.Context(), sam, tt.o, tt.shown)
			if e, _ := refusal(t, err); e.Code != apierr.CodeConflict ||
				e.Message != "The list has changed: no customers now. Look again." {
				t.Errorf("InviteAll again = %v", err)
			}
		})
	}
}

// Nobody is invited when the list holds another number than it showed, as
// staff agreed to so many emails; nor from a list of customers who may
// have been invited already, or of the archived, who cannot sign in; nor
// from a list of nobody, or one the list itself refuses.
func TestInviteAllRefuses(t *testing.T) {
	tests := []struct {
		name         string
		o            customers.ListOptions
		shown        int64
		code         apierr.Code
		field        string
		wantContains string
	}{
		{"a list grown", customers.ListOptions{Portal: models.PortalNever}, 1, apierr.CodeConflict, "",
			"The list has changed: 2 customers now. Look again."},
		{"a list shrunk to one", customers.ListOptions{Portal: models.PortalNever, Query: "dental"}, 2,
			apierr.CodeConflict, "", "The list has changed: 1 customer now. Look again."},
		{"those invited", customers.ListOptions{Portal: models.PortalInvited}, 1, apierr.CodeValidation, "portal",
			"Only the customers who never signed in are invited all at once: filter the list by Never signed in."},
		{"any portal use", customers.ListOptions{}, 4, apierr.CodeValidation, "portal", "never signed in"},
		{"the archived", customers.ListOptions{Status: customers.StatusArchived, Portal: models.PortalNever}, 1,
			apierr.CodeValidation, "status", "Archived customers cannot sign in to the portal."},
		{"nobody", customers.ListOptions{Portal: models.PortalNever, Query: "nobody"}, 0, apierr.CodeValidation, "",
			"There is nobody on the list to invite."},
		{"a tab there is not", customers.ListOptions{Status: "late", Portal: models.PortalNever}, 2,
			apierr.CodeValidation, "", `There is no status "late"`},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			inv := &inviter{}
			w := neverInvited(t, inv)
			before := w.snapshot(t)
			n, err := w.svc.InviteAll(t.Context(), sam, tt.o, tt.shown)
			e, field := refusal(t, err)
			if n != 0 || e.Code != tt.code || field != tt.field || !strings.Contains(e.Message, tt.wantContains) {
				t.Errorf("InviteAll = %d, %v (%q), want %s %q", n, err, field, tt.code, tt.wantContains)
			}
			if len(inv.got) != 0 || w.snapshot(t) != before {
				t.Errorf("invited %q, or changed what was there", inv.got)
			}
		})
	}
}

// The invitations go together or not at all: one that fails takes back
// those before it, and so does a service with nothing to send them with, or
// a read of the list that fails.
func TestInviteAllGoesTogether(t *testing.T) {
	tests := []struct {
		name  string
		inv   customers.Inviter
		fault *testsupport.Fault
		want  string
	}{
		{"the second invitation failing", &stopping{n: 1}, nil, "the outbox is full"},
		{"no inviter", nil, nil, "invite the customers: the service has no inviter"},
		{"holding the customers", &inviter{}, &testsupport.Fault{Op: testsupport.Query, Table: "customers"},
			"hold the customers to invite"},
		{"reading the customers", &inviter{}, &testsupport.Fault{Op: testsupport.Query, Table: "customers", After: 1},
			"read the customers to invite"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			w := neverInvited(t, tt.inv)
			w.clock = now.Add(time.Hour)
			before := w.snapshot(t)
			var (
				n   int
				err error
			)
			// A fault lasts as long as the test it is set for: here, only
			// the call.
			t.Run("failing", func(t *testing.T) {
				if tt.fault != nil {
					testsupport.Fail(t, w.db, *tt.fault)
				}
				n, err = w.svc.InviteAll(t.Context(), sam, customers.ListOptions{Portal: models.PortalNever}, 2)
			})
			if n != 0 || err == nil || !strings.Contains(err.Error(), tt.want) {
				t.Fatalf("InviteAll = %d, %v, want %q", n, err, tt.want)
			}
			if w.snapshot(t) != before {
				t.Error("the invitations that went were kept")
			}
		})
	}
}
