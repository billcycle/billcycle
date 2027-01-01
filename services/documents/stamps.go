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
	"embed"
	"fmt"
	"image/png"
	"io/fs"
)

// The brand kit's stamps for the states it gives a colour (an invoice due,
// overdue or paid, and a quote waiting, approved or declined), as the large
// pictures it makes for PDF tools that take only PNGs
// (badges/png/billcycle-stamp-<state>-light-large.png): turned and worn as
// the screen's stamp is, and drawn at 2.4 times the units of the kit's art,
// of which a stamp at the screen's 28 pixels takes 0.28 of a pixel each.
//
//go:embed stamps/*.png
var stampFiles embed.FS

// pxPerArtPixel is how many CSS pixels one pixel of a large stamp picture
// takes at the screen's size.
const pxPerArtPixel = 0.28 / 2.4

// art is a stamp's picture, and its size in CSS pixels.
type art struct {
	png  []byte
	w, h float64
}

// loadStamps reads the kit's stamps from files (stampFiles, but for a
// test), by the state each stamps.
func loadStamps(files fs.FS) (map[string]art, error) {
	out := map[string]art{}
	for _, state := range []string{"due", "overdue", "paid", "pending", "approved", "declined"} {
		b, err := fs.ReadFile(files, "stamps/"+state+".png")
		if err != nil {
			return nil, fmt.Errorf("read the %s stamp: %w", state, err)
		}
		cfg, err := png.DecodeConfig(bytes.NewReader(b))
		if err != nil {
			return nil, fmt.Errorf("read the %s stamp: %w", state, err)
		}
		out[state] = art{png: b, w: float64(cfg.Width) * pxPerArtPixel, h: float64(cfg.Height) * pxPerArtPixel}
	}
	return out, nil
}
