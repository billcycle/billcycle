// SPDX-License-Identifier: Apache-2.0
import { describe, expect, it } from "vitest";
import { createApp, defineComponent, h } from "vue";

import type { LateFeeRule } from "@/features/invoices/api";
import { useLateFeeWords } from "@/features/invoices/composables/useLateFeeWords";
import { i18n } from "@/i18n";

// The words, as a page that uses them has them.
function words(): ReturnType<typeof useLateFeeWords> {
  let got: ReturnType<typeof useLateFeeWords> | null = null;
  const app = createApp(
    defineComponent({
      setup() {
        got = useLateFeeWords();
        return () => h("div");
      },
    }),
  );
  app.use(i18n);
  app.mount(document.createElement("div"));
  return got!;
}

// The drawing's rule: 1.5% a month, at least $25.00, from 14 days after the due date, at most 3 times.
const drawn: LateFeeRule = { percent: 1.5, smallest: 2500, after: 14, every: 30, most: 3 };

describe("the late fee's rule in words", () => {
  it.each<[string, Partial<LateFeeRule>, string, string]>([
    [
      "as the drawing has it",
      {},
      "1.5% a month, at least $25.00",
      "A late fee of 1.5% a month, at least $25.00, is added from 14 days after the due date.",
    ],
    [
      "every few days, from the day after the due date",
      { every: 14, after: 1 },
      "1.5% every 14 days, at least $25.00",
      "A late fee of 1.5% every 14 days, at least $25.00, is added from 1 day after the due date.",
    ],
    [
      "every day",
      { every: 1 },
      "1.5% every day, at least $25.00",
      "A late fee of 1.5% every day, at least $25.00, is added from 14 days after the due date.",
    ],
    [
      "once, the fee alone",
      { most: 1 },
      "1.5%, at least $25.00",
      "A late fee of 1.5%, at least $25.00, is added from 14 days after the due date.",
    ],
    [
      "with no smallest fee",
      { smallest: 0, percent: 2.25 },
      "2.25% a month",
      "A late fee of 2.25% a month is added from 14 days after the due date.",
    ],
    [
      "a fixed fee, the smallest alone",
      { percent: 0 },
      "$25.00 a month",
      "A late fee of $25.00 a month is added from 14 days after the due date.",
    ],
  ])("are said %s", (_, more, rule, sentence) => {
    const w = words();
    expect(w.rule({ ...drawn, ...more }, "USD")).toBe(rule);
    expect(w.sentence({ ...drawn, ...more }, "USD")).toBe(sentence);
  });

  it("say when the first fee comes and how many an invoice takes at most", () => {
    const w = words();
    expect(w.after(drawn)).toBe("14 days");
    expect(w.after({ ...drawn, after: 1 })).toBe("1 day");
    expect(w.most(drawn)).toBe("at most 3 times");
    expect(w.most({ ...drawn, most: 1 })).toBe("once");
  });

  it("say amounts in the invoice's currency", () => {
    expect(words().rule({ ...drawn, smallest: 2000 }, "EUR")).toBe("1.5% a month, at least €20.00");
  });
});
