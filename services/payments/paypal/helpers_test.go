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

package paypal

import (
	"bytes"
	"errors"
	"fmt"
	"io"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"sync"
	"testing"
)

// The app's keys, as PayPal's developer dashboard shows a REST app's, and
// the address its webhook sends to.
const (
	clientID = "AXq7ExampleClientIDForTheFjordWorksRESTAppVd3P"
	secret   = "EJk2pPq81Lm0ExampleSecretForTheFjordWorksRESTAppm4Tz"
	hookURL  = "https://billing.example.com/api/v1/webhooks/paypal"
)

// route answers one request.
type route func(*http.Request) (int, string)

// fake is PayPal's API as a test needs it: an answer for each request, by
// its method and path, and what it was asked, in order.
type fake struct {
	t      *testing.T
	srv    *httptest.Server
	mu     sync.Mutex
	routes map[string]route
	asked  []*http.Request
	bodies []string
}

func newFake(t *testing.T) *fake {
	t.Helper()
	f := &fake{t: t, routes: map[string]route{}}
	f.srv = httptest.NewServer(f)
	t.Cleanup(f.srv.Close)
	return f
}

func (f *fake) on(method, path string, r route) {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.routes[method+" "+path] = r
}

func (f *fake) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	body, _ := io.ReadAll(r.Body)
	r.Body = io.NopCloser(bytes.NewReader(body))
	f.mu.Lock()
	f.asked = append(f.asked, r)
	f.bodies = append(f.bodies, string(body))
	answer := f.routes[r.Method+" "+r.URL.Path]
	f.mu.Unlock()
	if answer == nil {
		f.t.Errorf("unexpected %s %s", r.Method, r.URL.Path)
		w.WriteHeader(http.StatusNotFound)
		return
	}
	status, out := answer(r)
	if status <= 0 {
		// The connection dropped before any answer, as a network fault
		// drops it, or, below 0, part of the way through one.
		conn, _, err := w.(http.Hijacker).Hijack()
		if err != nil {
			f.t.Error(err)
			return
		}
		if status < 0 {
			_, _ = io.WriteString(conn, "HTTP/1.1 200 OK\r\nContent-Type: application/json\r\nContent-Length: 100\r\n\r\n{\"id\"")
		}
		_ = conn.Close()
		return
	}
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(status)
	_, _ = io.WriteString(w, out)
}

// count is how many times method and path were asked.
func (f *fake) count(method, path string) int {
	f.mu.Lock()
	defer f.mu.Unlock()
	n := 0
	for _, r := range f.asked {
		if r.Method == method && r.URL.Path == path {
			n++
		}
	}
	return n
}

// last is the last request to method and path, and its body.
func (f *fake) last(method, path string) (*http.Request, string) {
	f.mu.Lock()
	defer f.mu.Unlock()
	for i := len(f.asked) - 1; i >= 0; i-- {
		if r := f.asked[i]; r.Method == method && r.URL.Path == path {
			return r, f.bodies[i]
		}
	}
	return nil, ""
}

// options reach the fake as both PayPal's live API and its sandbox.
func (f *fake) options() Options {
	return Options{ClientID: clientID, Secret: secret, URL: f.srv.URL, SandboxURL: f.srv.URL, HTTPClient: f.srv.Client()}
}

// answer always answers status with body.
func answer(status int, body string) route {
	return func(*http.Request) (int, string) { return status, body }
}

// inTurn answers each status and body in turn, and the last again after.
func inTurn(answers ...route) route {
	var mu sync.Mutex
	n := 0
	return func(r *http.Request) (int, string) {
		mu.Lock()
		i := min(n, len(answers)-1)
		n++
		mu.Unlock()
		return answers[i](r)
	}
}

// tokens sell a token to the app's keys alone, a new one each time, with
// the scopes given and the lifetime PayPal's documentation gives them.
func tokens(scopes string) route {
	var mu sync.Mutex
	n := 0
	return func(r *http.Request) (int, string) {
		id, pass, ok := r.BasicAuth()
		if !ok || id != clientID || pass != secret || r.FormValue("grant_type") != "client_credentials" {
			return http.StatusUnauthorized, `{"error":"invalid_client","error_description":"Client Authentication failed"}`
		}
		mu.Lock()
		n++
		token := fmt.Sprintf("A21AAExampleAccessTokenForTheFjordWorksRESTApp%04d", n)
		mu.Unlock()
		return http.StatusOK, fmt.Sprintf(`{"scope":%q,"access_token":%q,"token_type":"Bearer",`+
			`"app_id":"APP-80W284485P519543T","expires_in":32400,"nonce":"2026-12-16T12:00:00Z"}`, scopes, token)
	}
}

// refusal is PayPal's error, with an issue in each detail.
func refusal(name, message string, issues ...string) string {
	details := ""
	for i, issue := range issues {
		if i > 0 {
			details += ","
		}
		details += fmt.Sprintf(`{"issue":%q,"description":"no"}`, issue)
	}
	return fmt.Sprintf(`{"name":%q,"message":%q,"debug_id":"90957fca61718","details":[%s]}`, name, message, details)
}

// testClient is a client of the fake's live API that never waits to send a
// request again.
func testClient(f *fake, retries int, log *slog.Logger) *client {
	opts := f.options()
	opts.Retries = retries
	c := newClient(opts, true, log)
	c.backoff = 0
	return c
}

func logger() *slog.Logger { return slog.New(slog.NewTextHandler(io.Discard, nil)) }

// logs is a logger that keeps what it writes, at every level.
func logs() (*slog.Logger, *bytes.Buffer) {
	var buf bytes.Buffer
	return slog.New(slog.NewTextHandler(&buf, &slog.HandlerOptions{Level: slog.LevelDebug})), &buf
}

func wantErr(t *testing.T, err, want error) {
	t.Helper()
	if !errors.Is(err, want) {
		t.Fatalf("error = %v, want %v", err, want)
	}
}
