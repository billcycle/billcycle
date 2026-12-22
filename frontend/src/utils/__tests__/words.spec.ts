// SPDX-License-Identifier: Apache-2.0
import { describe, expect, it } from "vitest";

import { readIn } from "@/__tests__/language";
import { inSentence, startSentence, upperFirst } from "@/utils/words";

describe("startSentence", () => {
  it.each([
    [
      "could not reach mail.example.com:587: the connection was refused",
      "Could not reach mail.example.com:587: the connection was refused",
    ],
    ["gave up after trying for 24 hours: could not reach it", "Gave up after trying for 24 hours: could not reach it"],
    [
      "mail.example.com refused the sign-in: 535 Authentication failed",
      "mail.example.com refused the sign-in: 535 Authentication failed",
    ],
    ["mail.example.com:2525 did not answer", "mail.example.com:2525 did not answer"],
    ["sam@example.com was refused", "sam@example.com was refused"],
    ["Already a sentence.", "Already a sentence."],
    ["535 Authentication failed", "535 Authentication failed"],
    ["", ""],
  ])("starts %j as a sentence", (words, want) => {
    expect(startSentence(words)).toBe(want);
  });
});

describe("upperFirst", () => {
  it.each([
    ["time zone", "Time zone"],
    ["currency", "Currency"],
    ["today", "Today"],
    ["From name", "From name"],
    ["", ""],
  ])("starts %j with a capital", (words, want) => {
    expect(upperFirst(words)).toBe(want);
  });
});

describe("inSentence", () => {
  it.each([
    ["Office manager", "office manager"],
    ["Outside Bookkeeper", "outside bookkeeper"],
    ["CFO", "CFO"],
    ["VP of Finance", "VP of finance"],
    ["A partner", "a partner"],
    ["", ""],
  ])("puts %j inside a sentence", (words, want) => {
    expect(inSentence(words)).toBe(want);
  });

  it("leaves a title as it was typed in any other language, as German's nouns keep their capitals", () => {
    readIn("de");
    expect(inSentence("Leiterin der Buchhaltung")).toBe("Leiterin der Buchhaltung");
  });
});
