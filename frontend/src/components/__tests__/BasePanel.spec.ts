// SPDX-License-Identifier: Apache-2.0
import { mount, type VueWrapper } from "@vue/test-utils";
import { afterEach, beforeEach, describe, expect, it, vi } from "vitest";
import { defineComponent, h, ref } from "vue";

import BasePanel from "@/components/BasePanel.vue";

// Bootstrap opens and closes a panel on a timer, a few moments in a page without styles, so the tests keep the clock.
const open = ref(false);
const closed = vi.fn();
let wrapper: VueWrapper | null = null;
beforeEach(() => vi.useFakeTimers({ toFake: ["setTimeout", "clearTimeout"] }));
afterEach(() => {
  wrapper?.unmount();
  wrapper = null;
  vi.runOnlyPendingTimers();
  vi.useRealTimers();
  open.value = false;
  closed.mockReset();
});

// A page with a panel on it, open while open is.
const Page = defineComponent({
  setup: () => () =>
    h(
      BasePanel,
      { open: open.value, "onUpdate:open": (v: boolean) => (open.value = v), onClosed: closed },
      { title: () => "Delivery", default: () => h("p", "What became of it") },
    ),
});

const panel = () => document.querySelector<HTMLElement>(".bc-panel")!;
const backdrops = () => document.querySelectorAll(".offcanvas-backdrop").length;
const held = () => document.body.style.overflow;

describe("BasePanel", () => {
  it("opens and closes through open, and says when it is closed by its own button", async () => {
    wrapper = mount(Page);
    expect(panel().querySelector(".offcanvas-title")!.textContent).toBe("Delivery");
    expect(panel().getAttribute("aria-labelledby")).toBe(panel().querySelector(".offcanvas-title")!.id);
    expect(panel().classList.contains("show")).toBe(false);

    open.value = true;
    await wrapper.vm.$nextTick();
    vi.advanceTimersByTime(10);
    expect(panel().classList.contains("show")).toBe(true);
    expect([backdrops(), held()]).toEqual([1, "hidden"]);

    panel().querySelector<HTMLButtonElement>(".btn-close")!.click();
    vi.advanceTimersByTime(400);
    expect(panel().classList.contains("show")).toBe(false);
    expect([open.value, closed.mock.calls.length]).toEqual([false, 1]);
    expect([backdrops(), held()]).toEqual([0, ""]);
  });

  it("lets the page go when it is taken away open", async () => {
    open.value = true;
    wrapper = mount(Page);
    vi.advanceTimersByTime(10);
    expect([backdrops(), held()]).toEqual([1, "hidden"]);
    wrapper.unmount();
    wrapper = null;
    expect([backdrops(), held()]).toEqual([0, ""]);
    expect(closed).not.toHaveBeenCalled();
  });

  it("lets Bootstrap finish opening or closing a panel taken away part of the way", async () => {
    open.value = true;
    wrapper = mount(Page);
    expect(panel().classList.contains("showing")).toBe(true);
    wrapper.unmount();
    wrapper = null;
    expect(() => vi.advanceTimersByTime(400)).not.toThrow();
    expect([backdrops(), held()]).toEqual([0, ""]);

    open.value = true;
    wrapper = mount(Page);
    vi.advanceTimersByTime(10);
    open.value = false;
    await wrapper.vm.$nextTick();
    expect(panel().classList.contains("hiding")).toBe(true);
    wrapper.unmount();
    wrapper = null;
    expect(() => vi.advanceTimersByTime(400)).not.toThrow();
    expect([backdrops(), held()]).toEqual([0, ""]);
    expect(closed).not.toHaveBeenCalled();
  });

  it("lets Bootstrap finish with a panel closed before it had opened, and then taken away", async () => {
    open.value = true;
    wrapper = mount(Page);
    open.value = false;
    await wrapper.vm.$nextTick();
    expect([panel().classList.contains("showing"), panel().classList.contains("hiding")]).toEqual([true, true]);
    wrapper.unmount();
    wrapper = null;
    expect(() => vi.advanceTimersByTime(400)).not.toThrow();
    expect([backdrops(), held()]).toEqual([0, ""]);
  });
});
