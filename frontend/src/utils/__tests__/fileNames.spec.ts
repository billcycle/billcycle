// SPDX-License-Identifier: Apache-2.0
import { describe, expect, it } from "vitest";

import { fileName } from "@/utils/fileNames";

// The first six are services/documents' own cases (TestFileName), so that the page's example is the name the server
// gives; the last two are what one pass of the server's replacing keeps.
describe("fileName", () => {
  it.each([
    ["", "Harbor & Pine Dental", "INV-0001.pdf"],
    ["{number} {customer}.pdf", "Harbor & Pine Dental", "INV-0001 Harbor & Pine Dental.pdf"],
    ["{customer} - {number}.pdf", "Kestrel Law", "Kestrel Law - INV-0001.pdf"],
    ["{number} {customer}.pdf", 'A/B: "C" <D>|E*?\\F', "INV-0001 A B C D E F.pdf"],
    ["{number} {customer}.pdf", "Tab\tand\nline", "INV-0001 Tab and line.pdf"],
    ["{number}", "Kestrel Law", "INV-0001"],
    ["{number} {customer}.pdf", "{number} Ltd", "INV-0001 {number} Ltd.pdf"],
    ["{customer} {number}.pdf", "Acme Inc.", "Acme Inc. INV-0001.pdf"],
  ])("writes %j to %j as the server does", (form, customer, want) => {
    expect(fileName(form, "INV-0001", customer)).toBe(want);
  });
});
