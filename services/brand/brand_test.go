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
	"image"
	"image/color"
	"image/png"
	"regexp"
	"strings"
	"testing"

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
