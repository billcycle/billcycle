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

package middlewares_test

import (
	"bytes"
	"encoding/json"
	"log/slog"
	"maps"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/gin-gonic/gin"

	"github.com/billcycle/billcycle/middlewares"
)

func init() { gin.SetMode(gin.TestMode) }

// capture returns a logger writing JSON into buf, so a test can assert on the
// lines that were actually emitted rather than on the code that emits them.
func capture() (*slog.Logger, *bytes.Buffer) {
	var buf bytes.Buffer
	return slog.New(slog.NewJSONHandler(&buf, &slog.HandlerOptions{Level: slog.LevelDebug})), &buf
}

func lines(t *testing.T, buf *bytes.Buffer) []map[string]any {
	t.Helper()
	var out []map[string]any
	for _, raw := range strings.Split(strings.TrimSpace(buf.String()), "\n") {
		if raw == "" {
			continue
		}
		var m map[string]any
		if err := json.Unmarshal([]byte(raw), &m); err != nil {
			t.Fatalf("log line is not JSON: %q", raw)
		}
		out = append(out, m)
	}
	return out
}

func TestRecoveryTurnsPanicIntoLoggedJSON(t *testing.T) {
	log, buf := capture()

	r := gin.New()
	r.Use(middlewares.RequestID(log), middlewares.Recovery())
	r.GET("/boom", func(*gin.Context) { panic("kaboom") })

	w := httptest.NewRecorder()
	r.ServeHTTP(w, httptest.NewRequestWithContext(t.Context(), http.MethodGet, "/boom", nil))

	if w.Code != http.StatusInternalServerError {
		t.Fatalf("status = %d, want 500", w.Code)
	}

	// The same envelope as every other failure: a client should not have to
	// parse a different shape for the one case it is least able to anticipate.
	var body map[string]any
	if err := json.Unmarshal(w.Body.Bytes(), &body); err != nil {
		t.Fatalf("panic response is not JSON: %s", w.Body)
	}
	if body["code"] != "internal_error" {
		t.Errorf("code = %v", body["code"])
	}
	if body["request_id"] == "" {
		t.Error("no request_id; the panic cannot be correlated with its log line")
	}

	found := false
	for _, l := range lines(t, buf) {
		if l["msg"] == "panic recovered" {
			found = true
			if l["stack"] == nil || l["stack"] == "" {
				t.Error("the panic was logged without a stack")
			}
			if l["request_id"] != body["request_id"] {
				t.Error("the log line and the response carry different request IDs")
			}
		}
	}
	if !found {
		t.Fatalf("no panic was logged:\n%s", buf)
	}
}

// A log filtered to warnings should show the requests that failed and nothing
// else.
func TestRequestLoggerLevelsByStatus(t *testing.T) {
	tests := []struct {
		status    int
		wantLevel string
	}{
		{http.StatusOK, "INFO"},
		{http.StatusNotFound, "WARN"},
		{http.StatusUnprocessableEntity, "WARN"},
		{http.StatusInternalServerError, "ERROR"},
	}

	for _, tc := range tests {
		t.Run(http.StatusText(tc.status), func(t *testing.T) {
			log, buf := capture()

			r := gin.New()
			r.Use(middlewares.RequestID(log), middlewares.RequestLogger())
			r.GET("/x", func(c *gin.Context) { c.Status(tc.status) })

			w := httptest.NewRecorder()
			r.ServeHTTP(w, httptest.NewRequestWithContext(t.Context(), http.MethodGet, "/x", nil))

			got := lines(t, buf)
			if len(got) != 1 {
				t.Fatalf("got %d log lines, want 1:\n%s", len(got), buf)
			}
			if got[0]["level"] != tc.wantLevel {
				t.Errorf("level = %v, want %v", got[0]["level"], tc.wantLevel)
			}
			if got[0]["msg"] != "http" {
				t.Errorf("msg = %v, want http", got[0]["msg"])
			}
		})
	}
}

// The matched route, not the URL: c.FullPath() aggregates across requests,
// where the path produces one distinct value per system.
func TestRequestLoggerRecordsRouteNotPath(t *testing.T) {
	log, buf := capture()

	r := gin.New()
	r.Use(middlewares.RequestID(log), middlewares.RequestLogger())
	r.GET("/systems/:id", func(c *gin.Context) { c.Status(http.StatusOK) })

	w := httptest.NewRecorder()
	r.ServeHTTP(w, httptest.NewRequestWithContext(t.Context(), http.MethodGet, "/systems/42", nil))

	got := lines(t, buf)[0]
	if got["route"] != "/systems/:id" {
		t.Errorf("route = %v, want the template", got["route"])
	}
	if got["path"] != "/systems/42" {
		t.Errorf("path = %v, want the concrete path", got["path"])
	}
}

// A liveness probe every few seconds produces more lines than the real traffic
// on a quiet server, and carries no information.
func TestSkipPaths(t *testing.T) {
	log, buf := capture()

	r := gin.New()
	r.Use(middlewares.RequestID(log), middlewares.SkipPaths(middlewares.RequestLogger(), "/health"))
	r.GET("/health", func(c *gin.Context) { c.Status(http.StatusOK) })
	r.GET("/other", func(c *gin.Context) { c.Status(http.StatusOK) })

	for _, path := range []string{"/health", "/health", "/other"} {
		w := httptest.NewRecorder()
		r.ServeHTTP(w, httptest.NewRequestWithContext(t.Context(), http.MethodGet, path, nil))
	}

	got := lines(t, buf)
	if len(got) != 1 {
		t.Fatalf("got %d lines, want only the one for /other:\n%s", len(got), buf)
	}
	if got[0]["path"] != "/other" {
		t.Errorf("logged %v, want /other", got[0]["path"])
	}
}

// A path withheld is kept out of every line logged of its request from then
// on, the request's own at the end included, and the rest of what they say
// stays.
func TestWithholdPath(t *testing.T) {
	log, buf := capture()
	r := gin.New()
	r.Use(middlewares.RequestID(log), middlewares.RequestLogger())
	r.GET("/kept/:key", func(c *gin.Context) {
		middlewares.WithholdPath(c)
		middlewares.Logger(c).Info("looked")
		c.Status(http.StatusFound)
	})
	w := httptest.NewRecorder()
	r.ServeHTTP(w, httptest.NewRequestWithContext(t.Context(), http.MethodGet, "/kept/2f9c", nil))

	got := lines(t, buf)
	if len(got) != 2 || strings.Contains(buf.String(), "2f9c") {
		t.Fatalf("logged:\n%s", buf)
	}
	for _, line := range got {
		if line["path"] != middlewares.Withheld || line["method"] != http.MethodGet || line["request_id"] == "" {
			t.Errorf("logged %v", line)
		}
	}
	if got[1]["route"] != "/kept/:key" || got[1]["status"] != float64(http.StatusFound) {
		t.Errorf("the request's own line is %v", got[1])
	}

	// A handler unit test has nothing to withhold from, and nothing breaks.
	c, _ := gin.CreateTestContext(httptest.NewRecorder())
	middlewares.WithholdPath(c)
	if middlewares.Logger(c) != slog.Default() {
		t.Error("a logger was made from nothing")
	}
}

func TestLoggerFallsBackWithoutMiddleware(t *testing.T) {
	// A handler unit test does not run the middleware chain, and this must not
	// panic there.
	c, _ := gin.CreateTestContext(httptest.NewRecorder())
	if middlewares.Logger(c) == nil {
		t.Fatal("Logger returned nil instead of the default")
	}
}

// An inbound request ID is kept, so a trace started at a load balancer survives into
// these logs, and one is made when none came.
func TestRequestIDIsEchoed(t *testing.T) {
	log, _ := capture()
	r := gin.New()
	r.Use(middlewares.RequestID(log))
	r.GET("/t", func(c *gin.Context) { c.Status(http.StatusNoContent) })

	w := httptest.NewRecorder()
	req := httptest.NewRequestWithContext(t.Context(), http.MethodGet, "/t", nil)
	req.Header.Set(middlewares.HeaderRequestID, "trace-from-the-load-balancer")
	r.ServeHTTP(w, req)
	if got := w.Header().Get(middlewares.HeaderRequestID); got != "trace-from-the-load-balancer" {
		t.Errorf("request ID = %q, want the inbound one to survive", got)
	}

	w = httptest.NewRecorder()
	r.ServeHTTP(w, httptest.NewRequestWithContext(t.Context(), http.MethodGet, "/t", nil))
	if got := w.Header().Get(middlewares.HeaderRequestID); len(got) != 32 {
		t.Errorf("generated request ID = %q, want 32 hex characters", got)
	}
}

// The inbound value is the caller's, and it goes into every log line the request
// writes, so one that would make those lines longer or break them is replaced.
func TestRequestIDRejectsUnusableInboundValues(t *testing.T) {
	log, buf := capture()
	r := gin.New()
	r.Use(middlewares.RequestID(log))
	r.GET("/t", func(c *gin.Context) {
		middlewares.Logger(c).Info("seen")
		c.Status(http.StatusNoContent)
	})

	for name, value := range map[string]string{
		"too long":      strings.Repeat("a", 129),
		"control chars": "abc\ndef",
		"non-printable": "\x00\x01",
		"non-ascii":     "trace-ü",
	} {
		t.Run(name, func(t *testing.T) {
			buf.Reset()
			w := httptest.NewRecorder()
			req := httptest.NewRequestWithContext(t.Context(), http.MethodGet, "/t", nil)
			req.Header.Set(middlewares.HeaderRequestID, value)
			r.ServeHTTP(w, req)

			got := w.Header().Get(middlewares.HeaderRequestID)
			if got == value || len(got) != 32 {
				t.Errorf("request ID = %q, want a generated one in place of %q", got, value)
			}
			if logged := lines(t, buf); len(logged) != 1 || logged[0]["request_id"] != got {
				t.Errorf("logged %v, want the generated request ID", logged)
			}
		})
	}
}

func TestSecurityHeadersHSTSIsOptIn(t *testing.T) {
	for _, enabled := range []bool{false, true} {
		r := gin.New()
		r.Use(middlewares.SecurityHeaders(enabled, middlewares.Pages{}))
		r.GET("/x", func(c *gin.Context) { c.Status(http.StatusOK) })

		w := httptest.NewRecorder()
		r.ServeHTTP(w, httptest.NewRequestWithContext(t.Context(), http.MethodGet, "/x", nil))

		got := w.Header().Get("Strict-Transport-Security")
		if enabled && got == "" {
			t.Error("HSTS_ENABLED is set but no header was sent")
		}
		if !enabled && got != "" {
			t.Errorf("HSTS sent when not enabled: %q", got)
		}
	}
}

// The headers every response carries, whatever the page.
func TestSecurityHeadersFixed(t *testing.T) {
	r := gin.New()
	r.Use(middlewares.SecurityHeaders(false, middlewares.Pages{}))
	r.GET("/x", func(c *gin.Context) { c.Status(http.StatusOK) })

	w := httptest.NewRecorder()
	r.ServeHTTP(w, httptest.NewRequestWithContext(t.Context(), http.MethodGet, "/x", nil))

	for _, tc := range []struct{ name, want string }{
		{"X-Content-Type-Options", "nosniff"},
		{"X-Frame-Options", "DENY"},
		{"Referrer-Policy", "no-referrer"},
		{"Permissions-Policy", "camera=(), microphone=(), geolocation=()"},
		{"Cross-Origin-Opener-Policy", "same-origin"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			if got := w.Header().Get(tc.name); got != tc.want {
				t.Errorf("%s = %q, want %q", tc.name, got, tc.want)
			}
		})
	}
}

// Where a payment may open a bank's sign-in, the site's pages keep hold of the
// windows they open and give their site's address, and no more of it, to
// Stripe's frames. Admin's pages take no payment, and stay cut off.
func TestSecurityHeadersLetTheSitesPagesOpenWindows(t *testing.T) {
	const (
		apart  = "same-origin, no-referrer"
		paying = "same-origin-allow-popups, strict-origin"
	)
	windows := middlewares.Pages{Admin: "/admin", SiteOpensWindows: true}
	for _, tc := range []struct {
		name  string
		pages middlewares.Pages
		path  string
		want  string
	}{
		{"the portal's Pay page", windows, "/pay", paying},
		{"an invoice's link", windows, "/i/abc", paying},
		{"admin's address", windows, "/admin", apart},
		{"an admin page", windows, "/admin/payments/PAY-1", apart},
		{"the site at an address of its own", middlewares.Pages{SiteOpensWindows: true}, "/pay", paying},
		{"a payment that opens none", middlewares.Pages{Admin: "/admin"}, "/pay", apart},
	} {
		t.Run(tc.name, func(t *testing.T) {
			r := gin.New()
			r.Use(middlewares.SecurityHeaders(false, tc.pages))
			w := httptest.NewRecorder()
			r.ServeHTTP(w, httptest.NewRequestWithContext(t.Context(), http.MethodGet, tc.path, nil))

			got := w.Header().Get("Cross-Origin-Opener-Policy") + ", " + w.Header().Get("Referrer-Policy")
			if got != tc.want {
				t.Errorf("%s: %s, want %s", tc.path, got, tc.want)
			}
		})
	}
}

func TestSecurityHeadersCSP(t *testing.T) {
	r := gin.New()
	r.Use(middlewares.SecurityHeaders(false, middlewares.Pages{}))
	r.GET("/x", func(c *gin.Context) { c.Status(http.StatusOK) })

	w := httptest.NewRecorder()
	r.ServeHTTP(w, httptest.NewRequestWithContext(t.Context(), http.MethodGet, "/x", nil))

	csp := w.Header().Get("Content-Security-Policy")
	for _, want := range []string{
		"default-src 'self'",
		"script-src 'self';", // no inline script runs unless it is allowed by its hash
		"connect-src 'self'", // stops an injected script sending what the page shows elsewhere
		"frame-ancestors 'none'",
		"object-src 'none'",
	} {
		if !strings.Contains(csp, want) {
			t.Errorf("CSP is missing %q: %s", want, csp)
		}
	}
}

// The pages' own inline scripts are allowed by their hashes, and no other:
// script-src never falls back to 'unsafe-inline' to let them run.
func TestSecurityHeadersAllowTheGivenScriptHashes(t *testing.T) {
	hashes := []string{"'sha256-AAAA'", "'sha256-BBBB'"}
	r := gin.New()
	r.Use(middlewares.SecurityHeaders(false, middlewares.Pages{}, hashes...))
	r.GET("/x", func(c *gin.Context) { c.Status(http.StatusOK) })

	w := httptest.NewRecorder()
	r.ServeHTTP(w, httptest.NewRequestWithContext(t.Context(), http.MethodGet, "/x", nil))

	var script string
	for _, d := range strings.Split(w.Header().Get("Content-Security-Policy"), "; ") {
		if strings.HasPrefix(d, "script-src ") {
			script = d
		}
	}
	if want := "script-src 'self' 'sha256-AAAA' 'sha256-BBBB'"; script != want {
		t.Fatalf("script-src = %q, want %q", script, want)
	}
}

// directives reads a Content-Security-Policy into its directives, by name.
func directives(csp string) map[string]string {
	out := map[string]string{}
	for _, d := range strings.Split(csp, "; ") {
		name, _, _ := strings.Cut(d, " ")
		out[name] = d
	}
	return out
}

// The site's pages may use what they are given beyond this origin (Stripe's
// card field), each after the page's own and its scripts' hashes; admin's
// pages, at their address and under it, may use nothing beyond it.
func TestSecurityHeadersGiveTheSitesPagesTheirSources(t *testing.T) {
	stripe := middlewares.Sources{
		Script:  []string{"https://js.stripe.com", "https://*.js.stripe.com"},
		Frame:   []string{"https://js.stripe.com", "https://hooks.stripe.com"},
		Connect: []string{"https://api.stripe.com"},
	}
	site := map[string]string{
		"script-src":  "script-src 'self' 'sha256-AAAA' https://js.stripe.com https://*.js.stripe.com",
		"frame-src":   "frame-src 'self' https://js.stripe.com https://hooks.stripe.com",
		"connect-src": "connect-src 'self' https://api.stripe.com",
	}
	own := map[string]string{
		"script-src":  "script-src 'self' 'sha256-AAAA'",
		"frame-src":   "",
		"img-src":     "img-src 'self' data:",
		"connect-src": "connect-src 'self'",
	}
	// Admin at an address of its own, which may show the site's pictures.
	apart := middlewares.Pages{Admin: "/", AdminMay: middlewares.Sources{Image: []string{"https://billing.example.com"}}}
	pictures := maps.Clone(own)
	pictures["img-src"] = "img-src 'self' data: https://billing.example.com"
	for _, tc := range []struct {
		name  string
		pages middlewares.Pages
		path  string
		want  map[string]string
	}{
		{"the portal's Pay page", middlewares.Pages{Admin: "/admin", Site: stripe}, "/pay", site},
		{"an invoice's link", middlewares.Pages{Admin: "/admin", Site: stripe}, "/i/abc", site},
		{"admin's address", middlewares.Pages{Admin: "/admin", Site: stripe}, "/admin", own},
		{"an admin page", middlewares.Pages{Admin: "/admin", Site: stripe}, "/admin/payments/PAY-1", own},
		{"an address only starting as admin's", middlewares.Pages{Admin: "/admin", Site: stripe}, "/administrators", site},
		{"with no admin address, every page", middlewares.Pages{Site: stripe}, "/admin/x", site},
		{"with nothing beyond this origin", middlewares.Pages{Admin: "/admin"}, "/pay", own},
		{"admin's home at its own address", apart, "/", pictures},
		{"admin's pages at its own address", apart, "/payments/PAY-1", pictures},
	} {
		t.Run(tc.name, func(t *testing.T) {
			r := gin.New()
			r.Use(middlewares.SecurityHeaders(false, tc.pages, "'sha256-AAAA'"))
			r.NoRoute(func(c *gin.Context) { c.Status(http.StatusOK) })

			w := httptest.NewRecorder()
			r.ServeHTTP(w, httptest.NewRequestWithContext(t.Context(), http.MethodGet, tc.path, nil))

			got := directives(w.Header().Get("Content-Security-Policy"))
			for name, want := range tc.want {
				if got[name] != want {
					t.Errorf("%s = %q, want %q", name, got[name], want)
				}
			}
			// What stays the same whatever a page may use.
			for _, d := range []string{"default-src 'self'", "frame-ancestors 'none'", "object-src 'none'"} {
				name, _, _ := strings.Cut(d, " ")
				if got[name] != d {
					t.Errorf("%s = %q, want %q", name, got[name], d)
				}
			}
		})
	}
}
