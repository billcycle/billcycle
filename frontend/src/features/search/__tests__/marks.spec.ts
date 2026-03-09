// SPDX-License-Identifier: Apache-2.0
import { describe, expect, it } from "vitest";

import { marks } from "@/features/search/marks";

describe("what was typed, marked in a name or a number", () => {
  it.each([
    ["a name, whatever its case", "Harbor & Pine Dental", "HARBOR", ["[Harbor]", " & Pine Dental"]],
    ["the middle of a name", "Harbor & Pine Dental", "pine", ["Harbor & ", "[Pine]", " Dental"]],
    ["the end of a number", "INV-2026-0434", "0434", ["INV-2026-", "[0434]"]],
    ["the whole of it", "Birch", "birch", ["[Birch]"]],
    ["only the first place it is", "Banana Bay", "an", ["B", "[an]", "ana Bay"]],
    ["what was typed with spaces round it", "Kestrel Law", "  kestrel ", ["[Kestrel]", " Law"]],
    ["nothing, when it is not there", "Kestrel Law", "harbor", ["Kestrel Law"]],
    ["nothing, when nothing was typed", "Kestrel Law", " ", ["Kestrel Law"]],
    ["a name whose small letters are longer than it", "İzmir Lojistik", "lojistik", ["İzmir ", "[Lojistik]"]],
  ])("marks %s", (_, text, typed, want) => {
    expect(marks(text, typed).map((p) => (p.marked ? `[${p.text}]` : p.text))).toEqual(want);
  });
});
