// SPDX-License-Identifier: Apache-2.0
import { describe, expect, it } from "vitest";
import { ref } from "vue";

import { notices } from "@/__tests__/notices";
import { onPage } from "@/__tests__/onPage";
import { ApiError } from "@/api/http";
import { usePageToasts } from "@/composables/usePageToasts";
import { useWhyNot } from "@/composables/useWhyNot";
import { en } from "@/content/locales/en";

const paid = new ApiError(409, "This invoice has been paid.", "conflict");

describe("why something was not done", () => {
  it("is for its place on the page to say, and is said there alone while that is seen", () => {
    const { made: whyNot } = onPage(() => useWhyNot());
    expect(whyNot(paid)).toBe("This invoice has been paid.");
    expect(whyNot(new TypeError("Failed to fetch"))).toBe(en.errors.unreachable);
    expect(notices()).toEqual([]);
  });

  it("is said in a notice too once the window it would be said in is closed, and not while that is open", () => {
    const open = ref(true);
    const { made: whyNot } = onPage(() => useWhyNot(open));
    whyNot(paid);
    expect(notices()).toEqual([]);
    open.value = false;
    expect(whyNot(paid)).toBe("This invoice has been paid.");
    expect(notices()).toEqual(["This invoice has been paid."]);
  });

  it("is said in a notice, naming what the page was of, once the page has been left with its window open", () => {
    const { made: whyNot, leave } = onPage(() => {
      usePageToasts(() => "INV-2026-0412");
      return useWhyNot(ref(true));
    });
    leave();
    expect(whyNot(paid)).toBe("This invoice has been paid.");
    expect(notices()).toEqual(["INV-2026-0412 This invoice has been paid."]);
  });

  it("is always said in a notice where the page has no place for it", () => {
    const { made: whyNot } = onPage(() => useWhyNot(false));
    whyNot(paid);
    expect(notices()).toEqual(["This invoice has been paid."]);
  });

  it("is said in the words given, where the server's are not the ones to say", () => {
    const { made: whyNot } = onPage(() => useWhyNot(false));
    expect(whyNot(paid, "Nothing is due on it any more.")).toBe("Nothing is due on it any more.");
    expect(whyNot(paid, "")).toBe("This invoice has been paid.");
    expect(notices()).toEqual(["Nothing is due on it any more.", "This invoice has been paid."]);
  });
});
