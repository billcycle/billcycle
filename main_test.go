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

package main

import (
	"context"
	"encoding/json"
	"log/slog"
	"net"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	"github.com/gin-gonic/gin"

	"github.com/billcycle/billcycle/api/metrics"
	"github.com/billcycle/billcycle/config"
	"github.com/billcycle/billcycle/initializers"
	"github.com/billcycle/billcycle/migrations"
	"github.com/billcycle/billcycle/models"
	"github.com/billcycle/billcycle/services/audit"
	"github.com/billcycle/billcycle/services/secrets"
	"github.com/billcycle/billcycle/services/settings"
	"github.com/billcycle/billcycle/testsupport"
)

func init() { gin.SetMode(gin.TestMode) }

func TestDialableAddr(t *testing.T) {
	for in, want := range map[string]string{
		"0.0.0.0:8080":   "127.0.0.1:8080",
		":9000":          "127.0.0.1:9000",
		"[::]:9000":      "127.0.0.1:9000",
		"10.0.0.5:8080":  "10.0.0.5:8080",
		"not-an-address": "not-an-address",
	} {
		if got := dialableAddr(in); got != want {
			t.Errorf("dialableAddr(%q) = %q, want %q", in, got, want)
		}
	}
}

func TestHandleArgs(t *testing.T) {
	tests := []struct {
		name        string
		args        []string
		wantHandled bool
	}{
		{name: "no arguments runs the server", args: nil, wantHandled: false},
		{name: "--version", args: []string{"--version"}, wantHandled: true},
		{name: "-v", args: []string{"-v"}, wantHandled: true},
		{name: "version", args: []string{"version"}, wantHandled: true},
		{name: "--help", args: []string{"--help"}, wantHandled: true},
		{name: "-h", args: []string{"-h"}, wantHandled: true},
		{name: "help", args: []string{"help"}, wantHandled: true},
		// Settings come from the environment, so an argument nobody knows runs the
		// server rather than stopping it.
		{name: "unknown falls through", args: []string{"--serve"}, wantHandled: false},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			code, handled := handleArgs(tc.args)
			if handled != tc.wantHandled {
				t.Fatalf("handled = %v, want %v", handled, tc.wantHandled)
			}
			if handled && code != 0 {
				t.Errorf("code = %d, want 0", code)
			}
		})
	}
}

// The image's HEALTHCHECK runs `billcycle healthcheck`, so the word has to reach the
// probe, and the probe's answer has to be the exit code.
func TestHandleArgsRunsTheHealthcheck(t *testing.T) {
	t.Chdir(t.TempDir())
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		w.WriteHeader(http.StatusServiceUnavailable)
	}))
	t.Cleanup(srv.Close)

	t.Setenv("ADDR", srv.Listener.Addr().String())
	if code, handled := handleArgs([]string{"healthcheck"}); !handled || code != 1 {
		t.Fatalf("healthcheck against a 503 = %d (handled %v), want 1", code, handled)
	}
}

// The container image is built on scratch and has no curl, so the binary has to
// be able to check itself. This is that path, against a real listener.
func TestHealthcheckAgainstALiveServer(t *testing.T) {
	t.Chdir(t.TempDir())
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		w.WriteHeader(http.StatusOK)
		_, _ = w.Write([]byte(`{"status":"ok"}`))
	}))
	t.Cleanup(srv.Close)

	t.Setenv("ADDR", srv.Listener.Addr().String())
	if code := healthcheck(); code != 0 {
		t.Fatalf("healthcheck against a healthy server = %d, want 0", code)
	}
}

// The server reads .env, so the check of it does too.
func TestHealthcheckReadsTheEnvFile(t *testing.T) {
	// Asked, rather than only answered: something else on the default address could
	// answer as well.
	var asked atomic.Bool
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		asked.Store(true)
		w.WriteHeader(http.StatusOK)
	}))
	t.Cleanup(srv.Close)

	// Unset rather than empty: a variable that is set, even to nothing, is not one
	// .env is allowed to change.
	t.Setenv("ADDR", "")
	if err := os.Unsetenv("ADDR"); err != nil {
		t.Fatal(err)
	}
	t.Chdir(t.TempDir())
	if err := os.WriteFile(".env", []byte("ADDR="+srv.Listener.Addr().String()+"\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	if code := healthcheck(); code != 0 || !asked.Load() {
		t.Fatalf("healthcheck of the server .env says is at %s = %d, and it was asked: %v", srv.Listener.Addr(), code, asked.Load())
	}
}

func TestHealthcheckAgainstADegradedServer(t *testing.T) {
	t.Chdir(t.TempDir())
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		w.WriteHeader(http.StatusServiceUnavailable)
	}))
	t.Cleanup(srv.Close)

	t.Setenv("ADDR", srv.Listener.Addr().String())
	if code := healthcheck(); code != 1 {
		t.Fatalf("healthcheck against a 503 = %d, want 1", code)
	}
}

func TestHealthcheckAgainstNothing(t *testing.T) {
	t.Chdir(t.TempDir())
	// Port 1 is reserved and nothing listens on it, so this exercises the
	// connection-refused path without depending on a free port.
	t.Setenv("ADDR", "127.0.0.1:1")
	if code := healthcheck(); code != 1 {
		t.Fatalf("healthcheck with nothing listening = %d, want 1", code)
	}
}

// A container sets ADDR=0.0.0.0:8080 so the server is reachable from outside,
// but the healthcheck runs inside and has to dial something it can connect to.
// 0.0.0.0 is not a destination address, and on some stacks dialling it fails
// outright rather than looping back.
//
// The first version of this asserted that dialling the wildcard form failed,
// which quietly depended on nothing being bound to port 8080 — and passed for
// the wrong reason until something was. This starts a real listener and checks
// the rewrite actually reaches it.
func TestHealthcheckRewritesWildcardAddresses(t *testing.T) {
	t.Chdir(t.TempDir())
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		w.WriteHeader(http.StatusOK)
	}))
	t.Cleanup(srv.Close)

	_, port, err := net.SplitHostPort(srv.Listener.Addr().String())
	if err != nil {
		t.Fatal(err)
	}

	for _, addr := range []string{"0.0.0.0:" + port, ":" + port} {
		t.Run(addr, func(t *testing.T) {
			t.Setenv("ADDR", addr)
			if code := healthcheck(); code != 0 {
				t.Fatalf("healthcheck on %s = %d; the wildcard address was not rewritten to something dialable", addr, code)
			}
		})
	}
}

// TestRunContextServesAndStops starts the whole server — config, database,
// migrations, router, listener — and stops it by cancelling the context.
func TestRunContextServesAndStops(t *testing.T) {
	addr := freeAddr(t)
	t.Setenv("ADDR", addr)
	t.Setenv("DB_DRIVER", "sqlite")
	t.Setenv("DB_NAME", filepath.Join(t.TempDir(), "run.db"))
	t.Chdir(t.TempDir()) // so a developer's .env is not loaded

	startServer(t, addr)()
}

// startServer runs the whole server on addr, as the environment configures
// it, until it answers /health, and returns what stops it.
func startServer(t *testing.T, addr string) (stop func()) {
	t.Helper()
	ctx, cancel := context.WithCancel(context.Background())
	done := make(chan error, 1)
	go func() { done <- runContext(ctx) }()

	deadline := time.Now().Add(10 * time.Second)
	for {
		req, _ := http.NewRequestWithContext(context.Background(), http.MethodGet, "http://"+addr+"/health", nil)
		resp, err := http.DefaultClient.Do(req)
		if err == nil {
			_ = resp.Body.Close()
			if resp.StatusCode != http.StatusOK {
				cancel()
				t.Fatalf("/health = %d", resp.StatusCode)
			}
			break
		}
		if time.Now().After(deadline) {
			cancel()
			t.Fatalf("server did not come up: %v", err)
		}
		time.Sleep(50 * time.Millisecond)
	}

	return func() {
		t.Helper()
		cancel()
		if err := <-done; err != nil {
			t.Fatalf("runContext returned %v after cancel", err)
		}
	}
}

// A level saved under Settings › Server is the one the server logs at from
// the start, not only after the next change.
func TestRunContextLogsAtTheSavedLevel(t *testing.T) {
	addr := freeAddr(t)
	t.Setenv("ADDR", addr)
	t.Setenv("DB_DRIVER", "sqlite")
	t.Setenv("DB_NAME", filepath.Join(t.TempDir(), "run.db"))
	t.Setenv("LOG_LEVEL", "")
	t.Chdir(t.TempDir()) // so a developer's .env is not loaded
	// The server installs its logger as the default, which is how the level
	// it went by is seen from here; the tests after this one get theirs back.
	before := slog.Default()
	t.Cleanup(func() { slog.SetDefault(before) })

	gdb, err := initializers.InitDatabase(t.Context(), config.Load(), testsupport.Logger())
	if err != nil {
		t.Fatal(err)
	}
	if err := migrations.Run(gdb); err != nil {
		t.Fatal(err)
	}
	if err := gdb.Create(&models.Setting{Name: "server.log_level", Value: "debug", UpdatedAt: time.Now(), UpdatedBy: "Sam Ortiz"}).Error; err != nil {
		t.Fatal(err)
	}
	if pool, err := gdb.DB(); err == nil {
		_ = pool.Close()
	}

	stop := startServer(t, addr)
	debug := slog.Default().Enabled(context.Background(), slog.LevelDebug)
	stop()
	if !debug {
		t.Fatal("the server started at info with debug saved")
	}
}

// The log level follows Settings › Server while the server runs.
func TestTheLogLevelFollowsTheSettings(t *testing.T) {
	gdb := testsupport.OpenDB(t)
	if err := migrations.Run(gdb); err != nil {
		t.Fatal(err)
	}
	keys, err := secrets.New(config.DevelopmentSecretKey)
	if err != nil {
		t.Fatal(err)
	}
	store := settings.New(gdb, keys, settings.Options{
		Defaults: settings.FromConfig(config.Config{App: config.AppConfig{LogLevel: slog.LevelInfo}}),
	}, testsupport.Logger())
	if err := store.Load(t.Context()); err != nil {
		t.Fatal(err)
	}
	level := new(slog.LevelVar)
	watchSettings(store, level, func(settings.Values) {})

	for _, want := range []slog.Level{slog.LevelDebug, slog.LevelError} {
		name, _ := json.Marshal(strings.ToLower(want.String()))
		if _, err := store.Save(t.Context(), settings.Edit{
			Section: settings.SectionServer, Actor: audit.Staff(7, "Sam Ortiz"),
			Values: map[string]json.RawMessage{"log_level": name},
		}); err != nil {
			t.Fatal(err)
		}
		if got := level.Level(); got != want {
			t.Fatalf("the level is %s, want %s", got, want)
		}
	}
}

// A configuration that does not validate stops the server before anything is opened,
// and says which setting is wrong.
func TestRunContextRefusesAConfigurationThatDoesNotValidate(t *testing.T) {
	t.Chdir(t.TempDir()) // so a developer's .env is not loaded
	t.Setenv("APP_ENV", "staging")

	err := runContext(t.Context())
	if err == nil || !strings.Contains(err.Error(), "APP_ENV") {
		t.Fatalf("runContext with APP_ENV=staging = %v, want an error naming APP_ENV", err)
	}
}

// An address something else is listening on is a startup failure that names the
// address, not a server that stays up having served nothing.
func TestServeReportsAnAddressItCannotListenOn(t *testing.T) {
	taken, err := (&net.ListenConfig{}).Listen(t.Context(), "tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = taken.Close() })

	cfg := config.Load()
	cfg.Server.Addr = taken.Addr().String()
	err = serve(t.Context(), newServer(cfg, http.NotFoundHandler()), cfg, testsupport.Logger())
	if err == nil || !strings.Contains(err.Error(), cfg.Server.Addr) {
		t.Fatalf("serve on a taken address = %v, want an error naming %s", err, cfg.Server.Addr)
	}
}

func TestNewEngineSetsReleaseModeInProduction(t *testing.T) {
	t.Cleanup(func() { gin.SetMode(gin.TestMode) })

	cfg := config.Config{App: config.AppConfig{Env: config.EnvProduction}}
	_ = newEngine(cfg, testsupport.Logger(), metrics.NewRegistry("test"))

	if gin.Mode() != gin.ReleaseMode {
		t.Fatalf("gin mode = %q, want release", gin.Mode())
	}
}

// Off by default, Gin answers a wrong method with the 404 the NoRoute handler
// produces, which for this server means the HTML shell, for an API path that
// exists.
func TestNewEngineAnswers405(t *testing.T) {
	cfg := config.Config{App: config.AppConfig{Env: config.EnvDevelopment}}
	r := newEngine(cfg, testsupport.Logger(), metrics.NewRegistry("test"))
	r.GET("/only-get", func(c *gin.Context) { c.Status(http.StatusOK) })

	w := httptest.NewRecorder()
	r.ServeHTTP(w, httptest.NewRequestWithContext(t.Context(), http.MethodPost, "/only-get", nil))

	if w.Code != http.StatusMethodNotAllowed || !strings.Contains(w.Body.String(), `"code":"method_not_allowed"`) {
		t.Fatalf("POST to a GET-only route = %d %s, want 405 as JSON", w.Code, w.Body)
	}
}

// clientIP builds an engine trusting proxies, and returns the address it gives a
// request that came from 192.0.2.5 saying it was passed on for 203.0.113.1.
func clientIP(t *testing.T, proxies []string) string {
	t.Helper()
	cfg := config.Config{App: config.AppConfig{Env: config.EnvDevelopment}}
	cfg.Server.TrustedProxies = proxies
	r := newEngine(cfg, testsupport.Logger(), metrics.NewRegistry("test"))

	var seen string
	r.GET("/ip", func(c *gin.Context) {
		seen = c.ClientIP()
		c.Status(http.StatusOK)
	})
	req := httptest.NewRequestWithContext(t.Context(), http.MethodGet, "/ip", nil)
	req.Header.Set("X-Forwarded-For", "203.0.113.1")
	req.RemoteAddr = "192.0.2.5:12345"
	r.ServeHTTP(httptest.NewRecorder(), req)
	return seen
}

// Empty trusted proxies means ClientIP is the peer address, so a client cannot
// forge its own IP with an X-Forwarded-For header.
func TestNewEngineDoesNotTrustForwardedHeadersByDefault(t *testing.T) {
	if got := clientIP(t, nil); got != "192.0.2.5" {
		t.Fatalf("trusting nobody, ClientIP = %q, want the peer address 192.0.2.5", got)
	}
}

func TestNewEngineTrustsTheConfiguredProxies(t *testing.T) {
	if got := clientIP(t, []string{"192.0.2.0/24"}); got != "203.0.113.1" {
		t.Fatalf("trusting the proxy, ClientIP = %q, want who it passed the request on for", got)
	}
	if got := clientIP(t, []string{"198.51.100.0/24"}); got != "192.0.2.5" {
		t.Fatalf("trusting another proxy, ClientIP = %q, want the peer", got)
	}
}

// Validate refuses a list Gin cannot read, so only a Config built in code gets here,
// and it must fail towards trusting nobody rather than towards the header.
func TestNewEngineTrustsNobodyWhenGinCannotReadTheList(t *testing.T) {
	if got := clientIP(t, []string{"192.0.2.0/24", "proxy.internal"}); got != "192.0.2.5" {
		t.Fatalf("with a list Gin cannot read, ClientIP = %q, want the peer", got)
	}
}

func TestNewServerHasTimeouts(t *testing.T) {
	srv := newServer(config.Load(), http.NotFoundHandler())

	// A server with no ReadHeaderTimeout holds a connection that has sent
	// nothing for as long as the client likes, which is what a slowloris is and
	// is cheap to do thousands of times.
	if srv.ReadHeaderTimeout == 0 {
		t.Error("ReadHeaderTimeout is unset")
	}
	if srv.ReadTimeout == 0 || srv.WriteTimeout == 0 || srv.IdleTimeout == 0 {
		t.Errorf("a timeout is unset: %+v", srv)
	}
}

func freeAddr(t *testing.T) string {
	t.Helper()
	l, err := (&net.ListenConfig{}).Listen(context.Background(), "tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = l.Close() }()
	return l.Addr().String()
}
