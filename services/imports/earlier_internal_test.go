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
	"strings"
	"testing"

	"github.com/billcycle/billcycle/services/imports/importfile"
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
			"earlier_links.\ninvoices.jsonl, line 19, inv-summit-january: it is a draft, which was never sent, and " +
			"carries no earlier_links."},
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
