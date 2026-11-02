// SPDX-License-Identifier: Apache-2.0
import { readdirSync, readFileSync } from "node:fs";
import { join } from "node:path";

import { describe, expect, it } from "vitest";

// Radio buttons are one choice, for the browser, only when they share a name: the arrow keys then move between them, Tab
// stops at the choice once rather than at each button, and a screen reader says how many there are. One without a name is
// a choice of its own, which nothing on the page shows, and no other test would find. The source is read from the disk,
// as the check of the words' keys reads it.
const src = join(import.meta.dirname, "..");

describe("a choice of radio buttons", () => {
  it("has a name on each of them, everywhere", () => {
    const radios = readdirSync(src, { recursive: true, encoding: "utf8" })
      .filter((file) => file.endsWith(".vue"))
      .flatMap((file) => {
        const text = readFileSync(join(src, file), "utf8");
        return [...text.matchAll(/<input\b[^>]*\btype="radio"[^>]*>/g)].map((m) => ({
          at: `${file}:${text.slice(0, m.index).split("\n").length}`,
          named: /\s:?name="/.test(m[0]),
        }));
      });
    expect(radios.length).toBeGreaterThan(0);
    expect(radios.filter((r) => !r.named).map((r) => r.at)).toEqual([]);
  });
});
