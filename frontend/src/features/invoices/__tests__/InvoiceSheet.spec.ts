// SPDX-License-Identifier: Apache-2.0
import { mount } from "@vue/test-utils";
import { describe, expect, it, vi } from "vitest";

import { harbor, juniper } from "@/features/customers/__tests__/customers";
import InvoiceSheet from "@/features/invoices/components/InvoiceSheet.vue";
import { i18n } from "@/i18n";
import type { SentField } from "@/utils/customFields";
import type { SheetInvoice } from "@/features/invoices/sheet";
import { dayAndYear } from "@/utils/dates";
import { money } from "@/utils/money";

import { billed, choices, draft } from "./invoices";

// The draft as the editor's Preview draws it, given the number it takes when it is sent.
const invoice: SheetInvoice = {
  number: "INV-2026-0002",
  status: "draft",
  issued_on: draft.issued_on,
  due_on: draft.due_on,
  terms_days: draft.terms_days,
  title: draft.title,
  note: "Thank you, Dana.\nSee you in January.",
  terms_text: "Payment is due within 15 days.",
  currency: "USD",
  lines: draft.lines,
  taxes: draft.taxes,
  subtotal: draft.subtotal,
  total: draft.total,
  amount_paid: 0,
  amount_credit: 0,
  balance: draft.total,
  paid_on: "",
  late_fees: [],
  deposit: null,
};

function sheet(more: Partial<InstanceType<typeof InvoiceSheet>["$props"]> = {}) {
  return mount(InvoiceSheet, {
    props: {
      invoice,
      business: choices.business,
      customer: harbor,
      language: "en",
      showRates: true,
      footNote: choices.note,
      paying: null,
      ...more,
    },
  });
}

const texts = (w: ReturnType<typeof sheet>, selector: string): string[] => w.findAll(selector).map((e) => e.text());

// The portal's address as an invoice names it, and where checks go.
const site = "billing.fjordworks.example";
const checks = "Checks to Fjord Works LLC, at the address above.";

describe("an invoice as the customer reads it", () => {
  it("is in the language it was written in, whatever language the page is in, as its PDF is", async () => {
    const w = sheet({
      language: "de",
      customer: { ...harbor, country: "DE" },
      invoice: {
        ...invoice,
        status: "paid",
        paid_on: "2026-12-20",
        late_fees: [{ fee_no: 1, amount: 2500, tax: 0, added_on: "2026-12-14" }] as SheetInvoice["late_fees"],
      },
      fields: [
        { name: "Signed", kind: "yes_no", value: "yes", on_pdf: true, in_portal: true },
        { name: "Starts", kind: "date", value: "2027-02-01", on_pdf: true, in_portal: true },
        { name: "Seats", kind: "number", value: "12.5", on_pdf: true, in_portal: true },
      ],
    });
    // Until its words are here it is the page's.
    expect(w.get("article").attributes("lang")).toBe("en");
    await vi.waitFor(() => expect(w.get("article").attributes("lang")).toBe("de-DE"));
    const de = (key: string, named = {}) => i18n.global.t(key, named, { locale: "de" });
    expect(w.get(".bc-sheet-word").text()).toBe(de("invoices.sheet.word"));
    expect(texts(w, ".bc-sheet-facts dt").slice(0, 2)).toEqual([
      de("invoices.sheet.number"),
      de("invoices.sheet.date"),
    ]);
    // A day as German writes one, not as Settings › General has English write it; a number as it was typed.
    expect(texts(w, ".bc-sheet-facts dd")[1]).toBe(dayAndYear(invoice.issued_on, "de-DE"));
    expect(texts(w, ".bc-sheet-facts dd").slice(-3)).toEqual([de("customFields.yes"), "1. Feb. 2027", "12,5"]);
    expect(texts(w, ".bc-totals dd.total")[0]).toBe(money(invoice.total, invoice.currency, "de-DE"));
    expect(texts(w, ".bc-totals dt")).toContain(de("invoices.sheet.lateFee", { day: "14. Dez." }));
    expect(w.get(".bc-sheet-notes").text()).toContain(de("invoices.sheet.paidInFull", { date: "20. Dezember 2026" }));
    expect(w.get(".bc-stamp").text()).toBe(de("invoices.statuses.paid"));
  });

  it("says who it is from, with its number and its days written as the business writes dates", () => {
    const w = sheet();
    expect(w.get("article").attributes("aria-label")).toBe("Invoice INV-2026-0002");
    expect(texts(w, ".bc-sheet-from p")).toEqual([
      "Fjord Works",
      "Fjord Works LLC",
      "12 Church Street\nBurlington, VT 05401",
      "Tax ID 83-1234567",
      "billing@fjordworks.example",
    ]);
    // Beside it, the number it collects a tax the invoice charges under.
    const gst = { ...draft.taxes[0]!, kind: "place" as const, name: "GST", registration: "123456789 RT0001" };
    const taxed = sheet({ invoice: { ...invoice, taxes: [gst] } });
    expect(texts(taxed, ".bc-sheet-from p").slice(3, 5)).toEqual(["Tax ID 83-1234567", "GST number 123456789 RT0001"]);
    expect(w.get(".bc-sheet-word").text()).toBe("Invoice");
    expect(texts(w, ".bc-sheet-facts dt")).toEqual(["Invoice", "Date", "Due", "Terms"]);
    expect(texts(w, ".bc-sheet-facts dd")).toEqual(["INV-2026-0002", "Dec 7, 2026", "Dec 22, 2026", "Net 15"]);
  });

  it("says who it is to, a line at a time, and what it is for", () => {
    const w = sheet();
    const [to, what] = w.findAll(".bc-sheet-parties > div");
    expect(to!.get("b").text()).toBe("Harbor & Pine Dental");
    expect(to!.get(".bc-sheet-party").element.textContent).toBe(
      "Harbor & Pine Dental\nDana Whitfield\n88 Commercial Street\nSuite 2\nPortland, ME 04101\nUnited States\n" +
        "billing@harborpine.example\nTax ID 47-2918360",
    );
    expect(what!.text()).toBe("ForWebsite care, December");
  });

  it("says both numbers, and that the customer accounts for the VAT, when it is left to them", () => {
    const vat = {
      ...draft.taxes[0]!,
      kind: "reverse" as const,
      region: "FR",
      name: "VAT",
      rate: "0",
      amount: 0,
      registration: "DE123456789",
    };
    const w = sheet({
      invoice: { ...invoice, taxes: [vat] },
      business: { ...choices.business, tax_number: "DE 123 456 789" },
      customer: { ...harbor, tax_id: "FR12345678901" },
    });
    expect(texts(w, ".bc-sheet-from p")[3]).toBe("VAT number DE123456789");
    expect(w.get(".bc-sheet-party").text()).toContain("\nVAT number FR12345678901");
    expect(w.get(".bc-sheet-party").text()).not.toContain("Tax ID");
    expect(texts(w, ".bc-sheet-notes > div")[0]).toBe(
      "Reverse chargeThe customer accounts for the VAT, so none is charged.",
    );
    expect(w.get(".bc-totals").text()).toContain("VAT reverse charge on $558.00$0.00");
  });

  it("is headed Tax invoice when it has a tax and Settings › Taxes asks for that, its number called what it was", () => {
    const taxed = (more: Partial<(typeof draft.taxes)[number]>) =>
      sheet({ taxHeading: true, invoice: { ...invoice, taxes: [{ ...draft.taxes[0]!, ...more }] } });
    const w = taxed({});
    expect(w.get(".bc-sheet-word").text()).toBe("Tax invoice");
    expect(w.get("article").attributes("aria-label")).toBe("Tax invoice INV-2026-0002");
    expect(texts(w, ".bc-sheet-facts dt")[0]).toBe("Invoice");
    // One whose tax the customer accounts for is one all the same; one with no taxable line is not.
    expect(
      taxed({ kind: "reverse", region: "FR", name: "VAT", rate: "0", amount: 0 }).get(".bc-sheet-word").text(),
    ).toBe("Tax invoice");
    expect(taxed({ base: 0, amount: 0 }).get(".bc-sheet-word").text()).toBe("Invoice");
  });

  it("prints each line with its rate and the taxes on the taxable ones, a discount by its percent", () => {
    const w = sheet();
    expect(texts(w, ".bc-lines th")).toEqual(["Description", "Qty", "Rate", "Tax", "Amount"]);
    const rows = w.findAll(".bc-lines tbody tr").map((tr) => tr.findAll("td").map((td) => td.text()));
    expect(rows).toEqual([
      ["Website careUpdates, backups and monitoring", "1", "$500.00", "—", "$500.00"],
      ["Desktop workstation", "1", "$620.00", "5.5%", "$620.00"],
      ["Discount", "", "10%", "—", "−$112.00"],
    ]);
    expect(w.get(".bc-lines tbody .desc").text()).toBe("Updates, backups and monitoring");
  });

  it("adds up to a total and what is due, with a line for each tax on what it is charged on", () => {
    const w = sheet();
    expect(texts(w, ".bc-totals dt")).toEqual(["Subtotal", "Maine sales tax 5.5% on $558.00", "Total", "Balance due"]);
    expect(texts(w, ".bc-totals dd")).toEqual(["$1,008.00", "$30.69", "$1,038.69", "$1,038.69"]);
  });

  it("takes the deposit off the rest of a quote after its taxes, by the deposit invoice's number", () => {
    const rest = { ...invoice, total: 78869, balance: 78869 };
    let w = sheet({ invoice: { ...rest, deposit: { amount: 25000, number: "INV-2026-0042" } } });
    expect(texts(w, ".bc-totals dt")).toEqual([
      "Subtotal",
      "Maine sales tax 5.5% on $558.00",
      "Deposit, INV-2026-0042",
      "Total",
      "Balance due",
    ]);
    expect(texts(w, ".bc-totals dd")).toEqual(["$1,008.00", "$30.69", "−$250.00", "$788.69", "$788.69"]);
    w.unmount();
    // A deposit still being sent has no number yet.
    w = sheet({ invoice: { ...rest, deposit: { amount: 25000, number: "" } } });
    expect(texts(w, ".bc-totals dt")[2]).toBe("Deposit");
  });

  it("prints its note, how to pay, whom to ask, its terms and the note on every invoice, and its foot", () => {
    const w = sheet();
    const messages = w.findAll(".bc-sheet-message");
    expect(messages.map((p) => p.element.textContent)).toEqual([
      "Thank you, Dana.\nSee you in January.",
      "Thank you for your business.",
    ]);
    expect(texts(w, ".bc-sheet-notes > div")).toEqual([
      "PayingChecks to Fjord Works LLC, at the address above.",
      "Questionsbilling@fjordworks.example · (802) 555-0140",
      "TermsPayment is due within 15 days.",
    ]);
    expect(w.get(".bc-sheet-foot").text()).toBe("Fjord Works · Invoice INV-2026-0002 · Page 1 of 1");
  });

  it("prints only what there is to print, and looks as drawn with nothing more than names", () => {
    const w = sheet({
      invoice: {
        ...invoice,
        number: "",
        title: "",
        note: "",
        terms_text: "",
        lines: [
          { ...draft.lines[1]!, taxable: false },
          { ...draft.lines[2]!, discount_percent: 0, amount: -2500 },
        ],
        taxes: [{ ...draft.taxes[0]!, base: 0, amount: 0 }],
      },
      business: {
        ...choices.business,
        legal_name: "Fjord Works",
        address: "",
        tax_number: "",
        email: "",
        phone: "",
      },
      customer: juniper,
      showRates: false,
      footNote: "",
    });
    expect(w.get("article").attributes("aria-label")).toBe("Invoice");
    expect(texts(w, ".bc-sheet-from p")).toEqual(["Fjord Works"]);
    expect(w.get(".bc-sheet-party").element.textContent).toBe("Juniper Ridge Veterinary\noffice@juniper.example");
    expect(w.findAll(".bc-sheet-parties > div")).toHaveLength(1);
    expect(texts(w, ".bc-lines th")).toEqual(["Description", "Qty", "Rate", "Amount"]);
    // A discount of an amount says it in the amount alone.
    expect(
      w
        .findAll(".bc-lines tbody tr")[1]!
        .findAll("td")
        .map((td) => td.text()),
    ).toEqual(["Discount", "", "", "−$25.00"]);
    // A tax on nothing is not printed.
    expect(texts(w, ".bc-totals dt")).toEqual(["Subtotal", "Total", "Balance due"]);
    expect(w.find(".bc-sheet-message").exists()).toBe(false);
    expect(w.findAll(".bc-sheet-notes > div")).toHaveLength(0);
    expect(w.get(".bc-sheet-foot").text()).toBe("Fjord Works · Invoice · Page 1 of 1");
  });

  // Before the business has a name, nothing leaves a gap where it would be: checks go to the address, and the foot
  // starts with the invoice, numbered or not.
  it("sends checks to the address alone and starts its foot with the invoice before the business has a name", () => {
    const unnamed = { ...choices.business, name: "", legal_name: "" };
    const w = sheet({ business: unnamed });
    expect(w.get(".bc-sheet-notes > div").text()).toBe("PayingChecks to the address above.");
    expect(w.get(".bc-sheet-foot").text()).toBe("Invoice INV-2026-0002 · Page 1 of 1");
    const draft = sheet({ business: unnamed, invoice: { ...invoice, number: "" } });
    expect(draft.get(".bc-sheet-foot").text()).toBe("Invoice · Page 1 of 1");
  });

  it("puts no rate beside a taxable line on an invoice that charges no tax, and checks go to the business's name", () => {
    const w = sheet({
      invoice: { ...invoice, taxes: [] },
      business: { ...choices.business, legal_name: "", name: "Fjord Works" },
    });
    expect(w.findAll(".bc-lines tbody tr")[1]!.findAll("td")[3]!.text()).toBe("—");
    expect(w.get(".bc-sheet-notes > div").text()).toBe("PayingChecks to Fjord Works, at the address above.");
  });

  // How to pay says what the PDF says, word for word: where the invoice can be paid online and how, a card and PayPal
  // each naming the fee it costs while it costs one, and then where checks go, while the business has an address for
  // them.
  it.each([
    ["it cannot be paid online", null, choices.business.address, checks],
    [
      "a card costs a fee",
      {
        site,
        methods: ["card"],
        fee_percent: 3,
        fee_fixed: 0,
        paypal_fee_percent: 0,
        paypal_fee_fixed: 0,
        online_only: false,
      },
      choices.business.address,
      `Pay online at ${site}: card (a 3% processing fee is added). ${checks}`,
    ],
    [
      "a card and a bank account, a card's fee a share and an amount",
      {
        site,
        methods: ["card", "bank_account"],
        fee_percent: 2.9,
        fee_fixed: 30,
        paypal_fee_percent: 0,
        paypal_fee_fixed: 0,
        online_only: false,
      },
      choices.business.address,
      `Pay online at ${site}: card (a 2.9% + $0.30 processing fee is added) or bank account (no fee). ${checks}`,
    ],
    [
      "a card's fee is an amount alone",
      {
        site,
        methods: ["card"],
        fee_percent: 0,
        fee_fixed: 50,
        paypal_fee_percent: 0,
        paypal_fee_fixed: 0,
        online_only: false,
      },
      choices.business.address,
      `Pay online at ${site}: card (a $0.50 processing fee is added). ${checks}`,
    ],
    [
      "nothing costs a fee",
      {
        site,
        methods: ["card", "bank_account"],
        fee_percent: 0,
        fee_fixed: 0,
        paypal_fee_percent: 0,
        paypal_fee_fixed: 0,
        online_only: false,
      },
      choices.business.address,
      `Pay online at ${site}: card or bank account. ${checks}`,
    ],
    [
      "PayPal is offered beside a card and a bank account, each with a fee of its own",
      {
        site,
        methods: ["card", "paypal", "bank_account"],
        fee_percent: 3,
        fee_fixed: 0,
        paypal_fee_percent: 3.5,
        paypal_fee_fixed: 0,
        online_only: false,
      },
      choices.business.address,
      `Pay online at ${site}: card (a 3% processing fee is added), PayPal (a 3.5% fee) or bank account (no fee). ${checks}`,
    ],
    [
      "PayPal alone costs a fee, a share and an amount",
      {
        site,
        methods: ["card", "paypal", "bank_account"],
        fee_percent: 0,
        fee_fixed: 0,
        paypal_fee_percent: 3.49,
        paypal_fee_fixed: 49,
        online_only: false,
      },
      choices.business.address,
      `Pay online at ${site}: card, PayPal (a 3.49% + $0.49 fee) or bank account (no fee). ${checks}`,
    ],
    [
      "PayPal costs nothing and a card does",
      {
        site,
        methods: ["card", "paypal"],
        fee_percent: 3,
        fee_fixed: 0,
        paypal_fee_percent: 0,
        paypal_fee_fixed: 0,
        online_only: false,
      },
      choices.business.address,
      `Pay online at ${site}: card (a 3% processing fee is added) or PayPal. ${checks}`,
    ],
    [
      "the business has no address",
      {
        site,
        methods: ["card"],
        fee_percent: 3,
        fee_fixed: 0,
        paypal_fee_percent: 0,
        paypal_fee_fixed: 0,
        online_only: false,
      },
      "",
      `Pay online at ${site}: card (a 3% processing fee is added).`,
    ],
  ])("says how to pay when %s", (_, paying, address, want) => {
    const w = sheet({ invoice: { ...invoice, status: "due" }, business: { ...choices.business, address }, paying });
    expect(w.get(".bc-sheet-notes > div").text()).toBe(`Paying${want}`);
  });

  it("says nothing of a check turned off for it, but while no way online is left", () => {
    const paying = {
      site,
      methods: ["card"],
      fee_percent: 0,
      fee_fixed: 0,
      paypal_fee_percent: 0,
      paypal_fee_fixed: 0,
      online_only: true,
    };
    const note = (p: typeof paying | null) =>
      sheet({ invoice: { ...invoice, status: "due" }, business: choices.business, paying: p })
        .get(".bc-sheet-notes > div")
        .text();
    expect(note(paying)).toBe(`PayingPay online at ${site}: card.`);
    expect(note({ ...paying, methods: [] })).toBe(`Paying${checks}`);
  });

  it("says nothing of paying when there is no way to and no address for checks", () => {
    const w = sheet({
      invoice: { ...invoice, status: "due" },
      business: { ...choices.business, address: "" },
      paying: {
        site,
        methods: [],
        fee_percent: 3,
        fee_fixed: 0,
        paypal_fee_percent: 0,
        paypal_fee_fixed: 0,
        online_only: false,
      },
    });
    expect(texts(w, ".bc-sheet-notes > div b")).toEqual(["Questions", "Terms"]);
  });

  it("stamps an invoice sent with where it stands, due and overdue in their colours and void plainly, and a draft not", () => {
    const stamp = (status: SheetInvoice["status"]) => {
      const w = sheet({ invoice: { ...invoice, status } });
      const found = w.find(".bc-sheet-stamp .bc-stamp");
      return found.exists() ? [found.text(), found.attributes("data-status") ?? ""] : null;
    };
    expect(stamp("draft")).toBeNull();
    expect(stamp("due")).toEqual(["Due", "due"]);
    expect(stamp("overdue")).toEqual(["Overdue", "overdue"]);
    expect(stamp("void")).toEqual(["Void", ""]);
  });

  it("says a void invoice owes nothing, and says so where it would say how to pay", () => {
    const w = sheet({ invoice: { ...invoice, status: "void", balance: 0 } });
    expect(texts(w, ".bc-totals dt")).toEqual(["Subtotal", "Maine sales tax 5.5% on $558.00", "Total", "Balance"]);
    expect(texts(w, ".bc-totals dd")).toEqual(["$1,008.00", "$30.69", "$1,038.69", "$0.00"]);
    expect(texts(w, ".bc-sheet-notes > div")).toEqual([
      "VoidNothing is owed on this invoice.",
      "Questionsbilling@fjordworks.example · (802) 555-0140",
      "TermsPayment is due within 15 days.",
    ]);
  });

  it("puts what payments have paid under the total, then what is left as the balance due, stamped Part paid", () => {
    const w = sheet({ invoice: { ...invoice, status: "due", amount_paid: 50000, balance: 53869 } });
    expect(texts(w, ".bc-totals dt")).toEqual([
      "Subtotal",
      "Maine sales tax 5.5% on $558.00",
      "Total",
      "Paid",
      "Balance due",
    ]);
    expect(texts(w, ".bc-totals dd")).toEqual(["$1,008.00", "$30.69", "$1,038.69", "−$500.00", "$538.69"]);
    // What is paid is a line of its own, not the total's or the balance's.
    expect(w.findAll(".bc-totals dt")[3]!.classes()).toEqual([]);
    expect(w.findAll(".bc-totals dt")[4]!.classes()).toEqual(["due"]);
    // Part paid is in due's colours, and it is still to be paid as the sheet says.
    expect(w.get(".bc-sheet-stamp .bc-stamp").text()).toBe("Part paid");
    expect(w.get(".bc-sheet-stamp .bc-stamp").attributes("data-status")).toBe("due");
    expect(texts(w, ".bc-sheet-notes > div")[0]).toBe("PayingChecks to Fjord Works LLC, at the address above.");
  });

  it("puts what account credit paid on a line of its own, under what payments paid as they came in", () => {
    const w = sheet({
      invoice: { ...invoice, status: "due", amount_paid: 50000, amount_credit: 12000, balance: 53869 },
    });
    expect(texts(w, ".bc-totals dt").slice(2)).toEqual(["Total", "Paid", "Credit applied", "Balance due"]);
    expect(texts(w, ".bc-totals dd").slice(2)).toEqual(["$1,038.69", "−$380.00", "−$120.00", "$538.69"]);
    expect(w.findAll(".bc-totals dt")[4]!.classes()).toEqual([]);

    // Paid by credit alone, it says nothing was paid otherwise.
    const credit = sheet({
      invoice: {
        ...invoice,
        status: "paid",
        amount_paid: 103869,
        amount_credit: 103869,
        balance: 0,
        paid_on: "2026-12-08",
      },
    });
    expect(texts(credit, ".bc-totals dt").slice(2)).toEqual(["Total", "Credit applied", "Balance"]);
    expect(texts(credit, ".bc-totals dd").slice(2)).toEqual(["$1,038.69", "−$1,038.69", "$0.00"]);
  });

  it("puts each late fee standing between the taxes and the total, with the day it was added, and a taxed one's tax", () => {
    const w = sheet({
      invoice: {
        ...invoice,
        status: "overdue",
        total: 108675,
        balance: 108675,
        late_fees: [
          { fee_no: 1, added_on: "2026-11-28", amount: 2500, tax: 0, total: 2500 },
          { fee_no: 3, added_on: "2026-12-28", amount: 2200, tax: 106, total: 2306 },
        ],
      },
    });
    expect(texts(w, ".bc-totals dt")).toEqual([
      "Subtotal",
      "Maine sales tax 5.5% on $558.00",
      "Late fee, added Nov 28",
      "Late fee, added Dec 28",
      "Tax on the late fee",
      "Total",
      "Balance due",
    ]);
    expect(texts(w, ".bc-totals dd")).toEqual([
      "$1,008.00",
      "$30.69",
      "$25.00",
      "$22.00",
      "$1.06",
      "$1,086.75",
      "$1,086.75",
    ]);
    expect(w.findAll(".bc-totals dt")[2]!.classes()).toEqual([]);
  });

  it("stamps one late Overdue however much of it is paid, since that it is late matters most", () => {
    const w = sheet({ invoice: { ...invoice, status: "overdue", amount_paid: 50000, balance: 53869 } });
    expect(w.get(".bc-sheet-stamp .bc-stamp").text()).toBe("Overdue");
    expect(w.get(".bc-sheet-stamp .bc-stamp").attributes("data-status")).toBe("overdue");
    expect(texts(w, ".bc-totals dt").slice(-2)).toEqual(["Paid", "Balance due"]);
  });

  it("says a paid invoice was paid in full, and when, where it would say how to pay, and that nothing is left", () => {
    const paid = { ...invoice, status: "paid" as const, amount_paid: 103869, balance: 0, paid_on: "2026-12-08" };
    const w = sheet({ invoice: paid });
    expect(w.get(".bc-sheet-stamp .bc-stamp").text()).toBe("Paid");
    expect(w.get(".bc-sheet-stamp .bc-stamp").attributes("data-status")).toBe("paid");
    expect(texts(w, ".bc-totals dt")).toEqual([
      "Subtotal",
      "Maine sales tax 5.5% on $558.00",
      "Total",
      "Paid",
      "Balance",
    ]);
    expect(texts(w, ".bc-totals dd")).toEqual(["$1,008.00", "$30.69", "$1,038.69", "−$1,038.69", "$0.00"]);
    expect(texts(w, ".bc-sheet-notes > div")).toEqual([
      "PaidPaid in full on December 8, 2026. Thank you.",
      "Questionsbilling@fjordworks.example · (802) 555-0140",
      "TermsPayment is due within 15 days.",
    ]);
    expect(w.get(".bc-sheet-notes > div b").text()).toBe("Paid");
    // Without the day it was paid, it says so without one.
    expect(texts(sheet({ invoice: { ...paid, paid_on: "" } }), ".bc-sheet-notes > div")[0]).toBe(
      "PaidPaid in full. Thank you.",
    );
  });

  it("prints the fields a customer is shown: the invoice's after its terms, and the customer's under Bill to", () => {
    const kept = (name: string, kind: SentField["kind"], value: SentField["value"], shown = true): SentField => ({
      name,
      kind,
      value,
      on_pdf: shown,
      in_portal: false,
    });
    const w = sheet({
      fields: [
        kept("PO number", "text", "PO-4471"),
        kept("Wanted by", "date", "2027-01-15"),
        kept("Batch", "text", "B-7", false),
        kept("Phases", "several_of", ["Design", "Build"]),
      ],
      customerFields: [kept("PO required", "yes_no", "yes"), kept("Account manager", "one_of", "Priya Nair")],
    });
    expect(texts(w, ".bc-sheet-facts dt")).toEqual([
      "Invoice",
      "Date",
      "Due",
      "Terms",
      "PO number",
      "Wanted by",
      "Phases",
    ]);
    expect(texts(w, ".bc-sheet-facts dd").slice(4)).toEqual(["PO-4471", "Jan 15, 2027", "Design, Build"]);
    expect(w.get(".bc-sheet-party").element.textContent).toMatch(
      /Tax ID 47-2918360\nPO required: Yes\nAccount manager: Priya Nair$/,
    );
    expect(w.text()).not.toContain("B-7");
  });

  it("prints who an invoice sent was to as it was sent to them", () => {
    const w = sheet({ invoice: { ...invoice, status: "due" }, customer: billed });
    expect(w.get(".bc-sheet-party").element.textContent).toBe(
      "Harbor & Pine Dental\nDana Whitfield\n88 Commercial Street\nPortland, ME 04101\nUnited States\n" +
        "dana@harborpine.example\nTax ID 47-2918360",
    );
  });
});

// A sheet heads with the logo the invoice was sent with, as the drawing's: BillCycle's until the business has its own,
// and then its own, named for the business, with Powered by BillCycle at the foot.
describe("the logo an invoice heads with", () => {
  it("is BillCycle's while it was sent with none, with nothing more at the foot", () => {
    const w = sheet();
    expect(w.find(".bc-sheet-from .bc-logo").exists()).toBe(true);
    expect(w.find(".bc-sheet-logo").exists()).toBe(false);
    expect(w.find(".bc-sheet-foot .bc-logo").exists()).toBe(false);
  });

  it("is the business's own, named for it, with Powered by BillCycle at the foot", () => {
    const w = sheet({ business: { ...choices.business, logo: "/brand/logo-6c1f0e.png" } });
    expect(w.find(".bc-sheet-from .bc-logo").exists()).toBe(false);
    expect(w.get(".bc-sheet-from .bc-sheet-logo img").attributes()).toMatchObject({
      src: "/brand/logo-6c1f0e.png",
      alt: "Fjord Works",
    });
    expect(w.get(".bc-sheet-foot > span").text()).toBe("Fjord Works · Invoice INV-2026-0002 · Page 1 of 1");
    expect(w.get(".bc-sheet-foot > a > .bc-logo").attributes("title")).toBe("Powered by BillCycle");
  });
});
