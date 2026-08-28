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
	"github.com/billcycle/billcycle/models"
	"github.com/billcycle/billcycle/services/earlier"
	"github.com/billcycle/billcycle/services/imports/importfile"
)

// carrying is a document of the file that carries earlier links: its kind
// as the file names it, the line it is on, its id, whether it is a draft,
// and the paths.
type carrying struct {
	kind  string
	at    int
	id    string
	draft bool
	paths []string
}

// carryingLinks are the file's documents that carry earlier links, the
// quotes first, as the file holds them.
func carryingLinks(f *importfile.File) []carrying {
	var out []carrying
	for _, q := range f.Quotes {
		if len(q.EarlierLinks) > 0 {
			out = append(out, carrying{"quotes", q.At, q.ID, q.Status == models.QuoteDraft, q.EarlierLinks})
		}
	}
	for _, inv := range f.Invoices {
		if len(inv.EarlierLinks) > 0 {
			out = append(out, carrying{"invoices", inv.At, inv.ID, inv.Status == models.InvoiceDraft, inv.EarlierLinks})
		}
	}
	return out
}

// checkEarlierLinks notes what stops the file's earlier links from leading
// to their documents: a draft that carries any, as it was never sent and
// no link opens one; a path BillCycle answers itself, which a browser
// would never be sent on from; and a path another document, or the same
// one, carries too, as each leads to one. Each problem names the path by
// its place in its record's list, never by what it is.
func (w *work) checkEarlierLinks() {
	type place struct {
		doc *carrying
		n   int
	}
	seen := map[string]place{}
	docs := carryingLinks(w.file)
	for i := range docs {
		d := &docs[i]
		bad := func(format string, args ...any) { w.problem(d.kind, d.at, d.id, format, args...) }
		if d.draft {
			bad("it is a draft, which was never sent, and carries no earlier_links.")
			continue
		}
		for j, p := range d.paths {
			n := j + 1
			if earlier.Answered(p) {
				bad("earlier_links[%d] is a path BillCycle answers itself, and can lead nowhere else.", n)
				continue
			}
			h := earlier.Hash(p)
			first, twice := seen[h]
			switch {
			case !twice:
				seen[h] = place{d, n}
			case first.doc == d:
				bad("earlier_links[%d] is earlier_links[%d] again.", n, first.n)
			default:
				bad("earlier_links[%d] is earlier_links[%d] of %s, on line %d of %s: a path leads to one document.",
					n, first.n, first.doc.id, first.doc.at, importfile.Member(first.doc.kind))
			}
		}
	}
}
