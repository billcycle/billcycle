// SPDX-License-Identifier: Apache-2.0
import { DOMWrapper, flushPromises, mount, type VueWrapper } from "@vue/test-utils";
import { afterEach, beforeEach, describe, expect, it, vi } from "vitest";
import { createMemoryHistory, createRouter, type Router } from "vue-router";

import { answer, asked, sent, type Answers } from "@/__tests__/answer";
import { json, sam } from "@/__tests__/staff";
import { depositSlip, drawn, poRequired } from "@/features/custom-fields/__tests__/fields";
import { harbor } from "@/features/customers/__tests__/customers";
import PaymentNewView from "@/features/payments/PaymentNewView.vue";
import { useAdminSessionStore, type Staff } from "@/stores/adminSession";
import { useToastsStore } from "@/stores/toasts";

import { choices, kestrelRef, lateInvoice, openFor, ospreyRef, payment, soonInvoice } from "./payments";

const fetchMock = vi.fn<typeof fetch>();
// The days are said as this year's, which leaves the year out, on the tests' today, which is the business's too.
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

// A role that may record payments.
const biller: Staff = { ...sam, role: "billing", permissions: ["customers.read", "payments.record"] };

const CHOICES = "GET /admin/payments/choices";
const FIELDS = "GET /admin/custom-fields";
const OPEN = "GET /admin/payments/open/osprey-charter";
const RECORD = "POST /admin/payments";
const OVERDUE = "GET /admin/invoices/overdue";
const base: Answers = {
  [CHOICES]: choices,
  [FIELDS]: { items: [] },
  [OPEN]: openFor(),
  [OVERDUE]: { count: 0, totals: [], remind_after: [] },
};
// The payment recording $1,000.00 from Osprey Charter Services towards INV-2026-0281 makes, as the server answers it.
const recorded = payment({
  number: "PAY-2026-0415",
  customer: ospreyRef,
  received_on: "2026-12-07",
  method: "transfer",
  reference: "Wire 88213",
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
// held is an answer that waits until the test gives it, and the way to give it.
function held(): { answer: () => Response; give: (r: Response) => void } {
  let give: (r: Response) => void = () => {};
  const waiting = new Promise<Response>((resolve) => (give = resolve));
  return { answer: () => waiting as unknown as Response, give: (r) => give(r) };
}

const Blank = { template: "<p>page</p>" };
async function open(at = "/payments/new", answers: Answers = {}): Promise<Router> {
  useAdminSessionStore().me = biller;
  answer(fetchMock, { ...base, ...answers });
  const router = createRouter({
    history: createMemoryHistory(),
    routes: [
      { path: "/payments", name: "admin-payments", component: Blank },
      { path: "/payments/new", name: "admin-payment-new", component: PaymentNewView },
      { path: "/payments/:number", name: "admin-payment", component: { template: "<p>payment</p>" } },
      { path: "/customers/:slug", name: "admin-customer", component: Blank },
      { path: "/settings/custom-fields", name: "admin-settings-custom-fields", component: Blank },
      { path: "/settings/portal", name: "admin-settings-portal", component: Blank },
    ],
  });
  await router.push(at);
  wrapper = mount({ template: "<RouterView />" }, { global: { plugins: [router] } });
  await flushPromises();
  return router;
}

// A field by the words of its label.
function field<T extends Element>(label: string) {
  const named = wrapper!.findAll("label").find((l) => l.text().startsWith(label))!;
  return wrapper!.get<T>(`[id="${named.attributes("for")}"]`);
}
const customer = () => field<HTMLSelectElement>("Customer");
const amount = () => field<HTMLInputElement>("Amount received");
const receivedOn = () => field<HTMLInputElement>("Received on");
const how = () => field<HTMLSelectElement>("How");
const reference = () => field<HTMLInputElement>("Reference");
async function choose(slug: string): Promise<void> {
  await customer().setValue(slug);
  await flushPromises();
}
// The cards, by what each heads itself, and the headings in the order they come.
const headings = () => wrapper!.findAll(".card-header h2").map((h) => h.text());
function card(title: string): DOMWrapper<Element> {
  const found = wrapper!.findAll(".card").find((c) => c.find(".card-header h2").text() === title);
  return new DOMWrapper(found!.element);
}
const sub = () => wrapper!.get(".bc-head .bc-sub");
// The open invoices: each row's cells, whether each is ticked, and each share as typed.
const rows = () =>
  wrapper!.findAll("tbody tr").map((tr) =>
    tr
      .findAll("td")
      .map((td) => td.text())
      .slice(1, 4),
  );
const boxes = () => wrapper!.findAll<HTMLInputElement>('tbody input[type="checkbox"]');
const shareFields = () => wrapper!.findAll<HTMLInputElement>("tbody input.form-control");
const ticks = () => boxes().map((b) => b.element.checked);
const shares = () => shareFields().map((i) => i.element.value);
// The summary: its lines, the button that records, and what does not add up.
const summary = () =>
  card("Summary")
    .findAll(".bc-row-line")
    .map((l) => l.text());
const recordButton = () => card("Summary").get<HTMLButtonElement>('button[type="submit"]');
const problem = () => card("Summary").find('[role="status"]');
const feedback = () => wrapper!.findAll(".invalid-feedback").map((f) => f.text());
const toasts = () => useToastsStore().items.map((t) => t.message);
async function submit(): Promise<void> {
  await wrapper!.get("form").trigger("submit");
  await flushPromises();
}

describe("recording a payment", () => {
  it("offers the customers, the ways and today, and waits for a customer", async () => {
    await open();
    expect(asked(fetchMock)).toEqual([CHOICES, FIELDS]);
    expect(wrapper!.get("h1").text()).toBe("Record a payment");
    expect(sub().text()).toBe("Money that came in outside Stripe and PayPal");
    const cancel = wrapper!.get(".bc-head .bc-acts a");
    expect(cancel.text()).toBe("Cancel");
    expect(cancel.attributes("href")).toBe("/payments");
    expect(headings()).toEqual(["The payment", "Open invoices", "Summary"]);
    expect(wrapper!.findAll("label").map((l) => l.text())).toEqual([
      "Customer *",
      "Amount received *",
      "Received on",
      "How",
      "Reference (optional)",
    ]);
    expect(
      customer()
        .findAll("option")
        .map((o) => o.text()),
    ).toEqual(["Choose a customer", "Harbor & Pine Dental", "Kestrel Law", "Osprey Charter Services"]);
    expect(customer().element.value).toBe("");
    // Until a customer says otherwise, an amount is in US dollars.
    expect(amount().element.value).toBe("");
    expect(amount().attributes("placeholder")).toBe("0.00");
    expect(amount().element.previousElementSibling!.textContent).toBe("$");
    // Received today, and never on a day to come.
    expect(receivedOn().element.value).toBe("2026-12-08");
    expect(receivedOn().attributes("max")).toBe("2026-12-08");
    expect(
      how()
        .findAll("option")
        .map((o) => o.text()),
    ).toEqual(["Check", "Bank transfer", "Cash", "Other"]);
    expect(how().element.value).toBe("check");
    expect(wrapper!.get(`[id="${how().attributes("aria-describedby")}"]`).text()).toBe(
      "Card, bank account and PayPal payments are not recorded here.",
    );
    expect(card("The payment").get(".bc-sub").text()).toBe(
      "For a check, a transfer or cash. Payments through Stripe (card and bank account) and through PayPal record " +
        "themselves, when the provider confirms them.",
    );
    expect(reference().attributes("placeholder")).toBe("Check number or note");
    expect(reference().attributes("maxlength")).toBe("200");
    expect(card("Open invoices").get(".bc-empty-title").text()).toBe("Choose a customer");
    expect(card("Open invoices").get(".bc-empty p").text()).toBe(
      "Their open invoices show here, oldest first, ready to share the payment between them.",
    );
    expect(card("Summary").get("p").text()).toBe(
      "Choose the customer and type the amount. The receipt is emailed when it is recorded.",
    );
    expect(recordButton().text()).toBe("Record payment");
    expect(recordButton().element.disabled).toBe(true);
  });

  it("lists the customer's open invoices, the soonest due first, each saying how late it is or how soon it is due", async () => {
    await open();
    await choose("osprey-charter");
    expect(asked(fetchMock)).toEqual([CHOICES, FIELDS, OPEN]);
    expect(sub().text()).toBe("From Osprey Charter Services");
    expect(sub().get("a").attributes("href")).toBe("/customers/osprey-charter");
    const invoices = card("Open invoices");
    expect(invoices.get(".card-header .bc-sub").text()).toBe("Osprey Charter Services: 2 invoices, $2,499.00 owed");
    expect(invoices.findAll("th").map((th) => th.text())).toEqual(["Include", "Invoice", "Due", "Owed", "Apply"]);
    // Under each number what it was for, or on a phone, where Owed is hidden, what it owes.
    expect(rows()).toEqual([
      ["INV-2026-0281Charter software, SeptemberOwes $1,000.00", "Sep 693 days late", "$1,000.00"],
      ["INV-2026-0402Charter software, NovemberOwes $1,499.00", "Dec 18in 10 days", "$1,499.00"],
    ]);
    expect(invoices.findAll("tbody .text-danger").map((s) => s.text())).toEqual(["93 days late"]);
    expect(boxes().map((b) => b.attributes("aria-label"))).toEqual(["Include INV-2026-0281", "Include INV-2026-0402"]);
    expect(shareFields().map((i) => i.attributes("aria-label"))).toEqual([
      "Apply to INV-2026-0281",
      "Apply to INV-2026-0402",
    ]);
    // Nothing is shared out before an amount is typed.
    expect(ticks()).toEqual([false, false]);
    expect(shares()).toEqual(["0.00", "0.00"]);
    expect(invoices.text()).toContain("Filled oldest first. Change any amount, or untick an invoice.");
    expect(invoices.get(".btn-link").text()).toBe("Clear all");
    expect(card("Summary").get("p").text()).toBe(
      "Choose the customer and type the amount. The receipt is emailed when it is recorded.",
    );
    expect(headings()).toEqual(["The payment", "Open invoices", "Summary"]);
  });

  it("says the late fees each invoice is owed with after what it was for, as drawn", async () => {
    const fee = { ...lateInvoice, total: 102500, balance: 102500, late_fees: 1, fees_total: 2500 };
    await open("/payments/new", {
      [OPEN]: openFor({
        invoices: [fee, { ...soonInvoice, title: "", late_fees: 2, fees_total: 5000 }],
      }),
    });
    await choose("osprey-charter");
    expect(rows().map(([invoice]) => invoice)).toEqual([
      "INV-2026-0281Charter software, September · with a $25.00 late feeOwes $1,025.00",
      "INV-2026-0402with $50.00 in late feesOwes $1,499.00",
    ]);
  });

  it("fills the invoices with the amount received, the oldest first, each with no more than it owes", async () => {
    await open();
    await choose("osprey-charter");
    await amount().setValue("1000");
    expect(shares()).toEqual(["1000.00", "0.00"]);
    // The invoice the amount does not reach is left unticked, as the drawing has it.
    expect(ticks()).toEqual([true, false]);
    expect(summary()).toEqual(["Received$1,000.00", "To INV-2026-0281$1,000.00", "Owed after this$1,499.00"]);
    expect(problem().exists()).toBe(false);
    expect(recordButton().text()).toBe("Record $1,000.00");
    expect(recordButton().element.disabled).toBe(false);
    // Record carries the drawing's check, with its icon and words at the left of the full-width button.
    expect(recordButton().find(".bi-check2").exists()).toBe(true);
    expect(recordButton().classes()).toContain("d-inline-flex");
    expect(recordButton().classes()).not.toContain("justify-content-center");
    expect(card("Summary").get("p").text()).toBe("It takes the number PAY-2026-0415.");
    // What it leaves owed, with an overdue invoice among them.
    expect(card("What is still owed").get("p").text()).toBe(
      "$1,499.00 is still owed after this. Reminders carry on for what is left, and an overdue invoice stays " +
        "overdue until it is paid in full.",
    );
    await amount().setValue("2000");
    expect(shares()).toEqual(["1000.00", "1000.00"]);
    expect(ticks()).toEqual([true, true]);
    expect(summary()).toEqual([
      "Received$2,000.00",
      "To INV-2026-0281$1,000.00",
      "To INV-2026-0402$1,000.00",
      "Owed after this$499.00",
    ]);
    // Paid in full, nothing is still owed.
    await amount().setValue("$2,499.00");
    expect(shares()).toEqual(["1000.00", "1499.00"]);
    expect(summary().at(-1)).toBe("Owed after this$0.00");
    expect(headings()).toEqual(["The payment", "Open invoices", "Summary"]);
    expect(recordButton().element.disabled).toBe(false);
  });

  it("keeps what more came in than is owed as account credit, as the drawing's What is left over says, and records it so", async () => {
    await open("/payments/new", { [RECORD]: () => json(recorded, 201) });
    await choose("osprey-charter");
    await amount().setValue("3000");
    expect(shares()).toEqual(["1000.00", "1499.00"]);
    expect(problem().exists()).toBe(false);
    expect(headings()).toEqual(["The payment", "Open invoices", "What is left over", "Summary"]);
    const keep = field<HTMLInputElement>("Keep $501.00 as account credit");
    expect(keep.attributes("type")).toBe("radio");
    expect(keep.element.checked).toBe(true);
    expect(wrapper!.get(`[id="${keep.attributes("aria-describedby")}"]`).text()).toBe(
      "It comes off their next invoice on its own.",
    );
    expect(summary()).toEqual([
      "Received$3,000.00",
      "To INV-2026-0281$1,000.00",
      "To INV-2026-0402$1,499.00",
      "Account credit$501.00",
      "Owed after this$0.00",
    ]);
    expect(recordButton().text()).toBe("Record $3,000.00");
    expect(recordButton().element.disabled).toBe(false);
    await submit();
    expect(sent(fetchMock, RECORD)).toMatchObject({
      amount: 300000,
      invoices: [
        { number: "INV-2026-0281", amount: 100000 },
        { number: "INV-2026-0402", amount: 149900 },
      ],
      left_over: "credit",
    });
  });

  it("says the day credit comes off, as the drawing does, when one of their subscriptions makes their next invoice", async () => {
    await open("/payments/new", { [OPEN]: openFor({ next_invoice: "2026-12-20" }) });
    await choose("osprey-charter");
    await amount().setValue("3000");
    const keep = field<HTMLInputElement>("Keep $501.00 as account credit");
    expect(wrapper!.get(`[id="${keep.attributes("aria-describedby")}"]`).text()).toBe(
      "It comes off their next invoice on its own, on Dec 20.",
    );
  });

  it("says the payment shows in their portal at once only where the customer has the portal", async () => {
    await open("/payments/new", { [OPEN]: openFor({ portal: true }) });
    await choose("osprey-charter");
    await amount().setValue("1000");
    expect(card("Summary").get("p").text()).toBe(
      "It takes the number PAY-2026-0415, and shows in their portal at once.",
    );
  });

  it("is one column until 1200px, as drawn", async () => {
    await open();
    const columns = wrapper!.get("form.row").element.children;
    expect([...columns].map((c) => c.classList.contains("col-xl-8") || c.classList.contains("col-xl-4"))).toEqual([
      true,
      true,
    ]);
    expect(wrapper!.find("form.row .col-lg-8, form.row .col-lg-4").exists()).toBe(false);
  });

  it("marks what more came in than is owed to give back when that is chosen, as the drawing's second choice says, and records it so", async () => {
    await open("/payments/new", { [RECORD]: () => json(recorded, 201) });
    await choose("osprey-charter");
    await amount().setValue("3000");
    const back = field<HTMLInputElement>("Mark $501.00 to give back");
    expect(back.attributes("type")).toBe("radio");
    expect(back.element.checked).toBe(false);
    expect(wrapper!.get(`[id="${back.attributes("aria-describedby")}"]`).text()).toBe(
      "Listed under Refunds until it is returned.",
    );
    await back.setValue(true);
    expect(field<HTMLInputElement>("Keep $501.00 as account credit").element.checked).toBe(false);
    expect(summary()).toEqual([
      "Received$3,000.00",
      "To INV-2026-0281$1,000.00",
      "To INV-2026-0402$1,499.00",
      "To give back$501.00",
      "Owed after this$0.00",
    ]);
    await submit();
    expect(sent(fetchMock, RECORD)).toMatchObject({ amount: 300000, left_over: "give_back" });
  });

  it("keeps it as account credit after all when that is chosen again", async () => {
    await open("/payments/new", { [RECORD]: () => json(recorded, 201) });
    await choose("osprey-charter");
    await amount().setValue("3000");
    await field<HTMLInputElement>("Mark $501.00 to give back").setValue(true);
    await field<HTMLInputElement>("Keep $501.00 as account credit").setValue(true);
    expect(summary()).toContain("Account credit$501.00");
    await submit();
    expect(sent(fetchMock, RECORD)).toMatchObject({ amount: 300000, left_over: "credit" });
  });

  it("says nothing of what is left over once the invoices take all of it, whatever was chosen for it", async () => {
    await open("/payments/new", { [RECORD]: () => json(recorded, 201) });
    await choose("osprey-charter");
    await amount().setValue("3000");
    await field<HTMLInputElement>("Mark $501.00 to give back").setValue(true);
    await amount().setValue("2499");
    expect(headings()).not.toContain("What is left over");
    await submit();
    expect(sent(fetchMock, RECORD)).toMatchObject({ amount: 249900, left_over: "" });
  });

  it("says a refusal of what is left over under it", async () => {
    await open("/payments/new", { [RECORD]: refused("Keep what is left over as account credit.", "left_over") });
    await choose("osprey-charter");
    await amount().setValue("3000");
    await submit();
    expect(card("What is left over").get('[role="alert"]').text()).toBe("Keep what is left over as account credit.");
    expect(field<HTMLInputElement>("Keep $501.00 as account credit").classes()).toContain("is-invalid");
    expect(field<HTMLInputElement>("Mark $501.00 to give back").classes()).toContain("is-invalid");
    expect(card("Summary").find('[role="alert"]').exists()).toBe(false);
  });

  it("shares nothing out until it has an amount above nothing that it can read", async () => {
    await open();
    await choose("osprey-charter");
    await amount().setValue("1000");
    for (const typed of ["0", "12.345", "abc", ""]) {
      await amount().setValue(typed);
      expect(shares(), typed).toEqual(["0.00", "0.00"]);
      expect(ticks(), typed).toEqual([false, false]);
      expect(card("Summary").get("p").text(), typed).toBe(
        "Choose the customer and type the amount. The receipt is emailed when it is recorded.",
      );
      expect(recordButton().element.disabled, typed).toBe(true);
      expect(problem().exists(), typed).toBe(false);
    }
  });

  it("says what a payment leaves owed without the overdue warning when nothing is late, and what is due today", async () => {
    await open("/payments/new", {
      [OPEN]: openFor({ invoices: [{ ...lateInvoice, due_on: "2026-12-08" }, soonInvoice] }),
    });
    await choose("osprey-charter");
    expect(rows()[0]![1]).toBe("Dec 8today");
    expect(card("Open invoices").find("tbody .text-danger").exists()).toBe(false);
    await amount().setValue("500");
    expect(card("What is still owed").get("p").text()).toBe(
      "$1,999.00 is still owed after this. Reminders carry on for what is left.",
    );
  });

  it("leaves out an invoice unticked, sharing the amount among the rest, and puts it back when ticked again", async () => {
    await open();
    await choose("osprey-charter");
    await amount().setValue("1000");
    await boxes()[0]!.setValue(false);
    expect(ticks()).toEqual([false, true]);
    expect(shares()).toEqual(["0.00", "1000.00"]);
    expect(summary()).toEqual(["Received$1,000.00", "To INV-2026-0402$1,000.00", "Owed after this$1,499.00"]);
    // An amount typed afresh passes over the invoice left out.
    await amount().setValue("1200");
    expect(shares()).toEqual(["0.00", "1200.00"]);
    await boxes()[0]!.setValue(true);
    expect(ticks()).toEqual([true, true]);
    expect(shares()).toEqual(["1000.00", "200.00"]);
    expect(problem().exists()).toBe(false);
  });

  it("gives an invoice ticked all it owes when the amount has nothing left for it, for the sums to be made to agree", async () => {
    await open();
    await choose("osprey-charter");
    await amount().setValue("1000");
    await boxes()[1]!.setValue(true);
    expect(ticks()).toEqual([true, true]);
    expect(shares()).toEqual(["1000.00", "1499.00"]);
    expect(problem().text()).toBe("That applies $2,499.00, more than the $1,000.00 received.");
    expect(recordButton().element.disabled).toBe(true);
    await amount().setValue("2499");
    expect(problem().exists()).toBe(false);
    expect(recordButton().element.disabled).toBe(false);
  });

  it("takes a share typed as the person's, says when the shares do not come to the amount, and fills afresh for a new amount", async () => {
    await open();
    await choose("osprey-charter");
    await amount().setValue("1000");
    await shareFields()[0]!.setValue("250");
    expect(ticks()).toEqual([true, false]);
    expect(shares()).toEqual(["250", "0.00"]);
    expect(problem().exists()).toBe(false);
    expect(card("What is left over").text()).toContain("Keep $750.00 as account credit");
    await shareFields()[1]!.setValue("750");
    expect(ticks()).toEqual([true, true]);
    expect(problem().exists()).toBe(false);
    expect(recordButton().element.disabled).toBe(false);
    expect(summary()).toEqual([
      "Received$1,000.00",
      "To INV-2026-0281$250.00",
      "To INV-2026-0402$750.00",
      "Owed after this$1,499.00",
    ]);
    expect(headings()).not.toContain("What is left over");
    // A share typed as nothing leaves its invoice unticked, and what it had is kept as credit.
    await shareFields()[0]!.setValue("");
    expect(ticks()).toEqual([false, true]);
    expect(summary()).toContain("Account credit$250.00");
    // A new amount fills the invoices afresh, the oldest first.
    await amount().setValue("1500");
    expect(shares()).toEqual(["1000.00", "500.00"]);
  });

  it("says when a share is more than its invoice owes, and marks one it cannot read, waiting for both", async () => {
    await open();
    await choose("osprey-charter");
    await amount().setValue("1000");
    await shareFields()[0]!.setValue("1200");
    expect(shareFields()[0]!.classes()).toContain("is-invalid");
    expect(problem().text()).toBe("INV-2026-0281 is owed $1,000.00, so no more than that can go to it.");
    expect(recordButton().element.disabled).toBe(true);
    // A share it cannot read yet keeps its invoice ticked, and counts for nothing.
    await shareFields()[0]!.setValue("2.5.0");
    expect(shareFields()[0]!.classes()).toContain("is-invalid");
    expect(ticks()).toEqual([true, false]);
    expect(problem().exists()).toBe(false);
    expect(recordButton().element.disabled).toBe(true);
    // It waits for that share even once the rest come to the amount.
    await shareFields()[1]!.setValue("1000");
    expect(problem().exists()).toBe(false);
    expect(summary()).toEqual(["Received$1,000.00", "To INV-2026-0402$1,000.00", "Owed after this$1,499.00"]);
    expect(recordButton().element.disabled).toBe(true);
    expect(shareFields()[1]!.classes()).not.toContain("is-invalid");
  });

  it("puts back an invoice left out when a share is typed for it", async () => {
    await open();
    await choose("osprey-charter");
    await amount().setValue("1000");
    await boxes()[0]!.setValue(false);
    await shareFields()[0]!.setValue("400");
    expect(ticks()).toEqual([true, true]);
    expect(shares()).toEqual(["400", "1000.00"]);
    expect(problem().text()).toBe("That applies $1,400.00, more than the $1,000.00 received.");
  });

  it("leaves every invoice out with Clear all, and keeps them out as the amount changes", async () => {
    await open();
    await choose("osprey-charter");
    await amount().setValue("1000");
    await card("Open invoices").get(".btn-link").trigger("click");
    expect(ticks()).toEqual([false, false]);
    expect(shares()).toEqual(["0.00", "0.00"]);
    // All of it is then kept as account credit.
    expect(summary()).toEqual(["Received$1,000.00", "Account credit$1,000.00", "Owed after this$2,499.00"]);
    expect(problem().exists()).toBe(false);
    expect(recordButton().element.disabled).toBe(false);
    await amount().setValue("1500");
    expect(shares()).toEqual(["0.00", "0.00"]);
    // Ticking one puts it back with what the amount has for it.
    await boxes()[1]!.setValue(true);
    expect(ticks()).toEqual([false, true]);
    expect(shares()).toEqual(["0.00", "1499.00"]);
    expect(summary()).toContain("Account credit$1.00");
  });

  it("records the payment, says so, asks for the rail's count again, and opens the payment's page", async () => {
    const router = await open("/payments/new", { [RECORD]: () => json(recorded, 201) });
    await choose("osprey-charter");
    await amount().setValue("1000");
    await receivedOn().setValue("2026-12-07");
    await how().setValue("transfer");
    await reference().setValue("Wire 88213");
    await submit();
    expect(sent(fetchMock, RECORD)).toEqual({
      customer: "osprey-charter",
      amount: 100000,
      received_on: "2026-12-07",
      method: "transfer",
      reference: "Wire 88213",
      invoices: [{ number: "INV-2026-0281", amount: 100000 }],
      left_over: "",
      email_receipt: true,
      fields: {},
    });
    expect(toasts()).toEqual(["PAY-2026-0415 recorded: $1,000.00 from Osprey Charter Services."]);
    expect(asked(fetchMock)).toContain(OVERDUE);
    expect(router.currentRoute.value.fullPath).toBe("/payments/PAY-2026-0415");
    expect(wrapper!.text()).toBe("payment");
  });

  it("emails the receipt to every address the customer's invoices go to, unless turned off", async () => {
    await open("/payments/new", {
      [OPEN]: openFor({ send_to: ["ap@copperline.example", "ines@copperline.example"] }),
      [RECORD]: () => json(recorded, 201),
    });
    await choose("osprey-charter");
    await amount().setValue("1000");
    // The switch is over the button, as the drawing has it.
    const receipt = field<HTMLInputElement>("Email a receipt to ap@copperline.example and 1 other");
    expect(
      card("Summary")
        .find(`[id="${receipt.attributes("id")}"]`)
        .exists(),
    ).toBe(true);
    expect(receipt.attributes("role")).toBe("switch");
    expect(receipt.element.checked).toBe(true);
    await receipt.setValue(false);
    await submit();
    expect(sent(fetchMock, RECORD)).toMatchObject({ email_receipt: false });
  });

  it("has no receipt to email for a customer whose invoices go nowhere", async () => {
    await open("/payments/new", { [OPEN]: openFor({ send_to: [] }), [RECORD]: () => json(recorded, 201) });
    await choose("osprey-charter");
    await amount().setValue("1000");
    expect(wrapper!.findAll("label").some((l) => l.text().startsWith("Email a receipt"))).toBe(false);
    await submit();
    expect(sent(fetchMock, RECORD)).toMatchObject({ email_receipt: false });
  });

  it("records once however often it is asked while recording", async () => {
    const answered = held();
    const router = await open("/payments/new", { [RECORD]: answered.answer });
    await choose("osprey-charter");
    await amount().setValue("2499");
    await wrapper!.get("form").trigger("submit");
    expect(recordButton().element.disabled).toBe(true);
    await wrapper!.get("form").trigger("submit");
    expect(asked(fetchMock).filter((a) => a === RECORD)).toHaveLength(1);
    expect(sent(fetchMock, RECORD)).toMatchObject({
      amount: 249900,
      invoices: [
        { number: "INV-2026-0281", amount: 100000 },
        { number: "INV-2026-0402", amount: 149900 },
      ],
    });
    answered.give(json(recorded, 201));
    await flushPromises();
    expect(router.currentRoute.value.fullPath).toBe("/payments/PAY-2026-0415");
  });

  it.each([
    ["the customer", "customer", "There is no such customer. Choose one from the list.", () => customer()],
    ["the amount", "amount", "Type the amount received.", () => amount()],
    ["the day", "received_on", "That day has not come yet.", () => receivedOn()],
    ["the way", "method", "Choose how it came: a check, a bank transfer, cash or some other way.", () => how()],
    ["the reference", "reference", "That is too long: 200 characters at most.", () => reference()],
  ])("says a refusal of %s under it, and stays to have it put right", async (_, name, error, input) => {
    const router = await open("/payments/new", { [RECORD]: refused(error, name) });
    await choose("osprey-charter");
    await amount().setValue("1000");
    await submit();
    expect(feedback()).toEqual([error]);
    expect(input().classes()).toContain("is-invalid");
    expect(card("Summary").find('[role="alert"]').exists()).toBe(false);
    expect(toasts()).toEqual([]);
    expect(router.currentRoute.value.fullPath).toBe("/payments/new");
    expect(recordButton().element.disabled).toBe(false);
  });

  it("says a refusal of the invoices under them, and one that names no field under the summary, each until it records again", async () => {
    await open("/payments/new", {
      [RECORD]: refused("INV-2026-0281 is not one of Osprey Charter Services's open invoices.", "invoices"),
    });
    await choose("osprey-charter");
    await amount().setValue("1000");
    await submit();
    expect(card("Open invoices").get('[role="alert"]').text()).toBe(
      "INV-2026-0281 is not one of Osprey Charter Services's open invoices.",
    );
    expect(feedback()).toEqual([]);
    expect(card("Summary").find('[role="alert"]').exists()).toBe(false);

    answer(fetchMock, {
      ...base,
      [RECORD]: () => json({ error: "internal error", code: "internal_error" }, 500),
    });
    await submit();
    expect(card("Open invoices").find('[role="alert"]').exists()).toBe(false);
    expect(card("Summary").get('[role="alert"]').text()).toBe(
      "Something went wrong on the server. Try again in a moment.",
    );

    answer(fetchMock, {
      ...base,
      [RECORD]: () => {
        throw new TypeError("Failed to fetch");
      },
    });
    await submit();
    expect(card("Summary").get('[role="alert"]').text()).toBe(
      "Couldn't reach the server. Check your connection and try again.",
    );
    // Choosing the customer again starts afresh.
    await choose("osprey-charter");
    await amount().setValue("1000");
    expect(card("Summary").find('[role="alert"]').exists()).toBe(false);
  });

  it("chooses to begin with the customer the address names, as the customer page opens it", async () => {
    await open("/payments/new?customer=osprey-charter");
    expect(asked(fetchMock)).toEqual([CHOICES, FIELDS, OPEN]);
    expect(customer().element.value).toBe("osprey-charter");
    expect(sub().text()).toBe("From Osprey Charter Services");
    expect(boxes()).toHaveLength(2);
  });

  // A third open invoice of theirs, due last, which the list did not choose.
  const laterInvoice = { ...soonInvoice, number: "INV-2026-0433", due_on: "2027-01-06", balance: 45000 };
  const named = [
    {
      name: "both of theirs, filled to what each owes",
      query: "&invoice=INV-2026-0402&invoice=INV-2026-0281",
      typed: "2499.00",
      ticked: [true, true, false],
      shares: ["1000.00", "1499.00", "0.00"],
      button: "Record $2,499.00",
    },
    {
      name: "one, given alone",
      query: "&invoice=INV-2026-0433",
      typed: "450.00",
      ticked: [false, false, true],
      shares: ["0.00", "0.00", "450.00"],
      button: "Record $450.00",
    },
    {
      name: "one still open, and one no longer",
      query: "&invoice=INV-2026-0402&invoice=INV-2026-0399",
      typed: "1499.00",
      ticked: [false, true, false],
      shares: ["0.00", "1499.00", "0.00"],
      button: "Record $1,499.00",
    },
  ];
  it.each(named)(
    "ticks only the invoices the address names, as the invoices list's Record payments opens it: $name",
    async ({ query, typed, ticked, shares: typedShares, button }) => {
      await open(`/payments/new?customer=osprey-charter${query}`, {
        [OPEN]: openFor({ invoices: [lateInvoice, soonInvoice, laterInvoice] }),
      });
      expect(customer().element.value).toBe("osprey-charter");
      expect(amount().element.value).toBe(typed);
      expect(ticks()).toEqual(ticked);
      expect(shares()).toEqual(typedShares);
      expect(recordButton().text()).toBe(button);
    },
  );

  it("begins as it does with the customer alone when none of the invoices the address names is open", async () => {
    await open("/payments/new?customer=osprey-charter&invoice=INV-2026-0399", {
      [OPEN]: openFor({ invoices: [lateInvoice, soonInvoice, laterInvoice] }),
    });
    expect(customer().element.value).toBe("osprey-charter");
    expect(amount().element.value).toBe("");
    expect(ticks()).toEqual([false, false, false]);
  });

  it.each([
    ["a customer it does not offer", "/payments/new?customer=gone-co"],
    ["two customers at once", "/payments/new?customer=osprey-charter&customer=kestrel-law"],
  ])("chooses nobody to begin with for %s in the address", async (_, at) => {
    await open(at);
    expect(asked(fetchMock)).toEqual([CHOICES, FIELDS]);
    expect(customer().element.value).toBe("");
    expect(card("Open invoices").get(".bc-empty-title").text()).toBe("Choose a customer");
  });

  it("says when a customer has nothing to pay, keeps what they pay as credit, and waits again once no customer is chosen", async () => {
    await open("/payments/new", { [OPEN]: openFor({ invoices: [] }) });
    await choose("osprey-charter");
    const invoices = card("Open invoices");
    expect(invoices.get(".bc-empty-title").text()).toBe("Nothing to pay");
    expect(invoices.get(".bc-empty p").text()).toBe(
      "Osprey Charter Services has no open invoices. What they pay is kept as account credit for their next one.",
    );
    expect(invoices.find(".card-header .bc-sub").exists()).toBe(false);
    expect(invoices.find("table").exists()).toBe(false);
    await amount().setValue("100");
    expect(recordButton().element.disabled).toBe(false);
    expect(headings()).toEqual(["The payment", "Open invoices", "What is left over", "Summary"]);
    expect(summary()).toEqual(["Received$100.00", "Account credit$100.00", "Owed after this$0.00"]);
    await choose("");
    expect(asked(fetchMock)).toEqual([CHOICES, FIELDS, OPEN]);
    expect(card("Open invoices").get(".bc-empty-title").text()).toBe("Choose a customer");
    expect(sub().text()).toBe("Money that came in outside Stripe and PayPal");
    expect(card("Summary").get("p").text()).toBe(
      "Choose the customer and type the amount. The receipt is emailed when it is recorded.",
    );
  });

  it("says when a customer's open invoices could not be read, and reads them again when they are chosen again", async () => {
    await open("/payments/new", {
      [OPEN]: () => json({ error: "internal error", code: "internal_error" }, 500),
    });
    await choose("osprey-charter");
    expect(card("Open invoices").get(".alert-danger").text()).toBe(
      "Something went wrong on the server. Try again in a moment.",
    );
    expect(card("Open invoices").find("table").exists()).toBe(false);
    answer(fetchMock, base);
    await choose("");
    await choose("osprey-charter");
    expect(card("Open invoices").find(".alert-danger").exists()).toBe(false);
    expect(boxes()).toHaveLength(2);
  });

  it("keeps to the customer chosen last when the invoices of one chosen before come after", async () => {
    const osprey = held();
    await open("/payments/new", {
      [OPEN]: osprey.answer,
      "GET /admin/payments/open/kestrel-law": openFor({
        customer: kestrelRef,
        invoices: [
          {
            number: "INV-2026-0311",
            title: "Contract review, December",
            due_on: "2026-12-20",
            currency: "USD",
            total: 80000,
            balance: 80000,
            late_fees: 0,
            fees_total: 0,
          },
        ],
      }),
    });
    await customer().setValue("osprey-charter");
    await choose("kestrel-law");
    expect(rows().map(([invoice]) => invoice)).toEqual(["INV-2026-0311Contract review, DecemberOwes $800.00"]);
    osprey.give(json(openFor()));
    await flushPromises();
    expect(rows().map(([invoice]) => invoice)).toEqual(["INV-2026-0311Contract review, DecemberOwes $800.00"]);
    expect(sub().text()).toBe("From Kestrel Law");
  });

  it("keeps to the customer chosen last when the invoices of one chosen before could not be read", async () => {
    const osprey = held();
    await open("/payments/new", {
      [OPEN]: osprey.answer,
      "GET /admin/payments/open/kestrel-law": openFor({ customer: kestrelRef }),
    });
    await customer().setValue("osprey-charter");
    await choose("kestrel-law");
    expect(boxes()).toHaveLength(2);
    osprey.give(json({ error: "internal error", code: "internal_error" }, 500));
    await flushPromises();
    expect(card("Open invoices").find(".alert-danger").exists()).toBe(false);
    expect(boxes()).toHaveLength(2);
  });

  it("says when what it offers could not be read, and offers no form", async () => {
    await open("/payments/new?customer=osprey-charter", {
      [CHOICES]: () => json({ error: "internal error", code: "internal_error" }, 500),
    });
    expect(wrapper!.get(".alert-danger").text()).toBe("Something went wrong on the server. Try again in a moment.");
    expect(wrapper!.find("form").exists()).toBe(false);
    expect(asked(fetchMock)).toEqual([CHOICES, FIELDS]);
  });

  it("writes amounts in the customer's currency, and reads the amount typed in it", async () => {
    await open("/payments/new", {
      [OPEN]: openFor({ currency: "CAD", invoices: [{ ...lateInvoice, currency: "CAD" }] }),
    });
    await choose("osprey-charter");
    expect(amount().element.previousElementSibling!.textContent).toBe("CA$");
    expect(card("Open invoices").get("tbody .input-group-text").text()).toBe("CA$");
    expect(card("Open invoices").get(".card-header .bc-sub").text()).toBe(
      "Osprey Charter Services: 1 invoice, CA$1,000.00 owed",
    );
    await amount().setValue("CA$250");
    expect(shares()).toEqual(["250.00"]);
    expect(summary()).toEqual(["ReceivedCA$250.00", "To INV-2026-0281CA$250.00", "Owed after thisCA$750.00"]);
    expect(recordButton().text()).toBe("Record CA$250.00");
  });
});

describe("the payment's custom fields", () => {
  // Beside the drawing's Deposit slip, two that a payment must hold: a cheque batch always, and a buyer while the
  // customer's PO required is yes.
  const batch = { ...depositSlip, id: 7, name: "Cheque batch", var: "cheque_batch", required: true };
  const buyer = { ...depositSlip, id: 8, name: "Buyer", var: "buyer", required: true, required_when: "po_required" };
  const inputs = () =>
    card("The payment")
      .findAll("[data-field]")
      .map((d) => d.attributes("data-field"));
  const label = (v: string) => card("The payment").get(`[data-field="${v}"] .form-label`).text();
  const under = (v: string) => card("The payment").get(`[data-field="${v}"] .form-text`);

  it("asks for them after the reference, each a custom field set in Settings, linked for those who may open it", async () => {
    await open("/payments/new", { [FIELDS]: { items: drawn() } });
    expect(inputs()).toEqual(["deposit_slip"]);
    expect(wrapper!.findAll("label").map((l) => l.text())).toEqual([
      "Customer *",
      "Amount received *",
      "Received on",
      "How",
      "Reference (optional)",
      "Deposit slip (optional)",
    ]);
    expect(under("deposit_slip").text()).toBe("A custom field, set in Settings › Custom fields.");
    expect(field("Deposit slip").attributes("aria-describedby")).toBe(under("deposit_slip").attributes("id"));
    expect(under("deposit_slip").find("a").exists()).toBe(false);
    useAdminSessionStore().me = { ...biller, permissions: [...biller.permissions, "settings.read"] };
    await flushPromises();
    expect(under("deposit_slip").get("a").attributes("href")).toBe("/settings/custom-fields");
    expect(under("deposit_slip").text()).toBe("A custom field, set in Settings › Custom fields.");
  });

  it("marks one required of the payment, reading the customer's fields when one depends on them", async () => {
    await open("/payments/new", {
      [FIELDS]: { items: [poRequired, depositSlip, batch, buyer] },
      "GET /admin/customers/osprey-charter": {
        ...harbor,
        slug: "osprey-charter",
        name: "Osprey Charter Services",
        fields: { po_required: "yes" },
      },
    });
    expect(inputs()).toEqual(["deposit_slip", "cheque_batch", "buyer"]);
    expect([label("cheque_batch"), label("buyer")]).toEqual(["Cheque batch *", "Buyer (optional)"]);
    await choose("osprey-charter");
    expect(asked(fetchMock)).toEqual([CHOICES, FIELDS, OPEN, "GET /admin/customers/osprey-charter"]);
    expect(label("buyer")).toBe("Buyer *");
    await choose("");
    expect(label("buyer")).toBe("Buyer (optional)");
  });

  it("records what the payment holds in them, and says a refusal of one under it", async () => {
    await open("/payments/new", {
      [FIELDS]: { items: [depositSlip, batch] },
      [RECORD]: refused("Cheque batch is required.", "fields.cheque_batch"),
    });
    await choose("osprey-charter");
    await amount().setValue("1000");
    await field<HTMLInputElement>("Deposit slip").setValue("DS-1207");
    await submit();
    expect(sent(fetchMock, RECORD)).toMatchObject({ fields: { deposit_slip: "DS-1207" } });
    expect(card("The payment").get('[data-field="cheque_batch"] .invalid-feedback').text()).toBe(
      "Cheque batch is required.",
    );
    expect(card("Summary").find('[role="alert"]').exists()).toBe(false);

    answer(fetchMock, { ...base, [FIELDS]: { items: [depositSlip, batch] }, [RECORD]: recorded });
    await field<HTMLInputElement>("Cheque batch").setValue("B-7");
    await submit();
    expect(sent(fetchMock, RECORD)).toMatchObject({ fields: { deposit_slip: "DS-1207", cheque_batch: "B-7" } });
    expect(toasts()).toEqual(["PAY-2026-0415 recorded: $1,000.00 from Osprey Charter Services."]);
  });

  it("says when the fields could not be read, and offers no form", async () => {
    await open("/payments/new", { [FIELDS]: () => json({ error: "internal error", code: "internal_error" }, 500) });
    expect(wrapper!.get(".alert-danger").text()).toBe("Something went wrong on the server. Try again in a moment.");
    expect(wrapper!.find("form").exists()).toBe(false);
  });
});
