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

// Package earlier keeps working the links the system a business moved from
// emailed its customers to their invoices and quotes: an import file
// carries each one's path (earlier_links), and a browser that asks
// BillCycle for it is sent on to the document's own link, for as long as
// links last. How a path is read, and what it is kept as, is earlierpath's.
//
// An earlier path opens a document without signing in, as a document's
// link does, so it is a credential: only its hash is kept, and it is never
// logged, nor said back in a problem or on Activity.
package earlier

import (
	"context"
	"errors"
	"fmt"

	"gorm.io/gorm"

	"github.com/billcycle/billcycle/db"
	"github.com/billcycle/billcycle/models"
	"github.com/billcycle/billcycle/services/earlier/earlierpath"
)

// Links makes document links, and says where each is and whether it still
// opens its document (links.Service).
type Links interface {
	URL(l models.DocumentLink) string
	Opens(l models.DocumentLink) bool
	Make(ctx context.Context, tx *gorm.DB, kind string, doc uint64, email, name string) (models.DocumentLink, error)
}

// Service finds where the earlier links an import kept lead, and leads one
// to a fresh link once the link it led to has run out.
type Service struct {
	db    *gorm.DB
	links Links
}

// New returns the service, which reads and moves the earlier links in gdb,
// and makes and writes the addresses of the links they lead to through l.
func New(gdb *gorm.DB, l Links) *Service {
	return &Service{db: gdb, links: l}
}

// Lead is the address of the document link that target, a path with its
// query as a browser asked for it, leads to as an earlier link an import
// kept, and whether it leads to one. It leads to one for as long as the
// import stands, so that an email from years ago still opens its invoice
// or quote. The link it leads to runs out as any link in an email does,
// after the time Settings › Customer portal gives links; from then on the
// earlier link leads to a fresh one, made for the same document and the
// same person (renew). A link that has been revoked is never replaced:
// Revoke every link stops the earlier links with the rest, even those
// whose links had run out already (links.RevokeAll), and the page the
// revoked link opens says it has expired and offers a fresh one by email.
// Nothing else stops one: an earlier link belongs to its document, so it
// goes on opening it once whoever it was sent to is taken off the customer's
// people too (links.Close).
// A path BillCycle answers itself leads nowhere, as no import keeps one.
// Neither the path nor its hash is ever in an error.
func (s *Service) Lead(ctx context.Context, target string) (string, bool, error) {
	if earlierpath.Answered(target) {
		return "", false, nil
	}
	var kept models.EarlierLink
	err := s.db.WithContext(ctx).Where("path_hash = ?", earlierpath.Hash(target)).Take(&kept).Error
	switch {
	case errors.Is(err, gorm.ErrRecordNotFound):
		return "", false, nil
	case err != nil:
		return "", false, fmt.Errorf("look up an earlier link: %w", err)
	}
	l, ok, err := s.leadsTo(ctx, s.db, kept)
	if err != nil || !ok {
		return "", false, err
	}
	// Most earlier links are opened while the link they lead to still
	// opens, and that reads and writes nothing more.
	if !s.links.Opens(l) && l.RevokedAt == nil {
		if l, ok, err = s.renew(ctx, kept.ID); err != nil || !ok {
			return "", false, err
		}
	}
	return s.links.URL(l), true, nil
}

// leadsTo is the link kept leads to, read through q, and whether it is
// there: an undo of the import takes it away.
func (s *Service) leadsTo(ctx context.Context, q *gorm.DB, kept models.EarlierLink) (models.DocumentLink, bool, error) {
	var l models.DocumentLink
	err := q.WithContext(ctx).Take(&l, kept.LinkID).Error
	switch {
	case errors.Is(err, gorm.ErrRecordNotFound):
		return models.DocumentLink{}, false, nil
	case err != nil:
		return models.DocumentLink{}, false, fmt.Errorf("read the link earlier link %d leads to: %w", kept.ID, err)
	}
	return l, true, nil
}

// renew leads the earlier link with ID id to a fresh link to the document
// the link it led to opened, for the person that one was made for, in the
// transaction that makes it, and answers the link it leads to then, and
// whether the earlier link and its link are still there.
//
// The earlier link's row is locked while it is moved, and what it leads to
// is read again under the lock: a browser that opened it at the same time
// may have renewed it since the caller read it, so that the two share one
// fresh link, and Revoke every link may have revoked the link since, which
// it then goes on leading to. An undo of the import between the two may
// have taken both away.
func (s *Service) renew(ctx context.Context, id uint64) (models.DocumentLink, bool, error) {
	var (
		out   models.DocumentLink
		there bool
	)
	err := db.WithTx(ctx, s.db, db.DefaultRetries, func(tx *gorm.DB) error {
		out, there = models.DocumentLink{}, false
		var kept models.EarlierLink
		err := db.LockForUpdate(tx.WithContext(ctx)).Take(&kept, id).Error
		switch {
		case errors.Is(err, gorm.ErrRecordNotFound):
			return nil
		case err != nil:
			return fmt.Errorf("lock earlier link %d: %w", id, err)
		}
		l, ok, err := s.leadsTo(ctx, tx, kept)
		if err != nil || !ok {
			return err
		}
		there = true
		if s.links.Opens(l) || l.RevokedAt != nil {
			out = l
			return nil
		}
		if out, err = s.links.Make(ctx, tx, l.Kind, l.DocumentID, l.Email, l.Name); err != nil {
			return err
		}
		if err := tx.WithContext(ctx).Model(&models.EarlierLink{}).Where("id = ?", kept.ID).
			Update("link_id", out.ID).Error; err != nil {
			return fmt.Errorf("lead earlier link %d to a fresh link: %w", kept.ID, err)
		}
		return nil
	})
	if err != nil {
		return models.DocumentLink{}, false, err
	}
	return out, there, nil
}
