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
