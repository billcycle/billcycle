// SPDX-License-Identifier: Apache-2.0
import { mount, RouterLinkStub } from "@vue/test-utils";
import { afterEach, beforeEach, describe, expect, it, vi } from "vitest";

import { sam } from "@/__tests__/staff";
import type { Result, Warning } from "@/features/data/api";
import DryRunResult from "@/features/data/components/DryRunResult.vue";
import { useAdminSessionStore } from "@/stores/adminSession";
import { firstStart, useBusinessStore } from "@/stores/business";

import { ready } from "./imports";

function show(result: Result, holds = "") {
  useAdminSessionStore().me = sam;
  return mount(DryRunResult, { props: { result, holds }, global: { stubs: { RouterLink: RouterLinkStub } } });
}

const warned = (w: Partial<Warning>): Warning => ({ code: "", count: 1, values: {}, examples: [], more: 0, ...w });
const lines = (warnings: Warning[]): string[] =>
  show({ ...ready, warnings })
    .findAll("[data-test=worth] li")
    .map((li) => li.text().replace(/\s+/g, " "));

describe("a dry run's result", () => {
  // Days are said as this year's, which leaves the year out, so the clock is held at a day in the year they are of.
  beforeEach(() => {
    vi.setSystemTime(new Date(2026, 11, 8, 12, 0));
  });
  afterEach(() => {
    vi.useRealTimers();
  });

  it("says it is ready, with the totals, what would come across and what is worth knowing", () => {
    const w = show(ready);
    expect(w.get(".alert-success").text()).toBe(
      "Ready, and nothing written yet. The totals match the file's: $5,791.65 outstanding in 4 open invoices.",
    );
    expect(w.findAll(".row .border").map((c) => c.text())).toEqual([
      "Customers8",
      "Invoices18",
      "Payments12",
      "Products6",
      "Taxes3",
    ]);
    expect(w.get("h3").text()).toBe("Worth knowing before you import");
    expect(w.findAll("[data-test=worth] li").map((li) => li.text().replace(/\s+/g, " "))).toEqual([
      "Reminder opt-outs, per customer, per person and per invoice, come across as they are.",
      "8 customers' languages come across.",
      "Invoices keep the tax they were issued with. New ones are taxed by where the customer is, as Taxes sets.",
      "The next invoice number goes on from INV-2026-0015: INV-2026-0016.",
    ]);
    expect(w.findComponent(RouterLinkStub).props("to")).toEqual({ name: "admin-settings-taxes" });
  });

  it("shows six cards at most, the first in the page's order, as drawn", () => {
    const w = show({
      ...ready,
      brought: [
        { kind: "refunds", count: 2 },
        { kind: "credit_notes", count: 3 },
        { kind: "subscriptions", count: 9 },
        { kind: "quotes", count: 5 },
        ...ready.brought,
      ],
    });
    expect(w.findAll(".row .border").map((c) => c.text())).toEqual([
      "Customers8",
      "Invoices18",
      "Payments12",
      "Quotes5",
      "Subscriptions9",
      "Products6",
    ]);
  });

  it("says the totals in more currencies, and when nothing is outstanding", () => {
    const more = show({
      ...ready,
      open: [
        { currency: "USD", outstanding: 579_165, count: 4 },
        { currency: "EUR", outstanding: 120_000, count: 2 },
        { currency: "GBP", outstanding: 5_000, count: 1 },
      ],
    });
    expect(more.get(".alert-success").text()).toBe(
      "Ready, and nothing written yet. The totals match the file's: $5,791.65 outstanding in 4 open invoices, €1,200.00 in 2, and £50.00 in 1.",
    );
    const one = show({ ...ready, open: [{ currency: "USD", outstanding: 10_000, count: 1 }] });
    expect(one.get(".alert-success").text()).toContain("$100.00 outstanding in 1 open invoice.");
    const none = show({ ...ready, open: [], warnings: [] });
    expect(none.get(".alert-success").text()).toBe(
      "Ready, and nothing written yet. The totals match the file's, and nothing is outstanding.",
    );
    expect(none.find("h3").exists()).toBe(false);
  });

  // Each thing worth knowing, by its code, in the import command's words.
  const cases: { name: string; warning: Partial<Warning>; want: string[] }[] = [
    {
      name: "one customer's language",
      warning: { code: "languages", count: 1 },
      want: ["1 customer's language comes across."],
    },
    {
      name: "a customer in a language BillCycle does not write in",
      warning: { code: "other_language", count: 1 },
      want: ["1 customer's language is not one BillCycle writes in: new customers are written to in English."],
    },
    {
      name: "customers in one",
      warning: { code: "other_language", count: 3 },
      want: ["3 customers' language is not one BillCycle writes in: new customers are written to in English."],
    },
    {
      name: "people named twice",
      warning: {
        code: "person_names",
        count: 2,
        examples: [{ email: "dana@harborpine.example", name: "Dana Hale", other: "D. Hale" }],
        more: 1,
      },
      want: [
        "dana@harborpine.example is Dana Hale under one customer and D. Hale under another, and comes across as Dana Hale.",
        "1 more person is named otherwise under another customer, and keeps the name they have first.",
      ],
    },
    {
      name: "tax exempt customers",
      warning: { code: "tax_exempt", count: 2 },
      want: ["2 customers are tax exempt: their certificate's number and expiry come across, and their copy does not."],
    },
    {
      name: "invoices paid by payments left out",
      warning: { code: "unlinked", count: 2, values: { link: "invoice_payments" } },
      want: ["2 invoices were paid by payments, which are left out: they keep what was paid of them."],
    },
    {
      name: "an invoice paid by credit notes left out",
      warning: { code: "unlinked", count: 1, values: { link: "invoice_credit_notes" } },
      want: ["1 invoice was paid by credit notes, which are left out: it keeps what was paid of it."],
    },
    {
      name: "payments refunded, with the refunds left out",
      warning: { code: "unlinked", count: 2, values: { link: "payment_refunds" } },
      want: [
        "2 payments were refunded, and refunds are left out: they are left out too, as what is left of a payment is known from its refunds.",
      ],
    },
    {
      name: "a payment that gave back credit notes left out",
      warning: { code: "unlinked", count: 1, values: { link: "payment_credit_notes" } },
      want: [
        "1 payment gave back credit notes' credit, and credit notes are left out: it is left out too, with its refunds.",
      ],
    },
    {
      name: "an invoice naming a product left out",
      warning: { code: "unlinked", count: 1, values: { link: "invoice_products" } },
      want: ["1 invoice names a product, which are left out: it comes across without it."],
    },
    {
      name: "quotes naming a product left out",
      warning: { code: "unlinked", count: 4, values: { link: "quote_products" } },
      want: ["4 quotes name a product, which are left out: they come across without it."],
    },
    {
      name: "records naming another left out",
      warning: { code: "unlinked", count: 3, values: { link: "elsewhere" } },
      want: ["3 records name a record left out, and come across without it."],
    },
    {
      name: "a subscription naming a product left out",
      warning: { code: "unlinked", count: 1, values: { link: "subscription_products" } },
      want: ["1 subscription names a product, which are left out: it comes across without it."],
    },
    {
      name: "subscriptions naming quotes left out",
      warning: { code: "unlinked", count: 2, values: { link: "subscription_quotes" } },
      want: [
        "2 subscriptions name the quotes that started or grew them, which are left out: they come across without them.",
      ],
    },
    {
      name: "invoices naming subscriptions left out",
      warning: { code: "unlinked", count: 13, values: { link: "invoice_subscriptions" } },
      want: [
        "13 invoices were made by subscriptions' runs, and subscriptions are left out: they come across as made by hand.",
      ],
    },
    {
      name: "an invoice naming a subscription left out",
      warning: { code: "unlinked", count: 1, values: { link: "invoice_subscriptions" } },
      want: [
        "1 invoice was made by a subscription's run, and subscriptions are left out: it comes across as made by hand.",
      ],
    },
    {
      name: "invoices naming quotes left out",
      warning: { code: "unlinked", count: 2, values: { link: "invoice_quotes" } },
      want: ["2 invoices were made by quotes' approvals, and quotes are left out: they come across without them."],
    },
    {
      name: "an invoice naming a quote left out",
      warning: { code: "unlinked", count: 1, values: { link: "invoice_quotes" } },
      want: ["1 invoice was made by a quote's approval, and quotes are left out: it comes across without the quote."],
    },
    {
      name: "projects naming a product left out",
      warning: { code: "unlinked", count: 2, values: { link: "project_products" } },
      want: ["2 projects name a product, which are left out: they come across without it."],
    },
    {
      name: "a project started from a quote left out",
      warning: { code: "unlinked", count: 1, values: { link: "project_quotes" } },
      want: ["1 project was started from a quote, and quotes are left out: it comes across without the quote."],
    },
    {
      name: "projects started from quotes left out",
      warning: { code: "unlinked", count: 3, values: { link: "project_quotes" } },
      want: ["3 projects were started from quotes, and quotes are left out: they come across without them."],
    },
    {
      name: "an invoice billing a project left out",
      warning: { code: "unlinked", count: 1, values: { link: "invoice_projects" } },
      want: ["1 invoice names a project, which is left out: it comes across without it."],
    },
    {
      name: "invoices billing projects left out",
      warning: { code: "unlinked", count: 12, values: { link: "invoice_projects" } },
      want: ["12 invoices name a project, which is left out: they come across without it."],
    },
    {
      name: "records holding values in custom fields left out",
      warning: { code: "unlinked", count: 14, values: { link: "custom_values" } },
      want: ["14 records hold values in custom fields, which are left out: they come across without them."],
    },
    {
      name: "a record holding values in custom fields left out",
      warning: { code: "unlinked", count: 1, values: { link: "custom_values" } },
      want: ["1 record holds values in custom fields, which are left out: it comes across without them."],
    },
    {
      name: "autopay off",
      warning: { code: "autopay_off", count: 8 },
      want: ["Customers come across with autopay off: no card or account is saved yet."],
    },
    {
      name: "autopay and charging off",
      warning: { code: "autopay_off", count: 8, values: { subscriptions: "9" } },
      want: [
        "Subscriptions come across with charging off, and customers with autopay off: no card or account is saved yet.",
      ],
    },
    {
      name: "subscriptions, one of whose runs moved",
      warning: {
        code: "subscriptions",
        count: 9,
        values: { monthly: "8", yearly: "1", moved: "1" },
        examples: [{ customer: "Bluebird Bakery", from: "2026-12-01", to: "2027-01-01" }],
      },
      want: [
        "9 subscriptions: 8 run monthly and 1 yearly. 1 run had passed and runs later instead: Bluebird Bakery's runs Jan 1, 2027 instead of Dec 1.",
      ],
    },
    {
      name: "subscriptions on every schedule, many of whose runs moved",
      warning: {
        code: "subscriptions",
        count: 20,
        values: { monthly: "13", quarterly: "1", yearly: "2", weekly: "1", other: "3", moved: "12" },
        examples: [
          { customer: "Bluebird Bakery", from: "2026-12-01", to: "2027-01-01" },
          { customer: "Kestrel Law", from: "2026-11-01", to: "2027-01-01" },
        ],
        more: 10,
      },
      want: [
        "20 subscriptions: 13 run monthly, 1 quarterly, 2 yearly, 1 weekly, and 3 on schedules of their own. 12 runs had passed and run later instead: Bluebird Bakery's runs Jan 1, 2027 instead of Dec 1, Kestrel Law's runs Jan 1, 2027 instead of Nov 1, and 10 more.",
      ],
    },
    {
      name: "subscriptions none of whose runs moved",
      warning: { code: "subscriptions", count: 3, values: { weekly: "1", other: "1", quarterly: "1", moved: "0" } },
      want: [
        "3 subscriptions: 1 runs quarterly, 1 weekly, and 1 on a schedule of its own. Each runs from its next date.",
      ],
    },
    {
      name: "a subscription",
      warning: { code: "subscriptions", count: 1, values: { other: "1" } },
      want: ["1 subscription, which runs on a schedule of its own. It runs from its next date."],
    },
    {
      name: "subscriptions ended",
      warning: {
        code: "subscriptions_ended",
        count: 12,
        examples: [{ customer: "Bluebird Bakery", name: "Website & online ordering", last: "2026-12-05" }],
        more: 11,
      },
      want: [
        "Bluebird Bakery's “Website & online ordering” has no run left before its end on Dec 5, and comes across ended.",
        "11 more subscriptions have no run left before their end, and come across ended.",
      ],
    },
    {
      name: "a subscription ended, and one more",
      warning: {
        code: "subscriptions_ended",
        count: 2,
        examples: [{ customer: "Kestrel Law", name: "Managed IT", last: "2026-11-30" }],
        more: 1,
      },
      want: [
        "Kestrel Law's “Managed IT” has no run left before its end on Nov 30, and comes across ended.",
        "1 more subscription has no run left before its end, and comes across ended.",
      ],
    },
    {
      name: "one tax rate",
      warning: { code: "taxes_kept", values: { by: "one_rate" } },
      want: ["Invoices keep the tax they were issued with. New ones are taxed at the one rate Taxes sets."],
    },
    {
      name: "quotes whose reminder is taken as sent",
      warning: { code: "quote_reminders", count: 2 },
      want: ["2 pending quotes run out within a week: their reminder is taken as sent."],
    },
    {
      name: "a quote whose reminder is taken as sent",
      warning: { code: "quote_reminders", count: 1 },
      want: ["1 pending quote runs out within a week: its reminder is taken as sent."],
    },
    {
      name: "milestones that fell due",
      warning: { code: "milestones_passed", count: 3 },
      want: ["3 milestones fell due by today and are not drafted: invoice them from their projects."],
    },
    {
      name: "a milestone that fell due",
      warning: { code: "milestones_passed", count: 1 },
      want: ["1 milestone fell due by today and is not drafted: invoice it from its project."],
    },
    {
      name: "the people who had a login, invited as the import ends",
      warning: { code: "invitations", count: 5 },
      want: ["5 people who had a login are invited to the portal as the import ends, and then it cannot be undone."],
    },
    {
      name: "the person who had a login, invited as the import ends",
      warning: { code: "invitations", count: 1 },
      want: ["1 person who had a login is invited to the portal as the import ends, and then it cannot be undone."],
    },
    {
      name: "the invoices and the quotes that keep their earlier links",
      warning: { code: "earlier_links", count: 50, values: { invoices: "41", quotes: "9" } },
      want: ["41 invoices and 9 quotes keep their earlier links."],
    },
    {
      name: "the one invoice that keeps its earlier links",
      warning: { code: "earlier_links", count: 1, values: { invoices: "1", quotes: "0" } },
      want: ["1 invoice keeps its earlier links."],
    },
    {
      name: "the quotes that keep their earlier links",
      warning: { code: "earlier_links", count: 1_204, values: { invoices: "0", quotes: "1204" } },
      want: ["1,204 quotes keep their earlier links."],
    },
    {
      name: "an approved quote no invoice names",
      warning: { code: "quotes_uninvoiced", count: 1, examples: [{ number: "QUO-2026-0005" }] },
      want: [
        "QUO-2026-0005 was approved, and no invoice names it as the one its approval made: its page offers to invoice what it bills once.",
      ],
    },
    {
      name: "approved quotes no invoice names",
      warning: {
        code: "quotes_uninvoiced",
        count: 13,
        examples: [{ number: "QUO-2026-0005" }, { number: "QUO-2026-0009" }],
        more: 11,
      },
      want: [
        "QUO-2026-0005, QUO-2026-0009, and 11 more were approved, and no invoice names them as the one their approval made: their pages offer to invoice what each bills once.",
      ],
    },
    {
      name: "the business",
      warning: { code: "business", values: { business: "Harbor & Pine Studio", address: "Portland, OR" } },
      want: [
        "Sent invoices and quotes show the business as Settings › General has it now: Harbor & Pine Studio, Portland, OR.",
      ],
    },
    {
      name: "the business without an address",
      warning: { code: "business", values: { business: "Harbor & Pine Studio" } },
      want: ["Sent invoices and quotes show the business as Settings › General has it now: Harbor & Pine Studio."],
    },
    {
      name: "no business",
      warning: { code: "business", values: {} },
      want: ["Sent invoices and quotes show the business as Settings › General has it now, which names none yet."],
    },
    {
      name: "void invoices",
      warning: {
        code: "void",
        count: 13,
        examples: [{ number: "INV-2026-0015", reason: "Billed twice" }, { number: "INV-2026-0016" }],
        more: 11,
      },
      want: [
        "INV-2026-0015 comes across void: “Billed twice”.",
        "INV-2026-0016 comes across void.",
        "11 more invoices come across void.",
      ],
    },
    {
      name: "lines kept as written",
      warning: {
        code: "item_amounts",
        count: 2,
        examples: [
          { line: "3", number: "INV-2026-0012", amount: "9000", quantity: "3", unit_price: "2500", currency: "USD" },
        ],
        more: 1,
      },
      want: [
        "Line 3 of INV-2026-0012 comes to $90.00, not 3 × $25.00: kept as written.",
        "1 more line comes to other than its quantity times its price, and is kept as written.",
      ],
    },
    {
      name: "a payment numbered",
      warning: { code: "payments_numbered", count: 1, values: { first: "PAY-2026-0001", last: "PAY-2026-0001" } },
      want: ["1 payment had no number, and is numbered PAY-2026-0001."],
    },
    {
      name: "payments numbered",
      warning: { code: "payments_numbered", count: 10, values: { first: "PAY-2026-0001", last: "PAY-2026-0010" } },
      want: ["10 payments had no number, and are numbered PAY-2026-0001 to PAY-2026-0010, in the order they came in."],
    },
    {
      name: "payments through a provider",
      warning: { code: "provider_payments", count: 4, values: { card: "3", paypal: "1" } },
      want: [
        "4 payments were made by card or PayPal. BillCycle has no record of them at the provider, so a refund of one is made by hand.",
      ],
    },
    {
      name: "a payment through a provider",
      warning: { code: "provider_payments", count: 1, values: { bank_account: "1" } },
      want: [
        "1 payment was made by bank account. BillCycle has no record of it at the provider, so a refund of it is made by hand.",
      ],
    },
    {
      name: "numbers that do not fit",
      warning: {
        code: "next_number",
        values: {
          kind: "invoice",
          last: "INV-2026-0435",
          next: "INV-2026-0436",
          misfits: "12",
          first_misfit: "2024-001",
          last_misfit: "2025-117",
        },
      },
      want: [
        "The next invoice number goes on from INV-2026-0435: INV-2026-0436. 12 numbers do not fit the form set under Invoices & quotes, from 2024-001 to 2025-117. They are kept as they are, and the count goes on from those that fit.",
      ],
    },
    {
      name: "a number that does not fit",
      warning: {
        code: "next_number",
        values: {
          kind: "payment",
          last: "PAY-2026-0010",
          next: "PAY-2026-0011",
          misfits: "1",
          first_misfit: "P-7",
          last_misfit: "P-7",
        },
      },
      want: [
        "The next payment number goes on from PAY-2026-0010: PAY-2026-0011. 1 number does not fit the form set under Invoices & quotes: P-7. It is kept as it is, and the count goes on from those that fit.",
      ],
    },
    {
      name: "where the credit notes' count goes on from",
      warning: { code: "next_number", values: { kind: "credit_note", last: "CN-2026-0003", next: "CN-2026-0004" } },
      want: ["The next credit note number goes on from CN-2026-0003: CN-2026-0004."],
    },
    {
      name: "where the quotes' count goes on from",
      warning: { code: "next_number", values: { kind: "quote", last: "QUO-2026-0008", next: "QUO-2026-0009" } },
      want: ["The next quote number goes on from QUO-2026-0008: QUO-2026-0009."],
    },
    {
      name: "no number that fits",
      warning: { code: "no_number_fits", values: { kind: "invoice", next: "INV-2026-0001" } },
      want: ["No invoice number fits the form set under Invoices & quotes, so the next is INV-2026-0001, as set."],
    },
    {
      name: "one person not on Team",
      warning: { code: "users", count: 1, examples: [{ username: "jsmith" }] },
      want: ["jsmith is not on Team: what they did comes across as yours, Sam Ortiz."],
    },
    {
      name: "people not on Team",
      warning: { code: "users", count: 13, examples: [{ username: "jsmith" }, { username: "kpark" }], more: 11 },
      want: ["jsmith, kpark, and 11 more are not on Team: what they did comes across as yours, Sam Ortiz."],
    },
    { name: "something said by its code", warning: { code: "later", count: 2 }, want: ["later (2)."] },
    {
      name: "a CSV file's dates read month first",
      warning: { code: "dates", count: 4, values: { example: "12/07/2026", day: "2026-12-07", first: "month" } },
      want: [
        "Dates written in numbers alone are read month first, as Settings › General writes them: 12/07/2026 is read as Dec 7.",
      ],
    },
    {
      name: "a CSV file's dates read day first",
      warning: { code: "dates", count: 1, values: { example: "12/07/2026", day: "2026-07-12", first: "day" } },
      want: [
        "Dates written in numbers alone are read day first, as Settings › General writes them: 12/07/2026 is read as Jul 12.",
      ],
    },
    {
      name: "an invoice paid in a CSV file",
      warning: { code: "awaiting_payments", count: 1, examples: [{ number: "INV-2026-0018" }] },
      want: [
        "INV-2026-0018 is paid, or partly paid, in the file, and comes across due, owing its total, with its reminders off: import its payments next, from a CSV file of payments.",
      ],
    },
    {
      name: "invoices paid in a CSV file",
      warning: {
        code: "awaiting_payments",
        count: 12,
        examples: [{ number: "INV-2026-0018" }, { number: "INV-2026-0020" }],
        more: 10,
      },
      want: [
        "INV-2026-0018, INV-2026-0020, and 10 more are paid, or partly paid, in the file, and come across due, owing their totals, with their reminders off: import their payments next, from a CSV file of payments.",
      ],
    },
    {
      name: "a draft a CSV file numbers",
      warning: { code: "draft_numbers", count: 1, examples: [{ number: "D-104" }] },
      want: ["D-104 is a draft, and comes across without its number, as a draft has none until it is sent."],
    },
    {
      name: "drafts a CSV file numbers",
      warning: { code: "draft_numbers", count: 2, examples: [{ number: "D-104" }, { number: "D-105" }] },
      want: [
        "D-104 and D-105 are drafts, and come across without their numbers, as a draft has none until it is sent.",
      ],
    },
    {
      name: "a line that says nothing of what it is for",
      warning: { code: "lines_named", count: 1 },
      want: ["1 line says nothing of what it is for, and is named for its invoice's title, or its number."],
    },
    {
      name: "lines that say nothing of what they are for",
      warning: { code: "lines_named", count: 3 },
      want: ["3 lines say nothing of what they are for, and are named for their invoices' titles, or their numbers."],
    },
    {
      name: "payments that leave money over",
      warning: {
        code: "credit_left",
        count: 12,
        examples: [
          { line: "5", customer: "Summit Peak HOA", amount: "24000", currency: "USD" },
          { line: "9", customer: "Kestrel Law", amount: "1050", currency: "USD" },
        ],
        more: 10,
      },
      want: [
        "Line 5 leaves $240.00 over, which becomes Summit Peak HOA's account credit.",
        "Line 9 leaves $10.50 over, which becomes Kestrel Law's account credit.",
        "10 more payments leave money over, which becomes their customers' account credit.",
      ],
    },
    {
      name: "payments made some other way",
      warning: { code: "other_methods", count: 2, examples: [{ line: "3", method: "Barter" }], more: 1 },
      want: [
        "Line 3 was paid by “Barter”, which BillCycle records as Other.",
        "1 more payment was paid some other way, and is recorded as Other.",
      ],
    },
    {
      name: "a subscription that keeps its price",
      warning: { code: "prices_kept", count: 1 },
      want: [
        "1 subscription bills a product whose price the file changes: it goes on at the price it had, and nobody is emailed.",
      ],
    },
    {
      name: "subscriptions that keep their prices",
      warning: { code: "prices_kept", count: 4 },
      want: [
        "4 subscriptions bill products whose prices the file changes: they go on at the prices they had, and nobody is emailed.",
      ],
    },
  ];
  for (const c of cases) {
    it(`says what is worth knowing: ${c.name}`, () => {
      expect(lines([warned(c.warning)])).toEqual(c.want);
    });
  }

  it("names the language new customers are written in as the one the others are written to in", () => {
    useBusinessStore().facts = {
      name: "Harbor & Pine",
      email: "billing@harborpine.example",
      phone: "",
      version: "1.0.0",
      site: "billing.harborpine.example",
      time_zone: "",
      brand: null,
      portal: firstStart,
      notice: "",
      can_pay: false,
      language: "de",
    };
    expect(lines([warned({ code: "other_language", count: 3 })])).toEqual([
      "3 customers' language is not one BillCycle writes in: new customers are written to in Deutsch.",
    ]);
  });

  it("says a CSV file is ready without totals, and counts what it adds and what it does to what is there", () => {
    const customers = show(
      {
        ...ready,
        open: [],
        warnings: [],
        brought: [{ kind: "customers", count: 32 }],
        updated: 6,
        unchanged: 2,
      },
      "customers",
    );
    expect(customers.get(".alert-success").text()).toBe("Ready, and nothing written yet.");
    expect(customers.findAll(".row .border").map((c) => c.text())).toEqual([
      "New customers32",
      "Updated6",
      "Unchanged2",
    ]);
    // A file that adds none says so; rows skipped are counted too.
    const products = show({ ...ready, open: [], brought: [], skipped: 12 }, "products");
    expect(products.findAll(".row .border").map((c) => c.text())).toEqual(["New products0", "Skipped12"]);
    // Another kind the file brings follows it.
    const invoices = show(
      {
        ...ready,
        brought: [
          { kind: "tax_rates", count: 1 },
          { kind: "invoices", count: 5 },
        ],
      },
      "invoices",
    );
    expect(invoices.findAll(".row .border").map((c) => c.text())).toEqual(["New invoices5", "Taxes1"]);
  });

  it("lists the problems that stop the import, each where it is", () => {
    const w = show({
      ...ready,
      problems: [
        {
          file: "invoices.jsonl",
          line: 12,
          id: "inv-0012",
          text: "its lines and taxes come to 99.99, not its total of 100.00.",
        },
        { file: "manifest.json", line: 0, id: "", text: "the format is 2, which this BillCycle cannot read." },
        { file: "", line: 0, id: "", text: "the file is not a ZIP." },
      ],
      more_problems: 4,
    });
    expect(w.get(".alert-danger").text()).toBe("7 problems stop the import, and nothing was written.");
    expect(w.findAll("[data-test=problems] li").map((li) => li.text())).toEqual([
      "invoices.jsonl, line 12, inv-0012: its lines and taxes come to 99.99, not its total of 100.00.",
      "manifest.json: the format is 2, which this BillCycle cannot read.",
      "The file is not a ZIP.",
      "and 4 more",
    ]);
    expect(w.find(".alert-success").exists()).toBe(false);

    const one = show({ ...ready, problems: [{ file: "", line: 0, id: "", text: "the file is empty." }] });
    expect(one.get(".alert-danger").text()).toBe("1 problem stops the import, and nothing was written.");
  });
});
