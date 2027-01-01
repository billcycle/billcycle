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
	"net/http"
	"regexp"
	"strconv"
	"strings"
	"testing"
	"time"

	"github.com/billcycle/billcycle/models"
	"github.com/billcycle/billcycle/testsupport"
)

// A sent invoice's PDF, from its page and from its link: shown in the
// browser, or saved under the name Settings gives it, and never kept by a
// cache.
func TestPDFsThroughTheAPI(t *testing.T) {
	a := newAPI(t, "http://localhost:8080")
	sam := billing(t, a)
	sent := sentDraft(t, a, sam)
	name := sent.Number + " Kestrel Law.pdf"
	encoded := sent.Number + "%20Kestrel%20Law.pdf"
	link := "/api/v1/links/" + tokenOf(t, a.emailed()[0]) + "/pdf"
	for _, c := range []struct {
		path   string
		cookie *http.Cookie
		kind   string
	}{
		{"/api/v1/admin/invoices/" + sent.Number + "/pdf", sam, "inline"},
		{"/api/v1/admin/invoices/" + sent.Number + "/pdf?download=1", sam, "attachment"},
		{link, nil, "inline"},
		{link + "?download=1", nil, "attachment"},
	} {
		rec := a.do(request{method: http.MethodGet, path: c.path, cookie: c.cookie})
		expect(t, rec, http.StatusOK, "")
		h := rec.Header()
		if h.Get("Content-Type") != "application/pdf" || h.Get("Cache-Control") != "no-store" ||
			h.Get("Content-Disposition") != c.kind+`; filename="`+name+`"; filename*=UTF-8''`+encoded ||
			!bytes.HasPrefix(rec.Body.Bytes(), []byte("%PDF-")) {
			t.Errorf("%s: %v, starting %q", c.path, h, rec.Body.Bytes()[:min(8, rec.Body.Len())])
		}
	}
}

// Whoever may see an invoice may open its PDF, and its link opens it to
// anybody; an invoice nobody has, a link that opens nothing and a link that
// has run out are refused as their pages are; and a database that fails is
// a 500 that says nothing of why.
func TestPDFsRefused(t *testing.T) {
	a := newAPI(t, "http://localhost:8080")
	sam := billing(t, a)
	a.member("kpark", "Kim Park", models.RoleViewer, kimPassword)
	kim := a.signIn("kpark", kimPassword, computerUA)
	sent := sentDraft(t, a, sam)
	pdf := "/api/v1/admin/invoices/" + sent.Number + "/pdf"
	link := "/api/v1/links/" + tokenOf(t, a.emailed()[0]) + "/pdf"
	tests := []struct {
		name   string
		cookie *http.Cookie
		path   string
		status int
		code   string
	}{
		{"a Viewer opens one", kim, pdf, http.StatusOK, ""},
		{"nobody opens one", nil, pdf, http.StatusUnauthorized, ""},
		{"an invoice nobody has", sam, "/api/v1/admin/invoices/INV-1999-0042/pdf", http.StatusNotFound, "not_found"},
		{"a link that opens nothing", nil, "/api/v1/links/nothing/pdf", http.StatusNotFound, "not_found"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			expect(t, a.do(request{method: http.MethodGet, path: tt.path, cookie: tt.cookie}), tt.status, tt.code)
		})
	}
	for name, c := range map[string]struct {
		fault testsupport.Fault
		path  string
	}{
		"its page's": {testsupport.Fault{Op: testsupport.Query, Table: "invoices"}, pdf},
		"its link's": {testsupport.Fault{Op: testsupport.Query, Table: "document_links"}, link},
	} {
		t.Run(name+" when the database fails", func(t *testing.T) {
			testsupport.Fail(t, a.db, c.fault)
			rec := a.do(request{method: http.MethodGet, path: c.path, cookie: sam})
			expect(t, rec, http.StatusInternalServerError, "internal_error")
			if strings.Contains(rec.Body.String(), "injected") {
				t.Errorf("the 500 says why: %s", rec.Body)
			}
		})
	}
	if err := a.db.Model(&models.DocumentLink{}).Where("email = ?", "billing@kestrel.example").
		Update("expires_at", time.Now().Add(-time.Minute)).Error; err != nil {
		t.Fatal(err)
	}
	expect(t, a.do(request{method: http.MethodGet, path: link}), http.StatusGone, "link_expired")
}

// The send window offers to attach the PDF as Settings › Invoices & quotes
// says, and the email carries it as the window then says, or as Settings
// says when the window says nothing.
func TestTheSendWindowChoosesWhetherThePDFGoes(t *testing.T) {
	a := newAPI(t, "http://localhost:8080")
	sam := billing(t, a)
	d := decode[draftBody](t, a.do(request{method: http.MethodPost, path: "/api/v1/admin/invoices", cookie: sam,
		body: redesignBody("kestrel-law")}))
	draft := "/api/v1/admin/invoices/drafts/" + strconv.FormatUint(d.ID, 10)
	offered := decode[struct {
		AttachPDF bool `json:"attach_pdf"`
	}](t, a.do(request{method: http.MethodGet, path: draft + "/email", cookie: sam}))
	if !offered.AttachPDF {
		t.Error("the window does not offer the PDF, as Settings does")
	}
	body := sendBody("billing@kestrel.example")
	body["attach_pdf"] = false
	rec := a.do(request{method: http.MethodPost, path: draft + "/send", cookie: sam, body: body})
	expect(t, rec, http.StatusOK, "")
	number := decode[sentBody](t, rec).Number
	expect(t, a.do(request{method: http.MethodPost, path: "/api/v1/admin/invoices/" + number + "/send", cookie: sam,
		body: sendBody("ap@kestrel.example")}), http.StatusOK, "")
	var carried []bool
	if err := a.db.Model(&models.Email{}).Where("template = ?", "invoice").Order("id").Pluck("attach_pdf", &carried).Error; err != nil {
		t.Fatal(err)
	}
	if len(carried) != 2 || carried[0] || !carried[1] {
		t.Errorf("the emails carry the PDF: %v, want [false true]", carried)
	}
}

// A customer's statement, from their page: shown in the browser, or saved
// under its name, for whoever may see customers; from a day that is not one,
// or for a customer nobody has, refused.
func TestStatementsThroughTheAPI(t *testing.T) {
	a := newAPI(t, "http://localhost:8080")
	sam := billing(t, a)
	a.member("kpark", "Kim Park", models.RoleViewer, kimPassword)
	kim := a.signIn("kpark", kimPassword, computerUA)
	sentDraft(t, a, sam)
	path := "/api/v1/admin/customers/kestrel-law/statement"
	named := regexp.MustCompile(`^(inline|attachment); filename="Statement-KL-\d{4}-\d{2}\.pdf"; filename\*=UTF-8''Statement-KL-\d{4}-\d{2}\.pdf$`)
	for _, c := range []struct {
		query  string
		cookie *http.Cookie
		kind   string
	}{{"", sam, "inline"}, {"?download=1", sam, "attachment"}, {"", kim, "inline"}} {
		rec := a.do(request{method: http.MethodGet, path: path + c.query, cookie: c.cookie})
		expect(t, rec, http.StatusOK, "")
		h := rec.Header()
		if h.Get("Content-Type") != "application/pdf" || !named.MatchString(h.Get("Content-Disposition")) ||
			!strings.HasPrefix(h.Get("Content-Disposition"), c.kind) || !bytes.HasPrefix(rec.Body.Bytes(), []byte("%PDF-")) {
			t.Errorf("%s: %v", c.query, h)
		}
	}
	for name, c := range map[string]struct {
		path, code string
		cookie     *http.Cookie
		status     int
	}{
		"from a day that is not one": {path + "?from=soon", "validation_failed", sam, http.StatusUnprocessableEntity},
		"for a customer nobody has":  {"/api/v1/admin/customers/nobody/statement", "not_found", sam, http.StatusNotFound},
		"for nobody signed in":       {path, "", nil, http.StatusUnauthorized},
	} {
		t.Run(name, func(t *testing.T) {
			expect(t, a.do(request{method: http.MethodGet, path: c.path, cookie: c.cookie}), c.status, c.code)
		})
	}
	t.Run("when the database fails", func(t *testing.T) {
		testsupport.Fail(t, a.db, testsupport.Fault{Op: testsupport.Query, Table: "invoices"})
		failed(t, a.do(request{method: http.MethodGet, path: path, cookie: sam}))
	})
}

// The invoices chosen on the list download in one zip, named for today, for
// whoever may see invoices; choosing nothing, or an invoice nobody has, is
// refused.
func TestDownloadingSeveralPDFs(t *testing.T) {
	a := newAPI(t, "http://localhost:8080")
	sam := billing(t, a)
	a.member("kpark", "Kim Park", models.RoleViewer, kimPassword)
	kim := a.signIn("kpark", kimPassword, computerUA)
	first, second := sentDraft(t, a, sam).Number, sentDraft(t, a, sam).Number
	path := "/api/v1/admin/invoices/pdfs?number=" + first + "&number=" + second
	named := regexp.MustCompile(`^attachment; filename="Invoices \d{4}-\d{2}-\d{2}\.zip"; filename\*=UTF-8''Invoices%20\d{4}-\d{2}-\d{2}\.zip$`)
	for _, who := range []*http.Cookie{sam, kim} {
		rec := a.do(request{method: http.MethodGet, path: path, cookie: who})
		expect(t, rec, http.StatusOK, "")
		if h := rec.Header(); h.Get("Content-Type") != "application/zip" || !named.MatchString(h.Get("Content-Disposition")) ||
			!bytes.HasPrefix(rec.Body.Bytes(), []byte("PK")) {
			t.Errorf("the zip: %v", h)
		}
	}
	expect(t, a.do(request{method: http.MethodGet, path: "/api/v1/admin/invoices/pdfs", cookie: sam}),
		http.StatusUnprocessableEntity, "validation_failed")
	expect(t, a.do(request{method: http.MethodGet, path: path + "&number=INV-1999-0042", cookie: sam}), http.StatusNotFound, "not_found")
	expect(t, a.do(request{method: http.MethodGet, path: path}), http.StatusUnauthorized, "")
}
