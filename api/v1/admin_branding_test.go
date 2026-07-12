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
	"encoding/json"
	"fmt"
	"image"
	"image/color"
	"image/png"
	"mime/multipart"
	"net/http"
	"net/http/httptest"
	"regexp"
	"strings"
	"testing"

	"github.com/billcycle/billcycle/models"
	"github.com/billcycle/billcycle/services/audit"
	settingsvc "github.com/billcycle/billcycle/services/settings"
	"github.com/billcycle/billcycle/testsupport"
)

type fileBody struct {
	ID          uint64 `json:"id"`
	Purpose     string `json:"purpose"`
	Name        string `json:"name"`
	ContentType string `json:"content_type"`
	Bytes       int64  `json:"bytes"`
	Width       int    `json:"width"`
	Height      int    `json:"height"`
}

// pngOf is a PNG w by h pixels.
func pngOf(t *testing.T, w, h int) []byte {
	t.Helper()
	img := image.NewNRGBA(image.Rect(0, 0, w, h))
	img.SetNRGBA(0, 0, color.NRGBA{R: 0x2f, G: 0x5b, B: 0xff, A: 0xff})
	var b bytes.Buffer
	if err := png.Encode(&b, img); err != nil {
		t.Fatal(err)
	}
	return b.Bytes()
}

// upload sends data as a form's file, named name, with fields beside it, to
// path as cookie's, as the page sends a file it uploads.
func (a *api) upload(path string, cookie *http.Cookie, name string, data []byte,
	fields map[string]string) *httptest.ResponseRecorder {
	a.t.Helper()
	var b bytes.Buffer
	w := multipart.NewWriter(&b)
	for k, v := range fields {
		if err := w.WriteField(k, v); err != nil {
			a.t.Fatal(err)
		}
	}
	fw, err := w.CreateFormFile("file", name)
	if err != nil {
		a.t.Fatal(err)
	}
	if _, err := fw.Write(data); err != nil {
		a.t.Fatal(err)
	}
	if err := w.Close(); err != nil {
		a.t.Fatal(err)
	}
	return a.do(request{method: http.MethodPost, path: path, raw: b.Bytes(), cookie: cookie,
		header: map[string]string{"Content-Type": w.FormDataContentType()}})
}

// A picture chosen on Settings › Branding is kept for its setting, unkept
// until the page is saved with it, by whoever may change the business's
// settings; anyone else is refused, and so is what is not a picture for one
// of the brand's settings.
func TestUploadingTheBrandsPictures(t *testing.T) {
	a := newAPI(t, "http://localhost:8080")
	a.member("sam", "Sam Ortiz", models.RoleAdmin, samPassword)
	a.member("kim", "Kim Diaz", models.RoleViewer, kimPassword)
	sam := a.signIn("sam", samPassword, computerUA)
	const path = "/api/v1/admin/settings/branding/files"

	rec := a.upload(path, sam, "fjord-works.png", pngOf(t, 600, 120), map[string]string{"purpose": "logo"})
	expect(t, rec, http.StatusCreated, "")
	got := decode[fileBody](t, rec)
	if got.ID == 0 || got.Purpose != "logo" || got.Name != "fjord-works.png" || got.ContentType != "image/png" ||
		got.Width != 600 || got.Height != 120 || got.Bytes == 0 {
		t.Errorf("kept %+v", got)
	}
	var f models.StoredFile
	if err := a.db.Omit("content").Take(&f, got.ID).Error; err != nil || f.Kept || f.CreatedBy != "Sam Ortiz" {
		t.Errorf("stored %+v (%v)", f, err)
	}

	tests := []struct {
		name   string
		cookie *http.Cookie
		file   []byte
		fields map[string]string
		status int
		code   string
	}{
		{"by a viewer", a.signIn("kim", kimPassword, computerUA), pngOf(t, 600, 120),
			map[string]string{"purpose": "logo"}, http.StatusForbidden, "forbidden"},
		{"for no setting", sam, pngOf(t, 600, 120), map[string]string{"purpose": "quote_proof"},
			http.StatusUnprocessableEntity, "validation_failed"},
		{"without a purpose", sam, pngOf(t, 600, 120), nil, http.StatusUnprocessableEntity, "validation_failed"},
		{"an SVG", sam, []byte(`<svg xmlns="http://www.w3.org/2000/svg"/>`), map[string]string{"purpose": "logo"},
			http.StatusUnprocessableEntity, "validation_failed"},
		{"an icon not square", sam, pngOf(t, 64, 32), map[string]string{"purpose": "icon"},
			http.StatusUnprocessableEntity, "validation_failed"},
		{"a logo too large", sam, append(pngOf(t, 600, 120), make([]byte, 2<<20)...),
			map[string]string{"purpose": "logo"}, http.StatusRequestEntityTooLarge, "too_large"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			expect(t, a.upload(path, tt.cookie, "picture.png", tt.file, tt.fields), tt.status, tt.code)
		})
	}
	if n := a.rows(&models.StoredFile{}); n != 1 {
		t.Errorf("%d files kept, want the logo alone", n)
	}
}

// picturesBody is where the pictures Settings › Branding names are served.
type picturesBody struct {
	Logo     string `json:"logo"`
	LogoDark string `json:"logo_dark"`
	Icon     string `json:"icon"`
}

// brandingBody is what a save of Settings › Branding answers, as far as the
// tests read it: the settings as they then stand, and where the pictures are
// served.
type brandingBody struct {
	Changed  []string `json:"changed"`
	Settings struct {
		Pictures *picturesBody `json:"pictures"`
	} `json:"settings"`
}

// Saving Settings › Branding names the pictures uploaded for it, keeps their
// files, and answers where each is served; a picture that is not one of its
// own, and a colour too faint to read white on, are refused beside their
// settings.
func TestSavingTheBranding(t *testing.T) {
	a := newAPI(t, "http://localhost:8080")
	a.member("sam", "Sam Ortiz", models.RoleBilling, samPassword)
	a.member("kim", "Kim Diaz", models.RoleViewer, kimPassword)
	sam := a.signIn("sam", samPassword, computerUA)
	const files = "/api/v1/admin/settings/branding/files"
	const path = "/api/v1/admin/settings/branding"
	put := func(purpose string, w, h int) uint64 {
		t.Helper()
		rec := a.upload(files, sam, purpose+".png", pngOf(t, w, h), map[string]string{"purpose": purpose})
		expect(t, rec, http.StatusCreated, "")
		return decode[fileBody](t, rec).ID
	}
	logo, dark, icon := put("logo", 600, 120), put("logo_dark", 600, 120), put("icon", 64, 64)

	type settingsBody struct {
		Pictures *picturesBody `json:"pictures"`
	}
	read := func() *picturesBody {
		t.Helper()
		rec := a.do(request{method: http.MethodGet, path: "/api/v1/admin/settings", cookie: sam})
		expect(t, rec, http.StatusOK, "")
		return decode[settingsBody](t, rec).Pictures
	}
	if p := read(); p == nil || *p != (picturesBody{}) {
		t.Fatalf("pictures before any is saved: %+v", p)
	}

	rec := a.do(request{method: http.MethodPatch, path: path, cookie: sam,
		body: map[string]any{"logo": logo, "icon": icon, "accent": "#197f64"}})
	expect(t, rec, http.StatusOK, "")
	got := decode[brandingBody](t, rec)
	served := regexp.MustCompile(`^/brand/(logo|icon)-[0-9a-f]{64}\.png$`)
	if p := got.Settings.Pictures; p == nil || !served.MatchString(p.Logo) || !served.MatchString(p.Icon) ||
		p.LogoDark != "" {
		t.Fatalf("answered %s", rec.Body)
	}
	if b := a.settings.Current().Branding; b.Logo != int(logo) || b.Icon != int(icon) || b.Accent != "#197F64" {
		t.Fatalf("the server goes by %+v", b)
	}
	if n := a.rows(&models.StoredFile{}, "kept = ?", true); n != 2 {
		t.Fatalf("%d files kept, want the logo and the icon", n)
	}
	if p := read(); p == nil || *p != *got.Settings.Pictures {
		t.Fatalf("pictures read %+v, want those the save answered", p)
	}

	tests := []struct {
		name    string
		cookie  *http.Cookie
		body    map[string]any
		status  int
		setting string
	}{
		{"by a viewer", a.signIn("kim", kimPassword, computerUA), map[string]any{"logo": dark},
			http.StatusForbidden, ""},
		{"a picture uploaded for another setting", sam, map[string]any{"logo": dark},
			http.StatusUnprocessableEntity, "logo"},
		{"a picture that is not there", sam, map[string]any{"icon": logo + icon + dark},
			http.StatusUnprocessableEntity, "icon"},
		{"a picture below none", sam, map[string]any{"logo_dark": -1}, http.StatusUnprocessableEntity, "logo_dark"},
		{"a colour too faint", sam, map[string]any{"accent": "#20C997"}, http.StatusUnprocessableEntity, "accent"},
		{"a colour that cannot be read", sam, map[string]any{"accent": "teal"}, http.StatusUnprocessableEntity,
			"accent"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			rec := a.do(request{method: http.MethodPatch, path: path, cookie: tt.cookie, body: tt.body})
			expect(t, rec, tt.status, "")
			if tt.setting != "" {
				if e := decode[errorBody](t, rec); e.Details["setting"] != tt.setting {
					t.Fatalf("refused %s, want it beside %s", rec.Body, tt.setting)
				}
			}
		})
	}
	if b := a.settings.Current().Branding; b.Logo != int(logo) || b.LogoDark != 0 || b.Accent != "#197F64" {
		t.Fatalf("the server goes by %+v after the refusals", b)
	}

	// The light version is read for the first time after the save that names
	// it, and when it cannot be, the save stands all the same, answered
	// without where the pictures are.
	t.Run("failing", func(t *testing.T) {
		testsupport.Fail(t, a.db, testsupport.Fault{Op: testsupport.Query, Table: "stored_files", After: 1})
		rec = a.do(request{method: http.MethodPatch, path: path, cookie: sam, body: map[string]any{"logo_dark": dark}})
	})
	expect(t, rec, http.StatusOK, "")
	if got := decode[brandingBody](t, rec); got.Settings.Pictures != nil || a.settings.Current().Branding.LogoDark != int(dark) {
		t.Fatalf("answered %s", rec.Body)
	}
}

// The settings cannot be read while the pictures the branding names cannot
// be found.
func TestTheBrandingThatCannotBeRead(t *testing.T) {
	a := newAPI(t, "http://localhost:8080")
	a.member("sam", "Sam Ortiz", models.RoleAdmin, samPassword)
	sam := a.signIn("sam", samPassword, computerUA)
	rec := a.upload("/api/v1/admin/settings/branding/files", sam, "logo.png", pngOf(t, 600, 120),
		map[string]string{"purpose": "logo"})
	expect(t, rec, http.StatusCreated, "")
	// Saved by the service itself, so that the picture is not read yet.
	if _, err := a.settings.Save(t.Context(), settingsvc.Edit{Section: settingsvc.SectionBranding,
		Actor:  audit.Actor{Kind: models.ActorStaff, Name: "Sam Ortiz"},
		Values: map[string]json.RawMessage{"logo": json.RawMessage(fmt.Sprint(decode[fileBody](t, rec).ID))}}); err != nil {
		t.Fatal(err)
	}
	testsupport.Fail(t, a.db, testsupport.Fault{Op: testsupport.Query, Table: "stored_files"})
	failed(t, a.do(request{method: http.MethodGet, path: "/api/v1/admin/settings", cookie: sam}))
}

// ownLogo is a logo width by 120 pixels, uploaded by sam and saved as the
// business's own, and where it is served.
func (a *api) ownLogo(sam *http.Cookie, width int) string {
	a.t.Helper()
	rec := a.upload("/api/v1/admin/settings/branding/files", sam, "logo.png", pngOf(a.t, width, 120),
		map[string]string{"purpose": "logo"})
	expect(a.t, rec, http.StatusCreated, "")
	rec = a.do(request{method: http.MethodPatch, path: "/api/v1/admin/settings/branding", cookie: sam,
		body: map[string]any{"logo": decode[fileBody](a.t, rec).ID}})
	expect(a.t, rec, http.StatusOK, "")
	return decode[brandingBody](a.t, rec).Settings.Pictures.Logo
}

// headedBody is the logo a document's sheet heads with, as each page that
// draws one is sent it.
type headedBody struct {
	SentAs struct {
		Business struct {
			Logo string `json:"logo"`
		} `json:"business"`
	} `json:"sent_as"`
}

// A document heads with the logo the business had when it was sent, kept
// when the business uploads another, on staff's page, its link's and the
// portal's alike; one sent before the business had a logo of its own keeps
// BillCycle's. A draft heads with the logo the business has now.
func TestTheLogoDocumentsHeadWith(t *testing.T) {
	a := newAPI(t, "http://localhost:8080")
	sam := billing(t, a)
	kestrel := a.kestrelSignedIn()
	heads := func(path string, cookie *http.Cookie) string {
		t.Helper()
		rec := a.do(request{method: http.MethodGet, path: path, cookie: cookie})
		expect(t, rec, http.StatusOK, "")
		return decode[headedBody](t, rec).SentAs.Business.Logo
	}
	drafted := func(kind string) string {
		t.Helper()
		rec := a.do(request{method: http.MethodGet, path: "/api/v1/admin/" + kind + "/choices", cookie: sam})
		expect(t, rec, http.StatusOK, "")
		return decode[struct {
			Business struct {
				Logo string `json:"logo"`
			} `json:"business"`
		}](t, rec).Business.Logo
	}

	before := sentDraft(t, a, sam)
	if got := drafted("invoices"); got != "" {
		t.Fatalf("a draft heads with %q before the business has a logo, want BillCycle's", got)
	}
	first := a.ownLogo(sam, 600)
	sent := sentDraft(t, a, sam)
	number := a.draftQuote(sam, a.quoteToday(sam))
	expect(t, a.do(request{method: http.MethodPost, path: "/api/v1/admin/quotes/" + number + "/send", cookie: sam,
		body: map[string]any{"to": []string{"billing@kestrel.example"}, "subject": "Q", "message": "Hi."}}),
		http.StatusOK, "")
	links, quoteLinks := a.emailed(), a.quoteLinks()
	second := a.ownLogo(sam, 640)
	if first == "" || second == "" || first == second {
		t.Fatalf("logos served at %q, then %q", first, second)
	}

	tests := []struct {
		name   string
		path   string
		cookie *http.Cookie
		want   string
	}{
		{"an invoice sent before, on staff's page", "/api/v1/admin/invoices/" + before.Number, sam, ""},
		{"an invoice sent before, in the portal", "/api/v1/portal/invoices/" + before.Number, kestrel, ""},
		{"an invoice, on staff's page", "/api/v1/admin/invoices/" + sent.Number, sam, first},
		{"an invoice, by its link", "/api/v1/links/" + tokenOf(t, links[len(links)-1]), nil, first},
		{"an invoice, in the portal", "/api/v1/portal/invoices/" + sent.Number, kestrel, first},
		{"a quote, on staff's page", "/api/v1/admin/quotes/" + number, sam, first},
		{"a quote, by its link", "/api/v1/quote-links/" + quoteToken(t, quoteLinks[len(quoteLinks)-1]), nil, first},
		{"a quote, in the portal", "/api/v1/portal/quotes/" + number, kestrel, first},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			if got := heads(tt.path, tt.cookie); got != tt.want {
				t.Errorf("heads with %q, want %q", got, tt.want)
			}
		})
	}
	for _, kind := range []string{"invoices", "quotes"} {
		if got := drafted(kind); got != second {
			t.Errorf("a draft of %s heads with %q, want the logo now, %q", kind, got, second)
		}
	}
}

// draws reports whether a PDF draws a picture w by h pixels.
func draws(pdf []byte, w, h int) bool {
	return bytes.Contains(pdf, fmt.Appendf(nil, "/Width %d\n\t/Height %d\n", w, h))
}

// Every PDF of a document from the business heads with its own logo, and
// says at its foot that it is powered by BillCycle: an invoice, a statement,
// a receipt, a credit note and a quote. An invoice sent before the business
// had a logo of its own keeps BillCycle's, 1200 by 232, and says nothing of
// it at its foot. While the logo cannot be read, none is drawn.
func TestThePDFsHeadWithTheLogo(t *testing.T) {
	a := newAPI(t, "http://localhost:8080")
	sam := billing(t, a)
	before := sentDraft(t, a, sam)
	a.ownLogo(sam, 500)
	sent, payment := paidByCheck(t, a, sam)
	rec := a.do(request{method: http.MethodPost, path: "/api/v1/admin/credit-notes", cookie: sam,
		body: map[string]any{"customer": "kestrel-law", "reason": "Down a day", "amount": 2500}})
	expect(t, rec, http.StatusCreated, "")
	note := decode[creditNoteBody](t, rec).Number
	quote := a.draftQuote(sam, a.quoteToday(sam))

	rec = a.do(request{method: http.MethodGet, path: "/api/v1/admin/invoices/" + before.Number + "/pdf", cookie: sam})
	expect(t, rec, http.StatusOK, "")
	if pdf := rec.Body.Bytes(); !draws(pdf, 1200, 232) || draws(pdf, 500, 120) || draws(pdf, 600, 74) {
		t.Error("the invoice sent before the logo does not head with BillCycle's alone")
	}
	tests := []struct{ name, path string }{
		{"an invoice", "/api/v1/admin/invoices/" + sent.Number + "/pdf"},
		{"a statement", "/api/v1/admin/customers/kestrel-law/statement"},
		{"a receipt", "/api/v1/admin/payments/" + payment + "/receipt"},
		{"a credit note", "/api/v1/admin/credit-notes/" + note + "/pdf"},
		{"a quote", "/api/v1/admin/quotes/" + quote + "/pdf"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			rec := a.do(request{method: http.MethodGet, path: tt.path, cookie: sam})
			expect(t, rec, http.StatusOK, "")
			if pdf := rec.Body.Bytes(); !draws(pdf, 500, 120) || !draws(pdf, 600, 74) || draws(pdf, 1200, 232) {
				t.Error("it does not head with the logo, powered by BillCycle")
			}
			t.Run("failing", func(t *testing.T) {
				testsupport.Fail(t, a.db, testsupport.Fault{Op: testsupport.Query, Table: "stored_files"})
				failed(t, a.do(request{method: http.MethodGet, path: tt.path, cookie: sam}))
			})
		})
	}
}

// An email looks as the business does when it is written: headed with its
// logo, from the address BillCycle is reached at, its button in its accent,
// and powered by BillCycle at its foot.
func TestEmailsLookAsTheBusinessDoes(t *testing.T) {
	a := newAPI(t, "http://localhost:8080")
	sam := billing(t, a)
	logo := a.ownLogo(sam, 500)
	expect(t, a.do(request{method: http.MethodPatch, path: "/api/v1/admin/settings/branding", cookie: sam,
		body: map[string]any{"accent": "#197F64"}}), http.StatusOK, "")
	sentDraft(t, a, sam)
	var e models.Email
	if err := a.db.Where("template = ?", "invoice").Order("id DESC").Take(&e).Error; err != nil {
		t.Fatal(err)
	}
	rec := a.do(request{method: http.MethodGet, path: fmt.Sprintf("/api/v1/admin/emails/%d/message", e.ID),
		cookie: sam})
	expect(t, rec, http.StatusOK, "")
	html := decode[messageBody](t, rec).HTML
	for _, want := range []string{
		`<img src="http://localhost:8080` + logo + `" width="117" height="28" alt="BillCycle"`,
		`<td style="background:#197f64;`, `alt="Powered by BillCycle"`,
	} {
		if !strings.Contains(html, want) {
			t.Errorf("the email does not say %s", want)
		}
	}
}
