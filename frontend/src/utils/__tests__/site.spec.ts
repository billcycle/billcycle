// SPDX-License-Identifier: Apache-2.0
import { afterEach, describe, expect, it } from "vitest";

import { sitePage } from "@/utils/site";

afterEach(() => {
  document.head.innerHTML = "";
});

describe("sitePage", () => {
  it.each([
    ["no tag, as in development", "", "/sign-in"],
    ["admin beside the site", '<meta name="billcycle-site" content="" />', "/sign-in"],
    [
      "admin at an address of its own",
      '<meta name="billcycle-site" content="https://billing.fjord.example" />',
      "https://billing.fjord.example/sign-in",
    ],
  ])("is where the site's page is, with %s", (_, head, want) => {
    document.head.innerHTML = head;
    expect(sitePage("/sign-in")).toBe(want);
  });
});
