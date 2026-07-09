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

import "fmt"

// Style is the accent as the site's pages take it: three custom properties
// for the light scheme and three for the dark one, the colour, its red,
// green and blue, and the colour of text on it. The site's stylesheet points
// Bootstrap's primary colour at them (frontend/src/styles/accent.scss), so
// that buttons, links and focus rings are the business's; admin's never
// reads them, and keeps BillCycle's colours.
//
// The server writes it into the site's page as it sends it, so that the
// first paint is the business's; the page writes the same from GET
// /business (frontend/src/utils/brand.ts). A colour that is not one, which
// Partners never gives, is BillCycle's blue rather than a broken rule.
func Style(a Accent) string {
	if !Valid(a.Light) || !Valid(a.OnLight) || !Valid(a.Dark) || !Valid(a.OnDark) {
		a = Partners(SignalBlue)
	}
	return ":root,[data-bs-theme=light]{" + properties(a.Light, a.OnLight) + "}" +
		"[data-bs-theme=dark]{" + properties(a.Dark, a.OnDark) + "}"
}

// properties are the custom properties of colour c with on written on it.
func properties(c, on string) string {
	rgb := channels(c)
	return fmt.Sprintf("--bc-brand:%s;--bc-brand-rgb:%d,%d,%d;--bc-brand-on:%s", c, rgb[0], rgb[1], rgb[2], on)
}
