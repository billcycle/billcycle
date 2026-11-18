// SPDX-License-Identifier: Apache-2.0
import { mount } from "@vue/test-utils";
import { describe, expect, it, vi } from "vitest";
import { defineComponent, nextTick, ref } from "vue";

import { useHandOn } from "@/composables/useHandOn";

// shown is a window that is open, and what it has told its page.
function shown() {
  const open = ref(true);
  const told = vi.fn<(number: string, by: string) => void>();
  let parts!: { handOn: (number: string, by: string) => void; closed: () => void };
  const wrapper = mount(
    defineComponent({
      setup() {
        parts = useHandOn(open, told);
      },
      template: "<p>Void this invoice?</p>",
    }),
  );
  return { open, told, wrapper, ...parts };
}

describe("a window that hands on what came of it", () => {
  it("closes first, and tells its page once it has gone, and only once", () => {
    const { open, told, handOn, closed } = shown();
    handOn("INV-2026-0412", "Sam Ortiz");
    expect(open.value).toBe(false);
    expect(told).not.toHaveBeenCalled();
    closed();
    expect(told.mock.calls).toEqual([["INV-2026-0412", "Sam Ortiz"]]);
    closed();
    expect(told).toHaveBeenCalledTimes(1);
  });

  it("tells it at once when the window was closed before the answer came", () => {
    const { open, told, handOn, closed } = shown();
    open.value = false;
    closed();
    expect(told).not.toHaveBeenCalled();
    handOn("INV-2026-0412", "Sam Ortiz");
    expect(told.mock.calls).toEqual([["INV-2026-0412", "Sam Ortiz"]]);
  });

  it("tells it at once when the window went with its page, which leaves it open", () => {
    const { open, told, wrapper, handOn } = shown();
    wrapper.unmount();
    handOn("INV-2026-0412", "Sam Ortiz");
    expect(told.mock.calls).toEqual([["INV-2026-0412", "Sam Ortiz"]]);
    expect(open.value).toBe(true);
  });

  it("tells it all the same when the window goes with its page while it closes, or opens again before it has gone", async () => {
    const left = shown();
    left.handOn("INV-2026-0412", "Sam Ortiz");
    left.wrapper.unmount();
    expect(left.told.mock.calls).toEqual([["INV-2026-0412", "Sam Ortiz"]]);

    const again = shown();
    again.handOn("INV-2026-0406", "Lee Chen");
    await nextTick();
    again.open.value = true;
    await nextTick();
    expect(again.told.mock.calls).toEqual([["INV-2026-0406", "Lee Chen"]]);
    again.closed();
    expect(again.told).toHaveBeenCalledTimes(1);
  });
});
