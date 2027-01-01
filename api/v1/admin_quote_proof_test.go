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
	"testing"

	"github.com/billcycle/billcycle/models"
	"github.com/billcycle/billcycle/testsupport"
)

// proofBody is a file uploaded as the proof of a yes, as the API sends it.
type proofBody struct {
	ID          uint64 `json:"id"`
	Name        string `json:"name"`
	ContentType string `json:"content_type"`
	Bytes       int64  `json:"bytes"`
}

// provenBody is a quote's page as the API sends it once approved, with the
// proof of the yes.
type provenBody struct {
	Decision *struct {
		Proof *proofBody `json:"proof"`
	} `json:"decision"`
}

// sentQuote is a quote for Kestrel Law, written and sent by sam, as its
// page's path.
func (a *api) sentQuote(sam *http.Cookie, today string) string {
	a.t.Helper()
	rec := a.do(request{method: http.MethodPost, path: "/api/v1/admin/quotes", cookie: sam,
		body: planBody("kestrel-law", today)})
	expect(a.t, rec, http.StatusCreated, "")
	path := "/api/v1/admin/quotes/" + decode[quoteBody](a.t, rec).Number
	expect(a.t, a.do(request{method: http.MethodPost, path: path + "/send", cookie: sam, body: map[string]any{
		"to": []string{"billing@kestrel.example"}, "subject": "Your quote", "message": "Hi Maya,\n\nHere it is.",
	}}), http.StatusOK, "")
	return path
}

// Approve for them takes the email the yes came in as its proof, uploaded
// by those who may approve a quote for its customer, and kept with the
// approval, which names it. Whoever may read the customers downloads it,
// as an attachment; until the approval keeps it, nobody can. A file that
// cannot be a proof is refused, and so is a proof for a quote that cannot
// be approved.
func TestTheProofOfAYesThroughTheAPI(t *testing.T) {
	a := newAPI(t, "http://localhost:8080")
	sam := billing(t, a)
	today := a.quoteToday(sam)
	path := a.sentQuote(sam, today)
	email := []byte("From: Maya Brooks <billing@kestrel.example>\r\nSubject: Re: Your quote\r\n\r\nYes, please.\r\n")

	a.member("pat", "Pat Lee", models.RoleStaff, patPassword)
	pat := a.signIn("pat", patPassword, "")
	expect(t, a.upload(path+"/proofs", pat, "yes.eml", email, nil), http.StatusForbidden, "forbidden")
	expect(t, a.do(request{method: http.MethodPost, path: path + "/proofs", cookie: sam,
		body: map[string]any{"file": "yes"}}), http.StatusBadRequest, "bad_request")
	expect(t, a.upload(path+"/proofs", sam, "yes.html", []byte("<html><body>Yes</body></html>"), nil),
		http.StatusUnprocessableEntity, "validation_failed")
	expect(t, a.upload("/api/v1/admin/quotes/QUO-2026-0404/proofs", sam, "yes.eml", email, nil),
		http.StatusNotFound, "not_found")

	rec := a.upload(path+"/proofs", sam, "Re Your quote.eml", email, nil)
	expect(t, rec, http.StatusCreated, "")
	proof := decode[proofBody](t, rec)
	if proof.ID == 0 || proof.Name != "Re Your quote.eml" || proof.ContentType != "message/rfc822" ||
		proof.Bytes != int64(len(email)) {
		t.Fatalf("uploaded %+v", proof)
	}
	file := fmt.Sprintf("/api/v1/admin/files/%d", proof.ID)
	// Until the approval keeps it, it is nobody's to download.
	expect(t, a.do(request{method: http.MethodGet, path: file, cookie: sam}), http.StatusNotFound, "not_found")

	rec = a.do(request{method: http.MethodPost, path: path + "/approve", cookie: sam, body: map[string]any{
		"by": "Maya Brooks", "how": "email", "on": today, "version": 1, "proof": proof.ID,
	}})
	expect(t, rec, http.StatusOK, "")
	if d := decode[provenBody](t, rec).Decision; d == nil || d.Proof == nil || *d.Proof != proof {
		t.Fatalf("decision %+v, want the proof %+v", d, proof)
	}
	expect(t, a.upload(path+"/proofs", sam, "yes.eml", email, nil), http.StatusConflict, "conflict")

	a.member("vic", "Vic Moss", models.RoleViewer, kimPassword)
	vic := a.signIn("vic", kimPassword, "")
	rec = a.do(request{method: http.MethodGet, path: file, cookie: vic})
	expect(t, rec, http.StatusOK, "")
	h := rec.Header()
	if h.Get("Content-Type") != "message/rfc822" ||
		h.Get("Content-Disposition") != `attachment; filename="Re Your quote.eml"; filename*=UTF-8''Re%20Your%20quote.eml` ||
		h.Get("Content-Security-Policy") != "default-src 'none'; sandbox" || !bytes.Equal(rec.Body.Bytes(), email) {
		t.Errorf("downloaded %v: %q", h, rec.Body)
	}

	// The brand's pictures are not downloaded here, nor is what is not
	// there; nobody signed out downloads anything.
	logo := a.uploaded(sam)
	for _, tt := range []struct {
		name, path string
		cookie     *http.Cookie
		status     int
		code       string
	}{
		{"a logo", fmt.Sprintf("/api/v1/admin/files/%d", logo), sam, http.StatusNotFound, "not_found"},
		{"no such file", "/api/v1/admin/files/4040", sam, http.StatusNotFound, "not_found"},
		{"no number", "/api/v1/admin/files/proof", sam, http.StatusBadRequest, "bad_request"},
		{"signed out", file, nil, http.StatusUnauthorized, "unauthorized"},
	} {
		t.Run(tt.name, func(t *testing.T) {
			expect(t, a.do(request{method: http.MethodGet, path: tt.path, cookie: tt.cookie}), tt.status, tt.code)
		})
	}

	// A quote approved without a proof names none.
	other := a.sentQuote(sam, today)
	rec = a.do(request{method: http.MethodPost, path: other + "/approve", cookie: sam, body: map[string]any{
		"by": "Maya Brooks", "how": "phone", "on": today, "version": 1,
	}})
	expect(t, rec, http.StatusOK, "")
	if d := decode[provenBody](t, rec).Decision; d == nil || d.Proof != nil {
		t.Errorf("decision %+v, want no proof", d)
	}
	t.Run("when the database fails", func(t *testing.T) {
		testsupport.Fail(t, a.db, testsupport.Fault{Op: testsupport.Query, Table: "stored_files"})
		failed(t, a.do(request{method: http.MethodGet, path: file, cookie: sam}))
	})
}

// uploaded is a logo uploaded by sam and saved as the business's own, by
// its file's ID.
func (a *api) uploaded(sam *http.Cookie) uint64 {
	a.t.Helper()
	a.ownLogo(sam, 500)
	var f models.StoredFile
	if err := a.db.Where("purpose = ?", models.FileLogo).Take(&f).Error; err != nil {
		a.t.Fatal(err)
	}
	return f.ID
}
