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

package brand_test

import (
	"bytes"
	"errors"
	"image"
	"image/color"
	"image/png"
	"regexp"
	"strings"
	"testing"

	"gorm.io/gorm"

	"github.com/billcycle/billcycle/apierr"
	"github.com/billcycle/billcycle/migrations"
	"github.com/billcycle/billcycle/models"
	"github.com/billcycle/billcycle/services/audit"
	"github.com/billcycle/billcycle/services/brand"
	"github.com/billcycle/billcycle/services/files"
	"github.com/billcycle/billcycle/testsupport"
)

// BillCycle's pictures are the brand kit's, at the sizes said, and 8 bits
// deep and not interlaced, as the PDFs' writer takes them; each is served
// under its kind and the hash of its bytes.
func TestBillCyclesPictures(t *testing.T) {
	named := regexp.MustCompile(`^/brand/billcycle-(logo|powered-by)-[0-9a-f]{64}\.png$`)
	tests := []struct {
		name          string
		picture       brand.Picture
		width, height int
	}{
		{"the logo", brand.BillCycleLogo(), 1200, 232},
		{"Powered by", brand.PoweredBy(), 600, 74},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			p := tt.picture
			cfg, err := png.DecodeConfig(bytes.NewReader(p.PNG))
			if err != nil {
				t.Fatal(err)
			}
			if cfg.Width != tt.width || cfg.Height != tt.height || p.Width != tt.width || p.Height != tt.height {
				t.Errorf("%d by %d, said to be %d by %d", cfg.Width, cfg.Height, p.Width, p.Height)
			}
			if depth, interlaced := p.PNG[24], p.PNG[28]; depth != 8 || interlaced != 0 {
				t.Errorf("%d bits deep, interlaced %d", depth, interlaced)
			}
			if !named.MatchString(p.Path) {
				t.Errorf("served as %q", p.Path)
			}
		})
	}
	if brand.BillCycleLogo().Path == brand.PoweredBy().Path {
		t.Error("both are served under one name")
	}
}

// A picture is served by its name: BillCycle's from the binary, and the
// business's own once it is kept. A name of nothing, one nothing kept, and a
// proof are not found.
func TestPicture(t *testing.T) {
	gdb := testsupport.OpenDB(t)
	if err := migrations.Run(gdb); err != nil {
		t.Fatal(err)
	}
	kept := files.New(gdb, files.Options{}, testsupport.Logger())
	svc := brand.New(kept, brand.Options{}, testsupport.Logger())
	put := func(purpose string, data []byte, keep bool) *models.StoredFile {
		t.Helper()
		f, err := kept.Put(t.Context(), files.Upload{Purpose: purpose, Name: "f", Data: data, By: audit.System})
		if err != nil {
			t.Fatal(err)
		}
		if keep {
			if err := kept.Keep(t.Context(), gdb, purpose, f.ID); err != nil {
				t.Fatal(err)
			}
		}
		return f
	}
	logo := put(models.FileLogo, square(t, 400), true)
	icon := put(models.FileIcon, square(t, 64), false)
	proof := put(models.FileQuoteProof, []byte("%PDF-1.7\n"), true)
	tests := []struct {
		name  string
		asked string
		want  []byte
	}{
		{"BillCycle's logo", strings.TrimPrefix(brand.BillCycleLogo().Path, brand.Path), brand.BillCycleLogo().PNG},
		{"Powered by", strings.TrimPrefix(brand.PoweredBy().Path, brand.Path), brand.PoweredBy().PNG},
		{"the business's logo", files.Name(logo), logo.Content},
		{"an icon never kept", files.Name(icon), nil},
		{"a proof", "quote_proof-" + proof.SHA256 + ".png", nil},
		{"BillCycle's logo, misspelt", "billcycle-logo.png", nil},
		{"nothing", "", nil},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got, err := svc.Picture(t.Context(), tt.asked)
			if tt.want == nil {
				if ae, ok := apierr.As(err); !ok || ae.Code != apierr.CodeNotFound {
					t.Errorf("Picture = %d bytes, %v; want not found", len(got), err)
				}
				return
			}
			if err != nil || !bytes.Equal(got, tt.want) {
				t.Errorf("Picture = %d bytes, %v; want %d bytes", len(got), err, len(tt.want))
			}
		})
	}
}

// square is a PNG side pixels each way.
func square(t *testing.T, side int) []byte {
	t.Helper()
	img := image.NewNRGBA(image.Rect(0, 0, side, side))
	img.SetNRGBA(1, 1, color.NRGBA{R: 0x2f, G: 0x5b, B: 0xff, A: 0xff})
	var b bytes.Buffer
	if err := png.Encode(&b, img); err != nil {
		t.Fatal(err)
	}
	return b.Bytes()
}

// How the business looks is BillCycle's until it chooses otherwise: its
// own logo, with the light version of it, and its icon once they are kept,
// and its accent with the accent's partners. A light version without a
// logo, a picture no longer kept, one kept for something else and a colour
// that cannot be read stand back to BillCycle's.
// store is a database with the file store on it, and put, which uploads a
// file for purpose, keeping it when keep says, and gives its ID.
func store(t *testing.T) (*gorm.DB, *files.Service, func(purpose string, data []byte, keep bool) uint64) {
	t.Helper()
	gdb := testsupport.OpenDB(t)
	if err := migrations.Run(gdb); err != nil {
		t.Fatal(err)
	}
	kept := files.New(gdb, files.Options{}, testsupport.Logger())
	put := func(purpose string, data []byte, keep bool) uint64 {
		t.Helper()
		f, err := kept.Put(t.Context(), files.Upload{Purpose: purpose, Name: "f.png", Data: data, By: audit.System})
		if err != nil {
			t.Fatal(err)
		}
		if keep {
			if err := kept.Keep(t.Context(), gdb, purpose, f.ID); err != nil {
				t.Fatal(err)
			}
		}
		return f.ID
	}
	return gdb, kept, put
}

// Until the business chooses otherwise, it looks as BillCycle does.
func TestDefault(t *testing.T) {
	d := brand.Default()
	if d.Logo.Path != brand.BillCycleLogo().Path || d.Own || d.PoweredBy.Path != brand.PoweredBy().Path ||
		d.Accent != brand.Partners(brand.SignalBlue) || d.LogoDark.Path != "" || d.Icon.Path != "" {
		t.Errorf("Default() = %+v", d)
	}
}

func TestCurrent(t *testing.T) {
	gdb, kept, put := store(t)
	logo := put(models.FileLogo, square(t, 400), true)
	dark := put(models.FileLogoDark, square(t, 420), true)
	icon := put(models.FileIcon, square(t, 64), true)
	unkept := put(models.FileIcon, square(t, 32), false)
	proof := put(models.FileQuoteProof, []byte("%PDF-1.7\n"), true)
	own := regexp.MustCompile(`^/brand/(logo|logo_dark|icon)-[0-9a-f]{64}\.png$`)

	tests := []struct {
		name   string
		chosen *brand.Chosen
		// logo, dark and icon are whether each is the business's own.
		logo, dark, icon bool
		accent           brand.Accent
	}{
		{"nothing chosen", nil, false, false, false, brand.Partners(brand.SignalBlue)},
		{"BillCycle's, as the settings start", &brand.Chosen{Accent: brand.SignalBlue}, false, false, false,
			brand.Partners(brand.SignalBlue)},
		{"the business's own", &brand.Chosen{Logo: logo, LogoDark: dark, Icon: icon, Accent: "#197F64"}, true, true,
			true, brand.Partners("#197F64")},
		{"a light version without a logo", &brand.Chosen{LogoDark: dark, Accent: brand.SignalBlue}, false, false, false,
			brand.Partners(brand.SignalBlue)},
		{"pictures not kept for the brand", &brand.Chosen{Logo: proof, Icon: unkept, Accent: "#197F64"}, false, false,
			false, brand.Partners("#197F64")},
		{"a picture that is not there", &brand.Chosen{Logo: proof + 100, Accent: "teal"}, false, false, false,
			brand.Partners(brand.SignalBlue)},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			var opts brand.Options
			if tt.chosen != nil {
				c := *tt.chosen
				opts.Chosen = func() brand.Chosen { return c }
			}
			got, err := brand.New(kept, opts, testsupport.Logger()).Current(t.Context())
			if err != nil {
				t.Fatal(err)
			}
			if own.MatchString(got.Logo.Path) != tt.logo || got.Own != tt.logo ||
				own.MatchString(got.LogoDark.Path) != tt.dark || own.MatchString(got.Icon.Path) != tt.icon {
				t.Errorf("logo %q (own %v), light version %q, icon %q", got.Logo.Path, got.Own, got.LogoDark.Path,
					got.Icon.Path)
			}
			if !tt.logo && got.Logo.Path != brand.BillCycleLogo().Path {
				t.Errorf("logo %+v, want BillCycle's", got.Logo)
			}
			if tt.logo && (got.Logo.Width != 400 || got.Logo.Height != 400 || got.Logo.PNG != nil) {
				t.Errorf("logo %d by %d with %d bytes, want 400 by 400 without them", got.Logo.Width, got.Logo.Height,
					len(got.Logo.PNG))
			}
			if got.PoweredBy.Path != brand.PoweredBy().Path || got.Accent != tt.accent {
				t.Errorf("Powered by %q, accent %+v; want %+v", got.PoweredBy.Path, got.Accent, tt.accent)
			}
		})
	}

	// A picture is read once: a file kept is never changed.
	svc := brand.New(kept, brand.Options{Chosen: func() brand.Chosen { return brand.Chosen{Logo: logo} }},
		testsupport.Logger())
	first, err := svc.Current(t.Context())
	if err != nil {
		t.Fatal(err)
	}
	testsupport.Fail(t, gdb, testsupport.Fault{Op: testsupport.Query, Table: "stored_files"})
	again, err := svc.Current(t.Context())
	if err != nil || again.Logo.Path != first.Logo.Path {
		t.Fatalf("read again: %+v, %v", again.Logo, err)
	}
	// One not read yet, when it cannot be, fails how the business looks.
	other := brand.New(kept, brand.Options{Chosen: func() brand.Chosen { return brand.Chosen{Icon: icon} }},
		testsupport.Logger())
	if _, err := other.Current(t.Context()); !errors.Is(err, testsupport.ErrInjected) {
		t.Fatalf("Current = %v, want the failure", err)
	}
}

// A document heads with the logo it was sent with, wherever it is served,
// or with BillCycle's when that is not the business's own logo or cannot be
// read; a draft heads with the logo chosen now.
func TestLogoAt(t *testing.T) {
	gdb, kept, put := store(t)
	logo := put(models.FileLogo, square(t, 400), true)
	unkept := put(models.FileLogo, square(t, 410), false)
	proof := put(models.FileQuoteProof, []byte("%PDF-1.7\n"), true)
	own := regexp.MustCompile(`^/brand/logo-[0-9a-f]{64}\.png$`)
	svc := brand.New(kept, brand.Options{Chosen: func() brand.Chosen { return brand.Chosen{Logo: logo} }},
		testsupport.Logger())

	tests := []struct {
		name string
		id   uint64
		own  bool
	}{
		{"BillCycle's", 0, false},
		{"the business's own", logo, true},
		{"a file not kept", unkept, false},
		{"a file kept for something else", proof, false},
		{"a file that is not there", proof + 100, false},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got := svc.LogoAt(t.Context(), tt.id)
			if own.MatchString(got) != tt.own || (!tt.own && got != "") {
				t.Errorf("LogoAt(%d) = %q, want own %v", tt.id, got, tt.own)
			}
		})
	}
	if now := svc.LogoNow(t.Context()); now != svc.LogoAt(t.Context(), logo) || now == "" {
		t.Errorf("LogoNow = %q, want the logo chosen", now)
	}
	if now := brand.New(kept, brand.Options{}, testsupport.Logger()).LogoNow(t.Context()); now != "" {
		t.Errorf("LogoNow with none chosen = %q, want BillCycle's", now)
	}

	// A logo that cannot be read just now is BillCycle's, rather than no
	// document at all.
	testsupport.Fail(t, gdb, testsupport.Fault{Op: testsupport.Query, Table: "stored_files"})
	fresh := brand.New(kept, brand.Options{}, testsupport.Logger())
	if got := fresh.LogoAt(t.Context(), logo); got != "" {
		t.Errorf("LogoAt when the file cannot be read = %q, want BillCycle's", got)
	}
}

// A PDF heads with the logo the document names, with Powered by at its foot,
// or with BillCycle's logo alone when that is not the business's own; a
// logo that cannot be read fails the PDF.
func TestHeading(t *testing.T) {
	gdb, kept, put := store(t)
	logo := put(models.FileLogo, square(t, 400), true)
	unkept := put(models.FileLogo, square(t, 410), false)
	proof := put(models.FileQuoteProof, []byte("%PDF-1.7\n"), true)
	svc := brand.New(kept, brand.Options{}, testsupport.Logger())
	// The logo is kept as it was drawn again on its way in (services/files).
	own, err := kept.Get(t.Context(), logo)
	if err != nil {
		t.Fatal(err)
	}

	tests := []struct {
		name            string
		id              uint64
		logo, poweredBy []byte
	}{
		{"BillCycle's", 0, brand.BillCycleLogo().PNG, nil},
		{"the business's own", logo, own.Content, brand.PoweredBy().PNG},
		{"a file not kept", unkept, brand.BillCycleLogo().PNG, nil},
		{"a file kept for something else", proof, brand.BillCycleLogo().PNG, nil},
		{"a file that is not there", proof + 100, brand.BillCycleLogo().PNG, nil},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got, powered, err := svc.Heading(t.Context(), tt.id)
			if err != nil || !bytes.Equal(got, tt.logo) || !bytes.Equal(powered, tt.poweredBy) {
				t.Errorf("Heading(%d) = %d bytes, Powered by %d, %v", tt.id, len(got), len(powered), err)
			}
		})
	}
	testsupport.Fail(t, gdb, testsupport.Fault{Op: testsupport.Query, Table: "stored_files"})
	if _, _, err := svc.Heading(t.Context(), logo); !errors.Is(err, testsupport.ErrInjected) {
		t.Errorf("Heading when the file cannot be read = %v, want the failure", err)
	}
}
