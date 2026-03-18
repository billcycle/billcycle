// SPDX-License-Identifier: Apache-2.0
import { DOMWrapper, flushPromises, mount, type VueWrapper } from "@vue/test-utils";
import { afterEach, beforeEach, describe, expect, it, vi } from "vitest";

import { answer, sent, type Answers } from "@/__tests__/answer";
import { json } from "@/__tests__/staff";
import RefundModal from "@/features/payments/components/RefundModal.vue";

import { payment } from "./payments";

const fetchMock = vi.fn<typeof fetch>();
// The day the payment came is said as this year's, which leaves the year out, on the tests' today.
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
  document.body.innerHTML = "";
});

const REFUND = "POST /admin/payments/PAY-2026-0414/refunds";
// The payment giving $50.00 back from check 3134 leaves, as the server answers it.
const refunded = payment({
  status: "part_refunded",
  refundable: 110625,
  refunds: [
    {
      amount: 5000,
      reason: "customer_asked",
      note: "",
      refunded_on: "2026-12-08",
      refunded_by: "Sam Ortiz",
      invoices: [{ number: "INV-2026-0402", title: "Contract review, November", amount: 5000 }],
    },
  ],
});
const refused = (error: string, field?: string) => () =>
  json({ error, code: "validation", details: field ? { field } : {} }, 422);

// once is when the window next says it has opened or closed: Bootstrap takes a moment over each.
async function once(el: Element, event: "shown.bs.modal" | "hidden.bs.modal"): Promise<void> {
  await new Promise<void>((resolve) => el.addEventListener(event, () => resolve(), { once: true }));
  await flushPromises();
}
const win = () => new DOMWrapper(document.body.querySelector<HTMLElement>(".modal")!);
// A field by the words its label starts with.
function field<T extends Element>(label: string) {
  const named = win()
    .findAll("label")
    .find((l) => l.text().startsWith(label))!;
  return win().get<T>(`[id="${named.attributes("for")}"]`);
}
const all = () => field<HTMLInputElement>("All of it");
const part = () => field<HTMLInputElement>("Part of it");
const amount = () => field<HTMLInputElement>("Amount");
const why = () => field<HTMLSelectElement>("Why");
const note = () => field<HTMLInputElement>("Note");
const refundButton = () => win().get<HTMLButtonElement>('.modal-footer button[type="submit"]');
const feedback = () =>
  win()
    .findAll(".invalid-feedback, .text-danger")
    .map((f) => f.text());
const labels = () =>
  win()
    .findAll("label")
    .map((l) => l.text());
async function submit(closes = true): Promise<void> {
  const hidden = closes ? once(win().element, "hidden.bs.modal") : null;
  await win().get("form").trigger("submit");
  await flushPromises();
  await hidden;
}

// The window over check 3134, $1,156.25 from Kestrel Law shared between two invoices, none of it given back yet.
const over = {
  number: "PAY-2026-0414",
  paid: 115625,
  refundable: 115625,
  currency: "USD",
  receivedOn: "2026-12-06",
  method: "check",
  reference: "3134",
  invoices: 2,
};
async function open(answers: Answers = { [REFUND]: refunded }, more: Partial<typeof over & { invoice: string }> = {}) {
  answer(fetchMock, answers);
  wrapper = mount(RefundModal, { props: { open: false, ...over, ...more }, attachTo: document.body });
  const shown = once(win().element, "shown.bs.modal");
  await wrapper.setProps({ open: true });
  await shown;
  return wrapper;
}

describe("the refund window", () => {
  it("says what the payment was, offers all of it back because the customer asked, and says on its button how much", async () => {
    await open();
    expect(win().get(".modal-title").text()).toBe("Refund a payment");
    expect(win().get(".modal-body p").text()).toBe("$1,156.25, paid Dec 6 by Check 3134.");
    expect(labels()).toEqual(["All of it, $1,156.25", "Part of it", "Why", "Note (optional)"]);
    expect(all().element.checked).toBe(true);
    expect(part().element.checked).toBe(false);
    expect(why().element.value).toBe("customer_asked");
    expect(
      why()
        .findAll("option")
        .map((o) => [o.attributes("value"), o.text()]),
    ).toEqual([
      ["billed_by_mistake", "Billed by mistake"],
      ["not_delivered", "Service not delivered"],
      ["customer_asked", "Customer asked"],
      ["other", "Other"],
    ]);
    expect(note().element.value).toBe("");
    // Recorded by hand, the money goes back outside BillCycle; it paid two invoices, which both become due again.
    expect(win().get(".modal-body p.small").text()).toBe(
      "BillCycle sends nothing back itself: return the money by check or transfer, and this records that it went. " +
        "It comes off the invoices it paid, the last first, which become due again for it.",
    );
    expect(
      win()
        .findAll(".modal-footer button")
        .map((b) => b.text()),
    ).toEqual(["Cancel", "Refund $1,156.25"]);
    expect(refundButton().classes()).toContain("btn-danger");
    expect(refundButton().element.disabled).toBe(false);
  });

  it("gives all of it back, saying why, and says so once the window has closed", async () => {
    const w = await open();
    await why().setValue("billed_by_mistake");
    await note().setValue("Billed twice for November.");
    const hidden = once(win().element, "hidden.bs.modal");
    await win().get("form").trigger("submit");
    await flushPromises();
    expect(sent(fetchMock, REFUND)).toEqual({
      amount: 115625,
      reason: "billed_by_mistake",
      note: "Billed twice for November.",
      invoice: "",
    });
    expect(w.emitted("refunded")).toBeUndefined();
    await hidden;
    expect(w.emitted("refunded")).toEqual([[refunded]]);
  });

  it("gives back part, as typed, and waits for an amount it can read that is more than nothing", async () => {
    const w = await open();
    expect(win().find(".input-group").exists()).toBe(false);
    await part().setValue(true);
    expect(labels()).toEqual(["All of it, $1,156.25", "Part of it", "Amount", "Why", "Note (optional)"]);
    expect(win().get(".input-group-text").text()).toBe("$");
    expect(amount().element.value).toBe("1156.25");
    await amount().setValue("50");
    expect(refundButton().text()).toBe("Refund $50.00");
    for (const typed of ["fifty", "0", ""]) {
      await amount().setValue(typed);
      expect(refundButton().element.disabled).toBe(true);
      expect(refundButton().text()).toBe("Refund");
      // Enter in a field sends nothing until there is an amount to give back.
      await win().get("form").trigger("submit");
      await flushPromises();
      expect(fetchMock).not.toHaveBeenCalled();
    }
    await amount().setValue("50");
    await submit();
    expect(sent(fetchMock, REFUND)).toEqual({ amount: 5000, reason: "customer_asked", note: "", invoice: "" });
    expect(w.emitted("refunded")).toEqual([[refunded]]);
    // Choosing all of it again gives back all that can go.
    wrapper!.unmount();
    document.body.innerHTML = "";
    fetchMock.mockReset();
    await open();
    await part().setValue(true);
    await amount().setValue("50");
    await all().setValue(true);
    expect(refundButton().text()).toBe("Refund $1,156.25");
  });

  it("says what can still go back once some has, and offers no more than that", async () => {
    await open(undefined, { refundable: 5000 });
    expect(win().get(".modal-body p").text()).toBe(
      "$1,156.25, paid Dec 6 by Check 3134. $50.00 of it can still go back.",
    );
    expect(labels()[0]).toBe("All of it, $50.00");
    expect(refundButton().text()).toBe("Refund $50.00");
    await part().setValue(true);
    expect(amount().element.value).toBe("50.00");
  });

  it("needs a note when the reason is Other, and says the note is optional for the rest", async () => {
    await open();
    await why().setValue("other");
    expect(labels().at(-1)).toBe("Note");
    await why().setValue("not_delivered");
    expect(labels().at(-1)).toBe("Note (optional)");
  });

  it("over an invoice's page, gives back from that invoice first, which becomes due again", async () => {
    await open(undefined, { invoice: "INV-2026-0402" });
    expect(win().get(".modal-body p.small").text()).toBe(
      "BillCycle sends nothing back itself: return the money by check or transfer, and this records that it went. " +
        "The invoice becomes due again unless you also void it.",
    );
    await submit();
    expect(sent(fetchMock, REFUND)).toEqual({
      amount: 115625,
      reason: "customer_asked",
      note: "",
      invoice: "INV-2026-0402",
    });
  });

  it("says a payment that paid one invoice makes that invoice due again", async () => {
    await open(undefined, { invoices: 1 });
    expect(win().get(".modal-body p.small").text()).toContain("The invoice becomes due again unless you also void it.");
  });

  it("says under each field what the server refused in it until it is changed, and anything else under them", async () => {
    const w = await open({ [REFUND]: refused("No more than $1,106.25 of PAY-2026-0414 can go back.", "amount") });
    // All of it has no field to put the refusal under, so it is said under the choice.
    await submit(false);
    expect(feedback()).toEqual(["No more than $1,106.25 of PAY-2026-0414 can go back."]);
    await part().setValue(true);
    expect(feedback()).toEqual([]);
    await submit(false);
    expect(feedback()).toEqual(["No more than $1,106.25 of PAY-2026-0414 can go back."]);
    expect(amount().classes()).toContain("is-invalid");
    expect(win().get(".input-group").classes()).toContain("has-validation");
    await amount().setValue("1106.25");
    expect(feedback()).toEqual([]);

    answer(fetchMock, { [REFUND]: refused("Choose why it goes back.", "reason") });
    await submit(false);
    expect(feedback()).toEqual(["Choose why it goes back."]);
    expect(why().classes()).toContain("is-invalid");
    await why().setValue("other");
    expect(feedback()).toEqual([]);

    answer(fetchMock, { [REFUND]: refused("Say why it goes back.", "note") });
    await submit(false);
    expect(feedback()).toEqual(["Say why it goes back."]);
    expect(note().classes()).toContain("is-invalid");
    // Choosing another reason answers it as well as writing the note does.
    await why().setValue("customer_asked");
    expect(feedback()).toEqual([]);
    await why().setValue("other");
    expect(feedback()).toEqual(["Say why it goes back."]);
    await note().setValue("Sent back the deposit.");
    expect(feedback()).toEqual([]);

    answer(fetchMock, {
      [REFUND]: () => json({ error: "PAY-2026-0414 has been refunded in full already.", code: "conflict" }, 409),
    });
    await submit(false);
    expect(win().get(".alert-danger").text()).toBe("PAY-2026-0414 has been refunded in full already.");
    expect(feedback()).toEqual([]);
    expect(w.emitted("refunded")).toBeUndefined();
  });

  it("refunds once however often it is asked while refunding", async () => {
    let release: (r: Response) => void = () => {};
    const w = await open({
      [REFUND]: () => new Promise<Response>((resolve) => (release = resolve)) as unknown as Response,
    });
    await win().get("form").trigger("submit");
    expect(refundButton().element.disabled).toBe(true);
    await win().get("form").trigger("submit");
    expect(fetchMock).toHaveBeenCalledTimes(1);
    const hidden = once(win().element, "hidden.bs.modal");
    release(json(refunded, 201));
    await flushPromises();
    await hidden;
    expect(w.emitted("refunded")).toEqual([[refunded]]);
  });

  it("starts afresh each time it opens, from what can go back then, and says nothing of a window closed without refunding", async () => {
    const w = await open({ [REFUND]: refused("Choose why it goes back.", "reason") });
    await part().setValue(true);
    await amount().setValue("12");
    await why().setValue("other");
    await note().setValue("Sent back the deposit.");
    answer(fetchMock, { [REFUND]: refused("Say why it goes back.", "note") });
    await submit(false);
    expect(feedback()).toEqual(["Say why it goes back."]);
    const hidden = once(win().element, "hidden.bs.modal");
    await win().get(".modal-footer button").trigger("click");
    await hidden;
    expect(w.emitted("refunded")).toBeUndefined();
    await w.setProps({ open: false, refundable: 110625 });
    const shown = once(win().element, "shown.bs.modal");
    await w.setProps({ open: true });
    await shown;
    expect(all().element.checked).toBe(true);
    expect(why().element.value).toBe("customer_asked");
    expect(note().element.value).toBe("");
    expect(feedback()).toEqual([]);
    expect(refundButton().text()).toBe("Refund $1,106.25");
    await part().setValue(true);
    expect(amount().element.value).toBe("1106.25");
  });

  it("writes amounts in the payment's currency, to the places it has", async () => {
    await open(undefined, { currency: "JPY", paid: 5000, refundable: 5000 });
    expect(win().get(".modal-body p").text()).toBe("¥5,000, paid Dec 6 by Check 3134.");
    expect(refundButton().text()).toBe("Refund ¥5,000");
    await part().setValue(true);
    expect(win().get(".input-group-text").text()).toBe("¥");
    expect(amount().element.value).toBe("5000");
  });

  // Cancel, Escape and a click beside the window still close it while the refund is being recorded, before the server
  // has answered and there is anything to say. The refund is recorded all the same, and the window tells of it when the
  // answer comes, or the page would keep offering to give back money that has gone.
  it("tells of a refund recorded after the window was closed while it was being recorded", async () => {
    let give: (r: Response) => void = () => {};
    const waiting = new Promise<Response>((resolve) => (give = resolve));
    const w = await open({ [REFUND]: () => waiting as unknown as Response });
    await win().get("form").trigger("submit");
    await flushPromises();
    const hidden = once(win().element, "hidden.bs.modal");
    await win()
      .findAll(".modal-footer button")
      .find((b) => b.text() === "Cancel")!
      .trigger("click");
    await hidden;
    expect(w.emitted("refunded")).toBeUndefined();

    give(json(refunded, 201));
    await flushPromises();
    expect(w.emitted("refunded")).toEqual([[refunded]]);
  });
});
