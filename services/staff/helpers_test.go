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

package staff

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"log/slog"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"gorm.io/gorm"

	"github.com/billcycle/billcycle/apierr"
	"github.com/billcycle/billcycle/config"
	"github.com/billcycle/billcycle/migrations"
	"github.com/billcycle/billcycle/models"
	"github.com/billcycle/billcycle/services/password"
	"github.com/billcycle/billcycle/services/settings"
	"github.com/billcycle/billcycle/testsupport"
)

// The lock as first start leaves it: five wrong passwords in a row lock an
// account for fifteen minutes, and one is forgotten fifteen minutes on.
const (
	failuresToLock    = password.FailuresToLock
	lockFor           = password.LockFor
	failuresForgotten = password.FailuresForgotten
)

// The lengths Staff sign-in gives as first start leaves it: a session ends
// after an hour unused and twelve hours at most, and a reset link works for
// fifteen minutes.
const (
	sessionLasts = 12 * time.Hour
	idleAfter    = time.Hour
	resetLasts   = 15 * time.Minute
)

// The passwords of the people in these tests.
const (
	leePassword = "quiet-ledger-maple-77"
	samPassword = "harbor-lantern-26-fig"
)

// laptop and phone are the browsers people sign in from.
var (
	laptop = Client{IP: "203.0.113.24", UserAgent: "Mozilla/5.0 (Macintosh; Intel Mac OS X 15_2) AppleWebKit/605.1.15 Safari/605.1.15"}
	phone  = Client{IP: "198.51.100.40", UserAgent: "Mozilla/5.0 (iPhone; CPU iPhone OS 18_2 like Mac OS X) Mobile/15E148 Safari/604.1"}
)

// clock is the service's clock, moved by hand.
type clock struct {
	mu sync.Mutex
	t  time.Time
}

func newClock() *clock { return &clock{t: time.Date(2026, 12, 7, 9, 52, 0, 0, time.UTC)} }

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

func (c *clock) set(t time.Time) {
	c.mu.Lock()
	defer c.mu.Unlock()
	c.t = t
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

func newService(gdb *gorm.DB, c *clock) *Service {
	return New(gdb, Options{Now: c.now, Wait: noWait}, testsupport.Logger())
}

// policy is Settings › Staff sign-in as a test has it, which it may change
// as an Admin saving them would.
type policy struct {
	mu sync.Mutex
	v  settings.Values
	// stamps are who changed each setting from its default, and when, by
	// its whole name.
	stamps map[string]settings.Stamp
}

// newPolicy is the settings as first start leaves them, with change made to
// Staff sign-in.
func newPolicy(change func(*settings.SignIn)) *policy {
	v := settings.FromConfig(config.Config{})
	change(&v.SignIn)
	return &policy{v: v}
}

func (p *policy) Current() settings.Values {
	p.mu.Lock()
	defer p.mu.Unlock()
	return p.v
}

func (p *policy) Stamp(whole string) (settings.Stamp, bool) {
	p.mu.Lock()
	defer p.mu.Unlock()
	st, ok := p.stamps[whole]
	return st, ok
}

// stamp says who changed the setting whose whole name is whole, and when.
func (p *policy) stamp(whole string, st settings.Stamp) {
	p.mu.Lock()
	defer p.mu.Unlock()
	if p.stamps == nil {
		p.stamps = map[string]settings.Stamp{}
	}
	p.stamps[whole] = st
}

// set changes Staff sign-in.
func (p *policy) set(change func(*settings.SignIn)) {
	p.mu.Lock()
	defer p.mu.Unlock()
	change(&p.v.SignIn)
}

// newServiceUnder is the service going by Staff sign-in as p has it, sending
// reset links to box.
func newServiceUnder(gdb *gorm.DB, c *clock, p *policy, box *postbox) *Service {
	return New(gdb, Options{Now: c.now, Settings: p, Mailer: box, ResetURL: resetPage, Wait: noWait}, testsupport.Logger())
}

// addStaff adds somebody with a password of their own.
func addStaff(t *testing.T, gdb *gorm.DB, c *clock, username, name, role, plain string) *models.Staff {
	t.Helper()
	hash, err := password.Hash(plain)
	if err != nil {
		t.Fatal(err)
	}
	now := c.now()
	a := &models.Staff{
		Username: username, Name: name, Email: username + "@harborpine.example", Role: role,
		PasswordHash: hash, PasswordChangedAt: &now, CreatedAt: now, UpdatedAt: now,
	}
	if err := gdb.Create(a).Error; err != nil {
		t.Fatal(err)
	}
	return a
}

// setTemporary gives somebody a temporary password in place of their own, as
// an Admin setting one does, set now by Alex Rivera.
func setTemporary(t *testing.T, gdb *gorm.DB, c *clock, a *models.Staff, plain string) {
	t.Helper()
	hash, err := password.Hash(plain)
	if err != nil {
		t.Fatal(err)
	}
	now := c.now()
	expires := now.Add(TemporaryLifetime)
	if err := gdb.Model(&models.Staff{}).Where("id = ?", a.ID).Updates(map[string]any{
		"password_hash": "", "temporary_hash": hash, "temporary_set_by": "Alex Rivera",
		"temporary_set_at": now, "temporary_expires_at": expires, "temporary_used_at": nil,
	}).Error; err != nil {
		t.Fatal(err)
	}
}

func reload(t *testing.T, gdb *gorm.DB, id uint64) models.Staff {
	t.Helper()
	var a models.Staff
	if err := gdb.First(&a, id).Error; err != nil {
		t.Fatal(err)
	}
	return a
}

func sessionsOf(t *testing.T, gdb *gorm.DB, id uint64) []models.StaffSession {
	t.Helper()
	var rows []models.StaffSession
	if err := gdb.Where("staff_id = ?", id).Order("id").Find(&rows).Error; err != nil {
		t.Fatal(err)
	}
	return rows
}

// actions are the trail's entries, oldest first, as action names.
func actions(t *testing.T, gdb *gorm.DB) []models.Activity {
	t.Helper()
	var rows []models.Activity
	if err := gdb.Order("id").Find(&rows).Error; err != nil {
		t.Fatal(err)
	}
	return rows
}

func details(t *testing.T, e models.Activity) map[string]any {
	t.Helper()
	var d map[string]any
	if err := json.Unmarshal([]byte(e.Details), &d); err != nil {
		t.Fatal(err)
	}
	return d
}

// codeOf is the API code of err, or "" for none.
func codeOf(err error) apierr.Code {
	if e, ok := apierr.As(err); ok {
		return e.Code
	}
	return ""
}

// sameTime reports whether a detail is the time want.
func sameTime(v any, want time.Time) bool {
	got, ok := v.(time.Time)
	return ok && got.Equal(want)
}

// detail is one of err's details.
func detail(err error, key string) any {
	var e *apierr.Error
	if !errors.As(err, &e) {
		return nil
	}
	return e.Details[key]
}

func signIn(t *testing.T, s *Service, username, plain string, client Client) *SignedIn {
	t.Helper()
	in, err := s.SignIn(t.Context(), username, plain, client)
	if err != nil {
		t.Fatalf("sign in as %s: %v", username, err)
	}
	return in
}

// footprint is everything a change can leave of itself on an account, written
// out so that two readings compare: the account's row, the sessions it is
// signed in with, its reset links, and the length of the trail. A change that
// fails part way must leave it as it found it.
func footprint(t *testing.T, gdb *gorm.DB, id uint64) string {
	t.Helper()
	a := reload(t, gdb, id)
	var b strings.Builder
	fmt.Fprintf(&b, "%s %q <%s> %s off=%v updated %s signed in %s\n", a.Username, a.Name, a.Email, a.Role, a.Disabled,
		stamp(&a.UpdatedAt), stamp(a.LastSignInAt))
	fmt.Fprintf(&b, "reads %q, with times in %q; notices off: quotes %v, autopay %v\n", a.Language, a.TimeZone,
		a.QuoteNoticesOff, a.AutopayNoticesOff)
	fmt.Fprintf(&b, "password %q changed %s\n", a.PasswordHash, stamp(a.PasswordChangedAt))
	fmt.Fprintf(&b, "temporary %q by %q set %s expires %s used %s\n", a.TemporaryHash, a.TemporarySetBy,
		stamp(a.TemporarySetAt), stamp(a.TemporaryExpiresAt), stamp(a.TemporaryUsedAt))
	fmt.Fprintf(&b, "%d wrong, the last %s, locked until %s\n", a.FailedSignIns, stamp(a.LastFailedSignInAt), stamp(a.LockedUntil))
	for _, sess := range sessionsOf(t, gdb, id) {
		fmt.Fprintf(&b, "session %d seen %s typed %s\n", sess.ID, stamp(&sess.LastSeenAt), stamp(&sess.RecentAuthAt))
	}
	var resets []models.PasswordReset
	if err := gdb.Where("staff_id = ?", id).Order("id").Find(&resets).Error; err != nil {
		t.Fatal(err)
	}
	for _, r := range resets {
		fmt.Fprintf(&b, "reset link %d used %s\n", r.ID, stamp(r.UsedAt))
	}
	fmt.Fprintf(&b, "%d entries on the trail", len(actions(t, gdb)))
	return b.String()
}

// ptr is a pointer to v, for a value that may be left out.
func ptr[T any](v T) *T { return &v }

// stamp is a time as footprint writes it.
func stamp(t *time.Time) string {
	if t == nil {
		return "never"
	}
	return t.UTC().Format(time.RFC3339Nano)
}

// unchanged fails the test unless the account's footprint is still before.
func unchanged(t *testing.T, gdb *gorm.DB, id uint64, before string) {
	t.Helper()
	if after := footprint(t, gdb, id); after != before {
		t.Fatalf("the account changed:\nbefore\n%s\n\nafter\n%s", before, after)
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

// allTurnsTaken takes every turn to hash, as a burst of sign-ins would, so
// that a request has to wait for one.
func allTurnsTaken(s *Service) {
	full := make(chan struct{}, 1)
	full <- struct{}{}
	s.hasher = password.HasherOn(full)
}

// givenUp is the context of a request whose browser has already gone.
func givenUp(t *testing.T) context.Context {
	ctx, cancel := context.WithCancel(t.Context())
	cancel()
	return ctx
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
	name := fmt.Sprintf("staff-test:on-read:%d", hooks.Add(1))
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

// logBook keeps what a service logs, for a test of what it says.
type logBook struct {
	mu sync.Mutex
	b  strings.Builder
}

func (l *logBook) Write(p []byte) (int, error) {
	l.mu.Lock()
	defer l.mu.Unlock()
	return l.b.Write(p)
}

func (l *logBook) String() string {
	l.mu.Lock()
	defer l.mu.Unlock()
	return l.b.String()
}

// newLoggedService is newService with a log the test can read.
func newLoggedService(gdb *gorm.DB, c *clock) (*Service, *logBook) {
	book := &logBook{}
	return New(gdb, Options{Now: c.now, Wait: noWait}, slog.New(slog.NewTextHandler(book, nil))), book
}
