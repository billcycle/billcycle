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

package quotes

import (
	"errors"
	"testing"
	"time"

	"gorm.io/gorm"

	"github.com/billcycle/billcycle/migrations"
	"github.com/billcycle/billcycle/models"
	"github.com/billcycle/billcycle/services/audit"
	"github.com/billcycle/billcycle/testsupport"
)

// sentDay is when the quote below was sent: the afternoon of December 8,
// 2026 in New York.
var sentDay = time.Date(2026, 12, 8, 20, 0, 0, 0, time.UTC)

// unwritten are words a template has none of.
type unwritten struct{ block string }

func (u unwritten) Block(_, _, block string, _ map[string]any) (string, error) {
	if block == u.block {
		return "", errors.New("no such block")
	}
	return "words", nil
}

// sentOne is a database with a customer and one quote sent to them, valid
// until December 31, and the service over it on clock, with words.
func sentOne(t *testing.T, clock func() time.Time, words Words) (*Service, *gorm.DB, models.Quote) {
	t.Helper()
	gdb := testsupport.OpenDB(t)
	if err := migrations.Run(gdb); err != nil {
		t.Fatal(err)
	}
	c := models.Customer{
		Slug: "kestrel-law", Name: "Kestrel Law", NameKey: "kestrel law", Email: "k@example.com",
		EmailKey: "k@example.com", Currency: "USD", Language: "en", Since: "2026-01-01", CreatedAt: sentDay,
		UpdatedAt: sentDay,
	}
	if err := gdb.Create(&c).Error; err != nil {
		t.Fatal(err)
	}
	q := models.Quote{
		Number: "QUO-2026-0001", Status: models.QuotePending, CustomerID: c.ID, Title: "Plan", IssuedOn: "2026-12-08",
		ValidUntil: "2026-12-31", Currency: "USD", SendTo: []string{"k@example.com"}, Version: 1, SentAt: &sentDay,
		CreatedAt: sentDay, UpdatedAt: sentDay,
	}
	if err := gdb.Create(&q).Error; err != nil {
		t.Fatal(err)
	}
	return New(gdb, zoned("America/New_York"), Needs{Words: words}, Options{Now: clock}, testsupport.Logger()), gdb, q
}

// A view kept by another open since the quote was read is not kept twice.
func TestAViewKeptAlready(t *testing.T) {
	s, gdb, q := sentOne(t, func() time.Time { return sentDay }, nil)
	if err := gdb.Model(&models.Quote{}).Where("id = ?", q.ID).Update("viewed_at", sentDay).Error; err != nil {
		t.Fatal(err)
	}
	if err := s.viewed(t.Context(), gdb, &q, audit.System); err != nil || q.ViewedAt != nil {
		t.Fatalf("viewed again: %v, %v", q.ViewedAt, err)
	}
	var n int64
	if err := gdb.Model(&models.Activity{}).Count(&n).Error; err != nil || n != 0 {
		t.Errorf("%d entries, %v", n, err)
	}
}

// The send window's email is refused when its template's words cannot be
// written.
func TestOutgoingWithoutWords(t *testing.T) {
	for _, block := range []string{"default_subject", "default_message"} {
		s, _, _ := sentOne(t, func() time.Time { return sentDay }, unwritten{block: block})
		if _, err := s.Outgoing(t.Context(), "QUO-2026-0001", nil); err == nil {
			t.Errorf("written without its %s", block)
		}
	}
}
