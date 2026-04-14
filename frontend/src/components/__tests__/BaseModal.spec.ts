// SPDX-License-Identifier: Apache-2.0
import { flushPromises, mount, type VueWrapper } from "@vue/test-utils";
import { afterEach, describe, expect, it } from "vitest";

import BaseModal from "@/components/BaseModal.vue";

let wrapper: VueWrapper | null = null;
afterEach(() => {
  wrapper?.unmount();
  wrapper = null;
  document.body.innerHTML = "";
  document.body.className = "";
  document.body.removeAttribute("style");
});

// The window, by its class, wherever it is on the page.
const win = () => document.body.querySelector<HTMLElement>(".modal");
// once is when the window next says it has opened or closed: Bootstrap takes a moment over each.
async function once(event: "shown.bs.modal" | "hidden.bs.modal"): Promise<void> {
  await new Promise<void>((resolve) => win()!.addEventListener(event, () => resolve(), { once: true }));
  await flushPromises();
}
// settled is once whatever Bootstrap had still to do is done: in jsdom it finishes a transition a moment after it
// starts, as nothing there takes time to draw.
const settled = () => new Promise<void>((resolve) => setTimeout(resolve, 50));

async function mounted(open = false): Promise<VueWrapper> {
  wrapper = mount(BaseModal, {
    props: { open, title: "Record a payment" },
    slots: { default: "<p>Inside</p>", footer: '<button type="submit">Record</button>' },
    attachTo: document.body,
  });
  await flushPromises();
  return wrapper;
}

describe("a window", () => {
  it("opens and closes through open, and says when it has", async () => {
    const w = await mounted();
    expect(win()!.classList.contains("show")).toBe(false);
    const shown = once("shown.bs.modal");
    await w.setProps({ open: true });
    await shown;
    expect(w.emitted("shown")).toEqual([[]]);
    expect(win()!.classList.contains("show")).toBe(true);
    expect(win()!.querySelector(".modal-title")!.textContent).toBe("Record a payment");
    expect(document.body.querySelector(".modal-backdrop")).not.toBeNull();
    const hidden = once("hidden.bs.modal");
    await w.setProps({ open: false });
    await hidden;
    expect(w.emitted("closed")).toEqual([[]]);
    expect(document.body.querySelector(".modal-backdrop")).toBeNull();
    expect(document.body.classList.contains("modal-open")).toBe(false);
  });

  it("takes with it what Bootstrap put on the page when it is taken away open", async () => {
    const w = await mounted();
    const shown = once("shown.bs.modal");
    await w.setProps({ open: true });
    await shown;
    w.unmount();
    wrapper = null;
    expect(win()).toBeNull();
    expect(document.body.querySelector(".modal-backdrop")).toBeNull();
    expect(document.body.classList.contains("modal-open")).toBe(false);
  });

  // A page can take a window away the moment it starts closing (a window that hands over to another, a test that ends
  // there). Bootstrap finishes closing it a moment later, on its element, which it would no longer have, had the window
  // been let go of at once: that would be an error on the page.
  it("finishes closing before it is let go, when it is taken away while it closes", async () => {
    const w = await mounted();
    const shown = once("shown.bs.modal");
    await w.setProps({ open: true });
    await shown;
    await w.setProps({ open: false });
    w.unmount();
    wrapper = null;
    await settled();
    expect(win()).toBeNull();
    expect(document.body.querySelector(".modal-backdrop")).toBeNull();
    expect(document.body.classList.contains("modal-open")).toBe(false);
  });

  // Bootstrap puts a window it is opening back on the page to open it, so one taken away while it opens is taken away
  // again once it has, with its backdrop and the hold on the page's scrolling.
  it("is taken away again once it has opened, when it is taken away while it opens", async () => {
    const w = await mounted();
    await w.setProps({ open: true });
    w.unmount();
    wrapper = null;
    await settled();
    expect(win()).toBeNull();
    expect(document.body.querySelector(".modal-backdrop")).toBeNull();
    expect(document.body.classList.contains("modal-open")).toBe(false);
  });
});
