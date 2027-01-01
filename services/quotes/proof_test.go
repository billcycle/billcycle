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

package quotes_test

import (
	"errors"
	"strings"
	"testing"

	"github.com/billcycle/billcycle/apierr"
	"github.com/billcycle/billcycle/models"
	"github.com/billcycle/billcycle/services/files"
	"github.com/billcycle/billcycle/services/quotes"
	"github.com/billcycle/billcycle/testsupport"
)

// saidYes is the email a customer said yes in, saved as a .eml.
var saidYes = []byte("From: Gerald Park <gerald@northwind-cycles.example>\r\n" +
	"To: sam@fjordworks.example\r\nSubject: Re: Online store\r\n\r\nYes, go ahead.\r\n")

// proof uploads data, called name, as Sam, as the proof of a yes to the
// quote numbered number, failing the test if it cannot.
func (w *world) proof(t *testing.T, number, name string, data []byte) *models.StoredFile {
	t.Helper()
	f, err := w.svc.Proof(t.Context(), w.as("sam"), number, name, data)
	if err != nil {
		t.Fatalf("Proof(%s) = %v", number, err)
	}
	return f
}

// A yes given by email is approved with the email it came in: uploaded, it
// waits unkept; approved with it, it is kept with the decision, which the
// quote's page and the trail name.
func TestApprovingWithItsProof(t *testing.T) {
	w := newWorld(t)
	c := w.customer(t, "Northwind Cycles", "Woodstock", "USD")
	q := w.offered(t, c, nil)
	f := w.proof(t, q.Number, `C:\Mail\Re Online store.eml`, saidYes)
	if f.Purpose != models.FileQuoteProof || f.Name != "Re Online store.eml" || f.ContentType != "message/rfc822" ||
		f.Kept || f.CreatedBy != "Sam Ortiz" {
		t.Fatalf("uploaded %+v, want an unkept proof called Re Online store.eml, from Sam", f)
	}
	a := yes
	a.Proof = f.ID
	p := w.approve(t, q.Number, a)
	if d := p.Decision; d == nil || d.ProofFileID == nil || *d.ProofFileID != f.ID {
		t.Fatalf("decision %+v, want the proof %d named", p.Decision, f.ID)
	}
	if p.Proof == nil || p.Proof.ID != f.ID || p.Proof.Name != f.Name || p.Proof.Content != nil {
		t.Fatalf("page's proof %+v, want file %d without its bytes", p.Proof, f.ID)
	}
	var kept models.StoredFile
	if err := w.db.Take(&kept, f.ID).Error; err != nil || !kept.Kept {
		t.Fatalf("file %d kept = %v (%v), want kept", f.ID, kept.Kept, err)
	}
	if _, ds := w.entry(t, quotes.ActionApprovedFor); ds["proof"] != float64(f.ID) {
		t.Fatalf("the trail says proof %v, want %d", ds["proof"], f.ID)
	}
	// Approved without one, a quote's page names none.
	other := w.offered(t, c, nil)
	if p := w.approve(t, other.Number, yes); p.Decision.ProofFileID != nil || p.Proof != nil {
		t.Fatalf("approved without a proof, the page names %+v", p.Proof)
	}
}

// Only a quote waiting on its customer takes a proof, and only a file a
// proof can be; an approval naming a file that is not its proof is refused,
// keeping nothing, the file it named still unkept.
func TestAProofIsRefused(t *testing.T) {
	w := newWorld(t)
	c := w.customer(t, "Northwind Cycles", "Woodstock", "USD")
	q := w.offered(t, c, nil)
	draft := w.create(t, w.as("sam"), store(c)).Quote
	approved := w.offered(t, c, nil)
	w.approve(t, approved.Number, yes)
	t.Run("uploaded", func(t *testing.T) {
		tests := []struct {
			name   string
			number string
			data   []byte
			code   apierr.Code
			want   string
		}{
			{"for no such quote", "QUO-2026-0404", saidYes, apierr.CodeNotFound, "There is no quote QUO-2026-0404."},
			{"for a draft", draft.Number, saidYes, apierr.CodeConflict,
				draft.Number + " has not been sent: send it, and it can be approved."},
			{"for a quote approved", approved.Number, saidYes, apierr.CodeConflict,
				approved.Number + " was approved already."},
			{"as a page", q.Number, []byte("<html><body>Yes</body></html>"), apierr.CodeValidation,
				"A proof must be a PDF, a PNG or JPEG picture, or a saved email (.eml)."},
			{"too large", q.Number, make([]byte, files.MaxCopy+1), apierr.CodeTooLarge,
				"The file is larger than 10 MB, the most this takes."},
		}
		for _, tt := range tests {
			t.Run(tt.name, func(t *testing.T) {
				_, err := w.svc.Proof(t.Context(), w.as("sam"), tt.number, "yes.eml", tt.data)
				if e, ok := apierr.As(err); !ok || e.Code != tt.code || e.Message != tt.want {
					t.Fatalf("Proof = %v, want %s %q", err, tt.code, tt.want)
				}
			})
		}
		var n int64
		w.db.Model(&models.StoredFile{}).Count(&n)
		if n != 0 {
			t.Fatalf("%d files kept, want none", n)
		}
	})
	t.Run("named", func(t *testing.T) {
		mine := w.proof(t, q.Number, "yes.eml", saidYes)
		other, err := w.files.Put(t.Context(), files.Upload{
			Purpose: models.FileTaxCertificate, Name: "st-5.pdf", Data: []byte("%PDF-1.7\n"), By: w.as("sam"),
		})
		if err != nil {
			t.Fatal(err)
		}
		tests := []struct {
			name  string
			proof uint64
			on    string
			want  string
		}{
			{"a file that is not there", 4040, today, "The file chosen is no longer here: choose it again."},
			{"a file uploaded for something else", other.ID, today,
				"The file chosen was uploaded for something else: choose it again here."},
			{"its own, on a day before it was sent", mine.ID, "2026-12-07",
				"It was sent on December 8, 2026: they approved it that day or after."},
		}
		for _, tt := range tests {
			t.Run(tt.name, func(t *testing.T) {
				a := yes
				a.Proof, a.On = tt.proof, tt.on
				_, err := w.svc.Approve(t.Context(), w.as("sam"), q.Number, a)
				if e, ok := apierr.As(err); !ok || e.Code != apierr.CodeValidation || e.Message != tt.want {
					t.Fatalf("Approve = %v, want %q", err, tt.want)
				}
				var decisions, kept int64
				w.db.Model(&models.QuoteDecision{}).Where("quote_id = ?", q.ID).Count(&decisions)
				w.db.Model(&models.StoredFile{}).Where("kept = ?", true).Count(&kept)
				if decisions != 0 || kept != 0 || w.fresh(t, q.Number).Status != models.QuotePending {
					t.Fatalf("%d decisions, %d files kept, want nothing changed", decisions, kept)
				}
			})
		}
	})
}

// A statement the database refuses on the way to a proof kept is the
// server's failure, said as what was being done, and keeps nothing.
func TestWhenTheDatabaseFailsOnAProof(t *testing.T) {
	w := newWorld(t)
	c := w.customer(t, "Northwind Cycles", "Woodstock", "USD")
	q := w.offered(t, c, nil)
	server := func(t *testing.T, err error, want string) {
		t.Helper()
		if !errors.Is(err, testsupport.ErrInjected) || !strings.Contains(err.Error(), want) {
			t.Fatalf("got %v, want the failure to %s", err, want)
		}
		if _, ok := apierr.As(err); ok {
			t.Fatalf("got %v, want a failure of the server's", err)
		}
	}
	t.Run("uploading it", func(t *testing.T) {
		tests := []struct {
			name  string
			fault testsupport.Fault
			want  string
		}{
			{"finding the quote", testsupport.Fault{Op: testsupport.Query, Table: "quotes"}, "find quote"},
			{"keeping the file", testsupport.Fault{Op: testsupport.Create, Table: "stored_files"},
				"keep the quote_proof"},
		}
		for _, tt := range tests {
			t.Run(tt.name, func(t *testing.T) {
				testsupport.Fail(t, w.db, tt.fault)
				_, err := w.svc.Proof(t.Context(), w.as("sam"), q.Number, "yes.eml", saidYes)
				server(t, err, tt.want)
			})
		}
	})
	f := w.proof(t, q.Number, "yes.eml", saidYes)
	a := yes
	a.Proof = f.ID
	t.Run("keeping it", func(t *testing.T) {
		tests := []struct {
			name  string
			fault testsupport.Fault
			want  string
		}{
			{"finding the file", testsupport.Fault{Op: testsupport.Query, Table: "stored_files"}, "find file"},
			{"keeping the file", testsupport.Fault{Op: testsupport.Update, Table: "stored_files"}, "keep file"},
		}
		for _, tt := range tests {
			t.Run(tt.name, func(t *testing.T) {
				t.Run("fails", func(t *testing.T) {
					testsupport.Fail(t, w.db, tt.fault)
					_, err := w.svc.Approve(t.Context(), w.as("sam"), q.Number, a)
					server(t, err, tt.want)
				})
				var decisions int64
				w.db.Model(&models.QuoteDecision{}).Count(&decisions)
				if decisions != 0 || w.fresh(t, q.Number).Status != models.QuotePending {
					t.Fatalf("%d decisions kept, want none", decisions)
				}
			})
		}
	})
	w.approve(t, q.Number, a)
	t.Run("reading it back", func(t *testing.T) {
		testsupport.Fail(t, w.db, testsupport.Fault{Op: testsupport.Query, Table: "stored_files"})
		_, err := w.svc.Page(t.Context(), q.Number)
		server(t, err, "find file")
	})
}
