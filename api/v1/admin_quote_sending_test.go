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
	"encoding/json"
	"net/http"
	"slices"
	"strconv"
	"strings"
	"testing"
	"time"

	"github.com/billcycle/billcycle/models"
	"github.com/billcycle/billcycle/testsupport"
)

// quotePageBody is a quote as its page in admin has it once sent.
type quotePageBody struct {
	quoteBody
	Today      string     `json:"today"`
	Version    int        `json:"version"`
	SentAt     *time.Time `json:"sent_at"`
	SentBy     string     `json:"sent_by"`
	SentOn     string     `json:"sent_on"`
	ViewedAt   *time.Time `json:"viewed_at"`
	ViewedBy   string     `json:"viewed_by"`
	RemindedAt *time.Time `json:"reminded_at"`
	SentAs     *struct {
		Business struct {
			Name string `json:"name"`
		} `json:"business"`
		Customer struct {
			Name string `json:"name"`
		} `json:"customer"`
	} `json:"sent_as"`
	Link   string `json:"link"`
	Stands []struct {
		ActorName string         `json:"actor_name"`
		Action    string         `json:"action"`
		Details   map[string]any `json:"details"`
	} `json:"stands"`
}

// stood is where the page says the quote stands, the latest first.
func (p quotePageBody) stood() []string {
	out := []string{}
	for _, s := range p.Stands {
		out = append(out, s.Action+" by "+s.ActorName)
	}
	return out
}

// quoteLinks are the links the outbox's quote emails carry, the first first.
func (a *api) quoteLinks() []string {
	a.t.Helper()
	var rows []models.Email
	if err := a.db.Where("template IN ?", []string{"quote", "quote_reminder"}).Order("id").Find(&rows).Error; err != nil {
		a.t.Fatal(err)
	}
	out := make([]string, 0, len(rows))
	for _, r := range rows {
		raw, err := a.keys.OpenParams(r.ParamsSealed)
		if err != nil {
			a.t.Fatal(err)
		}
		var params map[string]any
		if err := json.Unmarshal(raw, &params); err != nil {
			a.t.Fatal(err)
		}
		out = append(out, params["link"].(string))
	}
	return out
}

// quoteToken is the token at the end of a quote's link.
func quoteToken(t *testing.T, link string) string {
	t.Helper()
	_, token, ok := strings.Cut(link, "/q/")
	if !ok || token == "" {
		t.Fatalf("%q is not a quote's link", link)
	}
	return token
}

// quoteToday is the server's day, where the business is, as the quotes'
// choices say it.
func (a *api) quoteToday(cookie *http.Cookie) string {
	a.t.Helper()
	rec := a.do(request{method: http.MethodGet, path: "/api/v1/admin/quotes/choices", cookie: cookie})
	expect(a.t, rec, http.StatusOK, "")
	return decode[struct {
		Today string `json:"today"`
	}](a.t, rec).Today
}

// draftQuote is Kestrel Law's plan, saved by Sam as a draft, with its
// number.
func (a *api) draftQuote(sam *http.Cookie, today string) string {
	a.t.Helper()
	rec := a.do(request{method: http.MethodPost, path: "/api/v1/admin/quotes", cookie: sam,
		body: planBody("kestrel-law", today)})
	expect(a.t, rec, http.StatusCreated, "")
	return decode[quoteBody](a.t, rec).Number
}

// daysOn is day, as 2006-01-02, n days on.
func daysOn(t *testing.T, day string, n int) string {
	t.Helper()
	d, err := time.Parse(time.DateOnly, day)
	if err != nil {
		t.Fatal(err)
	}
	return d.AddDate(0, 0, n).Format(time.DateOnly)
}

// A draft is sent from the send window as its template writes the email,
// each address emailed a link of its own; the customer's link opens it,
// which its page says as viewed by them; Send a reminder reminds them; and
// sent again changed it is the next version. Someone who may only look
// sends nothing.
func TestSendingAQuoteThroughTheAPI(t *testing.T) {
	a := newAPI(t, "http://localhost:8080")
	sam := billing(t, a)
	today := a.quoteToday(sam)
	number := a.draftQuote(sam, today)
	path := "/api/v1/admin/quotes/" + number

	rec := a.do(request{method: http.MethodGet, path: path + "/outgoing?title=Phase+one", cookie: sam})
	expect(t, rec, http.StatusOK, "")
	type outgoingBody struct {
		To         []string `json:"to"`
		Subject    string   `json:"subject"`
		Message    string   `json:"message"`
		AttachPDF  bool     `json:"attach_pdf"`
		ValidUntil string   `json:"valid_until"`
	}
	if got := decode[outgoingBody](t, rec); !slices.Equal(got.To, []string{"billing@kestrel.example"}) ||
		got.Subject != "Quote: Phase one" || got.Message != "Hi Maya,\n\nHere is our quote "+number+", for Phase one." ||
		got.ValidUntil != daysOn(t, today, 30) {
		t.Errorf("outgoing %+v", got)
	}
	rec = a.do(request{method: http.MethodGet, path: path + "/outgoing", cookie: sam})
	expect(t, rec, http.StatusOK, "")
	if got := decode[outgoingBody](t, rec); got.Subject != "Quote: Second office" {
		t.Errorf("outgoing %+v", got)
	}

	rec = a.do(request{method: http.MethodPost, path: path + "/send", cookie: sam, body: map[string]any{
		"to": []string{"billing@kestrel.example", "office@kestrel.example"}, "subject": "Your quote",
		"message": "Hi Maya,\n\nHere it is.", "attach_pdf": true,
	}})
	expect(t, rec, http.StatusOK, "")
	sent := decode[quotePageBody](t, rec)
	if sent.Status != "pending" || sent.Today != today || sent.Version != 1 || sent.SentBy != "Sam Ortiz" ||
		sent.SentOn != today ||
		sent.SentAs == nil || sent.SentAs.Customer.Name != "Kestrel Law" ||
		!strings.HasPrefix(sent.Link, "http://localhost:8080/q/") || sent.ViewedAt != nil ||
		!slices.Equal(sent.stood(), []string{"quotes.sent by Sam Ortiz", "quotes.draft_made by Sam Ortiz"}) {
		t.Errorf("sent v%d by %q on %q (today %q) as %+v, %q, viewed %v, standing %v", sent.Version, sent.SentBy,
			sent.SentOn, today, sent.SentAs, sent.Link, sent.ViewedAt, sent.stood())
	}
	links := a.quoteLinks()
	if len(links) != 2 {
		t.Fatalf("links %v", links)
	}
	token := quoteToken(t, links[0])

	rec = a.do(request{method: http.MethodGet, path: "/api/v1/quote-links/" + token})
	expect(t, rec, http.StatusOK, "")
	opened := decode[struct {
		quoteBody
		Today  string `json:"today"`
		SentOn string `json:"sent_on"`
	}](t, rec)
	if opened.Number != number || opened.Status != "pending" || opened.Today != today || opened.SentOn != today ||
		opened.Total != sent.Total || len(opened.Lines) != 4 {
		t.Errorf("opened %+v", opened)
	}
	rec = a.do(request{method: http.MethodGet, path: "/api/v1/quote-links/" + token + "/pdf?download=1"})
	expect(t, rec, http.StatusOK, "")
	if rec.Header().Get("Content-Type") != "application/pdf" ||
		!strings.Contains(rec.Header().Get("Content-Disposition"), "attachment") {
		t.Errorf("the PDF is %s, %s", rec.Header().Get("Content-Type"), rec.Header().Get("Content-Disposition"))
	}
	expect(t, a.do(request{method: http.MethodPost, path: "/api/v1/quote-links/" + token + "/renewals"}),
		http.StatusConflict, "conflict")
	expect(t, a.do(request{method: http.MethodGet, path: "/api/v1/quote-links/nothing"}), http.StatusNotFound, "not_found")
	expect(t, a.do(request{method: http.MethodGet, path: "/api/v1/quote-links/nothing/pdf"}), http.StatusNotFound,
		"not_found")

	rec = a.do(request{method: http.MethodGet, path: path, cookie: sam})
	expect(t, rec, http.StatusOK, "")
	if got := decode[quotePageBody](t, rec); got.ViewedBy != "Maya Brooks" || got.ViewedAt == nil ||
		!slices.Equal(got.stood(), []string{"quotes.viewed by Maya Brooks", "quotes.sent by Sam Ortiz",
			"quotes.draft_made by Sam Ortiz"}) {
		t.Errorf("page %+v, standing %v", got, got.stood())
	}
	rec = a.do(request{method: http.MethodGet, path: "/api/v1/admin/quotes?status=pending", cookie: sam})
	expect(t, rec, http.StatusOK, "")
	if list := decode[struct {
		Items []struct {
			Number   string     `json:"number"`
			SentOn   string     `json:"sent_on"`
			ViewedAt *time.Time `json:"viewed_at"`
		} `json:"items"`
	}](t, rec); len(list.Items) != 1 || list.Items[0].SentOn != today || list.Items[0].ViewedAt == nil {
		t.Errorf("list %+v", list)
	}

	changed := planBody("kestrel-law", today)
	changed["title"] = "Second office, phase one"
	rec = a.do(request{method: http.MethodPost, path: path + "/send", cookie: sam, body: map[string]any{
		"to": []string{"billing@kestrel.example"}, "subject": "Your quote, changed", "message": "Changed.",
		"quote": changed,
	}})
	expect(t, rec, http.StatusOK, "")
	if got := decode[quotePageBody](t, rec); got.Version != 2 || got.Title != "Second office, phase one" ||
		got.ViewedAt != nil || got.stood()[0] != "quotes.sent_again by Sam Ortiz" {
		t.Errorf("sent again %+v", got)
	}
	// The first link opens the change.
	rec = a.do(request{method: http.MethodGet, path: "/api/v1/quote-links/" + token})
	expect(t, rec, http.StatusOK, "")
	if got := decode[quoteBody](t, rec); got.Title != "Second office, phase one" {
		t.Errorf("the first link opens %q", got.Title)
	}

	// Someone who may only look sends nothing, nor reads the email.
	a.member("vic", "Vic Viewer", models.RoleViewer, samPassword)
	vic := a.signIn("vic", samPassword, computerUA)
	for _, req := range []request{
		{method: http.MethodGet, path: path + "/outgoing"},
		{method: http.MethodPost, path: path + "/send", body: map[string]any{"to": []string{"a@b.example"}}},
	} {
		req.cookie = vic
		expect(t, a.do(req), http.StatusForbidden, "forbidden")
	}
	expect(t, a.do(request{method: http.MethodGet, path: path, cookie: vic}), http.StatusOK, "")
}

// What is not sent is refused, and a database that fails is a 500 that says
// nothing of why, from each of the endpoints that send a quote or open it.
func TestSendingAQuoteRefusedOrFailing(t *testing.T) {
	a := newAPI(t, "http://localhost:8080")
	sam := billing(t, a)
	today := a.quoteToday(sam)
	number := a.draftQuote(sam, today)
	path := "/api/v1/admin/quotes/" + number
	for _, req := range []request{
		{method: http.MethodPost, path: path + "/send", body: "to"},
		{method: http.MethodPost, path: path + "/send", body: map[string]any{"to": []string{}, "subject": "Q",
			"message": "Hi."}},
	} {
		req.cookie = sam
		expect(t, a.do(req), http.StatusUnprocessableEntity, "validation_failed")
	}
	expect(t, a.do(request{method: http.MethodGet, path: path + "9/outgoing", cookie: sam}), http.StatusNotFound,
		"not_found")

	send := map[string]any{"to": []string{"billing@kestrel.example"}, "subject": "Q", "message": "Hi."}
	// The quote is sent, and then its page cannot be read: the send stands,
	// and the 500 says nothing of why.
	t.Run("reading the page sent", func(t *testing.T) {
		testsupport.Fail(t, a.db, testsupport.Fault{Op: testsupport.Query, Table: "activity"})
		failed(t, a.do(request{method: http.MethodPost, path: path + "/send", cookie: sam, body: send}))
	})
	token := quoteToken(t, a.quoteLinks()[0])
	for name, req := range map[string]request{
		"the page":     {method: http.MethodGet, path: path, cookie: sam},
		"the outgoing": {method: http.MethodGet, path: path + "/outgoing", cookie: sam},
		"the link":     {method: http.MethodGet, path: "/api/v1/quote-links/" + token},
		"its PDF":      {method: http.MethodGet, path: "/api/v1/quote-links/" + token + "/pdf"},
		"renewing":     {method: http.MethodPost, path: "/api/v1/quote-links/" + token + "/renewals"},
	} {
		t.Run(name, func(t *testing.T) {
			testsupport.Fail(t, a.db, testsupport.Fault{Op: testsupport.Query, Table: "quotes"})
			failed(t, a.do(req))
		})
	}
}

// A link that ran out says which quote it opened and where a fresh one
// would go; asked for, a fresh one goes there. Each email's record names
// the quote it carried.
func TestAQuoteLinkRunOut(t *testing.T) {
	a := newAPI(t, "http://localhost:8080")
	sam := billing(t, a)
	number := a.draftQuote(sam, a.quoteToday(sam))
	expect(t, a.do(request{method: http.MethodPost, path: "/api/v1/admin/quotes/" + number + "/send", cookie: sam,
		body: map[string]any{"to": []string{"billing@kestrel.example"}, "subject": "Q", "message": "Hi."}}),
		http.StatusOK, "")
	token := quoteToken(t, a.quoteLinks()[0])
	if err := a.db.Model(&models.DocumentLink{}).Where("email = ?", "billing@kestrel.example").
		Update("expires_at", time.Now().Add(-time.Hour)).Error; err != nil {
		t.Fatal(err)
	}
	rec := a.do(request{method: http.MethodGet, path: "/api/v1/quote-links/" + token})
	expect(t, rec, http.StatusGone, "link_expired")
	if !strings.Contains(rec.Body.String(), `"number":"`+number+`"`) || !strings.Contains(rec.Body.String(), "b•••g@kestrel.example") {
		t.Errorf("run out: %s", rec.Body)
	}
	rec = a.do(request{method: http.MethodPost, path: "/api/v1/quote-links/" + token + "/renewals"})
	expect(t, rec, http.StatusOK, "")
	if got := decode[struct {
		SentTo string `json:"sent_to"`
	}](t, rec); got.SentTo != "b•••g@kestrel.example" || len(a.quoteLinks()) != 2 {
		t.Errorf("renewed to %q", got.SentTo)
	}

	// Each email's record names the quote it carried.
	var e models.Email
	if err := a.db.Where("template = ?", "quote").Take(&e).Error; err != nil {
		t.Fatal(err)
	}
	for _, p := range []string{"", "/message"} {
		rec = a.do(request{method: http.MethodGet, path: "/api/v1/admin/emails/" + strconv.FormatUint(e.ID, 10) + p, cookie: sam})
		expect(t, rec, http.StatusOK, "")
		if !strings.Contains(rec.Body.String(), `"quote":{"number":"`+number+`"}`) {
			t.Errorf("email%s: %s", p, rec.Body)
		}
	}
}
