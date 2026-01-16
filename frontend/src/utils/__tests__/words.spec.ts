// SPDX-License-Identifier: Apache-2.0
import { describe, expect, it } from "vitest";

import { startSentence } from "@/utils/words";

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
