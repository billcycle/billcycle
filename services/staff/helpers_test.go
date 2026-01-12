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
	"encoding/json"
	"errors"
	"sync"
	"testing"
	"time"

	"gorm.io/gorm"

	"github.com/billcycle/billcycle/apierr"
	"github.com/billcycle/billcycle/migrations"
	"github.com/billcycle/billcycle/models"
	"github.com/billcycle/billcycle/services/staff/password"
	"github.com/billcycle/billcycle/testsupport"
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

func openDB(t *testing.T) *gorm.DB {
	t.Helper()
	gdb := testsupport.OpenDB(t)
	if err := migrations.Run(gdb); err != nil {
		t.Fatal(err)
	}
	return gdb
}

func newService(gdb *gorm.DB, c *clock) *Service {
	return New(gdb, Options{Now: c.now}, testsupport.Logger())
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
