// SPDX-License-Identifier: Apache-2.0
import { createPinia, setActivePinia } from "pinia";
import { beforeEach, describe, expect, it } from "vitest";
import { createApp, defineComponent, h } from "vue";

import type { Reminded } from "@/features/invoices/api";
import { useReminded } from "@/features/invoices/composables/useReminded";
import { i18n } from "@/i18n";
import { useToastsStore } from "@/stores/toasts";

// The toast, as a page that uses it has it.
function told(): ReturnType<typeof useReminded> {
  let got: ReturnType<typeof useReminded> | null = null;
  const app = createApp(
    defineComponent({
      setup() {
        got = useReminded();
        return () => h("div");
      },
    }),
  );
  app.use(i18n);
  app.mount(document.createElement("div"));
  return got!;
}

beforeEach(() => setActivePinia(createPinia()));

const reminded = (more: Partial<Reminded>): Reminded => ({ sent: 0, left_out: 0, today: 0, not_open: 0, ...more });

describe("what reminding several came to", () => {
  it.each([
    ["every one sent", reminded({ sent: 3 }), "Sent reminders for 3 invoices.", undefined],
    ["one sent", reminded({ sent: 1 }), "Sent a reminder for 1 invoice.", undefined],
    [
      "some passed over, and why",
      reminded({ sent: 2, left_out: 1, today: 1200 }),
      "Sent reminders for 2 invoices.",
      "Passed over: 1 left out of reminders and 1,200 reminded today already.",
    ],
    [
      "every one passed over",
      reminded({ left_out: 2, today: 1, not_open: 1 }),
      "No reminders sent.",
      "Passed over: 2 left out of reminders, 1 reminded today already, and 1 no longer open.",
    ],
  ])("says %s", (_, r, message, detail) => {
    told()(r);
    expect(useToastsStore().items.map((t) => [t.kind, t.message, t.detail])).toEqual([["success", message, detail]]);
  });
});
