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
      fee: 0,
      reason: "customer_asked",
      note: "",
      refunded_on: "2026-12-08",
      refunded_by: "Sam Ortiz",
      reversed_on: "",
      invoices: [
        {
          number: "INV-2026-0402",
          title: "Contract review, November",
          amount: 5000,
          from_credit: false,
          applied_on: "",
          applied_by: "",
          run_sent: null,
        },
      ],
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
  way: { method: "check", reference: "3134" },
  provider: "",
  fee: 0,
  refundableFee: 0,
  invoices: 2,
};
// More is what the window is given besides, on another page or opened at an amount.
type More = Partial<typeof over & { invoice: string; unapplied: number; start: number }>;
async function open(answers: Answers = { [REFUND]: refunded }, more: More = {}) {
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
      fee: false,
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
    expect(sent(fetchMock, REFUND)).toEqual({
      amount: 5000,
      fee: false,
      reason: "customer_asked",
      note: "",
      invoice: "",
    });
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
      fee: false,
      reason: "customer_asked",
      note: "",
      invoice: "INV-2026-0402",
    });
  });

  it("says a payment that paid one invoice makes that invoice due again", async () => {
    await open(undefined, { invoices: 1 });
    expect(win().get(".modal-body p.small").text()).toContain("The invoice becomes due again unless you also void it.");
  });

  it("opens at the amount it is asked to, and makes no invoice due again for what no invoice took", async () => {
    // $75.00 of check 3134 went to no invoice, and the payment's page opens the window at it.
    const said = () => win().get(".modal-body p.small").text();
    const byHand =
      "BillCycle sends nothing back itself: return the money by check or transfer, and this records that it went.";
    await open(undefined, { unapplied: 7500, start: 7500 });
    expect(all().element.checked).toBe(false);
    expect(part().element.checked).toBe(true);
    expect(amount().element.value).toBe("75.00");
    expect(refundButton().text()).toBe("Refund $75.00");
    expect(said()).toBe(byHand);
    // A cent more comes off the invoices it paid, and so does all of it.
    await amount().setValue("75.01");
    expect(said()).toBe(`${byHand} It comes off the invoices it paid, the last first, which become due again for it.`);
    await amount().setValue("75");
    expect(said()).toBe(byHand);
    await all().setValue(true);
    expect(said()).toContain("which become due again for it.");
    await part().setValue(true);
    await submit();
    expect(sent(fetchMock, REFUND)).toEqual({
      amount: 7500,
      fee: false,
      reason: "customer_asked",
      note: "",
      invoice: "",
    });
  });

  it("opens at all of it when the amount it is asked to is all that can go back", async () => {
    await open(undefined, { refundable: 7500, unapplied: 7500, start: 7500 });
    expect(all().element.checked).toBe(true);
    expect(refundButton().text()).toBe("Refund $75.00");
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

describe("the refund window over a payment made online", () => {
  // Harbor & Pine Dental's $950.00 towards INV-2026-0407 and its $28.50 card fee, charged through Stripe to Visa ••4242
  // on December 1, asked for back from the invoice's page, none of it given back yet.
  const CARD_REFUND = "POST /admin/payments/PAY-2026-0398/refunds";
  const card = {
    number: "PAY-2026-0398",
    paid: 95000,
    fee: 2850,
    refundable: 97850,
    refundableFee: 2850,
    currency: "USD",
    receivedOn: "2026-12-01",
    way: { method: "card", reference: "", card: "visa", last4: "4242" },
    provider: "stripe",
    invoices: 1,
    invoice: "INV-2026-0407",
  };
  async function openCard(more: Partial<typeof card & { unapplied: number; start: number }> = {}) {
    answer(fetchMock, { [CARD_REFUND]: refunded });
    wrapper = mount(RefundModal, { props: { open: false, ...card, ...more }, attachTo: document.body });
    const shown = once(win().element, "shown.bs.modal");
    await wrapper.setProps({ open: true });
    await shown;
    return wrapper;
  }
  const fee = () => field<HTMLInputElement>("Give back the card fee too");

  it("says what it was and its card fee, offers all of it back with the fee, and where the money goes", async () => {
    await openCard();
    expect(win().get(".modal-body p").text()).toBe("$950.00 and a $28.50 card fee, paid Dec 1 by Visa ••4242.");
    expect(labels()).toEqual([
      "All of it, $978.50",
      "Part of it",
      "Give back the card fee too",
      "Why",
      "Note (optional)",
    ]);
    expect(fee().element.checked).toBe(true);
    const help = win().get(".form-text");
    expect(help.text()).toBe("Stripe keeps its own fee on a refund either way.");
    expect(fee().attributes("aria-describedby")).toBe(help.attributes("id"));
    expect(win().get(".modal-body p.small").text()).toBe(
      "The money goes back to Visa ••4242 in 5 to 10 days. The invoice becomes due again unless you also void it.",
    );
    expect(refundButton().text()).toBe("Refund $978.50");
    await submit();
    expect(sent(fetchMock, CARD_REFUND)).toEqual({
      amount: 97850,
      fee: true,
      reason: "customer_asked",
      note: "",
      invoice: "INV-2026-0407",
    });
  });

  it("keeps the card fee once it is unticked, and gives back what was paid towards the invoice", async () => {
    await openCard();
    await fee().setValue(false);
    expect(labels()[0]).toBe("All of it, $950.00");
    expect(refundButton().text()).toBe("Refund $950.00");
    await submit();
    expect(sent(fetchMock, CARD_REFUND)).toMatchObject({ amount: 95000, fee: false });
  });

  it("gives back part with the card fee in it, as typed", async () => {
    await openCard();
    await part().setValue(true);
    expect(amount().element.value).toBe("978.50");
    await amount().setValue("500");
    expect(refundButton().text()).toBe("Refund $500.00");
    await submit();
    expect(sent(fetchMock, CARD_REFUND)).toMatchObject({ amount: 50000, fee: true });
  });

  it("on the payment's own page, counts the card fee's share before any invoice is due again", async () => {
    // $50.00 of it went to no invoice. Giving $51.50 back gives $1.50 of the card fee with it, the same share of the fee
    // as of all that can go back, and $50.00 of what was paid, which all comes off what no invoice took.
    const said = () => win().get(".modal-body p.small").text();
    const toCard = "The money goes back to Visa ••4242 in 5 to 10 days.";
    await openCard({ invoice: "", unapplied: 5000, start: 5000 });
    expect(part().element.checked).toBe(true);
    expect(amount().element.value).toBe("50.00");
    expect(said()).toBe(toCard);
    await amount().setValue("51.50");
    expect(said()).toBe(toCard);
    // A cent more reaches the invoice.
    await amount().setValue("51.51");
    expect(said()).toBe(`${toCard} The invoice becomes due again unless you also void it.`);
    // Keeping the card fee, every cent past what no invoice took comes off the invoice.
    await fee().setValue(false);
    await amount().setValue("50.01");
    expect(said()).toBe(`${toCard} The invoice becomes due again unless you also void it.`);
    await amount().setValue("50");
    expect(said()).toBe(toCard);
  });

  it("gives back the card fee with nothing to ask once it is all that is left, and makes no invoice due", async () => {
    await openCard({ refundable: 2850 });
    expect(win().get(".modal-body p").text()).toBe(
      "$950.00 and a $28.50 card fee, paid Dec 1 by Visa ••4242. $28.50 of it can still go back.",
    );
    expect(labels()).toEqual(["All of it, $28.50", "Part of it", "Why", "Note (optional)"]);
    expect(win().get(".modal-body p.small").text()).toBe("The money goes back to Visa ••4242 in 5 to 10 days.");
    await submit();
    expect(sent(fetchMock, CARD_REFUND)).toMatchObject({ amount: 2850, fee: true });
  });

  it("asks nothing of a fee a payment never carried, and says what each provider keeps in its own words", async () => {
    await openCard({ fee: 0, refundable: 95000, refundableFee: 0, provider: "dev" });
    expect(win().get(".modal-body p").text()).toBe("$950.00, paid Dec 1 by Visa ••4242.");
    expect(labels()).toEqual(["All of it, $950.00", "Part of it", "Why", "Note (optional)"]);
    await submit();
    expect(sent(fetchMock, CARD_REFUND)).toMatchObject({ amount: 95000, fee: false });

    wrapper!.unmount();
    document.body.innerHTML = "";
    fetchMock.mockReset();
    await openCard({ provider: "dev" });
    expect(win().get(".form-text").text()).toBe("The stand-in keeps no fee of its own.");

    wrapper!.unmount();
    document.body.innerHTML = "";
    fetchMock.mockReset();
    // A provider the words do not know keeps what it keeps unsaid.
    await openCard({ provider: "elsewhere" });
    expect(win().find(".form-text").exists()).toBe(false);
    expect(fee().attributes("aria-describedby")).toBeUndefined();
  });

  it("says a refusal of the card fee under it while it is asked about, and below everything once it is not", async () => {
    const refusedFee = refused("Only the card fee of PAY-2026-0398 is left to give back.", "fee");
    await openCard();
    answer(fetchMock, { [CARD_REFUND]: refusedFee });
    await submit(false);
    expect(feedback()).toEqual(["Only the card fee of PAY-2026-0398 is left to give back."]);
    expect(fee().classes()).toContain("is-invalid");
    await fee().setValue(false);
    expect(feedback()).toEqual([]);

    wrapper!.unmount();
    document.body.innerHTML = "";
    fetchMock.mockReset();
    await openCard({ refundable: 2850 });
    answer(fetchMock, { [CARD_REFUND]: refusedFee });
    await submit(false);
    expect(feedback()).toEqual([]);
    expect(win().get(".alert-danger").text()).toBe("Only the card fee of PAY-2026-0398 is left to give back.");
  });
});

describe("the refund window over a payment paid with PayPal", () => {
  // Blue Heron Inn's $2,337.30 towards INV-2026-0406 and its $81.81 PayPal fee, paid with PayPal from
  // stay@blueheroninn.example on December 3, asked for back from the invoice's page, none of it given back yet.
  const PAYPAL_REFUND = "POST /admin/payments/PAY-2026-0402/refunds";
  const paypal = {
    number: "PAY-2026-0402",
    paid: 233730,
    fee: 8181,
    refundable: 241911,
    refundableFee: 8181,
    currency: "USD",
    receivedOn: "2026-12-03",
    way: { method: "paypal", reference: "" },
    provider: "paypal",
    payer: "stay@blueheroninn.example",
    invoices: 1,
    invoice: "INV-2026-0406",
  };
  async function openPayPal(more: Partial<typeof paypal> = {}) {
    answer(fetchMock, { [PAYPAL_REFUND]: refunded });
    wrapper = mount(RefundModal, { props: { open: false, ...paypal, ...more }, attachTo: document.body });
    const shown = once(win().element, "shown.bs.modal");
    await wrapper.setProps({ open: true });
    await shown;
  }
  const fee = () => field<HTMLInputElement>("Give back the PayPal fee too");
  const goes = () => win().get(".modal-body p.small").text();

  it("names PayPal's fee, what PayPal keeps, and the account the money goes back to through PayPal", async () => {
    await openPayPal();
    expect(win().get(".modal-body p").text()).toBe("$2,337.30 and a $81.81 PayPal fee, paid Dec 3 by PayPal.");
    expect(labels()).toEqual([
      "All of it, $2,419.11",
      "Part of it",
      "Give back the PayPal fee too",
      "Why",
      "Note (optional)",
    ]);
    expect(win().get(".form-text").text()).toBe("PayPal keeps its own fee on a refund either way.");
    expect(goes()).toBe(
      "The money goes back to stay@blueheroninn.example through PayPal. The invoice becomes due again unless you " +
        "also void it.",
    );
    await part().setValue(true);
    await amount().setValue("500");
    await submit();
    expect(sent(fetchMock, PAYPAL_REFUND)).toMatchObject({ amount: 50000, fee: true, invoice: "INV-2026-0406" });
  });

  it("keeps PayPal's fee once it is unticked, and says the money goes back through PayPal when PayPal named no account", async () => {
    await openPayPal({ payer: "", provider: "dev_paypal" });
    expect(win().get(".form-text").text()).toBe("The PayPal stand-in keeps its own fee on a refund either way.");
    await fee().setValue(false);
    expect(labels()[0]).toBe("All of it, $2,337.30");
    expect(goes()).toBe("The money goes back through PayPal. The invoice becomes due again unless you also void it.");
    await submit();
    expect(sent(fetchMock, PAYPAL_REFUND)).toMatchObject({ amount: 233730, fee: false });
  });
});
