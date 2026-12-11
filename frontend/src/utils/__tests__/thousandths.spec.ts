// SPDX-License-Identifier: Apache-2.0
import { describe, expect, it } from "vitest";

import { parseThousandths, thousandthsShown, thousandthsTyped } from "@/utils/thousandths";

describe("numbers to three places", () => {
  it.each([
    ["1", 1000],
    ["2.5", 2500],
    ["9.25", 9250],
    ["0.125", 125],
    [".5", 500],
    ["12.", 12000],
    ["1,250", 1_250_000],
    [" 3 ", 3000],
    ["0", 0],
  ])("read %j typed in English as %d thousandths", (typed, n) => {
    expect(parseThousandths(typed, "en-US")).toBe(n);
  });

  it.each(["", " ", ".", "1.2345", "-1", "1.2.3", "ten", "1e3", "9007199254740992"])(
    "refuse %j, which is not a number to three places or is beyond counting",
    (typed) => {
      expect(parseThousandths(typed, "en-US")).toBeNull();
    },
  );

  it("read the reader's own marks, a comma for the decimal and a space for the thousands in French", () => {
    expect(parseThousandths("2,5", "fr-FR")).toBe(2500);
    expect(parseThousandths("1 250,75", "fr-FR")).toBe(1_250_750);
    // A point in German parts thousands, and only where three digits follow it.
    expect(parseThousandths("2.500", "de-DE")).toBe(2_500_000);
    expect(parseThousandths("2.5", "de-DE")).toBe(2500);
  });

  it("write them to be changed with the places they need and the thousands unmarked, and printed marked", () => {
    expect(thousandthsTyped(1000, "en-US")).toBe("1");
    expect(thousandthsTyped(2500, "en-US")).toBe("2.5");
    expect(thousandthsTyped(1_250_125, "en-US")).toBe("1250.125");
    expect(thousandthsTyped(2500, "fr-FR")).toBe("2,5");
    expect(thousandthsShown(1_250_000, "en-US")).toBe("1,250");
    expect(thousandthsShown(9250, "en-US")).toBe("9.25");
  });
});
