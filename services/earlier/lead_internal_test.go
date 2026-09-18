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

package earlier

import (
	"bytes"
	"testing"
	"time"

	"github.com/billcycle/billcycle/config"
	"github.com/billcycle/billcycle/migrations"
	"github.com/billcycle/billcycle/models"
	"github.com/billcycle/billcycle/services/earlier/earlierpath"
	"github.com/billcycle/billcycle/services/links"
	"github.com/billcycle/billcycle/services/secrets"
	"github.com/billcycle/billcycle/services/settings"
	"github.com/billcycle/billcycle/testsupport"
)

// fixed are the business's settings as they were first.
type fixed struct{}

func (fixed) Current() settings.Values { return settings.FromConfig(config.Config{}) }

// renew reads again, under the lock, what the earlier link leads to, as
// another browser, Revoke every link or an undo of the import may have
// changed it since Lead read it: a link that opens or has been revoked is
// led to as it is, with no fresh one made, and an earlier link gone, or
// one whose link is gone, leads nowhere.
func TestRenewReadsAgain(t *testing.T) {
	gdb := testsupport.OpenDB(t)
	if err := migrations.Run(gdb); err != nil {
		t.Fatal(err)
	}
	keys, err := secrets.New(bytes.Repeat([]byte("k"), secrets.MinKeySize))
	if err != nil {
		t.Fatal(err)
	}
	now := time.Date(2026, 12, 8, 20, 0, 0, 0, time.UTC)
	ls := links.New(gdb, keys, "https://billing.northwind.example", func() time.Time { return now }, fixed{})
	s := New(gdb, ls)
	ctx := t.Context()
	opens, err := ls.Make(ctx, gdb, models.LinkInvoice, 9, "ap@copperline.example", "Dana Reyes")
	if err != nil {
		t.Fatal(err)
	}
	revoked, err := ls.Make(ctx, gdb, models.LinkQuote, 4, "ap@copperline.example", "Dana Reyes")
	if err != nil {
		t.Fatal(err)
	}
	if err := gdb.Model(&revoked).Update("revoked_at", now).Error; err != nil {
		t.Fatal(err)
	}
	rows := []models.EarlierLink{
		{ImportID: 1, PathHash: earlierpath.Hash("/opens"), LinkID: opens.ID, CreatedAt: now},
		{ImportID: 1, PathHash: earlierpath.Hash("/revoked"), LinkID: revoked.ID, CreatedAt: now},
		{ImportID: 1, PathHash: earlierpath.Hash("/gone"), LinkID: 99, CreatedAt: now},
	}
	if err := gdb.Create(&rows).Error; err != nil {
		t.Fatal(err)
	}
	for _, tt := range []struct {
		name  string
		id    uint64
		to    uint64
		there bool
	}{
		{"one whose link opens", rows[0].ID, opens.ID, true},
		{"one whose link is revoked", rows[1].ID, revoked.ID, true},
		{"one whose link is gone", rows[2].ID, 0, false},
		{"one gone", rows[2].ID + 100, 0, false},
	} {
		t.Run(tt.name, func(t *testing.T) {
			l, there, err := s.renew(ctx, tt.id)
			if err != nil || there != tt.there || l.ID != tt.to {
				t.Errorf("renew = link %d, %v, %v, want %d and %v", l.ID, there, err, tt.to, tt.there)
			}
		})
	}
	var n int64
	if err := gdb.Model(&models.DocumentLink{}).Count(&n).Error; err != nil || n != 2 {
		t.Errorf("%d links (%v), want the two made", n, err)
	}
}
