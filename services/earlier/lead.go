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
	"context"
	"errors"
	"fmt"

	"gorm.io/gorm"

	"github.com/billcycle/billcycle/models"
)

// Links writes a document link's address (links.Service).
type Links interface {
	URL(l models.DocumentLink) string
}

// Service finds where the earlier links an import kept lead.
type Service struct {
	db    *gorm.DB
	links Links
}

// New returns the service, which reads the earlier links from gdb and
// writes the address of the link each leads to through l.
func New(gdb *gorm.DB, l Links) *Service {
	return &Service{db: gdb, links: l}
}

// Lead is the address of the document link that target, a path with its
// query as a browser asked for it, leads to as an earlier link an import
// kept, and whether it leads to one. It leads there for as long as the
// import stands: the link opens its document for as long as links in
// emails last, and once it no longer does, the page it opens says so and
// offers a fresh one. A path BillCycle answers itself leads nowhere, as no
// import keeps one. Neither the path nor its hash is ever in an error.
func (s *Service) Lead(ctx context.Context, target string) (string, bool, error) {
	if Answered(target) {
		return "", false, nil
	}
	var kept models.EarlierLink
	err := s.db.WithContext(ctx).Where("path_hash = ?", Hash(target)).Take(&kept).Error
	switch {
	case errors.Is(err, gorm.ErrRecordNotFound):
		return "", false, nil
	case err != nil:
		return "", false, fmt.Errorf("look up an earlier link: %w", err)
	}
	var l models.DocumentLink
	err = s.db.WithContext(ctx).Take(&l, kept.LinkID).Error
	switch {
	case errors.Is(err, gorm.ErrRecordNotFound):
		return "", false, nil
	case err != nil:
		return "", false, fmt.Errorf("read the link earlier link %d leads to: %w", kept.ID, err)
	}
	return s.links.URL(l), true, nil
}
