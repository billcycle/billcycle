// SPDX-License-Identifier: Apache-2.0
import { flushPromises, mount, type VueWrapper } from "@vue/test-utils";
import { afterEach, describe, expect, it, vi } from "vitest";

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

// outOfSight is once Bootstrap has hidden a closing window, as it does before it takes the backdrop away and says the
// window is hidden: the end of the window's own transition. Ask for it before what closes the window.
const outOfSight = () =>
  new Promise<void>((resolve) => win()!.addEventListener("transitionend", () => resolve(), { once: true }));

// mounted mounts the window as a page would, through v-model:open: what the window says through open becomes open.
async function mounted(open = false): Promise<VueWrapper> {
  wrapper = mount(BaseModal, {
    props: {
      open,
      title: "Record a payment",
      "onUpdate:open": (value: boolean) => wrapper?.setProps({ open: value }),
    },
    slots: { default: "<label>Amount <input /></label>", footer: '<button type="submit">Record</button>' },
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

  it("leaves the focus in a field somebody is in before it has opened", async () => {
    const w = await mounted();
    const amount = win()!.querySelector<HTMLInputElement>("input")!;
    // Opened with nobody in a field, the window has the focus, and says it is open for a field to take it.
    let shown = once("shown.bs.modal");
    await w.setProps({ open: true });
    await shown;
    expect(document.activeElement).toBe(win());
    expect(w.emitted("shown")).toHaveLength(1);
    const hidden = once("hidden.bs.modal");
    await w.setProps({ open: false });
    await hidden;
    shown = once("shown.bs.modal");
    await w.setProps({ open: true });
    // The window is there to click in once its backdrop is, and is opening for a moment yet.
    const backdrop = document.body.querySelector(".modal-backdrop")!;
    backdrop.addEventListener("transitionend", () => amount.focus(), { once: true });
    await shown;
    expect(document.activeElement).toBe(amount);
    expect(w.emitted("shown")).toHaveLength(1);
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
    await vi.waitFor(() => {
      expect(win()).toBeNull();
      expect(document.body.querySelector(".modal-backdrop")).toBeNull();
      expect(document.body.classList.contains("modal-open")).toBe(false);
    });
  });

  it("says through open that it has closed when its own close button closes it, and opens again through open", async () => {
    const w = await mounted();
    const shown = once("shown.bs.modal");
    await w.setProps({ open: true });
    await shown;
    const hidden = once("hidden.bs.modal");
    win()!.querySelector<HTMLElement>(".btn-close")!.click();
    await hidden;
    expect(w.emitted("update:open")).toEqual([[false]]);
    expect(w.props()).toMatchObject({ open: false });
    expect(w.emitted("closed")).toEqual([[]]);
    const again = once("shown.bs.modal");
    await w.setProps({ open: true });
    await again;
    expect(win()!.classList.contains("show")).toBe(true);
  });

  // Bootstrap does nothing with a window asked to close while it opens, which would leave it open while open says it
  // is closed: it closes once it has opened.
  it("closes once it has opened, when it is closed while it opens", async () => {
    const w = await mounted();
    const hidden = once("hidden.bs.modal");
    await w.setProps({ open: true });
    await w.setProps({ open: false });
    await hidden;
    expect(w.emitted("shown")).toEqual([[]]);
    expect(w.emitted("closed")).toEqual([[]]);
    expect(w.emitted("update:open")).toBeUndefined();
    expect(win()!.classList.contains("show")).toBe(false);
    expect(document.body.querySelector(".modal-backdrop")).toBeNull();
    expect(document.body.classList.contains("modal-open")).toBe(false);
  });

  // Bootstrap opens a window asked to open while it closes as soon as the window is out of sight, while its backdrop is
  // still going: the closing's end then takes the opening window's backdrop and the hold on the page's scrolling, and
  // says the window has gone after it has opened again. Instead it opens once it has closed, and it has not gone for
  // whatever waits on closed.
  it("opens again once it has closed, when it is opened while it closes", async () => {
    const w = await mounted();
    const shown = once("shown.bs.modal");
    await w.setProps({ open: true });
    await shown;
    const hiding = outOfSight();
    await w.setProps({ open: false });
    await hiding;
    const again = once("shown.bs.modal");
    await w.setProps({ open: true });
    await again;
    expect(w.emitted("shown")).toEqual([[], []]);
    expect(w.emitted("closed")).toBeUndefined();
    expect(w.emitted("update:open")).toBeUndefined();
    expect(win()!.classList.contains("show")).toBe(true);
    expect(document.body.querySelector(".modal-backdrop")).not.toBeNull();
    expect(document.body.classList.contains("modal-open")).toBe(true);
  });

  // The same window taken away before it opens again is let go once it has closed: let go while Bootstrap had still to
  // open it, Bootstrap would open it with nothing to open, an error on the page.
  it("is let go once it has closed, when it is taken away after it was opened while it closes", async () => {
    const w = await mounted();
    const shown = once("shown.bs.modal");
    await w.setProps({ open: true });
    await shown;
    const hiding = outOfSight();
    await w.setProps({ open: false });
    await hiding;
    await w.setProps({ open: true });
    w.unmount();
    wrapper = null;
    await settled();
    expect(win()).toBeNull();
    expect(document.body.querySelector(".modal-backdrop")).toBeNull();
    expect(document.body.classList.contains("modal-open")).toBe(false);
  });
});
