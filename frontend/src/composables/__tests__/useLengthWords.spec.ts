// SPDX-License-Identifier: Apache-2.0
import { describe, expect, it } from "vitest";
import { createApp, defineComponent, h } from "vue";

import { useLengthWords, type LengthOptions, type Unit } from "@/composables/useLengthWords";
import { i18n } from "@/i18n";

// words is what lengthWords writes for a length, as a component that uses it has it, in units no larger than largest.
function words(length: string, largest?: Unit, options?: LengthOptions): string {
  let said = "";
  const app = createApp(
    defineComponent({
      setup() {
        said = useLengthWords(largest, options)(length);
        return () => h("p");
      },
    }),
  );
  app.use(i18n).mount(document.createElement("div"));
  app.unmount();
  return said;
}

describe("lengths in words", () => {
  it.each([
    { length: "1m", want: "1 minute" },
    { length: "15m", want: "15 minutes" },
    { length: "1h", want: "1 hour" },
    { length: "90m", want: "90 minutes" },
    { length: "12h", want: "12 hours" },
    { length: "24h", want: "1 day" },
    { length: "168h", want: "7 days" },
    { length: "720h", want: "30 days" },
    { length: "2160h", want: "90 days" },
    { length: "8760h", want: "1 year" },
    { length: "17520h", want: "2 years" },
    { length: "90s", want: "2 minutes" },
  ])("writes $length as $want, in the largest unit it is whole in", ({ length, want }) => {
    expect(words(length)).toBe(want);
  });

  it.each(["", "soon", "0m", "-5m"])("writes %j, which is no length, as it is", (length) => {
    expect(words(length)).toBe(length);
  });

  it.each([
    { length: "24h", largest: "hours", want: "24 hours" },
    { length: "1440m", largest: "hours", want: "24 hours" },
    { length: "1h", largest: "hours", want: "1 hour" },
    { length: "90m", largest: "hours", want: "90 minutes" },
    { length: "720h", largest: "days", want: "30 days" },
    { length: "2h", largest: "minutes", want: "120 minutes" },
  ] as const)("writes $length as $want, in units no larger than $largest", ({ length, largest, want }) => {
    expect(words(length, largest)).toBe(want);
  });

  it.each([
    { length: "1h", want: "an hour" },
    { length: "60m", want: "an hour" },
    { length: "4h", want: "4 hours" },
    { length: "24h", want: "24 hours" },
    { length: "15m", want: "15 minutes" },
    { length: "1m", want: "1 minute" },
  ])("writes $length as $want in a sentence", ({ length, want }) => {
    expect(words(length, "hours", { inSentence: true })).toBe(want);
  });
});
