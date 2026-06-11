// SPDX-License-Identifier: Apache-2.0
import { describe, expect, it } from "vitest";
import { createApp, defineComponent, h } from "vue";

import { useDayList } from "@/composables/useDayList";
import { i18n } from "@/i18n";

// words is what dayList writes for days, as a component that uses it has it.
function words(days: string[]): string {
  let said = "";
  const app = createApp(
    defineComponent({
      setup() {
        said = useDayList()(days);
        return () => h("p");
      },
    }),
  );
  app.use(i18n).mount(document.createElement("div"));
  app.unmount();
  return said;
}

describe("days in a list", () => {
  it.each([
    { days: [], want: "" },
    { days: ["14"], want: "14" },
    { days: ["3", "7"], want: "3 and 7" },
    { days: ["3", "7", "14"], want: "3, 7 and 14" },
    { days: ["1", "3", "7", "14"], want: "1, 3, 7 and 14" },
  ])("writes $days as $want, with no comma before the last", ({ days, want }) => {
    expect(words(days)).toBe(want);
  });
});
