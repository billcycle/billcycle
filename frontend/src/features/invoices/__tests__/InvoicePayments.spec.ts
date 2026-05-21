// SPDX-License-Identifier: Apache-2.0
import { flushPromises, mount, type VueWrapper } from "@vue/test-utils";
import { afterEach, describe, expect, it } from "vitest";
import { createMemoryHistory, createRouter } from "vue-router";

import type { PaidBy } from "@/features/invoices/api";
import InvoicePayments from "@/features/invoices/components/InvoicePayments.vue";

import { paidBy } from "./invoices";

let wrapper: VueWrapper | null = null;
afterEach(() => {
  wrapper?.unmount();
  wrapper = null;
});

const Page = { template: "<p>page</p>" };

// open draws the card's list as the invoice's page does, where each payment has a page of its own; charging is the
// saved card or bank account it offers to charge, "" for none.
async function open(payments: PaidBy[], recording = false, currency = "USD", charging = ""): Promise<void> {
  const router = createRouter({
    history: createMemoryHistory(),
    routes: [
      { path: "/", component: Page },
      { path: "/payments/:number", name: "admin-payment", component: Page },
      { path: "/credit-notes/:number", name: "admin-credit-note", component: Page },
    ],
  });
  await router.push("/");
  wrapper = mount(InvoicePayments, {
    props: { payments, currency, recording, charging },
    global: { plugins: [router] },
  });
  await flushPromises();
}

const items = () => wrapper!.findAll("li");

describe("the payments towards an invoice", () => {
  it("lists each, the first first, by what went to the invoice, with when, how and who, and where it stands", async () => {
    await open([
      paidBy({ amount: 50000 }),
      paidBy({
        number: "PAY-2026-0002",
        method: "transfer",
        reference: "",
        received_on: "2026-12-09",
        recorded_by: "Lee Chen",
        amount: 53869,
      }),
    ]);
    expect(items()).toHaveLength(2);
    const [check, transfer] = items();
    // How much is the link to the payment's own page, and a screen reader hears its number too.
    const link = check!.get("a");
    expect(link.text()).toBe("$500.00 · PAY-2026-0001");
    expect(link.attributes("href")).toBe("/payments/PAY-2026-0001");
    expect(link.get(".visually-hidden").text()).toBe("· PAY-2026-0001");
    expect(check!.get(".small").text()).toBe("Dec 8, 2026 · Check 3134 · recorded by Sam Ortiz");
    expect(check!.get(".bc-brand .bi").classes()).toContain("bi-envelope-paper");
    expect(check!.get(".bc-badge").text()).toBe("Succeeded");
    expect(check!.get(".bc-badge").attributes("data-tone")).toBe("ok");
    // Each way a payment comes has its own mark, and a transfer is named by its way alone.
    expect(transfer!.get("a").text()).toBe("$538.69 · PAY-2026-0002");
    expect(transfer!.get("a").attributes("href")).toBe("/payments/PAY-2026-0002");
    expect(transfer!.get(".small").text()).toBe("Dec 9, 2026 · Bank transfer · recorded by Lee Chen");
    expect(transfer!.get(".bc-brand .bi").classes()).toContain("bi-arrow-left-right");
    // With payments to list, there is nothing to say of none, nor anything to record from here.
    expect(wrapper!.find("p").exists()).toBe(false);
    expect(wrapper!.find("button").exists()).toBe(false);
  });

  it("says one paid online was, who charged one to the customer's saved card, and that autopay charged one", async () => {
    await open([
      paidBy({
        method: "card",
        reference: "",
        recorded_by: "",
        provider: "stripe",
        card: "visa",
        last4: "4242",
        fee: 2850,
      }),
      paidBy({
        number: "PAY-2026-0002",
        method: "card",
        reference: "",
        received_on: "2026-12-12",
        provider: "stripe",
        card: "visa",
        last4: "4242",
        amount: 233730,
        fee: 7012,
      }),
      // Tried now by staff, autopay's try is still autopay's.
      paidBy({
        number: "PAY-2026-0003",
        method: "card",
        reference: "",
        received_on: "2026-12-13",
        provider: "stripe",
        card: "mastercard",
        last4: "5100",
        autopay: true,
      }),
    ]);
    const [online, charged, autopay] = items();
    expect(online!.get("div.small").text()).toBe("Dec 8, 2026 · Visa ••4242 · paid online");
    // The card fee is beside what it paid, small and grey, as the drawing has it, not in the link's bold.
    expect(charged!.get("a").text()).toBe("$2,337.30 · PAY-2026-0002");
    const fee = charged!.get("span.small");
    expect(fee.text()).toBe("+ $70.12 card fee");
    expect(fee.classes()).toEqual(["small", "text-body-secondary"]);
    expect(fee.element.previousElementSibling!.tagName).toBe("A");
    expect(charged!.get("div.small").text()).toBe("Dec 12, 2026 · Visa ••4242 · charged by Sam Ortiz");
    expect(autopay!.get("div.small").text()).toBe("Dec 13, 2026 · Mastercard ••5100 · autopay");
    expect(autopay!.find("span.small").exists()).toBe(false);
  });

  it("lists what a payment's account credit paid apart, on the day it was applied and by whom", async () => {
    // One payment paid the invoice in part as it came in, and later, from what it left over, some more.
    await open([
      paidBy({ amount: 20000 }),
      paidBy({ amount: 10000, from_credit: true, applied_on: "2026-12-10", applied_by: "Lee Chen" }),
    ]);
    expect(items()).toHaveLength(2);
    const [came, credit] = items();
    expect(came!.get(".small").text()).toBe("Dec 8, 2026 · Check 3134 · recorded by Sam Ortiz");
    expect(credit!.get("a").text()).toBe("$100.00 · PAY-2026-0001");
    expect(credit!.get("a").attributes("href")).toBe("/payments/PAY-2026-0001");
    expect(credit!.get(".small").text()).toBe("Dec 10, 2026 · Account credit from PAY-2026-0001 · applied by Lee Chen");
    expect(credit!.get(".bc-badge").text()).toBe("Succeeded");
  });

  it("lists what a credit note's credit paid the same way, leading to the credit note, which has no status", async () => {
    await open([
      paidBy({
        number: "CN-2026-0007",
        credit_note: true,
        status: "",
        method: "",
        reference: "",
        received_on: "",
        recorded_by: "",
        amount: 12000,
        from_credit: true,
        applied_on: "2026-12-10",
        applied_by: "Sam Ortiz",
      }),
    ]);
    const [note] = items();
    expect(note!.get("a").text()).toBe("$120.00 · CN-2026-0007");
    expect(note!.get("a").attributes("href")).toBe("/credit-notes/CN-2026-0007");
    expect(note!.get(".small").text()).toBe("Dec 10, 2026 · Account credit from CN-2026-0007 · applied by Sam Ortiz");
    // It is marked as a credit note is in the rail, and has no badge.
    expect(note!.find(".bc-brand .bi-file-earmark-minus").exists()).toBe(true);
    expect(note!.find(".bc-badge").exists()).toBe(false);
  });

  it("writes what went to the invoice in the invoice's currency, and badges a payment by where it stands", async () => {
    await open([paidBy({ amount: 30000, status: "pending" })], true, "EUR");
    expect(items()[0]!.get("a").text()).toBe("€300.00 · PAY-2026-0001");
    expect(items()[0]!.get(".bc-badge").text()).toBe("Pending");
    expect(items()[0]!.get(".bc-badge").attributes("data-status")).toBe("pending");
  });

  it("says there are none yet, and offers to record one, on an invoice still owed for a role that may", async () => {
    await open([], true);
    expect(wrapper!.find("ul").exists()).toBe(false);
    const said = wrapper!.get("p");
    expect(said.text()).toBe("No payments yet. Record one, or send a reminder.");
    const record = said.get("button");
    expect(record.text()).toBe("Record one");
    expect(record.attributes("type")).toBe("button");
    await record.trigger("click");
    expect(wrapper!.emitted("record")).toEqual([[]]);
  });

  it("offers to charge the customer's saved card too, when there is one to charge", async () => {
    await open([], true, "USD", "charge the saved card");
    const said = wrapper!.get("p");
    expect(said.text()).toBe("No payments yet. Record one, or charge the saved card.");
    const [record, charge] = said.findAll("button");
    expect(record!.text()).toBe("Record one");
    expect(charge!.text()).toBe("charge the saved card");
    expect(charge!.attributes("type")).toBe("button");
    await charge!.trigger("click");
    expect(wrapper!.emitted("charge")).toEqual([[]]);
    expect(wrapper!.emitted("record")).toBeUndefined();
    await record!.trigger("click");
    expect(wrapper!.emitted("record")).toEqual([[]]);
  });

  it("says only that there are none yet when there is nothing to record from here", async () => {
    await open([]);
    expect(wrapper!.get("p").text()).toBe("No payments yet.");
    expect(wrapper!.find("button").exists()).toBe(false);
    expect(wrapper!.find("ul").exists()).toBe(false);
  });
});
