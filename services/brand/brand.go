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

// Package brand is how the business looks to its customers: its logo, a
// logo for dark grounds, its icon, and the accent colour of its buttons and
// links, as Settings › Branding chooses them, and BillCycle's own until it
// does.
//
// The pictures are served at /brand/, each under a name that carries the
// hash of its bytes, so that an address never shows anything but the one
// picture and may be kept for good by a browser or a webmail's proxy.
// BillCycle's logo and its Powered by line are the brand kit's PNGs, built
// into the binary; the business's own are the files kept for them
// (services/files).
package brand

import (
	"context"
	"crypto/sha256"
	_ "embed" // the brand kit's PNGs
	"encoding/hex"
	"log/slog"
	"sync"

	"github.com/billcycle/billcycle/apierr"
	"github.com/billcycle/billcycle/models"
	"github.com/billcycle/billcycle/services/files"
)

// Path is where the brand's pictures are served.
const Path = "/brand/"

// Picture is one of the brand's pictures: the address it is served at, its
// bytes, and its size in pixels, which a document needs to draw it in
// proportion.
type Picture struct {
	// Path is the root-relative address of the picture, under Path. An
	// email, read far from the server, puts the public address before it.
	Path string
	// PNG is the picture.
	PNG []byte
	// Width and Height are its size in pixels.
	Width, Height int
}

// The brand kit's PNGs of BillCycle's logo, for light grounds, and of its
// Powered by line, at the sizes the kit makes for emails and documents
// (png/billcycle-one-line-light-1200.png and
// png/billcycle-powered-by-light-600.png). Their sizes are the kit's, which
// a test holds them to.
var (
	//go:embed pictures/billcycle-one-line-light-1200.png
	logoPNG []byte
	//go:embed pictures/billcycle-powered-by-light-600.png
	poweredByPNG []byte
)

// BillCycle's pictures, as served: named the first time either is asked for,
// rather than as the server starts.
var (
	billCycleLogo = sync.OnceValue(func() Picture { return builtIn("billcycle-logo", logoPNG, 1200, 232) })
	poweredBy     = sync.OnceValue(func() Picture { return builtIn("billcycle-powered-by", poweredByPNG, 600, 74) })
)

// builtIn is a picture of the binary's own, served as what and its hash.
func builtIn(what string, data []byte, width, height int) Picture {
	sum := sha256.Sum256(data)
	return Picture{Path: Path + what + "-" + hex.EncodeToString(sum[:]) + ".png", PNG: data, Width: width, Height: height}
}

// BillCycleLogo is BillCycle's logo, which documents, emails and the portal
// carry until the business uploads its own.
func BillCycleLogo() Picture { return billCycleLogo() }

// PoweredBy is the Powered by BillCycle line, which their feet carry once the
// business's own logo heads them.
func PoweredBy() Picture { return poweredBy() }

// ProjectURL is where Powered by BillCycle leads, wherever it stands: the
// project's page on GitHub, which says what BillCycle is to a customer who
// wonders. The pages' own (frontend/src/components/PoweredBy.vue) says the
// same.
const ProjectURL = "https://github.com/billcycle/billcycle"

// Chosen is the branding as Settings › Branding has it: the files kept for
// the logo, the logo for dark grounds and the icon, 0 for none, and the
// accent colour.
type Chosen struct {
	Logo, LogoDark, Icon uint64
	Accent               string
}

// Options configure the service.
type Options struct {
	// Chosen is the branding as the settings have it now; nil is
	// BillCycle's own.
	Chosen func() Chosen
}

// Service answers the brand's pictures, and how the business looks now.
type Service struct {
	files  *files.Service
	chosen func() Chosen
	log    *slog.Logger

	// named are the pictures kept for the brand, by file ID, without their
	// bytes: a file kept is never changed, so each is read once.
	mu    sync.Mutex
	named map[uint64]Picture
}

// New returns the service, which finds the business's own pictures among
// the files kept.
func New(kept *files.Service, opts Options, log *slog.Logger) *Service {
	chosen := opts.Chosen
	if chosen == nil {
		chosen = func() Chosen { return Chosen{Accent: SignalBlue} }
	}
	return &Service{files: kept, chosen: chosen, log: log.With("component", "brand"), named: map[uint64]Picture{}}
}

// Brand is how the business looks now, as pages and emails show it: the
// addresses and sizes of its pictures, without their bytes.
type Brand struct {
	// Logo is the logo for light grounds: the business's own, or
	// BillCycle's until it uploads one.
	Logo Picture
	// LogoDark is the business's light version of its logo, for dark
	// grounds; its Path is "" for none, and a dark page shows the logo on a
	// white tile instead. It goes with the business's own logo alone.
	LogoDark Picture
	// Icon is the business's icon; its Path is "" for BillCycle's, which
	// the pages carry as they are built.
	Icon Picture
	// Own is whether the business's own logo is in use, which Powered by
	// BillCycle at the foot of pages, documents and emails follows.
	Own bool
	// PoweredBy is the Powered by BillCycle line.
	PoweredBy Picture
	// Accent is the accent colour and its partners.
	Accent Accent
}

// Default is how the business looks until it chooses otherwise: BillCycle's
// logo, in signal blue, with nothing at the foot.
func Default() Brand {
	return Brand{Logo: billCycleLogo(), PoweredBy: poweredBy(), Accent: Partners(SignalBlue)}
}

// Current is how the business looks now. A picture chosen that is no longer
// kept, which nothing ever deletes, is BillCycle's rather than a failure.
func (s *Service) Current(ctx context.Context) (Brand, error) {
	c := s.chosen()
	b := Default()
	if Valid(c.Accent) {
		b.Accent = Partners(c.Accent)
	}
	if c.Logo == 0 {
		// The light version goes with the logo it is a version of.
		c.LogoDark = 0
	}
	for _, p := range []struct {
		id  uint64
		set func(Picture)
	}{
		{c.Logo, func(p Picture) { b.Logo, b.Own = p, true }},
		{c.LogoDark, func(p Picture) { b.LogoDark = p }},
		{c.Icon, func(p Picture) { b.Icon = p }},
	} {
		if p.id == 0 {
			continue
		}
		pic, found, err := s.Kept(ctx, p.id)
		if err != nil {
			return Brand{}, err
		}
		if found {
			p.set(pic)
		}
	}
	return b, nil
}

// Kept is the brand picture kept as file id, without its bytes, and whether
// it is one: a file that is not there, or not kept for the brand, is not.
func (s *Service) Kept(ctx context.Context, id uint64) (Picture, bool, error) {
	s.mu.Lock()
	p, ok := s.named[id]
	s.mu.Unlock()
	if ok {
		return p, true, nil
	}
	f, err := s.files.Info(ctx, id)
	if ae, missing := apierr.As(err); missing && ae.Code == apierr.CodeNotFound {
		s.log.Warn("a picture the branding names is not kept; BillCycle's stands in for it", "file", id)
		return Picture{}, false, nil
	}
	if err != nil {
		return Picture{}, false, err
	}
	if !f.Kept || !models.IsBrandPicture(f.Purpose) {
		s.log.Warn("a picture the branding names is not one kept for it; BillCycle's stands in for it", "file", id)
		return Picture{}, false, nil
	}
	p = Picture{Path: Path + files.Name(f), Width: f.Width, Height: f.Height}
	s.mu.Lock()
	s.named[id] = p
	s.mu.Unlock()
	return p, true, nil
}

// LogoAt is where the business's own logo kept as file id is served, for a
// document that heads with it; "" for BillCycle's, which the pages draw as
// they are built: for 0, which a document sent before the business had a
// logo of its own keeps, for a file no longer kept for the brand, and for
// one that cannot be read just now, which is logged. A document is worth
// showing with BillCycle's logo rather than not at all.
func (s *Service) LogoAt(ctx context.Context, id uint64) string {
	if id == 0 {
		return ""
	}
	p, found, err := s.Kept(ctx, id)
	if err != nil {
		s.log.Warn("a document's logo could not be read; BillCycle's stands in for it", "file", id, "error", err)
		return ""
	}
	if !found {
		return ""
	}
	return p.Path
}

// LogoNow is where the business's own logo is served now, "" while it has
// none: what a draft heads with, as it would be sent.
func (s *Service) LogoNow(ctx context.Context) string { return s.LogoAt(ctx, s.chosen().Logo) }

// Heading is what a document drawn as a PDF heads with, for a business
// whose own logo is kept as file id, as the document names it
// (models.SentBusiness.Logo): the PNG of that logo, and the Powered by
// BillCycle line its foot then carries; or BillCycle's logo alone, for 0,
// which a document sent before the business had a logo of its own keeps,
// and for a file no longer kept for the brand.
func (s *Service) Heading(ctx context.Context, id uint64) (logo, powered []byte, err error) {
	if id == 0 {
		return billCycleLogo().PNG, nil, nil
	}
	f, err := s.files.Get(ctx, id)
	if ae, missing := apierr.As(err); missing && ae.Code == apierr.CodeNotFound {
		s.log.Warn("a document's logo is not kept; BillCycle's stands in for it", "file", id)
		return billCycleLogo().PNG, nil, nil
	}
	if err != nil {
		return nil, nil, err
	}
	if !f.Kept || !models.IsBrandPicture(f.Purpose) {
		s.log.Warn("a document's logo is not one kept for the brand; BillCycle's stands in for it", "file", id)
		return billCycleLogo().PNG, nil, nil
	}
	return f.Content, poweredBy().PNG, nil
}

// Picture is the PNG served under name at Path: one of BillCycle's, or one
// kept as the business's logo, logo for dark grounds or icon. A name that is
// neither is not found, nor is a file nothing kept, nor a proof or a
// certificate, which are served to staff alone.
func (s *Service) Picture(ctx context.Context, name string) ([]byte, error) {
	for _, p := range []Picture{billCycleLogo(), poweredBy()} {
		if Path+name == p.Path {
			return p.PNG, nil
		}
	}
	f, err := s.files.ByName(ctx, name)
	if err != nil {
		return nil, err
	}
	return f.Content, nil
}
