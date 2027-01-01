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

// Command billcycle is billing from quote to paid: invoices, payments, subscriptions and a portal for your customers.
//
// This file is the composition root. Every dependency the server has is
// constructed here, in order, and passed explicitly to whatever needs it —
// there are no package-level service globals anywhere in this codebase. The
// cost is a long main; the benefit is that the answer to "what does this server
// consist of, and in what order does it come up?" is one file, and every piece
// of it can be built differently in a test.
package main

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"log/slog"
	"net"
	"net/http"
	"os"
	"os/signal"
	"runtime"
	"sync"
	"syscall"
	"time"

	"github.com/gin-gonic/gin"

	"github.com/billcycle/billcycle/api"
	"github.com/billcycle/billcycle/api/metrics"
	"github.com/billcycle/billcycle/api/ui"
	"github.com/billcycle/billcycle/config"
	"github.com/billcycle/billcycle/db"
	"github.com/billcycle/billcycle/initializers"
	"github.com/billcycle/billcycle/middlewares"
	"github.com/billcycle/billcycle/migrations"
	"github.com/billcycle/billcycle/models"
	"github.com/billcycle/billcycle/services/activity"
	"github.com/billcycle/billcycle/services/bounces"
	"github.com/billcycle/billcycle/services/brand"
	"github.com/billcycle/billcycle/services/counters"
	"github.com/billcycle/billcycle/services/creditnotes"
	"github.com/billcycle/billcycle/services/customers"
	"github.com/billcycle/billcycle/services/customfields"
	"github.com/billcycle/billcycle/services/documents"
	"github.com/billcycle/billcycle/services/earlier"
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
	"github.com/billcycle/billcycle/services/payments/stripe"
	"github.com/billcycle/billcycle/services/portal"
	"github.com/billcycle/billcycle/services/products"
	"github.com/billcycle/billcycle/services/projects"
	"github.com/billcycle/billcycle/services/quotes"
	"github.com/billcycle/billcycle/services/ratelimit"
	"github.com/billcycle/billcycle/services/reports"
	"github.com/billcycle/billcycle/services/search"
	"github.com/billcycle/billcycle/services/secrets"
	"github.com/billcycle/billcycle/services/settings"
	"github.com/billcycle/billcycle/services/staff"
	"github.com/billcycle/billcycle/services/status"
	"github.com/billcycle/billcycle/services/subscriptions"
	"github.com/billcycle/billcycle/services/taxes"
	"github.com/billcycle/billcycle/services/timekeeping"

	// The time zones, in the binary. The image is built on scratch, which has
	// no zone files, and without them every zone but UTC would be refused as
	// Settings › General's time zone. It adds under half a megabyte.
	_ "time/tzdata"
)

// Version is stamped in at build time with -ldflags "-X main.Version=...".
// The Makefile and the release workflow both set it; a plain `go build` leaves
// it as "dev", which is the honest answer for a binary built from a working
// tree.
var Version = "dev"

// Env is stamped in as Version is, as "production", by the release workflow
// and the Dockerfile: what they build runs in production and in nothing else.
// The Makefile leaves it empty, for APP_ENV to decide, unless it is asked for
// a server's binary (BUILD_ENV).
var Env string

// thisBuild is what this program was built as, for its configuration.
func thisBuild() config.Build { return config.Build{Version: Version, Env: Env} }

func main() {
	if code, handled := handleArgs(os.Args[1:]); handled {
		os.Exit(code)
	}
	if err := run(); err != nil {
		// Nothing here can assume the logger exists: run() fails before it in
		// two cases — an unparseable .env and an invalid config — and those are
		// exactly the ones a user most needs to see.
		fmt.Fprintf(os.Stderr, "billcycle: %v\n", err)
		os.Exit(1)
	}
}

// handleArgs deals with the arguments that must work without configuration.
//
// Settings come from the environment, not from flags, so this is deliberately
// not a flag package: --version has to answer on a machine with no database,
// and `healthcheck` has to run inside a scratch container that has no shell
// and no curl.
func handleArgs(args []string) (code int, handled bool) {
	if len(args) == 0 {
		return 0, false
	}
	switch args[0] {
	case "--version", "-v", "version":
		fmt.Printf("billcycle, version %s (%s, %s/%s)\n",
			Version, runtime.Version(), runtime.GOOS, runtime.GOARCH)
		return 0, true

	case "--help", "-h", "help":
		printUsage()
		return 0, true

	case "healthcheck":
		return healthcheck(), true

	case "admins":
		// Run on the server (cli.go), on the configured database directly,
		// whether or not a server is running against it; a Ctrl-C ends it.
		ctx, stop := signal.NotifyContext(context.Background(), syscall.SIGINT, syscall.SIGTERM)
		defer stop()
		return runAdmins(ctx, args[1:], os.Stdin, os.Stdout, os.Stderr), true

	case "setup":
		// The setup page's questions, asked on the server (cli_setup.go).
		ctx, stop := signal.NotifyContext(context.Background(), syscall.SIGINT, syscall.SIGTERM)
		defer stop()
		return runSetup(ctx, args[1:], os.Stdin, os.Stdout, os.Stderr), true

	case "import":
		// An import file imported at once, on the server (cli_import.go); a
		// Ctrl-C rolls it back, as it ends its transaction.
		ctx, stop := signal.NotifyContext(context.Background(), syscall.SIGINT, syscall.SIGTERM)
		defer stop()
		return runImport(ctx, args[1:], os.Stdout, os.Stderr), true
	}
	return 0, false
}

func printUsage() {
	fmt.Print(`billcycle — billing from quote to paid: invoices, payments, subscriptions and a portal for your customers

Usage:
  billcycle                 run the server
  billcycle admins          list the Admins, and whether each can sign in
  billcycle admins add USERNAME --name NAME --email EMAIL
                            add an Admin, with a temporary password to sign in
                            with once: the first, or the way back in
  billcycle admins password USERNAME
                            give USERNAME a temporary password in place of their
                            own, signing them out everywhere, lifting any lock
                            and turning them on: for a lost Admin password
  billcycle admins two-step USERNAME
                            reset USERNAME's two-step sign-in, signing them out
                            everywhere, to set it up again at their next sign-in:
                            for a lost phone, and its backup codes with it
  billcycle setup           make the first Admin and name the business, asking
                            what the setup page asks: for when it has closed
  billcycle import [--dry-run] [--no-earlier-links] [--invite] [--as USERNAME] FILE
                            import FILE, a BillCycle import file, into an empty
                            BillCycle, after a dry run of it that writes nothing
  billcycle healthcheck     probe /health on ADDR; exit 0 if healthy
  billcycle --version       print the version
  billcycle --help          print this message

Configuration is read from the environment, or from a .env file in the working
directory. See .env.example for every variable and its default.
`)
}

// onlinePayments are who takes payments online, as the configuration and
// the keys saved under Settings › Payments say (runContext), for the server
// and for a command that freezes how an invoice can be paid as the server
// would: the switches for cards and bank accounts, and for PayPal; the
// stand-ins a development server takes them through, nil elsewhere; and
// what puts each provider's keys in force.
type onlinePayments struct {
	online, payPal *provider.Switch
	standIn        *devpay.Provider
	palStandIn     *devpaypal.Provider
	keys           *connect.Service
}

// newOnlinePayments sets up who takes payments online, with the keys v,
// the settings, holds put in force.
func newOnlinePayments(cfg config.Config, v settings.Values, log *slog.Logger) onlinePayments {
	p := onlinePayments{
		online: provider.NewSwitch(cfg.App.BillingProvider, nil),
		payPal: provider.NewSwitch(paypal.Name, nil),
	}
	if cfg.App.BillingProvider == config.ProviderDev {
		p.standIn = devpay.New(devpay.Options{}, log)
		p.online.Set(p.standIn)
		p.palStandIn = devpaypal.New(devpaypal.Options{PublicURL: cfg.App.PublicURL}, log)
		p.payPal = provider.NewSwitch(devpaypal.Name, p.palStandIn)
	}
	p.keys = connect.New(p.online, p.payPal, cfg.App.PublicURL, connect.Options{}, log)
	p.keys.Apply(v)
	p.keys.ApplyPayPal(v)
	return p
}

// healthcheck probes the server's own /health endpoint.
//
// This exists so the container image can have a HEALTHCHECK. The image is built
// on scratch and contains nothing but the binary, so there is no curl to call —
// the binary has to be able to check itself. Kubernetes should use an httpGet
// probe instead, which is made by the kubelet and never enters the container.
func healthcheck() int {
	// From the same .env the server reads, or a server on the address it gives
	// would be looked for on the default one.
	if err := initializers.LoadEnv(""); err != nil {
		fmt.Fprintf(os.Stderr, "healthcheck: %v\n", err)
		return 1
	}
	cfg := config.Load(thisBuild())
	addr := dialableAddr(cfg.Server.Addr)

	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()

	req, err := http.NewRequestWithContext(ctx, http.MethodGet, "http://"+addr+"/health", nil)
	if err != nil {
		fmt.Fprintf(os.Stderr, "healthcheck: %v\n", err)
		return 1
	}
	resp, err := http.DefaultClient.Do(req)
	if err != nil {
		fmt.Fprintf(os.Stderr, "healthcheck: %v\n", err)
		return 1
	}
	defer func() { _ = resp.Body.Close() }()

	if resp.StatusCode != http.StatusOK {
		fmt.Fprintf(os.Stderr, "healthcheck: %s\n", resp.Status)
		return 1
	}
	return 0
}

// dialableAddr turns a listen address into one the healthcheck can connect to.
//
// A container sets ADDR=0.0.0.0:8080 so the server is reachable from
// outside, but the probe runs inside and has to dial something local. A
// wildcard host is a bind address, not a destination, so it is replaced rather
// than relied upon. Only the host is rewritten, so any port works.
func dialableAddr(listen string) string {
	host, port, err := net.SplitHostPort(listen)
	if err != nil {
		return listen
	}
	switch host {
	case "", "0.0.0.0", "::", "[::]":
		return net.JoinHostPort("127.0.0.1", port)
	default:
		return listen
	}
}

func run() error {
	// NotifyContext, not a signal channel: this context reaches the database
	// connect loop as well, so a Ctrl-C while the server is waiting for a
	// database that will never come up exits immediately instead of sitting
	// through the remaining retries.
	ctx, stop := signal.NotifyContext(context.Background(), syscall.SIGINT, syscall.SIGTERM)
	defer stop()
	return runContext(ctx)
}

// runContext is run with the shutdown signal supplied by the caller.
//
// Split out so a test can start the whole server — config, database, router,
// listener — and stop it by cancelling a context, rather than by sending itself
// a signal.
func runContext(ctx context.Context) error {
	// When this server started, which Settings › Server says, and from which
	// a worker that has not run yet is counted late.
	started := db.Now()
	if err := initializers.LoadEnv(""); err != nil {
		return err
	}

	cfg := config.Load(thisBuild())

	warnings, err := cfg.Validate()
	if err != nil {
		return err
	}

	log, logLevel := initializers.BootstrapLogging(cfg)

	// Replayed here rather than logged inside Validate, which runs before the
	// logger it is validating the configuration of exists.
	for _, w := range warnings {
		log.Warn(w)
	}

	log.Info("starting billcycle",
		"env", cfg.App.Env,
		"addr", cfg.Server.Addr,
		"driver", cfg.Database.Driver,
		"go", runtime.Version(),
	)

	gdb, err := initializers.InitDatabase(ctx, cfg, log)
	if err != nil {
		return err
	}
	defer func() {
		if sqlDB, err := gdb.DB(); err == nil {
			_ = sqlDB.Close()
		}
	}()

	// Migrations run at every startup, under a database lock, and there is
	// deliberately no command to run them separately: a second step is a step
	// that gets skipped, and a server running against a schema older than its
	// code fails in ways much harder to diagnose than a slow first boot.
	pending, err := migrations.Pending(gdb)
	if err != nil {
		return err
	}
	if len(pending) > 0 {
		log.Info("applying migrations", "count", len(pending), "pending", pending)
	}
	if err := migrations.Run(gdb); err != nil {
		return err
	}

	// Applied is not the same as correct. Checked here rather than trusted,
	// because the alternative failure is a server that starts, reports itself
	// healthy, and 500s on every query against a table that was never created.
	if err := migrations.Verify(gdb); err != nil {
		return err
	}

	// The keys that seal what BillCycle keeps but must not give up to whoever
	// copies its database, made from SECRET_KEY.
	keys, err := secrets.New(cfg.App.SealingKey())
	if err != nil {
		return err
	}

	// The files staff upload, kept in the database: the brand's pictures,
	// and the copies kept with an approval or an exemption.
	fileService := files.New(gdb, files.Options{}, log)

	// The settings an Admin changes under Settings: read once here, before
	// anything is built from them, and handed to each service as it is built.
	// What changes later reaches whatever goes by it through watchSettings,
	// below.
	store := settings.New(gdb, keys, settings.Options{
		Defaults: settings.FromConfig(cfg), Pins: cfg.SettingPins, Files: fileService,
	}, log)
	if err := store.Load(ctx); err != nil {
		return err
	}
	// How the business looks to its customers, as Settings › Branding has it
	// now, its pictures at /brand/, and the logo each document heads with.
	brandService := brand.New(fileService, brand.Options{
		Chosen: store.Brand,
	}, log)
	if saved := store.Current().Server; saved.Level() != logLevel.Level() {
		// Said at the level the server started at, before it changes, so
		// whoever reads the log from the top sees why it changed.
		log.Info("logging from here on at the level saved under Settings › Server", "level", saved.LogLevel)
		logLevel.Set(saved.Level())
	}

	// How each worker last fared, which each records as it runs, for
	// Settings › Server.
	runs := jobs.New(gdb, jobs.Options{}, log)

	// Email: queued with the change it is about, and handed to the mail
	// server by the worker, which goes by Settings › Sending mail. It looks
	// as the business does when it is written.
	renderer, err := mail.NewRenderer(cfg.App.PublicURL, store.Current, brandService)
	if err != nil {
		return err
	}
	outbox := mail.NewOutbox(keys, renderer, nil)
	mailer := mail.NewWorker(gdb, keys, renderer, mail.WorkerOptions{Runs: runs, AdminPage: cfg.App.AdminURL()}, log)
	outbox.OnQueue(mailer.Nudge)
	configureMail := func(v settings.Values) {
		mailer.Configure(mail.DeliveryFor(cfg.App.MailSender, cfg.App.PublicURL, v, log))
	}
	configureMail(store.Current())
	mailService := mail.NewService(gdb, renderer, mailer,
		mail.ServiceOptions{Sender: cfg.App.MailSender, PublicURL: cfg.App.PublicURL}, log)
	// What mail servers write back about email they could not deliver is read
	// from the mailbox Settings › Sending mail names, while it names one.
	bounced := bounces.New(mailService, bounces.Options{Runs: runs}, log)
	configureBounced := func(v settings.Values) { bounced.Configure(bounces.MailboxFor(v.Mail)) }
	configureBounced(store.Current())
	// The domain check, for Settings › Sending mail: whether the domain email
	// is from lets the mail server send for it, asked of DNS as the servers
	// that receive the email ask it. A development server, which writes its
	// email to its log and sends none, asks a stand-in instead, which answers
	// as a domain set up for its server would.
	var resolver maildomain.Resolver = net.DefaultResolver
	if cfg.App.MailSender == config.MailLog {
		resolver = devdns.New()
	}
	domainCheck := maildomain.New(resolver, store, maildomain.Options{
		Runs: runs, StandIn: cfg.App.MailSender == config.MailLog,
	}, log)
	// The templates staff wrote under Settings › Email templates take the
	// place of BillCycle's own as each email is written: compiled now,
	// before anything can queue one. One that no longer compiles is passed
	// over with a warning, and BillCycle's own sent in its place.
	templates := mail.NewTemplates(gdb, renderer, mailer, mail.TemplatesOptions{}, log)
	if err := templates.Load(ctx); err != nil {
		return err
	}

	reg := metrics.NewRegistry(Version)

	// Wrong passwords are counted by network in memory, shared by whatever
	// takes a password, so that one network trying many places is counted
	// once; the payments below count declined cards in it too. Passwords
	// are hashed a few at a time, by one hasher for staff and customers
	// alike, as each hash takes 64 MiB while it runs.
	limits := ratelimit.NewMemory(nil)
	hasher := password.NewHasher(password.HashesAtOnce)
	// Customers sign in to the portal with a link emailed to them, which
	// opens the site's sign-in page, or with a password of their own.
	portalService := portal.New(gdb, portal.Options{
		Limits: limits, Hasher: hasher, Mailer: outbox, LinkURL: cfg.App.PublicURL + "/sign-in/link", Settings: store,
	}, log)
	// Staff's clean-up sweeps the portal's ended sessions and old links too,
	// the support codes that no longer work, the files nothing came to name,
	// the import files kept too long and the exports kept their day, so that
	// Settings › Server shows one clean-up; one sweep that fails does not
	// keep the others from their turn. The payments, which keep the codes,
	// the imports and the exports are made further down: the clean-up first
	// runs once the workers start, after everything is.
	var (
		paymentService *payments.Service
		importService  *imports.Service
		exportService  *exports.Service
	)
	staffService := staff.New(gdb, staff.Options{
		Settings: store, Limits: limits, Hasher: hasher, Mailer: outbox, Runs: runs, Keys: keys,
		ResetURL: cfg.App.AdminURL() + "/reset",
		AlsoSweep: func(ctx context.Context) error {
			return errors.Join(portalService.Sweep(ctx), paymentService.ClearCodes(ctx), fileService.Sweep(ctx),
				importService.Sweep(ctx), exportService.Sweep(ctx))
		},
	}, log)
	// A new install has nobody to sign in as. Whoever started it reads this
	// log, and is told where the first Admin is made, and until when.
	if required, err := staffService.SetupRequired(ctx); err != nil {
		return err
	} else if required {
		log.Info("BillCycle has no account yet: make the first Admin on the setup page before it closes, "+
			"or with billcycle setup", "url", cfg.App.AdminURL()+"/setup",
			"closes_at", staffService.SetupOpenUntil().Format(time.RFC3339))
	}

	// The customers, who take their currency, language and terms from the
	// settings as they stand when each is added. The copy of an exempt
	// customer's certificate is kept with the files, and the people each
	// customer adds in the portal are counted in the limits above.
	customerService := customers.New(gdb, store, customers.Options{
		Inviter: portalService, Files: fileService, Limits: limits,
	}, log)

	// The business's own fields, as Settings › Custom fields keeps them.
	// What each record holds in them is kept by the record's own service,
	// in its transaction. A field an email template writes stays in emails
	// while it does.
	customFieldService := customfields.New(gdb, customfields.Options{Templates: templates}, log)

	// Sales tax, as Settings › Taxes sets it: what a customer pays, by
	// where they are or at one rate, from the settings as they stand.
	taxService := taxes.New(gdb, store, taxes.Options{}, log)

	// The price list, whose new products are priced in the business's
	// currency as the settings stand when each is added.
	productService := products.New(gdb, store, products.Options{}, log)

	// The time staff log, its days and weeks where the business is, and
	// each project's lead told by email, through the outbox, as its hours
	// near its budget.
	timeService := timekeeping.New(gdb, store, outbox,
		timekeeping.Options{AdminPage: cfg.App.AdminURL()}, log)

	// The counts documents are numbered by, in the form Settings › Invoices
	// & quotes sets, and the year the business's time zone says it is.
	counterService := counters.New(gdb, store, counters.Options{}, log)

	// The links that open one document without signing in, signed with a
	// key of their own from SECRET_KEY and opening on the public site, for
	// as long as Settings › Customer portal says.
	linkService := links.New(gdb, keys, cfg.App.PublicURL, nil, store)

	// The earlier links an import kept, which the site sends on to the
	// links above they lead to, and to a fresh one once one runs out.
	earlierService := earlier.New(gdb, linkService)

	// Documents drawn as PDFs, in the typefaces and words built into the
	// binary, read once here.
	documentService, err := documents.New()
	if err != nil {
		return fmt.Errorf("documents: %w", err)
	}

	// Who takes payments online: on a development server the stand-in for
	// Stripe, which keeps cards and takes payments in memory and moves no
	// money, and everywhere else Stripe, which is set into the switch once
	// Settings › Payments has its keys, here and on every change to them.
	// Until a provider is set, the switch answers that payments are
	// unavailable.
	//
	// The stand-in is kept, as well, for the API to answer for a customer's
	// bank with it: the approval a real bank asks for in a window of its own.
	//
	// PayPal is beside it, in a switch of its own: on a development server a
	// stand-in for PayPal too, whose approval page is a page of the server's,
	// and everywhere else PayPal, set into the switch once Settings ›
	// Payments has its keys.
	taking := newOnlinePayments(cfg, store.Current(), log)
	online, payPal, standIn, palStandIn := taking.online, taking.payPal, taking.standIn, taking.palStandIn
	providerKeys := taking.keys
	log.Info("payments online", "provider", online.Name(), "ready", online.Ready(),
		"paypal", payPal.Name(), "paypal_ready", payPal.Ready())

	// The money that comes in, recorded by staff or paid online through the
	// provider above, numbered from a count of its own and shared between the
	// invoices it pays. Its receipt is drawn as a PDF by the documents above,
	// headed with the brand's logo, and emailed with its links through the
	// outbox. Cards declined are counted in the limits above, by network and by
	// customer. Its workers apply the provider's payment events, and catch up
	// on any that never arrived, and record their runs. The support codes
	// customers read back to staff are kept under a key of their own, derived
	// from SECRET_KEY.
	paymentService = payments.New(gdb, store, counterService, payments.Receipts{
		Documents: documentService, Logos: brandService, Links: linkService, Outbox: outbox,
	}, payments.Options{
		Cards: online, PayPal: payPal, PayPage: cfg.App.PublicURL + "/pay",
		MethodsPage: cfg.App.PublicURL + "/payment-methods", SubscriptionsPage: cfg.App.PublicURL + "/subscriptions",
		Site: cfg.App.PublicSite(), Limits: limits, Runs: runs, Codes: keys,
	}, log)
	// The portal, built before the customers it invites and so before the
	// payments, asks them whose autopay is on.
	portalService.AutopayWith(paymentService)
	// The stand-ins send their events to the payments, as Stripe and PayPal
	// send their own to the webhook address: signed, and taken in as any
	// provider's are.
	if standIn != nil {
		standIn.Attach(func(ctx context.Context, header http.Header, body []byte) error {
			return paymentService.Receive(ctx, devpay.Name, header, bytes.NewReader(body))
		})
		palStandIn.Attach(func(ctx context.Context, header http.Header, body []byte) error {
			return paymentService.Receive(ctx, devpaypal.Name, header, bytes.NewReader(body))
		})
	}

	// How the server stands, for Settings › Server: the database, mail, the
	// events of each provider the payments take payments through, the
	// directory staff sign in with, the workers' runs, the day autopay next
	// tries a charge, which the payments know, and the environment main has
	// read.
	serverStatus := status.New(gdb, runs, mailService, status.Options{
		Config: cfg, Providers: paymentService, Directory: staffService, Autopay: paymentService, StartedAt: started,
		// Bounced email is read only where Sending mail says from.
		Off:    func(worker string) bool { return worker == jobs.Bounces && !store.Current().Mail.Bounces },
		RunsAt: func(worker string) string { return store.Current().Server.DailyTime(worker) },
	})

	// The invoices, whose totals take each customer's rates from the tax engine
	// above and how tax is worked out from the settings as they stand when each
	// draft is saved. Sending one numbers it from the counts, and queues its
	// email, with its links, in the outbox; sending a failed one again may
	// change where the customer's invoices go. A sent one is drawn as its PDF
	// by the documents above, headed with the logo it was sent with, and keeps
	// how the payments above said it could be paid online when it was sent; the
	// customer's account credit, which the payments hold, comes off it as it is
	// sent.
	invoiceService := invoices.New(gdb, store, taxService, invoices.Sending{
		Counters: counterService, Links: linkService, Documents: documentService, Logos: brandService,
		Outbox: outbox, Words: renderer, Customers: customerService,
	}, invoices.Options{
		Runs: runs, Paying: paymentService, Credit: paymentService, InvoicesPage: cfg.App.PublicURL + "/invoices",
	}, log)

	// The imports, which bring a business's records in from an import file
	// into a BillCycle that holds none yet: each sent invoice frozen as the
	// invoices freeze one they send, the counts moved on from the numbers
	// brought, and put back by an undo, which Activity's entries about what
	// was brought end, the links that the earlier links of invoices and
	// quotes lead to made as any document's are, and the people who had a
	// login invited as the portal invites anyone. They come before the
	// projects, whose run asks them the day of the last import.
	importService = imports.New(gdb, store, imports.Uses{
		Invoices: invoiceService, Counters: counterService, Links: linkService, Inviter: portalService,
		AboutRecords: activity.AboutRecords, Templates: templates,
	}, imports.Options{}, log)

	// The projects, started on the day it is where the business is, an
	// internal one kept in the business's currency as the settings stand;
	// their time and milestones are drafted as invoices by the invoices
	// above, the dated milestones each day, which the runs record, and
	// none dated before the last import's day, as the system the import
	// came from had the days before it to bill them.
	projectService := projects.New(gdb, store, projects.Options{
		Invoices: invoiceService, Runs: runs, Imports: importService,
	}, log)

	// The credit notes, numbered from their own count, taxed as the tax engine
	// says where the customer is, drawn by the documents under the brand's logo
	// and emailed through the outbox; their credit is the customer's account
	// credit, which the payments hold and spend.
	creditNoteService := creditnotes.New(gdb, store, creditnotes.Needs{
		Taxes: taxService, Counters: counterService, Credit: paymentService, Documents: documentService,
		Logos: brandService, Outbox: outbox,
	}, creditnotes.Options{}, log)

	// The subscriptions, whose lines are checked as an invoice's are, so that
	// each invoice a run makes from them is one saving it would take; a
	// customer told of a run skipped, an end or their cancelling, and staff
	// told of a cancellation or a change asked for, are emailed through the
	// outbox, with links into the portal and admin.
	subscriptionService := subscriptions.New(gdb, store, invoiceService, subscriptions.Options{
		Runs: runs, Mailer: outbox, Autopay: paymentService, PortalPage: cfg.App.PublicURL,
		AdminPage: cfg.App.AdminURL(),
	}, log)
	// Archiving a customer ends their subscriptions, in the archive's
	// transaction; the customers are built before the invoices that read
	// them, and so before the subscriptions.
	customerService.ArchiveWith(subscriptionService)

	// The quotes, numbered from their own count as they are first saved, their
	// lines worked out as an invoice's are, with each customer's rates, by the
	// invoices above, and drawn by the documents under the brand's logo.
	// Sending one queues its email, with its links, in the outbox. The
	// invoices' daily pass reminds customers of those in their last week, and
	// throws away the deposits of those that ran out. What one bills every
	// month joins a subscription of the customer's, or starts one; the deposit
	// it asks for is drafted by the invoices. The proof of a yes given to
	// staff is kept with the files.
	quoteService := quotes.New(gdb, store, quotes.Needs{
		Lines: invoiceService, Counters: counterService, Documents: documentService, Logos: brandService,
		Links: linkService, Outbox: outbox, Words: renderer, Subscriptions: subscriptionService,
		Invoices: invoiceService, Files: fileService,
	}, quotes.Options{AdminPage: cfg.App.AdminURL(), Site: cfg.App.PublicSite()}, log)
	invoiceService.DailyWith(quoteService)

	// An invoice's email, a receipt's, a credit note's and a quote's carry
	// their PDFs, which the mail worker, built before the services that
	// draw them, asks them to draw when the email goes; and a statement's
	// carries the one the invoices kept as they sent it.
	drawers := mail.Drawers{
		models.LinkInvoice: invoiceService, models.LinkReceipt: paymentService,
		models.DocumentCreditNote: creditNoteService, models.LinkQuote: quoteService,
		models.DocumentStatement: invoiceService,
	}
	mailer.DrawWith(drawers)

	// The exports, which take everything back out, or a period of it for
	// the accountant: made in the background, the PDF of each document sent
	// drawn as its email attaches it, what the lists show beside a record
	// worked out as they work it out, and kept a day.
	exportService = exports.New(gdb, store, exports.Sources{
		Documents: drawers, Words: documentService, Customers: customerService, Autopay: paymentService,
		Subscriptions: subscriptionService,
	}, exports.Options{Version: cfg.App.Version}, log)

	// The trail of who did what, which every service above writes to and
	// Activity reads.
	activityService := activity.New(gdb)

	// Autopay, which the payments above make, emails a customer before it
	// charges an invoice the subscriptions have yet to issue, and tells
	// staff, at admin's address, when it gives up on one.
	paymentService.ChargeWith(payments.Charging{
		Coming: subscriptionService, AdminPage: cfg.App.AdminURL(),
	})

	// What admin's search box finds, among the customers, the invoices and the
	// payments.
	searchService := search.New(customerService, invoiceService, paymentService, subscriptionService, quoteService)

	// What admin's home page shows: the business, how far setting it up has
	// come, with whether there are customers yet, and the day's figures,
	// added up from the invoices, the payments and the subscriptions.
	homeService := home.New(store, mailService, staffService, invoiceService, paymentService, online, payPal,
		subscriptionService, customerService)

	// The reports, added up from the invoices and the payments as home adds
	// them up, from the tax lines by the rates Settings › Taxes keeps, from
	// the subscriptions' history, and from the projects and the time logged
	// as their pages add them up.
	reportService := reports.New(gdb, store, invoiceService, paymentService, taxService, projectService,
		timeService, online, payPal, reports.Options{})

	deps := api.Deps{
		Config:         cfg,
		Log:            log,
		Metrics:        reg,
		DB:             gdb,
		Staff:          staffService,
		Settings:       store,
		Mail:           mailService,
		MailDomain:     domainCheck,
		EmailTemplates: templates,
		Status:         serverStatus,
		Home:           homeService,
		Brand:          brandService,
		Files:          fileService,
		Customers:      customerService,
		CustomFields:   customFieldService,
		Activity:       activityService,
		Taxes:          taxService,
		Products:       productService,
		Counters:       counterService,
		Invoices:       invoiceService,
		Payments:       paymentService,
		Portal:         portalService,
		Search:         searchService,
		Connect:        providerKeys,
		DevPay:         standIn,
		DevPayPal:      palStandIn,
		Subscriptions:  subscriptionService,
		CreditNotes:    creditNoteService,
		Quotes:         quoteService,
		Projects:       projectService,
		Time:           timeService,
		Imports:        importService,
		Exports:        exportService,
		Earlier:        earlierService,
		Reports:        reportService,
	}

	servers := []*http.Server{newServer(cfg, cfg.Server.Addr, newHandler(deps, reg, log))}
	if cfg.App.AdminApart() {
		// Admin has a listener to itself, and each serves its own side alone.
		site, admin := deps, deps
		site.Part, admin.Part = api.SiteOnly, api.AdminOnly
		servers = []*http.Server{
			newServer(cfg, cfg.Server.Addr, newHandler(site, reg, log)),
			newServer(cfg, cfg.Server.AdminAddr, newHandler(admin, reg, log)),
		}
	}

	// The background work stops when serve returns, for whatever reason, and
	// is waited for. Deferred after the database's close, it runs before it:
	// nothing is left reading or writing when the database goes.
	workCtx, stopWork := context.WithCancel(ctx)
	var workers sync.WaitGroup
	defer func() {
		stopWork()
		workers.Wait()
	}()

	// From here on, a change to the settings, made through this instance or
	// another, reaches whatever goes by it.
	watchSettings(store, logLevel, configureMail, domainCheck.Changed, providerKeys, staffService)
	store.OnChange(settings.SectionMail, configureBounced)
	workers.Go(func() { store.Run(workCtx) })
	workers.Go(func() { staffService.Run(workCtx) })
	workers.Go(func() { mailer.Run(workCtx) })
	workers.Go(func() { domainCheck.Run(workCtx) })
	workers.Go(func() { bounced.Run(workCtx) })
	workers.Go(func() { providerKeys.Run(workCtx) })
	workers.Go(func() { invoiceService.RunScheduled(workCtx) })
	workers.Go(func() { invoiceService.RunReminders(workCtx) })
	workers.Go(func() { paymentService.RunEvents(workCtx) })
	workers.Go(func() { paymentService.RunCatchUp(workCtx) })
	workers.Go(func() { paymentService.RunExpiry(workCtx) })
	workers.Go(func() { subscriptionService.Run(workCtx) })
	workers.Go(func() { projectService.RunMilestones(workCtx) })
	workers.Go(func() { paymentService.RunAutopay(workCtx) })
	// An import's reading, dry run and writing run here, on the instance
	// asked for them, one at a time; a shutdown rolls back what one was
	// writing.
	workers.Go(func() { importService.Run(workCtx) })
	// The exports are made here, on the instance asked for them, each in a
	// goroutine of its own; a shutdown stops each, marked failed.
	workers.Go(func() { exportService.Run(workCtx) })

	return serve(ctx, cfg, log, servers...)
}

// watchSettings hands each change to the settings to what goes by them. Each
// section that something is built from has its hook here, beside the others,
// so what a change to it reaches can be read in one place.
func watchSettings(store *settings.Service, logLevel *slog.LevelVar, configureMail, checkDomain func(settings.Values),
	providerKeys *connect.Service, staffService *staff.Service) {
	store.OnChange(settings.SectionServer, func(v settings.Values) {
		logLevel.Set(v.Server.Level())
	})
	// Email is from the business, by its name and billing email, unless
	// Sending mail says otherwise, so a change to either reaches it, and the
	// domain check, which checks the domain it is from again.
	store.OnChange(settings.SectionMail, configureMail)
	store.OnChange(settings.SectionGeneral, configureMail)
	store.OnChange(settings.SectionMail, checkDomain)
	store.OnChange(settings.SectionGeneral, checkDomain)
	// Stripe's keys, and PayPal's, are put in force as they are saved, or
	// taken away.
	store.OnChange(settings.SectionStripe, providerKeys.Apply)
	store.OnChange(settings.SectionPayPal, providerKeys.ApplyPayPal)
	// The directory turned off ends its people's sessions.
	store.OnChange(settings.SectionSignIn, staffService.SignInChanged)
}

// newHandler is everything one listener answers: the side of the API and of the
// pages deps.Part names.
func newHandler(deps api.Deps, reg *metrics.Registry, log *slog.Logger) http.Handler {
	r := newEngine(deps.Config, deps.Part, log, reg)
	api.RegisterAPI(r, deps)
	api.RegisterFallback(r, deps) // last: claims NoRoute
	return r
}

// newEngine builds the Gin engine of a listener that serves part.
//
// gin.New, never gin.Default: Default installs Gin's own logger and recovery,
// which write their own format to stderr and would sit alongside — not instead
// of — the ones below.
//
// The order of these is load-bearing:
//
//	RequestID   first, because everything after it logs through the logger it installs
//	Metrics     outside Recovery, so a panicking request is still counted, with its real status
//	Recovery    turns a panic into a logged 500 rather than a dropped connection
//	Security    headers set before any handler can write a body
//	Logger      last, so the line it writes reports the status the others produced
func newEngine(cfg config.Config, part api.Part, log *slog.Logger, reg *metrics.Registry) *gin.Engine {
	if cfg.App.IsProduction() {
		gin.SetMode(gin.ReleaseMode)
	}

	r := gin.New()
	r.Use(
		middlewares.RequestID(log),
		reg.Middleware(),
		middlewares.Recovery(),
		middlewares.SecurityHeaders(cfg.Server.HSTSEnabled, pages(cfg, part), ui.ScriptHashes()...),
		middlewares.SkipPaths(middlewares.RequestLogger(), "/health", "/metrics"),
	)

	// Off by default, Gin answers a wrong method with the 404 the NoRoute
	// handler produces — which for this server means the HTML shell, for an API
	// path that exists. Answering 405 tells the client what actually happened.
	r.HandleMethodNotAllowed = true
	r.NoMethod(func(c *gin.Context) {
		c.AbortWithStatusJSON(http.StatusMethodNotAllowed, gin.H{
			"error": "method not allowed",
			"code":  "method_not_allowed",
		})
	})

	// Empty means trust nobody, so ClientIP is the peer address and a client
	// cannot forge its own IP with an X-Forwarded-For header. Validate refuses
	// a list Gin cannot read before this is reached, so the fallback is for a
	// Config built in code, and it fails safe by trusting nobody.
	if err := r.SetTrustedProxies(cfg.Server.TrustedProxies); err != nil {
		log.Warn("could not set trusted proxies; falling back to trusting none", "error", err)
		_ = r.SetTrustedProxies(nil)
	}

	return r
}

// pages says what the pages of a listener that serves part may use beyond its
// origin: the site's, Stripe's script, frames and API while Stripe takes the
// payments, for the card field the portal and an invoice's link draw, and the
// windows a payment opens, for a customer to sign in to their bank; nothing
// under the development stand-in, whose card field is the page's own. Admin's
// take no card, and at an address of their own may only show the site's
// pictures, as the emails admin shows have the business's logo from there.
//
// The provider is set for the server's life (BILLING_PROVIDER), so the policy
// is too. Stripe's origins are allowed before its keys are saved, as the
// settings put the keys in force without a restart, and a page that cannot
// take a card yet loads nothing of Stripe's.
func pages(cfg config.Config, part api.Part) middlewares.Pages {
	if part == api.AdminOnly {
		return middlewares.Pages{Admin: "/", AdminMay: middlewares.Sources{Image: []string{cfg.App.PublicURL}}}
	}
	var p middlewares.Pages
	if part.Admin() {
		p.Admin = ui.AdminPath
	}
	if cfg.App.BillingProvider == config.ProviderStripe {
		p.Site = middlewares.Sources{
			Script:  stripe.ScriptSources,
			Frame:   stripe.FrameSources,
			Connect: stripe.ConnectSources,
		}
		p.SiteOpensWindows = true
	}
	return p
}

func newServer(cfg config.Config, addr string, h http.Handler) *http.Server {
	return &http.Server{
		Addr:              addr,
		Handler:           h,
		ReadHeaderTimeout: cfg.Server.ReadHeaderTimeout,
		ReadTimeout:       cfg.Server.ReadTimeout,
		WriteTimeout:      cfg.Server.WriteTimeout,
		IdleTimeout:       cfg.Server.IdleTimeout,
	}
}

// serve runs the listeners until the context is cancelled, then drains them
// together. One that stops for any other reason, such as an address already
// taken, stops the rest, and is what serve returns: a server that still
// answered customers and none of its staff, or the other way about, would look
// well to whatever watches the process.
func serve(ctx context.Context, cfg config.Config, log *slog.Logger, servers ...*http.Server) error {
	stopped := make(chan error, len(servers))
	for _, srv := range servers {
		go func() {
			log.Info("listening", "addr", srv.Addr)
			if err := srv.ListenAndServe(); err != nil && !errors.Is(err, http.ErrServerClosed) {
				stopped <- fmt.Errorf("listen on %s: %w", srv.Addr, err)
				return
			}
			stopped <- nil
		}()
	}

	// failed is the first thing to go wrong, and running how many listeners
	// have yet to say they stopped.
	var failed error
	running := len(servers)
	select {
	case failed = <-stopped:
		if running--; running == 0 {
			return failed
		}
	case <-ctx.Done():
	}

	log.Info("shutting down", "timeout", cfg.Server.ShutdownTimeout.String())

	// context.WithoutCancel: ctx is already done, and passing it to Shutdown
	// would abort the drain immediately — which is the opposite of what a
	// graceful shutdown is for.
	shutdownCtx, cancel := context.WithTimeout(context.WithoutCancel(ctx), cfg.Server.ShutdownTimeout)
	defer cancel()

	drained := make(chan error, len(servers))
	for _, srv := range servers {
		go func() { drained <- srv.Shutdown(shutdownCtx) }()
	}
	for range servers {
		if err := <-drained; err != nil && failed == nil {
			// Deadline exceeded here means requests were still in flight when the
			// timeout ran out: the difference between a clean restart and one that
			// cut somebody off.
			failed = fmt.Errorf("shutdown: %w", err)
		}
	}
	for range running {
		if err := <-stopped; err != nil && failed == nil {
			failed = err
		}
	}
	if failed != nil {
		return failed
	}
	log.Info("stopped")
	return nil
}
