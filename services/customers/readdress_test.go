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
	"encoding/json"
	"errors"
	"slices"
	"strings"
	"testing"
	"time"

	"gorm.io/gorm"

	"github.com/billcycle/billcycle/apierr"
	"github.com/billcycle/billcycle/db"
	"github.com/billcycle/billcycle/models"
	"github.com/billcycle/billcycle/services/customers"
	"github.com/billcycle/billcycle/testsupport"
)

// readdress puts to in place of from among where the customer with id's
// invoices go, in a change of its own.
func (w *world) readdress(t *testing.T, id uint64, from, to string) error {
	t.Helper()
	return db.WithTx(t.Context(), w.db, db.DefaultRetries, func(tx *gorm.DB) error {
		return w.svc.Readdress(t.Context(), tx, sam, id, from, to)
	})
}

// An address the customer's invoices go to is replaced where it stands, or
// taken off when its replacement is among them already; and the trail says
// the invoice recipients changed, as the form's save would.
func TestAnAddressIsPutInPlaceOfAnother(t *testing.T) {
	tests := []struct {
		name     string
		sendTo   []string
		from, to string
		want     []string
	}{
		{"the only one", nil, "office@harborpine.example", "accounts@harborpine.example",
			[]string{"accounts@harborpine.example"}},
		{"one of several, where it stands, whatever its case",
			[]string{"office@harborpine.example", "dana@harborpine.example", "lee@harborpine.example"},
			"DANA@harborpine.example", "billing@harborpine.example",
			[]string{"office@harborpine.example", "billing@harborpine.example", "lee@harborpine.example"}},
		{"by one there already", []string{"office@harborpine.example", "dana@harborpine.example"},
			"dana@harborpine.example", "Office@HarborPine.example", []string{"office@harborpine.example"}},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			w := newWorld(t, oneCurrency())
			in := harbor()
			in.SendTo = tt.sendTo
			c := w.add(t, in)
			w.clock = now.Add(time.Hour)
			if err := w.readdress(t, c.ID, tt.from, tt.to); err != nil {
				t.Fatal(err)
			}
			got := w.stored(t, c.ID)
			if !slices.Equal(got.SendTo, tt.want) || !got.UpdatedAt.Equal(w.clock) || got.Email != "office@harborpine.example" {
				t.Fatalf("sends to %q, updated %v, contact %q", got.SendTo, got.UpdatedAt, got.Email)
			}
			entries := w.entries(t)
			last := entries[len(entries)-1]
			var details struct {
				Name   string   `json:"name"`
				Fields []string `json:"fields"`
			}
			if err := json.Unmarshal([]byte(last.Details), &details); err != nil {
				t.Fatal(err)
			}
			if last.Action != customers.ActionChanged || last.ActorName != "Sam Ortiz" || details.Name != "Harbor & Pine Dental" ||
				!slices.Equal(details.Fields, []string{"send_to"}) || last.CustomerID == nil || *last.CustomerID != c.ID {
				t.Fatalf("recorded %+v with %s", last, last.Details)
			}
		})
	}
}

// An address put in place of itself changes nothing, and records nothing.
func TestAnAddressInPlaceOfItself(t *testing.T) {
	w := newWorld(t, oneCurrency())
	c := w.add(t, harbor())
	before := len(w.entries(t))
	if err := w.readdress(t, c.ID, "office@harborpine.example", "OFFICE@harborpine.example"); err != nil {
		t.Fatal(err)
	}
	if got := w.stored(t, c.ID); !slices.Equal(got.SendTo, []string{"office@harborpine.example"}) || len(w.entries(t)) != before {
		t.Fatalf("changed: %q", got.SendTo)
	}
}

// What cannot be readdressed is refused, and leaves the customer as they
// were: an address their invoices do not go to, a customer there is none
// of, and a database that fails.
func TestAnAddressThatCannotBePutInPlace(t *testing.T) {
	tests := []struct {
		name  string
		from  string
		id    func(c *models.Customer) uint64
		fault *testsupport.Fault
		code  apierr.Code
		says  string
	}{
		{"one their invoices do not go to", "dana@harborpine.example", nil, nil, apierr.CodeConflict,
			"Harbor & Pine Dental's invoices do not go to dana@harborpine.example, so there is nothing to put in its place."},
		{"a customer there is none of", "office@harborpine.example", func(c *models.Customer) uint64 { return c.ID + 1 }, nil,
			apierr.CodeNotFound, ""},
		{"reading them", "office@harborpine.example", nil,
			&testsupport.Fault{Op: testsupport.Query, Table: "customers"}, "", "read the customer: "},
		{"changing them", "office@harborpine.example", nil,
			&testsupport.Fault{Op: testsupport.Update, Table: "customers"}, "", "change where the customer's invoices go: "},
		{"the trail", "office@harborpine.example", nil, &testsupport.Fault{Op: testsupport.Create, Table: "activity"}, "", ""},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			w := newWorld(t, oneCurrency())
			c := w.add(t, harbor())
			id := c.ID
			if tt.id != nil {
				id = tt.id(c)
			}
			if tt.fault != nil {
				testsupport.Fail(t, w.db, *tt.fault)
			}
			err := w.readdress(t, id, tt.from, "accounts@harborpine.example")
			if tt.code != "" {
				ae, ok := apierr.As(err)
				if !ok || ae.Code != tt.code || (tt.says != "" && ae.Message != tt.says) {
					t.Fatalf("err = %v, want %s saying %q", err, tt.code, tt.says)
				}
			} else if !errors.Is(err, testsupport.ErrInjected) || !strings.HasPrefix(err.Error(), tt.says) {
				t.Fatalf("err = %v, want the database's failure, saying %q", err, tt.says)
			}
			// A customer who cannot be read cannot be looked at afterwards
			// either; nothing was written before the read.
			if tt.fault != nil && tt.fault.Op == testsupport.Query {
				return
			}
			if got := w.stored(t, c.ID); !slices.Equal(got.SendTo, []string{"office@harborpine.example"}) {
				t.Fatalf("sends to %q", got.SendTo)
			}
		})
	}
}
