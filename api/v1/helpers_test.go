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
	"bytes"
	"context"
	"encoding/json"
	"net"
	"net/http"
	"net/http/httptest"
	"net/netip"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/gin-gonic/gin"
	"gorm.io/gorm"

	v1 "github.com/billcycle/billcycle/api/v1"
	"github.com/billcycle/billcycle/config"
	"github.com/billcycle/billcycle/middlewares"
	"github.com/billcycle/billcycle/migrations"
	"github.com/billcycle/billcycle/models"
	"github.com/billcycle/billcycle/services/activity"
	"github.com/billcycle/billcycle/services/brand"
	"github.com/billcycle/billcycle/services/counters"
	"github.com/billcycle/billcycle/services/creditnotes"
	"github.com/billcycle/billcycle/services/customers"
	"github.com/billcycle/billcycle/services/customfields"
	"github.com/billcycle/billcycle/services/documents"
	"github.com/billcycle/billcycle/services/exports"
	"github.com/billcycle/billcycle/services/files"
	"github.com/billcycle/billcycle/services/home"
	"github.com/billcycle/billcycle/services/imports"
	"github.com/billcycle/billcycle/services/invoices"
	"github.com/billcycle/billcycle/services/jobs"
	"github.com/billcycle/billcycle/services/links"
	"github.com/billcycle/billcycle/services/mail"
	"github.com/billcycle/billcycle/services/maildomain"
	"github.com/billcycle/billcycle/services/maildomain/devdns"
	"github.com/billcycle/billcycle/services/password"
	"github.com/billcycle/billcycle/services/payments"
	"github.com/billcycle/billcycle/services/payments/connect"
	"github.com/billcycle/billcycle/services/payments/devpay"
	"github.com/billcycle/billcycle/services/payments/devpaypal"
	"github.com/billcycle/billcycle/services/payments/paypal"
	"github.com/billcycle/billcycle/services/payments/provider"
	"github.com/billcycle/billcycle/services/portal"
	"github.com/billcycle/billcycle/services/products"
	"github.com/billcycle/billcycle/services/projects"
	"github.com/billcycle/billcycle/services/quotes"
	"github.com/billcycle/billcycle/services/reports"
	"github.com/billcycle/billcycle/services/search"
	"github.com/billcycle/billcycle/services/secrets"
	"github.com/billcycle/billcycle/services/settings"
	"github.com/billcycle/billcycle/services/staff"
	"github.com/billcycle/billcycle/services/status"
	"github.com/billcycle/billcycle/services/subscriptions"
	"github.com/billcycle/billcycle/services/taxes"
	"github.com/billcycle/billcycle/services/timekeeping"
	"github.com/billcycle/billcycle/testsupport"
)

func init() { gin.SetMode(gin.TestMode) }

// The people in these tests, and their passwords.
const (
	samPassword = "harbor-lantern-26-fig"
	leePassword = "quiet-ledger-maple-77"
	patPassword = "copper-meadow-81-kite"
	kimPassword = "violet-canyon-35-reef"
)

// The browsers they use.
const (
	computerUA = "Mozilla/5.0 (Macintosh; Intel Mac OS X 15_2) AppleWebKit/605.1.15 Safari/605.1.15"
	phoneUA    = "Mozilla/5.0 (iPhone; CPU iPhone OS 18_2 like Mac OS X) Mobile/15E148 Safari/604.1"
)

// api is the version's routes over a database of the test's own, with the
// request ID middleware in front of them, as the server has it.
type api struct {
	t        *testing.T
	r        *gin.Engine
	db       *gorm.DB
	settings *settings.Service
	// keys open what the outbox sealed, such as a reset link.
	keys *secrets.Secrets
	// runs record how the workers fared, which no worker does here.
	runs *jobs.Runs
	// staff is the staff service, for a test to move the setup window.
	staff *staff.Service
	// portal is the portal's service, for a test to start a view as admin at
	// an address of its own does.
	portal *portal.Service
	// online is who takes payments online: no one until a test sets a
	// provider into it.
	online *provider.Switch
	// bank is the development stand-in on a development server, nil on any
	// other.
	bank *devpay.Provider
	// paypal is who takes payments from PayPal accounts, and pal the
	// development stand-in for PayPal on a development server, nil on any
	// other.
	paypal *provider.Switch
	pal    *devpaypal.Provider
	// files keeps the files staff upload.
	files *files.Service
	// imports brings records in from import files, whose runs no one
	// makes until a test starts the runner (runImports).
	imports *imports.Service
	// exports takes them back out, whose files no one makes until a test
	// starts the maker (runExports).
	exports *exports.Service
	// dns is DNS as the domain check asks it on a server that sends its
	// email; on a development server, the stand-in answers in its place.
	dns *testDNS
}

// testDNS is DNS as a test has it, so that the domain check reaches no
// network: the TXT records and addresses of each name, which a test sets.
// A name with nothing of the kind asked for is not found, as DNS says of one,
// and a name that is down is not answered for.
type testDNS struct {
	mu    sync.Mutex
	txt   map[string][]string
	addrs map[string][]string
	down  map[string]bool
	// held is a name whose TXT records are not answered until release is
	// closed; reached is told each time it is asked for.
	held    string
	reached func()
	release chan struct{}
}

func newTestDNS() *testDNS {
	return &testDNS{txt: map[string][]string{}, addrs: map[string][]string{}, down: map[string]bool{}}
}

// set has name hold the TXT records given, or none.
func (d *testDNS) set(name string, records ...string) {
	d.mu.Lock()
	defer d.mu.Unlock()
	d.txt[name] = records
}

// at has the name host at the addresses given.
func (d *testDNS) at(host string, addrs ...string) {
	d.mu.Lock()
	defer d.mu.Unlock()
	d.addrs[host] = addrs
}

// fail has DNS stop answering for name.
func (d *testDNS) fail(name string) {
	d.mu.Lock()
	defer d.mu.Unlock()
	d.down[name] = true
}

// hold has the TXT records of name wait, telling reached each time they are
// asked for, until the release returned is called.
func (d *testDNS) hold(name string, reached func()) (release func()) {
	d.mu.Lock()
	defer d.mu.Unlock()
	d.held, d.reached, d.release = name, reached, make(chan struct{})
	ch := d.release
	return sync.OnceFunc(func() {
		d.mu.Lock()
		d.held = ""
		d.mu.Unlock()
		close(ch)
	})
}

// answer is what DNS says of name: an error when it is down, and otherwise
// the records the test gave it, or that it has none.
func (d *testDNS) answer(name string, records map[string][]string) ([]string, error) {
	d.mu.Lock()
	defer d.mu.Unlock()
	name = strings.TrimSuffix(name, ".")
	if d.down[name] {
		return nil, &net.DNSError{Err: "i/o timeout", Name: name, Server: "192.0.2.53:53", IsTimeout: true}
	}
	if got := records[name]; len(got) > 0 {
		return got, nil
	}
	return nil, &net.DNSError{Err: "no such host", Name: name, Server: "192.0.2.53:53", IsNotFound: true}
}

func (d *testDNS) LookupTXT(ctx context.Context, name string) ([]string, error) {
	d.mu.Lock()
	held, reached, release := d.held != "" && d.held == strings.TrimSuffix(name, "."), d.reached, d.release
	d.mu.Unlock()
	if held {
		reached()
		select {
		case <-release:
		case <-ctx.Done():
		}
	}
	return d.answer(name, d.txt)
}

func (d *testDNS) LookupMX(_ context.Context, name string) ([]*net.MX, error) {
	_, err := d.answer(name, nil)
	return nil, err
}

func (d *testDNS) LookupNetIP(_ context.Context, network, host string) ([]netip.Addr, error) {
	found, err := d.answer(host, d.addrs)
	var out []netip.Addr
	for _, s := range found {
		if a := netip.MustParseAddr(s); network == "ip" || a.Is4() == (network == "ip4") {
			out = append(out, a)
		}
	}
	if err == nil && len(out) == 0 {
		_, err = d.answer(host, nil)
	}
	return out, err
}

func newAPI(t *testing.T, publicURL string) *api {
	t.Helper()
	return newAPIFor(t, config.Config{App: config.AppConfig{PublicURL: publicURL, MailSender: config.MailSMTP}})
}

// newAPIFor is newAPI with the server's settings as cfg has them.
func newAPIFor(t *testing.T, cfg config.Config) *api {
	t.Helper()
	return newAPIWith(t, cfg, connect.Options{})
}

// newAPIWith is newAPIFor with the payment providers where providers says,
// for a test that tries keys with a Stripe or a PayPal of its own.
func newAPIWith(t *testing.T, cfg config.Config, providers connect.Options) *api {
	t.Helper()
	gdb := testsupport.OpenDB(t)
	if err := migrations.Run(gdb); err != nil {
		t.Fatal(err)
	}
	log := testsupport.Logger()
	keys, err := secrets.New(config.DevelopmentSecretKey)
	if err != nil {
		t.Fatal(err)
	}
	kept := files.New(gdb, files.Options{}, log)
	store := settings.New(gdb, keys, settings.Options{Defaults: settings.FromConfig(cfg), Files: kept}, log)
	if err := store.Load(t.Context()); err != nil {
		t.Fatal(err)
	}
	// How the business looks, and the logo each document heads with.
	looks := brand.New(kept, brand.Options{Chosen: func() brand.Chosen { return store.Current().Branding.Chosen() }},
		log)
	// Mail as main builds it, with the worker configured and never run: the
	// tests read the outbox rather than wait on it.
	renderer, err := mail.NewRenderer(cfg.App.PublicURL, store.Current, looks)
	if err != nil {
		t.Fatal(err)
	}
	outbox := mail.NewOutbox(keys, renderer, nil)
	// Nobody's answer is waited for here, as both would have it (utils.Evenly).
	noWait := func(context.Context, time.Duration) error { return nil }
	svc := staff.New(gdb, staff.Options{
		Settings: store, Mailer: outbox, ResetURL: cfg.App.PublicURL + "/admin/reset", Wait: noWait,
	}, log)
	worker := mail.NewWorker(gdb, keys, renderer, mail.WorkerOptions{}, log)
	configure := func(v settings.Values) {
		worker.Configure(mail.DeliveryFor(cfg.App.MailSender, cfg.App.PublicURL, v, log))
	}
	configure(store.Current())
	store.OnChange(settings.SectionMail, configure)
	store.OnChange(settings.SectionGeneral, configure)
	mailer := mail.NewService(gdb, renderer, worker,
		mail.ServiceOptions{Sender: cfg.App.MailSender, PublicURL: cfg.App.PublicURL}, log)
	templates := mail.NewTemplates(gdb, renderer, worker, mail.TemplatesOptions{}, log)
	if err := templates.Load(t.Context()); err != nil {
		t.Fatal(err)
	}
	runs := jobs.New(gdb, jobs.Options{}, log)
	// The domain check as main builds it, its worker never run: each answer
	// is a check made as it is asked for. A development server asks the
	// stand-in, and any other the test's own DNS.
	zone := newTestDNS()
	var resolver maildomain.Resolver = zone
	if cfg.App.MailSender == config.MailLog {
		resolver = devdns.New()
	}
	domain := maildomain.New(resolver, store, maildomain.Options{
		Runs: runs, StandIn: cfg.App.MailSender == config.MailLog,
	}, log)
	store.OnChange(settings.SectionMail, domain.Changed)
	store.OnChange(settings.SectionGeneral, domain.Changed)

	taxEngine := taxes.New(gdb, store, taxes.Options{}, log)
	counts := counters.New(gdb, store, counters.Options{}, log)
	// The portal as main builds it, with its links opening the site's
	// sign-in page, and inviting the contacts of the customers added.
	customerSignIn := portal.New(gdb, portal.Options{
		Mailer: outbox, LinkURL: cfg.App.PublicURL + "/sign-in/link", Settings: store, Wait: noWait,
	}, log)
	people := customers.New(gdb, store, customers.Options{Inviter: customerSignIn, Files: kept}, log)

	linked := links.New(gdb, keys, cfg.App.PublicURL, nil, store)

	// Who takes payments online, as main sets it up: on a development server
	// the stand-in, which answers for the customer's bank too, and on any
	// other a server with Stripe's keys not saved.
	online := provider.NewSwitch(config.ProviderStripe, nil)
	payPal := provider.NewSwitch(paypal.Name, nil)
	var (
		bank *devpay.Provider
		pal  *devpaypal.Provider
	)
	if cfg.App.BillingProvider == config.ProviderDev {
		bank = devpay.New(devpay.Options{}, log)
		online = provider.NewSwitch(config.ProviderDev, bank)
		pal = devpaypal.New(devpaypal.Options{PublicURL: cfg.App.PublicURL}, log)
		payPal = provider.NewSwitch(devpaypal.Name, pal)
	}
	pays := payments.New(gdb, store, counts,
		payments.Receipts{Documents: drawer(t), Logos: looks, Links: linked, Outbox: outbox},
		payments.Options{
			Cards: online, PayPal: payPal, PayPage: cfg.App.PublicURL + "/pay",
			MethodsPage: cfg.App.PublicURL + "/payment-methods", SubscriptionsPage: cfg.App.PublicURL + "/subscriptions",
			Site: cfg.App.PublicSite(),
		}, log)
	customerSignIn.AutopayWith(pays)
	// How the server stands, with a row of Health for each payment provider
	// above, and one for the directory while it is on.
	report := status.New(gdb, runs, mailer, status.Options{
		Config: cfg, Providers: pays, Directory: svc, Autopay: pays, StartedAt: time.Now(),
		Off:    func(worker string) bool { return worker == jobs.Bounces && !store.Current().Mail.Bounces },
		RunsAt: func(worker string) string { return store.Current().Server.DailyTime(worker) },
	})

	// The invoices, which keep how the payments said they could be paid
	// online when each was sent, and take the customer's account credit,
	// which the payments hold, as each is sent.
	bills := invoices.New(gdb, store, taxEngine, invoices.Sending{
		Counters: counts, Links: linked, Documents: drawer(t), Logos: looks, Outbox: outbox, Words: renderer,
		Customers: people,
	}, invoices.Options{Paying: pays, Credit: pays}, log)

	recurs := subscriptions.New(gdb, store, bills, subscriptions.Options{Mailer: outbox, Autopay: pays}, log)
	// Archiving a customer ends their subscriptions, as main has it.
	people.ArchiveWith(recurs)
	// Autopay knows the runs to come, as main has it, which Coming up lists
	// its tries at.
	pays.ChargeWith(payments.Charging{Coming: recurs, AdminPage: cfg.App.PublicURL + "/admin"})
	notes := creditnotes.New(gdb, store, creditnotes.Needs{
		Taxes: taxEngine, Counters: counts, Credit: pays, Documents: drawer(t), Logos: looks, Outbox: outbox,
	}, creditnotes.Options{}, log)
	quoted := quotes.New(gdb, store, quotes.Needs{
		Lines: bills, Counters: counts, Documents: drawer(t), Logos: looks, Links: linked, Outbox: outbox,
		Words: renderer, Subscriptions: recurs, Invoices: bills, Files: kept,
	}, quotes.Options{}, log)
	// The morning's pass reminds of quotes in their last week too, as main
	// has it.
	bills.DailyWith(quoted)

	work := projects.New(gdb, store, projects.Options{Invoices: bills}, log)
	logged := timekeeping.New(gdb, store, outbox, timekeeping.Options{AdminPage: cfg.App.PublicURL + "/admin"}, log)
	// The imports as main builds them, with Activity telling the undo
	// which entries are about the business's records.
	brought := imports.New(gdb, store, imports.Uses{
		Invoices: bills, Counters: counts, Links: linked, Inviter: customerSignIn, AboutRecords: activity.AboutRecords,
	}, imports.Options{}, log)
	// The exports as main builds them, drawing each document's PDF as its
	// email attaches it.
	taken := exports.New(gdb, store, exports.Sources{
		Documents: mail.Drawers{
			models.LinkInvoice: bills, models.LinkReceipt: pays, models.DocumentCreditNote: notes,
			models.LinkQuote: quoted,
		},
		Words: drawer(t), Customers: people, Autopay: pays, Subscriptions: recurs,
	}, exports.Options{}, log)
	// Keys saved are put in force, as main has them, and the worker beside
	// them is never run: Check connection does what it would.
	connected := connect.New(online, payPal, cfg.App.PublicURL, providers, log)
	store.OnChange(settings.SectionStripe, connected.Apply)
	store.OnChange(settings.SectionPayPal, connected.ApplyPayPal)
	r := gin.New()
	r.Use(middlewares.RequestID(log))
	v1.RegisterRoutes(r.Group("/api/v1"), v1.Deps{
		Config: cfg, Log: log, DB: gdb, Staff: svc, Settings: store, Mail: mailer, MailDomain: domain, Status: report,
		Home: home.New(store, mailer, svc, bills, pays, online, payPal, recurs, people), Customers: people, Files: kept,
		EmailTemplates: templates, Brand: looks,
		CustomFields: customfields.New(gdb, customfields.Options{Templates: templates}, log),
		Activity:     activity.New(gdb), Taxes: taxEngine,
		Products:      products.New(gdb, store, products.Options{}, log),
		Counters:      counts,
		Invoices:      bills,
		Payments:      pays,
		Portal:        customerSignIn,
		Search:        search.New(people, bills, pays, recurs, quoted),
		Connect:       connected,
		DevPay:        bank,
		DevPayPal:     pal,
		Subscriptions: recurs,
		CreditNotes:   notes,
		Quotes:        quoted,
		Reports:       reports.New(gdb, store, bills, pays, taxEngine, work, logged, online, payPal, reports.Options{}),
		Projects:      work,
		Time:          logged,
		Imports:       brought,
		Exports:       taken,
	})
	return &api{
		t: t, r: r, db: gdb, settings: store, keys: keys, runs: runs, staff: svc, portal: customerSignIn, online: online, bank: bank,
		paypal: payPal, pal: pal, files: kept, imports: brought, exports: taken, dns: zone,
	}
}

// drawer is the documents service, which reads the typefaces built into the
// binary once for every test that draws a PDF.
func drawer(t *testing.T) *documents.Service {
	t.Helper()
	docs, err := documents.New()
	if err != nil {
		t.Fatal(err)
	}
	return docs
}

// member adds somebody with a password of their own.
func (a *api) member(username, name, role, plain string) *models.Staff {
	a.t.Helper()
	hash, err := password.Hash(plain)
	if err != nil {
		a.t.Fatal(err)
	}
	now := time.Now()
	m := &models.Staff{
		Username: username, Name: name, Email: username + "@harborpine.example", Role: role,
		PasswordHash: hash, PasswordChangedAt: &now, CreatedAt: now, UpdatedAt: now,
	}
	if err := a.db.Create(m).Error; err != nil {
		a.t.Fatal(err)
	}
	return m
}

// request is one call to the API.
type request struct {
	method, path string
	body         any
	// raw is a body sent as it is, in place of body as JSON: a payment
	// event, whose signature is of its bytes.
	raw    []byte
	cookie *http.Cookie
	// more are the other cookies the browser holds, such as a view of the
	// portal beside a session of its own.
	more   []*http.Cookie
	header map[string]string
}

func (a *api) do(req request) *httptest.ResponseRecorder {
	a.t.Helper()
	return a.doWith(a.t.Context(), req)
}

// doWith is do as a browser whose request ends with ctx: one that hangs up.
func (a *api) doWith(ctx context.Context, req request) *httptest.ResponseRecorder {
	a.t.Helper()
	var body bytes.Buffer
	switch {
	case req.raw != nil:
		body.Write(req.raw)
	case req.body != nil:
		if err := json.NewEncoder(&body).Encode(req.body); err != nil {
			a.t.Fatal(err)
		}
	}
	r := httptest.NewRequestWithContext(ctx, req.method, req.path, &body)
	r.Header.Set("Content-Type", "application/json")
	r.Header.Set("User-Agent", computerUA)
	for k, v := range req.header {
		r.Header.Set(k, v)
	}
	if req.cookie != nil {
		r.AddCookie(req.cookie)
	}
	for _, c := range req.more {
		r.AddCookie(c)
	}
	rec := httptest.NewRecorder()
	a.r.ServeHTTP(rec, r)
	return rec
}

// signIn signs in from a browser, and returns the session's cookie.
func (a *api) signIn(username, plain, userAgent string) *http.Cookie {
	a.t.Helper()
	rec := a.do(request{
		method: http.MethodPost, path: "/api/v1/admin/sessions",
		body: map[string]string{"username": username, "password": plain}, header: map[string]string{"User-Agent": userAgent},
	})
	if rec.Code != http.StatusCreated {
		a.t.Fatalf("sign in as %s: %d %s", username, rec.Code, rec.Body)
	}
	return sessionCookie(a.t, rec)
}

// sessionCookie is the session cookie a response set.
func sessionCookie(t *testing.T, rec *httptest.ResponseRecorder) *http.Cookie {
	t.Helper()
	for _, c := range rec.Result().Cookies() {
		if strings.HasSuffix(c.Name, "billcycle_admin") {
			return c
		}
	}
	t.Fatalf("no session cookie in %v", rec.Header()["Set-Cookie"])
	return nil
}

// decode reads a JSON body.
func decode[T any](t *testing.T, rec *httptest.ResponseRecorder) T {
	t.Helper()
	var v T
	if err := json.Unmarshal(rec.Body.Bytes(), &v); err != nil {
		t.Fatalf("decode %s: %v", rec.Body, err)
	}
	return v
}

// errorBody is the body of a refusal.
type errorBody struct {
	Error   string         `json:"error"`
	Code    string         `json:"code"`
	Details map[string]any `json:"details"`
}

// expect fails unless rec has the status and, when code is given, the error
// code.
func expect(t *testing.T, rec *httptest.ResponseRecorder, status int, code string) {
	t.Helper()
	if rec.Code != status {
		t.Fatalf("status %d, want %d: %s", rec.Code, status, rec.Body)
	}
	if code != "" {
		if got := decode[errorBody](t, rec).Code; got != code {
			t.Fatalf("code %q, want %q: %s", got, code, rec.Body)
		}
	}
}

// trail fails the write of a change's entry on the Activity page. Every
// change writes it last, in the transaction that makes the change, so this
// fails a change after the rest of it was done: what is left afterwards
// shows whether it was undone.
var trail = testsupport.Fault{Op: testsupport.Create, Table: "activity"}

// failed fails unless rec answers a request the database failed: a 500 that
// says internal_error and nothing of why, which is for the log alone.
func failed(t *testing.T, rec *httptest.ResponseRecorder) {
	t.Helper()
	expect(t, rec, http.StatusInternalServerError, "internal_error")
	if strings.Contains(rec.Body.String(), testsupport.ErrInjected.Error()) {
		t.Fatalf("the cause was sent: %s", rec.Body)
	}
}

// rows is how many rows of model there are, or of those query matches when
// one is given with its arguments.
func (a *api) rows(model any, query ...any) int64 {
	a.t.Helper()
	q := a.db.Model(model)
	if len(query) > 0 {
		q = q.Where(query[0], query[1:]...)
	}
	var n int64
	if err := q.Count(&n).Error; err != nil {
		a.t.Fatal(err)
	}
	return n
}
