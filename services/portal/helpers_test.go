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

package portal

import (
	"context"
	"encoding/base64"
	"errors"
	"fmt"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"golang.org/x/crypto/argon2"
	"gorm.io/gorm"

	"github.com/billcycle/billcycle/apierr"
	"github.com/billcycle/billcycle/config"
	"github.com/billcycle/billcycle/migrations"
	"github.com/billcycle/billcycle/models"
	billmail "github.com/billcycle/billcycle/services/mail"
	"github.com/billcycle/billcycle/services/password"
	"github.com/billcycle/billcycle/services/people"
	"github.com/billcycle/billcycle/services/settings"
	"github.com/billcycle/billcycle/testsupport"
	"github.com/billcycle/billcycle/utils"
)

// danaPassword is the password Dana Whitlock chose for Harbor & Pine Dental's
// portal, when a test has her choose one.
const danaPassword = "harbor-pine-front-desk"

// linkPage is where sign-in links open.
const linkPage = "https://billing.fjord.example/sign-in/link"

// thirtyDays is how long a device the person ticked as their own stays
// signed in, and fifteenMinutes how long a sign-in link works, as first start
// leaves the settings.
const (
	thirtyDays     = 30 * 24 * time.Hour
	fifteenMinutes = 15 * time.Minute
)

// laptop and phone are the browsers customers sign in from.
var (
	laptop = Client{IP: "203.0.113.24", UserAgent: "Mozilla/5.0 (Macintosh; Intel Mac OS X 15_2) AppleWebKit/605.1.15 Safari/605.1.15"}
	phone  = Client{IP: "198.51.100.40", UserAgent: "Mozilla/5.0 (iPhone; CPU iPhone OS 18_2 like Mac OS X) Mobile/15E148 Safari/604.1"}
)

// clock is the service's clock, moved by hand.
type clock struct {
	mu sync.Mutex
	t  time.Time
}

func newClock() *clock { return &clock{t: time.Date(2026, 12, 9, 9, 2, 0, 0, time.UTC)} }

func (c *clock) now() time.Time {
	c.mu.Lock()
	defer c.mu.Unlock()
	return c.t
}

func (c *clock) advance(d time.Duration) {
	c.mu.Lock()
	defer c.mu.Unlock()
	c.t = c.t.Add(d)
}

// postbox keeps the emails it is given to queue, or refuses them with fail.
type postbox struct {
	mu   sync.Mutex
	sent []billmail.Message
	fail error
}

func (p *postbox) Queue(_ context.Context, _ *gorm.DB, m billmail.Message) error {
	p.mu.Lock()
	defer p.mu.Unlock()
	if p.fail != nil {
		return p.fail
	}
	p.sent = append(p.sent, m)
	return nil
}

func (p *postbox) all() []billmail.Message {
	p.mu.Lock()
	defer p.mu.Unlock()
	return append([]billmail.Message(nil), p.sent...)
}

// last is the email queued last, and its link's token.
func (p *postbox) last(t *testing.T) (billmail.Message, string) {
	t.Helper()
	all := p.all()
	if len(all) == 0 {
		t.Fatal("nothing queued")
	}
	m := all[len(all)-1]
	link, _ := m.Params["link"].(string)
	_, token, ok := strings.Cut(link, "#")
	if !ok || token == "" {
		t.Fatalf("no token in %q", link)
	}
	return m, token
}

// waits is a wait that notes how long it was asked for, and is over at once,
// or as gone says: no test waits for an answer (utils.Evenly).
type waits struct {
	asked []time.Duration
	gone  error
}

func (w *waits) wait(_ context.Context, d time.Duration) error {
	w.asked = append(w.asked, d)
	return w.gone
}

// noWait is a wait that is over at once.
func noWait(context.Context, time.Duration) error { return nil }

func openDB(t *testing.T) *gorm.DB {
	t.Helper()
	gdb := testsupport.OpenDB(t)
	if err := migrations.Run(gdb); err != nil {
		t.Fatal(err)
	}
	return gdb
}

func newService(gdb *gorm.DB, c *clock, box *postbox) *Service {
	return newServiceWith(gdb, c, box, nil)
}

// newServiceWith is newService with the settings r has, or as first start
// leaves them for nil.
func newServiceWith(gdb *gorm.DB, c *clock, box *postbox, r *rules) *Service {
	opts := Options{Now: c.now, LinkURL: linkPage, Wait: noWait}
	if box != nil {
		opts.Mailer = box
	}
	if r != nil {
		opts.Settings = r
	}
	return New(gdb, opts, testsupport.Logger())
}

// rules are the settings as a test sets them, read as the service reads the
// business's.
type rules struct {
	mu sync.Mutex
	v  settings.Values
}

// newRules are the settings as first start leaves them.
func newRules() *rules { return &rules{v: settings.FromConfig(config.Config{})} }

func (r *rules) Current() settings.Values {
	r.mu.Lock()
	defer r.mu.Unlock()
	return r.v
}

// set changes Settings › Customer portal, as saving it would.
func (r *rules) set(change func(p *settings.Portal)) {
	r.mu.Lock()
	defer r.mu.Unlock()
	change(&r.v.Portal)
}

// addCustomer adds a customer whose contact is contact, at email, and makes
// the contact one of its people, as staff's form does.
func addCustomer(t *testing.T, gdb *gorm.DB, c *clock, name, contact, email string) *models.Customer {
	t.Helper()
	now := c.now()
	cust := &models.Customer{
		Slug: utils.Slug(name, "customer"), Name: name, NameKey: utils.FoldName(name), Contact: contact,
		Email: email, EmailKey: utils.FoldEmail(email), SendTo: []string{email}, Country: "US", TermsDays: 15,
		Currency: "USD", Language: "en", Since: now.Format(time.DateOnly), AddedBy: "Sam Ortiz",
		CreatedAt: now, UpdatedAt: now,
	}
	if err := gdb.Create(cust).Error; err != nil {
		t.Fatal(err)
	}
	if err := people.SetContact(t.Context(), gdb, cust, "Sam Ortiz", now); err != nil {
		t.Fatal(err)
	}
	return cust
}

// join adds the person at email, made with name when there is none, to a
// customer's people as role, as staff do, and returns them.
func join(t *testing.T, gdb *gorm.DB, c *clock, cust *models.Customer, name, email, role string) *models.Person {
	t.Helper()
	p, err := people.Make(t.Context(), gdb, name, email, c.now())
	if err != nil {
		t.Fatal(err)
	}
	if _, err := people.Join(t.Context(), gdb, cust.ID, p, role, false, "Sam Ortiz", c.now()); err != nil {
		t.Fatal(err)
	}
	return p
}

// withNobody takes every person out of a customer, as a customer with no
// address has nobody: there is nobody to sign in for them, or to send to.
func withNobody(t *testing.T, gdb *gorm.DB, cust *models.Customer) {
	t.Helper()
	if err := gdb.Where("customer_id = ?", cust.ID).Delete(&models.Membership{}).Error; err != nil {
		t.Fatal(err)
	}
}

// placeOf is the place of a customer's contact there, as the database has
// it, or nothing when the customer has no contact among its people.
func placeOf(t *testing.T, gdb *gorm.DB, cust *models.Customer) models.Membership {
	t.Helper()
	var m models.Membership
	if err := gdb.Where("customer_id = ? AND contact = ?", cust.ID, true).Limit(1).Find(&m).Error; err != nil {
		t.Fatal(err)
	}
	return m
}

// personAt is the person at email, as the database has them.
func personAt(t *testing.T, gdb *gorm.DB, email string) models.Person {
	t.Helper()
	var p models.Person
	if err := gdb.Where("email_key = ?", utils.FoldEmail(email)).First(&p).Error; err != nil {
		t.Fatal(err)
	}
	return p
}

// harbor is Harbor & Pine Dental, whose contact is Dana Whitlock.
func harbor(t *testing.T, gdb *gorm.DB, c *clock) *models.Customer {
	t.Helper()
	return addCustomer(t, gdb, c, "Harbor & Pine Dental", "Dana Whitlock", "office@harborpine.example")
}

// choosePassword gives a customer's contact a password, as Signing in will.
func choosePassword(t *testing.T, gdb *gorm.DB, c *clock, cust *models.Customer, plain string) {
	t.Helper()
	hash, err := password.Hash(plain)
	if err != nil {
		t.Fatal(err)
	}
	if err := gdb.Model(&models.Person{}).Where("email_key = ?", cust.EmailKey).
		Updates(map[string]any{"password_hash": hash, "password_at": c.now()}).Error; err != nil {
		t.Fatal(err)
	}
}

// archive archives a customer, as staff do.
func archive(t *testing.T, gdb *gorm.DB, c *clock, cust *models.Customer) {
	t.Helper()
	if err := gdb.Model(&models.Customer{}).Where("id = ?", cust.ID).Update("archived_at", c.now()).Error; err != nil {
		t.Fatal(err)
	}
}

func reload(t *testing.T, gdb *gorm.DB, id uint64) models.Customer {
	t.Helper()
	var c models.Customer
	if err := gdb.First(&c, id).Error; err != nil {
		t.Fatal(err)
	}
	return c
}

func sessionsOf(t *testing.T, gdb *gorm.DB, id uint64) []models.PortalSession {
	t.Helper()
	var rows []models.PortalSession
	if err := gdb.Where("customer_id = ?", id).Order("id").Find(&rows).Error; err != nil {
		t.Fatal(err)
	}
	return rows
}

func linksOf(t *testing.T, gdb *gorm.DB, id uint64) []models.SignInLink {
	t.Helper()
	var rows []models.SignInLink
	if err := gdb.Where("customer_id = ?", id).Order("id").Find(&rows).Error; err != nil {
		t.Fatal(err)
	}
	return rows
}

// codeOf is the API code of err, or "" for none.
func codeOf(err error) apierr.Code {
	if e, ok := apierr.As(err); ok {
		return e.Code
	}
	return ""
}

// detail is one of err's details.
func detail(err error, key string) any {
	var e *apierr.Error
	if !errors.As(err, &e) {
		return nil
	}
	return e.Details[key]
}

// footprint is everything signing in can leave of itself on a customer and
// its contact, written out so that two readings compare: the person's
// password, lock and last sign-in, their visit and invitation, the
// sessions, and the links. A sign-in that fails part way must leave it as
// it found it.
func footprint(t *testing.T, gdb *gorm.DB, id uint64) string {
	t.Helper()
	c := reload(t, gdb, id)
	p := personAt(t, gdb, c.Email)
	m := placeOf(t, gdb, &c)
	var b strings.Builder
	fmt.Fprintf(&b, "password %q set %s\n", p.PasswordHash, stamp(p.PasswordAt))
	fmt.Fprintf(&b, "%d wrong, the last %s, locked until %s, signed in %s\n", p.FailedSignIns, stamp(p.FailedAt),
		stamp(p.LockedUntil), stamp(p.SignedInAt))
	fmt.Fprintf(&b, "visited %s, invited %s\n", stamp(m.VisitedAt), stamp(m.InvitedAt))
	for _, sess := range sessionsOf(t, gdb, id) {
		fmt.Fprintf(&b, "session %d seen %s ends %s\n", sess.ID, stamp(&sess.LastSeenAt), stamp(&sess.ExpiresAt))
	}
	for _, l := range linksOf(t, gdb, id) {
		fmt.Fprintf(&b, "link %d used %s\n", l.ID, stamp(l.UsedAt))
	}
	return b.String()
}

// stamp is a time as footprint writes it.
func stamp(t *time.Time) string {
	if t == nil {
		return "never"
	}
	return t.UTC().Format(time.RFC3339Nano)
}

// unchanged fails the test unless the customer's footprint is still before.
func unchanged(t *testing.T, gdb *gorm.DB, id uint64, before string) {
	t.Helper()
	if after := footprint(t, gdb, id); after != before {
		t.Fatalf("the customer changed:\nbefore\n%s\n\nafter\n%s", before, after)
	}
}

// whileFailing runs call with the statements f describes failing, and returns
// what call returned. The fault holds only while call runs, so that the test
// can then read what the failure left behind.
func whileFailing(t *testing.T, gdb *gorm.DB, f testsupport.Fault, call func() error) error {
	t.Helper()
	var err error
	t.Run("failing", func(t *testing.T) {
		testsupport.Fail(t, gdb, f)
		err = call()
	})
	return err
}

// askAndSignIn asks for a link to email and signs in with it.
func askAndSignIn(t *testing.T, s *Service, box *postbox, email string, client Client) *SignedIn {
	t.Helper()
	return ask(t, s, box, email, false, client)
}

// askAndKeep is askAndSignIn with "Keep me signed in on this device" ticked.
func askAndKeep(t *testing.T, s *Service, box *postbox, email string, client Client) *SignedIn {
	t.Helper()
	return ask(t, s, box, email, true, client)
}

func ask(t *testing.T, s *Service, box *postbox, email string, remember bool, client Client) *SignedIn {
	t.Helper()
	if err := s.AskLink(t.Context(), email, remember, client); err != nil {
		t.Fatalf("ask for a link to %s: %v", email, err)
	}
	_, token := box.last(t)
	in, err := s.SignInWithLink(t.Context(), token, client)
	if err != nil {
		t.Fatalf("sign in with the link to %s: %v", email, err)
	}
	return in
}

// cheapHash is a hash of plain made at less than today's cost, as an older
// BillCycle would have made it.
func cheapHash(plain string) string {
	salt := []byte("sixteen byte slt")
	key := argon2.IDKey([]byte(plain), salt, 1, 32*1024, 4, 32)
	return fmt.Sprintf("$argon2id$v=%d$m=32768,t=1,p=4$%s$%s", argon2.Version,
		base64.RawStdEncoding.EncodeToString(salt), base64.RawStdEncoding.EncodeToString(key))
}

// setHash stores a password hash on a customer's contact as it is.
func setHash(t *testing.T, gdb *gorm.DB, cust *models.Customer, hash string) {
	t.Helper()
	if err := gdb.Model(&models.Person{}).Where("email_key = ?", cust.EmailKey).Update("password_hash", hash).Error; err != nil {
		t.Fatal(err)
	}
}

// hooks numbers the hooks onRead adds, as GORM refuses two of one name.
var hooks atomic.Int64

// onRead runs fn once, at the nth statement (counted from 1) that reads
// table: just before it is sent, or just after it is read when after is set.
// It is how a test has something happen between two of a request's
// statements, as another request at the same moment might.
func onRead(t *testing.T, gdb *gorm.DB, table string, n int, after bool, fn func(tx *gorm.DB)) {
	t.Helper()
	var (
		mu   sync.Mutex
		seen int
	)
	hook := func(tx *gorm.DB) {
		if tx.Statement.Table != table {
			return
		}
		mu.Lock()
		seen++
		now := seen == n
		mu.Unlock()
		if now {
			fn(tx)
		}
	}
	name := fmt.Sprintf("portal-test:on-read:%d", hooks.Add(1))
	reads := gdb.Callback().Query()
	var err error
	if after {
		err = reads.After("gorm:query").Register(name, hook)
	} else {
		err = reads.Before("gorm:query").Register(name, hook)
	}
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = reads.Remove(name) })
}

// givenUpAfterReading is the context of a request whose browser goes once the
// request has read table n times: what it does next finds it given up.
func givenUpAfterReading(t *testing.T, gdb *gorm.DB, table string, n int) context.Context {
	t.Helper()
	ctx, cancel := context.WithCancel(t.Context())
	t.Cleanup(cancel)
	onRead(t, gdb, table, n, true, func(*gorm.DB) { cancel() })
	return ctx
}

// allTurnsTaken takes every turn to hash, as a burst of sign-ins would, so
// that a request has to wait for one.
func allTurnsTaken(s *Service) {
	full := make(chan struct{}, 1)
	full <- struct{}{}
	s.hasher = password.HasherOn(full)
}

// givenUpAfterHashing runs call with the turns to hash handed out by the
// test, one at a time. It gives the request up while the nth turn is worked
// on, or before the first when n is 0, so that the request is refused the
// turn after. It returns what call returned.
func givenUpAfterHashing(t *testing.T, s *Service, n int, call func(ctx context.Context) error) error {
	t.Helper()
	ctx, cancel := context.WithCancel(t.Context())
	defer cancel()
	// Unbuffered, a turn is taken only as the test hands it over, and given
	// back only as the test takes it back, so the request is given up between
	// the two exactly. The service has its own turns back once call returns.
	own, turns := s.hasher, make(chan struct{})
	s.hasher = password.HasherOn(turns)
	if n == 0 {
		cancel()
	}
	done := make(chan error, 1)
	go func() { done <- call(ctx) }()
	for i := range n {
		select {
		case <-turns:
		case err := <-done:
			t.Fatalf("returned %v after %d turns to hash, want %d", err, i, n)
		}
		if i == n-1 {
			cancel()
		}
		select {
		case turns <- struct{}{}:
		case err := <-done:
			t.Fatalf("returned %v holding a turn to hash", err)
		}
	}
	err := <-done
	s.hasher = own
	return err
}

// changedWhileChecking runs call with the turns to hash handed out by the
// test, one at a time, and runs change while the first is worked on, as
// another request might change what call checks a password against: once
// the request has read it, and before it reads it again, in a transaction,
// to act. A change from another connection could come no later on SQLite,
// where a transaction holds the database's one write lock from its start
// (config's DSN), and the change would wait for it to end. It returns what
// call returned.
func changedWhileChecking(t *testing.T, s *Service, change func(), call func() error) error {
	t.Helper()
	// Unbuffered, as givenUpAfterHashing's, so that the request holds its
	// first turn while change runs.
	own, turns := s.hasher, make(chan struct{})
	s.hasher = password.HasherOn(turns)
	done := make(chan error, 1)
	go func() { done <- call() }()
	for i := 0; ; i++ {
		select {
		case <-turns:
		case err := <-done:
			if i == 0 {
				t.Fatalf("returned %v before checking a password", err)
			}
			s.hasher = own
			return err
		}
		if i == 0 {
			change()
		}
		select {
		case turns <- struct{}{}:
		case err := <-done:
			t.Fatalf("returned %v holding a turn to hash", err)
		}
	}
}
