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

package mail

import (
	"context"
	"errors"
	"strings"
	"testing"
	"time"

	"github.com/billcycle/billcycle/models"
	"github.com/billcycle/billcycle/services/brand"
	"github.com/billcycle/billcycle/services/settings"
)

// looks are how a test has the business look, or fail to.
type looks struct {
	b   brand.Brand
	err error
}

func (l looks) Current(context.Context) (brand.Brand, error) { return l.b, l.err }

// An email heads with the business's logo, BillCycle's until it uploads its
// own, from the address BillCycle is reached at, 28 pixels tall and named by
// the business; its button and links take the accent, in lower case as the
// templates write every colour, with white on the button. Once the logo is
// the business's own, the foot says the email is powered by BillCycle, in
// its HTML and its text alike.
func TestTheEmailLooksAsTheBusinessDoes(t *testing.T) {
	const site = "https://billing.fjord.example"
	own := brand.Default()
	own.Logo = brand.Picture{Path: "/brand/logo-ab.png", Width: 600, Height: 120}
	own.Own, own.Accent = true, brand.Partners("#197F64")
	wide := own
	wide.Logo = brand.Picture{Path: "/brand/logo-cd.png", Width: 4000, Height: 100}
	tests := []struct {
		name    string
		looks   Looks
		want    []string
		powered bool
	}{
		{"BillCycle's", nil, []string{
			`<img src="` + site + brand.BillCycleLogo().Path + `" width="145" height="28" alt="Fjord Works"`,
			`<td style="background:#2f5bff;border-radius:8px;">`, `color:#ffffff;font-weight:600;`,
			`data-attachment style="color:#2f5bff;`, `style="color:#2f5bff;">open your payment methods</a>`,
		}, false},
		{"the business's own", looks{b: own}, []string{
			`<img src="` + site + `/brand/logo-ab.png" width="140" height="28" alt="Fjord Works"`,
			`<td style="background:#197f64;border-radius:8px;">`, `color:#ffffff;font-weight:600;`,
			`data-attachment style="color:#197f64;`, `style="color:#197f64;">open your payment methods</a>`,
			`<img src="` + site + brand.PoweredBy().Path + `" width="162" height="20" alt="Powered by BillCycle"`,
		}, true},
		{"a logo wider than its room", looks{b: wide}, []string{
			`<img src="` + site + `/brand/logo-cd.png" width="320" height="8" alt="Fjord Works"`,
		}, true},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			v := fjordWorks()
			r, err := NewRenderer(site+"/", func() settings.Values { return v }, tt.looks)
			if err != nil {
				t.Fatal(err)
			}
			invoice := invoiceSample()
			invoice["attached"] = map[string]any{"name": "INV-2026-0042 Harbor & Pine Dental.pdf", "pages": 2}
			var html, text strings.Builder
			for _, e := range []struct {
				template string
				params   map[string]any
			}{{TemplateInvoice, invoice}, {TemplateAutopayBefore, samples[TemplateAutopayBefore]}} {
				got, err := r.Render(t.Context(), "en", e.template, e.params)
				if err != nil {
					t.Fatal(err)
				}
				html.WriteString(got.HTML)
				text.WriteString(got.Text)
				if strings.HasSuffix(got.Text, "\nPowered by BillCycle\n") != tt.powered {
					t.Errorf("the %s email's text ends %q", e.template, got.Text[max(len(got.Text)-80, 0):])
				}
			}
			for _, w := range tt.want {
				if !strings.Contains(html.String(), w) {
					t.Errorf("the emails do not say %s", w)
				}
			}
			if strings.Contains(html.String(), "Powered by BillCycle") != tt.powered {
				t.Errorf("Powered by BillCycle at the foot: %v, want %v", !tt.powered, tt.powered)
			}
		})
	}

	// When how the business looks cannot be read, the email is not written.
	failed := errors.New("the database is away")
	r, err := NewRenderer(site, fjordWorks, looks{err: failed})
	if err != nil {
		t.Fatal(err)
	}
	if _, err := r.Render(t.Context(), "en", TemplateTest, samples[TemplateTest]); !errors.Is(err, failed) {
		t.Errorf("Render = %v, want the failure", err)
	}
}

// A picture is shown so tall and as wide as that makes it, or, were that too
// wide, so wide and as tall as that makes it, to the nearest pixel, and never
// nothing at all.
func TestShown(t *testing.T) {
	tests := []struct {
		name                  string
		width, height         int
		tall, widest          int
		wantWidth, wantHeight int
	}{
		{"BillCycle's logo", 1200, 232, 28, 320, 145, 28},
		{"Powered by BillCycle", 600, 74, 20, 320, 162, 20},
		{"as wide as its room", 1600, 140, 28, 320, 320, 28},
		{"too wide", 4000, 100, 28, 320, 320, 8},
		{"a line", 4096, 1, 28, 320, 320, 1},
		{"no size", 0, 0, 28, 320, 28, 28},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			w, h := shown(brand.Picture{Width: tt.width, Height: tt.height}, tt.tall, tt.widest)
			if w != tt.wantWidth || h != tt.wantHeight {
				t.Errorf("shown = %d by %d, want %d by %d", w, h, tt.wantWidth, tt.wantHeight)
			}
		})
	}
}

// An email is not sent while how the business looks cannot be read, but
// tried again, as the database may answer then.
func TestABrandThatCannotBeRead(t *testing.T) {
	h := newHarness(t)
	h.worker.renderer.looks = looks{err: errors.New("the database is away")}
	id := h.queue(test())
	h.run()
	if e := h.email(id); e.Status != models.EmailQueued || e.Attempts != 1 ||
		e.LastError != "read how the business looks: the database is away" {
		t.Fatalf("while it cannot be read: %+v", e)
	}
	h.worker.renderer.looks = nil
	h.now = start.Add(time.Minute)
	h.run()
	if e := h.email(id); e.Status != models.EmailSent {
		t.Fatalf("once it can: %+v", e)
	}
}
