// SPDX-License-Identifier: Apache-2.0
import { mount } from "@vue/test-utils";
import { describe, expect, it, vi } from "vitest";
import { defineComponent, nextTick, ref } from "vue";

import { useLateEmit } from "@/composables/useLateEmit";

type Said = (event: "voided", number: string, by: string) => void;
let say!: Said;
const PageWindow = defineComponent({
  emits: ["voided"],
  setup(_, { emit }) {
    say = useLateEmit(emit as Said);
  },
  template: "<p>Void this invoice?</p>",
});

// page is a page with a window on it while shown, and what the page hears from the window.
function page(listens = "@voided='heard'") {
  const heard = vi.fn();
  const shown = ref(true);
  const wrapper = mount(
    defineComponent({
      components: { PageWindow },
      setup: () => ({ heard, shown }),
      template: `<div><PageWindow v-if="shown" ${listens} /></div>`,
    }),
  );
  return { wrapper, heard, shown };
}

describe("what a component emits late", () => {
  it("is heard as any other while the component is there", () => {
    const { wrapper, heard } = page();
    say("voided", "INV-2026-0412", "Sam Ortiz");
    expect(heard.mock.calls).toEqual([["INV-2026-0412", "Sam Ortiz"]]);
    expect(wrapper.getComponent(PageWindow).emitted("voided")).toEqual([["INV-2026-0412", "Sam Ortiz"]]);
  });

  it("is heard once the component has been taken away, or its page has", async () => {
    const first = page();
    first.shown.value = false;
    await nextTick();
    say("voided", "INV-2026-0412", "Sam Ortiz");
    expect(first.heard.mock.calls).toEqual([["INV-2026-0412", "Sam Ortiz"]]);

    const second = page();
    second.wrapper.unmount();
    say("voided", "INV-2026-0406", "Lee Chen");
    expect(second.heard.mock.calls).toEqual([["INV-2026-0406", "Lee Chen"]]);
  });

  it("is heard by nobody where nobody listens", () => {
    const { wrapper, heard } = page("");
    wrapper.unmount();
    say("voided", "INV-2026-0412", "Sam Ortiz");
    expect(heard).not.toHaveBeenCalled();
  });
});
