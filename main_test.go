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
	"errors"
	"fmt"
	"log/slog"
	"net"
	"net/http"
	"net/http/httptest"
	"os"
	"os/signal"
	"path/filepath"
	"reflect"
	"regexp"
	"runtime"
	"slices"
	"strconv"
	"strings"
	"sync"
	"sync/atomic"
	"syscall"
	"testing"
	"time"

	"github.com/gin-gonic/gin"
	"gorm.io/gorm"

	"github.com/billcycle/billcycle/api"
	"github.com/billcycle/billcycle/api/metrics"
	"github.com/billcycle/billcycle/config"
	"github.com/billcycle/billcycle/initializers"
	"github.com/billcycle/billcycle/middlewares"
	"github.com/billcycle/billcycle/migrations"
	"github.com/billcycle/billcycle/models"
	"github.com/billcycle/billcycle/services/audit"
	"github.com/billcycle/billcycle/services/imports"
	"github.com/billcycle/billcycle/services/payments/connect"
	"github.com/billcycle/billcycle/services/payments/paypal"
	"github.com/billcycle/billcycle/services/payments/provider"
	"github.com/billcycle/billcycle/services/secrets"
	"github.com/billcycle/billcycle/services/settings"
	"github.com/billcycle/billcycle/services/staff"
	"github.com/billcycle/billcycle/testsupport"
)

func init() { gin.SetMode(gin.TestMode) }

// In Docker, BillCycle believes the address its proxy passes on for each
// visitor, so only the proxy may reach the port it publishes. Every port the
// Compose file publishes, the test databases' too, and every one the guide
// and the README say to, is for the machine it is on alone.
func TestPortsArePublishedToTheirOwnMachineAlone(t *testing.T) {
	published := regexp.MustCompile(`(?:-p |^ +- ")([0-9.]+:)?[0-9]+:[0-9]+\b`)
	for _, file := range []string{"docker-compose.yml", "docs/deploying.md", "README.md"} {
		data, err := os.ReadFile(file)
		if err != nil {
			t.Fatal(err)
		}
		found := 0
		for i, line := range strings.Split(string(data), "\n") {
			m := published.FindStringSubmatch(line)
			if m == nil {
				continue
			}
			found++
			if m[1] != "127.0.0.1:" {
				t.Errorf("%s:%d publishes a port to more than its own machine: %s", file, i+1, strings.TrimSpace(line))
			}
		}
		if found == 0 {
			t.Errorf("%s publishes no port that this test finds", file)
		}
	}
}

// Whatever builds a BillCycle for a server stamps it with production, the one
// mode it then runs in: the script that packs a release, the image, and make
// build as the guide says to run it. The linker says nothing of a stamp it finds no
// variable for, or was never given, so a release without this one would run
// as a development server, on the key published in BillCycle's own code, on
// any machine where nobody set APP_ENV.
func TestWhatIsBuiltForAServerRunsInProduction(t *testing.T) {
	stamped := regexp.MustCompile(`-X main\.Version=`)
	for _, build := range []struct {
		file string
		// What a line that builds is known by, and what it has to say.
		line *regexp.Regexp
		says string
	}{
		{"Dockerfile", stamped, ` -X main.Env=production"`},
		{"scripts/dist.sh", stamped, ` -X main.Env=production"`},
		{"Makefile", stamped, " -X main.Env=$(BUILD_ENV)"},
		{"docs/deploying.md", regexp.MustCompile(`^(GOOS=.* )?make build\b`), "make build BUILD_ENV=production"},
	} {
		data, err := os.ReadFile(filepath.FromSlash(build.file))
		if err != nil {
			t.Fatal(err)
		}
		found := 0
		for i, line := range strings.Split(string(data), "\n") {
			if !build.line.MatchString(line) {
				continue
			}
			found++
			if !strings.Contains(line, build.says) {
				t.Errorf("%s:%d builds without saying %q: %s", build.file, i+1, build.says, strings.TrimSpace(line))
			}
		}
		if found == 0 {
			t.Errorf("%s has no line that builds", build.file)
		}
	}
}

// A release told to run as a development server stays one for production: the
// server and its commands ask for what production needs, rather than go on
// with the published key.
func TestAReleaseRunsInProductionWhateverItIsTold(t *testing.T) {
	built := Env
	Env = config.EnvProduction
	t.Cleanup(func() { Env = built })

	for name, start := range map[string]func(ctx context.Context) error{
		"the server": runContext,
		"a command": func(ctx context.Context) error {
			_, _, done, err := openDatabase(ctx)
			if err == nil {
				done()
			}
			return err
		},
	} {
		t.Run(name, func(t *testing.T) {
			serverEnv(t)
			t.Setenv("APP_ENV", config.EnvDevelopment)
			t.Setenv("PUBLIC_URL", "https://billing.example.com")
			t.Setenv("SECRET_KEY", "")
			// Bounded, so that a server that started after all serves only
			// until the test gives up on it.
			ctx, cancel := context.WithTimeout(t.Context(), 30*time.Second)
			defer cancel()
			err := start(ctx)
			if err == nil || !strings.Contains(err.Error(), "SECRET_KEY") || !strings.Contains(err.Error(), "APP_ENV=development is ignored") {
				t.Fatalf("started with %v, want it refused without SECRET_KEY, saying APP_ENV is ignored", err)
			}
		})
	}
}

// The proxies in .deploy/examples/ repeat what BillCycle does on its side:
// where it listens, the largest file it takes, and how long it takes over an
// answer.
// Whoever changes one of those here finds the example that has to follow. Nor
// does any of them write a header on an answer, which the browser would get in
// place of the one BillCycle gave that page.
func TestTheProxyExamplesFitBillCycle(t *testing.T) {
	t.Setenv("ADDR", "")
	t.Setenv("SERVER_WRITE_TIMEOUT", "")
	server := config.Load(config.Build{}).Server
	_, port, err := net.SplitHostPort(server.Addr)
	if err != nil {
		t.Fatal(err)
	}
	answer, upload := int(server.WriteTimeout.Seconds()), imports.UploadLimit>>20
	writes := regexp.MustCompile(`add_header|\bHeader (always )?(set|add)|header_down|http-(after-)?response|customresponseheaders`)

	for _, ex := range []struct {
		file     string
		upstream string
		// What a number in the file has to be more than, by the setting that
		// the number follows.
		more map[string]int
	}{
		{"nginx/billcycle.conf", "proxy_pass http://" + server.Addr + ";",
			map[string]int{"client_max_body_size ": upload, "proxy_read_timeout ": answer, "proxy_send_timeout ": answer}},
		{"apache/billcycle.conf", "ProxyPass / http://" + server.Addr + "/ ", map[string]int{"timeout=": answer}},
		{"caddy/Caddyfile", "reverse_proxy " + server.Addr + " {", nil},
		{"haproxy/haproxy.cfg", "server billcycle1 " + server.Addr + " check", map[string]int{"    # Longer than SERVER_WRITE_TIMEOUT, so that BillCycle's applies.\n    timeout server ": answer}},
		{"traefik/compose.yml", `loadbalancer.server.port: "` + port + `"`, nil},
	} {
		t.Run(ex.file, func(t *testing.T) {
			data, err := os.ReadFile(filepath.Join(".deploy", "examples", "proxy", filepath.FromSlash(ex.file)))
			if err != nil {
				t.Fatal(err)
			}
			text := string(data)
			if !strings.Contains(text, ex.upstream) {
				t.Errorf("does not say %q", ex.upstream)
			}
			if m := writes.FindString(text); m != "" {
				t.Errorf("writes a header on what BillCycle answers: %s", m)
			}
			for setting, least := range ex.more {
				found := regexp.MustCompile(regexp.QuoteMeta(setting)+`(\d+)`).FindAllStringSubmatch(text, -1)
				if len(found) == 0 {
					t.Errorf("does not say %q", setting)
				}
				for _, m := range found {
					if n, _ := strconv.Atoi(m[1]); n <= least {
						t.Errorf("%s%d is no more than BillCycle's own %d", setting, n, least)
					}
				}
			}
		})
	}
}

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

// A .env the check cannot read fails it, even with a healthy server on the
// address the environment gives: it is what the server refuses to start on.
func TestHealthcheckRefusesAnEnvFileItCannotRead(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		w.WriteHeader(http.StatusOK)
	}))
	t.Cleanup(srv.Close)

	t.Setenv("ADDR", srv.Listener.Addr().String())
	t.Chdir(t.TempDir())
	badEnvFile(t)
	if code := healthcheck(); code != 1 {
		t.Fatalf("healthcheck with a .env it cannot read = %d, want 1", code)
	}
}

// An address that cannot be made into one to ask fails the check, rather
// than the check failing.
func TestHealthcheckOfAnAddressThatIsNotOne(t *testing.T) {
	t.Chdir(t.TempDir())
	t.Setenv("ADDR", "billing host:8080")
	if code := healthcheck(); code != 1 {
		t.Fatalf("healthcheck of %q = %d, want 1", "billing host:8080", code)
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

// Admin given an address of its own is served there and nowhere else: the
// site's listener has none of its API, admin's has none of the site's, and
// both answer /health and stop together.
func TestAdminAtAnAddressOfItsOwn(t *testing.T) {
	site, admin := freeAddr(t), freeAddr(t)
	t.Setenv("ADDR", site)
	t.Setenv("ADMIN_ADDR", admin)
	t.Setenv("ADMIN_PUBLIC_URL", "http://"+admin)
	t.Setenv("DB_DRIVER", "sqlite")
	t.Setenv("DB_NAME", filepath.Join(t.TempDir(), "run.db"))
	t.Chdir(t.TempDir()) // so a developer's .env is not loaded

	stop := startServer(t, site)
	if err := awaitHealthy(admin); err != nil {
		t.Error(err)
	}
	for _, tt := range []struct {
		addr, path string
		want       int
	}{
		{site, "/api/v1/business", http.StatusOK},
		{site, "/api/v1/admin/business", http.StatusNotFound},
		{site, "/metrics", http.StatusOK},
		{admin, "/api/v1/admin/business", http.StatusOK},
		{admin, "/api/v1/business", http.StatusNotFound},
		{admin, "/metrics", http.StatusNotFound},
	} {
		req, _ := http.NewRequestWithContext(t.Context(), http.MethodGet, "http://"+tt.addr+tt.path, nil)
		resp, err := http.DefaultClient.Do(req)
		if err != nil {
			t.Errorf("%s on %s: %v", tt.path, tt.addr, err)
			continue
		}
		_ = resp.Body.Close()
		if resp.StatusCode != tt.want {
			t.Errorf("%s on %s's listener = %d, want %d", tt.path,
				map[string]string{site: "the site", admin: "admin"}[tt.addr], resp.StatusCode, tt.want)
		}
	}
	stop()
	for _, addr := range []string{site, admin} {
		if c, err := (&net.Dialer{Timeout: time.Second}).DialContext(t.Context(), "tcp", addr); err == nil {
			_ = c.Close()
			t.Errorf("%s still listens", addr)
		}
	}
}

// startServer runs the whole server on addr, as the environment configures
// it, until it answers /health, and returns what stops it.
func startServer(t *testing.T, addr string) (stop func()) {
	t.Helper()
	ctx, cancel := context.WithCancel(context.Background())
	done := make(chan error, 1)
	go func() { done <- runContext(ctx) }()

	if err := awaitHealthy(addr); err != nil {
		cancel()
		t.Fatal(err)
	}

	return func() {
		t.Helper()
		cancel()
		if err := <-done; err != nil {
			t.Fatalf("runContext returned %v after cancel", err)
		}
	}
}

// awaitHealthy waits up to ten seconds for the server on addr to answer
// /health with a 200, and says why when it does not.
func awaitHealthy(addr string) error {
	deadline := time.Now().Add(10 * time.Second)
	for {
		req, _ := http.NewRequestWithContext(context.Background(), http.MethodGet, "http://"+addr+"/health", nil)
		resp, err := http.DefaultClient.Do(req)
		if err == nil {
			_ = resp.Body.Close()
			if resp.StatusCode != http.StatusOK {
				return fmt.Errorf("/health = %d", resp.StatusCode)
			}
			return nil
		}
		if time.Now().After(deadline) {
			return fmt.Errorf("server did not come up: %w", err)
		}
		time.Sleep(50 * time.Millisecond)
	}
}

// serverEnv points the server at a database of the test's own and an
// address nothing listens on, from a directory with no .env in it, and gives
// the tests after it back the logger the server installs over theirs.
func serverEnv(t *testing.T) (addr string) {
	t.Helper()
	addr = freeAddr(t)
	t.Setenv("ADDR", addr)
	t.Setenv("APP_ENV", "development")
	t.Setenv("DB_DRIVER", "sqlite")
	t.Setenv("DB_NAME", filepath.Join(t.TempDir(), "run.db"))
	t.Chdir(t.TempDir())
	before := slog.Default()
	t.Cleanup(func() { slog.SetDefault(before) })
	return addr
}

// prepared opens the database the environment names, before the server or a
// command does, and makes change to it: what somebody, or another program,
// left there.
func prepared(t *testing.T, change func(gdb *gorm.DB) error) {
	t.Helper()
	gdb, err := initializers.InitDatabase(t.Context(), config.Load(config.Build{}), testsupport.Logger())
	if err != nil {
		t.Fatal(err)
	}
	defer func() {
		if pool, err := gdb.DB(); err == nil {
			_ = pool.Close()
		}
	}()
	if err := change(gdb); err != nil {
		t.Fatal(err)
	}
}

// migratedWithout is a database migrated and then missing a table, as one
// built by a different version of BillCycle would be.
func migratedWithout(table any) func(gdb *gorm.DB) error {
	return func(gdb *gorm.DB) error {
		if err := migrations.Run(gdb); err != nil {
			return err
		}
		return gdb.Migrator().DropTable(table)
	}
}

// madeBy is a database in which another program has made a table first, by
// the statement given.
func madeBy(statement string) func(gdb *gorm.DB) error {
	return func(gdb *gorm.DB) error { return gdb.Exec(statement).Error }
}

// migratedThen is a database migrated, and then changed by the statement
// given: a row another program wrote there, say.
func migratedThen(statement string) func(gdb *gorm.DB) error {
	return func(gdb *gorm.DB) error {
		if err := migrations.Run(gdb); err != nil {
			return err
		}
		return gdb.Exec(statement).Error
	}
}

// unreadableSetting is a setting another program saved, with a time that is
// not one. Every column is there, so the database passes Verify, and the row
// cannot be read.
const unreadableSetting = "INSERT INTO settings (name, value, updated_at, updated_by) VALUES ('general', '{}', 'not a time', '')"

// unreadableTemplate is an email template another program saved, with a
// time that is not one: the server cannot tell which emails to write from
// it, and does not start until it can.
const unreadableTemplate = "INSERT INTO email_templates (kind, language, subject, html, updated_by_id, updated_by, " +
	"created_at, updated_at) VALUES ('overdue', 'en', 'Overdue', '', 0, '', 'not a time', 'not a time')"

// badEnvFile writes a .env where the test runs that cannot be read: a quote
// opened and never closed.
func badEnvFile(t *testing.T) {
	t.Helper()
	if err := os.WriteFile(".env", []byte(`PUBLIC_URL="https://billing.example.com`+"\n"), 0o600); err != nil {
		t.Fatal(err)
	}
}

// The server refuses to start on what it cannot use, before it listens, and
// says what that was: a .env it cannot read, a database it cannot open, a
// record of migrations it cannot read or add to, a schema without a table
// this version needs, a table of another program's where one it needs should
// be, and settings it cannot read.
func TestRunContextRefusesWhatItCannotUse(t *testing.T) {
	tests := []struct {
		name    string
		prepare func(t *testing.T)
		says    string
	}{
		{"a .env it cannot read", badEnvFile, "load .env"},
		{"a database it cannot open", func(t *testing.T) { t.Setenv("DB_NAME", t.TempDir()) }, "open SQLite database at"},
		{"a record of migrations kept by another tool", func(t *testing.T) {
			// golang-migrate's, which has no id column to read.
			prepared(t, madeBy("CREATE TABLE schema_migrations (version BIGINT NOT NULL PRIMARY KEY, dirty BOOLEAN NOT NULL)"))
		}, "read schema_migrations"},
		{"a record of migrations it cannot add to", func(t *testing.T) {
			prepared(t, madeBy("CREATE TABLE schema_migrations (id VARCHAR(255) PRIMARY KEY, applied_by VARCHAR(64) NOT NULL)"))
		}, "apply migrations"},
		{"a schema without a table", func(t *testing.T) { prepared(t, migratedWithout(&models.JobRun{})) }, "1 table(s): job_runs."},
		// The baseline leaves a table that is there already, and Verify
		// names the columns this one lacks.
		{"a settings table of another program's", func(t *testing.T) {
			prepared(t, madeBy("CREATE TABLE settings (setting_key VARCHAR(100) PRIMARY KEY, setting_value TEXT)"))
		}, "column(s): settings.name"},
		{"settings it cannot read", func(t *testing.T) { prepared(t, migratedThen(unreadableSetting)) }, "read the settings"},
		{"email templates it cannot read", func(t *testing.T) { prepared(t, migratedThen(unreadableTemplate)) },
			"read the email templates"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			serverEnv(t)
			tt.prepare(t)
			// Bounded, so that a server that started after all serves only
			// until the test gives up on it.
			ctx, cancel := context.WithTimeout(t.Context(), 30*time.Second)
			defer cancel()
			if err := runContext(ctx); err == nil || !strings.Contains(err.Error(), tt.says) {
				t.Fatalf("runContext = %v, want it refused, saying %q", err, tt.says)
			}
		})
	}
}

// A container is stopped with SIGTERM, which the server takes as the signal
// to finish what it is answering and stop: run returns with nothing to
// report, rather than the process being killed part way.
func TestRunStopsOnSIGTERM(t *testing.T) {
	if runtime.GOOS == "windows" {
		t.Skip("Windows has no SIGTERM to send")
	}
	addr := serverEnv(t)
	self, err := os.FindProcess(os.Getpid())
	if err != nil {
		t.Fatal(err)
	}
	// Caught here as well, a SIGTERM that came before run asked for it
	// cannot end the test binary instead.
	caught := make(chan os.Signal, 1)
	signal.Notify(caught, syscall.SIGTERM)
	t.Cleanup(func() { signal.Stop(caught) })

	done := make(chan error, 1)
	go func() { done <- run() }()
	if err := awaitHealthy(addr); err != nil {
		_ = self.Signal(syscall.SIGTERM)
		t.Fatalf("%v; run: %v", err, <-done)
	}
	if err := self.Signal(syscall.SIGTERM); err != nil {
		t.Fatal(err)
	}
	select {
	case err := <-done:
		if err != nil {
			t.Fatalf("run after SIGTERM = %v, want nil", err)
		}
	case <-time.After(30 * time.Second):
		t.Fatal("run did not return after SIGTERM")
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

	gdb, err := initializers.InitDatabase(t.Context(), config.Load(config.Build{}), testsupport.Logger())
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

// The log level follows Settings › Server while the server runs, payments
// online follow Stripe's keys, and PayPal's, and the directory's sessions end
// while it is off.
func TestTheServerFollowsTheSettings(t *testing.T) {
	gdb := testsupport.OpenDB(t)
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
	online := provider.NewSwitch(config.ProviderStripe, nil)
	payPal := provider.NewSwitch(paypal.Name, nil)
	var checked []string
	checkDomain := func(v settings.Values) { checked = append(checked, v.From().Address) }
	watchSettings(store, level, func(settings.Values) {}, checkDomain, connect.New(online, payPal,
		"https://billing.example.com", connect.Options{}, testsupport.Logger()),
		staff.New(gdb, staff.Options{Settings: store}, testsupport.Logger()))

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

	if _, err := store.Save(t.Context(), settings.Edit{
		Section: settings.SectionStripe, Actor: audit.Staff(7, "Sam Ortiz"), Recent: true,
		Values: map[string]json.RawMessage{
			"stripe_publishable_key": json.RawMessage(`"pk_test_51Example"`),
			"stripe_secret_key":      json.RawMessage(`"sk_test_51Example"`),
			"stripe_webhook_secret":  json.RawMessage(`"whsec_Example"`),
		},
	}); err != nil {
		t.Fatal(err)
	}
	if !online.Ready() {
		t.Fatal("Stripe's keys were saved, and payments online are not ready")
	}

	if _, err := store.Save(t.Context(), settings.Edit{
		Section: settings.SectionPayPal, Actor: audit.Staff(7, "Sam Ortiz"), Recent: true,
		Values: map[string]json.RawMessage{
			"paypal_client_id":  json.RawMessage(`"AXq7ExampleLiveClient"`),
			"paypal_secret":     json.RawMessage(`"EKm4ExampleLiveSecret"`),
			"paypal_webhook_id": json.RawMessage(`"8PT597110X687430LKGECATA"`),
		},
	}); err != nil {
		t.Fatal(err)
	}
	if !payPal.Ready() {
		t.Fatal("PayPal's keys were saved, and PayPal is not ready")
	}

	// The domain check is told of a change to the address email is from,
	// whether Sending mail gives it or the billing email is it.
	for _, edit := range []settings.Edit{
		{Section: settings.SectionGeneral, Values: map[string]json.RawMessage{
			"billing_email": json.RawMessage(`"accounts@example.com"`),
		}},
		{Section: settings.SectionMail, Values: map[string]json.RawMessage{
			"from_address": json.RawMessage(`"billing@example.com"`),
		}},
	} {
		edit.Actor = audit.Staff(7, "Sam Ortiz")
		if _, err := store.Save(t.Context(), edit); err != nil {
			t.Fatal(err)
		}
	}
	if !slices.Equal(checked, []string{"accounts@example.com", "billing@example.com"}) {
		t.Fatalf("the domain check was told of %q", checked)
	}

	subject := strings.Repeat("ab", 32)
	person := models.Staff{
		Username: "farah", Name: "Farah Nasser", Role: models.RoleAdmin, Source: models.SourceDirectory,
		Subject: &subject, CreatedAt: time.Now(), UpdatedAt: time.Now(),
	}
	if err := gdb.Create(&person).Error; err != nil {
		t.Fatal(err)
	}
	if err := gdb.Create(&models.StaffSession{
		StaffID: person.ID, TokenHash: strings.Repeat("cd", 32), Via: models.SourceDirectory,
		CreatedAt: time.Now(), LastSeenAt: time.Now(), ExpiresAt: time.Now().Add(time.Hour), RecentAuthAt: time.Now(),
	}).Error; err != nil {
		t.Fatal(err)
	}
	if _, err := store.Save(t.Context(), settings.Edit{
		Section: settings.SectionSignIn, Actor: audit.Staff(7, "Sam Ortiz"), Recent: true,
		Values: map[string]json.RawMessage{"password_length": json.RawMessage(`14`)},
	}); err != nil {
		t.Fatal(err)
	}
	var open int64
	if err := gdb.Model(&models.StaffSession{}).Count(&open).Error; err != nil || open != 0 {
		t.Fatalf("%d sessions with the directory off (%v)", open, err)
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

	cfg := config.Load(config.Build{})
	cfg.Server.Addr = taken.Addr().String()
	err = serve(t.Context(), cfg, testsupport.Logger(), newServer(cfg, cfg.Server.Addr, http.NotFoundHandler()))
	if err == nil || !strings.Contains(err.Error(), cfg.Server.Addr) {
		t.Fatalf("serve on a taken address = %v, want an error naming %s", err, cfg.Server.Addr)
	}
}

// Of two listeners, one that cannot listen stops the other: a server that
// answered customers and none of its staff would look well from outside.
func TestServeStopsBothWhenOneCannotListen(t *testing.T) {
	taken, err := (&net.ListenConfig{}).Listen(t.Context(), "tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = taken.Close() })

	cfg := config.Load(config.Build{})
	site := newServer(cfg, freeAddr(t), http.NotFoundHandler())
	admin := newServer(cfg, taken.Addr().String(), http.NotFoundHandler())
	err = serve(t.Context(), cfg, testsupport.Logger(), site, admin)
	if err == nil || !strings.HasPrefix(err.Error(), "listen on "+admin.Addr) {
		t.Fatalf("serve = %v, want the address admin could not listen on", err)
	}
	if c, err := (&net.Dialer{Timeout: time.Second}).DialContext(t.Context(), "tcp", site.Addr); err == nil {
		_ = c.Close()
		t.Fatal("the site still listens")
	}
}

// A request still being answered when the time to finish those in flight
// runs out is cut off, and serve says so: the difference between a clean
// restart and one that cut somebody off.
func TestServeSaysWhenARequestOutlastsTheShutdown(t *testing.T) {
	cfg := config.Load(config.Build{})
	cfg.Server.Addr = freeAddr(t)
	cfg.Server.ShutdownTimeout = 100 * time.Millisecond

	answering, release := make(chan struct{}), make(chan struct{})
	var once sync.Once
	slow := http.HandlerFunc(func(http.ResponseWriter, *http.Request) {
		once.Do(func() { close(answering) })
		<-release
	})
	ctx, cancel := context.WithCancel(t.Context())
	defer cancel()
	served := make(chan error, 1)
	go func() { served <- serve(ctx, cfg, testsupport.Logger(), newServer(cfg, cfg.Server.Addr, slow)) }()

	go func() {
		// Asked until the server is listening; the request that gets in
		// waits there for the test to let it go.
		for ctx.Err() == nil {
			req, _ := http.NewRequestWithContext(context.Background(), http.MethodGet, "http://"+cfg.Server.Addr+"/", nil)
			if resp, err := http.DefaultClient.Do(req); err == nil {
				_ = resp.Body.Close()
				return
			}
			time.Sleep(10 * time.Millisecond)
		}
	}()
	select {
	case <-answering:
	case err := <-served:
		t.Fatalf("serve returned %v before it was asked anything", err)
	case <-time.After(10 * time.Second):
		t.Fatal("the request never reached the server")
	}

	cancel()
	err := <-served
	close(release)
	if !errors.Is(err, context.DeadlineExceeded) || !strings.HasPrefix(err.Error(), "shutdown: ") {
		t.Fatalf("serve with a request outlasting the shutdown = %v, want the shutdown's deadline exceeded", err)
	}
}

func TestNewEngineSetsReleaseModeInProduction(t *testing.T) {
	t.Cleanup(func() { gin.SetMode(gin.TestMode) })

	cfg := config.Config{App: config.AppConfig{Env: config.EnvProduction}}
	_ = newEngine(cfg, api.Both, testsupport.Logger(), metrics.NewRegistry("test"))

	if gin.Mode() != gin.ReleaseMode {
		t.Fatalf("gin mode = %q, want release", gin.Mode())
	}
}

// Off by default, Gin answers a wrong method with the 404 the NoRoute handler
// produces, which for this server means the HTML shell, for an API path that
// exists.
func TestNewEngineAnswers405(t *testing.T) {
	cfg := config.Config{App: config.AppConfig{Env: config.EnvDevelopment}}
	r := newEngine(cfg, api.Both, testsupport.Logger(), metrics.NewRegistry("test"))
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
	r := newEngine(cfg, api.Both, testsupport.Logger(), metrics.NewRegistry("test"))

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
	srv := newServer(config.Load(config.Build{}), "127.0.0.1:8080", http.NotFoundHandler())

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

// freeAddr is an address on this machine that nothing listens on. Its port is
// none of those the system hands out by itself: one that it had just handed
// out could be another program's before the server comes to listen there.
func freeAddr(t *testing.T) string {
	t.Helper()
	for {
		addr := fmt.Sprintf("127.0.0.1:%d", 20_000+(os.Getpid()*16+int(ports.Add(1)))%10_000)
		if l, err := (&net.ListenConfig{}).Listen(t.Context(), "tcp", addr); err == nil {
			_ = l.Close()
			return addr
		}
	}
}

var ports atomic.Int32 // How many freeAddr has looked at.

// The site's pages may use Stripe's script, frames and API, and the windows it
// opens, while Stripe takes the payments, keys saved or not; under the
// development stand-in nothing beyond this origin. Admin's pages are where
// api/ui serves them.
func TestPagesAllowStripeOnlyWhileItTakesThePayments(t *testing.T) {
	for _, tc := range []struct {
		provider string
		script   []string
	}{
		{config.ProviderStripe, []string{"https://js.stripe.com", "https://*.js.stripe.com"}},
		{config.ProviderDev, nil},
	} {
		t.Run(tc.provider, func(t *testing.T) {
			cfg := config.Config{App: config.AppConfig{BillingProvider: tc.provider, PublicURL: "https://billing.example.com"}}
			p := pages(cfg, api.Both)
			if p.Admin != "/admin" || len(p.AdminMay.Image) != 0 {
				t.Errorf("Admin = %q, showing pictures from %v, want /admin and none", p.Admin, p.AdminMay.Image)
			}
			// Each at an address of its own: the site's pages may use the same
			// with no admin among them, and every one of admin's only shows
			// the site's pictures.
			if site := pages(cfg, api.SiteOnly); site.Admin != "" || !reflect.DeepEqual(site.Site, p.Site) ||
				site.SiteOpensWindows != p.SiteOpensWindows {
				t.Errorf("the site alone: %+v", site)
			}
			if admin, want := pages(cfg, api.AdminOnly), (middlewares.Pages{
				Admin: "/", AdminMay: middlewares.Sources{Image: []string{"https://billing.example.com"}},
			}); !reflect.DeepEqual(admin, want) {
				t.Errorf("admin alone: %+v", admin)
			}
			if fmt.Sprint(p.Site.Script) != fmt.Sprint(tc.script) {
				t.Errorf("Script = %v, want %v", p.Site.Script, tc.script)
			}
			if stripe := tc.script != nil; (len(p.Site.Frame) > 0) != stripe || (len(p.Site.Connect) > 0) != stripe ||
				p.SiteOpensWindows != stripe {
				t.Errorf("Frame = %v, Connect = %v, SiteOpensWindows = %v, for %s",
					p.Site.Frame, p.Site.Connect, p.SiteOpensWindows, tc.provider)
			}
		})
	}
}
