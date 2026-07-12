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

package settings

import (
	"bytes"
	"context"
	"errors"
	"image"
	"image/png"
	"strings"
	"testing"

	"gorm.io/gorm"

	"github.com/billcycle/billcycle/apierr"
	"github.com/billcycle/billcycle/models"
	"github.com/billcycle/billcycle/services/audit"
	"github.com/billcycle/billcycle/services/brand"
	"github.com/billcycle/billcycle/services/files"
	"github.com/billcycle/billcycle/testsupport"
)

// A first start carries BillCycle's pictures and its signal blue; a colour
// is kept as the kit writes one, and one that is not a colour, a file that
// is no file, and an accent too faint on light pages are refused, the last
// with the shade that would pass, as the page offers it.
func TestTheBranding(t *testing.T) {
	b := defaults().Branding
	if b != (Branding{Accent: "#2F5BFF"}) || b.Chosen() != (brand.Chosen{Accent: "#2F5BFF"}) {
		t.Errorf("first start = %+v", b)
	}
	tests := []struct {
		name    string
		change  func(*Branding)
		setting string // "" when it passes
		says    string
	}{
		{"as first start leaves it", func(*Branding) {}, "", ""},
		{"a colour typed in small letters", func(x *Branding) { x.Accent = " #197f64 " }, "", ""},
		{"no colour", func(x *Branding) { x.Accent = "" }, "accent", "The accent colour must be a colour"},
		{"a colour by its name", func(x *Branding) { x.Accent = "teal" }, "accent", "such as #2F5BFF"},
		{"three digits", func(x *Branding) { x.Accent = "#2F5" }, "accent", "six hex digits"},
		{"too faint", func(x *Branding) { x.Accent = "#20c997" }, "accent",
			"The accent colour is too faint on light pages: white on #20C997 is 2.1:1. The nearest shade that " +
				"passes is #197F64, at 4.9:1."},
		{"a logo that is no file", func(x *Branding) { x.Logo = -1 }, "logo", "The logo must be a picture"},
		{"a dark logo that is no file", func(x *Branding) { x.LogoDark = -4 }, "logo_dark", "The logo for dark"},
		{"an icon that is no file", func(x *Branding) { x.Icon = -2 }, "icon", "The icon must be"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			v := defaults()
			tt.change(&v.Branding)
			v = tidy(v)
			err := check(SectionBranding, v)
			if tt.setting == "" {
				if err != nil {
					t.Fatalf("refused: %v", err)
				}
				if !brand.Valid(v.Branding.Accent) || strings.ToUpper(v.Branding.Accent) != v.Branding.Accent {
					t.Errorf("kept as %q", v.Branding.Accent)
				}
				return
			}
			e, ok := apierr.As(err)
			if !ok || e.Code != apierr.CodeValidation || e.Details["setting"] != tt.setting ||
				!strings.Contains(e.Message, tt.says) {
				t.Fatalf("check = %v, want %s refused saying %q", err, tt.setting, tt.says)
			}
		})
	}
	if got := (Branding{Logo: 4, LogoDark: -1, Icon: 9, Accent: "#197F64"}).Chosen(); got !=
		(brand.Chosen{Logo: 4, Icon: 9, Accent: "#197F64"}) {
		t.Errorf("Chosen = %+v", got)
	}
}

// logoPNG is a PNG a logo may be.
func logoPNG(t *testing.T) []byte {
	t.Helper()
	var b bytes.Buffer
	if err := png.Encode(&b, image.NewNRGBA(image.Rect(0, 0, 400, 80))); err != nil {
		t.Fatal(err)
	}
	return b.Bytes()
}

// Saving a picture keeps the file it names, in the save's transaction; one
// uploaded for another setting, or not there, is refused beside the setting,
// and nothing is saved. Back to BillCycle's, the file stays kept.
func TestSavingAPictureKeepsItsFile(t *testing.T) {
	gdb := openDB(t)
	kept := files.New(gdb, files.Options{}, testsupport.Logger())
	s := newService(t, gdb, Options{Files: kept})
	put := func(purpose string, data []byte) uint64 {
		t.Helper()
		f, err := kept.Put(t.Context(), files.Upload{Purpose: purpose, Name: "f.png", Data: data, By: audit.System})
		if err != nil {
			t.Fatal(err)
		}
		return f.ID
	}
	logo := put(models.FileLogo, logoPNG(t))
	keptNow := func(id uint64) bool {
		t.Helper()
		f, err := kept.Info(t.Context(), id)
		if err != nil {
			t.Fatal(err)
		}
		return f.Kept
	}

	saved, err := s.Save(t.Context(), edit(SectionBranding, map[string]any{"logo": logo, "accent": "#2f5bff"}))
	if err != nil {
		t.Fatal(err)
	}
	if saved.Values.Branding.Logo != int(logo) || strings.Join(saved.Changed, ",") != "logo" || !keptNow(logo) {
		t.Errorf("saved %+v, changed %v, kept %v", saved.Values.Branding, saved.Changed, keptNow(logo))
	}
	// The brand service goes by it from the save on.
	if got := s.Brand(); got != (brand.Chosen{Logo: logo, Accent: "#2F5BFF"}) {
		t.Errorf("Brand = %+v", got)
	}

	tests := []struct {
		name    string
		values  map[string]any
		setting string
		says    string
	}{
		{"the logo as the icon", map[string]any{"icon": logo}, "icon", "uploaded for something else"},
		{"a file not there", map[string]any{"logo_dark": logo + 50}, "logo_dark", "no longer here"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			_, err := s.Save(t.Context(), edit(SectionBranding, tt.values))
			e := wantCode(t, err, apierr.CodeValidation)
			if e.Details["setting"] != tt.setting || !strings.Contains(e.Message, tt.says) {
				t.Errorf("Save = %v %v", e.Message, e.Details)
			}
		})
	}
	if got := s.Current().Branding; got.Icon != 0 || got.LogoDark != 0 {
		t.Errorf("a refused save left %+v", got)
	}

	if _, err := s.Save(t.Context(), edit(SectionBranding, map[string]any{"logo": 0})); err != nil {
		t.Fatal(err)
	}
	if s.Current().Branding.Logo != 0 || !keptNow(logo) {
		t.Error("BillCycle's logo again should leave the file kept")
	}
	if _, ok := rows(t, gdb)["branding.logo"]; ok {
		t.Error("a setting back to its default keeps its row")
	}
}

// Without the files, a picture cannot be named: the save fails as the
// server's fault, and nothing is saved. A store that fails is the same.
func TestSavingAPictureWithoutTheFiles(t *testing.T) {
	gdb := openDB(t)
	s := newService(t, gdb, Options{})
	_, err := s.Save(t.Context(), edit(SectionBranding, map[string]any{"logo": 3}))
	if err == nil || strings.Contains(err.Error(), "validation") {
		t.Errorf("Save = %v, want the server's fault", err)
	}
	broken := newService(t, gdb, Options{Files: failingKeeper{}})
	if _, err := broken.Save(t.Context(), edit(SectionBranding, map[string]any{"icon": 3})); !errors.Is(err, errKeep) {
		t.Errorf("Save = %v, want the store's failure", err)
	}
	if s.Current().Branding.Logo != 0 || broken.Current().Branding.Icon != 0 {
		t.Error("a failed save was kept")
	}
}

var errKeep = errors.New("the files could not be reached")

type failingKeeper struct{}

func (failingKeeper) Keep(context.Context, *gorm.DB, string, uint64) error { return errKeep }

// A document from the business prints who it is as Settings › General says,
// and heads with the logo Settings › Branding has chosen, none for
// BillCycle's.
func TestTheBusinessAsADocumentPrintsIt(t *testing.T) {
	v := defaults()
	v.General.BusinessName, v.General.BillingEmail, v.General.DateFormat = "Fjord Works", "billing@fjord.example", "iso"
	tests := []struct {
		name string
		logo int
		want uint64
	}{
		{"with BillCycle's logo", 0, 0},
		{"with its own", 7, 7},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			v.Branding.Logo = tt.logo
			want := models.SentBusiness{Name: "Fjord Works", Email: "billing@fjord.example", DateFormat: "iso",
				Logo: tt.want}
			if got := v.Sent(); got != want {
				t.Errorf("Sent() = %+v, want %+v", got, want)
			}
		})
	}
}
