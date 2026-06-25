// SPDX-License-Identifier: Apache-2.0
import { DOMWrapper, flushPromises, mount, type VueWrapper } from "@vue/test-utils";
import { afterEach, beforeEach, describe, expect, it, vi } from "vitest";

import { answer, sent, type Answers } from "@/__tests__/answer";
import { json } from "@/__tests__/staff";
import type { Charged, Kept, KeptMethod } from "@/features/payments/api";
import ChargeModal from "@/features/payments/components/ChargeModal.vue";

import { bankKept, charged, kept, palKept, visaKept } from "./payments";

const fetchMock = vi.fn<typeof fetch>();
beforeEach(() => vi.stubGlobal("fetch", fetchMock));
let wrapper: VueWrapper | null = null;
afterEach(() => {
  wrapper?.unmount();
  wrapper = null;
  fetchMock.mockReset();
  vi.unstubAllGlobals();
});

const CHARGE = "POST /admin/payments/charges";
// A charge the bank declined, as the server refuses it, with the payment provider's code.
const declined = (code: string) => () =>
  json({ error: "The card was declined.", code: "payment_failed", details: { code, reference: "try-0416" } }, 402);

// once is when the window next says it has opened or closed: Bootstrap takes a moment over each.
async function once(el: Element, event: "shown.bs.modal" | "hidden.bs.modal"): Promise<void> {
  await new Promise<void>((resolve) => el.addEventListener(event, () => resolve(), { once: true }));
  await flushPromises();
}
const win = () => new DOMWrapper(document.body.querySelector<HTMLElement>(".modal")!);
const agreement = () => win().get<HTMLInputElement>('input[type="checkbox"]');
const chargeButton = () => win().get<HTMLButtonElement>('.modal-footer button[type="submit"]');
const lines = () =>
  win()
    .findAll(".bc-row-line")
    .map((l) => l.text());
const radios = () => win().findAll<HTMLInputElement>('input[type="radio"]');
const alert = () => win().find(".alert-danger");
async function submit(closes = true): Promise<void> {
  const hidden = closes ? once(win().element, "hidden.bs.modal") : null;
  await win().get("form").trigger("submit");
  await flushPromises();
  await hidden;
}

// The window over INV-2026-0406, of which Harbor & Pine Dental still owe $2,337.30, with their Visa saved, as the
// drawing has it.
const over: {
  number: string;
  customer: string;
  payable: number;
  currency: string;
  kept: Kept;
  methods: KeptMethod[];
} = {
  number: "INV-2026-0406",
  customer: "Harbor & Pine Dental",
  payable: 233730,
  currency: "USD",
  kept: kept(),
  methods: [visaKept],
};
async function open(answers: Answers = { [CHARGE]: charged }, more: Partial<typeof over> = {}) {
  answer(fetchMock, answers);
  wrapper = mount(ChargeModal, { props: { open: false, ...over, ...more }, attachTo: document.body });
  const shown = once(win().element, "shown.bs.modal");
  await wrapper.setProps({ open: true });
  await shown;
  return wrapper;
}

describe("the charge a saved card window", () => {
  it("says why the card may be charged, what is charged now with the card fee, and waits for the agreement", async () => {
    await open();
    expect(win().get(".modal-title").text()).toBe("Charge Visa ••4242");
    expect(win().get(".modal-body p").text()).toBe(
      "Harbor & Pine Dental saved this card in the portal. It is charged for this invoice only with their agreement.",
    );
    expect(lines()).toEqual(["Invoice balance$2,337.30", "Card processing fee, 3%$70.12", "Charged now$2,407.42"]);
    // What is charged now stands out, as drawn.
    expect(win().findAll(".bc-row-line").at(-1)!.findAll("b").length).toBe(2);
    expect(win().find('input[type="radio"]').exists()).toBe(false);
    expect(win().text()).not.toContain("clear");
    const label = win().get(`label[for="${agreement().attributes("id")}"]`);
    expect(label.text()).toBe("Dana Whitlock agreed to this charge, by phone or in writing");
    expect(
      win()
        .get(`[id="${agreement().attributes("aria-describedby")}"]`)
        .text(),
    ).toBe("Stripe treats a charge the customer did not agree to as unauthorized, and it can be disputed.");
    expect(agreement().element.checked).toBe(false);
    expect(
      win()
        .findAll(".modal-footer button")
        .map((b) => b.text()),
    ).toEqual(["Cancel", "Charge $2,407.42"]);
    expect(chargeButton().element.disabled).toBe(true);
    // Enter sends nothing until it is ticked.
    await submit(false);
    expect(fetchMock).not.toHaveBeenCalled();
    await agreement().setValue(true);
    expect(chargeButton().element.disabled).toBe(false);
  });

  it("charges a bank account no fee, and says its payment takes days to clear", async () => {
    await open(undefined, { methods: [bankKept] });
    expect(win().get(".modal-title").text()).toBe("Charge Ledyard Bank ••3307");
    expect(win().get(".modal-body p").text()).toBe(
      "Harbor & Pine Dental saved this bank account in the portal. It is charged for this invoice only with their agreement.",
    );
    expect(lines()).toEqual(["Invoice balance$2,337.30", "Charged now$2,337.30"]);
    expect(win().text()).toContain(
      "A bank payment takes a few business days to clear. The invoice shows it clearing until the bank confirms it.",
    );
    expect(chargeButton().text()).toBe("Charge $2,337.30");
  });

  it("charges a PayPal account PayPal's fee, by PayPal's rules", async () => {
    await open(undefined, { methods: [palKept], kept: kept({ saved: [palKept] }) });
    expect(win().get(".modal-title").text()).toBe("Charge PayPal");
    expect(win().get(".modal-body p").text()).toBe(
      "Harbor & Pine Dental saved this PayPal account in the portal. It is charged for this invoice only with their agreement.",
    );
    expect(lines()).toEqual(["Invoice balance$2,337.30", "PayPal processing fee, 3.5%$81.81", "Charged now$2,419.11"]);
    expect(win().text()).not.toContain("clear");
    expect(
      win()
        .get(`[id="${agreement().attributes("aria-describedby")}"]`)
        .text(),
    ).toBe("PayPal treats a charge the customer did not agree to as unauthorized, and it can be disputed.");
    expect(chargeButton().text()).toBe("Charge $2,419.11");
    await agreement().setValue(true);
    await submit();
    expect(sent(fetchMock, CHARGE)).toEqual({ invoice: "INV-2026-0406", method: 11, agreed: true });
  });

  it("charges a PayPal account no fee while Settings › Payments sets none, and names no rules for PayPal's stand-in", async () => {
    const dev: KeptMethod = { ...palKept, provider: "dev_paypal" };
    await open(undefined, { methods: [dev], kept: kept({ saved: [dev], paypal_fee: { percent: 0, fixed: 0 } }) });
    expect(lines()).toEqual(["Invoice balance$2,337.30", "Charged now$2,337.30"]);
    expect(
      win()
        .get(`[id="${agreement().attributes("aria-describedby")}"]`)
        .text(),
    ).toBe("A charge the customer did not agree to is unauthorized, and it can be disputed.");
  });

  it("adds no fee to a card when Settings › Payments sets none, and names no provider's rules but Stripe's", async () => {
    await open(undefined, { kept: kept({ provider: "dev", card_fee: { percent: 0, fixed: 0 } }) });
    expect(lines()).toEqual(["Invoice balance$2,337.30", "Charged now$2,337.30"]);
    expect(
      win()
        .get(`[id="${agreement().attributes("aria-describedby")}"]`)
        .text(),
    ).toBe("A charge the customer did not agree to is unauthorized, and it can be disputed.");
  });

  it("names a fee with a fixed part as Settings › Payments sets it, and writes amounts in the invoice's currency", async () => {
    await open(undefined, { currency: "CAD", kept: kept({ currency: "CAD", card_fee: { percent: 2.9, fixed: 30 } }) });
    expect(lines()).toEqual([
      "Invoice balanceCA$2,337.30",
      "Card processing fee, 2.9% + CA$0.30CA$68.08",
      "Charged nowCA$2,405.38",
    ]);
  });

  it("lets one of several be chosen, the first unless another is, and charges the one chosen", async () => {
    const w = await open(undefined, { methods: [visaKept, bankKept], kept: kept({ saved: [visaKept, bankKept] }) });
    expect(win().get(".modal-title").text()).toBe("Charge a saved card or bank account");
    expect(win().get(".modal-body p").text()).toBe(
      "Harbor & Pine Dental saved these in the portal. One is charged for this invoice only with their agreement.",
    );
    expect(win().get("legend").text()).toBe("Charge");
    expect(
      radios().map((r) =>
        win()
          .get(`label[for="${r.attributes("id")}"]`)
          .text(),
      ),
    ).toEqual(["Visa ••4242 · expires 08/28", "Ledyard Bank ••3307"]);
    expect(radios().map((r) => r.element.checked)).toEqual([true, false]);
    expect(lines()).toHaveLength(3);
    await radios()[1]!.setValue(true);
    expect(lines()).toEqual(["Invoice balance$2,337.30", "Charged now$2,337.30"]);
    expect(win().text()).toContain("A bank payment takes a few business days to clear.");
    await agreement().setValue(true);
    const hidden = once(win().element, "hidden.bs.modal");
    await win().get("form").trigger("submit");
    await flushPromises();
    expect(sent(fetchMock, CHARGE)).toEqual({ invoice: "INV-2026-0406", method: 9, agreed: true });
    await hidden;
    expect(w.emitted("charged")).toEqual([[charged, bankKept]]);
  });

  it.each([
    ["a card and a PayPal account", [visaKept, palKept], "Charge a saved card or PayPal account"],
    ["a bank account and a PayPal account", [bankKept, palKept], "Charge a saved bank account or PayPal account"],
    ["all three", [visaKept, bankKept, palKept], "Charge a saved card, bank account or PayPal account"],
  ])("names the kinds saved with a PayPal account among them: %s", async (_, methods, title) => {
    await open(undefined, { methods, kept: kept({ saved: methods }) });
    expect(win().get(".modal-title").text()).toBe(title);
  });

  it("names what kinds are saved when several are of one kind", async () => {
    const amex: KeptMethod = { ...visaKept, id: 8, brand: "amex", last4: "0005", exp_month: 1, exp_year: 2031 };
    await open(undefined, { methods: [visaKept, amex] });
    expect(win().get(".modal-title").text()).toBe("Charge a saved card");
    wrapper!.unmount();
    document.body.innerHTML = "";

    const other: KeptMethod = { ...bankKept, id: 10, bank: "", last4: "6789" };
    await open(undefined, { methods: [bankKept, other] });
    expect(win().get(".modal-title").text()).toBe("Charge a saved bank account");
  });

  it("charges the card for the invoice, and says so once the window has closed", async () => {
    const w = await open();
    await agreement().setValue(true);
    const hidden = once(win().element, "hidden.bs.modal");
    await win().get("form").trigger("submit");
    await flushPromises();
    expect(sent(fetchMock, CHARGE)).toEqual({ invoice: "INV-2026-0406", method: 7, agreed: true });
    expect(w.emitted("charged")).toBeUndefined();
    await hidden;
    expect(w.emitted("charged")).toEqual([[charged, visaKept]]);
    expect(w.emitted("update:open")).toEqual([[false]]);
  });

  it.each([
    ["insufficient_funds", "The bank said there isn't enough money in it, and nothing was charged."],
    ["expired_card", "The bank said the card has expired, and nothing was charged."],
    [
      "authentication_required",
      "The bank wants Dana Whitlock to approve this payment themselves, and nothing was charged. They can pay the invoice in the portal.",
    ],
    ["card_declined", "Nothing was charged."],
    // A code these words do not know is a plain decline, as is none at all.
    ["card_velocity_exceeded", "Nothing was charged."],
    ["", "Nothing was charged."],
  ])("says plainly what the bank said of a card it declined (%s), and stays open", async (code, said) => {
    const w = await open({ [CHARGE]: declined(code) });
    await agreement().setValue(true);
    await submit(false);
    expect(alert().get("b").text()).toBe("The card was declined.");
    expect(alert().text()).toBe(`The card was declined. ${said}`);
    expect(w.emitted("charged")).toBeUndefined();
    expect(chargeButton().element.disabled).toBe(false);
  });

  it.each([
    ["instrument_declined", "PayPal declined this payment. Nothing was charged."],
    [
      "authentication_required",
      "PayPal declined this payment. PayPal wants Dana Whitlock to approve this payment themselves, and nothing was charged. They can pay the invoice in the portal.",
    ],
  ])("says a PayPal account's payment declined as PayPal's (%s)", async (code, said) => {
    await open({ [CHARGE]: declined(code) }, { methods: [palKept], kept: kept({ saved: [palKept] }) });
    await agreement().setValue(true);
    await submit(false);
    expect(alert().get("b").text()).toBe("PayPal declined this payment.");
    expect(alert().text()).toBe(said);
  });

  it("says a bank account's payment declined as the bank's", async () => {
    await open({ [CHARGE]: declined("insufficient_funds") }, { methods: [bankKept] });
    await agreement().setValue(true);
    await submit(false);
    expect(alert().text()).toBe(
      "The bank declined this payment. The bank said there isn't enough money in it, and nothing was charged.",
    );
  });

  it("says what else the server refuses in its words, and what the bank said no more once another is chosen", async () => {
    await open(
      { [CHARGE]: () => json({ error: "INV-2026-0406 is paid already.", code: "conflict" }, 409) },
      { methods: [visaKept, bankKept] },
    );
    await agreement().setValue(true);
    await submit(false);
    expect(alert().text()).toBe("INV-2026-0406 is paid already.");
    await radios()[1]!.setValue(true);
    expect(alert().exists()).toBe(false);

    answer(fetchMock, { [CHARGE]: declined("insufficient_funds") });
    await submit(false);
    expect(alert().text()).toContain("The bank declined this payment.");
    await radios()[0]!.setValue(true);
    expect(alert().exists()).toBe(false);

    answer(fetchMock, {
      [CHARGE]: () => {
        throw new TypeError("Failed to fetch");
      },
    });
    await submit(false);
    expect(alert().text()).toBe("Couldn't reach the server. Check your connection and try again.");
  });

  it("charges once however often it is asked while charging", async () => {
    let release: (r: Response) => void = () => {};
    const w = await open({
      [CHARGE]: () => new Promise<Response>((resolve) => (release = resolve)) as unknown as Response,
    });
    await agreement().setValue(true);
    await win().get("form").trigger("submit");
    expect(chargeButton().element.disabled).toBe(true);
    expect(chargeButton().text()).toBe("Charging…");
    await win().get("form").trigger("submit");
    expect(fetchMock).toHaveBeenCalledTimes(1);
    const hidden = once(win().element, "hidden.bs.modal");
    release(json(charged, 201));
    await flushPromises();
    await hidden;
    expect(w.emitted("charged")).toEqual([[charged, visaKept]]);
  });

  it("starts afresh each time it opens: the first chosen, not ticked, nothing said", async () => {
    const w = await open({ [CHARGE]: declined("insufficient_funds") }, { methods: [visaKept, bankKept] });
    await radios()[1]!.setValue(true);
    await agreement().setValue(true);
    await submit(false);
    expect(alert().exists()).toBe(true);
    const hidden = once(win().element, "hidden.bs.modal");
    await win()
      .findAll(".modal-footer button")
      .find((b) => b.text() === "Cancel")!
      .trigger("click");
    await hidden;
    expect(w.emitted("charged")).toBeUndefined();
    await w.setProps({ open: false });
    const shown = once(win().element, "shown.bs.modal");
    await w.setProps({ open: true });
    await shown;
    expect(radios().map((r) => r.element.checked)).toEqual([true, false]);
    expect(agreement().element.checked).toBe(false);
    expect(alert().exists()).toBe(false);
  });

  // Cancel, Escape and a click beside the window still close it while the charge is being made, before the server has
  // answered. The charge is made all the same, and the window tells of it when the answer comes, or the invoice's page
  // would keep the balance it had and offer to charge the card again.
  it("tells of a charge made after the window was closed while it was being made", async () => {
    let give: (r: Response) => void = () => {};
    const waiting = new Promise<Response>((resolve) => (give = resolve));
    const w = await open({ [CHARGE]: () => waiting as unknown as Response });
    await agreement().setValue(true);
    await win().get("form").trigger("submit");
    await flushPromises();
    const hidden = once(win().element, "hidden.bs.modal");
    await win()
      .findAll(".modal-footer button")
      .find((b) => b.text() === "Cancel")!
      .trigger("click");
    await hidden;
    expect(w.emitted("charged")).toBeUndefined();
    const processing: Charged = { reference: "try-0415", status: "processing", payment: null };
    give(json(processing, 201));
    await flushPromises();
    expect(w.emitted("charged")).toEqual([[processing, visaKept]]);
  });
});
