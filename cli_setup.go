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
	"bufio"
	"context"
	"encoding/json"
	"errors"
	"io"
	"slices"
	"strings"

	"gorm.io/gorm"

	"github.com/billcycle/billcycle/apierr"
	"github.com/billcycle/billcycle/config"
	"github.com/billcycle/billcycle/models"
	"github.com/billcycle/billcycle/services/audit"
	"github.com/billcycle/billcycle/services/secrets"
	"github.com/billcycle/billcycle/services/settings"
	"github.com/billcycle/billcycle/services/staff"
)

const setupUsage = `usage: billcycle setup
         make the first Admin and name the business, as the setup page does
`

// errStopped is the questions ending before every one was answered: the
// input closed, or Ctrl-D.
var errStopped = errors.New("setup stopped before every question was answered, and nothing was changed")

// runSetup handles `billcycle setup`, which sets BillCycle up from the
// server, for when the setup page has closed or nobody can reach it with a
// browser yet: the first Admin, and the business the invoices are from.
//
// It asks what the setup page asks, one question at a time, and asks again
// only the answer that is refused; nothing is changed until every answer is
// in. Of the business it asks what has no default to fall back on (its name,
// the address its email is from, its time zone and its currency), and leaves
// the rest to Settings › General. The Admin is given a temporary password,
// as `billcycle admins add` gives one, since a password typed here would
// show as it was typed.
func runSetup(ctx context.Context, args []string, stdin io.Reader, stdout, stderr io.Writer) int {
	if len(args) > 0 {
		printf(stderr, "%s", setupUsage)
		return 2
	}
	cfg, gdb, closeDB, err := openDatabase(ctx)
	if err != nil {
		printf(stderr, "billcycle: %v\n", err)
		return 1
	}
	defer closeDB()
	people := staff.New(gdb, staff.Options{}, quiet())
	switch required, err := people.SetupRequired(ctx); {
	case err != nil:
		printf(stderr, "billcycle: %v\n", err)
		return 1
	case !required:
		printf(stderr, "billcycle: BillCycle is set up already: it has an account. "+
			"To let an Admin back in, use billcycle admins.\n")
		return 1
	}
	store, err := openSettings(ctx, cfg, gdb)
	if err != nil {
		printf(stderr, "billcycle: %v\n", err)
		return 1
	}

	q := &questions{in: bufio.NewReader(stdin), out: stdout}
	printf(stdout, "Set up BillCycle: its first Admin, and the business the invoices are from. "+
		"All of it can be changed later in Settings.\n")
	member, err := q.account()
	if err == nil {
		var business map[string]string
		business, err = q.business(store, member.Email)
		if err == nil {
			return setUp(ctx, cfg, people, store, member, business, stdout, stderr)
		}
	}
	printf(stderr, "\nbillcycle: %v\n", err)
	return 1
}

// openSettings reads the settings as the server would go by them, for the
// business's answers to be checked and saved by the server's own rules.
func openSettings(ctx context.Context, cfg config.Config, gdb *gorm.DB) (*settings.Service, error) {
	keys, err := secrets.New(cfg.App.SealingKey())
	if err != nil {
		return nil, err
	}
	store := settings.New(gdb, keys, settings.Options{Defaults: settings.FromConfig(cfg), Pins: cfg.SettingPins}, quiet())
	if err := store.Load(ctx); err != nil {
		return nil, err
	}
	return store, nil
}

// setUp makes the first Admin and saves the business, once every answer is
// in and checked.
func setUp(ctx context.Context, cfg config.Config, people *staff.Service, store *settings.Service,
	member staff.NewMember, business map[string]string, stdout, stderr io.Writer,
) int {
	made, err := people.FirstAdminFromServer(ctx, member)
	if err != nil {
		printf(stderr, "\nbillcycle: %s\n", failure(err))
		return 1
	}
	_, saveErr := store.Save(ctx, settings.Edit{
		Section: settings.SectionGeneral, Actor: audit.System, Values: rawValues(business), Recent: true,
	})
	printf(stdout, "\n%s (%s) is the first Admin.\n", made.Staff.Name, made.Staff.Username)
	printf(stdout, "\nYour temporary password, shown this once:\n\n    %s\n\n", made.Temporary)
	printf(stdout, "It works once, within %d hours. Sign in with it at %s/admin/sign-in as %s, "+
		"and choose your own. Then set up sending mail, under Settings › Sending mail.\n",
		int(staff.TemporaryLifetime.Hours()), cfg.App.PublicURL, made.Staff.Username)
	if saveErr != nil {
		// The Admin is made, and their password shown above: what is left
		// is the business, which they can name under Settings › General.
		printf(stderr, "\nbillcycle: the business was not saved: %s Name it under Settings › General.\n",
			sentence(failure(saveErr)))
		return 1
	}
	return 0
}

// questions asks on the terminal, one question at a time.
type questions struct {
	in  *bufio.Reader
	out io.Writer
}

// ask asks one question, offering the answer it takes when nothing is typed,
// if there is one, and returns the answer without the spaces at its ends.
func (q *questions) ask(prompt, otherwise string) (string, error) {
	if otherwise != "" {
		printf(q.out, "  %s [%s]: ", prompt, otherwise)
	} else {
		printf(q.out, "  %s: ", prompt)
	}
	line, err := q.in.ReadString('\n')
	if err != nil && (!errors.Is(err, io.EOF) || line == "") {
		return "", errStopped
	}
	if answer := strings.TrimSpace(line); answer != "" {
		return answer, nil
	}
	return otherwise, nil
}

// account asks for the first Admin, as the setup page's first step does.
func (q *questions) account() (staff.NewMember, error) {
	printf(q.out, "\nYour account. This first account is an Admin, who can do everything, "+
		"including adding staff and changing settings.\n")
	m := staff.NewMember{Role: models.RoleAdmin}
	type question struct {
		field, prompt string
		into          *string
	}
	asked := []question{
		{"name", "Your name", &m.Name},
		{"username", "Username, to sign in with", &m.Username},
		{"email", "Email, where a reset link goes", &m.Email},
	}
	for _, a := range asked {
		answer, err := q.ask(a.prompt, "")
		if err != nil {
			return m, err
		}
		*a.into = answer
	}
	// An answer refused is asked again, alone, until every one is taken; a
	// refusal of anything not asked here ends the questions.
	for {
		err := staff.CheckNewMember(m)
		if err == nil {
			return m, nil
		}
		field := refusedField(err, "field")
		at := slices.IndexFunc(asked, func(a question) bool { return a.field == field })
		if at < 0 {
			return m, err
		}
		printf(q.out, "  %s\n", failure(err))
		if *asked[at].into, err = q.ask(asked[at].prompt, ""); err != nil {
			return m, err
		}
	}
}

// business asks what the business has no default for, offering the Admin's
// own email as the one email is from, and checks the answers as saving them
// would.
func (q *questions) business(store *settings.Service, email string) (map[string]string, error) {
	printf(q.out, "\nYour business. Who the invoices are from, shown on every invoice, receipt and email.\n")
	general := store.Current().General
	type question struct{ name, prompt, otherwise string }
	asked := []question{
		{"business_name", "Business name", general.BusinessName},
		{"billing_email", "Billing email", email},
		{"time_zone", "Time zone, such as America/New_York", general.TimeZone},
		{"currency", "Currency every customer is billed in", general.Currency},
	}
	answers := map[string]string{}
	for _, a := range asked {
		answer, err := q.ask(a.prompt, a.otherwise)
		if err != nil {
			return nil, err
		}
		answers[a.name] = answer
	}
	answers["currency"] = strings.ToUpper(answers["currency"])
	for {
		_, err := store.Preview(settings.Edit{Section: settings.SectionGeneral, Actor: audit.System, Values: rawValues(answers)})
		if err == nil {
			return answers, nil
		}
		setting := refusedField(err, "setting")
		at := slices.IndexFunc(asked, func(a question) bool { return a.name == setting })
		if at < 0 {
			return nil, err
		}
		printf(q.out, "  %s\n", failure(err))
		answer, err := q.ask(asked[at].prompt, "")
		if err != nil {
			return nil, err
		}
		if setting == "currency" {
			answer = strings.ToUpper(answer)
		}
		answers[setting] = answer
	}
}

// refusedField is the field or setting an answer was refused for, from the
// refusal's details; "" when it names none.
func refusedField(err error, key string) string {
	if e, ok := apierr.As(err); ok {
		if name, ok := e.Details[key].(string); ok {
			return name
		}
	}
	return ""
}

// rawValues are answers as a settings edit takes them.
func rawValues(answers map[string]string) map[string]json.RawMessage {
	out := make(map[string]json.RawMessage, len(answers))
	for name, answer := range answers {
		b, _ := json.Marshal(answer) //nolint:errchkjson // a string always encodes
		out[name] = b
	}
	return out
}
