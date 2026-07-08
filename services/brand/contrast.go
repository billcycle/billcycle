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

package brand

import (
	"fmt"
	"math"
	"regexp"
	"strconv"
	"strings"
)

// The contrast sums, as the brand kit and WCAG do them: how far apart two
// colours stand, and the shade of a colour that stands far enough from a
// ground. Settings › Branding does the same sums as it is typed in
// (frontend/src/utils/contrast.ts), and both are held to one table of cases
// (testdata/contrast.json), so that the page and the server never differ on
// whether a colour passes.

// The grounds the accent stands on, and the colours it is mixed toward.
const (
	// Surface is the light pages' ground, and the white written on the
	// accent there.
	Surface = "#FFFFFF"
	// DarkSurface is the dark pages' ground.
	DarkSurface = "#161924"
	// Ink is the darkest colour of the brand, written on a light accent on
	// dark pages, and what a colour too faint on light pages is darkened
	// toward.
	Ink = "#0E1017"
)

// BillCycle's accent, signal blue, and the brand kit's lighter shade of it
// for dark pages.
const (
	SignalBlue = "#2F5BFF"
	DarkBlue   = "#6E8BFF"
)

// Least is how far apart text and its ground must stand for everyone to
// read them: WCAG's 4.5 to 1 for text of an ordinary size.
const Least = 4.5

// hexColour is a colour as the setting keeps it: a hash and six hex digits.
var hexColour = regexp.MustCompile(`^#[0-9A-Fa-f]{6}$`)

// Valid reports whether c is a colour as the setting keeps it, "#2F5BFF".
func Valid(c string) bool { return hexColour.MatchString(c) }

// channels is c's red, green and blue, 0 to 255. c must be Valid.
func channels(c string) [3]int {
	var out [3]int
	for i := range out {
		v, _ := strconv.ParseUint(c[1+2*i:3+2*i], 16, 8)
		out[i] = int(v)
	}
	return out
}

// luminance is c's relative luminance, as WCAG works it out from sRGB.
func luminance(c string) float64 {
	var lin [3]float64
	for i, v := range channels(c) {
		s := float64(v) / 255
		if s <= 0.04045 {
			lin[i] = s / 12.92
		} else {
			lin[i] = math.Pow((s+0.055)/1.055, 2.4)
		}
	}
	return 0.2126*lin[0] + 0.7152*lin[1] + 0.0722*lin[2]
}

// Ratio is how many times apart a and b stand, 1 to 21: the lighter's
// luminance and a little over the darker's.
func Ratio(a, b string) float64 {
	x, y := luminance(a), luminance(b)
	if x < y {
		x, y = y, x
	}
	return (x + 0.05) / (y + 0.05)
}

// Passes reports whether a and b stand far enough apart to read.
func Passes(a, b string) bool { return Ratio(a, b) >= Least }

// RatioText is a ratio as the page writes it: cut, not rounded, to one place,
// so that a colour short of 4.5 never reads as 4.5 ("4.4:1").
func RatioText(r float64) string { return fmt.Sprintf("%.1f:1", math.Floor(r*10)/10) }

// Mix is a at p percent and b at the rest, as CSS draws color-mix(in srgb,
// a p%, b), each channel rounded.
func Mix(a, b string, p int) string {
	x, y := channels(a), channels(b)
	share := float64(p) / 100
	var out strings.Builder
	out.WriteByte('#')
	for i := range x {
		fmt.Fprintf(&out, "%02X", int(math.Round(float64(x[i])*share+float64(y[i])*(1-share))))
	}
	return out.String()
}

// Passing is the shade of c nearest to it that stands far enough from
// ground: c mixed toward toward in steps of 5%, and how much of c it keeps.
// c itself, kept whole, when it passes as it is; toward, kept alone, when no
// mix of the two does.
func Passing(c, ground, toward string) (string, int) {
	for p := 100; p >= 0; p -= 5 {
		if shade := Mix(c, toward, p); Passes(shade, ground) {
			return shade, p
		}
	}
	return strings.ToUpper(toward), 0
}

// OnColour is the colour of text on c: white or ink, whichever stands
// further from it.
func OnColour(c string) string {
	if Ratio(Ink, c) > Ratio(Surface, c) {
		return Ink
	}
	return Surface
}

// Accent is the accent colour and its partners: the colour on light pages
// and the shade of it on dark ones, and the colour of text on each.
type Accent struct {
	Light   string
	OnLight string
	Dark    string
	OnDark  string
}

// Partners is the accent c, which must be Valid, with its partners.
//
// On light pages it is as typed, with white on it, which Settings holds to
// passing there. On dark pages BillCycle's blue is the brand kit's lighter
// shade; any other colour is as typed when it stands far enough from the
// dark ground, and is otherwise lightened in steps of 5% until it does. Text
// on it there is white or ink, whichever stands further from it.
func Partners(c string) Accent {
	c = strings.ToUpper(c)
	dark := DarkBlue
	if c != SignalBlue {
		dark, _ = Passing(c, DarkSurface, Surface)
	}
	return Accent{Light: c, OnLight: Surface, Dark: dark, OnDark: OnColour(dark)}
}
