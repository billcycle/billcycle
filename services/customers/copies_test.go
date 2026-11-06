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

	"github.com/billcycle/billcycle/apierr"
	"github.com/billcycle/billcycle/models"
	"github.com/billcycle/billcycle/services/customers"
	"github.com/billcycle/billcycle/services/files"
	"github.com/billcycle/billcycle/testsupport"
)

// signedPDF is a scan of a signed certificate, as far as its bytes need be.
var signedPDF = []byte("%PDF-1.7\n1 0 obj\n<<>>\nendobj\n")

// copied uploads a copy of a certificate as Sam, failing the test if it
// cannot.
func (w *world) copied(t *testing.T, name string) *models.StoredFile {
	t.Helper()
	f, err := w.svc.UploadCopy(t.Context(), sam, name, signedPDF)
	if err != nil {
		t.Fatalf("UploadCopy(%s) = %v", name, err)
	}
	return f
}

// kept reports whether the file with id is kept.
func (w *world) kept(t *testing.T, id uint64) bool {
	t.Helper()
	var f models.StoredFile
	if err := w.db.Select("kept").Take(&f, id).Error; err != nil {
		t.Fatal(err)
	}
	return f.Kept
}

// An exempt customer is saved with the copy of their certificate attached on
// their form, which is kept as they are and named on their page; another
// copy replaces it, as a change of the certificate. A customer who is not
// exempt keeps none, and the file sent with them stays unkept.
func TestACopyOfTheCertificate(t *testing.T) {
	w := newWorld(t, oneCurrency())
	first := w.copied(t, `C:\Scans\ST-5 Harbor.pdf`)
	if first.Purpose != models.FileTaxCertificate || first.Name != "ST-5 Harbor.pdf" ||
		first.ContentType != "application/pdf" || first.Kept {
		t.Fatalf("uploaded %+v, want an unkept certificate called ST-5 Harbor.pdf", first)
	}
	in := harbor()
	in.Exempt, in.Certificate, in.Copy = true, "ST-5 0042", first.ID
	c := w.add(t, in)
	if c.ExemptionCopyID == nil || *c.ExemptionCopyID != first.ID || !w.kept(t, first.ID) {
		t.Fatalf("added naming %v, want copy %d kept", c.ExemptionCopyID, first.ID)
	}
	got, err := w.svc.Copy(t.Context(), c)
	if err != nil || got.ID != first.ID || got.Name != "ST-5 Harbor.pdf" || got.Content != nil {
		t.Fatalf("Copy = %+v, %v, want file %d without its bytes", got, err, first.ID)
	}

	fieldsOf := func() []string {
		t.Helper()
		entries := w.entries(t)
		var d struct{ Fields []string }
		if err := json.Unmarshal([]byte(entries[len(entries)-1].Details), &d); err != nil {
			t.Fatal(err)
		}
		return d.Fields
	}
	// Saved again with the same copy, nothing changed.
	before := len(w.entries(t))
	if _, err := w.svc.Change(t.Context(), admin, c.Slug, in); err != nil {
		t.Fatal(err)
	}
	if n := len(w.entries(t)); n != before {
		t.Fatalf("%d entries after saving nothing new, want %d", n, before)
	}
	second := w.copied(t, "ST-5 Harbor, renewed.pdf")
	in.Copy = second.ID
	changed, err := w.svc.Change(t.Context(), admin, c.Slug, in)
	if err != nil || changed.ExemptionCopyID == nil || *changed.ExemptionCopyID != second.ID || !w.kept(t, second.ID) {
		t.Fatalf("changed to %v, %v, want copy %d kept", changed.ExemptionCopyID, err, second.ID)
	}
	if f := fieldsOf(); !slices.Equal(f, []string{"exemption_certificate"}) {
		t.Errorf("fields %q, want the certificate alone", f)
	}

	in.Exempt = false
	changed, err = w.svc.Change(t.Context(), admin, c.Slug, in)
	if err != nil || changed.ExemptionCopyID != nil {
		t.Fatalf("no longer exempt = %v, %v, want no copy", changed.ExemptionCopyID, err)
	}
	if got, err := w.svc.Copy(t.Context(), changed); got != nil || err != nil {
		t.Fatalf("Copy = %+v, %v, want none", got, err)
	}

	other := w.copied(t, "ST-5 Kestrel.pdf")
	sent := customers.Input{Name: "Kestrel Law", Email: "billing@kestrel.example", Copy: other.ID}
	if k := w.add(t, sent); k.ExemptionCopyID != nil || w.kept(t, other.ID) {
		t.Fatalf("not exempt, named %v, kept %v; want none kept", k.ExemptionCopyID, w.kept(t, other.ID))
	}
}

// A copy is a PDF or a picture; a customer saved naming a file that is not
// there, or one uploaded for something else, is refused, and nothing is
// kept.
func TestACopyIsRefused(t *testing.T) {
	w := newWorld(t, oneCurrency())
	_, err := w.svc.UploadCopy(t.Context(), sam, "st-5.eml", []byte("From: a@example.com\r\n\r\nHi\r\n"))
	if e, ok := apierr.As(err); !ok || e.Code != apierr.CodeValidation ||
		e.Message != "A copy of the certificate must be a PDF, or a PNG or JPEG picture." {
		t.Fatalf("UploadCopy(eml) = %v", err)
	}
	proof, err := w.files.Put(t.Context(), files.Upload{
		Purpose: models.FileQuoteProof, Name: "yes.pdf", Data: signedPDF, By: sam,
	})
	if err != nil {
		t.Fatal(err)
	}
	saved := w.add(t, harbor())
	tests := []struct {
		name string
		copy uint64
		want string
	}{
		{"a file that is not there", 4040, "The file chosen is no longer here: choose it again."},
		{"a proof of a quote", proof.ID, "The file chosen was uploaded for something else: choose it again here."},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			in := customers.Input{Name: "Kestrel Law", Email: "billing@kestrel.example", Exempt: true, Copy: tt.copy}
			_, err := w.svc.Add(t.Context(), sam, in)
			if e, ok := apierr.As(err); !ok || e.Code != apierr.CodeValidation || e.Message != tt.want {
				t.Fatalf("Add = %v, want %q", err, tt.want)
			}
			change := harbor()
			change.Exempt, change.Copy = true, tt.copy
			_, err = w.svc.Change(t.Context(), admin, saved.Slug, change)
			if e, ok := apierr.As(err); !ok || e.Message != tt.want {
				t.Fatalf("Change = %v, want %q", err, tt.want)
			}
			var n int64
			w.db.Model(&models.Customer{}).Count(&n)
			if n != 1 || w.stored(t, saved.ID).TaxExempt || w.kept(t, proof.ID) {
				t.Fatalf("%d customers, the one saved changed or the proof kept: want nothing changed", n)
			}
		})
	}
}

// A service without files takes no copy, and says so as the server's
// failure; a customer with none needs none.
func TestACopyWithoutFiles(t *testing.T) {
	w := newWorld(t, oneCurrency())
	bare := customers.New(w.db, oneCurrency(), customers.Options{}, testsupport.Logger())
	none := "keep the copy of the certificate: the service has no files"
	if _, err := bare.UploadCopy(t.Context(), sam, "st-5.pdf", signedPDF); err == nil || err.Error() != none {
		t.Errorf("UploadCopy = %v, want %q", err, none)
	}
	in := harbor()
	in.Exempt, in.Copy = true, w.copied(t, "st-5.pdf").ID
	if _, err := bare.Add(t.Context(), sam, in); err == nil || err.Error() != none {
		t.Errorf("Add = %v, want %q", err, none)
	}
	c := w.add(t, in)
	if _, err := bare.Copy(t.Context(), c); err == nil || err.Error() != none {
		t.Errorf("Copy = %v, want %q", err, none)
	}
	if got, err := bare.Copy(t.Context(), &models.Customer{}); got != nil || err != nil {
		t.Errorf("Copy of none = %+v, %v", got, err)
	}
}

// A statement the database refuses on the way to a copy kept, or read, is
// the server's failure, said as what was being done.
func TestWhenTheDatabaseFailsOnACopy(t *testing.T) {
	w := newWorld(t, oneCurrency())
	in := harbor()
	in.Exempt, in.Copy = true, w.copied(t, "st-5.pdf").ID
	c := w.add(t, in)
	server := func(t *testing.T, err error, want string) {
		t.Helper()
		if !errors.Is(err, testsupport.ErrInjected) || !strings.Contains(err.Error(), want) {
			t.Fatalf("got %v, want the failure to %s", err, want)
		}
	}
	t.Run("keeping it", func(t *testing.T) {
		in := in
		in.Copy = w.copied(t, "st-5, renewed.pdf").ID
		testsupport.Fail(t, w.db, testsupport.Fault{Op: testsupport.Update, Table: "stored_files"})
		_, err := w.svc.Change(t.Context(), admin, c.Slug, in)
		server(t, err, "keep file")
	})
	t.Run("reading it", func(t *testing.T) {
		testsupport.Fail(t, w.db, testsupport.Fault{Op: testsupport.Query, Table: "stored_files"})
		_, err := w.svc.Copy(t.Context(), c)
		server(t, err, "find file")
	})
}
