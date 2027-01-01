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
	"bufio"
	"fmt"
	"net"
	"net/http"
	"strings"
	"testing"

	"github.com/billcycle/billcycle/models"
)

const mailBouncesTests = "/api/v1/admin/settings/mail/bounces/tests"

// mailboxTestBody is what came of a try at the mailbox bounced email is read
// from.
type mailboxTestBody struct {
	SignedIn bool   `json:"signed_in"`
	Server   string `json:"server"`
	Folder   string `json:"folder"`
	Messages int    `json:"messages"`
	Problem  string `json:"problem"`
	Setting  string `json:"setting"`
	TookMS   *int64 `json:"took_ms"`
}

// imapServer listens as a mailbox of three messages does, which lets in
// whoever asks but for a password with "wrong" in it, and answers with its
// port.
func imapServer(t *testing.T) int {
	t.Helper()
	l, err := new(net.ListenConfig).Listen(t.Context(), "tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = l.Close() })
	go func() {
		for {
			conn, err := l.Accept()
			if err != nil {
				return
			}
			go serveIMAP(conn)
		}
	}()
	return l.Addr().(*net.TCPAddr).Port
}

// serveIMAP answers one connection until it signs out.
func serveIMAP(conn net.Conn) {
	defer func() { _ = conn.Close() }()
	_, _ = fmt.Fprint(conn, "* OK ready\r\n")
	in := bufio.NewScanner(conn)
	for in.Scan() {
		line := in.Text()
		// A username or password sent as so many bytes waits to be asked for.
		for strings.HasSuffix(line, "}") {
			_, _ = fmt.Fprint(conn, "+ go ahead\r\n")
			if !in.Scan() {
				return
			}
			line += in.Text()
		}
		tag, command, _ := strings.Cut(line, " ")
		switch verb, _, _ := strings.Cut(command, " "); {
		case strings.Contains(command, "wrong"):
			_, _ = fmt.Fprintf(conn, "%s NO [AUTHENTICATIONFAILED] Invalid credentials\r\n", tag)
			continue
		case verb == "EXAMINE":
			_, _ = fmt.Fprint(conn, "* 3 EXISTS\r\n* OK [UIDVALIDITY 1] valid\r\n")
		}
		_, _ = fmt.Fprintf(conn, "%s OK done\r\n", tag)
	}
}

// The mailbox is tried as typed, with reading it on or off and nothing
// saved: signed in, it says how many messages the folder has, and what went
// wrong names the setting to look at.
func TestTryingTheMailboxOfBouncedEmail(t *testing.T) {
	a := newAPI(t, "http://localhost:8080")
	a.member("sortiz", "Sam Ortiz", models.RoleAdmin, samPassword)
	a.member("lchen", "Lee Chen", models.RoleBilling, leePassword)
	sam := a.signIn("sortiz", samPassword, computerUA)
	port := imapServer(t)
	typed := func(change map[string]any) map[string]any {
		out := map[string]any{"imap_host": "127.0.0.1", "imap_port": port, "imap_security": "none",
			"imap_username": "bounces@fjord.example", "imap_password": "correct horse"}
		for k, v := range change {
			out[k] = v
		}
		return map[string]any{"settings": out}
	}
	try := func(t *testing.T, body any) mailboxTestBody {
		t.Helper()
		rec := a.do(request{method: http.MethodPost, path: mailBouncesTests, cookie: sam, body: body})
		expect(t, rec, http.StatusOK, "")
		return decode[mailboxTestBody](t, rec)
	}

	server := fmt.Sprintf("127.0.0.1:%d", port)
	for name, change := range map[string]map[string]any{"off": {"bounces": false}, "on": {"bounces": true}, "as saved": nil} {
		if got := try(t, typed(change)); !got.SignedIn || got.Server != server || got.Folder != "INBOX" || got.Messages != 3 ||
			got.Problem != "" || got.Setting != "" || got.TookMS == nil {
			t.Errorf("reading it %s: %+v", name, got)
		}
	}
	if got := try(t, typed(map[string]any{"imap_password": "wrong horse"})); got.SignedIn || got.Messages != 0 ||
		got.Setting != "imap_password" || !strings.Contains(got.Problem, "Invalid credentials") {
		t.Errorf("the wrong password: %+v", got)
	}
	if m := a.settings.Current().Mail; m.Bounces || m.IMAPHost != "" {
		t.Errorf("trying saved %+v", m)
	}

	// What a save would refuse is not tried.
	for name, tt := range map[string]struct {
		body    any
		setting string
	}{
		"nothing typed":       {map[string]any{}, "imap_host"},
		"no username":         {typed(map[string]any{"imap_username": ""}), "imap_username"},
		"not private, abroad": {typed(map[string]any{"imap_host": "imap.fjord.example"}), "imap_security"},
	} {
		rec := a.do(request{method: http.MethodPost, path: mailBouncesTests, cookie: sam, body: tt.body})
		expect(t, rec, http.StatusUnprocessableEntity, "validation_failed")
		if got := decode[errorBody](t, rec).Details["setting"]; got != tt.setting {
			t.Errorf("%s: setting %v, want %s: %s", name, got, tt.setting, rec.Body)
		}
	}
	expect(t, a.do(request{method: http.MethodPost, path: mailBouncesTests, cookie: sam, body: "a mailbox"}),
		http.StatusUnprocessableEntity, "validation_failed")

	// Whoever may not change how mail is sent may not try a mailbox either.
	expect(t, a.do(request{method: http.MethodPost, path: mailBouncesTests, cookie: a.signIn("lchen", leePassword, computerUA),
		body: typed(nil)}), http.StatusForbidden, "forbidden")
}
