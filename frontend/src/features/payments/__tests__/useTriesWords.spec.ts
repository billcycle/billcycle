// SPDX-License-Identifier: Apache-2.0
import { describe, expect, it } from "vitest";
import { createApp, defineComponent, h } from "vue";

import { useTriesWords } from "@/features/payments/composables/useTriesWords";
import { i18n } from "@/i18n";

// The words, as a page that uses them has them.
function words(): ReturnType<typeof useTriesWords> {
  let got: ReturnType<typeof useTriesWords> | null = null;
  const app = createApp(
    defineComponent({
      setup() {
        got = useTriesWords();
        return () => h("div");
      },
    }),
  );
  app.use(i18n);
  app.mount(document.createElement("div"));
  return got!;
}

describe("autopay's tries in words", () => {
  // Settings allow seven tries at most, but staff's Try now adds its own, so a place past the words is numbered.
  it.each([
    [1, "first"],
    [3, "third"],
    [4, "fourth"],
    [10, "tenth"],
    [11, "11th"],
    [22, "22nd"],
  ])("name try %i's place as %s", (n, place) => {
    expect(words().nth(n)).toBe(place);
  });
});
