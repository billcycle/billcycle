// SPDX-License-Identifier: Apache-2.0
import { readFileSync } from "node:fs";
import { join } from "node:path";

import { afterEach, describe, expect, it } from "vitest";

import { billCycle, northeast } from "@/__tests__/brand";
import { brandStyle, showBrand } from "@/utils/brand";
import { partners } from "@/utils/contrast";

// The style is held to the table the server's is (services/brand/contrast_test.go), so that the page the server writes
// and the page the portal writes for itself look the same.
const cases = JSON.parse(
  readFileSync(join(import.meta.dirname, "../../../../services/brand/testdata/contrast.json"), "utf8"),
) as { styles: { accent: string; style: string }[] };

// The head as the server sends the site's page: the kit's icons, and the accent's style once the server has one.
function head(style = ""): void {
  document.head.innerHTML =
    '<link rel="icon" type="image/svg+xml" href="/favicon.svg"><link rel="apple-touch-icon" href="/apple-touch-icon.png">' +
    (style ? `<style id="bc-brand">${style}</style>` : "");
}
afterEach(() => (document.head.innerHTML = ""));

const icons = () =>
  [...document.head.querySelectorAll("link")].map((l) => `${l.rel} ${l.getAttribute("href")} ${l.type}`.trim());
const styles = () => [...document.head.querySelectorAll("style")].map((s) => `${s.id} ${s.textContent}`);

describe("the accent's style", () => {
  it.each(cases.styles)("writes $accent as the server does", ({ accent, style }) => {
    expect(brandStyle(partners(accent))).toBe(style);
  });
});

describe("showing the business's look", () => {
  it("writes the accent and puts the business's icon in place of the kit's", () => {
    head();
    showBrand(northeast);
    expect(styles()).toEqual([`bc-brand ${brandStyle(northeast.accent)}`]);
    expect(icons()).toEqual(["icon /brand/icon-d04e5a.png image/png", "apple-touch-icon /brand/icon-d04e5a.png"]);
  });

  it("rewrites the style the server wrote rather than adding another", () => {
    head(brandStyle(billCycle.accent));
    showBrand(northeast);
    expect(styles()).toEqual([`bc-brand ${brandStyle(northeast.accent)}`]);
  });

  it("keeps BillCycle's icon until the business has one", () => {
    head();
    showBrand(billCycle);
    expect(icons()).toEqual(["icon /favicon.svg image/svg+xml", "apple-touch-icon /apple-touch-icon.png"]);
  });

  it("leaves the style as it was for a colour that is not one", () => {
    head(brandStyle(billCycle.accent));
    showBrand({ ...northeast, accent: { ...northeast.accent, dark: "teal" } });
    expect(styles()).toEqual([`bc-brand ${brandStyle(billCycle.accent)}`]);
  });
});
