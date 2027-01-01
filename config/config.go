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

// Package config turns the process environment into one validated Config value.
//
// The rule this package exists to enforce: configuration is read exactly once,
// in main, and passed down explicitly. Nothing else in this codebase calls
// os.Getenv at the point of use. That is what makes the settings a server is
// running under knowable from one place, testable without touching the
// environment, and impossible to change halfway through a request.
package config

import (
	"bytes"
	"cmp"
	"errors"
	"fmt"
	"log/slog"
	"net"
	"net/url"
	"slices"
	"strings"
	"time"

	"github.com/billcycle/billcycle/utils"
)

// Application environments.
const (
	EnvDevelopment = "development"
	EnvProduction  = "production"
)

// Build is what the program is, decided as it is built and stamped into it
// (main.Version and main.Env). Nothing in the environment changes either.
type Build struct {
	// Version is the release's, or "dev" for a program built from a working
	// tree.
	Version string

	// Env is EnvProduction in a release, which then runs in production
	// whatever APP_ENV says: a server that people pay through must not fall
	// back to the published key and the payments stand-in over one variable.
	// Empty, as in a program built from the source, APP_ENV decides.
	Env string
}

// Config is the whole of the server's configuration.
//
// Add a sub-struct per subsystem (SSO, a worker, an outbound integration)
// rather than growing the existing ones, and give each its own validate method
// that Validate calls.
type Config struct {
	App      AppConfig
	Server   ServerConfig
	Database DatabaseConfig

	// SettingPins are the settings admin changes (services/settings) that the
	// environment decides instead, by whole name, each with the variable that
	// does (SettingVariables).
	SettingPins map[string]string

	// unparsed are the variables set to what they cannot be read as, which Validate
	// refuses rather than let the default stand in for what somebody meant.
	unparsed []string

	// ignored says which variables are set to what this build does not let
	// them change, which Validate passes on.
	ignored []string
}

// AppConfig covers process-wide behaviour that is not specific to one subsystem.
type AppConfig struct {
	// Env is "development" or "production". It decides Gin's mode, whether
	// slog records source positions, and what Validate insists on.
	Env string

	// EnvBuiltIn reports whether the build decided Env (Build.Env), rather
	// than APP_ENV.
	EnvBuiltIn bool

	// Version is the build's (Build.Version), reported by --version, /health
	// and the startup log line.
	Version string

	// LogLevel is what LOG_LEVEL says, or info: the level the server logs at
	// until it has read Settings › Server's, which LOG_LEVEL decides when set.
	LogLevel  slog.Level
	LogFormat string // "text" or "json"

	// PublicURL is the address people reach this server at, with no trailing
	// slash. An https one makes the cookies Secure and __Host- prefixed, and
	// production requires one: staff and customers sign in with those cookies.
	PublicURL string

	// AdminPublicURL is the address staff reach admin at, with no trailing
	// slash, where admin has one of its own and a listener to itself
	// (ServerConfig.AdminAddr), so that it can be kept off the internet
	// while customers still reach the site. Empty, admin is beside the site,
	// at AdminPath.
	AdminPublicURL string

	// SecretKey is SECRET_KEY: base64 of at least 32 bytes, from which the
	// keys that seal saved secrets are made (services/secrets). Production
	// requires it; nil in development, SealingKey stands the published
	// DevelopmentSecretKey in for it, and Validate warns.
	SecretKey []byte

	// MailSender is how email leaves: MailSMTP, through the server Settings ›
	// Sending mail names, or MailLog, written to the log instead of sent, for
	// development. Production refuses MailLog.
	MailSender string

	// BillingProvider is who takes payments online: ProviderStripe, Stripe
	// once Settings › Payments has its keys, and PayPal beside it once
	// PayPal is connected there; or ProviderDev, the development stand-ins
	// for both, which move no money. Production refuses ProviderDev.
	BillingProvider string
}

// The ways email can leave, as MAIL_SENDER names them.
const (
	MailSMTP = "smtp"
	MailLog  = "log"
)

// The payment providers BILLING_PROVIDER can name.
const (
	ProviderStripe = "stripe"
	ProviderDev    = "dev"
)

// DevelopmentSecretKey seals saved secrets on a development server that was
// given no SECRET_KEY. It is published here, so it protects nothing, which is
// why Validate warns while it is in use and production refuses it.
var DevelopmentSecretKey = []byte("BillCycle development only: this key is published")

// SealingKey is the key saved secrets are sealed with: SecretKey, or on a
// development server without one, DevelopmentSecretKey.
func (a AppConfig) SealingKey() []byte {
	if len(a.SecretKey) == 0 {
		return DevelopmentSecretKey
	}
	return a.SecretKey
}

// IsProduction reports whether the server is running in its hardened mode.
func (a AppConfig) IsProduction() bool { return a.Env == EnvProduction }

// SecureCookies reports whether the public address is https, and so whether
// the cookies are Secure and __Host- prefixed. They follow the address rather
// than always being Secure because Safari refuses a Secure cookie over plain
// http even on localhost, which would leave nobody able to sign in to a
// development server.
func (a AppConfig) SecureCookies() bool { return strings.HasPrefix(a.PublicURL, "https://") }

// AdminPath is where admin's pages are when admin is served beside the site.
const AdminPath = "/admin"

// AdminApart reports whether admin has an address and a listener of its own,
// rather than a place beside the site.
func (a AppConfig) AdminApart() bool { return a.AdminPublicURL != "" }

// AdminURL is where admin's pages are, with no trailing slash: the address of
// admin's own, or AdminPath on the public address.
func (a AppConfig) AdminURL() string {
	if a.AdminApart() {
		return a.AdminPublicURL
	}
	return a.PublicURL + AdminPath
}

// SecureAdminCookies is SecureCookies for staff's cookies, which follow the
// address admin is reached at.
func (a AppConfig) SecureAdminCookies() bool { return strings.HasPrefix(a.AdminURL(), "https://") }

// PublicSite is the public address as people type it, without its scheme
// ("billing.example.com"), as an invoice names the portal to pay at. The
// address has no path (Validate), so it is the host, and its port if any.
func (a AppConfig) PublicSite() string {
	return strings.TrimPrefix(strings.TrimPrefix(a.PublicURL, "https://"), "http://")
}

// ServerConfig covers the HTTP listener.
type ServerConfig struct {
	Addr string

	// AdminAddr is where admin's own listener takes connections, set with
	// AppConfig.AdminPublicURL. Empty, admin is served on Addr, beside the
	// site.
	AdminAddr string

	ReadHeaderTimeout time.Duration
	ReadTimeout       time.Duration
	WriteTimeout      time.Duration
	IdleTimeout       time.Duration
	ShutdownTimeout   time.Duration

	// TrustedProxies is passed to Gin. Empty means trust nobody, which is the
	// safe default: with no trusted proxies Gin reports the peer address, and a
	// client cannot forge its own IP by sending X-Forwarded-For.
	TrustedProxies []string

	// HSTSEnabled is opt-in because the header is sticky. A browser that has
	// seen it will refuse plain HTTP to this host for max-age seconds, which
	// is unrecoverable from the server side if it was sent by mistake.
	HSTSEnabled bool

	// MetricsToken, when set, is required as a bearer token on /metrics.
	MetricsToken string
}

// environment is the mode the server runs in: the one it was built for, or
// APP_ENV's where the build leaves it open. An APP_ENV that says otherwise
// than the build is answered with a warning, so that whoever set it is not
// left to wonder why it changes nothing.
func environment(build Build) (env string, ignored []string) {
	env = strings.ToLower(utils.GetEnv("APP_ENV", cmp.Or(build.Env, EnvDevelopment)))
	if build.Env == "" || env == build.Env {
		return env, nil
	}
	return build.Env, []string{fmt.Sprintf("APP_ENV=%s is ignored: this BillCycle was built to run in %s", env, build.Env)}
}

// Load reads the environment into a Config, for a program that is what build
// says. It does not validate; call Validate on the result.
func Load(build Build) Config {
	var r reader
	env, ignored := environment(build)
	// Mail is written to the log on a development server unless it is told
	// to send it, and sent everywhere else; payments are taken by the
	// stand-in for Stripe on a development server unless it is told to use
	// Stripe, and by Stripe everywhere else.
	mailSender, billingProvider := MailSMTP, ProviderStripe
	if env == EnvDevelopment {
		mailSender, billingProvider = MailLog, ProviderDev
	}
	c := Config{
		App: AppConfig{
			Env:             env,
			EnvBuiltIn:      build.Env != "",
			Version:         build.Version,
			LogLevel:        parseLogLevel(utils.GetEnv("LOG_LEVEL", "info")),
			LogFormat:       strings.ToLower(utils.GetEnv("LOG_FORMAT", "text")),
			PublicURL:       strings.TrimRight(utils.GetEnv("PUBLIC_URL", "http://localhost:8080"), "/"),
			AdminPublicURL:  strings.TrimRight(utils.GetEnv("ADMIN_PUBLIC_URL", ""), "/"),
			SecretKey:       r.secretKey("SECRET_KEY"),
			MailSender:      strings.ToLower(strings.TrimSpace(utils.GetEnv("MAIL_SENDER", mailSender))),
			BillingProvider: strings.ToLower(strings.TrimSpace(utils.GetEnv("BILLING_PROVIDER", billingProvider))),
		},
		Server: ServerConfig{
			// Loopback by default, so an unconfigured instance is not reachable
			// from the network until somebody decides it should be.
			Addr:      utils.GetEnv("ADDR", "127.0.0.1:8080"),
			AdminAddr: utils.GetEnv("ADMIN_ADDR", ""),

			// ReadHeaderTimeout bounds a connection that has opened and sent
			// nothing, which is what a slowloris is, and it is cheap to hold
			// thousands of them.
			ReadHeaderTimeout: r.duration("SERVER_READ_HEADER_TIMEOUT", 10*time.Second),
			ReadTimeout:       r.duration("SERVER_READ_TIMEOUT", 30*time.Second),
			WriteTimeout:      r.duration("SERVER_WRITE_TIMEOUT", 60*time.Second),
			IdleTimeout:       r.duration("SERVER_IDLE_TIMEOUT", 120*time.Second),
			ShutdownTimeout:   r.duration("SERVER_SHUTDOWN_TIMEOUT", 20*time.Second),

			TrustedProxies: r.proxies("TRUSTED_PROXIES"),
			HSTSEnabled:    r.bool("HSTS_ENABLED", false),
			MetricsToken:   utils.GetEnv("METRICS_TOKEN", ""),
		},
		Database:    loadDatabase(&r),
		SettingPins: loadSettingPins(),
	}
	c.unparsed, c.ignored = r.unparsed, ignored
	return c
}

// Validate reports the first fatal problem with the configuration, and returns
// any non-fatal concerns as warnings for the caller to log.
//
// Warnings are returned rather than logged because Validate runs before the
// logger exists — the log level and format it configures are themselves part of
// what is being validated. main replays them once there is somewhere to write.
//
// A problem that is one only in production comes with the word that APP_ENV
// was ignored, where it was: to whoever set it, this is no production server.
func (c Config) Validate() (warnings []string, err error) {
	warnings, err = c.validate()
	if err != nil {
		if len(c.ignored) > 0 {
			err = fmt.Errorf("%w (%s)", err, strings.Join(c.ignored, "; "))
		}
		return nil, err
	}
	return append(slices.Clone(c.ignored), warnings...), nil
}

// validate is Validate, but for what the build ignored.
func (c Config) validate() (warnings []string, err error) {
	if len(c.unparsed) > 0 {
		return nil, errors.New(strings.Join(c.unparsed, "; "))
	}

	switch c.App.Env {
	case EnvDevelopment, EnvProduction:
	default:
		return nil, fmt.Errorf("APP_ENV must be %q or %q, got %q", EnvDevelopment, EnvProduction, c.App.Env)
	}

	switch c.App.LogFormat {
	case "text", "json":
	default:
		return nil, fmt.Errorf("LOG_FORMAT must be \"text\" or \"json\", got %q", c.App.LogFormat)
	}

	if _, _, err := net.SplitHostPort(c.Server.Addr); err != nil {
		return nil, fmt.Errorf("ADDR %q is not host:port: %w", c.Server.Addr, err)
	}

	if err := validatePublicURL("PUBLIC_URL", c.App.PublicURL, c.App.IsProduction()); err != nil {
		return nil, err
	}
	if err := c.validateAdmin(); err != nil {
		return nil, err
	}

	if err := c.App.validateSecrets(); err != nil {
		return nil, err
	}
	if len(c.App.SecretKey) == 0 {
		warnings = append(warnings, "SECRET_KEY is unset: saved secrets are sealed with the published development key, "+
			"which protects nothing. Set one (openssl rand -base64 32) before saving a real password")
	}

	if c.Server.ShutdownTimeout <= 0 {
		return nil, errors.New("SERVER_SHUTDOWN_TIMEOUT must be greater than zero")
	}

	if err := c.Database.validate(); err != nil {
		return nil, err
	}

	// A metrics endpoint reachable without a token exposes the shape of the
	// installation to anyone who can reach the port. That is a reasonable
	// trade on a private interface and a poor one in production, so it warns
	// rather than fails.
	if c.App.IsProduction() && c.Server.MetricsToken == "" {
		warnings = append(warnings, "METRICS_TOKEN is unset: /metrics is readable by anyone who can reach the server")
	}

	if c.Database.Driver == DriverSQLite && c.App.IsProduction() {
		warnings = append(warnings, "running on SQLite in production: fine for a single instance, but it cannot be shared between replicas")
	}

	return warnings, nil
}

// validateAdmin holds admin's own listener and address to each other, and
// apart from the site's: a listener with no address would send staff to a
// page the site does not have, and an address with no listener leads nowhere.
func (c Config) validateAdmin() error {
	listen, public := c.Server.AdminAddr, c.App.AdminPublicURL
	switch {
	case listen == "" && public == "":
		return nil
	case public == "":
		return errors.New("ADMIN_ADDR is set without ADMIN_PUBLIC_URL: set the address staff reach admin at too, " +
			"such as https://admin.example.com, or neither")
	case listen == "":
		return errors.New("ADMIN_PUBLIC_URL is set without ADMIN_ADDR: set the host:port admin listens on too, " +
			"such as 127.0.0.1:8081, or neither")
	}
	if _, _, err := net.SplitHostPort(listen); err != nil {
		return fmt.Errorf("ADMIN_ADDR %q is not host:port: %w", listen, err)
	}
	if listen == c.Server.Addr {
		return fmt.Errorf("ADMIN_ADDR and ADDR are both %q: admin's listener needs one of its own", listen)
	}
	if err := validatePublicURL("ADMIN_PUBLIC_URL", public, c.App.IsProduction()); err != nil {
		return err
	}
	if strings.EqualFold(public, c.App.PublicURL) {
		return fmt.Errorf("ADMIN_PUBLIC_URL and PUBLIC_URL are both %q: admin needs an address of its own", public)
	}
	return nil
}

// validateSecrets holds production to a secret key of its own, to sending its
// mail and to taking real payments: one sealed with a published key protects
// nothing, mail written to the log never reaches a customer, and a payment
// the stand-in takes moves no money.
func (a AppConfig) validateSecrets() error {
	switch a.MailSender {
	case MailSMTP, MailLog:
	default:
		return fmt.Errorf("MAIL_SENDER must be %q or %q, got %q", MailSMTP, MailLog, a.MailSender)
	}
	switch a.BillingProvider {
	case ProviderStripe, ProviderDev:
	default:
		return fmt.Errorf("BILLING_PROVIDER must be %q or %q, got %q", ProviderStripe, ProviderDev, a.BillingProvider)
	}
	if !a.IsProduction() {
		return nil
	}
	if a.MailSender == MailLog {
		return errors.New("MAIL_SENDER=log is for development: in production email must be sent, so leave it empty or smtp")
	}
	if a.BillingProvider == ProviderDev {
		return errors.New("BILLING_PROVIDER=dev is for development: it moves no money, so in production leave it empty or stripe")
	}
	if len(a.SecretKey) == 0 {
		return errors.New("SECRET_KEY is required in production: base64 of at least 32 bytes, such as openssl rand -base64 32 makes")
	}
	if bytes.Equal(a.SecretKey, DevelopmentSecretKey) {
		return errors.New("SECRET_KEY is the published development key, which protects nothing: make one of your own with openssl rand -base64 32")
	}
	return nil
}

// validatePublicURL requires an absolute http or https address with no path,
// and https in production, where a cookie sent in the clear is a session
// anyone on the way can take. name is the variable's, for the message.
func validatePublicURL(name, raw string, production bool) error {
	u, err := url.Parse(raw)
	if err != nil || (u.Scheme != "http" && u.Scheme != "https") || u.Host == "" {
		return fmt.Errorf("%s %q must be an absolute http or https address, such as https://billing.example.com", name, raw)
	}
	if u.Path != "" || u.RawQuery != "" || u.Fragment != "" || u.User != nil {
		return fmt.Errorf("%s %q must be just the scheme and the host, with no path", name, raw)
	}
	if production && u.Scheme != "https" {
		return fmt.Errorf("%s %q must be https in production", name, raw)
	}
	return nil
}

func parseLogLevel(v string) slog.Level {
	switch strings.ToLower(strings.TrimSpace(v)) {
	case "debug":
		return slog.LevelDebug
	case "warn", "warning":
		return slog.LevelWarn
	case "error":
		return slog.LevelError
	default:
		return slog.LevelInfo
	}
}
