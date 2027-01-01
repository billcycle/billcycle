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

package files

import (
	"bytes"
	"image"
	"image/png"
	"strings"
	"testing"

	"github.com/billcycle/billcycle/apierr"
	"github.com/billcycle/billcycle/models"
)

// A picture that would come to more than the column holds is refused rather
// than cut short, and one that cannot be drawn says so: neither can arrive
// through Put, whose limits keep every picture well inside.
func TestPictureTooDetailedIsRefused(t *testing.T) {
	var b bytes.Buffer
	if err := png.Encode(&b, image.NewNRGBA(image.Rect(0, 0, 32, 32))); err != nil {
		t.Fatal(err)
	}
	f := &models.StoredFile{Purpose: models.FileIcon}
	err := picture(f, b.Bytes(), 10)
	if ae, ok := apierr.As(err); !ok || ae.Code != apierr.CodeTooLarge || f.Content != nil {
		t.Errorf("picture = %v, kept %d bytes", err, len(f.Content))
	}
}

func TestRedrawRefuses(t *testing.T) {
	tests := []struct {
		name string
		img  image.Image
		most int
		code apierr.Code
	}{
		{"more than the column holds", image.NewNRGBA(image.Rect(0, 0, 40, 40)), 10, apierr.CodeTooLarge},
		{"nothing to draw", image.NewNRGBA(image.Rect(0, 0, 0, 0)), maxKept, ""},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			out, err := redraw(tt.img, tt.most)
			if err == nil || out != nil {
				t.Fatalf("redraw = %d bytes, %v", len(out), err)
			}
			if ae, ok := apierr.As(err); ok != (tt.code != "") || (ok && ae.Code != tt.code) {
				t.Errorf("redraw = %v, want %q", err, tt.code)
			}
		})
	}
}

// A name keeps its last part, whichever way its computer divides paths, and
// loses what a name cannot hold; a long one is cut to 255 characters, its
// extension kept when it is one.
func TestCleanName(t *testing.T) {
	long := strings.Repeat("é", 300)
	tests := []struct {
		name string
		in   string
		want string
	}{
		{"a plain name", "Signed quote.pdf", "Signed quote.pdf"},
		{"a Windows path", `C:\Users\alex\Desktop\proof.eml`, "proof.eml"},
		{"a path up and out", "../../etc/passwd", "passwd"},
		{"what a name cannot hold", "a\x00b\"c<d>e|f?g*h:i.png", "abcdefghi.png"},
		{"space around it", "  logo.png\t", "logo.png"},
		{"nothing", "", "file"},
		{"a dot", ".", "file"},
		{"two dots", `..\..`, "file"},
		{"only what a name cannot hold", `"<>|`, "file"},
		{"a long name", long + ".pdf", strings.Repeat("é", 251) + ".pdf"},
		{"a long name with a long extension", "x." + long, "x." + strings.Repeat("é", 253)},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			if got := cleanName(tt.in); got != tt.want {
				t.Errorf("cleanName(%q) = %q, want %q", tt.in, got, tt.want)
			}
		})
	}
}
