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
	"flag"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"time"

	"gorm.io/gorm"

	"github.com/billcycle/billcycle/config"
	"github.com/billcycle/billcycle/models"
	"github.com/billcycle/billcycle/services/activity"
	"github.com/billcycle/billcycle/services/audit"
	"github.com/billcycle/billcycle/services/brand"
	"github.com/billcycle/billcycle/services/counters"
	"github.com/billcycle/billcycle/services/files"
	"github.com/billcycle/billcycle/services/imports"
	"github.com/billcycle/billcycle/services/imports/importfile"
	"github.com/billcycle/billcycle/services/invoices"
	"github.com/billcycle/billcycle/services/links"
	"github.com/billcycle/billcycle/services/mail"
	"github.com/billcycle/billcycle/services/payments"
	"github.com/billcycle/billcycle/services/portal"
	"github.com/billcycle/billcycle/services/secrets"
	"github.com/billcycle/billcycle/services/settings"
	"github.com/billcycle/billcycle/services/staff"
	"github.com/billcycle/billcycle/utils"
)

const importUsage = `usage: billcycle import [--dry-run] [--no-earlier-links] [--invite]
                        [--as USERNAME] FILE
         import FILE, a BillCycle import file, into an empty BillCycle: the
         import is its own dry run, and keeps nothing unless it finds no
         problem; with --dry-run it writes nothing at all. The earlier links
         of the invoices and quotes go on opening them, unless
         --no-earlier-links leaves them out. --invite invites the people who
         had a login to the portal as the import ends, and then it cannot be
         undone. --as names the Admin it is recorded as, and is needed when
         there is more than one
`

// runImport handles `billcycle import FILE`, which imports an import file
// at once, in the foreground, on the configured database, as Settings ›
// Import & export does in the background: for a file larger than the page
// uploads, or one that would hold BillCycle on SQLite too long while it
// runs. On SQLite, BillCycle is stopped first, as the file's documentation
// says: the import holds the database for as long as it writes.
//
// Progress goes to stderr, and what the file holds, what is worth knowing
// and what stops the import to stdout. It exits 0 once the file is imported
// or its dry run is clean, 1 when something stops it, and 2 when it is
// asked wrongly.
func runImport(ctx context.Context, args []string, stdout, stderr io.Writer) int {
	fs := flag.NewFlagSet("billcycle import", flag.ContinueOnError)
	fs.SetOutput(stderr)
	dry := fs.Bool("dry-run", false, "work the import out, and write nothing")
	noLinks := fs.Bool("no-earlier-links", false, "leave out the earlier links of the invoices and quotes")
	invite := fs.Bool("invite", false, "invite the people who had a login to the portal as the import ends")
	as := fs.String("as", "", "the `USERNAME` of the Admin the import is recorded as")
	if err := fs.Parse(args); err != nil || fs.NArg() != 1 {
		printf(stderr, "%s", importUsage)
		return 2
	}
	path := fs.Arg(0)
	data, err := readImportFile(path)
	if err != nil {
		printf(stderr, "billcycle: %v\n", err)
		return 1
	}

	cfg, gdb, closeDB, err := openDatabase(ctx)
	if err != nil {
		printf(stderr, "billcycle: %v\n", err)
		return 1
	}
	defer closeDB()
	by, code := importingAdmin(ctx, gdb, *as, stderr)
	if code != 0 {
		return code
	}
	svc, err := importService(ctx, cfg, gdb, *invite)
	if err != nil {
		printf(stderr, "billcycle: %v\n", err)
		return 1
	}
	name := filepath.Base(path)
	run, err := svc.RunDirect(ctx, imports.Direct{
		Name: name, Data: data, By: by, DryRun: *dry, Choices: imports.Choices{LeaveLinks: *noLinks, Invite: *invite},
		Progress: progressTo(stderr, name, *dry),
	})
	if err != nil {
		printf(stderr, "billcycle: %s\n", failure(err))
		return 1
	}
	sayImport(stdout, name, *dry, run)
	if run.Result.Problems.Count() > 0 {
		return 1
	}
	return 0
}

// readImportFile reads the file at path whole, as the import reads it, or
// refuses it unread when it is larger than an import file can be.
func readImportFile(path string) ([]byte, error) {
	info, err := os.Stat(path)
	if err != nil {
		return nil, err
	}
	if info.Size() > importfile.MaxUnpacked {
		return nil, fmt.Errorf("%s is larger than %d MB, and an import file comes to %d MB at most, unpacked",
			path, importfile.MaxUnpacked>>20, importfile.MaxUnpacked>>20)
	}
	return os.ReadFile(path) //nolint:gosec // the file named on the command line, by whoever runs the server
}

// importingAdmin is who the import is recorded as: the Admin whose
// username is as, or, when as is empty, the one Admin there is. It answers
// the exit status in place of one when there is nobody to record it as.
func importingAdmin(ctx context.Context, gdb *gorm.DB, as string, stderr io.Writer) (audit.Actor, int) {
	admins, err := staff.New(gdb, staff.Options{}, quiet()).Admins(ctx)
	if err != nil {
		printf(stderr, "billcycle: %v\n", err)
		return audit.Actor{}, 1
	}
	if as == "" {
		switch len(admins) {
		case 0:
			printf(stderr, "billcycle: There is no Admin yet, for the import to be recorded as. Add one with "+
				"`billcycle admins add USERNAME --name NAME --email EMAIL`, or set BillCycle up with `billcycle setup`.\n")
			return audit.Actor{}, 1
		case 1:
			return audit.Staff(admins[0].ID, admins[0].Name), 0
		}
		printf(stderr, "billcycle: There is more than one Admin: name the one the import is recorded as, "+
			"with --as USERNAME. `billcycle admins` lists them.\n")
		return audit.Actor{}, 2
	}
	for _, a := range admins {
		if strings.EqualFold(a.Username, strings.TrimSpace(as)) {
			return audit.Staff(a.ID, a.Name), 0
		}
	}
	printf(stderr, "billcycle: No Admin has the username %q. `billcycle admins` lists them.\n", as)
	return audit.Actor{}, 2
}

// importService is the imports service as the server builds it (main.go),
// on gdb, for one import: with the settings as they are saved; the
// invoices, which freeze what a sent invoice says beside its lines, and
// how it can be paid online as the payments say, through the providers
// the configuration and the saved keys set up; the counts documents are
// numbered by; the links that earlier links lead to, which open on the
// site as the server's do; and, when it invites the people who had a
// login, the portal they are invited to (inviter).
func importService(ctx context.Context, cfg config.Config, gdb *gorm.DB, invite bool) (*imports.Service, error) {
	store, err := openSettings(ctx, cfg, gdb)
	if err != nil {
		return nil, err
	}
	keys, err := secrets.New(cfg.App.SealingKey())
	if err != nil {
		return nil, err
	}
	taking := newOnlinePayments(cfg, store.Current(), quiet())
	counts := counters.New(gdb, store, counters.Options{}, quiet())
	paying := payments.New(gdb, store, counts, payments.Receipts{}, payments.Options{
		Cards: taking.online, PayPal: taking.payPal, Site: cfg.App.PublicSite(),
	}, quiet())
	bills := invoices.New(gdb, store, nil, invoices.Sending{}, invoices.Options{Paying: paying}, quiet())
	uses := imports.Uses{
		Invoices: bills, Counters: counts, Links: links.New(gdb, keys, cfg.App.PublicURL, nil, store),
		AboutRecords: activity.AboutRecords,
	}
	if invite {
		if uses.Inviter, err = inviter(ctx, cfg, gdb, store, keys); err != nil {
			return nil, err
		}
	}
	return imports.New(gdb, store, uses, imports.Options{}, quiet()), nil
}

// inviter is the portal as the server builds it (main.go), for the
// invitations an import sends as it ends: each email written as the server
// writes it, with the business's look and the templates staff saved, and
// left in the outbox for the server's mail worker to send.
func inviter(ctx context.Context, cfg config.Config, gdb *gorm.DB, store *settings.Service,
	keys *secrets.Secrets) (*portal.Service, error) {
	looks := brand.New(files.New(gdb, files.Options{}, quiet()), brand.Options{Chosen: store.Brand}, quiet())
	renderer, err := mail.NewRenderer(cfg.App.PublicURL, store.Current, looks)
	if err == nil {
		err = mail.NewTemplates(gdb, renderer, nil, mail.TemplatesOptions{}, quiet()).Load(ctx)
	}
	if err != nil {
		return nil, err
	}
	return portal.New(gdb, portal.Options{
		Mailer: mail.NewOutbox(keys, renderer, nil), LinkURL: cfg.App.PublicURL + "/sign-in/link", Settings: store,
	}, quiet()), nil
}

// progressTo says on w how far the import of the file called name has come:
// a line as each phase begins, and one as the writing passes each tenth of
// what it writes.
func progressTo(w io.Writer, name string, dry bool) func(imports.Progress) {
	phase, tenths := "", int64(-1)
	writing := "Importing"
	if dry {
		writing = "Doing the dry run"
	}
	return func(p imports.Progress) {
		if p.Phase != phase {
			phase = p.Phase
			switch p.Phase {
			case imports.PhaseReading:
				printf(w, "Reading %s…\n", name)
			case imports.PhaseChecking:
				printf(w, "Checking what it holds…\n")
			}
		}
		if p.Phase != imports.PhaseWriting || p.Total == 0 {
			return
		}
		if t := p.Done * 10 / p.Total; t > tenths {
			tenths = t
			printf(w, "%s: %d%%\n", writing, t*10)
		}
	}
}

// foundHow is what becomes of each kind of record, as the counts step says
// it beside the kind; the invoices' numbers are said apart.
var foundHow = map[string]string{
	"customers":     "With their people, notes, terms and tax exemptions",
	"payments":      "With what each paid, and account credit",
	"quotes":        "With their answers, and what an approval started",
	"subscriptions": "Each on its own schedule, from its next run",
	"products":      "SKU, name, price, unit and tax",
	"tax_rates":     "Kept on the invoices, quotes and credit notes that used them",
	"projects":      "With their tasks and milestones",
	"custom_fields": "With their values",
	"credit_notes":  "With their taxes, and where they were applied",
	"refunds":       "Against the payments they gave back",
	"time_entries":  "With who logged it, and the invoice that billed it",
}

// sayImport says on w what the import of the file called name came to:
// what the file holds, and then what stops the import, or what it came to
// and what is worth knowing.
func sayImport(w io.Writer, name string, dry bool, run *imports.DirectRun) {
	if len(run.Found.Kinds) > 0 {
		printf(w, "Read %s, written by %s on %s.\n\nIn the file:\n", name, run.WrittenBy,
			utils.FullDay(run.WrittenAt.Format(time.DateOnly)))
		// The kinds line up on the left, their counts on the right.
		names, counts := 0, 0
		for _, k := range run.Found.Kinds {
			names, counts = max(names, len(heading(k.Kind))), max(counts, len(utils.Whole(k.Count)))
		}
		for _, k := range run.Found.Kinds {
			how := foundHow[k.Kind]
			if k.Kind == "invoices" && k.First != "" {
				how = fmt.Sprintf("Numbers kept, %s to %s", k.First, k.Last)
			}
			printf(w, "  %-*s  %*s  %s\n", names, heading(k.Kind), counts, utils.Whole(k.Count), how)
		}
		printf(w, "\n")
	}
	if n := run.Result.Problems.Count(); n > 0 {
		printf(w, "%s the import, and nothing was written:\n", counted(n, "problem stops", "problems stop"))
		for _, p := range run.Result.Problems.List {
			printf(w, "  - %s\n", p)
		}
		if more := run.Result.Problems.More; more > 0 {
			printf(w, "  - and %s more\n", strconv.Itoa(more))
		}
		return
	}
	if dry {
		printf(w, "Ready, and nothing written yet. %s\n", totalsMatch(run.Result.Open))
	} else {
		printf(w, "Imported in %s: %s. %s\n", imports.Spoken(run.Took), brought(run.Result.Brought),
			totalsMatch(run.Result.Open))
	}
	if len(run.Result.Warnings) > 0 {
		printf(w, "\nWorth knowing:\n")
		for _, x := range run.Result.Warnings {
			for _, line := range worthKnowing(x) {
				printf(w, "  - %s\n", line)
			}
		}
	}
	if dry {
		printf(w, "\nNothing was written. Without --dry-run, the import keeps what it writes.\n")
		return
	}
	if n := run.Result.Invited; n > 0 {
		printf(w, "\n%s invited to the portal, so the import can no longer be undone.\n",
			counted(n, "person who had a login was", "people who had a login were"))
		return
	}
	if n := run.Result.NotInvited; n > 0 {
		printf(w, "\nThe invitations to the portal could not be sent, and the import stands: invite the %s from "+
			"Customers, in BillCycle.\n", counted(n, "person who had a login", "people who had a login"))
	}
	printf(w, "\nUndo stays possible under Settings › Import & export until something new is added.\n")
}

// kindNames are the kinds of record, one and more than one.
var kindNames = map[string][2]string{
	"customers":     {"customer", "customers"},
	"invoices":      {"invoice", "invoices"},
	"payments":      {"payment", "payments"},
	"quotes":        {"quote", "quotes"},
	"subscriptions": {"subscription", "subscriptions"},
	"products":      {"product", "products"},
	"tax_rates":     {"tax rate", "tax rates"},
	"projects":      {"project", "projects"},
	"custom_fields": {"custom field", "custom fields"},
	"credit_notes":  {"credit note", "credit notes"},
	"refunds":       {"refund", "refunds"},
	"time_entries":  {"time entry", "time entries"},
}

// kindName is kind as n of its records are named: "1 customer", "8
// customers".
func kindName(kind string, n int) string {
	names, ok := kindNames[kind]
	if !ok {
		return kind
	}
	if n == 1 {
		return names[0]
	}
	return names[1]
}

// heading is kind as the list of what a file holds names it: "Tax rates".
func heading(kind string) string {
	name := kindName(kind, 2)
	return strings.ToUpper(name[:1]) + name[1:]
}

// counted is n with the words one of them, or more, take: "1 problem
// stops", "3 problems stop".
func counted(n int, one, more string) string {
	if n == 1 {
		return "1 " + one
	}
	return utils.Whole(n) + " " + more
}

// brought is what an import brought, kind by kind: "8 customers, 18
// invoices and 6 products".
func brought(kinds []imports.Brought) string {
	var parts []string
	for _, b := range kinds {
		parts = append(parts, utils.Whole(b.Count)+" "+kindName(b.Kind, b.Count))
	}
	return and(parts)
}

// totalsMatch says that the totals matched the file's, and what the open
// invoices came to, in each currency.
func totalsMatch(open []imports.Open) string {
	if len(open) == 0 {
		return "The totals match the file's, and nothing is outstanding."
	}
	var parts []string
	for i, o := range open {
		part := utils.Money(o.Outstanding, o.Currency) + " outstanding in " + counted(o.Count, "open invoice", "open invoices")
		if i > 0 {
			part = utils.Money(o.Outstanding, o.Currency) + " in " + utils.Whole(o.Count)
		}
		parts = append(parts, part)
	}
	return "The totals match the file's: " + and(parts) + "."
}

// and joins parts as a list in a sentence: "a", "a and b", "a, b and c".
func and(parts []string) string {
	switch len(parts) {
	case 0:
		return ""
	case 1:
		return parts[0]
	}
	return strings.Join(parts[:len(parts)-1], ", ") + " and " + parts[len(parts)-1]
}

// worthKnowing is what the warning x says, as the dry run lists it: one
// line, or a line for each example where each is a record of its own.
func worthKnowing(x *imports.Warning) []string {
	v := x.Values
	each := func(say func(e map[string]string) string, more string) []string {
		var out []string
		for _, e := range x.Examples {
			out = append(out, say(e))
		}
		if x.More > 0 {
			out = append(out, fmt.Sprintf(more, utils.Whole(x.More)))
		}
		return out
	}
	switch x.Code {
	case imports.WarnOptOuts:
		return []string{"Reminder opt-outs, per customer, per person and per invoice, come across as they are."}
	case imports.WarnEnglish:
		if x.Count == 1 {
			return []string{"Each customer's language comes across: the one there is is in English."}
		}
		return []string{fmt.Sprintf("Each customer's language comes across: all %s are in English.", utils.Whole(x.Count))}
	case imports.WarnNotEnglish:
		return []string{fmt.Sprintf("%s not English, which BillCycle does not write yet: they come across in English.",
			counted(x.Count, "customer's language is", "customers' language is"))}
	case imports.WarnPersonNames:
		return each(func(e map[string]string) string {
			return fmt.Sprintf("%s is %s under one customer and %s under another, and comes across as %s.",
				e["email"], e["name"], e["other"], e["name"])
		}, pick(x.More, "%s more person is named otherwise under another customer, and keeps the name they have first.",
			"%s more people are named otherwise under another customer, and keep the name they have first."))
	case imports.WarnTaxExempt:
		return []string{fmt.Sprintf("%s tax exempt: their certificate's number and expiry come across, and their copy "+
			"does not.", counted(x.Count, "customer is", "customers are"))}
	case imports.WarnUnlinked:
		return []string{unlinked(v["link"], x.Count)}
	case imports.WarnAutopayOff:
		if v["subscriptions"] != "" {
			return []string{"Subscriptions come across with charging off, and customers with autopay off: no card or " +
				"account is saved yet."}
		}
		return []string{"Customers come across with autopay off: no card or account is saved yet."}
	case imports.WarnSubscriptions:
		return []string{subscriptionsSaid(x)}
	case imports.WarnSubscriptionsEnded:
		return each(func(e map[string]string) string {
			return fmt.Sprintf("%s's “%s” has no run left before its end on %s, and comes across ended.", e["customer"],
				e["name"], utils.ShortDay(e["last"]))
		}, pick(x.More, "%s more subscription has no run left before its end, and comes across ended.",
			"%s more subscriptions have no run left before their end, and come across ended."))
	case imports.WarnTaxesKept:
		if v["by"] == "one_rate" {
			return []string{"Invoices keep the tax they were issued with. New ones are taxed at the one rate " +
				"Settings › Taxes sets."}
		}
		return []string{"Invoices keep the tax they were issued with. New ones are taxed by where the customer is, " +
			"as Settings › Taxes sets."}
	case imports.WarnEarlierLinks:
		return []string{earlierLinks(v, x.Count)}
	case imports.WarnInvitations:
		return []string{fmt.Sprintf("%s invited to the portal as the import ends, and then it cannot be undone.",
			counted(x.Count, "person who had a login is", "people who had a login are"))}
	case imports.WarnQuoteReminders:
		return []string{fmt.Sprintf("%s within a week: %s reminder is taken as sent.",
			counted(x.Count, "pending quote runs out", "pending quotes run out"), pick(x.Count, "its", "their"))}
	case imports.WarnMilestonesPassed:
		return []string{fmt.Sprintf("%s by today and %s not drafted: invoice %s from %s.",
			counted(x.Count, "milestone fell due", "milestones fell due"), pick(x.Count, "is", "are"),
			pick(x.Count, "it", "them"), pick(x.Count, "its project", "their projects"))}
	case imports.WarnQuotesUninvoiced:
		var numbers []string
		for _, e := range x.Examples {
			numbers = append(numbers, e["number"])
		}
		if x.More > 0 {
			numbers = append(numbers, utils.Whole(x.More)+" more")
		}
		return []string{fmt.Sprintf("%s %s approved, and no invoice names %s as the one %s approval made: %s "+
			"to invoice what %s once.", and(numbers), pick(x.Count, "was", "were"), pick(x.Count, "it", "them"),
			pick(x.Count, "its", "their"), pick(x.Count, "its page offers", "their pages offer"),
			pick(x.Count, "it bills", "each bills"))}
	case imports.WarnBusiness:
		business := v["business"]
		if business == "" {
			return []string{"Sent invoices and quotes show the business as Settings › General has it now, which names " +
				"none yet."}
		}
		if v["address"] != "" {
			business += ", " + v["address"]
		}
		return []string{fmt.Sprintf("Sent invoices and quotes show the business as Settings › General has it now: %s.",
			business)}
	case imports.WarnVoid:
		return each(func(e map[string]string) string {
			if e["reason"] == "" {
				return e["number"] + " comes across void."
			}
			return fmt.Sprintf("%s comes across void: “%s”.", e["number"], e["reason"])
		}, pick(x.More, "%s more invoice comes across void.", "%s more invoices come across void."))
	case imports.WarnItemAmounts:
		return each(func(e map[string]string) string {
			amount, _ := strconv.ParseInt(e["amount"], 10, 64)
			price, _ := strconv.ParseInt(e["unit_price"], 10, 64)
			return fmt.Sprintf("Line %s of %s comes to %s, not %s × %s: kept as written.", e["line"], e["number"],
				utils.Money(amount, e["currency"]), e["quantity"], utils.Money(price, e["currency"]))
		}, pick(x.More, "%s more line comes to other than its quantity times its price, and is kept as written.",
			"%s more lines come to other than their quantity times their price, and are kept as written."))
	case imports.WarnPaymentsNumbered:
		if x.Count == 1 {
			return []string{fmt.Sprintf("1 payment had no number, and is numbered %s.", v["first"])}
		}
		return []string{fmt.Sprintf("%s payments had no number, and are numbered %s to %s, in the order they came in.",
			utils.Whole(x.Count), v["first"], v["last"])}
	case imports.WarnProviderPayments:
		return []string{fmt.Sprintf("%s by %s. BillCycle has no record of %s at the provider, so a refund of %s is "+
			"made by hand.", counted(x.Count, "payment was made", "payments were made"), providerMethods(v),
			pick(x.Count, "it", "them"), pick(x.Count, "it", "one"))}
	case imports.WarnNextNumber:
		line := fmt.Sprintf("The next %s number goes on from %s: %s.", numbered(v["kind"]), v["last"], v["next"])
		return []string{line + misfits(v)}
	case imports.WarnNoNumberFits:
		return []string{fmt.Sprintf("No %s number fits the form set under Settings › Invoices & quotes, so the next "+
			"is %s, as set.", numbered(v["kind"]), v["next"])}
	case imports.WarnUsers:
		var names []string
		for _, e := range x.Examples {
			names = append(names, e["username"])
		}
		if x.More > 0 {
			names = append(names, utils.Whole(x.More)+" more")
		}
		verb := "are"
		if x.Count == 1 {
			verb = "is"
		}
		return []string{fmt.Sprintf("%s %s not on Team: what they did comes across as %s's.", and(names), verb,
			v["name"])}
	}
	return []string{fmt.Sprintf("%s (%s).", x.Code, utils.Whole(x.Count))}
}

// earlierLinks says how many invoices and quotes keep their earlier links,
// count in all, as v counts them, and for how long: "41 invoices and 9
// quotes keep their earlier links, for 90 days."
func earlierLinks(v map[string]string, count int) string {
	var kept []string
	for _, k := range []struct{ kind, one, more string }{
		{"invoices", "invoice", "invoices"}, {"quotes", "quote", "quotes"},
	} {
		if n, _ := strconv.Atoi(v[k.kind]); n > 0 {
			kept = append(kept, counted(n, k.one, k.more))
		}
	}
	return fmt.Sprintf("%s %s, for %s.", and(kept), pick(count, "keeps its earlier links", "keep their earlier links"),
		lengthWords(v["length"]))
}

// lengthWords says a length of time as the settings write one ("2160h") in
// the largest unit it is whole in, as the pages do: "90 days", "1 year".
// Text that is not a length is said as it is.
func lengthWords(length string) string {
	d, err := time.ParseDuration(length)
	if err != nil || d <= 0 {
		return length
	}
	for _, u := range []struct {
		size      time.Duration
		one, more string
	}{
		{365 * 24 * time.Hour, "year", "years"}, {24 * time.Hour, "day", "days"}, {time.Hour, "hour", "hours"},
	} {
		if d%u.size == 0 {
			return counted(int(d/u.size), u.one, u.more)
		}
	}
	return counted(int(d/time.Minute), "minute", "minutes")
}

// unlinked says that count records named one of a kind left out, by the
// link they named it by, and come across without it.
func unlinked(link string, count int) string {
	switch link {
	case "invoice_payments", "invoice_credit_notes":
		return fmt.Sprintf("%s paid by %s, which are left out: %s what was paid of %s.",
			counted(count, "invoice was", "invoices were"), kindName(strings.TrimPrefix(link, "invoice_"), 2),
			pick(count, "it keeps", "they keep"), pick(count, "it", "them"))
	case "invoice_products", "quote_products", "subscription_products", "project_products":
		document := strings.TrimSuffix(link, "_products")
		return fmt.Sprintf("%s a product, which are left out: %s without it.",
			counted(count, document+" names", document+"s name"), pick(count, "it comes across", "they come across"))
	case "subscription_quotes":
		return fmt.Sprintf("%s the quotes that started or grew %s, which are left out: %s without them.",
			counted(count, "subscription names", "subscriptions name"), pick(count, "it", "them"),
			pick(count, "it comes across", "they come across"))
	case "invoice_subscriptions":
		return fmt.Sprintf("%s by %s, and subscriptions are left out: %s as made by hand.",
			counted(count, "invoice was made", "invoices were made"), pick(count, "a subscription's run",
				"subscriptions' runs"), pick(count, "it comes across", "they come across"))
	case "invoice_quotes":
		return fmt.Sprintf("%s by %s, and quotes are left out: %s without %s.",
			counted(count, "invoice was made", "invoices were made"), pick(count, "a quote's approval",
				"quotes' approvals"), pick(count, "it comes across", "they come across"),
			pick(count, "the quote", "them"))
	case "project_quotes":
		return fmt.Sprintf("%s from %s, and quotes are left out: %s without %s.",
			counted(count, "project was started", "projects were started"), pick(count, "a quote", "quotes"),
			pick(count, "it comes across", "they come across"), pick(count, "the quote", "them"))
	case "invoice_projects":
		return fmt.Sprintf("%s a project, which is left out: %s without it.",
			counted(count, "invoice names", "invoices name"), pick(count, "it comes across", "they come across"))
	case "payment_refunds":
		return fmt.Sprintf("%s refunded, and refunds are left out: %s too, as what is left of a payment is "+
			"known from its refunds.", counted(count, "payment was", "payments were"),
			pick(count, "it is left out", "they are left out"))
	case "payment_credit_notes":
		return fmt.Sprintf("%s credit notes' credit, and credit notes are left out: %s too, with %s refunds.",
			counted(count, "payment gave back", "payments gave back"), pick(count, "it is left out", "they are left out"),
			pick(count, "its", "their"))
	case "custom_values":
		return fmt.Sprintf("%s values in custom fields, which are left out: %s without them.",
			counted(count, "record holds", "records hold"), pick(count, "it comes across", "they come across"))
	}
	return fmt.Sprintf("%s a record left out, and %s without it.", counted(count, "record names", "records name"),
		pick(count, "comes across", "come across"))
}

// schedules are how often subscriptions run, in the order the dry run
// says them, as one runs and as more do.
var schedules = []struct{ key, one, more string }{
	{"monthly", "monthly", "monthly"}, {"quarterly", "quarterly", "quarterly"}, {"yearly", "yearly", "yearly"},
	{"weekly", "weekly", "weekly"}, {"other", "on a schedule of its own", "on schedules of their own"},
}

// subscriptionsSaid says how many subscriptions there are and how often
// they run: "9 subscriptions: 8 run monthly and 1 yearly."; then the runs
// that had passed, which run later instead, ten at most by name, or that
// none had.
func subscriptionsSaid(x *imports.Warning) string {
	v := x.Values
	var parts []string
	for _, s := range schedules {
		n, _ := strconv.Atoi(v[s.key])
		switch {
		case n == 0:
		case x.Count == 1:
			parts = append(parts, s.one)
		case len(parts) == 0:
			parts = append(parts, fmt.Sprintf("%s %s %s", utils.Whole(n), pick(n, "runs", "run"), pick(n, s.one, s.more)))
		default:
			parts = append(parts, utils.Whole(n)+" "+pick(n, s.one, s.more))
		}
	}
	line := fmt.Sprintf("%s subscriptions: %s.", utils.Whole(x.Count), and(parts))
	if x.Count == 1 {
		line = fmt.Sprintf("1 subscription, which runs %s.", and(parts))
	}
	moved, _ := strconv.Atoi(v["moved"])
	if moved == 0 {
		return line + " " + pick(x.Count, "It runs from its next date.", "Each runs from its next date.")
	}
	var runs []string
	for _, e := range x.Examples {
		runs = append(runs, fmt.Sprintf("%s's runs %s instead of %s", e["customer"], utils.ShortDay(e["to"]),
			utils.ShortDay(e["from"])))
	}
	if x.More > 0 {
		runs = append(runs, utils.Whole(x.More)+" more")
	}
	return fmt.Sprintf("%s %s had passed and %s later instead: %s.", line, counted(moved, "run", "runs"),
		pick(moved, "runs", "run"), and(runs))
}

// numbered is the kind of document a count numbers, as a sentence names
// it: "credit note".
func numbered(kind string) string { return strings.ReplaceAll(kind, "_", " ") }

// pick is one when count is 1, and more otherwise.
func pick(count int, one, more string) string {
	if count == 1 {
		return one
	}
	return more
}

// providerMethods names the ways the payments made through a provider were
// made: "card or PayPal".
func providerMethods(v map[string]string) string {
	var ways []string
	for _, m := range []struct{ method, name string }{
		{models.MethodCard, "card"}, {models.MethodBankAccount, "bank account"}, {models.MethodPayPal, "PayPal"},
	} {
		if v[m.method] != "" {
			ways = append(ways, m.name)
		}
	}
	if len(ways) < 2 {
		return strings.Join(ways, "")
	}
	return strings.Join(ways[:len(ways)-1], ", ") + " or " + ways[len(ways)-1]
}

// misfits says, after the line on where a count goes on from, how many
// numbers did not fit the form, and which: the one, or the first and the
// last; nothing when all did.
func misfits(v map[string]string) string {
	n, _ := strconv.Atoi(v["misfits"])
	switch n {
	case 0:
		return ""
	case 1:
		return fmt.Sprintf(" 1 number does not fit the form set under Settings › Invoices & quotes: %s. It is kept "+
			"as it is, and the count goes on from those that fit.", v["first_misfit"])
	}
	return fmt.Sprintf(" %s numbers do not fit the form set under Settings › Invoices & quotes, from %s to %s. They "+
		"are kept as they are, and the count goes on from those that fit.", utils.Whole(n), v["first_misfit"],
		v["last_misfit"])
}
