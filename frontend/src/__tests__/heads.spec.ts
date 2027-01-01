// SPDX-License-Identifier: Apache-2.0
import { readdirSync, readFileSync } from "node:fs";
import { join } from "node:path";

import { describe, expect, it } from "vitest";

// A screen reader says the head of a column before each cell in it, so a column of buttons whose head is left empty, as
// the drawing leaves it, is read as nothing. Its head is written for them alone (visually-hidden). Nothing on the page
// shows that it is missing, so the source is read from the disk, as the check of the radio buttons' names reads it.
const src = join(import.meta.dirname, "..");

describe("the head of a table's column", () => {
  it("says what the column holds, everywhere", () => {
    const heads = readdirSync(src, { recursive: true, encoding: "utf8" })
      .filter((file) => file.endsWith(".vue"))
      .flatMap((file) => {
        const text = readFileSync(join(src, file), "utf8");
        return [...text.matchAll(/<th\b[^>]*?(\/>|>([\s\S]*?)<\/th>)/g)].map((m) => ({
          at: `${file}:${text.slice(0, m.index).split("\n").length}`,
          says: (m[2] ?? "").replace(/<!--[\s\S]*?-->/g, "").trim(),
        }));
      });
    expect(heads.length).toBeGreaterThan(0);
    expect(heads.filter((h) => h.says === "").map((h) => h.at)).toEqual([]);
  });
});
