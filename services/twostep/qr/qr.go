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

// Package qr draws QR codes (ISO/IEC 18004), for the link that sets up a
// member of staff's authenticator app. The link holds their two-step secret,
// so it is drawn here, never by an outside service, and with the standard
// library alone, since it needs only a sliver of the standard:
//
//   - byte mode, which holds any text, the lower-case letters of a link
//     among them, which alphanumeric mode does not;
//   - error correction level M, which restores about 15% of the codewords:
//     enough for the glare and moiré of a phone held up to a screen, in a
//     smaller code than levels Q and H would make;
//   - the smallest of versions 1 to 40 that holds the text, and of the eight
//     masks the one the standard's four penalty rules score lowest: the one
//     least like the patterns a reader looks for.
//
// A code comes out as its modules, or as SVG for a page to show.
package qr

import (
	"errors"
	"fmt"
	"strings"
)

// quietZone is the light margin around a code, in modules: the four the
// standard asks for, without which a reader may not find the code's edge.
const quietZone = 4

// ErrTooLong is text longer than the largest QR code holds at level M:
// 2,331 bytes, in version 40.
var ErrTooLong = errors.New("qr: too long for a QR code")

// Code is a QR code: a square of modules, each dark or light.
type Code struct {
	size    int
	dark    []bool
	version int
	mask    int
}

// Encode is the QR code for text, its bytes as they are, in byte mode with
// error correction level M. It is ErrTooLong past 2,331 bytes. No character
// set is named (an ECI): a link is ASCII once percent-encoded, which every
// reader takes the same way.
func Encode(text string) (*Code, error) {
	v := versionFor(len(text))
	if v == 0 {
		return nil, ErrTooLong
	}
	s := newSymbol(v)
	s.place(codewords(v, []byte(text)))
	m := s.bestMask()
	s.mask(m)
	s.format(m)
	return &Code{size: s.size, dark: s.dark, version: v, mask: m}, nil
}

// Size is how many modules the code is across, its quiet zone left out.
func (c *Code) Size() int {
	return c.size
}

// Dark reports whether the module at column x and row y, counted from the
// top-left, is dark. Past the edge is the quiet zone, which is light.
func (c *Code) Dark(x, y int) bool {
	return x >= 0 && y >= 0 && x < c.size && y < c.size && c.dark[y*c.size+x]
}

// SVG is the code as an SVG image: black modules on white, whatever the
// page's colour scheme, since readers look for dark on light; the quiet zone
// around them; and a viewBox counted in modules, so that it scales to
// whatever size the page gives it. The dark modules are one path, a
// rectangle for each run of them in a row, and crisp edges keep a browser
// from blurring them where they meet.
func (c *Code) SVG() string {
	across := c.size + 2*quietZone
	var b strings.Builder
	fmt.Fprintf(&b, `<svg xmlns="http://www.w3.org/2000/svg" viewBox="0 0 %d %d" shape-rendering="crispEdges">`, across,
		across)
	fmt.Fprintf(&b, `<rect width="%d" height="%d" fill="#fff"/><path fill="#000" d="`, across, across)
	for y := range c.size {
		for x := 0; x < c.size; x++ {
			if !c.Dark(x, y) {
				continue
			}
			end := x + 1
			for c.Dark(end, y) {
				end++
			}
			fmt.Fprintf(&b, "M%d %dh%dv1h-%dz", x+quietZone, y+quietZone, end-x, end-x)
			x = end
		}
	}
	b.WriteString(`"/></svg>`)
	return b.String()
}
