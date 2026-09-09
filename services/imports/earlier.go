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
	"strconv"
	"time"

	"gorm.io/gorm"

	"github.com/billcycle/billcycle/models"
	"github.com/billcycle/billcycle/services/earlier"
	"github.com/billcycle/billcycle/services/imports/importfile"
)

// carrying is a document of the file that carries earlier links: its kind
// as the file names it, the line it is on, its id, whether it is a draft,
// and the paths, and the hashes of paths, it carries.
type carrying struct {
	kind   string
	at     int
	id     string
	draft  bool
	paths  []string
	hashes []string
}

// carryingLinks are the file's documents that carry earlier links, the
// quotes first, as the file holds them.
func carryingLinks(f *importfile.File) []carrying {
	var out []carrying
	for _, q := range f.Quotes {
		if len(q.EarlierLinks) > 0 || len(q.EarlierLinkHashes) > 0 {
			out = append(out, carrying{"quotes", q.At, q.ID, q.Status == models.QuoteDraft, q.EarlierLinks,
				q.EarlierLinkHashes})
		}
	}
	for _, inv := range f.Invoices {
		if len(inv.EarlierLinks) > 0 || len(inv.EarlierLinkHashes) > 0 {
			out = append(out, carrying{"invoices", inv.At, inv.ID, inv.Status == models.InvoiceDraft,
				inv.EarlierLinks, inv.EarlierLinkHashes})
		}
	}
	return out
}

// kept is an earlier link a document carries as it is kept: the field of
// the record that gives it and its place there, which a problem names it
// by, and its hash.
type kept struct {
	field string
	n     int
	hash  string
}

// kept are the earlier links d carries, as they are kept: its paths by
// their hashes, then the hashes it gives.
func (d *carrying) kept() []kept {
	out := make([]kept, 0, len(d.paths)+len(d.hashes))
	for j, p := range d.paths {
		out = append(out, kept{"earlier_links", j + 1, earlier.Hash(p)})
	}
	for j, h := range d.hashes {
		out = append(out, kept{"earlier_link_hashes", j + 1, h})
	}
	return out
}

// checkEarlierLinks notes what stops the file's earlier links from leading
// to their documents: a draft that carries any, as it was never sent and
// no link opens one; a path BillCycle answers itself, which a browser
// would never be sent on from; and a path another document, or the same
// one, carries too, as each leads to one, given as a path or by its hash.
// Each problem names the path by its place in its record's list, never by
// what it is. The dry run counts the invoices and the quotes that keep
// theirs, and says for how long.
func (w *work) checkEarlierLinks() {
	type place struct {
		doc *carrying
		kept
	}
	seen := map[string]place{}
	docs := carryingLinks(w.file)
	if len(docs) > 0 {
		x := w.warn(WarnEarlierLinks)
		kept := map[string]int{}
		for _, d := range docs {
			kept[d.kind]++
		}
		x.Count = len(docs)
		x.Values = map[string]string{
			"invoices": strconv.Itoa(kept["invoices"]), "quotes": strconv.Itoa(kept["quotes"]),
			"length": strconv.FormatInt(int64(w.v.Portal.LinksFor/time.Hour), 10) + "h",
		}
	}
	for i := range docs {
		d := &docs[i]
		bad := func(format string, args ...any) { w.problem(d.kind, d.at, d.id, format, args...) }
		if d.draft {
			bad("it is a draft, which was never sent, and carries no earlier links.")
			continue
		}
		for _, k := range d.kept() {
			if k.field == "earlier_links" && earlier.Answered(d.paths[k.n-1]) {
				bad("earlier_links[%d] is a path BillCycle answers itself, and can lead nowhere else.", k.n)
				continue
			}
			first, twice := seen[k.hash]
			switch {
			case !twice:
				seen[k.hash] = place{d, k}
			case first.doc == d:
				bad("%s[%d] is %s[%d] again.", k.field, k.n, first.field, first.n)
			default:
				bad("%s[%d] is %s[%d] of %s, on line %d of %s: a path leads to one document.", k.field, k.n,
					first.field, first.n, first.doc.id, first.doc.at, importfile.Member(first.doc.kind))
			}
		}
	}
}

// writeEarlierLinks keeps the file's earlier links, through tx: a link to
// each document that carries any, made for its customer's contact, as a
// document sent to them has one, which opens it for as long as links in
// emails last, from the import; and each of its paths, as the path's hash
// alone, and each hash it gives, beside the link it leads to
// (services/earlier).
func (w *work) writeEarlierLinks(ctx context.Context, tx *gorm.DB) error {
	docs := carryingLinks(w.file)
	if len(docs) == 0 {
		return nil
	}
	if w.s.uses.Links == nil {
		return errors.New("keep the earlier links: the import was given nothing to make their links with")
	}
	var rows []models.EarlierLink
	for _, d := range docs {
		kind, id, c := models.LinkQuote, uint64(0), (*customer)(nil)
		if d.kind == "invoices" {
			inv := w.invoiceByID[d.id]
			kind, id, c = models.LinkInvoice, inv.row.ID, inv.customer
		} else {
			q := w.quoteByID[d.id]
			id, c = q.row.ID, q.customer
		}
		l, err := w.s.uses.Links.Make(ctx, tx, kind, id, c.row.Email, c.row.Contact)
		if err != nil {
			return err
		}
		w.noteRow("document_links", l.ID, d.id)
		for _, k := range d.kept() {
			rows = append(rows, models.EarlierLink{
				ImportID: w.importID, PathHash: k.hash, LinkID: l.ID, CreatedAt: w.now,
			})
		}
	}
	if err := writeChildren(ctx, tx, "the earlier links", rows); err != nil {
		return err
	}
	return w.readBack(ctx, tx, "earlier_links", "link_id", w.idsOf("document_links"))
}
