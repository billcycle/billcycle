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
	"bytes"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"gorm.io/gorm"

	"github.com/billcycle/billcycle/models"
	"github.com/billcycle/billcycle/services/imports"
	"github.com/billcycle/billcycle/services/imports/importfile"
)

// importing runs `billcycle import` with args.
func importing(t *testing.T, args ...string) (code int, stdout, stderr string) {
	t.Helper()
	var out, errOut bytes.Buffer
	code = runImport(t.Context(), args, &out, &errOut)
	return code, out.String(), errOut.String()
}

// sampleFile is the sample import file, written where the test keeps its
// files, under name.
func sampleFile(t *testing.T, name string, data []byte) string {
	t.Helper()
	path := filepath.Join(t.TempDir(), name)
	if err := os.WriteFile(path, data, 0o600); err != nil {
		t.Fatal(err)
	}
	return path
}

// rowsIn is how many rows table holds in the command's database.
func rowsIn(t *testing.T, table string) int64 {
	t.Helper()
	var n int64
	prepared(t, func(gdb *gorm.DB) error { return gdb.Table(table).Count(&n).Error })
	return n
}

// wantAll fails the test unless s holds each of says.
func wantAll(t *testing.T, what, s string, says ...string) {
	t.Helper()
	for _, say := range says {
		if !strings.Contains(s, say) {
			t.Errorf("%s does not say %q:\n%s", what, say, s)
		}
	}
}

func TestTheImportCommand(t *testing.T) {
	cliEnv(t)
	file := sampleFile(t, "billcycle-import.zip", imports.Sample())

	if code, _, errOut := importing(t, file); code != 1 || !strings.Contains(errOut, "There is no Admin yet") {
		t.Fatalf("with nobody: %d %q", code, errOut)
	}
	if code, _, errOut := admins(t, "add", "alex", "--name", "Alex Rivera", "--email", "alex@northwind.example"); code != 0 {
		t.Fatalf("add: %d %q", code, errOut)
	}

	entries := rowsIn(t, "activity")
	code, out, errOut := importing(t, "--dry-run", file)
	if code != 0 {
		t.Fatalf("the dry run: %d %q %q", code, out, errOut)
	}
	wantAll(t, "the dry run", out,
		"Read billcycle-import.zip, written by ", "\n\nIn the file:\n",
		"\n  Customers       8  With their people, notes, terms and tax exemptions\n",
		"\n  Invoices       20  Numbers kept, INV-2025-0418 to INV-2026-0017\n",
		"\n  Quotes          5  With their answers, and what an approval started\n",
		"\n  Subscriptions   9  Each on its own schedule, from its next run\n",
		"\n  Tax rates       3  Kept on the invoices, quotes and credit notes that used them\n",
		"\n  Projects        5  With their tasks and milestones\n",
		"\n  Custom fields   8  With their values\n",
		"\n  Credit notes    3  With their taxes, and where they were applied\n",
		"\n  Refunds         2  Against the payments they gave back\n",
		"\n  Time entries   35  With who logged it, and the invoice that billed it\n",
		"Ready, and nothing written yet. The totals match the file's: $9,236.65 outstanding in 6 open invoices.\n",
		"\nWorth knowing:\n  - ", "\n  - 4 invoices and 3 quotes keep their earlier links, for 90 days.\n",
		"\nNothing was written. Without --dry-run, the import keeps what it writes.\n")
	wantAll(t, "the dry run's progress", errOut, "Reading billcycle-import.zip…\n", "Checking what it holds…\n",
		"Doing the dry run: 0%\n", "Doing the dry run: 100%\n")
	for _, table := range []string{"imports", "customers", "invoices"} {
		if n := rowsIn(t, table); n != 0 {
			t.Fatalf("the dry run wrote %d rows to %s", n, table)
		}
	}
	if n := rowsIn(t, "activity"); n != entries {
		t.Fatalf("the dry run wrote %d entries to Activity", n-entries)
	}
	// Leaving the earlier links out, nothing is said of them; and nobody is
	// invited unless asked.
	code, out, errOut = importing(t, "--dry-run", "--no-earlier-links", file)
	if code != 0 || strings.Contains(out, "earlier links") || strings.Contains(out, "invited") {
		t.Fatalf("the dry run without the earlier links: %d %q %q", code, out, errOut)
	}
	code, out, errOut = importing(t, "--dry-run", "--invite", file)
	if code != 0 {
		t.Fatalf("the dry run that invites: %d %q %q", code, out, errOut)
	}
	wantAll(t, "the dry run that invites", out, "\n  - 5 people who had a login are invited to the portal as the "+
		"import ends, and then it cannot be undone.\n")
	if n := rowsIn(t, "sign_in_links"); n != 0 {
		t.Fatalf("the dry run invited %d", n)
	}

	code, out, errOut = importing(t, "--as", "ALEX", "--invite", file)
	if code != 0 {
		t.Fatalf("the import: %d %q %q", code, out, errOut)
	}
	wantAll(t, "the import", out, "Imported in ",
		": 8 customers, 20 invoices, 13 payments, 5 quotes, 9 subscriptions, 6 products, 3 tax rates, 5 "+
			"projects, 8 custom fields, 3 credit notes, 2 refunds and 35 time entries. "+
			"The totals match the file's: ",
		"\n5 people who had a login were invited to the portal, so the import can no longer be undone.\n")
	for table, want := range map[string]int64{"sign_in_links": 5, "emails": 5} {
		if n := rowsIn(t, table); n != want {
			t.Errorf("%d %s, want %d", n, table, want)
		}
	}
	wantAll(t, "the import's progress", errOut, "Importing: 100%\n")
	prepared(t, func(gdb *gorm.DB) error {
		var imp models.Import
		if err := gdb.Take(&imp).Error; err != nil {
			return err
		}
		if imp.Status != models.ImportImported || imp.ImportedBy != "Alex Rivera" || imp.FileName != "billcycle-import.zip" {
			t.Errorf("kept %+v", imp)
		}
		return nil
	})
	if n := rowsIn(t, "customers"); n != 8 {
		t.Fatalf("%d customers imported", n)
	}
	if n := rowsIn(t, "earlier_links"); n != 8 {
		t.Fatalf("%d earlier links kept", n)
	}

	// BillCycle holds records now, and takes no other import file.
	code, out, _ = importing(t, file)
	if code != 1 || !strings.Contains(out, "1 problem stops the import, and nothing was written:\n"+
		"  - BillCycle already holds customers or documents") {
		t.Fatalf("again: %d %q", code, out)
	}

	if code, _, errOut := admins(t, "add", "sam", "--name", "Sam Ortiz", "--email", "sam@northwind.example"); code != 0 {
		t.Fatalf("add: %d %q", code, errOut)
	}
	refusals := []struct {
		name string
		args []string
		code int
		says string
	}{
		{"no file", nil, 2, "usage: billcycle import"},
		{"two files", []string{file, file}, 2, "usage: billcycle import"},
		{"the file first", []string{file, "--dry-run"}, 2, "usage: billcycle import"},
		{"a flag nobody knows", []string{"--leave", "payments", file}, 2, "usage: billcycle import"},
		{"no file there", []string{filepath.Join(t.TempDir(), "gone.zip")}, 1, "no such file"},
		{"more than one Admin, and none named", []string{file}, 2, "There is more than one Admin"},
		{"nobody by that username", []string{"--as", "pat", file}, 2, `No Admin has the username "pat".`},
	}
	for _, tt := range refusals {
		t.Run(tt.name, func(t *testing.T) {
			code, out, errOut := importing(t, tt.args...)
			if code != tt.code || out != "" || !strings.Contains(errOut, tt.says) {
				t.Fatalf("%v: %d %q %q, want %d saying %q", tt.args, code, out, errOut, tt.code, tt.says)
			}
		})
	}
}

// A file that cannot be read, or that is larger than an import file can
// be, is refused, saying why, before anything is written.
func TestTheImportCommandRefusesAFile(t *testing.T) {
	cliEnv(t)
	if code, _, errOut := admins(t, "add", "alex", "--name", "Alex Rivera", "--email", "alex@northwind.example"); code != 0 {
		t.Fatalf("add: %d %q", code, errOut)
	}
	code, out, _ := importing(t, sampleFile(t, "notes.txt", []byte("not a zip")))
	if code != 1 || !strings.HasPrefix(out, "1 problem stops the import, and nothing was written:\n  - ") ||
		strings.Contains(out, "In the file") {
		t.Fatalf("not a ZIP: %d %q", code, out)
	}

	big := filepath.Join(t.TempDir(), "huge.zip")
	f, err := os.Create(big)
	if err != nil {
		t.Fatal(err)
	}
	// Sparse: it takes no room, and is never read.
	if err := f.Truncate(importfile.MaxUnpacked + 1); err != nil {
		t.Fatal(err)
	}
	if err := f.Close(); err != nil {
		t.Fatal(err)
	}
	code, out, errOut := importing(t, big)
	if code != 1 || out != "" || !strings.Contains(errOut, "is larger than 512 MB, and an import file comes to 512 MB "+
		"at most, unpacked") {
		t.Fatalf("too big: %d %q %q", code, out, errOut)
	}
}

// The command stops on what it cannot use, saying what that was: a
// configuration that does not validate, Admins it cannot read, settings it
// cannot read, and a database that refuses what the import writes.
func TestTheImportCommandRefusesWhatItCannotUse(t *testing.T) {
	tests := []struct {
		name    string
		prepare func(t *testing.T)
		says    string
	}{
		{"a configuration that does not validate", func(t *testing.T) { t.Setenv("APP_ENV", "staging") }, "APP_ENV"},
		{"Admins it cannot read", func(t *testing.T) {
			prepared(t, migratedThen("INSERT INTO staff (username, name, email, role, password_hash, temporary_hash, "+
				"temporary_set_by, created_at, updated_at) VALUES ('alex', 'Alex Rivera', 'alex@northwind.example', "+
				"'admin', '', '', '', 'not a time', 'not a time')"))
		}, "read the Admins"},
		{"settings it cannot read", func(t *testing.T) {
			admins(t, "add", "alex", "--name", "Alex Rivera", "--email", "alex@northwind.example")
			prepared(t, madeBy(unreadableSetting))
		}, "read the settings"},
		{"email templates it cannot read, to invite with", func(t *testing.T) {
			admins(t, "add", "alex", "--name", "Alex Rivera", "--email", "alex@northwind.example")
			prepared(t, madeBy("INSERT INTO email_templates (kind, language, subject, html, updated_by_id, updated_by, "+
				"created_at, updated_at) VALUES ('overdue', 'en', 'Overdue', '<p>Overdue</p>', 0, '', 'not a time', "+
				"'not a time')"))
		}, "read the email templates"},
		{"a database that refuses the import", func(t *testing.T) {
			admins(t, "add", "alex", "--name", "Alex Rivera", "--email", "alex@northwind.example")
			prepared(t, madeBy("CREATE TRIGGER refuse_customers BEFORE INSERT ON customers "+
				"BEGIN SELECT RAISE(ABORT, 'customers refused'); END"))
		}, "customers refused"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			cliEnv(t)
			file := sampleFile(t, "billcycle-import.zip", imports.Sample())
			tt.prepare(t)
			if code, out, errOut := importing(t, "--invite", file); code != 1 || out != "" ||
				!strings.Contains(errOut, tt.says) {
				t.Fatalf("import: %d %q %q, want 1 saying %q", code, out, errOut, tt.says)
			}
		})
	}
}

func TestHandleArgsRunsTheImportCommand(t *testing.T) {
	cliEnv(t)
	if code, handled := handleArgs([]string{"import"}); !handled || code != 2 {
		t.Fatalf("handleArgs = %d, %v", code, handled)
	}
}

// Each warning is said as the page says it, in a line of its own, or a line
// for each of its examples.
func TestWhatIsWorthKnowing(t *testing.T) {
	tests := []struct {
		name string
		x    imports.Warning
		want []string
	}{
		{"opt-outs", imports.Warning{Code: imports.WarnOptOuts, Count: 3},
			[]string{"Reminder opt-outs, per customer, per person and per invoice, come across as they are."}},
		{"all in English", imports.Warning{Code: imports.WarnEnglish, Count: 1250},
			[]string{"Each customer's language comes across: all 1,250 are in English."}},
		{"the one in English", imports.Warning{Code: imports.WarnEnglish, Count: 1},
			[]string{"Each customer's language comes across: the one there is is in English."}},
		{"not English", imports.Warning{Code: imports.WarnNotEnglish, Count: 3},
			[]string{"3 customers' language is not English, which BillCycle does not write yet: they come across in English."}},
		{"one not English", imports.Warning{Code: imports.WarnNotEnglish, Count: 1},
			[]string{"1 customer's language is not English, which BillCycle does not write yet: they come across in English."}},
		{"people named otherwise", imports.Warning{Code: imports.WarnPersonNames, Count: 12, More: 11, Examples: []map[string]string{
			{"email": "dana@harborpine.example", "name": "Dana Whitlock", "other": "Dana W."},
		}}, []string{
			"dana@harborpine.example is Dana Whitlock under one customer and Dana W. under another, and comes across as Dana Whitlock.",
			"11 more people are named otherwise under another customer, and keep the name they have first.",
		}},
		{"one more person named otherwise", imports.Warning{Code: imports.WarnPersonNames, Count: 2, More: 1,
			Examples: []map[string]string{{"email": "dana@harborpine.example", "name": "Dana Whitlock", "other": "Dana W."}}},
			[]string{
				"dana@harborpine.example is Dana Whitlock under one customer and Dana W. under another, and comes across as Dana Whitlock.",
				"1 more person is named otherwise under another customer, and keeps the name they have first.",
			}},
		{"tax exempt", imports.Warning{Code: imports.WarnTaxExempt, Count: 5}, []string{
			"5 customers are tax exempt: their certificate's number and expiry come across, and their copy does not."}},
		{"one tax exempt", imports.Warning{Code: imports.WarnTaxExempt, Count: 1}, []string{
			"1 customer is tax exempt: their certificate's number and expiry come across, and their copy does not."}},
		{"paid by payments left out", imports.Warning{Code: imports.WarnUnlinked, Count: 4,
			Values: map[string]string{"link": "invoice_payments"}},
			[]string{"4 invoices were paid by payments, which are left out: they keep what was paid of them."}},
		{"one paid by payments left out", imports.Warning{Code: imports.WarnUnlinked, Count: 1,
			Values: map[string]string{"link": "invoice_payments"}},
			[]string{"1 invoice was paid by payments, which are left out: it keeps what was paid of it."}},
		{"paid by credit notes left out", imports.Warning{Code: imports.WarnUnlinked, Count: 2,
			Values: map[string]string{"link": "invoice_credit_notes"}},
			[]string{"2 invoices were paid by credit notes, which are left out: they keep what was paid of them."}},
		{"refunded, with the refunds left out", imports.Warning{Code: imports.WarnUnlinked, Count: 2,
			Values: map[string]string{"link": "payment_refunds"}},
			[]string{"2 payments were refunded, and refunds are left out: they are left out too, as what is left of a " +
				"payment is known from its refunds."}},
		{"one refunded, with the refunds left out", imports.Warning{Code: imports.WarnUnlinked, Count: 1,
			Values: map[string]string{"link": "payment_refunds"}},
			[]string{"1 payment was refunded, and refunds are left out: it is left out too, as what is left of a " +
				"payment is known from its refunds."}},
		{"giving back credit notes left out", imports.Warning{Code: imports.WarnUnlinked, Count: 2,
			Values: map[string]string{"link": "payment_credit_notes"}},
			[]string{"2 payments gave back credit notes' credit, and credit notes are left out: they are left out " +
				"too, with their refunds."}},
		{"one giving back credit notes left out", imports.Warning{Code: imports.WarnUnlinked, Count: 1,
			Values: map[string]string{"link": "payment_credit_notes"}},
			[]string{"1 payment gave back credit notes' credit, and credit notes are left out: it is left out too, " +
				"with its refunds."}},
		{"naming products left out", imports.Warning{Code: imports.WarnUnlinked, Count: 2,
			Values: map[string]string{"link": "invoice_products"}},
			[]string{"2 invoices name a product, which are left out: they come across without it."}},
		{"quotes naming products left out", imports.Warning{Code: imports.WarnUnlinked, Count: 4,
			Values: map[string]string{"link": "quote_products"}},
			[]string{"4 quotes name a product, which are left out: they come across without it."}},
		{"a quote naming a product left out", imports.Warning{Code: imports.WarnUnlinked, Count: 1,
			Values: map[string]string{"link": "quote_products"}},
			[]string{"1 quote names a product, which are left out: it comes across without it."}},
		{"naming a record left out", imports.Warning{Code: imports.WarnUnlinked, Count: 1,
			Values: map[string]string{"link": "invoice_expenses"}},
			[]string{"1 record names a record left out, and comes across without it."}},
		{"billing a project left out", imports.Warning{Code: imports.WarnUnlinked, Count: 1,
			Values: map[string]string{"link": "invoice_projects"}},
			[]string{"1 invoice names a project, which is left out: it comes across without it."}},
		{"billing projects left out", imports.Warning{Code: imports.WarnUnlinked, Count: 12,
			Values: map[string]string{"link": "invoice_projects"}},
			[]string{"12 invoices name a project, which is left out: they come across without it."}},
		{"a project started from a quote left out", imports.Warning{Code: imports.WarnUnlinked, Count: 1,
			Values: map[string]string{"link": "project_quotes"}},
			[]string{"1 project was started from a quote, and quotes are left out: it comes across without the " +
				"quote."}},
		{"projects started from quotes left out", imports.Warning{Code: imports.WarnUnlinked, Count: 3,
			Values: map[string]string{"link": "project_quotes"}},
			[]string{"3 projects were started from quotes, and quotes are left out: they come across without them."}},
		{"projects naming products left out", imports.Warning{Code: imports.WarnUnlinked, Count: 2,
			Values: map[string]string{"link": "project_products"}},
			[]string{"2 projects name a product, which are left out: they come across without it."}},
		{"a milestone passed", imports.Warning{Code: imports.WarnMilestonesPassed, Count: 1},
			[]string{"1 milestone fell due by today and is not drafted: invoice it from its project."}},
		{"milestones passed", imports.Warning{Code: imports.WarnMilestonesPassed, Count: 3},
			[]string{"3 milestones fell due by today and are not drafted: invoice them from their projects."}},
		{"a subscription naming a product left out", imports.Warning{Code: imports.WarnUnlinked, Count: 1,
			Values: map[string]string{"link": "subscription_products"}},
			[]string{"1 subscription names a product, which are left out: it comes across without it."}},
		{"subscriptions naming quotes left out", imports.Warning{Code: imports.WarnUnlinked, Count: 2,
			Values: map[string]string{"link": "subscription_quotes"}},
			[]string{"2 subscriptions name the quotes that started or grew them, which are left out: they come " +
				"across without them."}},
		{"a subscription naming quotes left out", imports.Warning{Code: imports.WarnUnlinked, Count: 1,
			Values: map[string]string{"link": "subscription_quotes"}},
			[]string{"1 subscription names the quotes that started or grew it, which are left out: it comes across " +
				"without them."}},
		{"invoices naming subscriptions left out", imports.Warning{Code: imports.WarnUnlinked, Count: 13,
			Values: map[string]string{"link": "invoice_subscriptions"}},
			[]string{"13 invoices were made by subscriptions' runs, and subscriptions are left out: they come across " +
				"as made by hand."}},
		{"an invoice naming a subscription left out", imports.Warning{Code: imports.WarnUnlinked, Count: 1,
			Values: map[string]string{"link": "invoice_subscriptions"}},
			[]string{"1 invoice was made by a subscription's run, and subscriptions are left out: it comes across as " +
				"made by hand."}},
		{"invoices naming quotes left out", imports.Warning{Code: imports.WarnUnlinked, Count: 2,
			Values: map[string]string{"link": "invoice_quotes"}},
			[]string{"2 invoices were made by quotes' approvals, and quotes are left out: they come across without " +
				"them."}},
		{"an invoice naming a quote left out", imports.Warning{Code: imports.WarnUnlinked, Count: 1,
			Values: map[string]string{"link": "invoice_quotes"}},
			[]string{"1 invoice was made by a quote's approval, and quotes are left out: it comes across without the " +
				"quote."}},
		{"records holding values in custom fields left out", imports.Warning{Code: imports.WarnUnlinked, Count: 14,
			Values: map[string]string{"link": "custom_values"}},
			[]string{"14 records hold values in custom fields, which are left out: they come across without them."}},
		{"a record holding values in custom fields left out", imports.Warning{Code: imports.WarnUnlinked, Count: 1,
			Values: map[string]string{"link": "custom_values"}},
			[]string{"1 record holds values in custom fields, which are left out: it comes across without them."}},
		{"autopay off", imports.Warning{Code: imports.WarnAutopayOff, Count: 8},
			[]string{"Customers come across with autopay off: no card or account is saved yet."}},
		{"autopay and charging off", imports.Warning{Code: imports.WarnAutopayOff, Count: 8,
			Values: map[string]string{"subscriptions": "9"}},
			[]string{"Subscriptions come across with charging off, and customers with autopay off: no card or account " +
				"is saved yet."}},
		{"subscriptions, one of whose runs moved", imports.Warning{Code: imports.WarnSubscriptions, Count: 9,
			Values:   map[string]string{"monthly": "8", "yearly": "1", "moved": "1"},
			Examples: []map[string]string{{"customer": "Bluebird Bakery", "from": "2026-12-01", "to": "2027-01-01"}}},
			[]string{"9 subscriptions: 8 run monthly and 1 yearly. 1 run had passed and runs later instead: Bluebird " +
				"Bakery's runs Jan 1, 2027 instead of Dec 1, 2026."}},
		{"subscriptions on every schedule, many of whose runs moved", imports.Warning{Code: imports.WarnSubscriptions,
			Count: 20, Values: map[string]string{
				"monthly": "13", "quarterly": "1", "yearly": "2", "weekly": "1", "other": "3", "moved": "12",
			}, Examples: []map[string]string{
				{"customer": "Bluebird Bakery", "from": "2026-12-01", "to": "2027-01-01"},
				{"customer": "Kestrel Law", "from": "2026-11-01", "to": "2027-01-01"},
			}, More: 10},
			[]string{"20 subscriptions: 13 run monthly, 1 quarterly, 2 yearly, 1 weekly and 3 on schedules of their " +
				"own. 12 runs had passed and run later instead: Bluebird Bakery's runs Jan 1, 2027 instead of Dec 1, " +
				"2026, Kestrel Law's runs Jan 1, 2027 instead of Nov 1, 2026 and 10 more."}},
		{"subscriptions none of whose runs moved", imports.Warning{Code: imports.WarnSubscriptions, Count: 3,
			Values: map[string]string{"weekly": "1", "other": "1", "quarterly": "1", "moved": "0"}},
			[]string{"3 subscriptions: 1 runs quarterly, 1 weekly and 1 on a schedule of its own. Each runs from its " +
				"next date."}},
		{"a subscription", imports.Warning{Code: imports.WarnSubscriptions, Count: 1,
			Values: map[string]string{"other": "1", "moved": "0"}},
			[]string{"1 subscription, which runs on a schedule of its own. It runs from its next date."}},
		{"subscriptions ended", imports.Warning{Code: imports.WarnSubscriptionsEnded, Count: 12,
			Examples: []map[string]string{
				{"customer": "Bluebird Bakery", "name": "Website & online ordering", "last": "2026-12-05"},
			}, More: 11},
			[]string{
				"Bluebird Bakery's “Website & online ordering” has no run left before its end on Dec 5, 2026, and " +
					"comes across ended.",
				"11 more subscriptions have no run left before their end, and come across ended.",
			}},
		{"a subscription ended, and one more", imports.Warning{Code: imports.WarnSubscriptionsEnded, Count: 2,
			Examples: []map[string]string{
				{"customer": "Kestrel Law", "name": "Managed IT", "last": "2026-11-30"},
			}, More: 1},
			[]string{
				"Kestrel Law's “Managed IT” has no run left before its end on Nov 30, 2026, and comes across ended.",
				"1 more subscription has no run left before its end, and comes across ended.",
			}},
		{"taxes by where", imports.Warning{Code: imports.WarnTaxesKept, Count: 18, Values: map[string]string{"by": "location"}},
			[]string{"Invoices keep the tax they were issued with. New ones are taxed by where the customer is, as Settings › Taxes sets."}},
		{"taxes at one rate", imports.Warning{Code: imports.WarnTaxesKept, Count: 18, Values: map[string]string{"by": "one_rate"}},
			[]string{"Invoices keep the tax they were issued with. New ones are taxed at the one rate Settings › Taxes sets."}},
		{"earlier links", imports.Warning{Code: imports.WarnEarlierLinks, Count: 50,
			Values: map[string]string{"invoices": "41", "quotes": "9", "length": "2160h"}},
			[]string{"41 invoices and 9 quotes keep their earlier links, for 90 days."}},
		{"an invoice's earlier links", imports.Warning{Code: imports.WarnEarlierLinks, Count: 1,
			Values: map[string]string{"invoices": "1", "quotes": "0", "length": "8760h"}},
			[]string{"1 invoice keeps its earlier links, for 1 year."}},
		{"quotes' earlier links", imports.Warning{Code: imports.WarnEarlierLinks, Count: 1204,
			Values: map[string]string{"invoices": "0", "quotes": "1204", "length": "720h"}},
			[]string{"1,204 quotes keep their earlier links, for 30 days."}},
		{"invitations", imports.Warning{Code: imports.WarnInvitations, Count: 34},
			[]string{"34 people who had a login are invited to the portal as the import ends, and then it cannot be " +
				"undone."}},
		{"an invitation", imports.Warning{Code: imports.WarnInvitations, Count: 1},
			[]string{"1 person who had a login is invited to the portal as the import ends, and then it cannot be " +
				"undone."}},
		{"quote reminders", imports.Warning{Code: imports.WarnQuoteReminders, Count: 2},
			[]string{"2 pending quotes run out within a week: their reminder is taken as sent."}},
		{"a quote reminder", imports.Warning{Code: imports.WarnQuoteReminders, Count: 1},
			[]string{"1 pending quote runs out within a week: its reminder is taken as sent."}},
		{"approved quotes no invoice names", imports.Warning{Code: imports.WarnQuotesUninvoiced, Count: 13, More: 11,
			Examples: []map[string]string{{"number": "QUO-2026-0005"}, {"number": "QUO-2026-0009"}}},
			[]string{"QUO-2026-0005, QUO-2026-0009 and 11 more were approved, and no invoice names them as the one " +
				"their approval made: their pages offer to invoice what each bills once."}},
		{"an approved quote no invoice names", imports.Warning{Code: imports.WarnQuotesUninvoiced, Count: 1,
			Examples: []map[string]string{{"number": "QUO-2026-0005"}}},
			[]string{"QUO-2026-0005 was approved, and no invoice names it as the one its approval made: its page " +
				"offers to invoice what it bills once."}},
		{"the business", imports.Warning{Code: imports.WarnBusiness, Count: 17,
			Values: map[string]string{"business": "Northwind IT", "address": "12 Pier Road, Portland, ME 04101"}},
			[]string{"Sent invoices and quotes show the business as Settings › General has it now: Northwind IT, 12 Pier Road, Portland, ME 04101."}},
		{"the business, nowhere", imports.Warning{Code: imports.WarnBusiness, Count: 17,
			Values: map[string]string{"business": "Northwind IT"}},
			[]string{"Sent invoices and quotes show the business as Settings › General has it now: Northwind IT."}},
		{"no business", imports.Warning{Code: imports.WarnBusiness, Count: 17, Values: map[string]string{"business": ""}},
			[]string{"Sent invoices and quotes show the business as Settings › General has it now, which names none yet."}},
		{"void", imports.Warning{Code: imports.WarnVoid, Count: 13, More: 11, Examples: []map[string]string{
			{"number": "INV-2026-0003", "reason": "Billed twice"}, {"number": "INV-2026-0004"},
		}}, []string{
			"INV-2026-0003 comes across void: “Billed twice”.", "INV-2026-0004 comes across void.",
			"11 more invoices come across void.",
		}},
		{"one more void", imports.Warning{Code: imports.WarnVoid, Count: 2, More: 1,
			Examples: []map[string]string{{"number": "INV-2026-0003"}}},
			[]string{"INV-2026-0003 comes across void.", "1 more invoice comes across void."}},
		{"item amounts", imports.Warning{Code: imports.WarnItemAmounts, Count: 1, Examples: []map[string]string{
			{"number": "INV-2026-0012", "line": "3", "amount": "9000", "quantity": "3", "unit_price": "2500", "currency": "USD"},
		}}, []string{"Line 3 of INV-2026-0012 comes to $90.00, not 3 × $25.00: kept as written."}},
		{"more item amounts", imports.Warning{Code: imports.WarnItemAmounts, Count: 11, More: 11}, []string{
			"11 more lines come to other than their quantity times their price, and are kept as written."}},
		{"one more item amount", imports.Warning{Code: imports.WarnItemAmounts, Count: 1, More: 1}, []string{
			"1 more line comes to other than its quantity times its price, and is kept as written."}},
		{"payments numbered", imports.Warning{Code: imports.WarnPaymentsNumbered, Count: 14,
			Values: map[string]string{"first": "PAY-2025-0001", "last": "PAY-2026-0014"}},
			[]string{"14 payments had no number, and are numbered PAY-2025-0001 to PAY-2026-0014, in the order they came in."}},
		{"a payment numbered", imports.Warning{Code: imports.WarnPaymentsNumbered, Count: 1,
			Values: map[string]string{"first": "PAY-2026-0001", "last": "PAY-2026-0001"}},
			[]string{"1 payment had no number, and is numbered PAY-2026-0001."}},
		{"through providers", imports.Warning{Code: imports.WarnProviderPayments, Count: 27,
			Values: map[string]string{"card": "20", "paypal": "7"}},
			[]string{"27 payments were made by card or PayPal. BillCycle has no record of them at the provider, so a refund of one is made by hand."}},
		{"through every provider", imports.Warning{Code: imports.WarnProviderPayments, Count: 3,
			Values: map[string]string{"card": "1", "bank_account": "1", "paypal": "1"}},
			[]string{"3 payments were made by card, bank account or PayPal. BillCycle has no record of them at the provider, so a refund of one is made by hand."}},
		{"by card alone", imports.Warning{Code: imports.WarnProviderPayments, Count: 1, Values: map[string]string{"card": "1"}},
			[]string{"1 payment was made by card. BillCycle has no record of it at the provider, so a refund of it is made by hand."}},
		{"the next number", imports.Warning{Code: imports.WarnNextNumber, Count: 18,
			Values: map[string]string{"kind": "invoice", "last": "INV-2026-0015", "next": "INV-2026-0016"}},
			[]string{"The next invoice number goes on from INV-2026-0015: INV-2026-0016."}},
		{"numbers that do not fit", imports.Warning{Code: imports.WarnNextNumber, Count: 30, Values: map[string]string{
			"kind": "invoice", "last": "INV-2026-0435", "next": "INV-2026-0436", "misfits": "12",
			"first_misfit": "2024-001", "last_misfit": "2025-117",
		}}, []string{"The next invoice number goes on from INV-2026-0435: INV-2026-0436. 12 numbers do not fit the form " +
			"set under Settings › Invoices & quotes, from 2024-001 to 2025-117. They are kept as they are, and the count " +
			"goes on from those that fit."}},
		{"a number that does not fit", imports.Warning{Code: imports.WarnNextNumber, Count: 30, Values: map[string]string{
			"kind": "payment", "last": "PAY-2026-0011", "next": "PAY-2026-0012", "misfits": "1",
			"first_misfit": "P-9", "last_misfit": "P-9",
		}}, []string{"The next payment number goes on from PAY-2026-0011: PAY-2026-0012. 1 number does not fit the form " +
			"set under Settings › Invoices & quotes: P-9. It is kept as it is, and the count goes on from those that " +
			"fit."}},
		{"the next credit note's number", imports.Warning{Code: imports.WarnNextNumber, Count: 3,
			Values: map[string]string{"kind": "credit_note", "last": "CN-2026-0003", "next": "CN-2026-0004"}},
			[]string{"The next credit note number goes on from CN-2026-0003: CN-2026-0004."}},
		{"no credit note's number fits", imports.Warning{Code: imports.WarnNoNumberFits, Count: 3,
			Values: map[string]string{"kind": "credit_note", "next": "CN-2026-0001"}},
			[]string{"No credit note number fits the form set under Settings › Invoices & quotes, so the next is " +
				"CN-2026-0001, as set."}},
		{"no number fits", imports.Warning{Code: imports.WarnNoNumberFits, Count: 4,
			Values: map[string]string{"kind": "invoice", "next": "INV-2026-0001"}},
			[]string{"No invoice number fits the form set under Settings › Invoices & quotes, so the next is INV-2026-0001, as set."}},
		{"usernames", imports.Warning{Code: imports.WarnUsers, Count: 12, More: 10, Values: map[string]string{"name": "Alex Rivera"},
			Examples: []map[string]string{{"username": "jsmith"}, {"username": "kpark"}}},
			[]string{"jsmith, kpark and 10 more are not on Team: what they did comes across as Alex Rivera's."}},
		{"a username", imports.Warning{Code: imports.WarnUsers, Count: 1, Values: map[string]string{"name": "Alex Rivera"},
			Examples: []map[string]string{{"username": "jsmith"}}},
			[]string{"jsmith is not on Team: what they did comes across as Alex Rivera's."}},
		{"one to come", imports.Warning{Code: "fields", Count: 2}, []string{"fields (2)."}},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			if got := worthKnowing(&tt.x); !slices.Equal(got, tt.want) {
				t.Errorf("worthKnowing = %q\nwant %q", got, tt.want)
			}
		})
	}
}

// A length of time is said in the largest unit it is whole in, as the
// pages say one.
func TestLengthWords(t *testing.T) {
	for _, tt := range []struct{ length, want string }{
		{"2160h", "90 days"},
		{"24h", "1 day"},
		{"8760h", "1 year"},
		{"17520h", "2 years"},
		{"1h", "1 hour"},
		{"36h", "36 hours"},
		{"15m", "15 minutes"},
		{"0h", "0h"},
		{"a while", "a while"},
	} {
		t.Run(tt.length, func(t *testing.T) {
			if got := lengthWords(tt.length); got != tt.want {
				t.Errorf("lengthWords(%q) = %q, want %q", tt.length, got, tt.want)
			}
		})
	}
}

// What an import came to is said in a sentence: what it brought, and what
// the open invoices come to in each currency.
func TestWhatAnImportCameTo(t *testing.T) {
	if got, want := brought([]imports.Brought{{Kind: "customers", Count: 1}, {Kind: "tax_rates", Count: 1250}}),
		"1 customer and 1,250 tax rates"; got != want {
		t.Errorf("brought = %q, want %q", got, want)
	}
	for _, tt := range []struct {
		name string
		open []imports.Open
		want string
	}{
		{"nothing open", nil, "The totals match the file's, and nothing is outstanding."},
		{"one open", []imports.Open{{Currency: "USD", Outstanding: 1586630, Count: 1}},
			"The totals match the file's: $15,866.30 outstanding in 1 open invoice."},
		{"in two currencies", []imports.Open{
			{Currency: "USD", Outstanding: 1586630, Count: 22}, {Currency: "EUR", Outstanding: 120000, Count: 2},
		}, "The totals match the file's: $15,866.30 outstanding in 22 open invoices and €1,200.00 in 2."},
	} {
		t.Run(tt.name, func(t *testing.T) {
			if got := totalsMatch(tt.open); got != tt.want {
				t.Errorf("totalsMatch = %q, want %q", got, tt.want)
			}
		})
	}
	if got := heading("fields"); got != "Fields" {
		t.Errorf("a kind to come is headed %q", got)
	}
	if got := and(nil); got != "" {
		t.Errorf("nothing joined is %q", got)
	}
}

// How an import ended is said last: whether it can be undone, and why not
// once the people who had a login were invited; and where to invite them
// from when their invitations failed.
func TestSayingHowAnImportEnded(t *testing.T) {
	for _, tc := range []struct {
		name                string
		invited, notInvited int
		want                string
	}{
		{"inviting nobody", 0, 0, "\nUndo stays possible under Settings › Import & export until something new is added.\n"},
		{"inviting one", 1, 0, "\n1 person who had a login was invited to the portal, so the import can no longer be " +
			"undone.\n"},
		{"inviting 34", 34, 0, "\n34 people who had a login were invited to the portal, so the import can no longer be " +
			"undone.\n"},
		{"failing to invite them", 0, 34, "\nThe invitations to the portal could not be sent, and the import stands: " +
			"invite the 34 people who had a login from Customers, in BillCycle.\n\nUndo stays possible under Settings › " +
			"Import & export until something new is added.\n"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			var out bytes.Buffer
			run := &imports.DirectRun{}
			run.Result.Invited, run.Result.NotInvited = tc.invited, tc.notInvited
			sayImport(&out, "billcycle-import.zip", false, run)
			if got := out.String(); !strings.HasSuffix(got, tc.want) {
				t.Errorf("said %q, want it to end %q", got, tc.want)
			}
		})
	}
}

// The problems after the first 200 are counted, not listed.
func TestSayingManyProblems(t *testing.T) {
	var out bytes.Buffer
	run := &imports.DirectRun{}
	run.Result.Problems.List = []imports.Problem{{File: "invoices.jsonl", Line: 12, ID: "inv-0012", Text: "its total is wrong."}}
	run.Result.Problems.More = 250
	sayImport(&out, "billcycle-import.zip", false, run)
	if want := "251 problems stop the import, and nothing was written:\n" +
		"  - invoices.jsonl, line 12, inv-0012: its total is wrong.\n  - and 250 more\n"; out.String() != want {
		t.Errorf("said %q, want %q", out.String(), want)
	}
}
