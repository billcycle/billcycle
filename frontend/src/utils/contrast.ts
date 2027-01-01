// SPDX-License-Identifier: Apache-2.0
// The contrast sums, as the brand kit and WCAG do them: how far apart two colours stand, and the shade of a colour that
// stands far enough from a ground. The server does the same sums as Settings › Branding is saved
// (services/brand/contrast.go), and both are held to one table of cases (services/brand/testdata/contrast.json), so
// that the page and the server never differ on whether a colour passes.

// The light pages' ground, and the white written on the accent there.
export const SURFACE = "#FFFFFF";
// The dark pages' ground.
export const DARK_SURFACE = "#161924";
// The darkest colour of the brand: written on a light accent on dark pages, and what a colour too faint on light pages
// is darkened toward.
export const INK = "#0E1017";
// BillCycle's accent, signal blue, and the brand kit's lighter shade of it for dark pages.
export const SIGNAL_BLUE = "#2F5BFF";
export const DARK_BLUE = "#6E8BFF";
// How far apart text and its ground must stand for everyone to read them: WCAG's 4.5 to 1 for text of an ordinary size.
export const LEAST = 4.5;

// valid says whether c is a colour as the setting keeps it, "#2F5BFF".
export function valid(c: string): boolean {
  return /^#[0-9A-Fa-f]{6}$/.test(c);
}

// channels is c's red, green and blue, 0 to 255. c must be valid.
function channels(c: string): [number, number, number] {
  return [1, 3, 5].map((i) => parseInt(c.slice(i, i + 2), 16)) as [number, number, number];
}

// luminance is c's relative luminance, as WCAG works it out from sRGB.
function luminance(c: string): number {
  const [r, g, b] = channels(c).map((v) => {
    const s = v / 255;
    return s <= 0.04045 ? s / 12.92 : Math.pow((s + 0.055) / 1.055, 2.4);
  }) as [number, number, number];
  return 0.2126 * r + 0.7152 * g + 0.0722 * b;
}

// ratio is how many times apart a and b stand, 1 to 21: the lighter's luminance and a little over the darker's.
export function ratio(a: string, b: string): number {
  const [x, y] = [luminance(a), luminance(b)].sort((p, q) => q - p) as [number, number];
  return (x + 0.05) / (y + 0.05);
}

// passes says whether a and b stand far enough apart to read.
export function passes(a: string, b: string): boolean {
  return ratio(a, b) >= LEAST;
}

// ratioText is a ratio as the page writes it: cut, not rounded, to one place, so that a colour short of 4.5 never reads
// as 4.5 ("4.4:1").
export function ratioText(r: number): string {
  return `${(Math.floor(r * 10) / 10).toFixed(1)}:1`;
}

// mix is a at p percent and b at the rest, as CSS draws color-mix(in srgb, a p%, b), each channel rounded.
export function mix(a: string, b: string, p: number): string {
  const x = channels(a);
  const y = channels(b);
  const share = p / 100;
  return `#${x
    .map((v, i) => Math.round(v * share + (y[i] as number) * (1 - share)))
    .map((v) => v.toString(16).padStart(2, "0"))
    .join("")
    .toUpperCase()}`;
}

// A shade of a colour, and how much of the colour it keeps, in percent.
export interface Shade {
  hex: string;
  keeps: number;
}

// passing is the shade of c nearest to it that stands far enough from ground: c mixed toward toward in steps of 5%.
// c itself, kept whole, when it passes as it is; toward, kept alone, when no mix of the two does.
export function passing(c: string, ground: string, toward: string): Shade {
  for (let p = 100; p >= 0; p -= 5) {
    const shade = mix(c, toward, p);
    if (passes(shade, ground)) return { hex: shade, keeps: p };
  }
  return { hex: toward.toUpperCase(), keeps: 0 };
}

// onColour is the colour of text on c: white or ink, whichever stands further from it.
export function onColour(c: string): string {
  return ratio(INK, c) > ratio(SURFACE, c) ? INK : SURFACE;
}

// The accent colour and its partners: the colour on light pages and the shade of it on dark ones, and the colour of
// text on each. GET /business gives the same, worked out by the server.
export interface Accent {
  light: string;
  on_light: string;
  dark: string;
  on_dark: string;
}

// partners is the accent c, which must be valid, with its partners. On light pages it is as typed, with white on it,
// which Settings holds to passing there. On dark pages BillCycle's blue is the brand kit's lighter shade; any other
// colour is as typed when it stands far enough from the dark ground, and is otherwise lightened in steps of 5% until it
// does. Text on it there is white or ink, whichever stands further from it.
export function partners(c: string): Accent {
  const light = c.toUpperCase();
  const dark = light === SIGNAL_BLUE ? DARK_BLUE : passing(light, DARK_SURFACE, SURFACE).hex;
  return { light, on_light: SURFACE, dark, on_dark: onColour(dark) };
}
