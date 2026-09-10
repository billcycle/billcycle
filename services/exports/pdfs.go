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

package exports

import (
	"archive/zip"
	"context"
	"fmt"
	"path"
	"strings"
	"unicode"
	"unicode/utf8"

	"github.com/billcycle/billcycle/models"
)

// pdfWeight is how many rows of a CSV file drawing one PDF counts as, in
// how far an export has come: drawing a document takes about as long as
// writing that many rows, so that the time left is told fairly.
const pdfWeight = 20

// folders are the folder an export of everything keeps the PDFs of each
// kind of document in, by the kind, as the drawers name it.
var folders = map[string]string{
	models.LinkInvoice: "invoices", models.LinkQuote: "quotes", models.LinkReceipt: "receipts",
	models.DocumentCreditNote: "credit-notes",
}

// document is a document whose PDF an export of everything holds: its kind,
// as the drawers name it, and its ID.
type document struct {
	kind string
	id   uint64
}

// documents are the documents whose PDFs an export of everything holds:
// every invoice sent, which has its number, every quote sent, the receipt of
// every payment whose money came in, and every credit note, each kind in
// the order its CSV file lists it.
func (r *records) documents() []document {
	var out []document
	for _, inv := range r.invoices {
		if inv.Number != nil {
			out = append(out, document{models.LinkInvoice, inv.ID})
		}
	}
	for _, q := range r.quotes {
		if q.Status != models.QuoteDraft {
			out = append(out, document{models.LinkQuote, q.ID})
		}
	}
	for _, p := range r.payments {
		if p.Status != models.PaymentPending && p.Status != models.PaymentFailed {
			out = append(out, document{models.LinkReceipt, p.ID})
		}
	}
	for _, n := range r.creditNotes {
		out = append(out, document{models.DocumentCreditNote, n.ID})
	}
	return out
}

// writePDFs draws the PDF of each of docs, one at a time, as the email
// that carries one attaches it, and writes it into z, in its kind's
// folder, under the name Settings › Invoices & quotes gives a document's
// file, made one every system can keep (entryName) and the only one of its
// name in its folder (names). A document that cannot be drawn fails the
// export: an export of everything holds every one.
func (s *Service) writePDFs(ctx context.Context, z *zip.Writer, docs []document, m *meter) error {
	taken := names{}
	for _, d := range docs {
		if err := ctx.Err(); err != nil {
			return err
		}
		pdf, err := s.sources.Documents.Attachment(ctx, d.kind, d.id)
		if err != nil {
			return fmt.Errorf("draw the %s with id %d: %w", d.kind, d.id, err)
		}
		folder := folders[d.kind]
		name := folder + "/" + taken.unique(folder, entryName(pdf.Name, folder, ".pdf"))
		w, err := s.create(z, name, zip.Deflate)
		if err != nil {
			return err
		}
		if _, err := w.Write(pdf.Data); err != nil {
			return fmt.Errorf("write %s: %w", name, err)
		}
		m.did(pdfWeight)
	}
	return nil
}

// device is whether name is one Windows keeps for a device, which no file
// of its may have before its first dot, whatever its case: CON, PRN, AUX,
// NUL, COM1 to COM9 and LPT1 to LPT9.
func device(name string) bool {
	name = strings.ToUpper(strings.TrimSpace(name))
	switch name {
	case "CON", "PRN", "AUX", "NUL":
		return true
	}
	return len(name) == 4 && (strings.HasPrefix(name, "COM") || strings.HasPrefix(name, "LPT")) &&
		name[3] >= '1' && name[3] <= '9'
}

// maxName is the longest a file's name in an export may be, in bytes, its
// extension and the number that tells two of one name apart included: well
// within the 255 each system's folders take.
const maxName = 200

// entryName is name, a file's name, made one that every system opening
// the ZIP keeps as a file of its folder: no slash or backslash, which would
// make it a path, and none of the marks a Windows folder refuses, each put
// as a space, spaces run together; no dot or space to start it, which
// would hide it or make it the folder above, nor to end it before its
// extension, which Windows drops; not a name Windows keeps for a device;
// not too long; and ending in ext, ".pdf" for a document's, in whichever
// case name has it. A name left with nothing is called after its folder.
func entryName(name, folder, ext string) string {
	name = strings.Map(func(r rune) rune {
		if strings.ContainsRune(`/\:*?"<>|`, r) || unicode.IsControl(r) {
			return ' '
		}
		return r
	}, name)
	if own := path.Ext(name); strings.EqualFold(own, ext) {
		name, ext = strings.TrimSuffix(name, own), own
	}
	base := strings.Trim(strings.Join(strings.Fields(name), " "), ". ")
	for len(base)+len(ext) > maxName-len(" (99999)") {
		_, size := utf8.DecodeLastRuneInString(base)
		base = strings.TrimRight(base[:len(base)-size], ". ")
	}
	if base == "" {
		base = folder
	}
	if first, _, _ := strings.Cut(base, "."); device(first) {
		base = "_" + base
	}
	return base + ext
}

// names are the names taken in each folder of an export, in lower case, as
// a folder that does not tell case apart compares them.
type names map[string]map[string]bool

// unique is name, or when another file in folder has it already, whatever
// its case, the name with the first number from 2 that makes it the only
// one: "INV-0042 (2).pdf". It takes the name it gives.
func (n names) unique(folder, name string) string {
	taken, ok := n[folder]
	if !ok {
		taken = map[string]bool{}
		n[folder] = taken
	}
	ext := path.Ext(name)
	base := strings.TrimSuffix(name, ext)
	out := name
	for i := 2; taken[strings.ToLower(out)]; i++ {
		out = fmt.Sprintf("%s (%d)%s", base, i, ext)
	}
	taken[strings.ToLower(out)] = true
	return out
}
