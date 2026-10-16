// SPDX-License-Identifier: Apache-2.0
import { DOMWrapper, flushPromises, mount, type VueWrapper } from "@vue/test-utils";
import { afterEach, beforeEach, describe, expect, it, vi } from "vitest";

import { answer, sent, type Answers } from "@/__tests__/answer";
import { json } from "@/__tests__/staff";
import type { Method } from "@/features/payments/api";
import RecordPaymentModal from "@/features/payments/components/RecordPaymentModal.vue";
import type { FieldShape } from "@/utils/customFields";

import { ospreyRef, payment } from "./payments";

const fetchMock = vi.fn<typeof fetch>();
beforeEach(() => vi.stubGlobal("fetch", fetchMock));
let wrapper: VueWrapper | null = null;
afterEach(() => {
  wrapper?.unmount();
  wrapper = null;
  fetchMock.mockReset();
  vi.unstubAllGlobals();
});

const RECORD = "POST /admin/payments";
// The payment recording $1,000.00 towards INV-2026-0281 makes, as the server answers it.
const recorded = payment({
  number: "PAY-2026-0415",
  customer: ospreyRef,
  amount: 100000,
  paid: [
    {
      number: "INV-2026-0281",
      title: "Charter software, September",
      amount: 100000,
      from_credit: false,
      applied_on: "",
      applied_by: "",
      run_sent: null,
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
// A field by the words of its label.
function field<T extends Element>(label: string) {
  const named = win()
    .findAll("label")
    .find((l) => l.text().startsWith(label))!;
  return win().get<T>(`[id="${named.attributes("for")}"]`);
}
const amount = () => field<HTMLInputElement>("Amount");
const paidOn = () => field<HTMLInputElement>("Paid on");
const how = () => field<HTMLSelectElement>("How");
const reference = () => field<HTMLInputElement>("Reference");
const recordButton = () => win().get<HTMLButtonElement>('.modal-footer button[type="submit"]');
const feedback = () =>
  win()
    .findAll(".invalid-feedback")
    .map((f) => f.text());
async function submit(closes = true): Promise<void> {
  const hidden = closes ? once(win().element, "hidden.bs.modal") : null;
  await win().get("form").trigger("submit");
  await flushPromises();
  await hidden;
}

// The window over INV-2026-0281, of which Osprey Charter Services has $2,337.30 left to pay.
const over = {
  number: "INV-2026-0281",
  customer: ospreyRef,
  balance: 233730,
  currency: "USD",
  today: "2026-12-08",
  receiptTo: ["will@ospreycharter.example"],
  methods: ["check", "transfer", "cash", "other"] as Method[],
};
async function open(
  answers: Answers = { [RECORD]: recorded },
  more: Partial<typeof over & { fields: FieldShape[] }> = {},
) {
  answer(fetchMock, answers);
  wrapper = mount(RecordPaymentModal, { props: { open: false, ...over, ...more }, attachTo: document.body });
  const shown = once(win().element, "shown.bs.modal");
  await wrapper.setProps({ open: true });
  await shown;
  return wrapper;
}

describe("the record a payment window", () => {
  it("offers what is left to pay, paid today, by check, and says on its button what it records", async () => {
    await open();
    expect(win().get(".modal-title").text()).toBe("Record a payment");
    expect(
      win()
        .findAll("label")
        .map((l) => l.text()),
    ).toEqual(["Amount", "Paid on", "How", "Reference (optional)", "Email a receipt to will@ospreycharter.example"]);
    expect(amount().element.value).toBe("2337.30");
    expect(win().get(".input-group-text").text()).toBe("$");
    // The balance is said under the amount, and read with it.
    const balance = win().get(`[id="${amount().attributes("aria-describedby")}"]`);
    expect(balance.text()).toBe("Balance $2,337.30");
    expect(paidOn().element.value).toBe("2026-12-08");
    // A payment is never paid on a day to come.
    expect(paidOn().attributes("max")).toBe("2026-12-08");
    expect(
      how()
        .findAll("option")
        .map((o) => o.text()),
    ).toEqual(["Check", "Bank transfer", "Cash", "Other"]);
    expect(how().element.value).toBe("check");
    expect(reference().element.value).toBe("");
    expect(reference().attributes("placeholder")).toBe("Check number or note");
    expect(reference().attributes("maxlength")).toBe("200");
    expect(
      win()
        .findAll(".modal-footer button")
        .map((b) => b.text()),
    ).toEqual(["Cancel", "Record $2,337.30"]);
    expect(recordButton().element.disabled).toBe(false);
    await amount().setValue("1000");
    expect(recordButton().text()).toBe("Record $1,000.00");
  });

  it("offers only the ways Settings › Payments offers, starting with the first", async () => {
    await open(undefined, { methods: ["transfer", "other"] });
    expect(
      how()
        .findAll("option")
        .map((o) => o.text()),
    ).toEqual(["Bank transfer", "Other"]);
    expect(how().element.value).toBe("transfer");
  });

  it("waits for an amount it can read, and records nothing until it has one", async () => {
    await open();
    for (const typed of ["", "abc", "0", "10.505"]) {
      await amount().setValue(typed);
      expect(recordButton().text(), typed).toBe("Record payment");
      expect(recordButton().element.disabled, typed).toBe(true);
    }
    // Enter in a field sends nothing either.
    await submit(false);
    expect(fetchMock).not.toHaveBeenCalled();
  });

  it("emails the receipt to every address the customer's invoices go to, unless turned off", async () => {
    await open(undefined, {
      receiptTo: ["office@harborpine.example", "dana@harborpine.example", "frontdesk@harborpine.example"],
    });
    const receipt = field<HTMLInputElement>("Email a receipt to office@harborpine.example and 2 others");
    expect(receipt.attributes("role")).toBe("switch");
    expect(receipt.element.checked).toBe(true);
    await receipt.setValue(false);
    await submit();
    expect(sent(fetchMock, RECORD)).toMatchObject({ email_receipt: false });
  });

  it("has no receipt to email for a customer whose invoices go nowhere", async () => {
    await open(undefined, { receiptTo: [] });
    expect(
      win()
        .findAll("label")
        .some((l) => l.text().startsWith("Email a receipt")),
    ).toBe(false);
    await submit();
    expect(sent(fetchMock, RECORD)).toMatchObject({ email_receipt: false });
  });

  it("starts with the receipt emailed again each time it opens", async () => {
    const w = await open();
    await field<HTMLInputElement>("Email a receipt").setValue(false);
    const hidden = once(win().element, "hidden.bs.modal");
    await w.setProps({ open: false });
    await hidden;
    const shown = once(win().element, "shown.bs.modal");
    await w.setProps({ open: true });
    await shown;
    expect(field<HTMLInputElement>("Email a receipt").element.checked).toBe(true);
  });

  it("records the amount towards the invoice, and says so once the window has closed", async () => {
    const w = await open();
    await amount().setValue("1,000");
    await paidOn().setValue("2026-12-07");
    await how().setValue("cash");
    await reference().setValue("Front desk");
    const hidden = once(win().element, "hidden.bs.modal");
    await win().get("form").trigger("submit");
    await flushPromises();
    // The whole amount is the invoice's share.
    expect(sent(fetchMock, RECORD)).toEqual({
      customer: "osprey-charter",
      amount: 100000,
      received_on: "2026-12-07",
      method: "cash",
      reference: "Front desk",
      invoices: [{ number: "INV-2026-0281", amount: 100000 }],
      left_over: "",
      email_receipt: true,
      fields: {},
    });
    expect(w.emitted("recorded")).toBeUndefined();
    await hidden;
    expect(w.emitted("recorded")).toEqual([[recorded]]);
    expect(w.emitted("update:open")).toEqual([[false]]);
  });

  it("says a refusal of the invoices under the amount, which is this invoice's share, until the amount is changed", async () => {
    const w = await open({
      [RECORD]: refused("INV-2026-0281 is owed $2,337.30, so no more than that can go to it.", "invoices"),
    });
    await amount().setValue("3000");
    await submit(false);
    expect(feedback()).toEqual(["INV-2026-0281 is owed $2,337.30, so no more than that can go to it."]);
    expect(amount().classes()).toContain("is-invalid");
    expect(amount().element.parentElement!.classList.contains("has-validation")).toBe(true);
    expect(win().find(".alert-danger").exists()).toBe(false);
    await amount().setValue("2000");
    expect(feedback()).toEqual([]);
    expect(amount().classes()).not.toContain("is-invalid");
    expect(w.emitted("recorded")).toBeUndefined();
  });

  it.each([
    ["the amount", "amount", "Type the amount received.", () => amount(), "500"],
    ["the day", "received_on", "That day has not come yet.", () => paidOn(), "2026-12-01"],
    [
      "the way",
      "method",
      "Choose how it came: a check, a bank transfer, cash or some other way.",
      () => how(),
      "transfer",
    ],
    ["the reference", "reference", "That is too long: 200 characters at most.", () => reference(), "3134"],
  ])("says a refusal of %s under it until it is changed", async (_, name, error, input, changed) => {
    await open({ [RECORD]: refused(error, name) });
    await submit(false);
    expect(feedback()).toEqual([error]);
    expect(input().classes()).toContain("is-invalid");
    await input().setValue(changed);
    expect(feedback()).toEqual([]);
    expect(input().classes()).not.toContain("is-invalid");
  });

  it("says a refusal that names no field of its own under the fields, until it records again", async () => {
    await open({ [RECORD]: () => json({ error: "INV-2026-0281 is paid already.", code: "conflict" }, 409) });
    await submit(false);
    expect(win().get(".alert-danger").text()).toBe("INV-2026-0281 is paid already.");
    expect(feedback()).toEqual([]);
    // It is about none of the fields, so changing one does not take it away.
    await reference().setValue("3134");
    expect(win().get(".alert-danger").text()).toBe("INV-2026-0281 is paid already.");

    // The customer is not a field of the window, so what is refused of them is said under the fields too.
    answer(fetchMock, { [RECORD]: refused("There is no such customer. Choose one from the list.", "customer") });
    await submit(false);
    expect(win().get(".alert-danger").text()).toBe("There is no such customer. Choose one from the list.");

    answer(fetchMock, {
      [RECORD]: () => {
        throw new TypeError("Failed to fetch");
      },
    });
    await submit(false);
    expect(win().get(".alert-danger").text()).toBe("Couldn't reach the server. Check your connection and try again.");
  });

  it("records once however often it is asked while recording", async () => {
    let release: (r: Response) => void = () => {};
    const w = await open({
      [RECORD]: () => new Promise<Response>((resolve) => (release = resolve)) as unknown as Response,
    });
    await win().get("form").trigger("submit");
    expect(recordButton().element.disabled).toBe(true);
    await win().get("form").trigger("submit");
    expect(fetchMock).toHaveBeenCalledTimes(1);
    const hidden = once(win().element, "hidden.bs.modal");
    release(json(recorded));
    await flushPromises();
    await hidden;
    expect(w.emitted("recorded")).toEqual([[recorded]]);
  });

  it("starts afresh each time it opens, from what is left to pay then, and says nothing of a window closed without recording", async () => {
    const w = await open({ [RECORD]: refused("Type the amount received.", "amount") });
    await amount().setValue("12");
    await submit(false);
    expect(feedback()).toEqual(["Type the amount received."]);
    await paidOn().setValue("2026-12-01");
    await how().setValue("other");
    await reference().setValue("Venmo @osprey");
    const hidden = once(win().element, "hidden.bs.modal");
    await win().get(".modal-footer button").trigger("click");
    await hidden;
    expect(w.emitted("recorded")).toBeUndefined();
    await w.setProps({ open: false, balance: 133730 });
    const shown = once(win().element, "shown.bs.modal");
    await w.setProps({ open: true });
    await shown;
    expect(amount().element.value).toBe("1337.30");
    expect(paidOn().element.value).toBe("2026-12-08");
    expect(how().element.value).toBe("check");
    expect(reference().element.value).toBe("");
    expect(feedback()).toEqual([]);
    expect(recordButton().text()).toBe("Record $1,337.30");
  });

  it("writes amounts in the invoice's currency, to the places it has", async () => {
    await open({}, { currency: "CAD", balance: 30000 });
    expect(win().get(".input-group-text").text()).toBe("CA$");
    expect(amount().element.value).toBe("300.00");
    expect(win().get(".form-text").text()).toBe("Balance CA$300.00");
    expect(recordButton().text()).toBe("Record CA$300.00");
    wrapper!.unmount();
    document.body.innerHTML = "";

    await open({}, { currency: "JPY", balance: 5000 });
    expect(win().get(".input-group-text").text()).toBe("¥");
    expect(amount().element.value).toBe("5000");
    expect(recordButton().text()).toBe("Record ¥5,000");
  });

  // Cancel, Escape and a click beside the window still close it while the payment is being recorded, before the server
  // has answered and there is anything to say. The payment is recorded all the same, and the window tells of it when
  // the answer comes, or the invoice's page would keep the balance it had and offer to record the same payment again.
  it("tells of a payment recorded after the window was closed while it was being recorded", async () => {
    let give: (r: Response) => void = () => {};
    const waiting = new Promise<Response>((resolve) => (give = resolve));
    const w = await open({ [RECORD]: () => waiting as unknown as Response });
    await win().get("form").trigger("submit");
    await flushPromises();
    const hidden = once(win().element, "hidden.bs.modal");
    await win()
      .findAll(".modal-footer button")
      .find((b) => b.text() === "Cancel")!
      .trigger("click");
    await hidden;
    expect(w.emitted("recorded")).toBeUndefined();

    give(json(recorded, 201));
    await flushPromises();
    expect(w.emitted("recorded")).toEqual([[recorded]]);
  });

  it("asks for the fields a payment from the customer must hold, and says a refusal of one under it", async () => {
    const batch: FieldShape = {
      var: "cheque_batch",
      name: "Cheque batch",
      kind: "text",
      choices: [],
      required: true,
      required_when: "",
    };
    await open({ [RECORD]: refused("Cheque batch is required.", "fields.cheque_batch") }, { fields: [batch] });
    expect(
      win()
        .findAll("label")
        .map((l) => l.text()),
    ).toEqual([
      "Amount",
      "Paid on",
      "How",
      "Reference (optional)",
      "Cheque batch *",
      "Email a receipt to will@ospreycharter.example",
    ]);
    expect(win().get('[data-field="cheque_batch"]').classes()).toContain("col-sm-6");
    expect(win().get('[data-field="cheque_batch"] .form-text').text()).toBe(
      "A custom field, set in Settings › Custom fields.",
    );
    await submit(false);
    expect(sent(fetchMock, RECORD)).toMatchObject({ fields: {} });
    expect(feedback()).toEqual(["Cheque batch is required."]);
    expect(win().find(".alert-danger").exists()).toBe(false);

    answer(fetchMock, { [RECORD]: recorded });
    await field<HTMLInputElement>("Cheque batch").setValue("B-7");
    expect(feedback()).toEqual([]);
    await submit();
    expect(sent(fetchMock, RECORD)).toMatchObject({ fields: { cheque_batch: "B-7" } });
  });
});
