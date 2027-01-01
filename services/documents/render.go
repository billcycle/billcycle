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
	"maps"
	"slices"
	"time"

	"github.com/signintech/gopdf"
)

// ptPerPx is how many points a CSS pixel takes on paper: a pixel is a
// ninety-sixth of an inch, and a point a seventy-second.
const ptPerPx = 0.75

// info is what a PDF says of itself: its title, who it is from, and when it
// was made.
type info struct {
	title, author string
	created       *time.Time
}

// render writes pages as a PDF on paper of size pp. Each font a page uses is
// carried once, as the subset of it the pages draw, kerned by its own
// tables; each run of text is drawn where layout measured it to start, so
// that how the PDF writer rounds widths never moves anything.
func render(pages []page, pp paper, meta info) ([]byte, error) {
	pdf := &gopdf.GoPdf{}
	pdf.Start(gopdf.Config{PageSize: gopdf.Rect{W: pp.w * ptPerPx, H: pp.h * ptPerPx}, Unit: gopdf.UnitPT})
	pi := gopdf.PdfInfo{Title: meta.title, Author: meta.author, Creator: "BillCycle"}
	if meta.created != nil {
		pi.CreationDate = *meta.created
	}
	pdf.SetInfo(pi)

	used := map[string]*font{}
	// use notes the fonts text is drawn in, and refuses a font that could
	// not be read, rather than print the page without the characters it has.
	use := func(st style, text string) error {
		for _, r := range st.runs(text) {
			if r.font.err != nil {
				return r.font.err
			}
			used[r.font.name] = r.font
		}
		return nil
	}
	for _, p := range pages {
		for _, t := range p.texts {
			if err := use(t.st, t.text); err != nil {
				return nil, err
			}
		}
		for _, s := range p.stamps {
			if s.art == nil {
				if err := use(s.st, s.word); err != nil {
					return nil, err
				}
			}
		}
	}
	for _, name := range slices.Sorted(maps.Keys(used)) {
		f := used[name]
		if err := pdf.AddTTFFontDataWithOption(name, f.data, gopdf.TtfOption{UseKerning: true}); err != nil {
			return nil, err
		}
		if err := pdf.KernOverride(name, func(_, _ rune, left, right uint, _ int16) int16 {
			return int16(f.kerning.pair(uint16(left), uint16(right))) //nolint:gosec // glyph ids and a kerning amount, each sixteen bits
		}); err != nil {
			return nil, err
		}
	}

	for _, p := range pages {
		pdf.AddPage()
		for _, r := range p.rules {
			pdf.SetFillColor(r.ink.r, r.ink.g, r.ink.b)
			pdf.RectFromUpperLeftWithStyle(r.x*ptPerPx, r.y*ptPerPx, r.w*ptPerPx, r.h*ptPerPx, "F")
		}
		for _, f := range p.frames {
			if err := drawFrame(pdf, f); err != nil {
				return nil, err
			}
		}
		for _, m := range p.pictures {
			if err := drawPicture(pdf, m); err != nil {
				return nil, err
			}
			if m.link != "" {
				pdf.AddExternalLink(m.link, m.x*ptPerPx, m.y*ptPerPx, m.w*ptPerPx, m.h*ptPerPx)
			}
		}
		for _, t := range p.texts {
			if err := drawText(pdf, t); err != nil {
				return nil, err
			}
		}
		for _, s := range p.stamps {
			if err := drawStamp(pdf, s); err != nil {
				return nil, err
			}
		}
	}
	return pdf.GetBytesPdfReturnErr()
}

// drawText draws a line of text, a run at a time, each in its font.
func drawText(pdf *gopdf.GoPdf, t textMark) error {
	x := t.x
	for _, r := range t.st.runs(t.text) {
		if err := pdf.SetFont(r.font.name, "", t.st.size*ptPerPx); err != nil {
			return err
		}
		// gopdf keeps the spacing for the text that follows, and that is all:
		// it never fails.
		_ = pdf.SetCharSpacing(t.st.spacing * ptPerPx)
		pdf.SetTextColor(t.st.ink.r, t.st.ink.g, t.st.ink.b)
		pdf.SetXY(x*ptPerPx, t.y*ptPerPx)
		if err := pdf.Text(r.text); err != nil {
			return err
		}
		x += r.width
	}
	return nil
}

// drawFrame draws a border a pixel wide with rounded corners, as a line along
// its middle, its corners rounded to the border's outer radius less half its
// width, as the stamp's are.
func drawFrame(pdf *gopdf.GoPdf, f frameMark) error {
	pdf.SetStrokeColor(f.ink.r, f.ink.g, f.ink.b)
	pdf.SetLineWidth(ptPerPx)
	return pdf.Rectangle((f.x+0.5)*ptPerPx, (f.y+0.5)*ptPerPx, (f.x+f.w-0.5)*ptPerPx, (f.y+f.h-0.5)*ptPerPx, "D",
		(f.radius-0.5)*ptPerPx, 12)
}

// drawPicture draws a picture to fill its box. A PNG gopdf cannot read fails
// the document.
func drawPicture(pdf *gopdf.GoPdf, m pictureMark) error {
	img, err := gopdf.ImageHolderByBytes(m.png)
	if err == nil {
		err = pdf.ImageByHolder(img, m.x*ptPerPx, m.y*ptPerPx, &gopdf.Rect{W: m.w * ptPerPx, H: m.h * ptPerPx})
	}
	return err
}

// stampTilt is how far the stamp is turned, anticlockwise, in degrees
// (rotate(-6deg)).
const stampTilt = 6.0

// drawStamp presses the stamp: the kit's picture of it centred on its box;
// or, turned about the box's centre, the box's heavy frame and its fine inner
// one, each with its rounded corners, and the word inside them (.bc-stamp and
// its ::after).
func drawStamp(pdf *gopdf.GoPdf, s stampMark) error {
	cx, cy := s.x+s.w/2, s.y+s.h/2
	if s.art != nil {
		return drawPicture(pdf, pictureMark{x: cx - s.artW/2, y: cy - s.artH/2, w: s.artW, h: s.artH, png: s.art})
	}
	// The frame is the stamp's at its own size, whatever size its word is set
	// at to stand as tall.
	const em = stampSize
	pdf.Rotate(stampTilt, cx*ptPerPx, cy*ptPerPx)
	defer pdf.RotateReset()
	pdf.SetStrokeColor(s.st.ink.r, s.st.ink.g, s.st.ink.b)
	// A border is drawn as a line along its middle, as wide as it is; its
	// corner is rounded to the border's outer radius less half its width.
	frame := func(inset, width, radius float64) error {
		pdf.SetLineWidth(width * ptPerPx)
		in := inset + width/2
		return pdf.Rectangle((s.x+in)*ptPerPx, (s.y+in)*ptPerPx, (s.x+s.w-in)*ptPerPx, (s.y+s.h-in)*ptPerPx, "D",
			max(radius-width/2, 0)*ptPerPx, 12)
	}
	outer := stampFrame * em
	if err := frame(0, outer, 0.29*em); err != nil {
		return err
	}
	if err := frame(outer+0.055*em, max(1, 0.05*em), 0.115*em); err != nil {
		return err
	}
	return drawText(pdf, textMark{x: s.x + (stampFrame+stampLeft)*em, y: s.y + s.base, text: s.word, st: s.st})
}
