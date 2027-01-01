// SPDX-License-Identifier: Apache-2.0
import { DOMWrapper, flushPromises, mount, type VueWrapper } from "@vue/test-utils";
import { afterEach, beforeEach, describe, expect, it, vi } from "vitest";

import { answer, asked, type Answers } from "@/__tests__/answer";
import { json } from "@/__tests__/staff";
import type { Back } from "@/features/credit-notes/api";
import RefundNoteModal from "@/features/credit-notes/components/RefundNoteModal.vue";

import { check, creditNote, mastercard, paypal } from "./creditNotes";

const fetchMock = vi.fn<typeof fetch>();
beforeEach(() => {
  vi.stubGlobal("fetch", fetchMock);
  vi.setSystemTime(new Date(2026, 11, 8, 12, 0));
});
let wrapper: VueWrapper | null = null;
afterEach(() => {
  wrapper?.unmount();
  wrapper = null;
  fetchMock.mockReset();
  vi.unstubAllGlobals();
  vi.useRealTimers();
});

const REFUND = "POST /admin/credit-notes/CN-2026-0007/refund";
const refunded = creditNote({
  status: "refunded",
  unused: 0,
  refunds: [{ amount: 15_000, on: "2026-12-08", at: "2026-12-08T17:00:00Z", by: "Sam Ortiz", payment: mastercard }],
});

// once is when the window next says it has opened or closed: Bootstrap takes a moment over each.
async function once(el: Element, event: "shown.bs.modal" | "hidden.bs.modal"): Promise<void> {
  await new Promise<void>((resolve) => el.addEventListener(event, () => resolve(), { once: true }));
  await flushPromises();
}
const win = () => new DOMWrapper(document.body.querySelector<HTMLElement>(".modal")!);
const refundButton = () => win().get<HTMLButtonElement>(".modal-footer .btn-danger");
const says = () =>
  win()
    .findAll(".modal-body p")
    .map((p) => p.text());

async function open(back: Back = { payment: mastercard, amount: 21_000 }, answers: Answers = { [REFUND]: refunded }) {
  answer(fetchMock, answers);
  wrapper = mount(RefundNoteModal, {
    props: { open: false, number: "CN-2026-0007", currency: "USD", unused: 15_000, back },
    attachTo: document.body,
  });
  const shown = once(win().element, "shown.bs.modal");
  await wrapper.setProps({ open: true });
  await shown;
  return wrapper;
}

describe("the credit note's refund window", () => {
  it("says how much goes back, through which payment, and how the money gets there", async () => {
    await open();
    expect(win().get(".modal-title").text()).toBe("Refund CN-2026-0007?");
    expect(says()).toEqual([
      "$150.00 goes back through PAY-2026-0301, paid Oct 2 by Mastercard ••8812.",
      "The money goes back to Mastercard ••8812 in 5 to 10 days.",
    ]);
    // The payment and the card it was paid with each stay on one line.
    expect(
      win()
        .findAll(".modal-body .text-nowrap")
        .map((x) => x.text()),
    ).toEqual(["PAY-2026-0301", "Mastercard ••8812"]);
    expect(
      win()
        .findAll(".modal-footer button")
        .map((b) => b.text()),
    ).toEqual(["Cancel", "Refund $150.00"]);
  });

  it("says what the payment has no room for stays credit, and that a payment by hand goes back outside BillCycle", async () => {
    await open({ payment: check, amount: 10_000 });
    expect(says()).toEqual([
      "$100.00 goes back through PAY-2026-0412, paid Nov 20 by Check 3134. The $50.00 left stays as account credit.",
      "BillCycle sends nothing back itself: return the money by check or transfer, and this records that it went.",
    ]);
    expect(refundButton().text()).toBe("Refund $100.00");
  });

  it("says one paid with PayPal goes back through PayPal, to the account it came from", async () => {
    await open({ payment: paypal, amount: 31_000 });
    expect(says()).toEqual([
      "$150.00 goes back through PAY-2026-0418, paid Dec 3 by PayPal.",
      "The money goes back to stay@blueheroninn.example through PayPal.",
    ]);
  });

  it("says one paid with PayPal goes back through PayPal when PayPal named no account", async () => {
    await open({ payment: { ...paypal, payer_email: "" }, amount: 31_000 });
    expect(says()[1]).toBe("The money goes back through PayPal.");
  });

  it("refunds it, and says so once the window has closed", async () => {
    const w = await open();
    const hidden = once(win().element, "hidden.bs.modal");
    await win().get("form").trigger("submit");
    await flushPromises();
    expect(asked(fetchMock)).toEqual([REFUND]);
    expect(w.emitted("refunded")).toBeUndefined();
    await hidden;
    expect(w.emitted("refunded")).toEqual([[refunded]]);
  });

  it("says what the server refused, and starts afresh the next time it opens", async () => {
    const w = await open(undefined, {
      [REFUND]: () => json({ error: "Nothing Summit Peak HOA paid can take a refund now.", code: "conflict" }, 409),
    });
    await win().get("form").trigger("submit");
    await flushPromises();
    expect(win().get(".alert-danger").text()).toBe("Nothing Summit Peak HOA paid can take a refund now.");
    expect(refundButton().element.disabled).toBe(false);
    const hidden = once(win().element, "hidden.bs.modal");
    await win().get(".modal-footer button").trigger("click");
    await hidden;
    expect(w.emitted("refunded")).toBeUndefined();
    await w.setProps({ open: false });
    const shown = once(win().element, "shown.bs.modal");
    await w.setProps({ open: true });
    await shown;
    expect(win().find(".alert-danger").exists()).toBe(false);
  });

  it("refunds once however often it is asked while refunding", async () => {
    let release: (r: Response) => void = () => {};
    await open(undefined, {
      [REFUND]: () => new Promise<Response>((resolve) => (release = resolve)) as unknown as Response,
    });
    await win().get("form").trigger("submit");
    expect(refundButton().element.disabled).toBe(true);
    await win().get("form").trigger("submit");
    expect(fetchMock).toHaveBeenCalledTimes(1);
    const hidden = once(win().element, "hidden.bs.modal");
    release(json(refunded));
    await flushPromises();
    await hidden;
  });

  it("tells of money given back after the window was closed while it was going", async () => {
    let release: (r: Response) => void = () => {};
    const w = await open(undefined, {
      [REFUND]: () => new Promise<Response>((resolve) => (release = resolve)) as unknown as Response,
    });
    await win().get("form").trigger("submit");
    const hidden = once(win().element, "hidden.bs.modal");
    await win().get('[data-bs-dismiss="modal"]').trigger("click");
    await hidden;
    expect(w.emitted("refunded")).toBeUndefined();
    release(json(refunded));
    await flushPromises();
    expect(w.emitted("refunded")).toEqual([[refunded]]);
  });
});
