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

package api_test

import (
	"bytes"
	"image"
	"image/png"
	"net/http"
	"strings"
	"testing"

	"github.com/gin-gonic/gin"

	"github.com/billcycle/billcycle/api"
	"github.com/billcycle/billcycle/config"
	"github.com/billcycle/billcycle/migrations"
	"github.com/billcycle/billcycle/models"
	"github.com/billcycle/billcycle/services/audit"
	"github.com/billcycle/billcycle/services/brand"
	"github.com/billcycle/billcycle/services/files"
	"github.com/billcycle/billcycle/testsupport"
)

// The brand's pictures are served to anyone, kept for a year, as PNGs that
// run nothing and that a page of any origin, a webmail's among them, may
// show: BillCycle's own and the business's alike. A name of nothing is a
// JSON 404, as any other address of the server's own is.
func TestTheBrandsPicturesAreServed(t *testing.T) {
	gdb := testsupport.OpenDB(t)
	if err := migrations.Run(gdb); err != nil {
		t.Fatal(err)
	}
	log := testsupport.Logger()
	kept := files.New(gdb, files.Options{}, log)
	var b bytes.Buffer
	if err := png.Encode(&b, image.NewNRGBA(image.Rect(0, 0, 480, 96))); err != nil {
		t.Fatal(err)
	}
	logo, err := kept.Put(t.Context(), files.Upload{Purpose: models.FileLogo, Name: "logo.png", Data: b.Bytes(),
		By: audit.System})
	if err != nil {
		t.Fatal(err)
	}
	if err := kept.Keep(t.Context(), gdb, models.FileLogo, logo.ID); err != nil {
		t.Fatal(err)
	}
	r := gin.New()
	api.RegisterAPI(r, api.Deps{Config: config.Load(config.Build{}), Log: log, Brand: brand.New(kept, brand.Options{}, log)})

	tests := []struct {
		name string
		path string
		want []byte
	}{
		{"BillCycle's logo", brand.BillCycleLogo().Path, brand.BillCycleLogo().PNG},
		{"Powered by", brand.PoweredBy().Path, brand.PoweredBy().PNG},
		{"the business's logo", brand.Path + files.Name(logo), logo.Content},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			rec := do(r, http.MethodGet, tt.path, "")
			if rec.Code != http.StatusOK || !bytes.Equal(rec.Body.Bytes(), tt.want) {
				t.Fatalf("GET %s = %d, %d bytes", tt.path, rec.Code, rec.Body.Len())
			}
			for header, want := range map[string]string{
				"Content-Type":                 "image/png",
				"Cache-Control":                "public, max-age=31536000, immutable",
				"X-Content-Type-Options":       "nosniff",
				"Content-Security-Policy":      "default-src 'none'; sandbox",
				"Cross-Origin-Resource-Policy": "cross-origin",
			} {
				if got := rec.Header().Get(header); got != want {
					t.Errorf("%s: %q, want %q", header, got, want)
				}
			}
			if got := rec.Header().Get("Content-Disposition"); !strings.HasPrefix(got, "inline;") {
				t.Errorf("Content-Disposition: %q", got)
			}
		})
	}
	rec := do(r, http.MethodGet, brand.Path+"logo-"+strings.Repeat("0", 64)+".png", "")
	if rec.Code != http.StatusNotFound || !strings.Contains(rec.Body.String(), `"code":"not_found"`) {
		t.Errorf("a picture of nothing = %d %s", rec.Code, rec.Body)
	}
	if rec.Header().Get("Cache-Control") == "public, max-age=31536000, immutable" {
		t.Error("a picture of nothing is kept for a year")
	}
}
