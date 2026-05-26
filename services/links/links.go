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
package links

import (
	"context"
	"crypto/subtle"
	"encoding/base64"
	"errors"
	"fmt"
	"strconv"
	"strings"
	"time"

	"gorm.io/gorm"

	"github.com/billcycle/billcycle/db"
	"github.com/billcycle/billcycle/models"
	"github.com/billcycle/billcycle/services/secrets"
)

// Days is how long a link opens its document: 90 days from when it is made,
// as Settings › Customer portal will let the business choose.
const Days = 90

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
// under another SECRET_KEY, or whose row is gone.
var ErrNoLink = errors.New("no link has this token")

// Service makes and reads links.
type Service struct {
	db      *gorm.DB
	secrets *secrets.Secrets
	site    string
	now     func() time.Time
}

// New returns the service. site is the address the site is reached at, with
// no trailing slash (PUBLIC_URL), and now the clock; nil means db.Now.
func New(gdb *gorm.DB, sec *secrets.Secrets, site string, now func() time.Time) *Service {
	if now == nil {
		now = db.Now
	}
	return &Service{db: gdb, secrets: sec, site: site, now: now}
}

// Token is what a link carries: its row's ID in base 36, then the first
// bytes of the ID's signature, kind and all, so that a token for an invoice
// opens no other kind of document with the same ID.
func (s *Service) Token(l models.DocumentLink) string {
	id := strconv.FormatUint(l.ID, 36)
	return id + "-" + base64.RawURLEncoding.EncodeToString(s.signature(l.Kind, id))
}

func (s *Service) signature(kind, id string) []byte {
	return s.secrets.SignLink(kind + ":" + id)[:signed]
}

// URL is the whole address a link opens its document at.
func (s *Service) URL(l models.DocumentLink) string { return s.site + paths[l.Kind] + s.Token(l) }

// Make adds a link to the document of kind with ID doc, through tx, the
// transaction sending it. email and name are who it is sent to, and empty
// for staff's own link. It opens the document for Days from now.
func (s *Service) Make(ctx context.Context, tx *gorm.DB, kind string, doc uint64, email, name string) (models.DocumentLink, error) {
	now := s.now().UTC()
	l := models.DocumentLink{
		Kind: kind, DocumentID: doc, Email: email, Name: name,
		CreatedAt: now, ExpiresAt: now.AddDate(0, 0, Days),
	}
	if err := tx.WithContext(ctx).Create(&l).Error; err != nil {
		return models.DocumentLink{}, fmt.Errorf("make a link to %s %d: %w", kind, doc, err)
	}
	return l, nil
}

// Find is the link of kind that token names, whether or not it still opens
// its document: the page says which has happened. A token that names none
// is ErrNoLink.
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
	if err != nil || subtle.ConstantTimeCompare(got, s.signature(kind, id)) != 1 {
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

// Opens reports whether l opens its document now.
func (s *Service) Opens(l models.DocumentLink) bool { return l.Opens(s.now()) }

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
