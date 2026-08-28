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

package earlier_test

import (
	"bytes"
	"context"
	"errors"
	"strings"
	"testing"
	"time"

	"gorm.io/gorm"

	"github.com/billcycle/billcycle/config"
	"github.com/billcycle/billcycle/migrations"
	"github.com/billcycle/billcycle/models"
	"github.com/billcycle/billcycle/services/earlier"
	"github.com/billcycle/billcycle/services/links"
	"github.com/billcycle/billcycle/services/secrets"
	"github.com/billcycle/billcycle/services/settings"
	"github.com/billcycle/billcycle/testsupport"
)

// The day the import kept the links.
var imported = time.Date(2026, 12, 8, 20, 0, 0, 0, time.UTC)

// rules are the business's settings as a test has them.
type rules struct{ v settings.Values }

func (r *rules) Current() settings.Values { return r.v }

// kept is a database holding an invoice's and a quote's earlier links, as
// an import keeps them, over links on a clock a test moves on.
type kept struct {
	db      *gorm.DB
	rules   *rules
	links   *links.Service
	svc     *earlier.Service
	clock   time.Time
	invoice models.DocumentLink
	quote   models.DocumentLink
}

// The paths the import kept.
const (
	invoicePath = "/billing/invoices/view/2f9c4e7a1b6d8053"
	queryPath   = "/index.cgi?page=invoice&key=2f9c4e7a1b6d8053"
	quotePath   = "/billing/quotes/view/e6c2a8d4b0f19735"
)

func newKept(t *testing.T) *kept {
	t.Helper()
	gdb := testsupport.OpenDB(t)
	if err := migrations.Run(gdb); err != nil {
		t.Fatal(err)
	}
	keys, err := secrets.New(bytes.Repeat([]byte("k"), secrets.MinKeySize))
	if err != nil {
		t.Fatal(err)
	}
	k := &kept{db: gdb, rules: &rules{v: settings.FromConfig(config.Config{})}, clock: imported}
	k.links = links.New(gdb, keys, "https://billing.northwind.example", func() time.Time { return k.clock }, k.rules)
	k.svc = earlier.New(gdb, k.links)
	ctx := context.Background()
	if k.invoice, err = k.links.Make(ctx, gdb, models.LinkInvoice, 9, "ap@copperline.example", "Dana Reyes"); err != nil {
		t.Fatal(err)
	}
	if k.quote, err = k.links.Make(ctx, gdb, models.LinkQuote, 4, "ap@copperline.example", "Dana Reyes"); err != nil {
		t.Fatal(err)
	}
	rows := []models.EarlierLink{
		{ImportID: 1, PathHash: earlier.Hash(invoicePath), LinkID: k.invoice.ID, CreatedAt: imported},
		{ImportID: 1, PathHash: earlier.Hash(queryPath), LinkID: k.invoice.ID, CreatedAt: imported},
		{ImportID: 1, PathHash: earlier.Hash(quotePath), LinkID: k.quote.ID, CreatedAt: imported},
		// No import keeps one BillCycle answers itself, nor one whose link
		// is gone, but neither leads anywhere if one did.
		{ImportID: 1, PathHash: earlier.Hash("/invoices/42"), LinkID: k.invoice.ID, CreatedAt: imported},
		{ImportID: 1, PathHash: earlier.Hash("/gone"), LinkID: 99, CreatedAt: imported},
	}
	if err := gdb.Create(&rows).Error; err != nil {
		t.Fatal(err)
	}
	return k
}

// An earlier link leads to the address of the link kept for its document,
// however a browser writes its path; any other path leads nowhere.
func TestLead(t *testing.T) {
	k := newKept(t)
	invoice, quote := k.links.URL(k.invoice), k.links.URL(k.quote)
	if !strings.HasPrefix(invoice, "https://billing.northwind.example/i/") ||
		!strings.HasPrefix(quote, "https://billing.northwind.example/q/") {
		t.Fatalf("the links are at %s and %s", invoice, quote)
	}
	for _, tt := range []struct {
		name, target, to string
	}{
		{"an invoice's", invoicePath, invoice},
		{"by its query", queryPath, invoice},
		{"written otherwise", "/billing/invoices/%76iew/./2f9c4e7a1b6d8053#top", invoice},
		{"a quote's", quotePath, quote},
		{"in other capitals", "/billing/invoices/view/2F9C4E7A1B6D8053", ""},
		{"with another query", "/index.cgi?page=invoice&key=2f9c4e7a1b6d8054", ""},
		{"one not kept", "/billing/invoices/view/0", ""},
		{"one BillCycle answers", "/invoices/42", ""},
		{"one whose link is gone", "/gone", ""},
	} {
		t.Run(tt.name, func(t *testing.T) {
			to, ok, err := k.svc.Lead(context.Background(), tt.target)
			if err != nil || ok != (tt.to != "") || to != tt.to {
				t.Errorf("Lead(%q) = %q, %v, %v, want %q", tt.target, to, ok, err, tt.to)
			}
		})
	}
}

// The link an earlier link leads to opens its document for as long as
// links in emails last, from the import, or less once they are made to
// last less, and not once it is revoked; the earlier link goes on leading
// to it all the same, whose page then says it has expired and offers a
// fresh one.
func TestWhereAnEarlierLinkLeadsRunsOut(t *testing.T) {
	day := 24 * time.Hour
	for _, tt := range []struct {
		name   string
		change func(k *kept)
		opens  bool
	}{
		{"on the import's day", func(*kept) {}, true},
		{"on its 89th day", func(k *kept) { k.clock = imported.Add(89 * day) }, true},
		{"on its 90th day", func(k *kept) { k.clock = imported.Add(90 * day) }, false},
		{"made to last 30 days, on its 29th", func(k *kept) {
			k.rules.v.Portal.LinksFor, k.clock = 30*day, imported.Add(29*day)
		}, true},
		{"made to last 30 days, on its 31st", func(k *kept) {
			k.rules.v.Portal.LinksFor, k.clock = 30*day, imported.Add(31*day)
		}, false},
		{"made to last a year, on its 91st day", func(k *kept) {
			k.rules.v.Portal.LinksFor, k.clock = 365*day, imported.Add(91*day)
		}, false},
		{"revoked", func(k *kept) {
			if _, err := links.RevokeAll(context.Background(), k.db, imported.Add(time.Hour)); err != nil {
				panic(err)
			}
			k.clock = imported.Add(2 * time.Hour)
		}, false},
	} {
		t.Run(tt.name, func(t *testing.T) {
			k := newKept(t)
			tt.change(k)
			ctx := context.Background()
			to, ok, err := k.svc.Lead(ctx, invoicePath)
			if err != nil || !ok || to != k.links.URL(k.invoice) {
				t.Fatalf("Lead = %q, %v, %v", to, ok, err)
			}
			l, err := k.links.Find(ctx, k.db, models.LinkInvoice, strings.TrimPrefix(to,
				"https://billing.northwind.example/i/"))
			if err != nil || l.ID != k.invoice.ID || k.links.Opens(l) != tt.opens {
				t.Errorf("the link %+v opens %v (%v), want %v", l, k.links.Opens(l), err, tt.opens)
			}
		})
	}
}

// What cannot be read is an error, which names neither the path nor its
// hash.
func TestLeadFails(t *testing.T) {
	for _, table := range []string{"earlier_links", "document_links"} {
		t.Run(table, func(t *testing.T) {
			k := newKept(t)
			testsupport.Fail(t, k.db, testsupport.Fault{Op: testsupport.Query, Table: table})
			_, ok, err := k.svc.Lead(context.Background(), invoicePath)
			if ok || !errors.Is(err, testsupport.ErrInjected) || strings.Contains(err.Error(), "2f9c4e7a") ||
				strings.Contains(err.Error(), earlier.Hash(invoicePath)) {
				t.Errorf("Lead = %v, %v", ok, err)
			}
		})
	}
}
