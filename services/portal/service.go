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

// Package portal signs people in to the portal for the customers they
// belong to, and keeps their sessions.
//
// A person signs in at their own address (models.Person) for a customer they
// are one of the people of (models.Membership, services/people), as each
// customer's contact is. They sign in with a link emailed to them, which
// works once, within as long as Settings › Customer portal says, fifteen
// minutes at first, and needs nothing remembered, or with a password, which
// is theirs to choose. Asking for a link answers alike, and as long after it
// was asked for, whether one was sent or not, and a wrong password alike
// whoever it was typed for, so that the sign-in page says nothing of who is
// a customer.
// Five wrong passwords in a row lock the password for fifteen minutes, as
// they lock staff's; a link still works. The password, its lock and the
// devices signed in are the person's, whichever customer they sign in for.
//
// A session on a device the person ticked as their own ("Keep me signed in
// on this device") lasts as long from when it was last used as Settings ›
// Customer portal keeps a device signed in, thirty days at first, so a
// customer who comes back now and then stays signed in, and a device left
// alone that long is signed out. One on a device nobody ticked lasts twelve
// hours from its last use, and its cookie ends with the browser, so that a
// shared or borrowed computer does not keep anybody signed in. Shortening
// the setting ends the sessions it no longer covers at once; lengthening it
// applies to each session from its next use. A session is the person's, on
// one of their customers: the one a link from staff was sent for, or else
// the first by name. An archived customer is signed in no more, and nor is a
// person who is no longer the customer's.
//
// Staff open the portal as a contact sees it with a session of its own
// kind (View), which may change nothing and lasts an hour.
package portal

import (
	"context"
	"fmt"
	"log/slog"
	"time"

	"gorm.io/gorm"

	"github.com/billcycle/billcycle/config"
	"github.com/billcycle/billcycle/db"
	"github.com/billcycle/billcycle/models"
	"github.com/billcycle/billcycle/services/audit"
	billmail "github.com/billcycle/billcycle/services/mail"
	"github.com/billcycle/billcycle/services/password"
	"github.com/billcycle/billcycle/services/ratelimit"
	"github.com/billcycle/billcycle/services/settings"
	"github.com/billcycle/billcycle/utils"
)

// The limits on sign-in links, sessions and passwords.
const (
	// linkKept is how long a link's row is kept after it runs out, so that
	// the page an old link opens can say it ran out, and to which address a
	// new one goes, rather than that it never was.
	linkKept = 7 * 24 * time.Hour
	// unremembered is how long a session on a device nobody ticked as their
	// own lasts from its last use: a working day at the most, its cookie
	// ending with the browser before that when it is closed.
	unremembered = 12 * time.Hour
	// touchEvery bounds how often a busy session's use is written: it moves
	// the session's end, and the customer's last visit, at most once a
	// minute.
	touchEvery = time.Minute

	// A person who did not get the link asks again, and nobody needs more
	// than a few in a quarter of an hour. The bounds keep the sign-in page
	// from being a way to fill somebody's inbox, or to try many addresses
	// from one network.
	linksPerAddress = 3
	linksPerNetwork = 10
	linkWindow      = 15 * time.Minute
	// failuresPerNetwork wrong passwords, or tokens that were never a
	// link's, from one network in failureWindow refuse the next unchecked,
	// whoever it is for: the lock guards one person, and this one network
	// trying many.
	failuresPerNetwork = 30
	failureWindow      = 15 * time.Minute

	// maxToken is longer than any token BillCycle makes, which is 43
	// characters: anything longer is not one, and is not worth a hash.
	maxToken = 100
	// maxEmail is the longest address a person can have.
	maxEmail = 254
)

// The trail's names for what a person does to how they sign in. Signing in
// itself is not recorded: the customer's last visit is on their page.
const (
	// ActionPasswordSet is a password chosen, where there was none or in
	// place of the one before.
	ActionPasswordSet = "portal.password_set" //nolint:gosec // an action's name, not a credential
	// ActionPasswordRemoved is a password taken away, leaving emailed links.
	ActionPasswordRemoved = "portal.password_removed" //nolint:gosec // an action's name, not a credential
	// ActionSignedOutOthers is every other session ended at once.
	ActionSignedOutOthers = "portal.signed_out_elsewhere"
)

// Mailer queues an email in the transaction of the change it is about
// (mail.Outbox).
type Mailer interface {
	Queue(ctx context.Context, tx *gorm.DB, m billmail.Message) error
}

// Settings is where the service reads Settings › Customer portal: how long
// a device stays signed in.
type Settings interface {
	Current() settings.Values
}

// Autopay says what autopay charges now (services/payments): the saved
// method it charges the invoices of each customer it charges at all, read
// through q.
type Autopay interface {
	AutopayMethodsIn(ctx context.Context, q *gorm.DB, cs ...models.Customer) (map[uint64]models.PaymentMethod, error)
}

// Options configure the service.
type Options struct {
	// Limits counts links asked for and wrong passwords by address, shared
	// with staff's sign-in so that one network trying both is counted once.
	// Nil makes one for the service alone.
	Limits *ratelimit.Memory
	// Hasher hashes and checks passwords, shared with staff's. Nil makes one
	// for the service alone.
	Hasher *password.Hasher
	// Mailer queues the sign-in links, and LinkURL is the page they open,
	// such as https://billing.example.com/sign-in/link. The token goes
	// after a "#": a fragment never leaves the browser, so it is in no
	// server's access log on the way. Without a Mailer no link can be sent.
	Mailer  Mailer
	LinkURL string
	// Settings are the business's rules for the portal. Nil keeps them as
	// first start leaves them.
	Settings Settings
	// Wait is how asking for a link waits until it is answered (AskLink);
	// nil goes by the clock.
	Wait utils.Waiter
	// Now is the clock; nil means db.Now, the time in UTC.
	Now func() time.Time
}

// Service signs customers in to the portal.
type Service struct {
	db       *gorm.DB
	settings Settings
	limits   *ratelimit.Memory
	hasher   *password.Hasher
	mailer   Mailer
	linkURL  string
	wait     utils.Waiter
	now      func() time.Time
	log      *slog.Logger
	unknown  *password.UnknownLocks
	tries    *password.Tries
	// autopay is what says what autopay charges now (AutopayWith).
	autopay Autopay
}

// AutopayWith gives the service what says what autopay charges now, which
// decides whether a customer is sent a link to turn it on
// (SendAutopayLink). main gives it once the payments are built, before the
// server takes a request: they come after the customers, whose service asks
// the portal to invite them. Without it, autopay charges nobody.
func (s *Service) AutopayWith(a Autopay) { s.autopay = a }

// New returns the service.
func New(gdb *gorm.DB, opts Options, log *slog.Logger) *Service {
	now := opts.Now
	if now == nil {
		now = db.Now
	}
	limits := opts.Limits
	if limits == nil {
		limits = ratelimit.NewMemory(now)
	}
	hasher := opts.Hasher
	if hasher == nil {
		hasher = password.NewHasher(password.HashesAtOnce)
	}
	rules := opts.Settings
	if rules == nil {
		rules = firstStart{}
	}
	wait := opts.Wait
	if wait == nil {
		wait = utils.Wait
	}
	return &Service{
		db: gdb, settings: rules, limits: limits, hasher: hasher, mailer: opts.Mailer, linkURL: opts.LinkURL,
		wait: wait, now: now,
		log: log.With("component", "portal"), unknown: password.NewUnknownLocks(),
		tries: password.NewTries(limits, "portal-password", failuresPerNetwork, failureWindow),
	}
}

// firstStart is the settings as first start leaves them, for a service given
// none.
type firstStart struct{}

func (firstStart) Current() settings.Values { return settings.FromConfig(config.Config{}) }

// rules are Settings › Customer portal as they stand now.
func (s *Service) rules() settings.Portal { return s.settings.Current().Portal }

// LinkFor is how long a sign-in link works, once, as the settings now have
// it: long enough to find the email, short enough that one left lying in an
// inbox is soon no use, as the sign-in page and the email say. An invitation
// works for InviteFor.
func (s *Service) LinkFor() time.Duration { return s.rules().LinkFor }

// Client is the browser asking.
type Client struct {
	IP        string
	UserAgent string
}

// Principal is a person signed in to the portal for a customer: who they are,
// their place at the customer whose portal is open, and that customer.
type Principal struct {
	Person models.Person
	// Member is the person's place at Customer: what they are there, and
	// what they choose to be emailed of its.
	Member   models.Membership
	Customer models.Customer
	Session  models.PortalSession
	// Renewed is whether finding the session moved its end, so that the
	// cookie is written again to last as long: written once, it would end
	// as long after signing in as the session lasts, however often it was
	// used.
	Renewed bool
}

// Actor is who the trail says did what this principal does: the person, on
// the customer's behalf.
func (p *Principal) Actor() audit.Actor { return audit.Person(p.Person, p.Customer.ID) }

// Viewing is whether this is staff viewing the portal as the contact sees
// it, which may change nothing, rather than a person signed in.
func (p *Principal) Viewing() bool { return p.Session.ViewerID != nil }

// SignedIn is a new session and the token for its cookie, and, for one
// started with a link that opens a page of the portal, that page's path
// (models.SignInLink.Opens), or "" for the overview. Choose is whether the
// person is to choose which customer to open first: signed in from the
// sign-in page, with a password or a link they asked for there, by somebody
// who may sign in for two customers or more. An invitation, or a link sent
// for a customer, opens that customer, which sent it.
type SignedIn struct {
	Principal
	Token  string
	Opens  string
	Choose bool
}

// Sweep deletes the sessions that ended unseen, and the sign-in links kept
// past their use. Nothing depends on it: a session that ended, or a link, is
// refused when it is next presented, whether or not its row is still there.
// Staff's clean-up runs it, so that Settings › Server shows one clean-up.
func (s *Service) Sweep(ctx context.Context) error {
	now := s.now()
	res := s.db.WithContext(ctx).Where("expires_at <= ?", now).Delete(&models.PortalSession{})
	if res.Error != nil {
		return fmt.Errorf("delete the portal's ended sessions: %w", res.Error)
	}
	if res.RowsAffected > 0 {
		s.log.Debug("deleted ended portal sessions", "count", res.RowsAffected)
	}
	if err := s.db.WithContext(ctx).Where("expires_at <= ?", now.Add(-linkKept)).Delete(&models.SignInLink{}).Error; err != nil {
		return fmt.Errorf("delete old sign-in links: %w", err)
	}
	return nil
}
