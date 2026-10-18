// SPDX-License-Identifier: Apache-2.0
import { flushPromises, mount, type VueWrapper } from "@vue/test-utils";
import { afterEach, beforeEach, describe, expect, it, vi } from "vitest";
import { createMemoryHistory, createRouter, type Router } from "vue-router";

import { answer, asked, sent, type Answers } from "@/__tests__/answer";
import { json, sam } from "@/__tests__/staff";
import type { Back, CreditNoteForm, Worked } from "@/features/credit-notes/api";
import CreditNoteNewView from "@/features/credit-notes/CreditNoteNewView.vue";
import { useAdminSessionStore, type Staff } from "@/stores/adminSession";
import { useTitleStore } from "@/stores/title";
import { useToastsStore } from "@/stores/toasts";

import { care, creditNote, fallMenu, mastercard, oldMill, summit, vermont, woodstock, worked } from "./creditNotes";

const fetchMock = vi.fn<typeof fetch>();
beforeEach(() => {
  paidBack = { payment: mastercard, amount: 21_000 };
  vi.stubGlobal("fetch", fetchMock);
  vi.useFakeTimers({ toFake: ["setTimeout", "clearTimeout", "Date"] });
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

const biller: Staff = { ...sam, role: "billing", permissions: ["customers.read", "invoices.void"] };
// An admin may refund too.
const admin: Staff = { ...biller, role: "admin", permissions: [...biller.permissions, "payments.refund"] };

const choices = {
  today: "2026-12-08",
  currency: "USD",
  customers: [
    { slug: summit.slug, name: summit.name },
    { slug: oldMill.slug, name: oldMill.name },
  ],
};

// paidBack is the payment of Old Mill Brewing's a refund goes back through, but for one for INV-2026-0322, on which
// nothing has been paid; null, none can take one.
let paidBack: Back | null = null;

// workedFor works New credit note out as the server would for Old Mill Brewing: their two open invoices, Vermont's
// rates, each taking 6% and 1% off the amount when it is taxable, the invoice's balance after the credit when it is
// applied now, and the payment a refund goes back through, which caps it when that is less. Summit Peak HOA has no
// rates, as the business is not registered in Vermont for them, and no address their invoices go to.
function workedFor(form: CreditNoteForm): Worked {
  if (!form.customer) {
    return worked();
  }
  if (form.customer === summit.slug) {
    return worked({
      customer: { ...summit, send_to: [] },
      currency: "USD",
      none: "not_registered",
      amount: form.amount,
      total: form.amount,
    });
  }
  const invoice = [fallMenu, care].find((i) => i.number === form.invoice) ?? null;
  const rates = [vermont, woodstock].map((r) => ({
    ...r,
    base: form.amount,
    amount: form.taxable ? Math.round((form.amount * Number(r.rate)) / 100) : 0,
  }));
  const tax = rates.reduce((sum, r) => sum + r.amount, 0);
  const total = form.amount + tax;
  const back = invoice === fallMenu ? null : paidBack;
  const limit = invoice ? (form.apply ? invoice.payable : invoice.total) : 0;
  return worked({
    customer: oldMill,
    invoices: [fallMenu, care],
    invoice,
    currency: "USD",
    rates,
    amount: form.amount,
    tax_total: tax,
    total,
    limit: form.refund && back && (!invoice || back.amount < limit) ? back.amount : limit,
    owes: invoice?.balance ?? 0,
    after: invoice && form.apply ? invoice.balance - total : 0,
    back,
  });
}

const Blank = { template: "<p>page</p>" };
async function open(at = "/credit-notes/new", answers: Answers = {}, me: Staff = biller): Promise<Router> {
  useAdminSessionStore().me = me;
  answer(fetchMock, {
    "GET /admin/invoices/choices": choices,
    ...answers,
  });
  const base = fetchMock.getMockImplementation()!;
  // Working out answers from what was sent, unless the test answers it itself.
  fetchMock.mockImplementation((input, init) => {
    if (String(input) === "/api/v1/admin/credit-notes/work-out" && !("POST /admin/credit-notes/work-out" in answers)) {
      return Promise.resolve(json(workedFor(JSON.parse(String(init!.body)) as CreditNoteForm)));
    }
    return base(input, init);
  });
  const router = createRouter({
    history: createMemoryHistory(),
    routes: [
      { path: "/credit-notes", name: "admin-credit-notes", component: Blank },
      { path: "/credit-notes/new", name: "admin-credit-note-new", component: CreditNoteNewView },
      { path: "/credit-notes/:number", name: "admin-credit-note", component: Blank },
    ],
  });
  await router.push(at);
  wrapper = mount({ template: "<RouterView />" }, { global: { plugins: [router] } });
  await settle();
  return router;
}

// settle lets the page work out what was last typed: the moment it waits after typing, and the answer.
async function settle(): Promise<void> {
  await flushPromises();
  await vi.advanceTimersByTimeAsync(300);
  await flushPromises();
}

const select = (label: string) =>
  wrapper!.findAll<HTMLSelectElement>("select").find((s) => s.element.labels?.[0]?.textContent?.startsWith(label))!;
const field = (label: string) =>
  wrapper!
    .findAll<HTMLInputElement>("input, textarea")
    .find((s) => s.element.labels?.[0]?.textContent?.startsWith(label))!;
const issued = () =>
  wrapper!
    .get("[data-test=when-issued]")
    .findAll(".bc-row-line")
    .map((l) => l.text());
const radios = () => wrapper!.findAll<HTMLInputElement>("input[type=radio]");
// choiceHelp is what is said under one of What happens to it's choices.
const choiceHelp = (i: number) =>
  radios()[i]!.element.closest(".form-check")!.querySelector(".form-text, .invalid-feedback")?.textContent;
const help = (el: { element: Element }) =>
  el.element.closest("div[class^=col]")!.querySelector(".form-text")?.textContent;

describe("New credit note", () => {
  it("says the number it takes and what it comes to before anything is chosen", async () => {
    await open();
    expect(asked(fetchMock).sort()).toEqual(["GET /admin/invoices/choices", "POST /admin/credit-notes/work-out"]);
    expect(sent(fetchMock, "POST /admin/credit-notes/work-out")).toEqual({
      customer: "",
      invoice: "",
      reason: "",
      amount: 0,
      taxable: false,
      apply: false,
      refund: false,
      email: false,
    });
    expect(wrapper!.get("h1").text()).toBe("New credit note");
    expect(wrapper!.get(".bc-sub").text()).toBe("It takes the number CN-2026-0008 when issued.");
    expect(useTitleStore().crumb).toBe("New");
    expect(wrapper!.findAll(".bc-head .btn").map((b) => b.text())).toEqual(["Cancel", "Issue credit note"]);
    expect(wrapper!.get(".bc-head a").attributes("href")).toBe("/credit-notes");
    expect(
      select("Customer")
        .findAll("option")
        .map((o) => o.text()),
    ).toEqual(["Choose a customer", "Summit Peak HOA", "Old Mill Brewing Co."]);
    expect(select("For invoice").element.disabled).toBe(true);
    expect(select("Tax").element.disabled).toBe(true);
    expect(radios().map((r) => [r.element.disabled, r.element.checked])).toEqual([
      [true, false],
      [false, true],
    ]);
    expect(wrapper!.get(".form-check-label").text()).toBe("Apply it to an invoice now");
    expect(wrapper!.text()).toContain("Choose the invoice it is for to apply it now.");
    expect(wrapper!.get("[role=switch]").element.getAttribute("disabled")).toBe("");
    expect(wrapper!.get(".form-switch label").text()).toBe("Email the credit note to the customer");
    expect(issued()).toEqual(["NumberCN-2026-0008", "Customer—", "Credit$0.00", "Kept as credit$0.00"]);
    expect(wrapper!.get("[data-test=when-issued] p").text()).toBe(
      "Credit notes count up with no gaps; one issued by mistake is voided, never deleted.",
    );
  });

  it("applies it to the invoice chosen, taxed as the invoice's lines were, and says what the invoice owes after", async () => {
    await open();
    await select("Customer").setValue(oldMill.slug);
    await settle();
    expect(
      select("For invoice")
        .findAll("option")
        .map((o) => o.text()),
    ).toEqual(["None", "INV-2026-0322 · Website changes, fall menu", "INV-2026-0433 · Website care"]);
    expect(help(select("Tax"))).toBe("Taxable takes off Vermont sales tax 6% + Woodstock local tax 1% too.");
    expect(wrapper!.get(".form-switch label").text()).toBe("Email the credit note to theo@oldmillbrewing.example");
    expect((wrapper!.get("[role=switch]").element as HTMLInputElement).checked).toBe(true);

    await select("For invoice").setValue("INV-2026-0322");
    await field("Amount").setValue("100.00");
    await field("Reason").setValue("The events calendar went live a week late.");
    await settle();
    expect(select("Tax").element.value).toBe("false");
    expect(help(select("Tax"))).toBe(
      "As the invoice's lines were. Taxable takes off Vermont sales tax 6% + Woodstock local tax 1% too.",
    );
    expect(help(field("Amount"))).toBe("Up to $780.00, the invoice's total");
    expect(radios().map((r) => r.element.checked)).toEqual([true, false]);
    expect(wrapper!.findAll(".form-check-label").map((l) => l.text())).toEqual([
      "Apply it to INV-2026-0322 now",
      "Keep it as account credit",
      "Email the credit note to theo@oldmillbrewing.example",
    ]);
    expect(wrapper!.text()).toContain("The balance goes from $780.00 to $680.00.");
    expect(issued()).toEqual([
      "NumberCN-2026-0008",
      "CustomerOld Mill Brewing Co.",
      "Credit$100.00",
      "Vermont sales tax 6%$0.00",
      "Woodstock local tax 1%$0.00",
      "INV-2026-0322 owes now$780.00",
      "Owes after$680.00",
    ]);
    // Not taxable, the rates take nothing off, in grey.
    expect(wrapper!.findAll("[data-test=when-issued] .text-body-secondary .bc-money")).toHaveLength(2);

    // Taxable, they take theirs off.
    await select("Tax").setValue("true");
    await settle();
    expect(issued().slice(2)).toEqual([
      "Credit$100.00",
      "Vermont sales tax 6%$6.00",
      "Woodstock local tax 1%$1.00",
      "INV-2026-0322 owes now$780.00",
      "Owes after$673.00",
    ]);

    // Kept as credit, the invoice is left as it is.
    await radios()[1]!.setValue(true);
    await settle();
    expect(issued().slice(-1)).toEqual(["Kept as credit$107.00"]);
    expect(sent(fetchMock, "POST /admin/credit-notes/work-out")).toMatchObject({ apply: false, taxable: true });
  });

  it("starts the tax as taxable for an invoice that was, and says the most it may come to when applied now", async () => {
    await open("/credit-notes/new?customer=old-mill-brewing&invoice=INV-2026-0433", {});
    expect((select("Customer").element as HTMLSelectElement).value).toBe(oldMill.slug);
    expect(select("For invoice").element.value).toBe("INV-2026-0433");
    expect(select("Tax").element.value).toBe("true");
    expect(radios()[0]!.element.checked).toBe(true);
    expect(help(field("Amount"))).toBe("Up to $212.00, the invoice's total");
    wrapper!.unmount();

    // Partly paid, with less to pay than it came to: applied now, it can take no more than that.
    const paid = { ...fallMenu, balance: 30_000, payable: 30_000 };
    await open("/credit-notes/new?customer=old-mill-brewing&invoice=INV-2026-0322", {
      "POST /admin/credit-notes/work-out": worked({
        customer: oldMill,
        invoices: [paid],
        invoice: paid,
        currency: "USD",
        limit: 30_000,
        owes: 30_000,
      }),
    });
    expect(help(field("Amount"))).toBe("Up to $300.00, what INV-2026-0322 can be paid now");
  });

  it("lets go of an invoice given in the address that is not open, and says why", async () => {
    await open("/credit-notes/new?customer=old-mill-brewing&invoice=INV-2026-0001", {
      "POST /admin/credit-notes/work-out": () =>
        json(
          {
            error: "INV-2026-0001 is not one of Old Mill Brewing Co.'s open invoices.",
            code: "validation",
            details: { field: "invoice" },
          },
          422,
        ),
    });
    expect(wrapper!.get(".alert-warning").text()).toBe(
      "INV-2026-0001 is not one of Old Mill Brewing Co.'s open invoices.",
    );
    expect(sent(fetchMock, "POST /admin/credit-notes/work-out")).toMatchObject({ invoice: "", apply: false });
    await select("Customer").setValue(summit.slug);
    await settle();
    expect(wrapper!.find(".alert-warning").exists()).toBe(false);
  });

  it("says why a customer who pays no tax, and whose invoices go nowhere, has neither", async () => {
    await open();
    await select("Customer").setValue(summit.slug);
    await settle();
    expect(select("Tax").element.disabled).toBe(true);
    expect(select("Tax").element.value).toBe("false");
    expect(help(select("Tax"))).toBe("Summit Peak HOA pays no sales tax, so it takes none off.");
    const email = wrapper!.get<HTMLInputElement>("[role=switch]");
    expect([email.element.disabled, email.element.checked]).toEqual([true, false]);
    expect(wrapper!.get(".form-switch .form-text").text()).toBe(
      "Summit Peak HOA has no address their invoices go to, so it cannot be emailed.",
    );
    // When issued keeps the drawing's Sales tax row, saying why none applies, as the invoice editor says it.
    expect(issued()).toEqual([
      "NumberCN-2026-0008",
      "CustomerSummit Peak HOA",
      "Credit$0.00",
      "Sales taxNone: not registered in Vermont",
      "Kept as credit$0.00",
    ]);
    expect(wrapper!.get("[data-test=when-issued] .bc-row-line:nth-child(4) .text-end").classes()).toContain(
      "text-body-secondary",
    );
  });

  it("names the first address it is emailed to and how many others, as the drawing does", async () => {
    await open("/credit-notes/new", {
      "POST /admin/credit-notes/work-out": worked({
        customer: { ...oldMill, send_to: ["theo@oldmillbrewing.example", "books@oldmillbrewing.example"] },
        currency: "USD",
      }),
    });
    await select("Customer").setValue(oldMill.slug);
    await settle();
    expect(wrapper!.get(".form-switch label").text()).toBe(
      "Email the credit note to theo@oldmillbrewing.example and 1 other",
    );
  });

  it("issues it, and opens it", async () => {
    const router = await open("/credit-notes/new", {
      "POST /admin/credit-notes": creditNote({ number: "CN-2026-0008" }),
    });
    await select("Customer").setValue(oldMill.slug);
    await settle();
    await select("For invoice").setValue("INV-2026-0322");
    await field("Amount").setValue("100");
    await field("Reason").setValue("The events calendar went live a week late.");
    // Turned off, it is not emailed.
    await wrapper!.get("[role=switch]").setValue(false);
    await settle();
    await wrapper!.get(".bc-head .btn-primary").trigger("click");
    await flushPromises();
    expect(sent(fetchMock, "POST /admin/credit-notes")).toEqual({
      customer: oldMill.slug,
      invoice: "INV-2026-0322",
      reason: "The events calendar went live a week late.",
      amount: 10_000,
      taxable: false,
      apply: true,
      refund: false,
      email: false,
    });
    expect(useToastsStore().items.map((x) => x.message)).toEqual(["Credit note CN-2026-0008 issued."]);
    expect(router.currentRoute.value.fullPath).toBe("/credit-notes/CN-2026-0008");
  });

  it("offers a role that may refund Refund it, through the payment it names, or says why nothing can go back", async () => {
    await open("/credit-notes/new", {}, admin);
    expect(wrapper!.findAll(".form-check-label").map((l) => l.text())).toEqual([
      "Apply it to an invoice now",
      "Keep it as account credit",
      "Refund it",
      "Email the credit note to the customer",
    ]);
    // With nobody chosen, nothing can go back, and nothing says why.
    expect(radios().map((r) => [r.element.disabled, r.element.checked])).toEqual([
      [true, false],
      [false, true],
      [true, false],
    ]);
    expect(choiceHelp(2)).toBeUndefined();

    await select("Customer").setValue(summit.slug);
    await settle();
    expect(radios()[2]!.element.disabled).toBe(true);
    expect(choiceHelp(2)).toBe("Summit Peak HOA has paid nothing to refund.");

    await select("Customer").setValue(oldMill.slug);
    await settle();
    expect(radios()[2]!.element.disabled).toBe(false);
    expect(choiceHelp(2)).toBe("Through PAY-2026-0301, paid Oct 2 by Mastercard ••8812.");

    // As drawn, nothing has been paid on INV-2026-0322.
    await select("For invoice").setValue("INV-2026-0322");
    await settle();
    expect(radios().map((r) => [r.element.disabled, r.element.checked])).toEqual([
      [false, true],
      [false, false],
      [true, false],
    ]);
    expect(choiceHelp(2)).toBe("Nothing has been paid on INV-2026-0322 to refund.");
  });

  it("refunds it as it is issued, up to what the payment can give back, and says where it goes", async () => {
    const router = await open(
      "/credit-notes/new",
      { "POST /admin/credit-notes/refunded": creditNote({ number: "CN-2026-0008" }) },
      admin,
    );
    await select("Customer").setValue(oldMill.slug);
    await settle();
    await select("For invoice").setValue("INV-2026-0433");
    await field("Amount").setValue("100");
    await field("Reason").setValue("The events calendar went live a week late.");
    await settle();
    expect(help(field("Amount"))).toBe("Up to $212.00, the invoice's total");
    await radios()[2]!.setValue(true);
    await settle();
    expect(sent(fetchMock, "POST /admin/credit-notes/work-out")).toMatchObject({ apply: false, refund: true });
    expect(help(field("Amount"))).toBe("Up to $210.00, what PAY-2026-0301 can give back");
    expect(issued().slice(-1)).toEqual(["Refunded to Mastercard ••8812$107.00"]);

    // A payment made by hand goes back by hand.
    paidBack = { payment: { ...mastercard, method: "check", reference: "3134", online: false }, amount: 50_000 };
    await field("Amount").setValue("150");
    await settle();
    expect(issued().slice(-1)).toEqual(["Refunded by hand$160.50"]);
    expect(help(field("Amount"))).toBe("Up to $212.00, the invoice's total");

    await wrapper!.get(".bc-head .btn-primary").trigger("click");
    await flushPromises();
    expect(sent(fetchMock, "POST /admin/credit-notes/refunded")).toMatchObject({
      invoice: "INV-2026-0433",
      amount: 15_000,
      apply: false,
      refund: true,
    });
    expect(router.currentRoute.value.fullPath).toBe("/credit-notes/CN-2026-0008");
  });

  it("keeps the credit once nothing can go back, and says a refused refund under Refund it", async () => {
    await open(
      "/credit-notes/new",
      {
        "POST /admin/credit-notes/refunded": () =>
          json(
            {
              error: "No more than $210.00 can go back through PAY-2026-0301.",
              code: "validation",
              details: { field: "refund" },
            },
            422,
          ),
      },
      admin,
    );
    await select("Customer").setValue(oldMill.slug);
    await settle();
    // With no invoice, the most it may come to is what the payment can give back.
    await radios()[2]!.setValue(true);
    await settle();
    expect(help(field("Amount"))).toBe("Up to $210.00, what PAY-2026-0301 can give back");
    await wrapper!.get(".bc-head .btn-primary").trigger("click");
    await flushPromises();
    expect(radios()[2]!.classes()).toContain("is-invalid");
    expect(choiceHelp(2)).toBe("No more than $210.00 can go back through PAY-2026-0301.");

    // The payment refunded elsewhere in the meantime, nothing can go back, and the credit is kept.
    paidBack = null;
    await field("Amount").setValue("5");
    await settle();
    expect(radios().map((r) => r.element.checked)).toEqual([false, true, false]);
    expect(choiceHelp(2)).toBe("Old Mill Brewing Co. has paid nothing to refund.");
  });

  it("says a refusal under the field it names until that field changes, and any other over the page", async () => {
    let refusal = { error: "Say why the credit is given: the customer reads it on the credit note.", field: "reason" };
    await open("/credit-notes/new", {
      "POST /admin/credit-notes": () =>
        json({ error: refusal.error, code: "validation", details: refusal.field ? { field: refusal.field } : {} }, 422),
    });
    await select("Customer").setValue(oldMill.slug);
    await settle();
    await wrapper!.get(".bc-head .btn-primary").trigger("click");
    await flushPromises();
    expect(field("Reason").classes()).toContain("is-invalid");
    expect(wrapper!.get(".invalid-feedback").text()).toBe(
      "Say why the credit is given: the customer reads it on the credit note.",
    );
    await field("Reason").setValue("Late.");
    expect(wrapper!.find(".invalid-feedback").exists()).toBe(false);

    refusal = {
      error: "With its tax the credit comes to $107.00, more than INV-2026-0322's total of $100.00.",
      field: "amount",
    };
    await wrapper!.get(".bc-head .btn-primary").trigger("click");
    await flushPromises();
    expect(field("Amount").classes()).toContain("is-invalid");
    expect(wrapper!.get(".invalid-feedback").text()).toContain("more than INV-2026-0322's total");
    await select("Tax").setValue("true");
    expect(wrapper!.find(".invalid-feedback").exists()).toBe(false);

    refusal = {
      error: "Old Mill Brewing Co. has no address their invoices go to, so the credit note cannot be emailed.",
      field: "email",
    };
    await wrapper!.get(".bc-head .btn-primary").trigger("click");
    await flushPromises();
    expect(wrapper!.get(".form-switch .invalid-feedback").text()).toContain("cannot be emailed");

    refusal = { error: "The database is down.", field: "" };
    await wrapper!.get(".bc-head .btn-primary").trigger("click");
    await flushPromises();
    expect(wrapper!.get(".alert-danger").text()).toBe("The database is down.");
  });

  it("says a working out refused under its field, and an amount it cannot read", async () => {
    await open("/credit-notes/new?customer=nobody", {
      "POST /admin/credit-notes/work-out": () =>
        json({ error: 'There is no customer "nobody".', code: "validation", details: { field: "customer" } }, 422),
    });
    expect(select("Customer").classes()).toContain("is-invalid");
    expect(wrapper!.get(".invalid-feedback").text()).toBe('There is no customer "nobody".');
    await field("Amount").setValue("1.2.3");
    expect(field("Amount").classes()).toContain("is-invalid");
  });

  it("says when what it offers cannot be read", async () => {
    await open("/credit-notes/new", {
      "GET /admin/invoices/choices": () => json({ error: "The database is down.", code: "internal" }, 500),
    });
    expect(wrapper!.get(".alert-danger").text()).toBe("The database is down.");
  });
});
