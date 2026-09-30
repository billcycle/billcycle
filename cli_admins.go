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
	"io"
	"strings"
	"text/tabwriter"
	"time"

	"gorm.io/gorm"

	"github.com/billcycle/billcycle/config"
	"github.com/billcycle/billcycle/models"
	"github.com/billcycle/billcycle/services/staff"
)

const adminsUsage = `usage: billcycle admins
         list the Admins
       billcycle admins add USERNAME --name NAME --email EMAIL
         add an Admin, with a temporary password
       billcycle admins password USERNAME
         give USERNAME a temporary password in place of their own
       billcycle admins two-step USERNAME
         reset USERNAME's two-step sign-in, for a lost phone
`

// runAdmins handles `billcycle admins`: listing the Admins, adding one,
// giving somebody a temporary password, and resetting somebody's two-step
// sign-in.
func runAdmins(ctx context.Context, args []string, _ io.Reader, stdout, stderr io.Writer) int {
	switch {
	case len(args) == 0:
		return runListAdmins(ctx, stdout, stderr)
	case args[0] == "add":
		return runAddAdmin(ctx, args[1:], stdout, stderr)
	case args[0] == "password":
		return runTemporaryPassword(ctx, args[1:], stdout, stderr)
	case args[0] == "two-step":
		return runResetTwoStep(ctx, args[1:], stdout, stderr)
	}
	printf(stderr, "%s", adminsUsage)
	return 2
}

// runListAdmins lists the Admins and whether each can sign in, for whoever is
// working out which account to let back in.
func runListAdmins(ctx context.Context, stdout, stderr io.Writer) int {
	_, gdb, closeDB, err := openDatabase(ctx)
	if err != nil {
		printf(stderr, "billcycle: %v\n", err)
		return 1
	}
	defer closeDB()
	admins, err := staff.New(gdb, staff.Options{}, quiet()).Admins(ctx)
	if err != nil {
		printf(stderr, "billcycle: %v\n", err)
		return 1
	}
	if len(admins) == 0 {
		printf(stdout, "There is no Admin yet. Add one with `billcycle admins add USERNAME --name NAME --email EMAIL`.\n")
		return 0
	}
	w := tabwriter.NewWriter(stdout, 0, 4, 2, ' ', 0)
	printf(w, "USERNAME\tNAME\tSIGNING IN\n")
	now := time.Now()
	for _, a := range admins {
		printf(w, "%s\t%s\t%s\n", a.Username, a.Name, standing(&a, now))
	}
	_ = w.Flush()
	return 0
}

// standing says whether an Admin can sign in, and what stands in the way.
func standing(a *models.Staff, now time.Time) string {
	switch {
	case a.Disabled:
		return "turned off"
	case a.LockedAt(now):
		return "locked until " + a.LockedUntil.Local().Format("15:04")
	case a.MustChoosePassword() && a.TemporaryUsedAt == nil && a.TemporaryExpiresAt != nil && now.Before(*a.TemporaryExpiresAt):
		return "has a temporary password to sign in with"
	case a.MustChoosePassword():
		return "needs a new temporary password"
	case a.PasswordHash == "":
		return "has no password"
	}
	return "can sign in"
}

// runAddAdmin handles `billcycle admins add USERNAME`, which adds an Admin
// with a temporary password: the first, or another when none can sign in.
func runAddAdmin(ctx context.Context, args []string, stdout, stderr io.Writer) int {
	// The username comes first and the flags after it, as the usage shows:
	// the flag package stops at the first argument that is not one.
	if len(args) == 0 || strings.HasPrefix(args[0], "-") {
		printf(stderr, "%s", adminsUsage)
		return 2
	}
	fs := flag.NewFlagSet("billcycle admins add", flag.ContinueOnError)
	fs.SetOutput(stderr)
	name := fs.String("name", "", "their name, as the pages show it")
	email := fs.String("email", "", "their email address")
	if err := fs.Parse(args[1:]); err != nil || fs.NArg() > 0 {
		printf(stderr, "%s", adminsUsage)
		return 2
	}

	cfg, gdb, closeDB, err := openDatabase(ctx)
	if err != nil {
		printf(stderr, "billcycle: %v\n", err)
		return 1
	}
	defer closeDB()
	people, err := staffWithSettings(ctx, cfg, gdb)
	if err != nil {
		printf(stderr, "billcycle: %v\n", err)
		return 1
	}
	added, err := people.AddAdminFromServer(ctx, staff.NewMember{Name: *name, Username: args[0], Email: *email})
	if err != nil {
		printf(stderr, "billcycle: %s\n", failure(err))
		return 1
	}
	printf(stdout, "Added %s (%s) as an Admin.\n", added.Staff.Name, added.Staff.Username)
	sayTemporary(stdout, cfg, added)
	return 0
}

// runTemporaryPassword handles `billcycle admins password USERNAME`, which
// gives an account a temporary password in place of its own, signs it out
// everywhere, lifts any lock and turns it on: the way back in for somebody
// who has lost their password, when no Admin can set one.
func runTemporaryPassword(ctx context.Context, args []string, stdout, stderr io.Writer) int {
	if len(args) != 1 || strings.TrimSpace(args[0]) == "" || strings.HasPrefix(args[0], "-") {
		printf(stderr, "%s", adminsUsage)
		return 2
	}
	cfg, gdb, closeDB, err := openDatabase(ctx)
	if err != nil {
		printf(stderr, "billcycle: %v\n", err)
		return 1
	}
	defer closeDB()
	people, err := staffWithSettings(ctx, cfg, gdb)
	if err != nil {
		printf(stderr, "billcycle: %v\n", err)
		return 1
	}
	set, err := people.TemporaryPasswordFromServer(ctx, args[0])
	if err != nil {
		printf(stderr, "billcycle: %s\n", failure(err))
		return 1
	}
	printf(stdout, "%s (%s) has a temporary password in place of their own.", set.Staff.Name, set.Staff.Username)
	switch {
	case set.SignedOut == 1:
		printf(stdout, " They were signed out of the browser they were signed in on.")
	case set.SignedOut > 1:
		printf(stdout, " They were signed out of the %d browsers they were signed in on.", set.SignedOut)
	}
	printf(stdout, "\n")
	sayTemporary(stdout, cfg, set)
	return 0
}

// runResetTwoStep handles `billcycle admins two-step USERNAME`, which resets
// an account's two-step sign-in and signs it out everywhere, as an Admin
// does on Team: the way back in for a lone Admin who has lost both their
// phone and their backup codes. They set it up again at their next sign-in.
func runResetTwoStep(ctx context.Context, args []string, stdout, stderr io.Writer) int {
	if len(args) != 1 || strings.TrimSpace(args[0]) == "" || strings.HasPrefix(args[0], "-") {
		printf(stderr, "%s", adminsUsage)
		return 2
	}
	_, gdb, closeDB, err := openDatabase(ctx)
	if err != nil {
		printf(stderr, "billcycle: %v\n", err)
		return 1
	}
	defer closeDB()
	done, err := staff.New(gdb, staff.Options{}, quiet()).TwoStepFromServer(ctx, args[0])
	if err != nil {
		printf(stderr, "billcycle: %s\n", failure(err))
		return 1
	}
	a, signedOut := done.Staff, done.SignedOut
	if !done.Reset {
		printf(stdout, "%s (%s) has not set two-step sign-in up: there is nothing to reset.\n", a.Name, a.Username)
		return 0
	}
	printf(stdout, "%s (%s) has had two-step sign-in reset, and sets it up again at their next sign-in.", a.Name,
		a.Username)
	switch {
	case signedOut == 1:
		printf(stdout, " They were signed out of the browser they were signed in on.")
	case signedOut > 1:
		printf(stdout, " They were signed out of the %d browsers they were signed in on.", signedOut)
	}
	printf(stdout, "\n")
	return 0
}

// staffWithSettings is the staff service with Settings › Staff sign-in as
// saved, so that a temporary password made here is as long as a password
// its owner could choose in its place.
func staffWithSettings(ctx context.Context, cfg config.Config, gdb *gorm.DB) (*staff.Service, error) {
	store, err := openSettings(ctx, cfg, gdb)
	if err != nil {
		return nil, err
	}
	return staff.New(gdb, staff.Options{Settings: store}, quiet()), nil
}

// sayTemporary prints a temporary password, the one time it is shown, and
// what to do with it.
func sayTemporary(stdout io.Writer, cfg config.Config, set *staff.WithTemporary) {
	printf(stdout, "\nTheir temporary password, shown this once:\n\n    %s\n\n", set.Temporary)
	printf(stdout, "It works once, within %d hours. They sign in with it at %s/admin/sign-in as %s, "+
		"and choose their own.\n", int(staff.TemporaryLifetime.Hours()), cfg.App.PublicURL, set.Staff.Username)
}
