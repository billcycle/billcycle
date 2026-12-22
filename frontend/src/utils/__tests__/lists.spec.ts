// SPDX-License-Identifier: Apache-2.0
import { describe, expect, it } from "vitest";

import { readIn } from "@/__tests__/language";
import { inRow, sentences } from "@/utils/lists";
import { either, every } from "@/utils/ways";

describe("things in a row", () => {
  it.each([
    ["en", "a, b, c"],
    ["de", "a, b, c"],
    ["fr-CA", "a, b, c"],
    ["ko", "a, b, c"],
    ["ja", "a、b、c"],
    ["zh-CN", "a、b、c"],
  ])("have in %s what it puts between them", (locale, want) => {
    expect(inRow(["a", "b", "c"], locale)).toBe(want);
    readIn(locale);
    expect(inRow(["a", "b", "c"])).toBe(want);
    // The ways to pay have it too, and before the last the words of the language, which are English's until fetched.
    expect([every(["a", "b", "c"]), either(["a", "b", "c"])]).toEqual([
      want.replace(/[,、] ?c$/, " and c"),
      want.replace(/[,、] ?c$/, " or c"),
    ]);
  });

  it("are themselves alone, and nothing when there are none", () => {
    expect([inRow(["a"]), inRow([])]).toEqual(["a", ""]);
  });
});

describe("sentences said after one another", () => {
  it.each([
    ["with a space between them", ["Paid.", "Thank you!", "Really?"], "Paid. Thank you! Really?"],
    [
      "with none after a full stop as wide as a letter",
      ["支払済みです。", "ありがとう！", "Really?"],
      "支払済みです。ありがとう！Really?",
    ],
    ["leaving out those there are none of", [undefined, "", "Paid.", "", "Thank you."], "Paid. Thank you."],
    ["as nothing when there are none", ["", undefined], ""],
  ])("are said %s", (_, said, want) => {
    expect(sentences(said)).toBe(want);
  });
});
