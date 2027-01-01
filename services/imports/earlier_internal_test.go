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

package imports

import (
	"context"
	"errors"
	"maps"
	"slices"
	"strconv"
	"strings"
	"testing"
	"time"

	"gorm.io/gorm"

	"github.com/billcycle/billcycle/models"
	"github.com/billcycle/billcycle/services/earlier/earlierpath"
	"github.com/billcycle/billcycle/services/imports/importfile"
	"github.com/billcycle/billcycle/testsupport"
)

// The sample's earlier links lead to their documents, and what stops one
// from leading to its own is a problem that names the record and the
// path's place in its list, never the path.
func TestCheckEarlierLinks(t *testing.T) {
	const secret = "/billing/invoices/view/0b1c2d3e4f5a6b7c"
	for _, tc := range []struct {
		name   string
		change func(t *testing.T, f *importfile.File)
		says   string
	}{
		{"the sample's", func(*testing.T, *importfile.File) {}, ""},
		{"a draft that carries some", func(t *testing.T, f *importfile.File) {
			invoiceOf(t, f, "inv-summit-january").EarlierLinks = []string{secret}
			quoteOf(t, f, "q-bluebird-second").EarlierLinks = []string{secret + "0"}
		}, "quotes.jsonl, line 5, q-bluebird-second: it is a draft, which was never sent, and carries no " +
			"earlier links.\ninvoices.jsonl, line 19, inv-summit-january: it is a draft, which was never sent, and " +
			"carries no earlier links."},
		{"a draft that carries hashes", func(t *testing.T, f *importfile.File) {
			invoiceOf(t, f, "inv-summit-january").EarlierLinkHashes = []string{earlierpath.Hash(secret)}
		}, "invoices.jsonl, line 19, inv-summit-january: it is a draft, which was never sent, and carries no " +
			"earlier links."},
		{"paths BillCycle answers", func(t *testing.T, f *importfile.File) {
			invoiceOf(t, f, "inv-2026-0009").EarlierLinks = []string{secret, "/invoices/0b1c2d3e?key=1"}
			quoteOf(t, f, "q-mapleton-wifi").EarlierLinks = []string{"/?quote=0b1c2d3e", "/Q/0b1c2d3e"}
		}, "quotes.jsonl, line 3, q-mapleton-wifi: earlier_links[1] is a path BillCycle answers itself, and can " +
			"lead nowhere else.\nquotes.jsonl, line 3, q-mapleton-wifi: earlier_links[2] is a path BillCycle answers " +
			"itself, and can lead nowhere else.\ninvoices.jsonl, line 11, inv-2026-0009: earlier_links[2] is a path " +
			"BillCycle answers itself, and can lead nowhere else."},
		{"a path twice in a document", func(t *testing.T, f *importfile.File) {
			invoiceOf(t, f, "inv-2026-0009").EarlierLinks = []string{secret, "/x", "/billing/invoices/view/%30b1c2d3e4f5a6b7c"}
		}, "invoices.jsonl, line 11, inv-2026-0009: earlier_links[3] is earlier_links[1] again."},
		{"a path of two documents", func(t *testing.T, f *importfile.File) {
			quoteOf(t, f, "q-harbor-refresh").EarlierLinks = []string{secret + "#top"}
			invoiceOf(t, f, "inv-2026-0013").EarlierLinks = []string{"/x", secret}
		}, "invoices.jsonl, line 15, inv-2026-0013: earlier_links[2] is earlier_links[1] of q-harbor-refresh, on " +
			"line 4 of quotes.jsonl: a path leads to one document."},
		{"the hash of a path twice in a document", func(t *testing.T, f *importfile.File) {
			inv := invoiceOf(t, f, "inv-2026-0009")
			inv.EarlierLinks = []string{secret}
			inv.EarlierLinkHashes = []string{earlierpath.Hash("/x"), earlierpath.Hash(secret + "#top")}
		}, "invoices.jsonl, line 11, inv-2026-0009: earlier_link_hashes[2] is earlier_links[1] again."},
		{"a hash of two documents", func(t *testing.T, f *importfile.File) {
			quoteOf(t, f, "q-harbor-refresh").EarlierLinkHashes = []string{earlierpath.Hash(secret)}
			invoiceOf(t, f, "inv-2026-0013").EarlierLinkHashes = []string{earlierpath.Hash(secret)}
		}, "invoices.jsonl, line 15, inv-2026-0013: earlier_link_hashes[1] is earlier_link_hashes[1] of " +
			"q-harbor-refresh, on line 4 of quotes.jsonl: a path leads to one document."},
		{"hashes alone", func(t *testing.T, f *importfile.File) {
			invoiceOf(t, f, "inv-2026-0009").EarlierLinkHashes = []string{earlierpath.Hash(secret)}
		}, ""},
	} {
		t.Run(tc.name, func(t *testing.T) {
			l := newLab(t)
			f := sample(t)
			tc.change(t, f)
			w := l.workOut(t, fileOf(t, f), Choices{}, nil)
			got := said(w)
			if got != tc.says {
				t.Errorf("said:\n%s\nwant:\n%s", got, tc.says)
			}
			if strings.Contains(got, "0b1c2d3e") {
				t.Errorf("a problem says the path: %s", got)
			}
		})
	}
}

// The import keeps each document's earlier links as their hashes alone,
// beside a link it makes for the customer's contact, as a document sent to
// them has one, which opens the document for as long as links in emails
// last, from the import; and it notes both as its own, for undo.
func TestWriteEarlierLinks(t *testing.T) {
	ctx := context.Background()
	l := newLab(t)
	imp := l.imported(t)
	docs := carryingLinks(sample(t))
	if len(docs) != 7 {
		t.Fatalf("the sample carries earlier links on %d documents", len(docs))
	}
	var made []models.DocumentLink
	if err := l.db.Order("id").Find(&made).Error; err != nil || len(made) != len(docs) {
		t.Fatalf("%d links made (%v), want %d", len(made), err, len(docs))
	}
	var rows []models.EarlierLink
	if err := l.db.Order("id").Find(&rows).Error; err != nil {
		t.Fatal(err)
	}
	hashes := map[uint64][]string{}
	for _, r := range rows {
		if r.ImportID != imp.ID || !r.CreatedAt.Equal(testNow) {
			t.Errorf("earlier link %d is the import %d's, of %v", r.ID, r.ImportID, r.CreatedAt)
		}
		hashes[r.LinkID] = append(hashes[r.LinkID], r.PathHash)
	}
	paths := 0
	for _, d := range docs {
		t.Run(d.id, func(t *testing.T) {
			paths += len(d.paths)
			kind := models.LinkInvoice
			if d.kind == "quotes" {
				kind = models.LinkQuote
			}
			doc := l.idOf(t, imp, d.kind, d.id)
			var link models.DocumentLink
			if err := l.db.Take(&link, l.idOf(t, imp, "document_links", d.id)).Error; err != nil {
				t.Fatal(err)
			}
			var customer []uint64
			if err := l.db.Table(d.kind).Where("id = ?", doc).Pluck("customer_id", &customer).Error; err != nil {
				t.Fatal(err)
			}
			var c models.Customer
			if err := l.db.Take(&c, customer[0]).Error; err != nil {
				t.Fatal(err)
			}
			if link.Kind != kind || link.DocumentID != doc || link.Email != c.Email || link.Name != c.Contact ||
				!link.CreatedAt.Equal(testNow) || !link.ExpiresAt.Equal(testNow.Add(90*24*time.Hour)) ||
				link.RevokedAt != nil || link.Views != 0 {
				t.Errorf("the link is %+v, to %s %d for %s <%s>", link, kind, doc, c.Contact, c.Email)
			}
			var want []string
			for _, p := range d.paths {
				want = append(want, earlierpath.Hash(p))
			}
			if !slices.Equal(hashes[link.ID], want) {
				t.Errorf("the link's earlier links are %v, want %v", hashes[link.ID], want)
			}
			// It opens its document as any link does.
			found, err := l.links.Find(ctx, l.db, kind, l.links.Token(link))
			if err != nil || found.ID != link.ID || !l.links.Opens(found) {
				t.Errorf("the link is found as %+v (%v)", found, err)
			}
		})
	}
	if len(rows) != paths || paths != 8 {
		t.Errorf("%d earlier links kept, of %d", len(rows), paths)
	}
	for table, want := range map[string]int{"document_links": len(docs), "earlier_links": paths} {
		var n int64
		if err := l.db.Model(&models.ImportRow{}).Where("import_id = ? AND table_name = ?", imp.ID, table).Count(&n).
			Error; err != nil || n != int64(want) {
			t.Errorf("the import notes %d of its %s (%v), want %d", n, table, err, want)
		}
	}
}

// A hash an export of everything gives is kept as it is, after the hashes
// of the paths its document carries, and leads to the document's link as
// the path it is the hash of would.
func TestWriteEarlierLinkHashes(t *testing.T) {
	l := newLab(t)
	f := sample(t)
	const path = "/billing/quotes/view/5e6f7a8b9c0d"
	d := invoiceOf(t, f, "inv-2026-0009")
	d.EarlierLinkHashes = []string{earlierpath.Hash(path)}
	paths := len(d.EarlierLinks)
	q := quoteOf(t, f, "q-harbor-refresh")
	q.EarlierLinks, q.EarlierLinkHashes = nil, []string{earlierpath.Hash(path + "/again")}
	var invoice []models.EarlierLink
	var quote int64
	l.workOut(t, fileOf(t, f), Choices{}, func(tx *gorm.DB, w *work) {
		inv, qq := w.invoiceByID["inv-2026-0009"].row.ID, w.quoteByID["q-harbor-refresh"].row.ID
		link := func(kind string, id uint64) *gorm.DB {
			return tx.Model(&models.EarlierLink{}).Joins("JOIN document_links ON document_links.id = "+
				"earlier_links.link_id").Where("document_links.kind = ? AND document_links.document_id = ?", kind, id)
		}
		if err := link(models.LinkInvoice, inv).Order("earlier_links.id").Find(&invoice).Error; err != nil {
			t.Error(err)
		}
		if err := link(models.LinkQuote, qq).Count(&quote).Error; err != nil {
			t.Error(err)
		}
	})
	if len(invoice) != paths+1 || invoice[paths].PathHash != earlierpath.Hash(path) || quote != 1 {
		t.Errorf("the invoice keeps %+v, of %d paths and a hash; the quote %d", invoice, paths, quote)
	}
}

// The dry run counts the invoices and the quotes that keep their earlier
// links, and says for how long, which is as long as links in emails last;
// a file that carries none says nothing of them.
func TestEarlierLinksCounted(t *testing.T) {
	none := func(_ *lab, f *importfile.File) {
		for i := range f.Invoices {
			f.Invoices[i].EarlierLinks = nil
		}
		for i := range f.Quotes {
			f.Quotes[i].EarlierLinks = nil
		}
	}
	for _, tc := range []struct {
		name   string
		change func(l *lab, f *importfile.File)
		values map[string]string
		lasts  time.Duration
	}{
		{"the sample's", func(*lab, *importfile.File) {}, map[string]string{
			"invoices": "4", "quotes": "3",
		}, 90 * 24 * time.Hour},
		{"links that last 30 days", func(l *lab, _ *importfile.File) {
			l.rules.v.Portal.LinksFor = 30 * 24 * time.Hour
		}, map[string]string{"invoices": "4", "quotes": "3"}, 30 * 24 * time.Hour},
		{"the invoices' alone", func(l *lab, f *importfile.File) {
			for i := range f.Quotes {
				f.Quotes[i].EarlierLinks = nil
			}
		}, map[string]string{"invoices": "4", "quotes": "0"}, 90 * 24 * time.Hour},
		{"none", none, nil, 0},
	} {
		t.Run(tc.name, func(t *testing.T) {
			l := newLab(t)
			f := sample(t)
			tc.change(l, f)
			var made []models.DocumentLink
			w := l.workOut(t, fileOf(t, f), Choices{}, func(tx *gorm.DB, _ *work) {
				if err := tx.Find(&made).Error; err != nil {
					t.Error(err)
				}
			})
			x := warning(w, WarnEarlierLinks)
			if tc.values == nil {
				if x != nil || len(made) != 0 {
					t.Errorf("said %+v, and made %d links", x, len(made))
				}
				return
			}
			invoices, _ := strconv.Atoi(tc.values["invoices"])
			quotes, _ := strconv.Atoi(tc.values["quotes"])
			kept := invoices + quotes
			if x == nil || x.Count != kept || !maps.Equal(x.Values, tc.values) {
				t.Fatalf("said %+v, want %d and %v", x, kept, tc.values)
			}
			if len(made) != kept {
				t.Fatalf("%d links made, want %d", len(made), kept)
			}
			for _, link := range made {
				if !link.ExpiresAt.Equal(testNow.Add(tc.lasts)) {
					t.Errorf("a link runs out at %v, want %v", link.ExpiresAt, testNow.Add(tc.lasts))
				}
			}
		})
	}
}

// An import given nothing to make links with keeps no earlier links: one
// whose file carries some fails, and writes nothing, and one whose file
// carries none goes ahead.
func TestEarlierLinksNeedLinks(t *testing.T) {
	l := newLab(t)
	l.svc.uses.Links = nil
	if _, err := l.tryWorkOut(Sample(), Choices{}, nil); err == nil ||
		!strings.Contains(err.Error(), "keep the earlier links") {
		t.Errorf("err = %v", err)
	}
	f := sample(t)
	for i := range f.Invoices {
		f.Invoices[i].EarlierLinks = nil
	}
	for i := range f.Quotes {
		f.Quotes[i].EarlierLinks = nil
	}
	if _, err := l.tryWorkOut(fileOf(t, f), Choices{}, nil); err != nil {
		t.Error(err)
	}
}

func TestWritingEarlierLinksFails(t *testing.T) {
	for _, tc := range []struct {
		name  string
		fault testsupport.Fault
	}{
		{"a link", testsupport.Fault{Op: testsupport.Create, Table: "document_links"}},
		{"the earlier links", testsupport.Fault{Op: testsupport.Create, Table: "earlier_links"}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			l := newLab(t)
			testsupport.Fail(t, l.db, tc.fault)
			if _, err := l.tryWorkOut(Sample(), Choices{}, nil); !errors.Is(err, testsupport.ErrInjected) {
				t.Errorf("err = %v, want the injected failure", err)
			}
		})
	}
}

// Earlier links left out are none of the import's: the documents come
// without them, so nothing about them stops the import or is worth
// knowing, and no link is made for them.
func TestLeavingTheEarlierLinksOut(t *testing.T) {
	l := newLab(t)
	f := sample(t)
	invoiceOf(t, f, "inv-2026-0009").EarlierLinks = []string{"/invoices/0b1c2d3e"}
	invoiceOf(t, f, "inv-2026-0010").EarlierLinkHashes = []string{earlierpath.Hash("/invoices/0b1c2d3e")}
	quoteOf(t, f, "q-harbor-refresh").EarlierLinkHashes = []string{earlierpath.Hash("/x")}
	var made int64
	w := l.workOut(t, fileOf(t, f), Choices{LeaveLinks: true}, func(tx *gorm.DB, _ *work) {
		if err := tx.Model(&models.DocumentLink{}).Count(&made).Error; err != nil {
			t.Error(err)
		}
	})
	if said(w) != "" || warning(w, WarnEarlierLinks) != nil || made != 0 {
		t.Errorf("said %q, warned %+v, made %d links", said(w), warning(w, WarnEarlierLinks), made)
	}
}
