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

package documents

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"image"
	colour "image/color"
	"image/png"
	"reflect"
	"regexp"
	"slices"
	"strings"
	"testing"

	"github.com/billcycle/billcycle/models"
)

// pngOf is a PNG w by h pixels.
func pngOf(t *testing.T, w, h int) []byte {
	t.Helper()
	img := image.NewNRGBA(image.Rect(0, 0, w, h))
	img.SetNRGBA(0, 0, colour.NRGBA{R: 0x1f, G: 0x6f, B: 0x5c, A: 0xff})
	var b bytes.Buffer
	if err := png.Encode(&b, img); err != nil {
		t.Fatal(err)
	}
	return b.Bytes()
}

// The logo heads who a document is from, 30 pixels tall and as wide as that
// makes it, or drawn into a box 320 wide when that is wider, against its
// left and centred down it; who it is from starts 12 pixels under it. What
// is not a PNG is not drawn, and nothing moves for it.
func TestTheLogoHeadsWhoItIsFrom(t *testing.T) {
	plain := laidOut(t, sample(models.InvoiceDue), stamped)[0]
	seller := at(t, plain, "Larkspur Studio")
	tests := []struct {
		name string
		logo []byte
		want []pictureMark
	}{
		{"none", nil, nil},
		{"what is not a PNG", []byte("<svg/>"), nil},
		{"a logo five times as wide as it is tall", pngOf(t, 600, 120),
			[]pictureMark{{x: sheetLeft, y: marginY, w: 150, h: 30}}},
		{"a logo too wide for its box", pngOf(t, 4000, 100),
			[]pictureMark{{x: sheetLeft, y: marginY + 11, w: 320, h: 8}}},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			opt := stamped
			opt.Logo = tt.logo
			p := laidOut(t, sample(models.InvoiceDue), opt)[0]
			var got []pictureMark
			for _, m := range p.pictures {
				m.png = nil
				got = append(got, m)
			}
			if !reflect.DeepEqual(got, tt.want) {
				t.Errorf("pictures %+v, want %+v", got, tt.want)
			}
			down := 0.0
			if tt.want != nil {
				down = 42
			}
			if m := at(t, p, "Larkspur Studio"); !near(m.y, seller.y+down) || m.x != seller.x {
				t.Errorf("the seller is at %v, %v; want %v down", m.x, m.y, down)
			}
			// The facts stay where they were, at the right of the head.
			if m := at(t, p, "INV-2026-0142"); m.y != at(t, plain, "INV-2026-0142").y {
				t.Errorf("the number moved to %v", m.y)
			}
		})
	}
}

// A document that heads with the business's own logo says at its foot that
// it is powered by BillCycle, 20 pixels tall at the right of what the foot
// says, the two centred on each other; or under it at the left when they do
// not fit side by side.
func TestPoweredByAtTheFoot(t *testing.T) {
	const says = "Larkspur Studio · Invoice INV-2026-0142 · Page 1 of 1"
	plain := laidOut(t, sample(models.InvoiceDue), stamped)[0]
	foot := at(t, plain, says)
	opt := stamped
	opt.PoweredBy = pngOf(t, 600, 74)
	p := laidOut(t, sample(models.InvoiceDue), opt)[0]
	// The foot's text drew 18 pixels tall from its top; the row is now 20.
	top := foot.y - plain.texts[len(plain.texts)-1].st.baseline(18)
	if m := at(t, p, says); !near(m.y, foot.y+1) || m.x != sheetLeft {
		t.Errorf("the foot says it at %v, %v", m.x, m.y)
	}
	if len(p.pictures) != 1 {
		t.Fatalf("the foot draws %d pictures", len(p.pictures))
	}
	if m := p.pictures[0]; !near(m.x+m.w, sheetRight) || !near(m.w, 20*600/74.0) || m.h != 20 || !near(m.y, top) {
		t.Errorf("Powered by is %+v, want it at the right, from %v down", m, top)
	} else if m.link != "https://github.com/billcycle/billcycle" {
		t.Errorf("Powered by leads to %q", m.link)
	}

	// A name too long to leave it room beside what the foot says.
	inv := sample(models.InvoiceDue)
	inv.Invoice.SentAs.Business.Name = strings.Repeat("Larkspur Studio ", 6) + "and Partners"
	long := laidOut(t, inv, opt)
	last := long[len(long)-1]
	words := last.texts[len(last.texts)-1]
	if len(last.pictures) != 1 || last.pictures[0].x != sheetLeft || last.pictures[0].y <= words.y {
		t.Errorf("Powered by is %+v, the foot's last words %v down", last.pictures, words.y)
	}
}

// The logo and Powered by are drawn into the PDF, each once however many
// pages carry it; a PNG that cannot be drawn fails the document.
func TestPicturesAreDrawn(t *testing.T) {
	s := service(t)
	images := func(opt Options) int {
		t.Helper()
		f, err := s.Invoice(many(60), opt)
		if err != nil {
			t.Fatal(err)
		}
		return bytes.Count(f.Data, []byte("/Subtype /Image"))
	}
	plain := images(stamped)
	opt := stamped
	opt.Logo, opt.PoweredBy = pngOf(t, 600, 120), pngOf(t, 600, 74)
	// Each picture is an image and the mask that lets its ground show.
	if n := images(opt); n != plain+4 {
		t.Errorf("the PDF draws %d images, %d without the pictures", n, plain)
	}
	broken := opt
	// The PNG's signature and its header, which say its size, but no picture.
	broken.Logo = opt.Logo[:33]
	if _, err := s.Invoice(sample(models.InvoiceDue), broken); err == nil {
		t.Error("a PNG that cannot be drawn was drawn")
	}
}

// Powered by is a link to the project's page on every page of the PDF, over
// the picture and nothing more; the logo, which is the business's own, leads
// nowhere.
func TestPoweredByIsALink(t *testing.T) {
	s := service(t)
	link := regexp.MustCompile(`/Subtype /Link /Rect \[([^]]*)\][^>]*/URI \(([^)]*)\)`)
	opt := stamped
	for _, tt := range []struct {
		name          string
		logo, powered []byte
	}{
		{"BillCycle's logo", nil, nil},
		{"the business's own", pngOf(t, 600, 120), pngOf(t, 600, 74)},
	} {
		opt.Logo, opt.PoweredBy = tt.logo, tt.powered
		f, err := s.Invoice(many(60), opt)
		if err != nil {
			t.Fatal(err)
		}
		var got, want []string
		for _, m := range link.FindAllSubmatch(f.Data, -1) {
			got = append(got, string(m[1])+" "+string(m[2]))
		}
		pages := laidOut(t, many(60), opt)
		if len(pages) < 2 {
			t.Fatalf("the invoice is %d pages", len(pages))
		}
		for _, p := range pages {
			if tt.powered == nil {
				break
			}
			// In points from the bottom left corner of the page, which is Letter, 792 tall: left, top, right, bottom.
			m := p.pictures[len(p.pictures)-1]
			want = append(want, fmt.Sprintf("%.2f %.2f %.2f %.2f https://github.com/billcycle/billcycle",
				m.x*ptPerPx, 792-m.y*ptPerPx, (m.x+m.w)*ptPerPx, 792-(m.y+m.h)*ptPerPx))
		}
		if !slices.Equal(got, want) {
			t.Errorf("with %s the PDF's links are %q, want %q", tt.name, got, want)
		}
	}
}

// logos say what a document heads with, as a test has it.
type logos struct {
	logo, powered []byte
	err           error
}

func (l logos) Heading(context.Context, uint64) ([]byte, []byte, error) {
	return l.logo, l.powered, l.err
}

// A document heads with what the logos say, the logo and the Powered by its
// foot carries; with no logos it heads with none, and when they cannot say,
// it is not drawn.
func TestHeaded(t *testing.T) {
	ctx := context.Background()
	got, err := Headed(ctx, nil, stamped, 7)
	if err != nil || !reflect.DeepEqual(got, stamped) {
		t.Errorf("with no logos: %+v, %v", got, err)
	}
	got, err = Headed(ctx, logos{logo: []byte("logo"), powered: []byte("powered")}, stamped, 7)
	if err != nil || string(got.Logo) != "logo" || string(got.PoweredBy) != "powered" || got.Paper != stamped.Paper {
		t.Errorf("headed: %+v, %v", got, err)
	}
	failed := errors.New("the database is away")
	if _, err := Headed(ctx, logos{err: failed}, stamped, 7); !errors.Is(err, failed) {
		t.Errorf("Headed = %v, want the failure", err)
	}
}
