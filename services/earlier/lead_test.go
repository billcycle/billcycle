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
	"github.com/billcycle/billcycle/services/earlier/earlierpath"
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
		{ImportID: 1, PathHash: earlierpath.Hash(invoicePath), LinkID: k.invoice.ID, CreatedAt: imported},
		{ImportID: 1, PathHash: earlierpath.Hash(queryPath), LinkID: k.invoice.ID, CreatedAt: imported},
		{ImportID: 1, PathHash: earlierpath.Hash(quotePath), LinkID: k.quote.ID, CreatedAt: imported},
		// No import keeps one BillCycle answers itself, nor one whose link
		// is gone, but neither leads anywhere if one did.
		{ImportID: 1, PathHash: earlierpath.Hash("/invoices/42"), LinkID: k.invoice.ID, CreatedAt: imported},
		{ImportID: 1, PathHash: earlierpath.Hash("/gone"), LinkID: 99, CreatedAt: imported},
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
// last less. From then on the earlier link leads to a fresh link to the
// same document, for the same person, which opens it, however long after.
// A revoked link is never replaced, even one revoked after it ran out: the
// earlier link goes on leading to it, whose page says it has expired and
// offers a fresh one.
func TestWhereAnEarlierLinkLeads(t *testing.T) {
	day := 24 * time.Hour
	revoke := func(t *testing.T, k *kept, at time.Time) {
		t.Helper()
		if _, err := links.RevokeAll(context.Background(), k.db, at); err != nil {
			t.Fatal(err)
		}
	}
	for _, tt := range []struct {
		name         string
		change       func(t *testing.T, k *kept)
		fresh, opens bool
	}{
		{"on the import's day", func(*testing.T, *kept) {}, false, true},
		{"on its 89th day", func(_ *testing.T, k *kept) { k.clock = imported.Add(89 * day) }, false, true},
		{"on its 90th day", func(_ *testing.T, k *kept) { k.clock = imported.Add(90 * day) }, true, true},
		{"years later", func(_ *testing.T, k *kept) { k.clock = imported.Add(5 * 365 * day) }, true, true},
		{"made to last 30 days, on its 29th", func(_ *testing.T, k *kept) {
			k.rules.v.Portal.LinksFor, k.clock = 30*day, imported.Add(29*day)
		}, false, true},
		{"made to last 30 days, on its 31st", func(_ *testing.T, k *kept) {
			k.rules.v.Portal.LinksFor, k.clock = 30*day, imported.Add(31*day)
		}, true, true},
		{"made to last a year, on its 91st day", func(_ *testing.T, k *kept) {
			k.rules.v.Portal.LinksFor, k.clock = 365*day, imported.Add(91*day)
		}, true, true},
		{"revoked", func(t *testing.T, k *kept) {
			revoke(t, k, imported.Add(time.Hour))
			k.clock = imported.Add(2 * time.Hour)
		}, false, false},
		{"revoked once it had run out", func(t *testing.T, k *kept) {
			revoke(t, k, imported.Add(100*day))
			k.clock = imported.Add(101 * day)
		}, false, false},
	} {
		t.Run(tt.name, func(t *testing.T) {
			k := newKept(t)
			tt.change(t, k)
			ctx := context.Background()
			to, ok, err := k.svc.Lead(ctx, invoicePath)
			if err != nil || !ok {
				t.Fatalf("Lead = %q, %v, %v", to, ok, err)
			}
			l, err := k.links.Find(ctx, k.db, models.LinkInvoice, strings.TrimPrefix(to,
				"https://billing.northwind.example/i/"))
			if err != nil {
				t.Fatal(err)
			}
			if (l.ID != k.invoice.ID) != tt.fresh || k.links.Opens(l) != tt.opens {
				t.Fatalf("Lead leads to link %d, the import's being %d, which opens %v; want a fresh one %v, "+
					"opening %v", l.ID, k.invoice.ID, k.links.Opens(l), tt.fresh, tt.opens)
			}
			if tt.fresh && (l.Kind != k.invoice.Kind || l.DocumentID != k.invoice.DocumentID ||
				l.Email != k.invoice.Email || l.Name != k.invoice.Name) {
				t.Errorf("the fresh link is %+v, want one for %+v", l, k.invoice)
			}
			// Opened again, it leads to the same link, and makes none.
			made := count(t, k)
			if again, ok, err := k.svc.Lead(ctx, invoicePath); err != nil || !ok || again != to || count(t, k) != made {
				t.Errorf("opened again, Lead = %q, %v, %v, with %d links made, want %q and %d", again, ok, err,
					count(t, k), to, made)
			}
			if !tt.fresh && made != 2 {
				t.Errorf("%d links, want the import's two alone", made)
			}
		})
	}
}

// A fresh link runs out in turn, and the earlier link then leads to
// another; an earlier link to a quote is given a link to the quote; and
// each earlier link is given its own, as each is in its own email.
func TestAFreshLinkRunsOutInTurn(t *testing.T) {
	k := newKept(t)
	ctx := context.Background()
	day := 24 * time.Hour
	lead := func(path string) models.DocumentLink {
		t.Helper()
		to, ok, err := k.svc.Lead(ctx, path)
		if err != nil || !ok {
			t.Fatalf("Lead(%q) = %q, %v, %v", path, to, ok, err)
		}
		kind, token := models.LinkInvoice, strings.TrimPrefix(to, "https://billing.northwind.example/i/")
		if path == quotePath {
			kind, token = models.LinkQuote, strings.TrimPrefix(to, "https://billing.northwind.example/q/")
		}
		l, err := k.links.Find(ctx, k.db, kind, token)
		if err != nil || !k.links.Opens(l) {
			t.Fatalf("Lead(%q) leads to %+v, which opens %v (%v)", path, l, k.links.Opens(l), err)
		}
		return l
	}
	k.clock = imported.Add(90 * day)
	first := lead(invoicePath)
	if first.ID == k.invoice.ID || !first.CreatedAt.Equal(k.clock) {
		t.Fatalf("on the 90th day it leads to %+v", first)
	}
	byQuery := lead(queryPath)
	if byQuery.ID == first.ID || byQuery.DocumentID != first.DocumentID {
		t.Errorf("the other earlier link to the invoice leads to %+v, want a link of its own to it", byQuery)
	}
	if q := lead(quotePath); q.ID == k.quote.ID || q.Kind != models.LinkQuote || q.DocumentID != k.quote.DocumentID {
		t.Errorf("the quote's earlier link leads to %+v", q)
	}
	k.clock = imported.Add(179 * day)
	if l := lead(invoicePath); l.ID != first.ID {
		t.Errorf("on the 179th day it leads to link %d, want %d", l.ID, first.ID)
	}
	k.clock = imported.Add(180 * day)
	if l := lead(invoicePath); l.ID == first.ID || l.ID == k.invoice.ID {
		t.Errorf("on the 180th day it leads to link %d, want another", l.ID)
	}
}

// count is how many links there are.
func count(t *testing.T, k *kept) int64 {
	t.Helper()
	var n int64
	if err := k.db.Model(&models.DocumentLink{}).Count(&n).Error; err != nil {
		t.Fatal(err)
	}
	return n
}

// What cannot be read, or written as a link that has run out is replaced,
// is an error, which names neither the path nor its hash; a replacement
// that fails keeps nothing, and the earlier link leads where it did.
func TestLeadFails(t *testing.T) {
	for _, tt := range []struct {
		name    string
		fault   testsupport.Fault
		ranOut  bool
		answers string
	}{
		{"looking it up", testsupport.Fault{Op: testsupport.Query, Table: "earlier_links"}, false,
			"look up an earlier link"},
		{"reading its link", testsupport.Fault{Op: testsupport.Query, Table: "document_links"}, false,
			"read the link earlier link"},
		{"locking it", testsupport.Fault{Op: testsupport.Query, Table: "earlier_links", After: 1}, true,
			"lock earlier link"},
		{"reading its link again", testsupport.Fault{Op: testsupport.Query, Table: "document_links", After: 1}, true,
			"read the link earlier link"},
		{"making a fresh link", testsupport.Fault{Op: testsupport.Create, Table: "document_links"}, true,
			"make a link to invoice 9"},
		{"leading it to the fresh link", testsupport.Fault{Op: testsupport.Update, Table: "earlier_links"}, true,
			"to a fresh link"},
	} {
		t.Run(tt.name, func(t *testing.T) {
			k := newKept(t)
			if tt.ranOut {
				k.clock = imported.Add(90 * 24 * time.Hour)
			}
			testsupport.Fail(t, k.db, tt.fault)
			_, ok, err := k.svc.Lead(context.Background(), invoicePath)
			if ok || !errors.Is(err, testsupport.ErrInjected) || !strings.Contains(err.Error(), tt.answers) ||
				strings.Contains(err.Error(), "2f9c4e7a") || strings.Contains(err.Error(), earlierpath.Hash(invoicePath)) {
				t.Errorf("Lead = %v, %v, want the failure, saying %q", ok, err, tt.answers)
			}
		})
	}
	t.Run("kept nothing", func(t *testing.T) {
		k := newKept(t)
		k.clock = imported.Add(90 * 24 * time.Hour)
		testsupport.Fail(t, k.db, testsupport.Fault{Op: testsupport.Update, Table: "earlier_links"})
		if _, _, err := k.svc.Lead(context.Background(), invoicePath); !errors.Is(err, testsupport.ErrInjected) {
			t.Fatalf("Lead = %v", err)
		}
		var row models.EarlierLink
		if err := k.db.Where("path_hash = ?", earlierpath.Hash(invoicePath)).Take(&row).Error; err != nil ||
			row.LinkID != k.invoice.ID || count(t, k) != 2 {
			t.Errorf("the earlier link leads to %d (%v), with %d links, want %d and the import's two", row.LinkID, err,
				count(t, k), k.invoice.ID)
		}
	})
}
