// SPDX-License-Identifier: Apache-2.0
import { describe, expect, it } from "vitest";

import { duration, seconds } from "@/utils/durations";

describe("durations", () => {
  it.each([
    ["15s", 15],
    ["1m", 60],
    ["1m30s", 90],
    ["5m", 300],
    ["1h", 3600],
    ["24h", 86400],
    ["1h0m15s", 3615],
  ])("reads %s as %d seconds, and writes it back the same", (text, n) => {
    expect(seconds(text)).toBe(n);
    expect(duration(n)).toBe(text);
  });

  it.each(["", "fifteen", "15", "15 seconds", "s"])("reads %j as no duration", (text) => {
    expect(seconds(text)).toBeNaN();
  });
});
