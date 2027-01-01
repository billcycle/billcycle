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
	"context"
	"net/http"
	"testing"
	"time"

	"github.com/billcycle/billcycle/config"
	"github.com/billcycle/billcycle/models"
	"github.com/billcycle/billcycle/services/jobs"
)

// mailDomainBody is the domain check as admin reads it.
type mailDomainBody struct {
	State     string    `json:"state"`
	From      string    `json:"from"`
	Domain    string    `json:"domain"`
	Server    string    `json:"server"`
	CheckedAt time.Time `json:"checked_at"`
	StandIn   bool      `json:"stand_in"`
	SPF       struct {
		Of      string `json:"of"`
		Result  string `json:"result"`
		State   string `json:"state"`
		Why     string `json:"why"`
		Term    string `json:"term"`
		Domain  string `json:"domain"`
		Address string `json:"address"`
		Problem string `json:"problem"`
	} `json:"spf"`
	DKIM struct {
		Result   string `json:"result"`
		State    string `json:"state"`
		Selector string `json:"selector"`
		Name     string `json:"name"`
		Problem  string `json:"problem"`
	} `json:"dkim"`
	DMARC struct {
		Result  string `json:"result"`
		State   string `json:"state"`
		Domain  string `json:"domain"`
		Problem string `json:"problem"`
	} `json:"dmarc"`
}

const (
	mailDomainPath   = "/api/v1/admin/settings/mail/domain"
	mailDomainChecks = "/api/v1/admin/settings/mail/domain/checks"
)

// The check says what it can check once there is an address to send from
// and a server to send through, keeps its answer until what it checks is
// saved again, and checks again at Check again, which whoever may change how
// mail is sent asks for, and whoever may see settings reads.
func TestTheDomainCheck(t *testing.T) {
	a := newAPI(t, "http://localhost:8080")
	a.member("sortiz", "Sam Ortiz", models.RoleAdmin, samPassword)
	a.member("lchen", "Lee Chen", models.RoleBilling, leePassword)
	sam := a.signIn("sortiz", samPassword, computerUA)
	lee := a.signIn("lchen", leePassword, computerUA)
	read := func(t *testing.T, method, path string) mailDomainBody {
		t.Helper()
		rec := a.do(request{method: method, path: path, cookie: sam})
		expect(t, rec, http.StatusOK, "")
		return decode[mailDomainBody](t, rec)
	}
	save := func(t *testing.T, values map[string]any) {
		t.Helper()
		expect(t, a.do(request{method: http.MethodPatch, path: "/api/v1/admin/settings/mail", cookie: sam, body: values}),
			http.StatusOK, "")
	}

	if got := read(t, http.MethodGet, mailDomainPath); got.State != "no_from" || got.From != "" {
		t.Fatalf("with no address to send from: %+v", got)
	}
	save(t, map[string]any{"from_address": "billing@example.com"})
	if got := read(t, http.MethodGet, mailDomainPath); got.State != "no_server" || got.Domain != "example.com" ||
		got.SPF.Result != "" {
		t.Fatalf("with no server: %+v", got)
	}

	// The server's network may send for example.com; DKIM has no selector
	// to look under, and DMARC no record, which needs a look.
	a.dns.set("example.com", "v=spf1 ip4:192.0.2.0/24 -all")
	a.dns.at("mail.example.com", "192.0.2.10")
	save(t, map[string]any{"smtp_host": "mail.example.com"})
	got := read(t, http.MethodGet, mailDomainPath)
	if got.State != "checked" || got.From != "billing@example.com" || got.Domain != "example.com" ||
		got.Server != "mail.example.com" || got.StandIn || got.CheckedAt.IsZero() {
		t.Fatalf("checked: %+v", got)
	}
	if s := got.SPF; s.Of != "example.com" || s.Result != "pass" || s.State != "ok" || s.Term != "ip4:192.0.2.0/24" || s.Domain != "example.com" ||
		s.Why != "" || s.Address != "" || s.Problem != "" {
		t.Fatalf("SPF: %+v", s)
	}
	if d := got.DKIM; d.Result != "no_selector" || d.State != "" || d.Selector != "" || d.Name != "" {
		t.Fatalf("DKIM: %+v", d)
	}
	if d := got.DMARC; d.Result != "no_record" || d.State != "warn" || d.Domain != "example.com" {
		t.Fatalf("DMARC: %+v", d)
	}
	ran := func(t *testing.T, count int, problem string) {
		t.Helper()
		run, ok, err := a.runs.Last(t.Context(), jobs.DomainCheck)
		if err != nil || !ok || run.LastCount != count || run.Problem != problem ||
			(run.FailingSince != nil) != (problem != "") {
			t.Fatalf("the run: %+v, %t, %v; want %d needing a look, trouble %q", run, ok, err, count, problem)
		}
	}
	ran(t, 1, "")

	// The answer is kept until Check again, which sees DNS changed since.
	a.dns.set("example.com", "v=spf1 a:mail.example.org ~all")
	a.dns.set("_dmarc.example.com", "v=DMARC1; p=reject")
	if again := read(t, http.MethodGet, mailDomainPath); again.SPF.Result != "pass" || !again.CheckedAt.Equal(got.CheckedAt) {
		t.Fatalf("read again: %+v", again)
	}
	got = read(t, http.MethodPost, mailDomainChecks)
	if s := got.SPF; s.Result != "softfail" || s.State != "warn" || s.Term != "~all" {
		t.Fatalf("SPF checked again: %+v", s)
	}
	if d := got.DMARC; d.Result != "reject" || d.State != "ok" {
		t.Fatalf("DMARC checked again: %+v", d)
	}
	ran(t, 1, "")

	// A selector is checked as it is saved: under s2 there is no key, and
	// under s1, typed as the name its key is under, there is.
	save(t, map[string]any{"dkim_selector": "s2"})
	if d := read(t, http.MethodGet, mailDomainPath).DKIM; d.Result != "no_key" || d.State != "danger" ||
		d.Name != "s2._domainkey.example.com" {
		t.Fatalf("DKIM with no key: %+v", d)
	}
	ran(t, 2, "")
	a.dns.set("s1._domainkey.example.com", "v=DKIM1; k=ed25519; p=11qYAYKxCrfVS/7TyWQHOg7hcvPapiMlrwIaaPcHURo=")
	save(t, map[string]any{"dkim_selector": "S1._domainkey.example.com"})
	if d := read(t, http.MethodGet, mailDomainPath).DKIM; d.Result != "key" || d.State != "ok" || d.Selector != "s1" ||
		d.Name != "s1._domainkey.example.com" {
		t.Fatalf("DKIM with its key: %+v", d)
	}
	ran(t, 1, "")

	// A server with an address of each kind, only one of them allowed: the
	// other is the one told.
	a.dns.set("example.com", "v=spf1 ip4:192.0.2.0/24 -all")
	a.dns.at("mail.example.com", "192.0.2.10", "2001:db8::10")
	got = read(t, http.MethodPost, mailDomainChecks)
	if s := got.SPF; s.Result != "fail" || s.State != "danger" || s.Term != "-all" || s.Address != "2001:db8::10" {
		t.Fatalf("SPF from both addresses: %+v", s)
	}

	// A provider's server, which the record does not let through, may not be
	// where the provider's mail leaves from: SPF cannot tell, keeping what
	// decided it, and nothing needs a look.
	a.dns.at("smtp.example.net", "198.51.100.25")
	save(t, map[string]any{"smtp_host": "smtp.example.net"})
	if s := read(t, http.MethodGet, mailDomainPath).SPF; s.Result != "cannot_tell" || s.Why != "provider" ||
		s.State != "" || s.Term != "-all" || s.Domain != "example.com" {
		t.Fatalf("SPF through a provider: %+v", s)
	}
	ran(t, 0, "")

	// A relay on this server sends from an address not known here: SPF
	// cannot tell, and says why, with no dot of either kind.
	save(t, map[string]any{"smtp_host": "localhost", "smtp_security": "none"})
	if s := read(t, http.MethodGet, mailDomainPath).SPF; s.Result != "cannot_tell" || s.Why != "relay" || s.State != "" {
		t.Fatalf("SPF through a relay: %+v", s)
	}

	// DNS that does not answer is a check in trouble, which says what DNS
	// said.
	save(t, map[string]any{"smtp_host": "mail.example.com", "smtp_security": "starttls"})
	a.dns.fail("example.com")
	got = read(t, http.MethodGet, mailDomainPath)
	const timeout = "lookup example.com on 192.0.2.53:53: i/o timeout"
	if s := got.SPF; s.Result != "unanswered" || s.State != "" || s.Problem != timeout || s.Domain != "example.com" {
		t.Fatalf("SPF unanswered: %+v", s)
	}
	ran(t, 0, "SPF could not be looked up: "+timeout)

	// Billing may read the answer, but not ask for another.
	if rec := a.do(request{method: http.MethodGet, path: mailDomainPath, cookie: lee}); rec.Code != http.StatusOK {
		t.Fatalf("Billing reads: %d %s", rec.Code, rec.Body)
	}
	expect(t, a.do(request{method: http.MethodPost, path: mailDomainChecks, cookie: lee}), http.StatusForbidden, "forbidden")
}

// A development server, which writes its email to its log, asks the stand-in
// in place of DNS, which answers as the page is drawn, and says so.
func TestTheDomainCheckInDevelopment(t *testing.T) {
	a := newAPIFor(t, config.Config{App: config.AppConfig{PublicURL: "http://localhost:8080", MailSender: config.MailLog}})
	a.member("sortiz", "Sam Ortiz", models.RoleAdmin, samPassword)
	sam := a.signIn("sortiz", samPassword, computerUA)
	expect(t, a.do(request{method: http.MethodPatch, path: "/api/v1/admin/settings/mail", cookie: sam,
		body: map[string]any{"from_address": "billing@example.com", "smtp_host": "smtp.example.com", "dkim_selector": "s1"}}),
		http.StatusOK, "")
	rec := a.do(request{method: http.MethodPost, path: mailDomainChecks, cookie: sam})
	expect(t, rec, http.StatusOK, "")
	got := decode[mailDomainBody](t, rec)
	if !got.StandIn || got.SPF.Result != "pass" || got.DKIM.Result != "key" || got.DMARC.Result != "none" ||
		got.DMARC.State != "warn" {
		t.Fatalf("the stand-in's answer: %s", rec.Body)
	}
}

// A browser that hangs up while the check is under way is told nothing more,
// and the check goes on: its answer is there for the next to read.
//
// The next asks as the browser did, which waits for the check under way: a
// read of the kept answer would not, once a check has kept one, and the
// check could then still be recording its run as the test ends, in the
// database the test is about to remove.
func TestTheDomainCheckHungUpOn(t *testing.T) {
	a := newAPI(t, "http://localhost:8080")
	a.member("sortiz", "Sam Ortiz", models.RoleAdmin, samPassword)
	sam := a.signIn("sortiz", samPassword, computerUA)
	a.dns.set("example.com", "v=spf1 ip4:192.0.2.0/24 -all")
	a.dns.at("mail.example.com", "192.0.2.10")
	expect(t, a.do(request{method: http.MethodPatch, path: "/api/v1/admin/settings/mail", cookie: sam,
		body: map[string]any{"from_address": "billing@example.com", "smtp_host": "mail.example.com"}}), http.StatusOK, "")
	for _, tt := range []struct{ method, path string }{
		{http.MethodGet, mailDomainPath}, {http.MethodPost, mailDomainChecks},
	} {
		t.Run(tt.method, func(t *testing.T) {
			ctx, hangUp := context.WithCancel(t.Context())
			release := a.dns.hold("example.com", hangUp)
			rec := a.doWith(ctx, request{method: tt.method, path: tt.path, cookie: sam})
			release()
			expect(t, rec, 499, "client_closed_request")
			rec = a.do(request{method: tt.method, path: tt.path, cookie: sam})
			expect(t, rec, http.StatusOK, "")
			if got := decode[mailDomainBody](t, rec); got.SPF.Result != "pass" {
				t.Fatalf("the answer after: %s", rec.Body)
			}
		})
	}
}
