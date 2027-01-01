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
	"fmt"
	"net/http"
	"strings"
	"testing"

	"github.com/billcycle/billcycle/models"
)

// A link opens the document it was sent with and nothing else, even once the
// database was put back from a backup made before it was sent, and has given
// its ID again to the link to another customer's invoice. The other
// customer's opens theirs, and reads the same each time staff see it.
func TestALinkOpensNothingElseAfterARestore(t *testing.T) {
	a := newAPI(t, "http://localhost:8080")
	sam := billing(t, a)
	hp := a.harborCustomer()
	kestrels := sentDraft(t, a, sam)
	emailed, staffs := tokenOf(t, a.emailed()[0]), tokenOf(t, kestrels.StaffLink)
	open := func(token, path string) (int, string) {
		t.Helper()
		rec := a.do(request{method: http.MethodGet, path: "/api/v1/links/" + token + path})
		return rec.Code, rec.Body.String()
	}
	for _, token := range []string{emailed, staffs} {
		if code, body := open(token, ""); code != http.StatusOK || !strings.Contains(body, "Kestrel Law") {
			t.Fatalf("Kestrel Law's link: %d %s", code, body)
		}
	}

	// The backup put back holds none of Kestrel's links, and the next ones
	// made take their IDs, as the count they come from was put back with it.
	idsOf := func() (ids []uint64) {
		t.Helper()
		if err := a.db.Model(&models.DocumentLink{}).Order("id").Pluck("id", &ids).Error; err != nil {
			t.Fatal(err)
		}
		return ids
	}
	lost := idsOf()
	if err := a.db.Where("id IN ?", lost).Delete(&models.DocumentLink{}).Error; err != nil {
		t.Fatal(err)
	}
	body := redesignBody(hp.Slug)
	body["send_to"], body["title"] = []string{"billing@harborpine.example"}, "Front desk refresh"
	d := decode[draftBody](t, a.do(request{method: http.MethodPost, path: "/api/v1/admin/invoices", cookie: sam, body: body}))
	rec := a.do(request{method: http.MethodPost, path: fmt.Sprintf("/api/v1/admin/invoices/drafts/%d/send", d.ID), cookie: sam,
		body: sendBody("billing@harborpine.example")})
	expect(t, rec, http.StatusOK, "")
	number := decode[sentBody](t, rec).Number
	made := idsOf()
	if len(made) != len(lost) {
		t.Fatalf("%d links made, want %d as before", len(made), len(lost))
	}
	for i, id := range made {
		if err := a.db.Model(&models.DocumentLink{}).Where("id = ?", id).Update("id", lost[i]).Error; err != nil {
			t.Fatal(err)
		}
	}

	for name, token := range map[string]string{"the one emailed": emailed, "staff's": staffs} {
		for _, path := range []string{"", "/pdf"} {
			if code, body := open(token, path); code != http.StatusNotFound || strings.Contains(body, "Harbor") {
				t.Errorf("%s, sent before the restore, at %q: %d %s; want it to open nothing", name, path, code, body)
			}
		}
	}
	page := func() string {
		t.Helper()
		rec := a.do(request{method: http.MethodGet, path: "/api/v1/admin/invoices/" + number, cookie: sam})
		expect(t, rec, http.StatusOK, "")
		return decode[sentBody](t, rec).StaffLink
	}
	link := page()
	if again := page(); again != link {
		t.Errorf("staff see the link %s, then %s: want the same each time", link, again)
	}
	if code, body := open(tokenOf(t, link), ""); code != http.StatusOK || !strings.Contains(body, "Harbor") {
		t.Errorf("Harbor & Pine's own: %d %s", code, body)
	}
}

// Somebody taken off a customer's people by its account owner is off its
// links at once: what they were emailed opens neither the invoice nor the
// quote, nor their PDFs, answers nothing, and has no fresh one sent in its
// place, not after every link is revoked either. The links others were sent
// to the same documents still open them, and are renewed.
func TestSomebodyTakenOffIsOffTheirLinks(t *testing.T) {
	a := newAPI(t, "http://localhost:8080")
	sam := billing(t, a)
	var kestrel models.Customer
	if err := a.db.Where("slug = ?", "kestrel-law").Take(&kestrel).Error; err != nil {
		t.Fatal(err)
	}
	const mayas, owens = "billing@kestrel.example", "owen@marsh-books.example"
	owen := a.joins(kestrel, "Owen Marsh", owens, models.MemberQuotes)
	d := decode[draftBody](t, a.do(request{method: http.MethodPost, path: "/api/v1/admin/invoices", cookie: sam,
		body: redesignBody("kestrel-law")}))
	expect(t, a.do(request{method: http.MethodPost, path: fmt.Sprintf("/api/v1/admin/invoices/drafts/%d/send", d.ID),
		cookie: sam, body: sendBody(mayas, owens)}), http.StatusOK, "")
	quote := a.draftQuote(sam, a.quoteToday(sam))
	expect(t, a.do(request{method: http.MethodPost, path: "/api/v1/admin/quotes/" + quote + "/send", cookie: sam,
		body: map[string]any{"to": []string{mayas, owens}, "subject": "Q", "message": "Hi."}}), http.StatusOK, "")
	invoices, quotes := a.emailed(), a.quoteLinks()
	paths := func(i int) []string {
		return []string{"/api/v1/links/" + tokenOf(t, invoices[i]), "/api/v1/quote-links/" + quoteToken(t, quotes[i])}
	}
	opens := func(when string, paths []string) {
		t.Helper()
		for _, path := range paths {
			expect(t, a.do(request{method: http.MethodGet, path: path}), http.StatusOK, "")
			expect(t, a.do(request{method: http.MethodGet, path: path + "/pdf"}), http.StatusOK, "")
		}
		if t.Failed() {
			t.Fatal(when)
		}
	}
	opens("before anybody is taken off", append(paths(0), paths(1)...))
	terms := decode[answeredBody](t, a.do(request{method: http.MethodGet, path: paths(1)[1]})).Terms

	expect(t, a.do(request{method: http.MethodDelete, path: fmt.Sprintf("/api/v1/portal/people/%d", owen.ID),
		cookie: a.kestrelSignedIn()}), http.StatusNoContent, "")
	stopped := func() {
		t.Helper()
		emails := a.rows(&models.Email{})
		for _, path := range paths(1) {
			rec := a.do(request{method: http.MethodGet, path: path})
			expect(t, rec, http.StatusGone, "link_expired")
			if e := decode[errorBody](t, rec); e.Details["sent_to"] != "" || strings.Contains(rec.Body.String(), "marsh-books") {
				t.Errorf("%s offers a fresh link: %s", path, rec.Body)
			}
			expect(t, a.do(request{method: http.MethodGet, path: path + "/pdf"}), http.StatusGone, "link_expired")
			expect(t, a.do(request{method: http.MethodPost, path: path + "/renewals"}), http.StatusConflict, "conflict")
		}
		expect(t, a.do(request{method: http.MethodPost, path: paths(1)[1] + "/approve",
			body: map[string]any{"version": 1, "name": "Owen Marsh", "agreed": true, "terms": terms}}), http.StatusGone, "link_expired")
		if n := a.rows(&models.Email{}); n != emails {
			t.Errorf("%d emails, want the %d there were", n, emails)
		}
	}
	stopped()
	opens("once Owen is taken off", paths(0))
	if n := a.rows(&models.Quote{}, "number = ? AND status = ?", quote, models.QuotePending); n != 1 {
		t.Error("the quote is answered")
	}

	expect(t, a.do(request{method: http.MethodPost, path: revocationsPath, cookie: sam,
		body: map[string]any{"reason": "A bookkeeper left"}}), http.StatusCreated, "")
	stopped()
	for _, path := range paths(0) {
		rec := a.do(request{method: http.MethodPost, path: path + "/renewals"})
		expect(t, rec, http.StatusOK, "")
		if !strings.Contains(rec.Body.String(), "b•••g@kestrel.example") {
			t.Errorf("%s renewed: %s", path, rec.Body)
		}
	}
}
