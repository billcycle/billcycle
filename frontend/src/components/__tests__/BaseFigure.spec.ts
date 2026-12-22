// SPDX-License-Identifier: Apache-2.0
import { mount } from "@vue/test-utils";
import { describe, expect, it } from "vitest";

import BaseFigure from "@/components/BaseFigure.vue";

describe("a page's large figure", () => {
  const ems = (said: string): number =>
    Number(
      mount(BaseFigure, { props: { said } }).get<HTMLElement>(".bc-figure").element.style.getPropertyValue("--bc-ems"),
    );

  it("says how wide it is, for the style sheet to fit it to its box", () => {
    expect(ems("$1,604.10")).toBe(6.06);
    // The same amount as Spanish writes it is wider, and one in the millions wider still.
    expect(ems("1604,10 US$")).toBeGreaterThan(ems("$1,604.10"));
    expect(ems("$1,234,567.89")).toBeGreaterThan(ems("1604,10 US$"));
  });

  it("is the plain one where the page already has its one", () => {
    const w = mount(BaseFigure, { props: { said: "$950.00", plain: true } });
    expect([w.get(".bc-figure-plain").text(), w.find(".bc-figure").exists()]).toEqual(["$950.00", false]);
  });
});
