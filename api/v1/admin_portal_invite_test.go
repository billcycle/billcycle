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
	"net/http"
	"strings"
	"testing"

	"github.com/billcycle/billcycle/models"
)

// emailsTo are the templates of the emails queued to address, the first
// first, and the parameters each kept.
func (a *api) emailsTo(address string) ([]string, []map[string]any) {
	a.t.Helper()
	var rows []models.Email
	if err := a.db.Where("to_address = ?", address).Order("id").Find(&rows).Error; err != nil {
		a.t.Fatal(err)
	}
	templates, kept := make([]string, 0, len(rows)), make([]map[string]any, 0, len(rows))
	for _, e := range rows {
		templates, kept = append(templates, e.Template), append(kept, e.Kept)
	}
	return templates, kept
}

// A customer added with the invitation asked for has its contact emailed
// the invitation, which Activity says Sam sent, and is marked invited; one
// added without it is emailed nothing. The contact signs in with the
// invitation's link.
func TestInvitingACustomersContact(t *testing.T) {
	a := newAPI(t, "http://localhost:8080")
	sam := billing(t, a)

	invited := harborPine()
	invited["invite"] = true
	rec := a.do(request{method: http.MethodPost, path: "/api/v1/admin/customers", cookie: sam, body: invited})
	expect(t, rec, http.StatusCreated, "")
	hp := decode[customerBody](t, rec)
	if row := a.customerRow(hp.Slug); row.PortalInvitedAt == nil || row.PortalVisitedAt != nil {
		t.Fatalf("added: %+v", row)
	}
	if templates, kept := a.emailsTo("billing@harborpine.example"); len(templates) != 1 || templates[0] != "portal_invite" ||
		kept[0]["by"] != "Sam Ortiz" || kept[0]["days"] != float64(7) || kept[0]["customer"] != "Harbor & Pine Dental" {
		t.Fatalf("emailed %v %v", templates, kept)
	}
	var e models.Activity
	if err := a.db.Order("id DESC").Take(&e).Error; err != nil {
		t.Fatal(err)
	}
	if e.Action != "portal.invited" || e.ActorName != "Sam Ortiz" ||
		e.Details != `{"contact":"Dana Whitfield","name":"Harbor & Pine Dental","to":"billing@harborpine.example"}` {
		t.Fatalf("the trail: %+v", e)
	}

	// Kestrel Law was added without one (billing's own customer).
	if templates, _ := a.emailsTo("billing@kestrel.example"); len(templates) != 0 {
		t.Fatalf("kestrel was emailed %v", templates)
	}
	if row := a.customerRow("kestrel-law"); row.PortalInvitedAt != nil {
		t.Fatalf("kestrel: %+v", row)
	}

	// Harbor & Pine's contact signs in with the invitation's link.
	link, _ := a.signInLinkOf(a.customerRow(hp.Slug).ID, "portal_invite")
	_, token, _ := strings.Cut(link, "#")
	expect(t, a.do(request{method: http.MethodPost, path: "/api/v1/portal/sessions", body: map[string]string{"token": token}}),
		http.StatusCreated, "")
	if row := a.customerRow(hp.Slug); row.PortalVisitedAt == nil {
		t.Fatalf("after signing in: %+v", row)
	}
}

// customerRow is the customer with slug as it is kept.
func (a *api) customerRow(slug string) models.Customer {
	a.t.Helper()
	var c models.Customer
	if err := a.db.Where("slug = ?", slug).First(&c).Error; err != nil {
		a.t.Fatal(err)
	}
	return c
}
