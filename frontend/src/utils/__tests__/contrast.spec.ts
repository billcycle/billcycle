// SPDX-License-Identifier: Apache-2.0
import { readFileSync } from "node:fs";
import { join } from "node:path";

import { describe, expect, it } from "vitest";

import {
  DARK_SURFACE,
  mix,
  onColour,
  partners,
  passes,
  passing,
  ratio,
  ratioText,
  SIGNAL_BLUE,
  valid,
} from "@/utils/contrast";

// The table the sums are held to, here and on the server (services/brand/contrast_test.go), so that the two never
// differ on whether a colour passes.
interface Cases {
  ratios: { a: string; b: string; text: string; passes: boolean }[];
  mixes: { a: string; b: string; p: number; mix: string }[];
  passing: { colour: string; ground: string; toward: string; shade: string; keeps: number }[];
  on: { colour: string; on: string }[];
  partners: { accent: string; light: string; onLight: string; dark: string; onDark: string }[];
  valid: { colour: string; valid: boolean }[];
}

const cases = JSON.parse(
  readFileSync(join(import.meta.dirname, "../../../../services/brand/testdata/contrast.json"), "utf8"),
) as Cases;

// The drawing's own figures among them: #2F5BFF stands 5.1:1 on a light page, its lighter shade #6E8BFF 5.6:1 on a
// dark one, and #20C997 2.1:1 and 8.2:1, for which the nearest shade that passes on light pages is #197F64, at 4.9:1.
describe("the contrast sums", () => {
  it.each(cases.ratios)("stands $a and $b $text apart", ({ a, b, text, passes: ok }) => {
    expect(ratioText(ratio(a, b))).toBe(text);
    expect(passes(a, b)).toBe(ok);
    expect(ratio(b, a)).toBe(ratio(a, b));
  });

  it.each(cases.mixes)("mixes $a with $b at $p% as $mix", ({ a, b, p, mix: want }) => {
    expect(mix(a, b, p)).toBe(want);
  });

  it.each(cases.passing)(
    "finds the shade of $colour that passes on $ground",
    ({ colour, ground, toward, shade, keeps }) => {
      expect(passing(colour, ground, toward)).toEqual({ hex: shade, keeps });
    },
  );

  it.each(cases.on)("writes $on on $colour", ({ colour, on }) => {
    expect(onColour(colour)).toBe(on);
  });

  it.each(cases.partners)("partners $accent", ({ accent, light, onLight, dark, onDark }) => {
    expect(partners(accent)).toEqual({ light, on_light: onLight, dark, on_dark: onDark });
  });

  // Settings › Branding has nothing to say of a colour too faint on dark pages, as there is none.
  it("gives every colour a shade that can be read on dark pages", () => {
    const parts = ["00", "33", "66", "99", "CC", "FF"];
    const colours = parts.flatMap((r) => parts.flatMap((g) => parts.map((b) => `#${r}${g}${b}`)));
    expect([SIGNAL_BLUE, ...colours].filter((c) => !passes(partners(c).dark, DARK_SURFACE))).toEqual([]);
  });

  it.each(cases.valid)("takes $colour as a colour: $valid", ({ colour, valid: ok }) => {
    expect(valid(colour)).toBe(ok);
  });
});
