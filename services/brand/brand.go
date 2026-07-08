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

// Options configure the service. There are none yet.
type Options struct{}

// Service answers the brand's pictures.
type Service struct {
	files *files.Service
	log   *slog.Logger
}

// New returns the service, which finds the business's own pictures among
// the files kept.
func New(kept *files.Service, _ Options, log *slog.Logger) *Service {
	return &Service{files: kept, log: log.With("component", "brand")}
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
