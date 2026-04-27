// SPDX-License-Identifier: Apache-2.0
import { describe, expect, it } from "vitest";

import { callName } from "@/utils/names";

describe("callName", () => {
  it.each([
    ["Dana Whitlock", "Dana"],
    ["  Marcus   Lee ", "Marcus"],
    ["Dr. Elena Park", "Dr. Park"],
    ["dr Elena Park", "dr Park"],
    ["Cher", "Cher"],
    ["Dr.", "Dr."],
    ["", ""],
  ])("calls %j %j", (name, called) => {
    expect(callName(name)).toBe(called);
  });
});
