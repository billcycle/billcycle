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

// Package links makes and reads the links that open one document without
// signing in: the button in a document's email, and the link staff copy
// from its page.
//
// A link opens its document for as long as Settings › Customer portal says
// links in emails last, from when it was made: 90 days at first. The setting
// is read when the link is used, so that shortening it stops at once the
// links it no longer covers; lengthening it applies to the links made after,
// each having been made with the end it was given then.
//
// A link sent to somebody opens it only while their address reaches the
// customer: once it no longer does, the links to the customer's documents
// that were sent to it are closed, for good (Close).
//
// Whoever holds a quote's link may answer the quote by it, unless it was made
// to read the quote alone (MakeToRead).
package links

import (
	"context"
	"crypto/subtle"
	"encoding/base64"
	"errors"
	"fmt"
	"maps"
	"slices"
	"strconv"
	"strings"
	"time"

	"gorm.io/gorm"

	"github.com/billcycle/billcycle/config"
	"github.com/billcycle/billcycle/db"
	"github.com/billcycle/billcycle/models"
	"github.com/billcycle/billcycle/services/secrets"
	"github.com/billcycle/billcycle/services/settings"
	"github.com/billcycle/billcycle/utils"
)

// Settings is where the service reads how long a link opens its document
// (Settings › Customer portal).
type Settings interface {
	Current() settings.Values
}

// signed is how many bytes of its signature a link carries: 128 bits, which
// no one guesses, in 22 characters of the address.
const signed = 16

// paths are where on the site each kind of link opens its document.
var paths = map[string]string{
	models.LinkInvoice: "/i/",
	models.LinkReceipt: "/r/",
	models.LinkQuote:   "/q/",
}

// ErrNoLink is a token that names no link: one mistyped, changed, signed
// under another SECRET_KEY, or whose row is gone, even where another row has
// its ID now.
var ErrNoLink = errors.New("no link has this token")

// Service makes and reads links.
type Service struct {
	db       *gorm.DB
	secrets  *secrets.Secrets
	site     string
	now      func() time.Time
	settings Settings
}

// New returns the service. site is the address the site is reached at, with
// no trailing slash (PUBLIC_URL), now the clock, and st the business's
// settings; nil means db.Now, and the settings as first start leaves them.
func New(gdb *gorm.DB, sec *secrets.Secrets, site string, now func() time.Time, st Settings) *Service {
	if now == nil {
		now = db.Now
	}
	if st == nil {
		st = firstStart{}
	}
	return &Service{db: gdb, secrets: sec, site: site, now: now, settings: st}
}

// firstStart is the settings as first start leaves them, for a service given
// none.
type firstStart struct{}

func (firstStart) Current() settings.Values { return settings.FromConfig(config.Config{}) }

// Lasts is how long a link opens its document from when it was made, as the
// settings now have it, which the pages a link opens say.
func (s *Service) Lasts() time.Duration { return s.settings.Current().Portal.LinksFor }

// Token is what a link carries: its row's ID in base 36, then the first
// bytes of the row's signature. The same row makes the same token each time,
// so the link staff copy reads the same however often it is shown.
func (s *Service) Token(l models.DocumentLink) string {
	return strconv.FormatUint(l.ID, 36) + "-" + base64.RawURLEncoding.EncodeToString(s.signature(l))
}

// signature is l's, over its kind, its ID and its salt: so a token for an
// invoice opens no other kind of document with the same ID, and one whose
// row is gone opens no row given that ID since, as after a backup is
// restored. A row with no salt is signed by the first two alone, and goes on
// opening by the link it was sent with.
func (s *Service) signature(l models.DocumentLink) []byte {
	what := l.Kind + ":" + strconv.FormatUint(l.ID, 36)
	if l.Salt != "" {
		what += ":" + l.Salt
	}
	return s.secrets.SignLink(what)[:signed]
}

// URL is the whole address a link opens its document at.
func (s *Service) URL(l models.DocumentLink) string { return s.site + paths[l.Kind] + s.Token(l) }

// Make adds a link to the document of kind with ID doc, through tx, the
// transaction sending it, with a salt of its own. email and name are who it
// is sent to, and empty for staff's own link. It opens the document for as
// long as the settings now say links last (Lasts), from now.
func (s *Service) Make(ctx context.Context, tx *gorm.DB, kind string, doc uint64, email, name string) (models.DocumentLink, error) {
	now := s.now().UTC()
	l := models.DocumentLink{
		Kind: kind, DocumentID: doc, Email: email, Name: name,
		CreatedAt: now, ExpiresAt: now.Add(s.Lasts()), Salt: utils.NewToken(), Answers: true,
	}
	if err := tx.WithContext(ctx).Create(&l).Error; err != nil {
		return models.DocumentLink{}, fmt.Errorf("make a link to %s %d: %w", kind, doc, err)
	}
	return l, nil
}

// MakeToRead adds a link as Make does, by which the quote with ID doc is
// read and not answered (models.DocumentLink.Answers). That is written once
// the link is made, as GORM would write the column's default for a false in
// the insert, and in the same transaction, so that no such link ever
// answers.
func (s *Service) MakeToRead(ctx context.Context, tx *gorm.DB, doc uint64, email, name string) (models.DocumentLink, error) {
	l, err := s.Make(ctx, tx, models.LinkQuote, doc, email, name)
	if err != nil {
		return models.DocumentLink{}, err
	}
	if err := tx.WithContext(ctx).Model(&l).Update("answers", false).Error; err != nil {
		return models.DocumentLink{}, fmt.Errorf("keep a link to quote %d from answering it: %w", doc, err)
	}
	return l, nil
}

// Find is the link of kind that token names, whether or not it still opens
// its document: the page says which has happened. The row is read first, as
// its salt is part of what is signed, and then the signature is compared,
// in constant time. A token that names none is ErrNoLink.
func (s *Service) Find(ctx context.Context, tx *gorm.DB, kind, token string) (models.DocumentLink, error) {
	id, mac, ok := strings.Cut(token, "-")
	if !ok || id == "" || id != strings.ToLower(id) {
		return models.DocumentLink{}, ErrNoLink
	}
	n, err := strconv.ParseUint(id, 36, 64)
	if err != nil || strconv.FormatUint(n, 36) != id {
		return models.DocumentLink{}, ErrNoLink
	}
	got, err := base64.RawURLEncoding.DecodeString(mac)
	if err != nil {
		return models.DocumentLink{}, ErrNoLink
	}
	var l models.DocumentLink
	err = tx.WithContext(ctx).Where("id = ? AND kind = ?", n, kind).Take(&l).Error
	if errors.Is(err, gorm.ErrRecordNotFound) {
		return models.DocumentLink{}, ErrNoLink
	}
	if err != nil {
		return models.DocumentLink{}, fmt.Errorf("find a link: %w", err)
	}
	if subtle.ConstantTimeCompare(got, s.signature(l)) != 1 {
		return models.DocumentLink{}, ErrNoLink
	}
	return l, nil
}

// Seen records, through tx, that l opened its document now, and reports
// whether it never had before.
func (s *Service) Seen(ctx context.Context, tx *gorm.DB, l *models.DocumentLink) (bool, error) {
	now := s.now().UTC()
	first := l.FirstViewedAt == nil
	if first {
		l.FirstViewedAt = &now
	}
	l.LastViewedAt, l.Views = &now, l.Views+1
	if err := tx.WithContext(ctx).Model(l).Select("first_viewed_at", "last_viewed_at", "views").
		Updates(l).Error; err != nil {
		return false, fmt.Errorf("record that a link was opened: %w", err)
	}
	return first, nil
}

// Of are the links to the document of kind with ID doc, the oldest first.
func (s *Service) Of(ctx context.Context, tx *gorm.DB, kind string, doc uint64) ([]models.DocumentLink, error) {
	var out []models.DocumentLink
	if err := tx.WithContext(ctx).Where("kind = ? AND document_id = ?", kind, doc).Order("id").
		Find(&out).Error; err != nil {
		return nil, fmt.Errorf("list the links to %s %d: %w", kind, doc, err)
	}
	return out, nil
}

// Stops is when l stops opening its document: at the end it was made with,
// or sooner when the settings now give links less time from when it was
// made, or when it was revoked or closed, whichever comes first. A page an
// old link opens says when.
func (s *Service) Stops(l models.DocumentLink) time.Time {
	stops := l.ExpiresAt
	if by := l.CreatedAt.Add(s.Lasts()); by.Before(stops) {
		stops = by
	}
	for _, ended := range []*time.Time{l.RevokedAt, l.ClosedAt} {
		if ended != nil && ended.Before(stops) {
			stops = *ended
		}
	}
	return stops
}

// Opens reports whether l opens its document now.
func (s *Service) Opens(l models.DocumentLink) bool { return s.now().Before(s.Stops(l)) }

// RevokeAll revokes, through tx, at at, every link that might still open its
// document: each not revoked yet and made with an end still to come, whatever
// the settings now give links, so that lengthening them later opens none of
// them again, and each an earlier link leads to, even past its own end, as
// the earlier link would otherwise lead to a fresh one (services/earlier).
// Any other link already past its own end, or closed, opens nothing for
// good, and is left as it is; one an earlier link leads to still says when it
// ran out, as a link stops at the first of its end and its revoking (Stops).
// It answers how many it revoked.
//
// Staff's own links go with the rest: the document's page offers a fresh one
// to copy. Whoever opens a revoked link to an invoice or a quote is offered a
// fresh one by email, as they are once it runs out, since it no longer opens
// (Opens).
func RevokeAll(ctx context.Context, tx *gorm.DB, at time.Time) (int64, error) {
	at = at.UTC()
	led := tx.Model(&models.EarlierLink{}).Select("link_id")
	res := tx.WithContext(ctx).Model(&models.DocumentLink{}).
		Where("revoked_at IS NULL AND closed_at IS NULL AND (expires_at > ? OR id IN (?))", at, led).
		Update("revoked_at", at)
	if res.Error != nil {
		return 0, fmt.Errorf("revoke the links: %w", res.Error)
	}
	return res.RowsAffected, nil
}

// Close closes, through tx, at at, every link to a document of the customer
// with customerID, an invoice, a payment's receipt or a quote, that was sent
// to address, however either is written (utils.FoldEmail): address no longer
// reaches the customer, so what it was sent opens nothing more of theirs. A
// link that ran out or was revoked is closed with the rest, as a fresh one
// would be sent in its place otherwise.
//
// One an earlier link leads to goes on opening its document: an earlier link
// belongs to the document, whoever it was sent to, and works until every link
// is revoked (RevokeAll). It counts as sent to the address to from then on,
// which does reach the customer, as a fresh one is offered there once it is
// revoked. Staff's own links were sent to nobody, and are left as they are.
func Close(ctx context.Context, tx *gorm.DB, customerID uint64, address, to string, at time.Time) error {
	of := func(document any) *gorm.DB {
		return tx.Model(document).Select("id").Where("customer_id = ?", customerID)
	}
	theirs := tx.Where("kind = ? AND document_id IN (?)", models.LinkInvoice, of(&models.Invoice{})).
		Or("kind = ? AND document_id IN (?)", models.LinkReceipt, of(&models.Payment{})).
		Or("kind = ? AND document_id IN (?)", models.LinkQuote, of(&models.Quote{}))
	led := tx.Model(&models.EarlierLink{}).Select("link_id")
	var sent []models.DocumentLink
	if err := tx.WithContext(ctx).Select("id", "email").
		Where("closed_at IS NULL AND email <> ?", "").Where(theirs).Find(&sent).Error; err != nil {
		return fmt.Errorf("find the links sent to the address: %w", err)
	}
	// The addresses are compared here rather than by the database, as each
	// engine folds them its own way.
	key := utils.FoldEmail(address)
	var ids []uint64
	for _, l := range sent {
		if utils.FoldEmail(l.Email) == key {
			ids = append(ids, l.ID)
		}
	}
	for some := range slices.Chunk(ids, closedAtOnce) {
		if err := tx.WithContext(ctx).Model(&models.DocumentLink{}).Where("id IN ? AND id NOT IN (?)", some, led).
			Update("closed_at", at.UTC()).Error; err != nil {
			return fmt.Errorf("close the links sent to the address: %w", err)
		}
		if err := tx.WithContext(ctx).Model(&models.DocumentLink{}).Where("id IN ? AND id IN (?)", some, led).
			Updates(map[string]any{"email": to, "name": ""}).Error; err != nil {
			return fmt.Errorf("give the links earlier ones lead to another address: %w", err)
		}
	}
	return nil
}

// ClosedTo is the addresses whose links to a document Close closed, folded as
// addresses are compared (utils.FoldEmail) and read through tx: whoever was
// let go since the document was sent to them. One sent another link to it
// since, which is open, is not among them, as whoever sent that meant them to
// have it.
func ClosedTo(ctx context.Context, tx *gorm.DB, kind string, documentID uint64) (map[string]bool, error) {
	var sent []models.DocumentLink
	if err := tx.WithContext(ctx).Select("email", "closed_at").
		Where("kind = ? AND document_id = ? AND email <> ?", kind, documentID, "").Find(&sent).Error; err != nil {
		return nil, fmt.Errorf("find the closed links to %s %d: %w", kind, documentID, err)
	}
	closed, open := map[string]bool{}, map[string]bool{}
	for _, l := range sent {
		if l.ClosedAt == nil {
			open[utils.FoldEmail(l.Email)] = true
			continue
		}
		closed[utils.FoldEmail(l.Email)] = true
	}
	maps.DeleteFunc(closed, func(address string, _ bool) bool { return open[address] })
	return closed, nil
}

// closedAtOnce is how many links Close names in one statement: well within
// what every engine takes in one.
const closedAtOnce = 500

// SentTo is where a fresh link would be sent in place of l, as the page l
// opens once it has run out says it: the address l was sent to, masked
// (Mask). It is "" when none is: staff's own link was sent to nobody, and a
// closed one to an address that no longer reaches the customer.
func SentTo(l models.DocumentLink) string {
	if l.ClosedAt != nil {
		return ""
	}
	return Mask(l.Email)
}

// Mask writes an address as a page shows it to whoever holds an old link:
// enough for its owner to know it, "d•••a@harborpine.example", and too
// little for anyone else to write to. A name of one or two letters keeps
// only its first, and what is not an address is nothing.
func Mask(email string) string {
	name, domain, ok := strings.Cut(email, "@")
	if !ok || name == "" {
		return ""
	}
	r := []rune(name)
	if len(r) <= 2 {
		return string(r[0]) + "•••@" + domain
	}
	return string(r[0]) + "•••" + string(r[len(r)-1]) + "@" + domain
}
