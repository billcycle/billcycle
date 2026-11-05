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

package links_test

import (
	"bytes"
	"encoding/base64"
	"errors"
	"strconv"
	"strings"
	"testing"
	"time"

	"gorm.io/gorm"

	"github.com/billcycle/billcycle/migrations"
	"github.com/billcycle/billcycle/models"
	"github.com/billcycle/billcycle/services/links"
	"github.com/billcycle/billcycle/services/secrets"
	"github.com/billcycle/billcycle/testsupport"
)

const site = "https://billing.example"

// at is the clock the tests read, set by each test.
type at struct{ now time.Time }

func (a *at) clock() time.Time { return a.now }

// newLinks is the service on a database of its own, with its clock, signing
// with a key filled with fill.
func newLinks(t *testing.T, fill byte) (*links.Service, *gorm.DB, *at) {
	t.Helper()
	gdb := testsupport.OpenDB(t)
	if err := migrations.Run(gdb); err != nil {
		t.Fatal(err)
	}
	clock := &at{now: time.Date(2026, 12, 8, 15, 0, 0, 0, time.UTC)}
	return links.New(gdb, mustSecrets(t, fill), site, clock.clock, nil), gdb, clock
}

// A link is made for its address and lasts 90 days; its token finds it again,
// and its URL opens it on the site.
func TestALinkIsMadeAndFound(t *testing.T) {
	svc, gdb, clock := newLinks(t, 1)
	ctx := t.Context()

	l, err := svc.Make(ctx, gdb, models.LinkInvoice, 42, "billing@harborpine.example", "Dana Whitfield")
	if err != nil {
		t.Fatal(err)
	}
	if l.ID == 0 || l.Email != "billing@harborpine.example" || l.Name != "Dana Whitfield" || !l.CreatedAt.Equal(clock.now) ||
		!l.ExpiresAt.Equal(clock.now.AddDate(0, 0, 90)) || l.IsStaffs() || svc.Lasts() != 90*24*time.Hour {
		t.Fatalf("Make = %+v, want it to the address, lasting 90 days", l)
	}
	token := svc.Token(l)
	if svc.Token(l) != token || !strings.HasPrefix(svc.URL(l), site+"/i/") || !strings.HasSuffix(svc.URL(l), token) {
		t.Fatalf("Token = %q, URL = %q: want the same token each time, opening at /i/", token, svc.URL(l))
	}
	found, err := svc.Find(ctx, gdb, models.LinkInvoice, token)
	if err != nil || found.ID != l.ID || found.DocumentID != 42 {
		t.Fatalf("Find = %+v, %v; want the link made", found, err)
	}
	if !svc.Opens(found) {
		t.Error("a link just made does not open its document")
	}
	clock.now = l.ExpiresAt
	if svc.Opens(found) {
		t.Error("a link 90 days old still opens its document")
	}

	staffs, err := svc.Make(ctx, gdb, models.LinkInvoice, 42, "", "")
	if err != nil || !staffs.IsStaffs() {
		t.Fatalf("Make for staff = %+v, %v; want staff's own link", staffs, err)
	}
	all, err := svc.Of(ctx, gdb, models.LinkInvoice, 42)
	if err != nil || len(all) != 2 || all[0].ID != l.ID || all[1].ID != staffs.ID {
		t.Fatalf("Of = %+v, %v; want both links, the oldest first", all, err)
	}
}

func mustSecrets(t *testing.T, fill byte) *secrets.Secrets {
	t.Helper()
	sec, err := secrets.New(bytes.Repeat([]byte{fill}, secrets.MinKeySize))
	if err != nil {
		t.Fatal(err)
	}
	return sec
}

// A token changed in any way, signed under another key, for another kind of
// document, or whose link is gone names no link.
func TestATokenThatNamesNoLink(t *testing.T) {
	svc, gdb, clock := newLinks(t, 1)
	ctx := t.Context()
	l, err := svc.Make(ctx, gdb, models.LinkInvoice, 7, "office@juniper.example", "")
	if err != nil {
		t.Fatal(err)
	}
	token := svc.Token(l)
	id, mac, _ := strings.Cut(token, "-")
	other := links.New(gdb, mustSecrets(t, 2), site, clock.clock, nil)
	gone := l
	gone.ID = l.ID + 1000
	flipped := []byte(mac)
	flipped[0] ^= 1

	tests := []struct {
		name, kind, token string
	}{
		{"empty", models.LinkInvoice, ""},
		{"no dash", models.LinkInvoice, id + mac},
		{"no ID", models.LinkInvoice, "-" + mac},
		{"an ID that is not base 36", models.LinkInvoice, "?!-" + mac},
		{"an ID with a zero in front", models.LinkInvoice, "0" + id + "-" + mac},
		{"a signature that is not base64", models.LinkInvoice, id + "-***"},
		{"a signature changed", models.LinkInvoice, id + "-" + string(flipped)},
		{"a signature cut short", models.LinkInvoice, id + "-" + mac[:10]},
		{"signed under another key", models.LinkInvoice, other.Token(l)},
		{"for another kind of document", "estimate", token},
		{"a link that is gone", models.LinkInvoice, svc.Token(gone)},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			if _, err := svc.Find(ctx, gdb, tt.kind, tt.token); !errors.Is(err, links.ErrNoLink) {
				t.Fatalf("Find(%q) = %v, want ErrNoLink", tt.token, err)
			}
		})
	}
	// An ID with letters in it, which base 36 writes in small letters only, so
	// that one link has one token.
	lettered := models.DocumentLink{ID: 35, Kind: models.LinkInvoice, DocumentID: 7, CreatedAt: clock.now, ExpiresAt: clock.now}
	if err := gdb.Create(&lettered).Error; err != nil {
		t.Fatal(err)
	}
	small := svc.Token(lettered)
	if got, err := svc.Find(ctx, gdb, models.LinkInvoice, small); err != nil || got.ID != 35 {
		t.Fatalf("Find(%q) = %+v, %v; want link 35", small, got, err)
	}
	capital := strings.ToUpper(small[:1]) + small[1:]
	if _, err := svc.Find(ctx, gdb, models.LinkInvoice, capital); !errors.Is(err, links.ErrNoLink) {
		t.Fatalf("Find(%q) = %v, want ErrNoLink for an ID in capitals", capital, err)
	}
}

// Each link is signed with a salt of its own, made with it, and reads the
// same each time it is written. A row with none is signed by its kind and
// its ID alone, and a row with one opens by nothing but its own signature.
func TestALinkIsSignedWithItsSalt(t *testing.T) {
	svc, gdb, clock := newLinks(t, 1)
	ctx := t.Context()
	made := func() models.DocumentLink {
		t.Helper()
		l, err := svc.Make(ctx, gdb, models.LinkInvoice, 7, "office@juniper.example", "")
		if err != nil {
			t.Fatal(err)
		}
		return l
	}
	l, other := made(), made()
	if len(l.Salt) < 32 || len(l.Salt) > 64 || l.Salt == other.Salt {
		t.Fatalf("made with the salts %q and %q, want one of its own each, of 32 to 64 characters", l.Salt, other.Salt)
	}
	kept, err := svc.Find(ctx, gdb, models.LinkInvoice, svc.Token(l))
	if err != nil || kept.Salt != l.Salt || svc.URL(kept) != svc.URL(l) {
		t.Fatalf("read back: %+v, %v; want the link written the same again", kept, err)
	}

	// unsalted is the signature of a row by its kind and its ID alone.
	unsalted := func(l models.DocumentLink) string {
		id := strconv.FormatUint(l.ID, 36)
		return id + "-" + base64.RawURLEncoding.EncodeToString(mustSecrets(t, 1).SignLink(l.Kind + ":" + id)[:16])
	}
	if _, err := svc.Find(ctx, gdb, models.LinkInvoice, unsalted(l)); !errors.Is(err, links.ErrNoLink) {
		t.Errorf("found by its ID's signature alone: %v, want ErrNoLink", err)
	}
	bare := models.DocumentLink{Kind: models.LinkInvoice, DocumentID: 7, CreatedAt: clock.now, ExpiresAt: clock.now}
	if err := gdb.Create(&bare).Error; err != nil {
		t.Fatal(err)
	}
	if got := svc.Token(bare); got != unsalted(bare) {
		t.Errorf("a row with no salt has the token %q, want %q", got, unsalted(bare))
	}
	if got, err := svc.Find(ctx, gdb, models.LinkInvoice, unsalted(bare)); err != nil || got.ID != bare.ID {
		t.Errorf("a row with no salt is found as %+v, %v; want it by its ID's signature", got, err)
	}
}

// A link whose row is gone opens nothing, even once another link has its ID,
// as a link made after a backup was put back can be given it. The other
// opens its own document.
func TestALinkWhoseIDIsGivenAgain(t *testing.T) {
	svc, gdb, _ := newLinks(t, 1)
	ctx := t.Context()
	lost, err := svc.Make(ctx, gdb, models.LinkInvoice, 7, "office@juniper.example", "")
	if err != nil {
		t.Fatal(err)
	}
	if err := gdb.Delete(&lost).Error; err != nil {
		t.Fatal(err)
	}
	next, err := svc.Make(ctx, gdb, models.LinkInvoice, 8, "books@cobaltcreek.example", "")
	if err != nil {
		t.Fatal(err)
	}
	if err := gdb.Model(&models.DocumentLink{}).Where("id = ?", next.ID).Update("id", lost.ID).Error; err != nil {
		t.Fatal(err)
	}
	next.ID = lost.ID
	if got, err := svc.Find(ctx, gdb, models.LinkInvoice, svc.Token(lost)); !errors.Is(err, links.ErrNoLink) {
		t.Errorf("the link that is gone found %+v, %v; want ErrNoLink", got, err)
	}
	if got, err := svc.Find(ctx, gdb, models.LinkInvoice, svc.Token(next)); err != nil || got.DocumentID != 8 {
		t.Errorf("the link that has its ID found %+v, %v; want its own document", got, err)
	}
}

// With no clock given, a link is made by the server's.
func TestTheClockIsTheServersWhenNoneIsGiven(t *testing.T) {
	_, gdb, _ := newLinks(t, 1)
	svc := links.New(gdb, mustSecrets(t, 1), site, nil, nil)
	before := time.Now().UTC()
	l, err := svc.Make(t.Context(), gdb, models.LinkInvoice, 1, "", "")
	if err != nil {
		t.Fatal(err)
	}
	if l.CreatedAt.Before(before.Add(-time.Second)) || l.CreatedAt.After(time.Now().UTC().Add(time.Second)) {
		t.Errorf("a link made by the server's clock is dated %v, want about %v", l.CreatedAt, before)
	}
}

// Opening a link counts each time and remembers the first.
func TestALinkSeen(t *testing.T) {
	svc, gdb, clock := newLinks(t, 1)
	ctx := t.Context()
	l, err := svc.Make(ctx, gdb, models.LinkInvoice, 9, "books@cobaltcreek.example", "")
	if err != nil {
		t.Fatal(err)
	}
	first := clock.now.Add(time.Hour)
	clock.now = first
	if was, err := svc.Seen(ctx, gdb, &l); err != nil || !was {
		t.Fatalf("Seen the first time = %v, %v; want it the first", was, err)
	}
	clock.now = first.Add(time.Hour)
	if was, err := svc.Seen(ctx, gdb, &l); err != nil || was {
		t.Fatalf("Seen again = %v, %v; want it not the first", was, err)
	}
	got, err := svc.Find(ctx, gdb, models.LinkInvoice, svc.Token(l))
	if err != nil || got.Views != 2 || !got.FirstViewedAt.Equal(first) || !got.LastViewedAt.Equal(clock.now) {
		t.Fatalf("the link once seen twice = %+v, %v", got, err)
	}
}

// Revoking every link stops each that might still open its document, staff's
// own among them, at once and for good: lengthening how long links last opens
// none of them again. So does one an earlier link leads to, past its own end
// or not, as its earlier link would otherwise lead to a fresh one; its page
// still says when it ran out. Any other one already past its own end, or one
// revoked before, is left as it was, and a link made after works as usual.
func TestRevokeAll(t *testing.T) {
	svc, gdb, clock := newLinks(t, 1)
	ctx := t.Context()
	link := func(kind, email string) models.DocumentLink {
		t.Helper()
		l, err := svc.Make(ctx, gdb, kind, 3, email, "")
		if err != nil {
			t.Fatal(err)
		}
		return l
	}
	old, led := link(models.LinkInvoice, "office@juniper.example"), link(models.LinkInvoice, "ap@juniper.example")
	if err := gdb.Create(&models.EarlierLink{
		ImportID: 1, PathHash: strings.Repeat("a", 64), LinkID: led.ID, CreatedAt: clock.now,
	}).Error; err != nil {
		t.Fatal(err)
	}
	clock.now = clock.now.Add(100 * 24 * time.Hour)
	sent, staffs := link(models.LinkInvoice, "office@juniper.example"), link(models.LinkInvoice, "")
	quote := link(models.LinkQuote, "office@juniper.example")
	earlier := clock.now.Add(-time.Minute)
	if err := gdb.Model(&quote).Update("revoked_at", earlier).Error; err != nil {
		t.Fatal(err)
	}
	clock.now = clock.now.Add(time.Hour)

	n, err := links.RevokeAll(ctx, gdb, clock.now)
	if err != nil || n != 3 {
		t.Fatalf("RevokeAll = %d, %v, want the two that still opened and the one an earlier link leads to", n, err)
	}
	read := func(l models.DocumentLink) models.DocumentLink {
		t.Helper()
		var got models.DocumentLink
		if err := gdb.Take(&got, l.ID).Error; err != nil {
			t.Fatal(err)
		}
		return got
	}
	for _, l := range []models.DocumentLink{sent, staffs} {
		got := read(l)
		if got.RevokedAt == nil || !got.RevokedAt.Equal(clock.now) || svc.Opens(got) || !svc.Stops(got).Equal(clock.now) {
			t.Errorf("link %d: revoked at %v, opens %v, want revoked now", l.ID, got.RevokedAt, svc.Opens(got))
		}
	}
	if got := read(old); got.RevokedAt != nil {
		t.Errorf("the link that ran out was revoked at %v", got.RevokedAt)
	}
	if got := read(led); got.RevokedAt == nil || !got.RevokedAt.Equal(clock.now) || !svc.Stops(got).Equal(got.ExpiresAt) {
		t.Errorf("the link an earlier link leads to is revoked at %v and stops at %v, want revoked now, stopping at "+
			"its end, %v", got.RevokedAt, svc.Stops(got), got.ExpiresAt)
	}
	if got := read(quote); got.RevokedAt == nil || !got.RevokedAt.Equal(earlier) {
		t.Errorf("the link revoked before is revoked at %v, want %v", got.RevokedAt, earlier)
	}
	if fresh := link(models.LinkReceipt, "office@juniper.example"); !svc.Opens(fresh) {
		t.Errorf("a link made after does not open")
	}
	if n, err := links.RevokeAll(ctx, gdb, clock.now); err != nil || n != 1 {
		t.Errorf("revoked again: %d, %v, want the one made after", n, err)
	}
}

// What fails in the database is an error naming what was being done.
func TestLinksWhenTheDatabaseFails(t *testing.T) {
	svc, gdb, _ := newLinks(t, 1)
	ctx := t.Context()
	l, err := svc.Make(ctx, gdb, models.LinkInvoice, 3, "office@juniper.example", "")
	if err != nil {
		t.Fatal(err)
	}
	token := svc.Token(l)
	tests := []struct {
		name  string
		fault testsupport.Fault
		run   func() error
		says  string
	}{
		{"making", testsupport.Fault{Op: testsupport.Create, Table: "document_links"},
			func() error { _, err := svc.Make(ctx, gdb, models.LinkInvoice, 3, "x@y.example", ""); return err },
			"make a link to invoice 3"},
		{"finding", testsupport.Fault{Op: testsupport.Query, Table: "document_links"},
			func() error { _, err := svc.Find(ctx, gdb, models.LinkInvoice, token); return err }, "find a link"},
		{"seeing", testsupport.Fault{Op: testsupport.Update, Table: "document_links"},
			func() error { _, err := svc.Seen(ctx, gdb, &l); return err }, "record that a link was opened"},
		{"listing", testsupport.Fault{Op: testsupport.Query, Table: "document_links"},
			func() error { _, err := svc.Of(ctx, gdb, models.LinkInvoice, 3); return err }, "list the links to invoice 3"},
		{"revoking", testsupport.Fault{Op: testsupport.Update, Table: "document_links"},
			func() error { _, err := links.RevokeAll(ctx, gdb, time.Now()); return err }, "revoke the links"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			testsupport.Fail(t, gdb, tt.fault)
			if err := tt.run(); !errors.Is(err, testsupport.ErrInjected) || !strings.Contains(err.Error(), tt.says) {
				t.Fatalf("err = %v, want the failure, saying %q", err, tt.says)
			}
		})
	}
}

func TestMask(t *testing.T) {
	tests := []struct{ email, want string }{
		{"dana@harborpine.example", "d•••a@harborpine.example"},
		{"jo@kestrellaw.example", "j•••@kestrellaw.example"},
		{"x@juniper.example", "x•••@juniper.example"},
		{"élodie@boreal.example", "é•••e@boreal.example"},
		{"", ""},
		{"not an address", ""},
		{"@harborpine.example", ""},
	}
	for _, tt := range tests {
		t.Run(tt.email, func(t *testing.T) {
			if got := links.Mask(tt.email); got != tt.want {
				t.Errorf("Mask(%q) = %q, want %q", tt.email, got, tt.want)
			}
		})
	}
}
