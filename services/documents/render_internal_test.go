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
	"testing"

	"github.com/signintech/gopdf"
)

// blank is a PDF with one page and, when given one, a font it carries.
func blank(t *testing.T, carries *font) *gopdf.GoPdf {
	t.Helper()
	pdf := &gopdf.GoPdf{}
	pdf.Start(gopdf.Config{PageSize: gopdf.Rect{W: 612, H: 792}, Unit: gopdf.UnitPT})
	if carries != nil {
		if err := pdf.AddTTFFontData(carries.name, carries.data); err != nil {
			t.Fatal(err)
		}
	}
	pdf.AddPage()
	return pdf
}

func TestRender(t *testing.T) {
	tf := service(t).faces
	st := style{face: tf.inter[400], size: sizeText, ink: inkText}
	// A page with nothing from its sender to say when it was made still
	// draws.
	data, err := render([]page{{texts: []textMark{{x: 60, y: 80, text: "Due", st: st}}}}, papers[PaperLetter], info{title: "A page"})
	if err != nil || !bytes.HasPrefix(data, []byte("%PDF-")) {
		t.Fatalf("render = %q, %v", data[:min(len(data), 8)], err)
	}
	// A font the PDF writer cannot read is refused.
	bad := *tf.inter[400].fonts[0]
	bad.name, bad.data, bad.alt = "bad", []byte("not a font"), nil
	broken := style{face: &face{fonts: []*font{&bad}}, size: sizeText}
	if _, err := render([]page{{texts: []textMark{{text: "Due", st: broken}}}}, papers[PaperLetter], info{}); err == nil {
		t.Error("a font that cannot be read was carried")
	}
}

func TestDrawText(t *testing.T) {
	tf := service(t).faces
	st := style{face: tf.inter[400], size: sizeText}
	if err := drawText(blank(t, nil), textMark{text: "Due", st: st}); err == nil {
		t.Error("a line was drawn in a font the PDF does not carry")
	}
	if err := drawText(blank(t, tf.inter[400].fonts[0]), textMark{text: "Due", st: st}); err != nil {
		t.Errorf("drawText = %v", err)
	}
}

func TestDrawStamp(t *testing.T) {
	tf := service(t).faces
	face := tf.stamp.fonts[0]
	st := style{face: tf.stamp, size: stampSize, spacing: stampSpacing * stampSize, ink: inkMuted}
	for name, c := range map[string]struct {
		mark    stampMark
		carries *font
	}{
		"no room for its frame":      {stampMark{word: "VOID", st: st}, face},
		"no room for its fine frame": {stampMark{w: 12, h: 12, word: "VOID", st: st}, face},
		"its face not carried":       {stampMark{w: 100, h: 44, word: "VOID", st: st}, nil},
		"a picture that is not one":  {stampMark{w: 70, h: 49, art: []byte("not a picture"), artW: 70, artH: 49}, nil},
	} {
		if err := drawStamp(blank(t, c.carries), c.mark); err == nil {
			t.Errorf("%s: the stamp was drawn", name)
		}
	}
	if err := drawStamp(blank(t, face), stampMark{w: 100, h: 44, word: "VOID", st: st}); err != nil {
		t.Errorf("drawStamp = %v", err)
	}
}

// A frame with no room for its corners is refused, and so is the page that
// draws it.
func TestDrawFrame(t *testing.T) {
	if err := drawFrame(blank(t, nil), frameMark{w: 100, h: 59, radius: 6, ink: inkBorder}); err != nil {
		t.Errorf("drawFrame = %v", err)
	}
	tiny := frameMark{w: 4, h: 4, radius: 6, ink: inkBorder}
	if err := drawFrame(blank(t, nil), tiny); err == nil {
		t.Error("a frame with no room for its corners was drawn")
	}
	if _, err := render([]page{{frames: []frameMark{tiny}}}, papers[PaperLetter], info{}); err == nil {
		t.Error("a page with a frame that cannot be drawn was written")
	}
}
