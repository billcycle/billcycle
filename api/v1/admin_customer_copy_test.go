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

package v1_test

import (
	"bytes"
	"fmt"
	"net/http"
	"strings"
	"testing"

	"github.com/billcycle/billcycle/models"
	"github.com/billcycle/billcycle/testsupport"
)

// copyBody is a file uploaded as a copy of a certificate, as the API sends
// it.
type copyBody struct {
	ID          uint64 `json:"id"`
	Name        string `json:"name"`
	ContentType string `json:"content_type"`
	Bytes       int64  `json:"bytes"`
}

// copiedBody is a customer as their page reads them, with the copy of their
// certificate.
type copiedBody struct {
	Slug          string    `json:"slug"`
	ExemptionCopy *copyBody `json:"exemption_copy"`
}

// A copy of an exempt customer's certificate is uploaded by whoever may add
// and change customers, before there is a customer to name it, and kept
// with the customer saved naming it, which their page then names. Whoever
// may read the customers downloads it. A file that is not a PDF or a
// picture is refused.
func TestACopyOfTheCertificateThroughTheAPI(t *testing.T) {
	a := newAPI(t, "http://localhost:8080")
	a.member("sam", "Sam Ortiz", models.RoleAdmin, samPassword)
	sam := a.signIn("sam", samPassword, "")
	a.member("vic", "Vic Moss", models.RoleViewer, kimPassword)
	vic := a.signIn("vic", kimPassword, "")
	scan := []byte("%PDF-1.7\n1 0 obj\n<<>>\nendobj\n")
	const copies = "/api/v1/admin/customers/exemption-copies"

	expect(t, a.upload(copies, vic, "st-5.pdf", scan, nil), http.StatusForbidden, "forbidden")
	expect(t, a.upload(copies, sam, "st-5.html", []byte("<html><body>ST-5</body></html>"), nil),
		http.StatusUnprocessableEntity, "validation_failed")
	expect(t, a.do(request{method: http.MethodPost, path: copies, cookie: sam, body: map[string]any{"file": "x"}}),
		http.StatusBadRequest, "bad_request")
	rec := a.upload(copies, sam, "ST-5 Harbor.pdf", scan, nil)
	expect(t, rec, http.StatusCreated, "")
	copied := decode[copyBody](t, rec)
	if copied.ID == 0 || copied.Name != "ST-5 Harbor.pdf" || copied.ContentType != "application/pdf" ||
		copied.Bytes != int64(len(scan)) {
		t.Fatalf("uploaded %+v", copied)
	}
	file := fmt.Sprintf("/api/v1/admin/files/%d", copied.ID)
	expect(t, a.do(request{method: http.MethodGet, path: file, cookie: vic}), http.StatusNotFound, "not_found")

	body := harborPine()
	body["tax_exempt"], body["exemption_certificate"], body["exemption_copy"] = true, "ST-5 0042", copied.ID
	rec = a.do(request{method: http.MethodPost, path: "/api/v1/admin/customers", cookie: sam, body: body})
	expect(t, rec, http.StatusCreated, "")
	path := "/api/v1/admin/customers/" + decode[copiedBody](t, rec).Slug
	rec = a.do(request{method: http.MethodGet, path: path, cookie: vic})
	expect(t, rec, http.StatusOK, "")
	if got := decode[copiedBody](t, rec).ExemptionCopy; got == nil || *got != copied {
		t.Fatalf("their page names %+v, want %+v", got, copied)
	}
	// A list names no copy, as it says nothing of their tax.
	if rec := a.do(request{method: http.MethodGet, path: "/api/v1/admin/customers", cookie: sam}); strings.Contains(
		rec.Body.String(), "exemption_copy") {
		t.Errorf("the list names copies: %s", rec.Body)
	}
	rec = a.do(request{method: http.MethodGet, path: file, cookie: vic})
	expect(t, rec, http.StatusOK, "")
	if rec.Header().Get("Content-Type") != "application/pdf" || !bytes.Equal(rec.Body.Bytes(), scan) ||
		!strings.HasPrefix(rec.Header().Get("Content-Disposition"), `attachment; filename="ST-5 Harbor.pdf"`) {
		t.Errorf("downloaded %v", rec.Header())
	}

	t.Run("when the database fails", func(t *testing.T) {
		testsupport.Fail(t, a.db, testsupport.Fault{Op: testsupport.Query, Table: "stored_files"})
		failed(t, a.do(request{method: http.MethodGet, path: path, cookie: sam}))
	})

	// No longer exempt, they keep no copy.
	body["tax_exempt"] = false
	expect(t, a.do(request{method: http.MethodPut, path: path, cookie: sam, body: body}), http.StatusOK, "")
	rec = a.do(request{method: http.MethodGet, path: path, cookie: sam})
	if got := decode[copiedBody](t, rec).ExemptionCopy; got != nil {
		t.Errorf("no longer exempt, their page names %+v", got)
	}
}
