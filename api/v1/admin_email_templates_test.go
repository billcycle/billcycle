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
	"compress/flate"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/billcycle/billcycle/config"
	"github.com/billcycle/billcycle/models"
	"github.com/billcycle/billcycle/testsupport"
	"github.com/billcycle/billcycle/utils"
)

type templatesBody struct {
	Items []struct {
		Kind     string       `json:"kind"`
		Customer bool         `json:"customer"`
		LastSent *string      `json:"last_sent"`
		Edited   []editedBody `json:"edited"`
	} `json:"items"`
	Languages []string `json:"languages"`
}

type editedBody struct {
	Language string `json:"language"`
	By       string `json:"by"`
	At       string `json:"at"`
	Broken   string `json:"broken"`
}

type templateBody struct {
	Kind       string      `json:"kind"`
	Customer   bool        `json:"customer"`
	Permission string      `json:"permission"`
	Language   string      `json:"language"`
	Subject    string      `json:"subject"`
	HTML       string      `json:"html"`
	Edited     *editedBody `json:"edited"`
	Required   []string    `json:"required"`
	Variables  []struct {
		Name  string `json:"name"`
		About string `json:"about"`
		List  bool   `json:"list"`
	} `json:"variables"`
}

// variable is the name of each of b's variables, in its order.
func (b templateBody) variable() []string {
	out := []string{}
	for _, v := range b.Variables {
		out = append(out, v.Name)
	}
	return out
}

// overdueTemplate is the overdue reminder as the drawing writes it, with
// Powered by at its foot and the invoice's PO number in it.
const overdueTemplate = `<!DOCTYPE html>
<html lang="{{customer.language}}">
<body>
<p>Hello {{contact.first_name}},</p>
<p>Invoice {{invoice.number}} was due on {{invoice.due_date}}. PO {{invoice.po_number}}.</p>
<a href="{{invoice.pay_url}}" style="background:{{brand.accent}}">View and pay</a>
{{brand.powered_by}}
</body>
</html>`

// Settings › Email templates through the API: every kind listed, one
// opened, saved, previewed as it is typed, from an email sent and by name,
// sent as a test, and reset; what a role that only reads settings may do of
// it; and a custom field a template writes kept in emails.
func TestEmailTemplatesThroughTheAPI(t *testing.T) {
	a := newAPIFor(t, config.Config{App: config.AppConfig{PublicURL: "http://localhost:8080", MailSender: config.MailLog}})
	a.member("sortiz", "Sam Ortiz", models.RoleAdmin, samPassword)
	sam := a.signIn("sortiz", samPassword, computerUA)
	expect(t, a.do(request{method: http.MethodPatch, path: "/api/v1/admin/settings/general", cookie: sam,
		body: map[string]any{"business_name": "Fjord Works", "billing_email": "billing@fjord.example"}}), http.StatusOK, "")
	list := func() templatesBody {
		t.Helper()
		rec := a.do(request{method: http.MethodGet, path: "/api/v1/admin/email-templates", cookie: sam})
		expect(t, rec, http.StatusOK, "")
		return decode[templatesBody](t, rec)
	}

	got := list()
	if len(got.Items) != 34 || got.Items[0].Kind != "invoice" || !got.Items[0].Customer || got.Items[0].LastSent != nil ||
		got.Items[0].Edited == nil || len(got.Items[0].Edited) != 0 || got.Items[33].Kind != "password_reset" ||
		got.Items[33].Customer || got.Items[32].Kind != "project_budget" || got.Items[32].Customer ||
		!slices.Equal(got.Languages, utils.Languages()) {
		t.Fatalf("listed %+v", got)
	}

	// The PO number, in emails, which the template writes.
	po := a.addFields(sam, map[string]any{"on": "invoice", "kind": "text", "name": "PO number", "in_emails": true}).
		field(t, "po_number")

	rec := a.do(request{method: http.MethodGet, path: "/api/v1/admin/email-templates/overdue", cookie: sam})
	expect(t, rec, http.StatusOK, "")
	own := decode[templateBody](t, rec)
	if own.Kind != "overdue" || !own.Customer || own.Permission != "settings.billing" || own.Language != "en" || own.Edited != nil ||
		own.Subject != "Overdue: invoice was due {{invoice.due_short}}" || !strings.HasPrefix(own.HTML, "<!DOCTYPE html>") ||
		!slices.Equal(own.Required, []string{"invoice.pay_url", "brand.powered_by"}) ||
		own.variable()[0] != "contact.name" || !slices.Contains(own.variable(), "invoice.po_number") {
		t.Fatalf("opened %+v", own)
	}
	rec = a.do(request{method: http.MethodGet, path: "/api/v1/admin/email-templates/autopay_removed", cookie: sam})
	expect(t, rec, http.StatusOK, "")
	removed := decode[templateBody](t, rec)
	if at := slices.Index(removed.variable(), "autopay.invoices"); at < 0 || !removed.Variables[at].List ||
		removed.Variables[at].About == "" {
		t.Fatalf("autopay removed's variables %+v", removed.Variables)
	}
	for _, path := range []string{"/api/v1/admin/email-templates/overdue?language=sv", "/api/v1/admin/email-templates/no_such_email"} {
		expect(t, a.do(request{method: http.MethodGet, path: path, cookie: sam}), http.StatusNotFound, "not_found")
	}

	// Saved, it is listed as edited; refused, it names the line.
	path := "/api/v1/admin/email-templates/overdue/en"
	rec = a.do(request{method: http.MethodPut, path: path, cookie: sam,
		body: map[string]any{"subject": "Overdue: {{invoice.number}}", "html": overdueTemplate}})
	expect(t, rec, http.StatusOK, "")
	if saved := decode[templateBody](t, rec); saved.Edited == nil || saved.Edited.By != "Sam Ortiz" ||
		saved.Subject != "Overdue: {{invoice.number}}" || saved.HTML != overdueTemplate {
		t.Fatalf("saved %+v", saved)
	}
	rec = a.do(request{method: http.MethodPut, path: path, cookie: sam,
		body: map[string]any{"subject": "Overdue", "html": strings.Replace(overdueTemplate, "{{invoice.number}}", "{{invoice.gone}}", 1)}})
	expect(t, rec, http.StatusUnprocessableEntity, "validation_failed")
	if e := decode[errorBody](t, rec); e.Error != "The HTML, line 5: {{invoice.gone}} is not a variable this email knows." ||
		e.Details["field"] != "html" || e.Details["line"] != float64(5) {
		t.Fatalf("refused %+v", e)
	}
	if items := list().Items; items[2].Kind != "overdue" || len(items[2].Edited) != 1 || items[2].Edited[0].By != "Sam Ortiz" {
		t.Fatalf("listed the overdue reminder as %+v", items[2])
	}

	// A sending to preview it with.
	sent := models.Email{Template: "overdue", Language: "en", ToName: "Dana Fields", ToAddress: "dana@harborpine.example",
		Subject: "Overdue: invoice was due Nov 24", ParamsSealed: "x", Status: models.EmailSent, CreatedAt: time.Now(),
		UpdatedAt: time.Now(), Kept: map[string]any{"first": "Dana", "number": "INV-2026-0042", "due": "Nov 24, 2026"}}
	if err := a.db.Create(&sent).Error; err != nil {
		t.Fatal(err)
	}
	rec = a.do(request{method: http.MethodGet, path: "/api/v1/admin/email-templates/overdue/samples", cookie: sam})
	expect(t, rec, http.StatusOK, "")
	samples := decode[struct {
		Items []struct {
			ID       uint64   `json:"id"`
			At       string   `json:"at"`
			To       []string `json:"to"`
			Customer string   `json:"customer"`
			Number   string   `json:"number"`
		} `json:"items"`
	}](t, rec)
	if len(samples.Items) != 1 || samples.Items[0].ID != sent.ID || !slices.Equal(samples.Items[0].To, []string{sent.ToAddress}) ||
		samples.Items[0].Number != "INV-2026-0042" || samples.Items[0].Customer != "" || samples.Items[0].At == "" {
		t.Fatalf("samples %+v", samples)
	}
	type previewBody struct {
		Subject string `json:"subject"`
		HTML    string `json:"html"`
	}
	previews := "/api/v1/admin/email-templates/overdue/previews"
	for _, tt := range []struct {
		name    string
		sample  uint64
		subject string
		has     string
	}{
		{"by name", 0, "Overdue: {{invoice.number}}", "<p>Hello {{contact.first_name}},</p>"},
		{"from the email sent", sent.ID, "Overdue: INV-2026-0042", "<p>Hello Dana,</p>"},
	} {
		rec := a.do(request{method: http.MethodPost, path: previews, cookie: sam, body: map[string]any{
			"subject": "Overdue: {{invoice.number}}", "html": overdueTemplate, "sample": tt.sample,
		}})
		expect(t, rec, http.StatusOK, "")
		if p := decode[previewBody](t, rec); p.Subject != tt.subject || !strings.Contains(p.HTML, tt.has) {
			t.Fatalf("%s: previewed %+v", tt.name, p)
		}
	}
	expect(t, a.do(request{method: http.MethodPost, path: previews, cookie: sam, body: map[string]any{
		"language": "en", "subject": "Overdue", "html": "<p>{{invoice.pay_url}}</p>",
	}}), http.StatusUnprocessableEntity, "validation_failed")

	// A test, to Sam's own address, which MAIL_SENDER=log writes to the log.
	type testBody struct {
		To      string `json:"to"`
		Sent    bool   `json:"sent"`
		Problem string `json:"problem"`
	}
	tests := "/api/v1/admin/email-templates/overdue/tests"
	rec = a.do(request{method: http.MethodPost, path: tests, cookie: sam, body: map[string]any{
		"subject": "Overdue: {{invoice.number}}", "html": overdueTemplate, "sample": sent.ID,
	}})
	expect(t, rec, http.StatusOK, "")
	if got := decode[testBody](t, rec); got != (testBody{To: "sortiz@harborpine.example", Sent: true}) {
		t.Fatalf("tested %+v", got)
	}

	// Lee only reads settings: Lee may preview, not save, reset or test.
	a.member("lchen", "Lee Chen", models.RoleViewer, leePassword)
	lee := a.signIn("lchen", leePassword, computerUA)
	expect(t, a.do(request{method: http.MethodGet, path: "/api/v1/admin/email-templates", cookie: lee}), http.StatusOK, "")
	expect(t, a.do(request{method: http.MethodPost, path: previews, cookie: lee, body: map[string]any{
		"subject": "Overdue", "html": overdueTemplate,
	}}), http.StatusOK, "")
	for _, r := range []request{
		{method: http.MethodPut, path: path, cookie: lee, body: map[string]any{"subject": "Overdue", "html": overdueTemplate}},
		{method: http.MethodDelete, path: path, cookie: lee},
		{method: http.MethodPost, path: tests, cookie: lee, body: map[string]any{"subject": "Overdue", "html": overdueTemplate}},
	} {
		expect(t, a.do(r), http.StatusForbidden, "forbidden")
	}

	// Somebody with no address of their own has nowhere to send a test.
	pat := a.member("pmoss", "Pat Moss", models.RoleBilling, patPassword)
	if err := a.db.Model(pat).Update("email", "").Error; err != nil {
		t.Fatal(err)
	}
	expect(t, a.do(request{method: http.MethodPost, path: tests, cookie: a.signIn("pmoss", patPassword, computerUA),
		body: map[string]any{"subject": "Overdue", "html": overdueTemplate}}), http.StatusUnprocessableEntity, "validation_failed")

	// The PO number stays, and stays in emails, while the template writes it.
	field := fmt.Sprintf("/api/v1/admin/custom-fields/%d", po.ID)
	rec = a.do(request{method: http.MethodDelete, path: field, cookie: sam})
	expect(t, rec, http.StatusConflict, "in_use")
	if e := decode[errorBody](t, rec); e.Details["template"] != "overdue" || e.Details["language"] != "en" {
		t.Fatalf("refused %+v", e)
	}
	rec = a.do(request{method: http.MethodPut, path: field, cookie: sam, body: map[string]any{
		"on": "invoice", "kind": "text", "name": "PO number", "in_emails": false,
	}})
	expect(t, rec, http.StatusConflict, "in_use")
	if e := decode[errorBody](t, rec); e.Details["field"] != "in_emails" {
		t.Fatalf("refused %+v", e)
	}

	// Reset: BillCycle's own again, once.
	rec = a.do(request{method: http.MethodDelete, path: path, cookie: sam})
	expect(t, rec, http.StatusOK, "")
	if reset := decode[templateBody](t, rec); reset.Edited != nil || reset.Subject != own.Subject {
		t.Fatalf("reset %+v", reset)
	}
	expect(t, a.do(request{method: http.MethodDelete, path: path, cookie: sam}), http.StatusNotFound, "not_found")
	var entries []models.Activity
	if err := a.db.Where("action LIKE ?", "settings.template_%").Order("id").Find(&entries).Error; err != nil {
		t.Fatal(err)
	}
	if len(entries) != 2 || entries[0].Action != "settings.template_changed" || entries[1].Action != "settings.template_reset" ||
		entries[1].Details != `{"language":"en","template":"overdue"}` {
		t.Fatalf("the Activity page has %+v", entries)
	}
	// With the template gone, the field may go.
	expect(t, a.do(request{method: http.MethodDelete, path: field, cookie: sam}), http.StatusOK, "")

	// What is not a template, and an email there is none of, are refused.
	for _, r := range []request{
		{method: http.MethodPut, path: path, cookie: sam, raw: []byte("{")},
		{method: http.MethodPost, path: previews, cookie: sam, raw: []byte("{")},
		{method: http.MethodPost, path: tests, cookie: sam, raw: []byte("{")},
	} {
		expect(t, a.do(r), http.StatusUnprocessableEntity, "validation_failed")
	}
	expect(t, a.do(request{method: http.MethodGet, path: "/api/v1/admin/email-templates/no_such_email/samples", cookie: sam}),
		http.StatusNotFound, "not_found")
}

// goes is the HTML the mail worker sends of e, which waits, opened as the
// worker opens it.
func (a *api) goes(e models.Email) string {
	a.t.Helper()
	b, err := a.keys.OpenWritten(*e.Written)
	if err != nil {
		a.t.Fatal(err)
	}
	if b, err = io.ReadAll(flate.NewReader(bytes.NewReader(b))); err != nil {
		a.t.Fatal(err)
	}
	var out struct{ HTML string }
	if err := json.Unmarshal(b, &out); err != nil {
		a.t.Fatal(err)
	}
	return out.HTML
}

// listed is Emails as whoever cookie is for reads it, as the API sends it.
func (a *api) listed(cookie *http.Cookie) string {
	a.t.Helper()
	rec := a.do(request{method: http.MethodGet, path: "/api/v1/admin/emails", cookie: cookie})
	expect(a.t, rec, http.StatusOK, "")
	return rec.Body.String()
}

// The password reset email lets whoever has its link in to a staff account,
// so changing what it says takes what resetting a password does. Billing, who
// changes every other template, reads this one, previews it and changes
// nothing; an Admin types their password again first. Not even an Admin's
// gives the link away: Emails lists none, and the email has it once, as the
// address of the <a> that whoever it is to follows.
func TestTheResetEmailsTemplateTakesAnAdmin(t *testing.T) {
	a := newAPIFor(t, config.Config{App: config.AppConfig{PublicURL: "http://localhost:8080", MailSender: config.MailLog}})
	admin := a.member("sortiz", "Sam Ortiz", models.RoleAdmin, samPassword)
	a.member("lchen", "Lee Chen", models.RoleBilling, leePassword)
	sam, lee := a.signIn("sortiz", samPassword, computerUA), a.signIn("lchen", leePassword, computerUA)
	// An address for email to be from, or no test could go.
	expect(t, a.do(request{method: http.MethodPatch, path: "/api/v1/admin/settings/general", cookie: sam,
		body: map[string]any{"billing_email": "billing@fjord.example"}}), http.StatusOK, "")

	const path = "/api/v1/admin/email-templates/password_reset"
	written := map[string]any{"subject": "Choose a new password",
		"html": `<html><body><a href="{{reset.url}}">Choose a new password</a></body></html>`}
	changes := func(cookie *http.Cookie) []request {
		return []request{
			{method: http.MethodPut, path: path + "/en", cookie: cookie, body: written},
			{method: http.MethodPost, path: path + "/tests", cookie: cookie, body: written},
			{method: http.MethodDelete, path: path + "/en", cookie: cookie},
		}
	}
	rec := a.do(request{method: http.MethodGet, path: path, cookie: lee})
	expect(t, rec, http.StatusOK, "")
	if own := decode[templateBody](t, rec); own.Permission != "staff.reset_passwords" || own.Customer {
		t.Fatalf("opened %+v", own)
	}
	expect(t, a.do(request{method: http.MethodPost, path: path + "/previews", cookie: lee, body: written}), http.StatusOK, "")
	for _, r := range changes(lee) {
		rec := a.do(r)
		expect(t, rec, http.StatusForbidden, "forbidden")
		if e := decode[errorBody](t, rec); e.Details["permission"] != "staff.reset_passwords" {
			t.Errorf("%s: refused %+v", r.method, e)
		}
	}

	if err := a.db.Model(&models.StaffSession{}).Where("1 = 1").
		Update("recent_auth_at", time.Now().Add(-16*time.Minute)).Error; err != nil {
		t.Fatal(err)
	}
	for _, r := range changes(sam) {
		expect(t, a.do(r), http.StatusForbidden, "recent_sign_in_required")
	}
	if n := a.rows(&models.EmailTemplate{}); n != 0 {
		t.Fatalf("%d templates saved by nobody who may", n)
	}
	expect(t, a.do(request{method: http.MethodPost, path: "/api/v1/admin/sessions/current/confirmations", cookie: sam,
		body: map[string]string{"password": samPassword}}), http.StatusCreated, "")

	for _, tt := range []struct{ field, subject, html string }{
		{"subject", "Choose a new password {{reset.url}}", `<a href="{{reset.url}}">Choose a new password</a>`},
		{"html", "Choose a new password", `<a href="{{reset.url}}">Choose a new password</a>` +
			`<img src="https://x.example/p.png?l={{reset.url}}" alt="">`},
	} {
		rec := a.do(request{method: http.MethodPut, path: path + "/en", cookie: sam,
			body: map[string]any{"subject": tt.subject, "html": tt.html}})
		expect(t, rec, http.StatusUnprocessableEntity, "validation_failed")
		if e := decode[errorBody](t, rec); e.Details["field"] != tt.field || e.Details["line"] != float64(1) {
			t.Errorf("the link in the %s is refused as %+v", tt.field, e)
		}
	}
	rec = a.do(changes(sam)[0])
	expect(t, rec, http.StatusOK, "")
	if saved := decode[templateBody](t, rec); saved.Edited == nil || saved.Edited.By != "Sam Ortiz" {
		t.Fatalf("saved %+v", saved)
	}

	expect(t, a.do(request{method: http.MethodPost, path: "/api/v1/admin/password-resets",
		body: map[string]string{"username": "sortiz"}}), http.StatusOK, "")
	link, e := a.resetLink(admin.ID)
	_, token, _ := strings.Cut(link, "#")
	if goes := a.goes(e); token == "" || strings.Count(goes, token) != 1 || !strings.Contains(goes, `<a href="`+link+`">`) {
		t.Errorf("the email that goes: %s", goes)
	}
	if all := a.listed(lee); strings.Contains(all, token) || strings.Contains(all, "/admin/reset") {
		t.Errorf("Emails lists the link: %s", all)
	}
	for _, r := range changes(sam)[1:] {
		expect(t, a.do(r), http.StatusOK, "")
	}
}

// Nor does Billing read a customer's link or code by what an email says: the
// link that signs them in and their support code are refused in a subject,
// and Emails lists neither once each has been emailed.
func TestNoTemplateGivesACustomersLinkOrCodeAway(t *testing.T) {
	a := standIn(t)
	billing(t, a)
	a.member("lchen", "Lee Chen", models.RoleBilling, leePassword)
	lee := a.signIn("lchen", leePassword, computerUA)
	a.kestrelSavesACard(t)
	for _, tt := range []struct{ kind, subject, html string }{
		{"signin_link", "Sign in {{portal.signin_url}}", `<a href="{{portal.signin_url}}">Sign in</a>`},
		{"support_code", "Code {{support.code}}", `<p>{{support.code}}</p>`},
	} {
		path := "/api/v1/admin/email-templates/" + tt.kind + "/en"
		rec := a.do(request{method: http.MethodPut, path: path, cookie: lee,
			body: map[string]any{"subject": tt.subject, "html": tt.html + "{{brand.powered_by}}"}})
		expect(t, rec, http.StatusUnprocessableEntity, "validation_failed")
		if e := decode[errorBody](t, rec); e.Details["field"] != "subject" {
			t.Errorf("%s refused as %+v", tt.kind, e)
		}
		expect(t, a.do(request{method: http.MethodPut, path: path, cookie: lee,
			body: map[string]any{"subject": "Yours", "html": tt.html + "{{brand.powered_by}}"}}), http.StatusOK, "")
	}

	var kestrel models.Customer
	if err := a.db.Where("slug = ?", "kestrel-law").Take(&kestrel).Error; err != nil {
		t.Fatal(err)
	}
	expect(t, a.do(request{method: http.MethodPost, path: codePath, cookie: lee}), http.StatusOK, "")
	token := a.askForLink(kestrel.ID, kestrel.Email)
	all := a.listed(lee)
	if strings.Count(all, `"subject":"Yours"`) != 2 {
		t.Fatalf("Emails lists %s", all)
	}
	for _, held := range []string{token, a.supportCode(t)} {
		if held == "" || strings.Contains(all, held) {
			t.Errorf("Emails lists %q: %s", held, all)
		}
	}
}

// The templates that cannot be read are the server's failure, which it does
// not send.
func TestEmailTemplatesCannotBeRead(t *testing.T) {
	a := newAPI(t, "http://localhost:8080")
	a.member("sortiz", "Sam Ortiz", models.RoleAdmin, samPassword)
	sam := a.signIn("sortiz", samPassword, computerUA)
	testsupport.Fail(t, a.db, testsupport.Fault{Op: testsupport.Query, Table: "email_templates"})
	failed(t, a.do(request{method: http.MethodGet, path: "/api/v1/admin/email-templates", cookie: sam}))
}
