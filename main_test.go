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
	"net"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"sync/atomic"
	"testing"
	"time"
)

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
	if _, handled := handleArgs(nil); handled {
		t.Fatal("no arguments must run the server")
	}
	if code, handled := handleArgs([]string{"--version"}); !handled || code != 0 {
		t.Fatalf("--version = %d, %v", code, handled)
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
				t.Fatalf("/health = %d", resp.StatusCode)
			}
			break
		}
		if time.Now().After(deadline) {
			t.Fatalf("server did not come up: %v", err)
		}
		time.Sleep(50 * time.Millisecond)
	}

	cancel()
	if err := <-done; err != nil {
		t.Fatalf("runContext returned %v after cancel", err)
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
