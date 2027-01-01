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

package config

import (
	"bytes"
	"encoding/base64"
	"log/slog"
	"strings"
	"testing"
)

// clearEnv unsets every variable these tests read, so a developer's own shell, which
// may well point DB_DRIVER at a database, cannot change what they find.
func clearEnv(t *testing.T) {
	t.Helper()
	for _, k := range []string{
		"APP_ENV", "LOG_LEVEL", "LOG_FORMAT", "PUBLIC_URL", "ADMIN_PUBLIC_URL",
		"ADDR", "ADMIN_ADDR", "TRUSTED_PROXIES", "HSTS_ENABLED", "METRICS_TOKEN",
		"SERVER_READ_HEADER_TIMEOUT", "SERVER_READ_TIMEOUT", "SERVER_WRITE_TIMEOUT",
		"SERVER_IDLE_TIMEOUT", "SERVER_SHUTDOWN_TIMEOUT",
		"DB_DRIVER", "DB_HOST", "DB_PORT", "DB_NAME", "DB_USER", "DB_PASSWORD", "DB_SSLMODE",
		"DB_MAX_OPEN_CONNS", "DB_MAX_IDLE_CONNS", "DB_CONN_MAX_LIFETIME", "DB_CONN_MAX_IDLE_TIME",
		"DB_CONNECT_RETRIES", "DB_CONNECT_BACKOFF", "DB_SLOW_QUERY_THRESHOLD",
		"SECRET_KEY", "MAIL_SENDER", "BILLING_PROVIDER",
	} {
		t.Setenv(k, "")
	}
}

func TestLoadDefaultsValidate(t *testing.T) {
	clearEnv(t)
	cfg := Load(Build{})
	if _, err := cfg.Validate(); err != nil {
		t.Fatalf("defaults must validate: %v", err)
	}
	if cfg.Database.Driver != DriverSQLite {
		t.Fatalf("default driver = %q, want %q", cfg.Database.Driver, DriverSQLite)
	}
}

// A release is built to run in production, and does whatever APP_ENV says,
// with a word to whoever set it to something else. A program built from the
// source leaves it to APP_ENV. Either way the version is the build's.
func TestTheBuildDecidesTheModeAndTheVersion(t *testing.T) {
	release := Build{Version: "v1.2.3", Env: EnvProduction}
	source := Build{Version: "dev"}
	tests := []struct {
		name    string
		build   Build
		appEnv  string
		want    string
		ignored string
	}{
		{"a release", release, "", EnvProduction, ""},
		{"a release told what it is", release, "Production", EnvProduction, ""},
		{"a release told to be a development server", release, "development", EnvProduction,
			"APP_ENV=development is ignored: this BillCycle was built to run in production"},
		{"a release told what no BillCycle is", release, "staging", EnvProduction,
			"APP_ENV=staging is ignored: this BillCycle was built to run in production"},
		{"from the source", source, "", EnvDevelopment, ""},
		{"from the source, for a server", source, "production", EnvProduction, ""},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			clearEnv(t)
			t.Setenv("APP_ENV", tt.appEnv)
			t.Setenv("APP_VERSION", "v9.9.9")
			t.Setenv("PUBLIC_URL", "https://billing.example.com")
			t.Setenv("SECRET_KEY", aKey)

			cfg := Load(tt.build)
			if cfg.App.Env != tt.want || cfg.App.EnvBuiltIn != (tt.build.Env != "") || cfg.App.Version != tt.build.Version {
				t.Fatalf("runs in %q (built in %v) as version %q, want %q (%v) as %q", cfg.App.Env, cfg.App.EnvBuiltIn,
					cfg.App.Version, tt.want, tt.build.Env != "", tt.build.Version)
			}

			// Email and payments follow the mode the server runs in, and not
			// the one it was told to.
			mail, provider := MailLog, ProviderDev
			if tt.want == EnvProduction {
				mail, provider = MailSMTP, ProviderStripe
			}
			if cfg.App.MailSender != mail || cfg.App.BillingProvider != provider {
				t.Errorf("sends mail by %q and takes payments by %q, want %q and %q", cfg.App.MailSender,
					cfg.App.BillingProvider, mail, provider)
			}

			warnings, err := cfg.Validate()
			if err != nil {
				t.Fatalf("Validate() = %v", err)
			}
			var said string
			for _, w := range warnings {
				if strings.Contains(w, "APP_ENV") {
					said += w
				}
			}
			if said != tt.ignored {
				t.Errorf("said of APP_ENV %q, want %q", said, tt.ignored)
			}
		})
	}
}

// Whoever told a release to run as a development server is told, along with
// what production needs, why it asks for that.
func TestARefusalSaysWhatWasIgnored(t *testing.T) {
	clearEnv(t)
	t.Setenv("APP_ENV", EnvDevelopment)
	t.Setenv("PUBLIC_URL", "https://billing.example.com")
	_, err := Load(Build{Env: EnvProduction}).Validate()
	if err == nil || !strings.Contains(err.Error(), "SECRET_KEY") ||
		!strings.HasSuffix(err.Error(), "(APP_ENV=development is ignored: this BillCycle was built to run in production)") {
		t.Fatalf("Validate() = %v, want SECRET_KEY asked for, and APP_ENV said to be ignored", err)
	}
}

func TestValidateRejects(t *testing.T) {
	tests := []struct {
		name string
		env  map[string]string
		want string
	}{
		{"bad env", map[string]string{"APP_ENV": "staging"}, "APP_ENV"},
		{"bad log format", map[string]string{"LOG_FORMAT": "xml"}, "LOG_FORMAT"},
		{"bad addr", map[string]string{"ADDR": "nope"}, "ADDR"},
		{"a public address with no scheme", map[string]string{"PUBLIC_URL": "billing.example.com"}, "PUBLIC_URL"},
		{"a public address with a path", map[string]string{"PUBLIC_URL": "https://example.com/billing"}, "no path"},
		{"a public address that is not the web's", map[string]string{"PUBLIC_URL": "ftp://example.com"}, "PUBLIC_URL"},
		{"plain http in production", map[string]string{"APP_ENV": EnvProduction, "PUBLIC_URL": "http://billing.example.com"}, "https in production"},
		{"a listener of admin's with no address", map[string]string{"ADMIN_ADDR": "127.0.0.1:8081"}, "ADMIN_ADDR is set without ADMIN_PUBLIC_URL"},
		{"an address of admin's with no listener", map[string]string{"ADMIN_PUBLIC_URL": "https://admin.example.com"},
			"ADMIN_PUBLIC_URL is set without ADMIN_ADDR"},
		{"a listener of admin's that is not host:port", map[string]string{"ADMIN_ADDR": "8081", "ADMIN_PUBLIC_URL": "https://admin.example.com"},
			`ADMIN_ADDR "8081" is not host:port`},
		{"admin listening where the site does", map[string]string{"ADMIN_ADDR": "127.0.0.1:8080", "ADMIN_PUBLIC_URL": "https://admin.example.com"},
			"ADMIN_ADDR and ADDR are both"},
		{"an address of admin's with a path", map[string]string{"ADMIN_ADDR": "127.0.0.1:8081", "ADMIN_PUBLIC_URL": "https://example.com/admin"},
			`ADMIN_PUBLIC_URL "https://example.com/admin" must be just the scheme and the host`},
		{"admin over plain http in production", map[string]string{"APP_ENV": EnvProduction, "PUBLIC_URL": "https://billing.example.com",
			"ADMIN_ADDR": "127.0.0.1:8081", "ADMIN_PUBLIC_URL": "http://admin.example.com"}, "ADMIN_PUBLIC_URL \"http://admin.example.com\" must be https in production"},
		{"admin at the site's address", map[string]string{"PUBLIC_URL": "https://billing.example.com",
			"ADMIN_ADDR": "127.0.0.1:8081", "ADMIN_PUBLIC_URL": "https://Billing.example.com/"}, "ADMIN_PUBLIC_URL and PUBLIC_URL are both"},
		{"bad driver", map[string]string{"DB_DRIVER": "oracle"}, "DB_DRIVER"},
		{"postgres without user", map[string]string{"DB_DRIVER": "postgres"}, "DB_USER"},
		{"idle above open", map[string]string{"DB_MAX_OPEN_CONNS": "2", "DB_MAX_IDLE_CONNS": "3"}, "DB_MAX_IDLE_CONNS"},
		// The migration lock holds one connection and the migrations need another.
		{"one connection on postgres", map[string]string{
			"DB_DRIVER": "postgres", "DB_HOST": "db", "DB_NAME": "billcycle", "DB_USER": "billcycle",
			"DB_MAX_OPEN_CONNS": "1", "DB_MAX_IDLE_CONNS": "1",
		}, "at least 2"},
		{"one connection on mariadb", map[string]string{
			"DB_DRIVER": "mariadb", "DB_HOST": "db", "DB_NAME": "billcycle", "DB_USER": "billcycle",
			"DB_MAX_OPEN_CONNS": "1", "DB_MAX_IDLE_CONNS": "1",
		}, "at least 2"},
		// A value that does not parse stops the server rather than leaving the
		// default in place of what somebody meant.
		{"a number that is not one", map[string]string{"DB_MAX_OPEN_CONNS": "ten"}, `DB_MAX_OPEN_CONNS="ten"`},
		{"neither yes nor no", map[string]string{"HSTS_ENABLED": "of"}, `HSTS_ENABLED="of"`},
		{"a length of time with no unit", map[string]string{"SERVER_READ_TIMEOUT": "30"}, `SERVER_READ_TIMEOUT="30"`},
		{"a proxy that is not an address", map[string]string{"TRUSTED_PROXIES": "10.0.0.0/8,proxy.internal"}, `TRUSTED_PROXIES="proxy.internal"`},
		{"no time to shut down in", map[string]string{"SERVER_SHUTDOWN_TIMEOUT": "0s"}, "SERVER_SHUTDOWN_TIMEOUT"},
		{"no connections", map[string]string{"DB_MAX_OPEN_CONNS": "0"}, "DB_MAX_OPEN_CONNS"},
		{"fewer than no idle connections", map[string]string{"DB_MAX_IDLE_CONNS": "-1"}, "DB_MAX_IDLE_CONNS"},
		{"fewer than no retries", map[string]string{"DB_CONNECT_RETRIES": "-1"}, "DB_CONNECT_RETRIES"},
		// A relative path is resolved against the working directory, which for a
		// service is rarely where anyone expects.
		{"a relative SQLite path with directories", map[string]string{"DB_NAME": "var/lib/billcycle.db"}, "DB_NAME"},
		{"a secret key that is not base64", map[string]string{"SECRET_KEY": "not base64 at all!"}, "SECRET_KEY is not base64"},
		{"a secret key too short", map[string]string{"SECRET_KEY": shortKey}, "SECRET_KEY is not base64"},
		{"no secret key in production", map[string]string{
			"APP_ENV": EnvProduction, "PUBLIC_URL": "https://billing.example.com",
		}, "SECRET_KEY is required"},
		{"the development key in production", map[string]string{
			"APP_ENV": EnvProduction, "PUBLIC_URL": "https://billing.example.com",
			"SECRET_KEY": base64.StdEncoding.EncodeToString(DevelopmentSecretKey),
		}, "published development key"},
		{"mail written to the log in production", map[string]string{
			"APP_ENV": EnvProduction, "PUBLIC_URL": "https://billing.example.com", "SECRET_KEY": aKey, "MAIL_SENDER": "log",
		}, "MAIL_SENDER=log"},
		{"a way to send mail that is not one", map[string]string{"MAIL_SENDER": "sendmail"}, "MAIL_SENDER"},
		{"the payments stand-in in production", map[string]string{
			"APP_ENV": EnvProduction, "PUBLIC_URL": "https://billing.example.com", "SECRET_KEY": aKey, "BILLING_PROVIDER": "dev",
		}, "BILLING_PROVIDER=dev"},
		{"a payment provider that is not one", map[string]string{"BILLING_PROVIDER": "paypal"}, "BILLING_PROVIDER"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			clearEnv(t)
			for k, v := range tt.env {
				t.Setenv(k, v)
			}
			_, err := Load(Build{}).Validate()
			if err == nil || !strings.Contains(err.Error(), tt.want) {
				t.Fatalf("Validate() = %v, want an error naming %s", err, tt.want)
			}
		})
	}
}

// SQLite has no migration lock to hold a connection, so one is enough there.
func TestOneConnectionIsEnoughOnSQLite(t *testing.T) {
	clearEnv(t)
	t.Setenv("DB_DRIVER", "sqlite")
	t.Setenv("DB_MAX_OPEN_CONNS", "1")
	t.Setenv("DB_MAX_IDLE_CONNS", "1")
	if _, err := Load(Build{}).Validate(); err != nil {
		t.Fatalf("Validate() = %v, want one connection to be enough on SQLite", err)
	}
}

// Production on SQLite works and is a choice to make knowingly, and an open /metrics is
// a fair trade on a private network and a poor one on a public one, so both warn
// rather than refuse.
func TestValidateWarnings(t *testing.T) {
	clearEnv(t)
	t.Setenv("APP_ENV", EnvProduction)
	t.Setenv("PUBLIC_URL", "https://billing.example.com")
	t.Setenv("SECRET_KEY", aKey)

	warnings, err := Load(Build{}).Validate()
	if err != nil {
		t.Fatalf("Validate() = %v", err)
	}
	if got := strings.Join(warnings, "; "); len(warnings) != 2 || !strings.Contains(got, "METRICS_TOKEN") || !strings.Contains(got, "SQLite") {
		t.Fatalf("warnings = %q, want one about METRICS_TOKEN and one about SQLite", warnings)
	}

	t.Setenv("METRICS_TOKEN", "a-token")
	if warnings, _ := Load(Build{}).Validate(); len(warnings) != 1 {
		t.Fatalf("with a metrics token, warnings = %q, want only the one about SQLite", warnings)
	}

	t.Setenv("APP_ENV", EnvDevelopment)
	if warnings, _ := Load(Build{}).Validate(); len(warnings) != 0 {
		t.Fatalf("in development, warnings = %q, want none", warnings)
	}

	// A development server goes on with the published key, and says so.
	t.Setenv("SECRET_KEY", "")
	if warnings, _ := Load(Build{}).Validate(); len(warnings) != 1 || !strings.Contains(warnings[0], "SECRET_KEY is unset") {
		t.Fatalf("in development without a secret key, warnings = %q, want one about SECRET_KEY", warnings)
	}
}

// Keys for the tests: one long enough, and one too short.
var (
	aKey     = base64.StdEncoding.EncodeToString([]byte("0123456789abcdef0123456789abcdef"))
	shortKey = base64.StdEncoding.EncodeToString([]byte("0123456789abcdef"))
)

func TestSecretKey(t *testing.T) {
	clearEnv(t)
	cfg := Load(Build{})
	if cfg.App.SecretKey != nil || !bytes.Equal(cfg.App.SealingKey(), DevelopmentSecretKey) {
		t.Fatal("without SECRET_KEY, saved secrets are not sealed with the development key")
	}

	t.Setenv("SECRET_KEY", " "+aKey+" ")
	cfg = Load(Build{})
	if string(cfg.App.SecretKey) != "0123456789abcdef0123456789abcdef" || !bytes.Equal(cfg.App.SealingKey(), cfg.App.SecretKey) {
		t.Fatalf("SECRET_KEY read as %q", cfg.App.SecretKey)
	}

	// A wrong key is a secret too: the refusal names the variable, not what
	// it was set to.
	t.Setenv("SECRET_KEY", "c2VjcmV0LWJ1dC10b28tc2hvcnQ=")
	_, err := Load(Build{}).Validate()
	if err == nil || strings.Contains(err.Error(), "c2VjcmV0") {
		t.Fatalf("Validate() = %v, want SECRET_KEY refused without its value", err)
	}
}

func TestMailSender(t *testing.T) {
	tests := []struct {
		env, sender, want string
	}{
		{EnvDevelopment, "", MailLog},
		{EnvProduction, "", MailSMTP},
		{EnvDevelopment, "SMTP", MailSMTP},
		{EnvProduction, "smtp", MailSMTP},
	}
	for _, tt := range tests {
		t.Run(tt.env+" "+tt.sender, func(t *testing.T) {
			clearEnv(t)
			t.Setenv("APP_ENV", tt.env)
			t.Setenv("MAIL_SENDER", tt.sender)
			if got := Load(Build{}).App.MailSender; got != tt.want {
				t.Fatalf("MailSender = %q, want %q", got, tt.want)
			}
		})
	}
}

// Payments are taken by the stand-in for Stripe on a development server and by
// Stripe everywhere else, unless BILLING_PROVIDER says otherwise, in either
// case.
func TestBillingProvider(t *testing.T) {
	tests := []struct {
		env, provider, want string
	}{
		{EnvDevelopment, "", ProviderDev},
		{EnvProduction, "", ProviderStripe},
		{EnvDevelopment, " Stripe ", ProviderStripe},
		{EnvProduction, "stripe", ProviderStripe},
	}
	for _, tt := range tests {
		t.Run(tt.env+" "+tt.provider, func(t *testing.T) {
			clearEnv(t)
			t.Setenv("APP_ENV", tt.env)
			t.Setenv("BILLING_PROVIDER", tt.provider)
			if got := Load(Build{}).App.BillingProvider; got != tt.want {
				t.Fatalf("BillingProvider = %q, want %q", got, tt.want)
			}
		})
	}
}

// The public address is kept without the slash it may be written with,
// decides whether the cookies are Secure, and is named without its scheme as
// people type it.
func TestPublicURL(t *testing.T) {
	tests := []struct {
		value  string
		want   string
		secure bool
		site   string
	}{
		{"", "http://localhost:8080", false, "localhost:8080"},
		{"https://billing.example.com/", "https://billing.example.com", true, "billing.example.com"},
		{"http://192.0.2.10:8080", "http://192.0.2.10:8080", false, "192.0.2.10:8080"},
	}
	for _, tt := range tests {
		t.Run(tt.value, func(t *testing.T) {
			clearEnv(t)
			t.Setenv("PUBLIC_URL", tt.value)
			cfg := Load(Build{})
			if cfg.App.PublicURL != tt.want || cfg.App.SecureCookies() != tt.secure || cfg.App.PublicSite() != tt.site {
				t.Fatalf("PUBLIC_URL=%q gave %q (secure %v, site %q)", tt.value, cfg.App.PublicURL,
					cfg.App.SecureCookies(), cfg.App.PublicSite())
			}
			if _, err := cfg.Validate(); err != nil {
				t.Fatalf("refused: %v", err)
			}
		})
	}
}

// Admin is under /admin on the public address until it is given an address
// and a listener of its own, which its links and its cookies then follow.
func TestWhereAdminIs(t *testing.T) {
	tests := []struct {
		name   string
		env    map[string]string
		url    string
		apart  bool
		secure bool
	}{
		{"by default", nil, "http://localhost:8080/admin", false, false},
		{"beside the site", map[string]string{"PUBLIC_URL": "https://billing.example.com"}, "https://billing.example.com/admin", false, true},
		{"at an address of its own", map[string]string{"PUBLIC_URL": "https://billing.example.com",
			"ADMIN_ADDR": "127.0.0.1:8081", "ADMIN_PUBLIC_URL": "https://admin.example.com/"}, "https://admin.example.com", true, true},
		{"at one that is not https", map[string]string{"PUBLIC_URL": "https://billing.example.com",
			"ADMIN_ADDR": "10.0.4.2:8081", "ADMIN_PUBLIC_URL": "http://10.0.4.2:8081"}, "http://10.0.4.2:8081", true, false},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			clearEnv(t)
			for k, v := range tt.env {
				t.Setenv(k, v)
			}
			cfg := Load(Build{})
			if _, err := cfg.Validate(); err != nil {
				t.Fatalf("refused: %v", err)
			}
			a := cfg.App
			if a.AdminURL() != tt.url || a.AdminApart() != tt.apart || a.SecureAdminCookies() != tt.secure ||
				cfg.Server.AdminAddr != tt.env["ADMIN_ADDR"] {
				t.Fatalf("admin at %q (apart %v, secure %v), listening on %q", a.AdminURL(), a.AdminApart(),
					a.SecureAdminCookies(), cfg.Server.AdminAddr)
			}
		})
	}
}

func TestParseLogLevel(t *testing.T) {
	tests := map[string]slog.Level{
		"debug":   slog.LevelDebug,
		"DEBUG":   slog.LevelDebug,
		"info":    slog.LevelInfo,
		"warn":    slog.LevelWarn,
		"warning": slog.LevelWarn,
		"error":   slog.LevelError,
		" error ": slog.LevelError,
		// An unrecognised level is info rather than a refusal to start, unlike the
		// other values Load reads: a typo in how much to log is not worth an outage,
		// and info is what an unset LOG_LEVEL gives anyway.
		"verbose": slog.LevelInfo,
		"":        slog.LevelInfo,
	}

	for in, want := range tests {
		t.Run(in, func(t *testing.T) {
			clearEnv(t)
			t.Setenv("LOG_LEVEL", in)
			cfg := Load(Build{})
			if cfg.App.LogLevel != want {
				t.Errorf("LOG_LEVEL=%q gave %v, want %v", in, cfg.App.LogLevel, want)
			}
			if _, err := cfg.Validate(); err != nil {
				t.Errorf("LOG_LEVEL=%q was refused: %v", in, err)
			}
		})
	}
}
