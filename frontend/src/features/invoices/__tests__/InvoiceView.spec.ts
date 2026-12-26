// SPDX-License-Identifier: Apache-2.0
import { DOMWrapper, flushPromises, mount, type VueWrapper } from "@vue/test-utils";
import { afterEach, beforeEach, describe, expect, it, vi } from "vitest";
import { createMemoryHistory, createRouter, type Router } from "vue-router";

import { answer, asked, held, sent, type Answers } from "@/__tests__/answer";
import { notices } from "@/__tests__/notices";
import { json, sam } from "@/__tests__/staff";
import { app } from "@/content/app";
import type { Email, HistoryEntry, Sent } from "@/features/invoices/api";
import InvoiceView from "@/features/invoices/InvoiceView.vue";
import type { Charged, Credit, Payment } from "@/features/payments/api";
import {
  bankKept,
  chargedVisa,
  declinedTry,
  kept,
  palKept,
  retryingAutopay,
  visaKept,
} from "@/features/payments/__tests__/payments";
import { useAdminSessionStore, type Staff } from "@/stores/adminSession";
import { useTitleStore } from "@/stores/title";
import { useToastsStore } from "@/stores/toasts";
import { leaveFor } from "@/utils/leave";

import { harborRef, paidBy, sentInvoice } from "./invoices";

// Opening the portal is a new page, which a test cannot make: it is watched instead.
vi.mock("@/utils/leave", () => ({ leaveFor: vi.fn() }));

const fetchMock = vi.fn<typeof fetch>();
// The days are said as this year's, which leaves the year out, on the day the invoice's today is.
beforeEach(() => {
  vi.stubGlobal("fetch", fetchMock);
  vi.setSystemTime(new Date(2026, 11, 8, 12, 0));
  localStorage.clear();
});
let wrapper: VueWrapper | null = null;
// jsdom's own clipboard, which is none, put back after a test that gives the page one.
const clipboard = Object.getOwnPropertyDescriptor(navigator, "clipboard");
afterEach(() => {
  wrapper?.unmount();
  wrapper = null;
  fetchMock.mockReset();
  vi.unstubAllGlobals();
  vi.useRealTimers();
  vi.mocked(leaveFor).mockClear();
  if (clipboard) {
    Object.defineProperty(navigator, "clipboard", clipboard);
  } else {
    delete (navigator as { clipboard?: unknown }).clipboard;
  }
});

// The roles, by what they may do with an invoice sent.
const biller: Staff = {
  ...sam,
  role: "billing",
  permissions: ["customers.read", "documents.write", "invoices.send", "invoices.void"],
};
const viewer: Staff = { ...sam, role: "viewer", permissions: ["customers.read"] };
// A member of Billing who records payments too.
const recorder: Staff = { ...biller, permissions: [...biller.permissions, "payments.record"] };

const INVOICE = "/admin/invoices/INV-2026-0004";
// The customer's account credit, read with an open invoice; unanswered, there is none to show.
const CREDIT = "GET /admin/payments/credit/harbor-pine-dental";
const due = sentInvoice();
const email: Email = {
  to: ["billing@harborpine.example", "dana@harborpine.example"],
  subject: "New invoice: Website care, December",
  message: "Hi Dana,\n\nHere is invoice INV-2026-0004, for Website care, December.",
  number: "INV-2026-0004",
  attach_pdf: true,
  paying: [],
  credit: 0,
};
const voided: Sent = sentInvoice({
  status: "void",
  balance: 0,
  voided_at: new Date(2026, 11, 8, 12, 0).toISOString(),
  voided_by: "Sam Ortiz",
  void_reason: "Billed to the wrong customer.",
  history: [
    {
      occurred_at: new Date(2026, 11, 8, 12, 0).toISOString(),
      actor_kind: "staff",
      actor_name: "Sam Ortiz",
      action: "invoices.voided",
      details: { reason: "Billed to the wrong customer." },
    },
    ...due.history,
  ],
});

// recordedEntry is Check 3134 in History, recorded by Sam Ortiz at noon today, with what it paid of each invoice it
// went to, by number, and in the payment's currency unless more says otherwise.
const recordedEntry = (
  invoices: { number: string; amount: number }[],
  more: Record<string, unknown> = {},
): HistoryEntry => ({
  occurred_at: new Date(2026, 11, 8, 12, 0).toISOString(),
  actor_kind: "staff",
  actor_name: "Sam Ortiz",
  action: "payments.recorded",
  details: {
    number: "PAY-2026-0001",
    currency: "USD",
    amount: invoices.reduce((sum, i) => sum + i.amount, 0),
    method: "check",
    reference: "3134",
    invoices,
    ...more,
  },
});
// partPaid is the invoice once Check 3134 has paid $500.00 of it, owing the rest.
const partPaid: Sent = sentInvoice({
  amount_paid: 50000,
  balance: 53869,
  payments: [paidBy({ amount: 50000 })],
  history: [recordedEntry([{ number: "INV-2026-0004", amount: 50000 }]), ...due.history],
});
// paidInFull is the invoice once Check 3134 has paid all of it, today.
const paidInFull: Sent = sentInvoice({
  status: "paid",
  amount_paid: 103869,
  balance: 0,
  paid_on: "2026-12-08",
  payments: [paidBy()],
  history: [recordedEntry([{ number: "INV-2026-0004", amount: 103869 }]), ...due.history],
});
// payment is the $500.00 that the window records towards the invoice, as the server answers it.
const payment: Payment = {
  number: "PAY-2026-0001",
  receipt: "RCT-2026-0001",
  status: "succeeded",
  customer: harborRef,
  received_on: "2026-12-08",
  method: "check",
  reference: "3134",
  recorded_by: "Sam Ortiz",
  provider: "",
  card: "",
  bank: "",
  last4: "",
  currency: "USD",
  amount: 50000,
  fee: 0,
  clears_on: "",
  failure: "",
  autopay: false,
  provider_payment: "",
  provider_charge: "",
  payer_email: "",
  provider_fee: null,
  provider_fee_currency: "",
  dispute_fee: null,
  dispute_fee_currency: "",
  fee_percent: 0,
  fee_fixed: 0,
  created_at: new Date(2026, 11, 8, 12, 0).toISOString(),
  paid: [
    {
      number: "INV-2026-0004",
      title: "Website care, December",
      amount: 50000,
      from_credit: false,
      applied_on: "",
      applied_by: "",
      run_sent: null,
    },
  ],
  credit: 0,
  give_back: 0,
  left_over: "",
  refunds: [],
  refundable: 50000,
  refundable_fee: 0,
  trail: [],
  receipt_emails: [],
  events: [],
  dashboard_url: "",
  cleared_on: "",
  contact: "",
  bank_emails: [],
  autopay_since: null,
  saved: null,
  fields: [],
};

const Blank = { template: "<p>page</p>" };
async function open(at = "/invoices/INV-2026-0004", more: Answers = {}, me: Staff = biller): Promise<Router> {
  useAdminSessionStore().me = me;
  answer(fetchMock, { [`GET ${INVOICE}`]: due, "GET /admin/invoices/overdue": { count: 0 }, ...more });
  const router = createRouter({
    history: createMemoryHistory(),
    routes: [
      { path: "/invoices/:number", name: "admin-invoice", component: InvoiceView },
      { path: "/customers/:slug", name: "admin-customer", component: Blank },
      { path: "/payments/:number", name: "admin-payment", component: Blank },
      { path: "/credit-notes/:number", name: "admin-credit-note", component: Blank },
      { path: "/settings/autopay", name: "admin-settings-autopay", component: Blank },
      { path: "/:pathMatch(.*)*", name: "admin-not-found", component: { template: "<p>Page not found</p>" } },
    ],
  });
  await router.push(at);
  wrapper = mount({ template: "<RouterView />" }, { global: { plugins: [router] }, attachTo: document.body });
  await flushPromises();
  return router;
}

// once is when the window next says it has opened or closed: Bootstrap takes a moment over each.
async function once(event: "shown.bs.modal" | "hidden.bs.modal", at = 0): Promise<void> {
  const el = document.body.querySelectorAll(".modal")[at]!;
  await new Promise<void>((resolve) => el.addEventListener(event, () => resolve(), { once: true }));
  await flushPromises();
}
const windows = () => [...document.body.querySelectorAll<HTMLElement>(".modal")].map((m) => new DOMWrapper(m));
const actions = () =>
  wrapper!
    .findAll(".bc-head .bc-acts > button, .bc-head .bc-acts > a, .bc-head .bc-acts > .dropdown > button")
    .map((b) => b.text() || b.attributes("aria-label"));
const pdf = () => wrapper!.get(".bc-head .bc-acts > a");
const summary = () => new DOMWrapper(wrapper!.findAll(".card")[0]!.element);
// The summary card's buttons by what they do: Send a reminder, under what is owed, and Make a new link, under the link.
const remindButton = () => summary().find(".d-grid > button");
const linkButton = () => summary().get("hr ~ button");
const history = () =>
  wrapper!
    .findAll(".bc-tl li")
    .map((li) => li.text().replace(li.get(".when").text(), "") + " | " + li.get(".when").text());
const toasts = () => useToastsStore().items.map((t) => t.message);
// What is owed's buttons, by their words, and the Payments card, under the summary.
const owedButtons = () => summary().findAll(".d-grid > button");
const paymentsCard = () =>
  wrapper!.findAll(".card").find((c) => c.find(".card-header h2").exists() && c.get("h2").text() === "Payments")!;
// The window that records a payment, by where it is among the windows, for once; -1 when there is none.
const recordAt = () => windows().findIndex((w) => w.get(".modal-title").text() === "Record a payment");
// labelled is the field of a window that a label names, by the words the label starts with.
const labelled = (w: DOMWrapper<Element>, label: string) =>
  w.get<HTMLInputElement>(
    `[id="${w
      .findAll("label")
      .find((l) => l.text().startsWith(label))!
      .attributes("for")}"]`,
  );

// payInFull records Check 3134 for all that is owed, from its window, after which the server has the invoice as paid.
async function payInFull(): Promise<void> {
  answer(fetchMock, {
    [`GET ${INVOICE}`]: paidInFull,
    "GET /admin/invoices/overdue": { count: 0 },
    "POST /admin/payments": () =>
      json({ ...payment, amount: 103869, paid: [{ ...payment.paid[0]!, amount: 103869 }] }, 201),
  });
  const at = recordAt();
  const shown = once("shown.bs.modal", at);
  await owedButtons()[0]!.trigger("click");
  await shown;
  const hidden = once("hidden.bs.modal", at);
  await windows()[at]!.get("form").trigger("submit");
  await flushPromises();
  await hidden;
  await flushPromises();
}

describe("an invoice sent", () => {
  it("is the sheet the customer sees, with what is owed, the link and what has happened, as the drawing has it", async () => {
    await open();
    expect(asked(fetchMock)).toEqual([`GET ${INVOICE}`, CREDIT]);
    expect(useTitleStore().own).toBe("INV-2026-0004");
    expect(wrapper!.get("h1").text()).toBe("INV-2026-0004Due");
    expect(wrapper!.get("h1 .bc-badge").attributes("data-status")).toBe("due");
    expect(wrapper!.get(".bc-sub").text()).toBe("Harbor & Pine Dental · Website care, December");
    expect(wrapper!.get(".bc-sub a").attributes("href")).toBe("/customers/harbor-pine-dental");
    expect(actions()).toEqual(["Send", "PDF", "More"]);
    // PDF opens the invoice as its PDF prints, in a tab of its own.
    expect(pdf().attributes()).toMatchObject({
      href: "/api/v1/admin/invoices/INV-2026-0004/pdf",
      target: "_blank",
      rel: "noopener",
    });
    expect(pdf().find(".bi-file-earmark-pdf").exists()).toBe(true);
    expect(wrapper!.find(".alert").exists()).toBe(false);
    // The sheet, as it was sent, stamped.
    expect(wrapper!.get("article").attributes("aria-label")).toBe("Invoice INV-2026-0004");
    expect(wrapper!.get(".bc-sheet-stamp").text()).toBe("Due");
    expect(wrapper!.get(".bc-sheet-party").text()).toContain("Dana Whitfield");
    // What is owed and when.
    expect(summary().get(".bc-label").text()).toBe("Balance due");
    expect(summary().get(".bc-figure").text()).toBe("$1,038.69");
    expect(summary().get("p").text()).toBe("Due Dec 22 · in 2 weeks");
    expect(summary().get("p").classes()).toContain("text-body-secondary");
    // The link, without its scheme, free to break after the site's address.
    expect(summary().get(".bc-code span").text()).toBe("billing.fjordworks.example/i/4-Hq2Lk7");
    expect(summary().get(".bc-code span").html()).toContain("billing.fjordworks.example/<wbr>i/4-Hq2Lk7");
    expect(summary().get(".bc-code + p").text()).toBe("Opens this invoice only, without signing in. Safe to forward.");
    // jsdom has no clipboard, as a page served over plain HTTP has none: the link is there to select.
    expect(summary().find(".bc-code button").exists()).toBe(false);
    // What has happened, the latest first, without the changes made to the draft.
    expect(history()).toEqual([
      "Viewed by Dana Whitfield | Today, 10:24 AM",
      "Sent to billing@harborpine.example and 1 other | Yesterday, 12:00 PM",
      "Created by Sam Ortiz | Yesterday, 11:00 AM",
    ]);
    expect(wrapper!.findAll(".bc-tl li").map((li) => li.classes().join(" "))).toEqual(["", "accent", ""]);
    // The search box lists it among what was opened lately, by its ID.
    expect(localStorage.getItem(`${app.openedKey}-${sam.id}`)).toBe('["invoice:4"]');
  });

  it("says in red how late an overdue invoice is", async () => {
    await open("/invoices/INV-2026-0004", {
      [`GET ${INVOICE}`]: sentInvoice({ status: "overdue", issued_on: "2026-10-20", due_on: "2026-11-19" }),
    });
    expect(wrapper!.get("h1 .bc-badge").attributes("data-status")).toBe("overdue");
    expect(summary().get("p").text()).toBe("Due Nov 19 · 19 days late");
    expect(summary().get("p").classes()).toEqual(expect.arrayContaining(["text-danger", "fw-semibold"]));
  });

  it("says over everything that a void invoice is void and why, owes nothing, and is sent no more", async () => {
    await open("/invoices/INV-2026-0004", { [`GET ${INVOICE}`]: voided });
    expect(wrapper!.get("h1").text()).toBe("INV-2026-0004Void");
    expect(wrapper!.get("h1 .bc-badge").attributes("data-status")).toBeUndefined();
    expect(actions()).toEqual(["PDF"]);
    expect(wrapper!.get(".alert-secondary").text()).toBe(
      "Void. Billed to the wrong customer. The number INV-2026-0004 stays used, and the customer’s link shows the " +
        "invoice as void.",
    );
    expect(wrapper!.get(".alert-secondary b").text()).toBe("Void.");
    expect(summary().get(".bc-label").text()).toBe("Nothing owed");
    expect(summary().get(".bc-figure").text()).toBe("$0.00");
    expect(summary().get("p").text()).toBe("Voided Dec 8 by Sam Ortiz");
    expect(history()[0]).toBe("Voided by Sam Ortiz: Billed to the wrong customer. | Today, 12:00 PM");
    expect(wrapper!.findAll(".bc-tl li")[0]!.classes()).toContain("danger");
    expect(windows()).toHaveLength(1);
  });

  it("says a void invoice without the day it was voided as plainly as it can", async () => {
    await open("/invoices/INV-2026-0004", { [`GET ${INVOICE}`]: { ...voided, voided_at: null } });
    expect(summary().get("p").text()).toBe("Voided  by Sam Ortiz");
  });

  it("says on its sheet how it could be paid online when it was sent, not as it could be now", async () => {
    const paying = {
      site: "billing.fjordworks.example",
      methods: ["card"],
      fee_percent: 2.9,
      fee_fixed: 30,
      paypal_fee_percent: 0,
      paypal_fee_fixed: 0,
      online_only: false,
    };
    await open("/invoices/INV-2026-0004", {
      [`GET ${INVOICE}`]: sentInvoice({ sent_as: { ...due.sent_as, paying, tax_heading: true } }),
    });
    expect(wrapper!.get(".bc-sheet-word").text()).toBe("Tax invoice");
    expect(wrapper!.get(".bc-sheet-notes > div").text()).toBe(
      "PayingPay online at billing.fjordworks.example: card (a 2.9% + $0.30 processing fee is added). " +
        "Checks to Fjord Works LLC, at the address above.",
    );
    // Its link opens it to be paid as well, as drawn.
    expect(summary().get(".bc-code + p").text()).toBe(
      "Opens this invoice only, to view, download and pay. Safe to forward.",
    );
  });

  it("names its customer alone when it is for nothing in particular", async () => {
    await open("/invoices/INV-2026-0004", { [`GET ${INVOICE}`]: sentInvoice({ title: "" }) });
    expect(wrapper!.get(".bc-sub").text()).toBe("Harbor & Pine Dental");
  });

  it("offers the PDF alone to a role that may only look", async () => {
    await open("/invoices/INV-2026-0004", {}, viewer);
    expect(actions()).toEqual(["PDF"]);
    expect(windows()).toHaveLength(0);
  });

  it("offers Send and the PDF to a role that may send but not void, and More to one that may void", async () => {
    await open("/invoices/INV-2026-0004", {}, { ...biller, permissions: ["customers.read", "invoices.send"] });
    expect(actions()).toEqual(["Send", "PDF"]);
    wrapper!.unmount();
    await open("/invoices/INV-2026-0004", {}, { ...biller, permissions: ["customers.read", "invoices.void"] });
    expect(actions()).toEqual(["PDF", "More"]);
  });

  it("offers More while what is paid on it came from credit notes alone, which voiding gives back to them", async () => {
    const note = { ...paidBy({ amount: 15000 }), number: "CN-2026-0007", credit_note: true, method: "" };
    await open("/invoices/INV-2026-0004", {
      [`GET ${INVOICE}`]: sentInvoice({ amount_paid: 15000, balance: 88869, payments: [note] }),
    });
    expect(actions()).toContain("More");
    wrapper!.unmount();
    // Money paid as well, it must be refunded first.
    await open("/invoices/INV-2026-0004", {
      [`GET ${INVOICE}`]: sentInvoice({
        amount_paid: 65000,
        balance: 38869,
        payments: [note, paidBy({ amount: 50000 })],
      }),
    });
    expect(actions()).not.toContain("More");
  });

  it("is viewed in the customer's portal, at the invoice, for a role that may, unless it is void", async () => {
    const may: Staff = { ...biller, permissions: [...biller.permissions, "customers.view_as"] };
    await open(
      "/invoices/INV-2026-0004",
      {
        "POST /admin/customers/harbor-pine-dental/views": () => json({ ends_at: "2026-12-08T18:00:00Z" }, 201),
      },
      may,
    );
    expect(actions()).toEqual(["Send", "PDF", "View as customer", "More"]);
    const view = wrapper!.findAll(".bc-head .bc-acts > button").find((b) => b.text() === "View as customer")!;
    expect(view.find(".bi-eye").exists()).toBe(true);
    await view.trigger("click");
    await flushPromises();
    expect(asked(fetchMock)).toContain("POST /admin/customers/harbor-pine-dental/views");
    expect(leaveFor).toHaveBeenCalledWith("/invoices/INV-2026-0004");
    wrapper!.unmount();

    await open("/invoices/INV-2026-0004", { [`GET ${INVOICE}`]: voided }, may);
    expect(actions()).toEqual(["PDF"]);
  });

  it("copies the whole link, and says so on the button for a moment", async () => {
    const writeText = vi.fn(() => Promise.resolve());
    Object.defineProperty(navigator, "clipboard", { value: { writeText }, configurable: true });
    await open();
    const button = summary().get(".bc-code button");
    expect(button.attributes("aria-label")).toBe("Copy link");
    expect(button.find(".bi-copy").exists()).toBe(true);
    vi.useFakeTimers();
    await button.trigger("click");
    await flushPromises();
    expect(writeText).toHaveBeenCalledWith("https://billing.fjordworks.example/i/4-Hq2Lk7");
    expect(button.text()).toBe("Copied");
    expect(button.find(".bi-check-lg").exists()).toBe(true);
    await vi.advanceTimersByTimeAsync(2000);
    expect(button.text()).toBe("");
    expect(button.find(".bi-copy").exists()).toBe(true);
  });

  it("leaves the link to be selected when the browser will not copy it", async () => {
    const writeText = vi.fn(() => Promise.reject(new DOMException("Denied", "NotAllowedError")));
    Object.defineProperty(navigator, "clipboard", { value: { writeText }, configurable: true });
    await open();
    await summary().get(".bc-code button").trigger("click");
    await flushPromises();
    expect(writeText).toHaveBeenCalled();
    expect(summary().get(".bc-code button").text()).toBe("");
  });

  it("makes a new link once every link has run out, for a role that may send it", async () => {
    await open("/invoices/INV-2026-0004", {
      [`GET ${INVOICE}`]: sentInvoice({ staff_link: "" }),
      [`POST ${INVOICE}/link`]: due,
    });
    expect(summary().find(".bc-code").exists()).toBe(false);
    expect(summary().get("p.mb-2").text()).toBe("Its links work for 90 days, and every one has run out.");
    await linkButton().trigger("click");
    await flushPromises();
    expect(asked(fetchMock)).toContain(`POST ${INVOICE}/link`);
    expect(summary().get(".bc-code span").text()).toBe("billing.fjordworks.example/i/4-Hq2Lk7");
    expect(toasts()).toEqual(["A new link is ready to copy."]);
  });

  it("says which invoice a new link is of, made once the page has been left", async () => {
    const late = held();
    const router = await open("/invoices/INV-2026-0004", {
      [`GET ${INVOICE}`]: sentInvoice({ staff_link: "" }),
      [`POST ${INVOICE}/link`]: late.answer,
    });
    await linkButton().trigger("click");
    await router.push("/nowhere");
    await late.give(due);
    expect(notices()).toEqual(["INV-2026-0004 A new link is ready to copy."]);
  });

  it("says when a new link could not be made, and has no way to make one for a role that may not send", async () => {
    await open("/invoices/INV-2026-0004", {
      [`GET ${INVOICE}`]: sentInvoice({ staff_link: "" }),
      [`POST ${INVOICE}/link`]: () => json({ error: "INV-2026-0004 is void.", code: "conflict" }, 409),
    });
    await linkButton().trigger("click");
    await flushPromises();
    expect(summary().get("[role=alert]").text()).toBe("INV-2026-0004 is void.");
    expect(toasts()).toEqual([]);
    wrapper!.unmount();
    await open("/invoices/INV-2026-0004", { [`GET ${INVOICE}`]: sentInvoice({ staff_link: "" }) }, viewer);
    expect(summary().get("p.mb-0").text()).toBe("Its links work for 90 days, and every one has run out.");
    expect(summary().find("button").exists()).toBe(false);
  });

  it("says when no link to it was ever made, as for an invoice imported", async () => {
    await open("/invoices/INV-2026-0004", {
      [`GET ${INVOICE}`]: sentInvoice({ staff_link: "", linked: false }),
      [`POST ${INVOICE}/link`]: due,
    });
    expect(summary().get("p.mb-2").text()).toBe("No link to it has been made yet.");
    await linkButton().trigger("click");
    await flushPromises();
    expect(summary().get(".bc-code span").text()).toBe("billing.fjordworks.example/i/4-Hq2Lk7");
  });

  it("sends a reminder from under what is owed, says to whom, and puts who sent it first in History", async () => {
    // Dana turned her reminders off, so it went to the billing address alone, which the toast says.
    const reminded = sentInvoice({
      reminder_to: ["billing@harborpine.example"],
      history: [
        {
          occurred_at: new Date(2026, 11, 8, 12, 0).toISOString(),
          actor_kind: "staff",
          actor_name: "Sam Ortiz",
          action: "invoices.reminded",
          details: { step: "before", days: 14, to: ["billing@harborpine.example"] },
        },
        ...due.history,
      ],
    });
    await open("/invoices/INV-2026-0004", { [`POST ${INVOICE}/reminders`]: reminded });
    // As the drawing has it: across the card, under the line saying when it is due, before the link.
    const button = remindButton();
    expect(button.text()).toBe("Send a reminder");
    expect(button.classes()).toEqual(expect.arrayContaining(["btn-outline-secondary", "d-inline-flex"]));
    expect(button.find(".bi-envelope").exists()).toBe(true);
    expect(summary().get(".d-grid").element.previousElementSibling!.textContent!.trim()).toBe(
      "Due Dec 22 · in 2 weeks",
    );
    expect(summary().get(".d-grid").element.nextElementSibling!.tagName).toBe("HR");
    await button.trigger("click");
    expect(button.attributes("disabled")).toBeDefined();
    await flushPromises();
    expect(asked(fetchMock)).toContain(`POST ${INVOICE}/reminders`);
    expect(toasts()).toEqual(["Sent a reminder for INV-2026-0004 to billing@harborpine.example."]);
    expect(history()[0]).toBe("Reminder sent by Sam Ortiz: due in 14 days | Today, 12:00 PM");
    expect(button.attributes("disabled")).toBeUndefined();
  });

  it("says when a reminder could not be sent", async () => {
    await open("/invoices/INV-2026-0004", {
      [`POST ${INVOICE}/reminders`]: () =>
        json({ error: "INV-2026-0004 is void, so it is sent no reminder.", code: "conflict" }, 409),
    });
    await remindButton().trigger("click");
    await flushPromises();
    expect(summary().get(".d-grid [role=alert]").text()).toBe("INV-2026-0004 is void, so it is sent no reminder.");
    expect(toasts()).toEqual([]);
  });

  it("offers a reminder for an overdue invoice too, but none for a void one, nor to a role that may not send", async () => {
    await open("/invoices/INV-2026-0004", {
      [`GET ${INVOICE}`]: sentInvoice({ status: "overdue", issued_on: "2026-10-20", due_on: "2026-11-19" }),
    });
    expect(remindButton().text()).toBe("Send a reminder");
    wrapper!.unmount();
    await open("/invoices/INV-2026-0004", { [`GET ${INVOICE}`]: voided });
    expect(remindButton().exists()).toBe(false);
    wrapper!.unmount();
    await open("/invoices/INV-2026-0004", {}, { ...biller, permissions: ["customers.read", "invoices.void"] });
    expect(remindButton().exists()).toBe(false);
  });

  it("is sent again from Send, and says to whom", async () => {
    const again = sentInvoice({
      history: [
        {
          occurred_at: new Date(2026, 11, 8, 12, 0).toISOString(),
          actor_kind: "staff",
          actor_name: "Sam Ortiz",
          action: "invoices.sent_again",
          details: { to: ["dana@harborpine.example"] },
        },
        ...due.history,
      ],
      send_to: ["dana@harborpine.example"],
    });
    await open("/invoices/INV-2026-0004", {
      [`GET ${INVOICE}/email`]: email,
      [`POST ${INVOICE}/send`]: again,
    });
    const shown = once("shown.bs.modal");
    await wrapper!.findAll(".bc-head .bc-acts > button")[0]!.trigger("click");
    await shown;
    const send = windows()[0]!;
    expect(send.get(".modal-title").text()).toBe("Send the invoice to Harbor & Pine Dental");
    expect(send.get(".alert-info").text()).toContain("Each address gets a link of its own.");
    await send.get('button[aria-label="Take off billing@harborpine.example"]').trigger("click");
    const hidden = once("hidden.bs.modal");
    await send.get("form").trigger("submit");
    await flushPromises();
    expect(sent(fetchMock, `POST ${INVOICE}/send`)).toEqual({
      to: ["dana@harborpine.example"],
      subject: email.subject,
      message: email.message,
      attach_pdf: true,
    });
    await hidden;
    expect(toasts()).toEqual(["Sent INV-2026-0004 to dana@harborpine.example."]);
    expect(history()[0]).toBe("Sent again to dana@harborpine.example | Today, 12:00 PM");
  });

  it("is voided from More, and the rail's count is asked for again", async () => {
    await open("/invoices/INV-2026-0004", {
      [`PUT ${INVOICE}/void`]: voided,
      "GET /admin/invoices/overdue": { count: 0 },
    });
    const shown = once("shown.bs.modal", 1);
    await wrapper!.get(".bc-head .dropdown-menu .text-danger").trigger("click");
    await shown;
    const voiding = windows()[1]!;
    expect(voiding.get(".modal-title").text()).toBe("Void INV-2026-0004?");
    await voiding.get("textarea").setValue("Billed to the wrong customer.");
    await voiding.get("input").setValue("INV-2026-0004");
    const hidden = once("hidden.bs.modal", 1);
    await voiding.get("form").trigger("submit");
    await flushPromises();
    await hidden;
    expect(toasts()).toEqual(["INV-2026-0004 is void."]);
    expect(asked(fetchMock)).toContain("GET /admin/invoices/overdue");
    expect(wrapper!.get(".alert-secondary").text()).toContain("Billed to the wrong customer.");
    expect(actions()).toEqual(["PDF"]);
  });

  it("says it is void, and asks for the rail's count again, though its page was left while it was being voided", async () => {
    const late = held();
    const router = await open("/invoices/INV-2026-0004", { [`PUT ${INVOICE}/void`]: late.answer });
    const shown = once("shown.bs.modal", 1);
    await wrapper!.get(".bc-head .dropdown-menu .text-danger").trigger("click");
    await shown;
    const voiding = windows()[1]!;
    await voiding.get("textarea").setValue("Billed to the wrong customer.");
    await voiding.get("input").setValue("INV-2026-0004");
    await voiding.get("form").trigger("submit");
    await router.push("/nowhere");
    fetchMock.mockClear();
    await late.give(voided);
    expect(notices()).toEqual(["INV-2026-0004 is void."]);
    expect(asked(fetchMock)).toEqual(["GET /admin/invoices/overdue"]);
  });

  it("says why it was not voided in a notice, when its window was closed or its page left before the answer", async () => {
    const why =
      "A bank payment of $2,337.30 towards INV-2026-0004 is still clearing, so it cannot be voided until the bank answers.";
    const refused = () => json({ error: why, code: "conflict" }, 409);
    const [closed, gone] = [held(), held()];
    const answers = [closed, gone];
    const router = await open("/invoices/INV-2026-0004", { [`PUT ${INVOICE}/void`]: () => answers.shift()!.answer() });
    async function voiding(): Promise<DOMWrapper<HTMLElement>> {
      const shown = once("shown.bs.modal", 1);
      await wrapper!.get(".bc-head .dropdown-menu .text-danger").trigger("click");
      await shown;
      const win = windows()[1]!;
      await win.get("textarea").setValue("Billed to the wrong customer.");
      await win.get("input").setValue("INV-2026-0004");
      await win.get("form").trigger("submit");
      return win;
    }
    const win = await voiding();
    const hidden = once("hidden.bs.modal", 1);
    await win.get(".modal-footer [data-bs-dismiss='modal']").trigger("click");
    await hidden;
    await closed.give(refused());
    expect(notices()).toEqual([why]);

    await voiding();
    await router.push("/nowhere");
    await gone.give(refused());
    expect(notices()).toEqual([why, why]);
  });

  it("is the not-found page, at the address asked for, for an invoice nobody has", async () => {
    const router = await open("/invoices/INV-2026-0999?from=list", {
      "GET /admin/invoices/INV-2026-0999": () =>
        json({ error: "There is no invoice INV-2026-0999.", code: "not_found" }, 404),
    });
    expect(router.currentRoute.value.name).toBe("admin-not-found");
    expect(router.currentRoute.value.fullPath).toBe("/invoices/INV-2026-0999?from=list");
    expect(wrapper!.text()).toBe("Page not found");
  });

  it("says when it could not be read", async () => {
    await open("/invoices/INV-2026-0004", {
      [`GET ${INVOICE}`]: () => json({ error: "internal error", code: "internal_error" }, 500),
    });
    expect(wrapper!.get(".alert-danger").text()).toBe("Something went wrong on the server. Try again in a moment.");
    expect(wrapper!.find("h1").exists()).toBe(false);
  });

  it("reads the invoice the address names, written as it is", async () => {
    await open("/invoices/INV%202026%2F5", {
      "GET /admin/invoices/INV%202026%2F5": sentInvoice({ number: "INV 2026/5" }),
    });
    expect(asked(fetchMock)[0]).toBe("GET /admin/invoices/INV%202026%2F5");
    expect(wrapper!.get("h1").text()).toBe("INV 2026/5Due");
  });

  it("prints the fields a customer is shown on the sheet, and lists those kept for staff alone beside it", async () => {
    await open("/invoices/INV-2026-0004", {
      [`GET ${INVOICE}`]: {
        ...due,
        sent_as: {
          ...due.sent_as,
          fields: [
            { name: "PO number", kind: "text", value: "PO-4471", on_pdf: true, in_portal: true },
            { name: "Batch", kind: "text", value: "B-7", on_pdf: false, in_portal: false },
            { name: "Checked", kind: "yes_no", value: "no", on_pdf: false, in_portal: false },
          ],
          customer_fields: [{ name: "PO required", kind: "yes_no", value: "yes", on_pdf: true, in_portal: false }],
        },
      },
    });
    const sheet = wrapper!.get("article");
    expect(sheet.findAll(".bc-sheet-facts dt").at(-1)!.text()).toBe("PO number");
    expect(sheet.get(".bc-sheet-party").text()).toContain("PO required: Yes");
    expect(sheet.text()).not.toContain("B-7");
    const card = wrapper!.get('[data-test="staff-fields"]');
    expect(card.get("h2").text()).toBe("Custom fields");
    expect(card.get(".bc-sub").text()).toBe("For staff: not on the PDF or in the portal.");
    expect(card.findAll("dt, dd").map((d) => d.text())).toEqual(["Batch", "B-7", "Checked", "No"]);
    // Before History.
    const heads = wrapper!.findAll(".col-xl-4 .card h2").map((h) => h.text());
    expect(heads.indexOf("Custom fields")).toBe(heads.indexOf("History") - 1);

    // None for staff alone, no card.
    wrapper!.unmount();
    await open();
    expect(wrapper!.find('[data-test="staff-fields"]').exists()).toBe(false);
  });
});

describe("payments towards an invoice", () => {
  it("records a payment from under what is owed, towards this invoice alone, and reads it again owing the rest", async () => {
    await open("/invoices/INV-2026-0004", {}, recorder);
    // As the drawing has it: the first of what is owed's buttons, before the reminder.
    expect(owedButtons().map((b) => b.text())).toEqual(["Record a payment", "Send a reminder"]);
    const record = owedButtons()[0]!;
    expect(record.classes()).toEqual(expect.arrayContaining(["btn-primary", "d-inline-flex"]));
    expect(record.find(".bi-cash-coin").exists()).toBe(true);
    // What the server answers once it is recorded: the payment, and the invoice owing what is left.
    answer(fetchMock, {
      [`GET ${INVOICE}`]: partPaid,
      "GET /admin/invoices/overdue": { count: 0 },
      "POST /admin/payments": () => json(payment, 201),
    });
    const at = recordAt();
    const shown = once("shown.bs.modal", at);
    await record.trigger("click");
    await shown;
    const dialog = windows()[at]!;
    // It starts at what is owed, paid today, the business's day, which is the latest it can have been paid on.
    expect(labelled(dialog, "Amount").element.value).toBe("1038.69");
    expect(labelled(dialog, "Paid on").element.value).toBe("2026-12-08");
    expect(labelled(dialog, "Paid on").attributes("max")).toBe("2026-12-08");
    // Its receipt is emailed to every address the customer's invoices go to, as the drawing names them, unless turned
    // off.
    expect(labelled(dialog, "Email a receipt to office@harborpine.example and 2 others").element.checked).toBe(true);
    await labelled(dialog, "Amount").setValue("500");
    await labelled(dialog, "Reference").setValue("3134");
    const hidden = once("hidden.bs.modal", at);
    await dialog.get("form").trigger("submit");
    await flushPromises();
    // The payment is the customer's, and all of it goes to this invoice.
    expect(sent(fetchMock, "POST /admin/payments")).toEqual({
      customer: "harbor-pine-dental",
      amount: 50000,
      received_on: "2026-12-08",
      method: "check",
      reference: "3134",
      invoices: [{ number: "INV-2026-0004", amount: 50000 }],
      left_over: "",
      email_receipt: true,
      fields: {},
    });
    await hidden;
    await flushPromises();
    expect(toasts()).toEqual(["PAY-2026-0001 recorded: $500.00 towards INV-2026-0004."]);
    // The rail's count is asked for again, since a payment can settle an overdue invoice, and the invoice is read again.
    expect(asked(fetchMock)).toEqual([
      `GET ${INVOICE}`,
      CREDIT,
      "POST /admin/payments",
      "GET /admin/invoices/overdue",
      `GET ${INVOICE}`,
    ]);
    expect(wrapper!.get("h1").text()).toBe("INV-2026-0004Part paid");
    expect(summary().get(".bc-figure").text()).toBe("$538.69");
    expect(
      paymentsCard()
        .findAll("li a")
        .map((a) => a.text()),
    ).toEqual(["$500.00 · PAY-2026-0001"]);
    expect(history()[0]).toBe("Paid $500.00 by Check 3134 | Today, 12:00 PM");
    expect(wrapper!.findAll(".bc-tl li")[0]!.classes()).toContain("ok");
  });

  it("records all that is owed as it starts, after which it says it is paid and nothing more is recorded towards it", async () => {
    await open("/invoices/INV-2026-0004", {}, recorder);
    answer(fetchMock, {
      [`GET ${INVOICE}`]: paidInFull,
      "GET /admin/invoices/overdue": { count: 0 },
      "POST /admin/payments": () =>
        json({ ...payment, amount: 103869, paid: [{ ...payment.paid[0]!, amount: 103869 }] }, 201),
    });
    const at = recordAt();
    const shown = once("shown.bs.modal", at);
    await owedButtons()[0]!.trigger("click");
    await shown;
    const dialog = windows()[at]!;
    expect(dialog.get("button[type=submit]").text()).toBe("Record $1,038.69");
    const hidden = once("hidden.bs.modal", at);
    await dialog.get("form").trigger("submit");
    await flushPromises();
    expect(sent(fetchMock, "POST /admin/payments")).toMatchObject({
      amount: 103869,
      reference: "",
      invoices: [{ number: "INV-2026-0004", amount: 103869 }],
    });
    await hidden;
    await flushPromises();
    expect(toasts()).toEqual(["PAY-2026-0001 recorded: $1,038.69 towards INV-2026-0004."]);
    expect(wrapper!.get("h1").text()).toBe("INV-2026-0004Paid");
    expect(wrapper!.find(".alert-success").exists()).toBe(true);
    expect(
      summary()
        .findAll(".d-grid .btn")
        .map((b) => b.text()),
    ).toEqual(["Download receipt"]);
    // The window has gone with what it put over the page.
    expect(recordAt()).toBe(-1);
    expect(document.body.querySelector(".modal-backdrop")).toBeNull();
    expect(document.body.classList).not.toContain("modal-open");
  });

  it("starts the window at what is left of an invoice payments have paid some of", async () => {
    await open("/invoices/INV-2026-0004", { [`GET ${INVOICE}`]: partPaid }, recorder);
    const at = recordAt();
    const shown = once("shown.bs.modal", at);
    await owedButtons()[0]!.trigger("click");
    await shown;
    expect(labelled(windows()[at]!, "Amount").element.value).toBe("538.69");
    expect(windows()[at]!.get(".form-text").text()).toBe("Balance $538.69");
  });

  it("offers in the Payments card to record one while none has been, in the same window", async () => {
    await open("/invoices/INV-2026-0004", {}, recorder);
    const card = paymentsCard();
    expect(card.find("ul").exists()).toBe(false);
    expect(card.get("p").text()).toBe("No payments yet. Record one, or send a reminder.");
    const at = recordAt();
    const shown = once("shown.bs.modal", at);
    await card.get("p button").trigger("click");
    await shown;
    expect(windows()[at]!.classes()).toContain("show");
  });

  it("offers Record a payment only to a role that may record payments, and only while the invoice is owed", async () => {
    await open("/invoices/INV-2026-0004", {}, biller);
    expect(owedButtons().map((b) => b.text())).toEqual(["Send a reminder"]);
    expect(recordAt()).toBe(-1);
    expect(paymentsCard().get("p").text()).toBe("No payments yet.");
    wrapper!.unmount();
    // A role that records payments but sends no invoices has it alone.
    await open("/invoices/INV-2026-0004", {}, { ...biller, permissions: ["customers.read", "payments.record"] });
    expect(owedButtons().map((b) => b.text())).toEqual(["Record a payment"]);
    expect(summary().find(".d-grid [role=alert]").exists()).toBe(false);
    wrapper!.unmount();
    // An overdue invoice is owed too.
    await open(
      "/invoices/INV-2026-0004",
      { [`GET ${INVOICE}`]: sentInvoice({ status: "overdue", issued_on: "2026-10-20", due_on: "2026-11-19" }) },
      recorder,
    );
    expect(owedButtons().map((b) => b.text())).toEqual(["Record a payment", "Send a reminder"]);
    expect(recordAt()).not.toBe(-1);
    wrapper!.unmount();
    // A void invoice and a paid one are owed nothing, so nothing is recorded towards either.
    await open("/invoices/INV-2026-0004", { [`GET ${INVOICE}`]: voided }, recorder);
    expect(summary().find(".d-grid").exists()).toBe(false);
    expect(recordAt()).toBe(-1);
    expect(paymentsCard().get("p").text()).toBe("No payments yet.");
    wrapper!.unmount();
    await open("/invoices/INV-2026-0004", { [`GET ${INVOICE}`]: paidInFull }, recorder);
    expect(
      summary()
        .findAll(".d-grid .btn")
        .map((b) => b.text()),
    ).toEqual(["Download receipt"]);
    expect(recordAt()).toBe(-1);
    expect(paymentsCard().find("p button").exists()).toBe(false);
  });

  it("says over everything that one payment paid it in full, how, when, how much and who recorded it", async () => {
    await open("/invoices/INV-2026-0004", { [`GET ${INVOICE}`]: paidInFull }, recorder);
    expect(wrapper!.get("h1").text()).toBe("INV-2026-0004Paid");
    expect(wrapper!.get("h1 .bc-badge").attributes("data-status")).toBe("paid");
    const alert = wrapper!.get(".alert-success");
    expect(alert.attributes("role")).toBe("status");
    expect(alert.text()).toBe("Paid by Check 3134 on December 8, 2026: $1,038.69, recorded by Sam Ortiz.");
    expect(alert.get("b").text()).toBe("Paid by Check 3134");
    // The drawing's notices carry the filled icon of their tone.
    expect(alert.find(".bi-check-circle-fill").exists()).toBe(true);
    // Its box says what it came to, not the nothing left, with when and how it was paid; nothing is asked for.
    expect(summary().get(".bc-label").text()).toBe("Paid in full");
    expect(summary().get(".bc-figure").text()).toBe("$1,038.69");
    expect(summary().get("p").text()).toBe("Paid Dec 8 by Check 3134");
    expect(summary().get("p").classes()).toContain("text-body-secondary");
    // Its box offers the receipt of the payment that paid it, to download.
    const receipt = summary().get(".d-grid a.btn");
    expect(receipt.text()).toBe("Download receipt");
    expect(receipt.attributes("href")).toBe("/api/v1/admin/payments/PAY-2026-0001/receipt?download=1");
    expect(receipt.find(".bi-download").exists()).toBe(true);
    // There is nothing to send it again for, and the server voids no invoice a payment has paid.
    expect(actions()).toEqual(["PDF"]);
    expect(wrapper!.get(".bc-sheet-stamp .bc-stamp").text()).toBe("Paid");
    expect(wrapper!.get(".bc-sheet-stamp .bc-stamp").attributes("data-status")).toBe("paid");
    // The Payments card lists the payment, and History says what it paid of this invoice.
    expect(
      paymentsCard()
        .findAll("li a")
        .map((a) => a.text()),
    ).toEqual(["$1,038.69 · PAY-2026-0001"]);
    expect(history()[0]).toBe("Paid $1,038.69 by Check 3134 | Today, 12:00 PM");
  });

  it("says that several payments paid it in full, and on the day the last of them did", async () => {
    await open(
      "/invoices/INV-2026-0004",
      {
        [`GET ${INVOICE}`]: sentInvoice({
          status: "paid",
          amount_paid: 103869,
          balance: 0,
          paid_on: "2026-12-08",
          payments: [
            paidBy({ amount: 50000, received_on: "2026-12-01" }),
            paidBy({ number: "PAY-2026-0002", method: "cash", reference: "", recorded_by: "Lee Chen", amount: 53869 }),
          ],
        }),
      },
      recorder,
    );
    expect(wrapper!.get(".alert-success").text()).toBe("Paid in full on December 8, 2026, by 2 payments.");
    expect(wrapper!.get(".alert-success b").text()).toBe("Paid in full");
    expect(summary().get(".bc-figure").text()).toBe("$1,038.69");
    expect(summary().get("p").text()).toBe("Paid Dec 8, by 2 payments");
    // The receipt is the one of the payment that paid the last of it.
    expect(summary().get(".d-grid a.btn").attributes("href")).toBe(
      "/api/v1/admin/payments/PAY-2026-0002/receipt?download=1",
    );
    expect(
      paymentsCard()
        .findAll("li a")
        .map((a) => a.text()),
    ).toEqual(["$500.00 · PAY-2026-0001", "$538.69 · PAY-2026-0002"]);
    expect(
      paymentsCard()
        .findAll("li .small")
        .map((s) => s.text()),
    ).toEqual(["Dec 1, 2026 · Check 3134 · recorded by Sam Ortiz", "Dec 8, 2026 · Cash · recorded by Lee Chen"]);
  });

  it("says an invoice paid in full without the day it was paid as plainly as it can", async () => {
    await open("/invoices/INV-2026-0004", { [`GET ${INVOICE}`]: { ...paidInFull, paid_on: "" } }, recorder);
    expect(summary().get("p").text()).toBe("Paid  by Check 3134");
    expect(wrapper!.get(".alert-success").text()).toBe("Paid by Check 3134 on : $1,038.69, recorded by Sam Ortiz.");
  });

  it("says a payment made online paid it, by its card, with the card fee when that was this invoice's alone", async () => {
    const card = { method: "card", reference: "", card: "visa", last4: "4242" };
    const online = paidBy({ ...card, recorded_by: "", provider: "stripe", fee: 3116 });
    const paidOnline = {
      ...recordedEntry([{ number: "INV-2026-0004", amount: 103869 }], card),
      actor_kind: "customer",
      actor_name: "Dana Whitlock",
      action: "payments.paid_online",
    };
    await open(
      "/invoices/INV-2026-0004",
      { [`GET ${INVOICE}`]: { ...paidInFull, payments: [online], history: [paidOnline, ...due.history] } },
      recorder,
    );
    const alert = wrapper!.get(".alert-success");
    expect(alert.text()).toBe("Paid online on December 8, 2026: $1,038.69 and a $31.16 card fee, to Visa ••4242.");
    expect(alert.get("b").text()).toBe("Paid online");
    expect(summary().get("p").text()).toBe("Paid Dec 8 by Visa ••4242");
    // The Payments card adds the fee to what went to the invoice, marks the card by its brand, and says it was paid
    // online rather than who recorded it; History says it by the card too.
    const item = paymentsCard().get("li");
    expect(item.get("a").text()).toBe("$1,038.69 · PAY-2026-0001");
    expect(item.get("span.small").text()).toBe("+ $31.16 card fee");
    expect(item.get(".bc-brand").text()).toBe("VISA");
    expect(item.get("div.small").text()).toBe("Dec 8, 2026 · Visa ••4242 · paid online");
    expect(history()[0]).toBe("Paid $1,038.69 by Visa ••4242 | Today, 12:00 PM");
    expect(wrapper!.get(".bc-tl li").classes()).toEqual(["ok"]);

    // One that paid others with it had its fee for them all, which none of here is.
    wrapper!.unmount();
    await open(
      "/invoices/INV-2026-0004",
      { [`GET ${INVOICE}`]: { ...paidInFull, payments: [{ ...online, fee: 0 }] } },
      recorder,
    );
    expect(wrapper!.get(".alert-success").text()).toBe("Paid online on December 8, 2026: $1,038.69, to Visa ••4242.");
    expect(paymentsCard().get("li a").text()).toBe("$1,038.69 · PAY-2026-0001");
  });

  it("says a payment made with PayPal paid it, with PayPal's fee, as drawn", async () => {
    const paypal = { method: "paypal", reference: "", card: "", last4: "" };
    const online = paidBy({ ...paypal, recorded_by: "", provider: "paypal", fee: 3635 });
    const paidOnline = {
      ...recordedEntry([{ number: "INV-2026-0004", amount: 103869 }], paypal),
      actor_kind: "customer",
      actor_name: "Dana Whitlock",
      action: "payments.paid_online",
    };
    await open(
      "/invoices/INV-2026-0004",
      { [`GET ${INVOICE}`]: { ...paidInFull, payments: [online], history: [paidOnline, ...due.history] } },
      recorder,
    );
    const alert = wrapper!.get(".alert-success");
    expect(alert.text()).toBe("Paid online with PayPal on December 8, 2026: $1,038.69 and a $36.35 PayPal fee.");
    expect(alert.get("b").text()).toBe("Paid online with PayPal");
    expect(summary().get("p").text()).toBe("Paid Dec 8 by PayPal");
    // The Payments card adds PayPal's fee, marks it with PayPal's mark, and says it was paid online; History names
    // PayPal.
    const item = paymentsCard().get("li");
    expect(item.get("span.small").text()).toBe("+ $36.35 PayPal fee");
    expect(item.find(".bc-brand .bi-paypal").exists()).toBe(true);
    expect(item.get("div.small").text()).toBe("Dec 8, 2026 · PayPal · paid online");
    expect(history()[0]).toBe("Paid $1,038.69 by PayPal | Today, 12:00 PM");

    // One that paid others with it had its fee for them all.
    wrapper!.unmount();
    await open(
      "/invoices/INV-2026-0004",
      { [`GET ${INVOICE}`]: { ...paidInFull, payments: [{ ...online, fee: 0 }] } },
      recorder,
    );
    expect(wrapper!.get(".alert-success").text()).toBe("Paid online with PayPal on December 8, 2026: $1,038.69.");

    // One staff charged says who, with PayPal's fee.
    wrapper!.unmount();
    await open(
      "/invoices/INV-2026-0004",
      { [`GET ${INVOICE}`]: { ...paidInFull, payments: [{ ...online, recorded_by: "Sam Ortiz" }] } },
      recorder,
    );
    expect(wrapper!.get(".alert-success").text()).toBe(
      "Charged by Sam Ortiz on December 8, 2026: $1,038.69 and a $36.35 PayPal fee.",
    );
  });

  it("owes what payments have left of it, badged Part paid until it is late, and is voided no more", async () => {
    await open("/invoices/INV-2026-0004", { [`GET ${INVOICE}`]: partPaid });
    expect(wrapper!.get("h1").text()).toBe("INV-2026-0004Part paid");
    expect(wrapper!.get("h1 .bc-badge").attributes("data-status")).toBe("due");
    expect(wrapper!.find(".alert").exists()).toBe(false);
    expect(summary().get(".bc-label").text()).toBe("Balance due");
    expect(summary().get(".bc-figure").text()).toBe("$538.69");
    expect(summary().get("p").text()).toBe("Due Dec 22 · in 2 weeks");
    expect(wrapper!.get(".bc-sheet-stamp").text()).toBe("Part paid");
    // It can still be sent and reminded, but the server voids no invoice a payment has paid any of.
    expect(actions()).toEqual(["Send", "PDF"]);
    expect(remindButton().text()).toBe("Send a reminder");
    wrapper!.unmount();
    // Once it is late, that is what matters most about it.
    await open("/invoices/INV-2026-0004", {
      [`GET ${INVOICE}`]: { ...partPaid, status: "overdue", issued_on: "2026-10-20", due_on: "2026-11-19" },
    });
    expect(wrapper!.get("h1").text()).toBe("INV-2026-0004Overdue");
    expect(wrapper!.get("h1 .bc-badge").attributes("data-status")).toBe("overdue");
    expect(summary().get(".bc-figure").text()).toBe("$538.69");
    expect(summary().get("p").text()).toBe("Due Nov 19 · 19 days late");
  });

  it("says in History what a payment paid of this invoice alone, in the invoice's currency when it says no other", async () => {
    await open("/invoices/INV-2026-0004", {
      [`GET ${INVOICE}`]: sentInvoice({
        currency: "EUR",
        history: [
          recordedEntry(
            [
              { number: "INV-2026-0003", amount: 20000 },
              { number: "INV-2026-0004", amount: 30000 },
            ],
            { currency: undefined },
          ),
          ...due.history,
        ],
      }),
    });
    expect(history()[0]).toBe("Paid €300.00 by Check 3134 | Today, 12:00 PM");
  });
});

describe("money given back from an invoice", () => {
  // A member of Billing who records payments and gives money back.
  const refunder: Staff = { ...recorder, permissions: [...recorder.permissions, "payments.refund"] };
  // The window that gives money back, by where it is among the windows, for once; -1 when there is none.
  const refundAt = () => windows().findIndex((w) => w.get(".modal-title").text() === "Refund a payment");
  const paidButtons = () =>
    summary()
      .findAll(".d-grid .btn")
      .map((b) => b.text());

  it("offers Refund beside the receipt of an invoice one payment paid in full, to a role that may give money back", async () => {
    await open("/invoices/INV-2026-0004", { [`GET ${INVOICE}`]: paidInFull }, refunder);
    expect(paidButtons()).toEqual(["Download receipt", "Refund"]);
    expect(summary().get(".d-grid button").find(".bi-arrow-counterclockwise").exists()).toBe(true);
    expect(refundAt()).not.toBe(-1);
    wrapper!.unmount();
    // A payment some of which went back from another invoice it paid can still give back what this one has.
    await open(
      "/invoices/INV-2026-0004",
      { [`GET ${INVOICE}`]: { ...paidInFull, payments: [paidBy({ status: "part_refunded" })] } },
      refunder,
    );
    expect(paidButtons()).toEqual(["Download receipt", "Refund"]);
    wrapper!.unmount();
    // Not to a role that may not give money back.
    await open("/invoices/INV-2026-0004", { [`GET ${INVOICE}`]: paidInFull }, recorder);
    expect(paidButtons()).toEqual(["Download receipt"]);
    expect(refundAt()).toBe(-1);
    wrapper!.unmount();
    // Nor for an invoice several payments paid: each is refunded from its own page, which says what comes off which.
    await open(
      "/invoices/INV-2026-0004",
      {
        [`GET ${INVOICE}`]: {
          ...paidInFull,
          payments: [paidBy({ amount: 50000 }), paidBy({ number: "PAY-2026-0002", amount: 53869 })],
        },
      },
      refunder,
    );
    expect(paidButtons()).toEqual(["Download receipt"]);
    expect(refundAt()).toBe(-1);
    wrapper!.unmount();
    // Nor for one whose payment says none of its money can go back, nor one that is owed.
    await open(
      "/invoices/INV-2026-0004",
      { [`GET ${INVOICE}`]: { ...paidInFull, payments: [paidBy({ status: "refunded" })] } },
      refunder,
    );
    expect(paidButtons()).toEqual(["Download receipt"]);
    wrapper!.unmount();
    await open("/invoices/INV-2026-0004", { [`GET ${INVOICE}`]: partPaid }, refunder);
    expect(owedButtons().map((b) => b.text())).toEqual(["Record a payment", "Send a reminder"]);
    expect(refundAt()).toBe(-1);
  });

  it("words the window for PayPal over an invoice paid with PayPal, naming the account the money goes back to", async () => {
    const paypal = paidBy({
      method: "paypal",
      reference: "",
      recorded_by: "",
      provider: "paypal",
      fee: 3635,
      payer_email: "billing@kestrel.example",
    });
    await open("/invoices/INV-2026-0004", { [`GET ${INVOICE}`]: { ...paidInFull, payments: [paypal] } }, refunder);
    const at = refundAt();
    const shown = once("shown.bs.modal", at);
    await summary().get(".d-grid button").trigger("click");
    await shown;
    const dialog = windows()[at]!;
    expect(dialog.get(".modal-body p").text()).toBe("$1,038.69 and a $36.35 PayPal fee, paid Dec 8 by PayPal.");
    expect(dialog.get(".modal-body p.small").text()).toBe(
      "The money goes back to billing@kestrel.example through PayPal. The invoice becomes due again unless you also " +
        "void it.",
    );
  });

  it("gives back what paid it, off this invoice first, says so, and reads it again owed once more", async () => {
    await open("/invoices/INV-2026-0004", { [`GET ${INVOICE}`]: paidInFull }, refunder);
    // What the server answers once $200.00 has gone back: the payment, and the invoice owing that again.
    const back: Payment = {
      ...payment,
      amount: 103869,
      status: "part_refunded",
      refundable: 83869,
      refunds: [
        {
          amount: 20000,
          fee: 0,
          reason: "billed_by_mistake",
          note: "",
          refunded_on: "2026-12-08",
          refunded_by: "Sam Ortiz",
          reversed_on: "",
          invoices: [
            {
              number: "INV-2026-0004",
              title: "Website care, December",
              amount: 20000,
              from_credit: false,
              applied_on: "",
              applied_by: "",
              run_sent: null,
            },
          ],
        },
      ],
    };
    const owedAgain = sentInvoice({
      amount_paid: 83869,
      balance: 20000,
      payments: [paidBy({ status: "part_refunded" })],
      history: [
        {
          occurred_at: new Date(2026, 11, 8, 12, 5).toISOString(),
          actor_kind: "staff",
          actor_name: "Sam Ortiz",
          action: "payments.refunded",
          details: {
            number: "PAY-2026-0001",
            currency: "USD",
            amount: 20000,
            reason: "billed_by_mistake",
            invoices: [{ number: "INV-2026-0004", amount: 20000 }],
          },
        },
        ...paidInFull.history,
      ],
    });
    answer(fetchMock, {
      [`GET ${INVOICE}`]: owedAgain,
      "GET /admin/invoices/overdue": { count: 0 },
      "POST /admin/payments/PAY-2026-0001/refunds": () => json(back, 201),
    });
    const at = refundAt();
    const shown = once("shown.bs.modal", at);
    await summary().get(".d-grid button").trigger("click");
    await shown;
    const dialog = windows()[at]!;
    // It says what paid the invoice, and that the invoice is owed again once its money goes back.
    expect(dialog.get(".modal-body p").text()).toBe("$1,038.69, paid Dec 8 by Check 3134.");
    expect(dialog.get(".modal-body p.small").text()).toContain(
      "The invoice becomes due again unless you also void it.",
    );
    await labelled(dialog, "Part of it").setValue(true);
    await labelled(dialog, "Amount").setValue("200");
    await dialog.get("select").setValue("billed_by_mistake");
    const hidden = once("hidden.bs.modal", at);
    await dialog.get("form").trigger("submit");
    await flushPromises();
    expect(sent(fetchMock, "POST /admin/payments/PAY-2026-0001/refunds")).toEqual({
      amount: 20000,
      fee: false,
      reason: "billed_by_mistake",
      note: "",
      invoice: "INV-2026-0004",
    });
    await hidden;
    await flushPromises();
    expect(toasts()).toEqual(["$200.00 of PAY-2026-0001 refunded."]);
    // The rail's count is asked for again, since the invoice can be overdue once more, and the invoice is read again.
    // Owed again, the customer's account credit is read for it.
    expect(asked(fetchMock)).toEqual([
      `GET ${INVOICE}`,
      "POST /admin/payments/PAY-2026-0001/refunds",
      "GET /admin/invoices/overdue",
      `GET ${INVOICE}`,
      CREDIT,
    ]);
    expect(wrapper!.get("h1").text()).toBe("INV-2026-0004Part paid");
    expect(summary().get(".bc-figure").text()).toBe("$200.00");
    expect(history()[0]).toBe("Refunded $200.00 of PAY-2026-0001 | Today, 12:05 PM");
    expect(refundAt()).toBe(-1);
  });

  it("offers back the card fee of a card payment that paid it alone, and says the money goes back to the card", async () => {
    const online = paidBy({
      method: "card",
      reference: "",
      card: "visa",
      last4: "4242",
      recorded_by: "",
      provider: "stripe",
      fee: 3116,
    });
    await open("/invoices/INV-2026-0004", { [`GET ${INVOICE}`]: { ...paidInFull, payments: [online] } }, refunder);
    answer(fetchMock, {
      [`GET ${INVOICE}`]: paidInFull,
      "GET /admin/invoices/overdue": { count: 0 },
      "POST /admin/payments/PAY-2026-0001/refunds": () => json(payment, 201),
    });
    const at = refundAt();
    const shown = once("shown.bs.modal", at);
    await summary().get(".d-grid button").trigger("click");
    await shown;
    const dialog = windows()[at]!;
    expect(dialog.get(".modal-body p").text()).toBe("$1,038.69 and a $31.16 card fee, paid Dec 8 by Visa ••4242.");
    expect(dialog.findAll("label").map((l) => l.text())).toEqual([
      "All of it, $1,069.85",
      "Part of it",
      "Give back the card fee too",
      "Why",
      "Note (optional)",
    ]);
    expect(dialog.get(".modal-body p.small").text()).toBe(
      "The money goes back to Visa ••4242 in 5 to 10 days. The invoice becomes due again unless you also void it.",
    );
    const hidden = once("hidden.bs.modal", at);
    await dialog.get("form").trigger("submit");
    await flushPromises();
    expect(sent(fetchMock, "POST /admin/payments/PAY-2026-0001/refunds")).toEqual({
      amount: 106985,
      fee: true,
      reason: "customer_asked",
      note: "",
      invoice: "INV-2026-0004",
    });
    await hidden;
  });

  it("says over an owed invoice whose money went back that autopay no longer charges it, and how it is paid", async () => {
    // refunded is a refund of PAY-2026-0001 at an hour today, which stopped autopay at this invoice when it says so.
    const refunded = (amount: number, autopay: string, hour: number): HistoryEntry => ({
      occurred_at: new Date(2026, 11, 8, hour, 5).toISOString(),
      actor_kind: "staff",
      actor_name: "Sam Ortiz",
      action: "payments.refunded",
      details: {
        number: "PAY-2026-0001",
        currency: "USD",
        amount,
        reason: "customer_asked",
        invoices: [{ number: "INV-2026-0004", amount, ...(autopay ? { autopay } : {}) }],
      },
    });
    // owedAgain is the invoice once a refund gave back $200.00 of the payment autopay was still to charge it after,
    // the latest of two refunds that stopped it; more changes it.
    const owedAgain = (more: Partial<Sent> = {}): Sent =>
      sentInvoice({
        amount_paid: 83869,
        balance: 20000,
        autopay: "stopped",
        payments: [paidBy({ status: "part_refunded" })],
        history: [refunded(20000, "stopped", 12), refunded(5000, "stopped", 11), ...paidInFull.history],
        ...more,
      });
    const notice = () => wrapper!.find('[data-test="went-back-notice"]');
    const tries = { "GET /admin/payments/tries/INV-2026-0004": retryingAutopay({ state: "stopped", tries: [] }) };
    await open("/invoices/INV-2026-0004", { [`GET ${INVOICE}`]: owedAgain(), ...tries }, refunder);
    expect(notice().classes()).toEqual(expect.arrayContaining(["alert", "alert-warning"]));
    expect(notice().attributes("role")).toBe("status");
    expect(notice().find(".bi-arrow-counterclockwise").exists()).toBe(true);
    expect(notice().get("b").text()).toBe("Autopay no longer charges this invoice:");
    expect(notice().get(".flex-grow-1").text()).toBe(
      "Autopay no longer charges this invoice: $200.00 of PAY-2026-0001 went back in a refund. It stays due for Harbor & Pine Dental to pay from its link, or for staff to charge.",
    );
    expect(history()[0]).toBe(
      "Refunded $200.00 of PAY-2026-0001, so autopay no longer charges the invoice | Today, 12:05 PM",
    );
    wrapper!.unmount();
    wrapper = null;
    // Not over one paid again, one autopay stopped at as it was turned off, before any refund, nor one it charged.
    for (const more of [
      { status: "paid", amount_paid: 103869, balance: 0, paid_on: "2026-12-08" },
      { history: [refunded(20000, "", 12), ...paidInFull.history] },
      { autopay: "charged" },
    ] as Partial<Sent>[]) {
      await open("/invoices/INV-2026-0004", { [`GET ${INVOICE}`]: owedAgain(more), ...tries }, refunder);
      expect(notice().exists()).toBe(false);
      wrapper!.unmount();
      wrapper = null;
    }
  });

  it("says over an owed invoice whose money a lost dispute took that it went back as the dispute was lost", async () => {
    const lost: HistoryEntry = {
      occurred_at: new Date(2026, 11, 8, 12, 5).toISOString(),
      actor_kind: "system",
      actor_name: "Stripe",
      action: "payments.refunded",
      details: {
        number: "PAY-2026-0001",
        currency: "USD",
        amount: 103869,
        reason: "dispute_lost",
        invoices: [{ number: "INV-2026-0004", amount: 103869, autopay: "stopped" }],
      },
    };
    const tries = { "GET /admin/payments/tries/INV-2026-0004": retryingAutopay({ state: "stopped", tries: [] }) };
    const owed = sentInvoice({
      amount_paid: 0,
      balance: 103869,
      autopay: "stopped",
      payments: [paidBy({ status: "refunded" })],
      history: [lost, ...paidInFull.history],
    });
    await open("/invoices/INV-2026-0004", { [`GET ${INVOICE}`]: owed, ...tries }, refunder);
    expect(wrapper!.get('[data-test="went-back-notice"] .flex-grow-1').text()).toBe(
      "Autopay no longer charges this invoice: $1,038.69 of PAY-2026-0001 went back as its dispute was lost. It stays due for Harbor & Pine Dental to pay from its link, or for staff to charge.",
    );
    expect(history()[0]).toBe(
      "Dispute lost: $1,038.69 of PAY-2026-0001 went back, so autopay no longer charges the invoice | Today, 12:05 PM",
    );
  });
});

describe("late fees on an invoice", () => {
  // A member of Billing who records payments and gives money back, which taking a late fee off is.
  const refunder: Staff = { ...recorder, permissions: [...recorder.permissions, "payments.refund"] };
  const REMOVE = "DELETE /admin/invoices/INV-2026-0004/late-fees/1";
  // reminded is a reminder BillCycle sent at 9:30 AM, the days after the due date, or before it.
  const reminded = (days: number, step = "after"): HistoryEntry => ({
    occurred_at: new Date(2026, 10, 16 + (step === "after" ? days : -days), 9, 30).toISOString(),
    actor_kind: "system",
    actor_name: "BillCycle",
    action: "invoices.reminded",
    details: { step, days },
  });
  // fee is the late fee BillCycle added 14 days after the due date, $25.00, the least its rule adds.
  const fee = { fee_no: 1, added_on: "2026-11-30", amount: 2500, tax: 0, total: 2500 };
  const feeAdded: HistoryEntry = {
    occurred_at: new Date(2026, 10, 30, 7, 0).toISOString(),
    actor_kind: "system",
    actor_name: "BillCycle",
    action: "invoices.late_fee_added",
    details: { number: "INV-2026-0004", fee_no: 1, amount: 2500, tax: 0, fee_total: 2500, rate: 1500, smallest: 2500 },
  };
  // late is the invoice 22 days after its due date with its fee standing, and the reminders that went out three, seven
  // and fourteen days after the due date, and three days before it; more changes it.
  const late = (more: Partial<Sent> = {}): Sent =>
    sentInvoice({
      status: "overdue",
      issued_on: "2026-10-17",
      due_on: "2026-11-16",
      total: 106369,
      balance: 106369,
      late_fees: [fee],
      history: [reminded(14), feeAdded, reminded(7), reminded(3), reminded(3, "before"), ...due.history],
      ...more,
    });
  const notice = () => wrapper!.get('[data-test="late-fee-notice"]');
  const noticed = () => wrapper!.find('[data-test="late-fee-notice"]').exists();
  const removeAt = () => windows().findIndex((w) => w.get(".modal-title").text() === "Remove the late fee?");

  it("says over an overdue invoice how late it is, its late fee and the reminders that went out, as the drawing has it", async () => {
    await open("/invoices/INV-2026-0004", { [`GET ${INVOICE}`]: late() }, refunder);
    expect(notice().classes()).toEqual(expect.arrayContaining(["alert", "alert-warning", "bc-alert-acts"]));
    expect(notice().attributes("role")).toBe("alert");
    expect(notice().find(".bi-exclamation-triangle-fill").exists()).toBe(true);
    expect(notice().get("b").text()).toBe("22 days overdue.");
    expect(notice().get(".flex-grow-1").text()).toBe(
      "22 days overdue. A late fee of $25.00 was added on Nov 30. Reminders went out 3, 7 and 14 days after the due date.",
    );
    expect(notice().get(".bc-alert-act button").text()).toBe("Remove the fee");
    expect(notice().get(".bc-alert-act button").classes()).toEqual(
      expect.arrayContaining(["btn-outline-secondary", "btn-sm"]),
    );
    // The sheet has the fee before its total, and History says it was added, in amber.
    expect(wrapper!.get("article").text()).toContain("Late fee, added Nov 30$25.00");
    expect(history()[1]).toBe("Late fee of $25.00 added (1.5%, at least $25.00) | Nov 30, 7:00 AM");
    expect(summary().get(".bc-figure").text()).toBe("$1,063.69");
  });

  it("offers Remove the fee only to a role that may give money back", async () => {
    await open("/invoices/INV-2026-0004", { [`GET ${INVOICE}`]: late() }, recorder);
    expect(notice().classes()).not.toContain("bc-alert-acts");
    expect(notice().find("button").exists()).toBe(false);
    expect(removeAt()).toBe(-1);
  });

  it.each<[string, Partial<Sent>, string]>([
    [
      "several fees together, by what they come to and the latest",
      {
        late_fees: [fee, { ...fee, fee_no: 2, added_on: "2026-12-01", amount: 2550, total: 2550 }],
      },
      "22 days overdue. 2 late fees, $50.50 in all, were added, the latest on Dec 1. Reminders went out 3, 7 and 14 days after the due date.",
    ],
    [
      "one reminder after the due date, sent twice",
      { history: [reminded(14), reminded(14), reminded(2, "before")] },
      "22 days overdue. A late fee of $25.00 was added on Nov 30. A reminder went out 14 days after the due date.",
    ],
    [
      "a reminder the day after the due date",
      { history: [reminded(1)] },
      "22 days overdue. A late fee of $25.00 was added on Nov 30. A reminder went out 1 day after the due date.",
    ],
    [
      "no reminders after the due date",
      { history: [reminded(3, "before"), reminded(0)] },
      "22 days overdue. A late fee of $25.00 was added on Nov 30.",
    ],
    [
      "a fee and its tax, a day overdue",
      { due_on: "2026-12-07", late_fees: [{ ...fee, added_on: "2026-12-08", tax: 206, total: 2706 }] },
      "1 day overdue. A late fee of $25.00 was added on Dec 8. Reminders went out 3, 7 and 14 days after the due date.",
    ],
  ])("says %s", async (_, more, said) => {
    await open("/invoices/INV-2026-0004", { [`GET ${INVOICE}`]: late(more) }, refunder);
    expect(notice().get(".flex-grow-1").text()).toBe(said);
  });

  it("says nothing of a fee on an invoice no longer overdue, nor on one without a fee", async () => {
    for (const more of [
      {
        status: "paid",
        amount_paid: 106369,
        balance: 0,
        paid_on: "2026-12-08",
        payments: [paidBy({ amount: 106369 })],
      },
      { status: "void", balance: 0, voided_at: new Date(2026, 11, 8, 12, 0).toISOString(), voided_by: "Sam Ortiz" },
      { late_fees: [] },
    ] as Partial<Sent>[]) {
      await open("/invoices/INV-2026-0004", { [`GET ${INVOICE}`]: late(more) }, refunder);
      expect(noticed()).toBe(false);
      expect(removeAt()).toBe(-1);
      wrapper!.unmount();
      wrapper = null;
    }
  });

  it("stands under autopay's notice when autopay gave up and kept the invoice due, and a fee followed", async () => {
    const four = [1, 2, 3, 4].map((n) => declinedTry(n, n + 1));
    await open(
      "/invoices/INV-2026-0004",
      {
        [`GET ${INVOICE}`]: late({ autopay: "kept_due" }),
        "GET /admin/payments/methods/harbor-pine-dental": kept(),
        "GET /admin/payments/tries/INV-2026-0004": retryingAutopay({ state: "kept_due", next: "", tries: four }),
        "GET /admin/subscriptions/failing": { count: 0 },
      },
      { ...refunder, permissions: [...refunder.permissions, "payments.charge"] },
    );
    const alerts = wrapper!.findAll(".alert").map((a) => a.attributes("data-test"));
    expect(alerts).toEqual(["autopay-notice", "late-fee-notice"]);
    expect(notice().get(".bc-alert-act button").text()).toBe("Remove the fee");
  });

  it("takes the latest fee off once the window has asked, and says so", async () => {
    await open("/invoices/INV-2026-0004", { [`GET ${INVOICE}`]: late() }, refunder);
    const without = late({
      total: 103869,
      balance: 103869,
      late_fees: [],
      history: [
        {
          occurred_at: new Date(2026, 11, 8, 12, 0).toISOString(),
          actor_kind: "staff",
          actor_name: "Sam Ortiz",
          action: "invoices.late_fee_removed",
          details: { ...feeAdded.details },
        },
        ...late().history,
      ],
    });
    answer(fetchMock, {
      [`GET ${INVOICE}`]: late(),
      "GET /admin/invoices/overdue": { count: 1 },
      [REMOVE]: without,
    });
    fetchMock.mockClear();
    const at = removeAt();
    const shown = once("shown.bs.modal", at);
    await notice().get(".bc-alert-act button").trigger("click");
    await shown;
    const dialog = windows()[at]!;
    expect(dialog.get(".modal-body p").text()).toBe(
      "The late fee of $25.00 added on Nov 30 comes off INV-2026-0004, which then owes $1,038.69. Nobody is emailed.",
    );
    expect(dialog.findAll(".modal-footer button").map((b) => b.text())).toEqual(["Cancel", "Remove the fee"]);
    expect(dialog.get('.modal-footer [type="submit"]').classes()).toContain("btn-danger");
    const hidden = once("hidden.bs.modal", at);
    await dialog.get("form").trigger("submit");
    await flushPromises();
    await hidden;
    await flushPromises();
    expect(toasts()).toEqual(["Removed the late fee of $25.00 from INV-2026-0004."]);
    // The rail's count is asked for again, since the invoice may owe nothing once the fee is off.
    expect(asked(fetchMock)).toEqual([REMOVE, "GET /admin/invoices/overdue"]);
    expect(noticed()).toBe(false);
    expect(summary().get(".bc-figure").text()).toBe("$1,038.69");
    expect(wrapper!.get("article").text()).not.toContain("Late fee");
    expect(history()[0]).toBe("Late fee of $25.00 removed by Sam Ortiz | Today, 12:00 PM");
  });

  it("says in the window why a fee cannot come off, and starts afresh when it opens again", async () => {
    await open("/invoices/INV-2026-0004", { [`GET ${INVOICE}`]: late() }, refunder);
    const refused =
      "INV-2026-0004 has been paid $1,050.00, more than it comes to without the late fee: refund the payment instead.";
    answer(fetchMock, { [REMOVE]: () => json({ error: refused, code: "conflict" }, 409) });
    const at = removeAt();
    let shown = once("shown.bs.modal", at);
    await notice().get(".bc-alert-act button").trigger("click");
    await shown;
    const dialog = windows()[at]!;
    await dialog.get("form").trigger("submit");
    await flushPromises();
    expect(dialog.get(".alert-danger").text()).toBe(refused);
    expect(toasts()).toEqual([]);
    expect(noticed()).toBe(true);

    const hidden = once("hidden.bs.modal", at);
    await dialog.get('[data-bs-dismiss="modal"]').trigger("click");
    await hidden;
    shown = once("shown.bs.modal", at);
    await notice().get(".bc-alert-act button").trigger("click");
    await shown;
    expect(dialog.find(".alert-danger").exists()).toBe(false);
  });

  // Cancel, Escape and a click beside the window still close it while the fee is being taken off. It comes off all the
  // same, and the page says so when the server answers.
  it("tells of a fee taken off after the window was closed while it was being taken off", async () => {
    await open("/invoices/INV-2026-0004", { [`GET ${INVOICE}`]: late() }, refunder);
    let give: (r: Response) => void = () => {};
    const waiting = new Promise<Response>((resolve) => (give = resolve));
    answer(fetchMock, {
      "GET /admin/invoices/overdue": { count: 1 },
      [REMOVE]: () => waiting as unknown as Response,
    });
    const at = removeAt();
    const shown = once("shown.bs.modal", at);
    await notice().get(".bc-alert-act button").trigger("click");
    await shown;
    const dialog = windows()[at]!;
    await dialog.get("form").trigger("submit");
    await flushPromises();
    expect(dialog.get<HTMLButtonElement>('.modal-footer [type="submit"]').element.disabled).toBe(true);
    const hidden = once("hidden.bs.modal", at);
    await dialog.get('[data-bs-dismiss="modal"]').trigger("click");
    await hidden;
    expect(toasts()).toEqual([]);
    give(json(late({ total: 103869, balance: 103869, late_fees: [] })));
    await flushPromises();
    expect(toasts()).toEqual(["Removed the late fee of $25.00 from INV-2026-0004."]);
    expect(noticed()).toBe(false);
    expect(summary().get(".bc-figure").text()).toBe("$1,038.69");
  });
});

describe("charging a saved card or bank account for an invoice", () => {
  // A member of Billing, who records payments and charges saved cards.
  const charger: Staff = { ...recorder, permissions: [...recorder.permissions, "payments.charge"] };
  const KEPT = "GET /admin/payments/methods/harbor-pine-dental";
  const CHARGE = "POST /admin/payments/charges";
  const chargeAt = () => windows().findIndex((w) => w.get(".modal-title").text().startsWith("Charge"));
  // The card's line on the Payments card and its trail in History, once Sam Ortiz has charged the Visa for all of it.
  const chargedBy = paidBy({
    method: "card",
    reference: "",
    provider: "stripe",
    card: "visa",
    last4: "4242",
    fee: 3116,
  });
  const chargedEntry: HistoryEntry = {
    ...recordedEntry([{ number: "INV-2026-0004", amount: 103869 }], {
      method: "card",
      reference: "",
      card: "visa",
      last4: "4242",
      charged: true,
    }),
    action: "payments.paid_online",
  };
  const chargedInFull: Sent = { ...paidInFull, payments: [chargedBy], history: [chargedEntry, ...due.history] };

  it("offers the customer's saved card under Record a payment, and charges it with their agreement", async () => {
    await open("/invoices/INV-2026-0004", { [KEPT]: kept() }, charger);
    // As the drawing has it: between Record a payment and the reminder, by the card's name.
    expect(owedButtons().map((b) => b.text())).toEqual(["Record a payment", "Charge Visa ••4242", "Send a reminder"]);
    const charge = owedButtons()[1]!;
    expect(charge.classes()).toEqual(expect.arrayContaining(["btn-outline-secondary", "d-inline-flex"]));
    expect(charge.find(".bi-credit-card").exists()).toBe(true);
    expect(paymentsCard().get("p").text()).toBe("No payments yet. Record one, or charge the saved card.");

    const at = chargeAt();
    const shown = once("shown.bs.modal", at);
    await charge.trigger("click");
    await shown;
    const dialog = windows()[at]!;
    expect(dialog.get(".modal-title").text()).toBe("Charge Visa ••4242");
    expect(dialog.findAll(".bc-row-line").map((l) => l.text())).toEqual([
      "Invoice balance$1,038.69",
      "Card processing fee, 3%$31.16",
      "Charged now$1,069.85",
    ]);
    expect(dialog.text()).toContain("Dana Whitlock agreed to this charge, by phone or in writing");
    // What the server answers once it is charged: the payment, and the invoice paid by it.
    const made: Charged = {
      reference: "try-0001",
      status: "succeeded",
      payment: chargedVisa({ number: "PAY-2026-0001", amount: 103869, fee: 3116 }),
    };
    answer(fetchMock, {
      [`GET ${INVOICE}`]: chargedInFull,
      "GET /admin/invoices/overdue": { count: 0 },
      [CHARGE]: () => json(made, 201),
    });
    await dialog.get<HTMLInputElement>('input[type="checkbox"]').setValue(true);
    const hidden = once("hidden.bs.modal", at);
    await dialog.get("form").trigger("submit");
    await flushPromises();
    expect(sent(fetchMock, CHARGE)).toEqual({ invoice: "INV-2026-0004", method: 7, agreed: true });
    await hidden;
    await flushPromises();
    expect(toasts()).toEqual(["PAY-2026-0001 charged: $1,069.85 to Visa ••4242."]);
    // Paid, nothing more is charged, so the saved cards are not read again.
    expect(asked(fetchMock)).toEqual([
      `GET ${INVOICE}`,
      KEPT,
      CREDIT,
      CHARGE,
      "GET /admin/invoices/overdue",
      `GET ${INVOICE}`,
    ]);
    expect(wrapper!.get(".alert-success").text()).toBe(
      "Charged by Sam Ortiz on December 8, 2026: $1,038.69 and a $31.16 card fee, to Visa ••4242.",
    );
    expect(wrapper!.get(".alert-success b").text()).toBe("Charged by Sam Ortiz");
    expect(paymentsCard().get("li div.small").text()).toBe("Dec 8, 2026 · Visa ••4242 · charged by Sam Ortiz");
    expect(history()[0]).toBe("Paid $1,038.69 by Visa ••4242, charged by Sam Ortiz | Today, 12:00 PM");
    expect(chargeAt()).toBe(-1);
  });

  it("says a bank payment charged has started, and a card the provider is still working on", async () => {
    await open("/invoices/INV-2026-0004", { [KEPT]: kept({ saved: [bankKept] }) }, charger);
    const charge = owedButtons()[1]!;
    expect(charge.text()).toBe("Charge Ledyard Bank ••3307");
    expect(charge.find(".bi-bank").exists()).toBe(true);
    expect(paymentsCard().get("p").text()).toBe("No payments yet. Record one, or charge the saved bank account.");
    const started: Charged = {
      reference: "try-0002",
      status: "processing",
      payment: chargedVisa({
        number: "PAY-2026-0002",
        status: "pending",
        method: "bank_account",
        card: "",
        bank: "Ledyard Bank",
        last4: "3307",
        amount: 103869,
        fee: 0,
      }),
    };
    answer(fetchMock, {
      [`GET ${INVOICE}`]: { ...due, clearing: 103869 },
      "GET /admin/invoices/overdue": { count: 0 },
      [KEPT]: kept({ saved: [bankKept] }),
      [CHARGE]: () => json(started, 201),
    });
    const at = chargeAt();
    let shown = once("shown.bs.modal", at);
    await charge.trigger("click");
    await shown;
    let dialog = windows()[at]!;
    await dialog.get<HTMLInputElement>('input[type="checkbox"]').setValue(true);
    let hidden = once("hidden.bs.modal", at);
    await dialog.get("form").trigger("submit");
    await hidden;
    await flushPromises();
    expect(toasts()).toEqual([
      "PAY-2026-0002 started: $1,038.69 from Ledyard Bank ••3307, clearing in a few business days.",
    ]);
    // All it owes is clearing, so nothing more is charged until the bank answers.
    expect(owedButtons().map((b) => b.text())).toEqual(["Record a payment", "Send a reminder"]);
    wrapper!.unmount();
    useToastsStore().items.splice(0);

    await open("/invoices/INV-2026-0004", { [KEPT]: kept() }, charger);
    answer(fetchMock, {
      [`GET ${INVOICE}`]: due,
      "GET /admin/invoices/overdue": { count: 0 },
      [KEPT]: kept(),
      [CHARGE]: () => json({ reference: "try-0003", status: "processing", payment: null }, 201),
    });
    shown = once("shown.bs.modal", chargeAt());
    await owedButtons()[1]!.trigger("click");
    await shown;
    dialog = windows()[chargeAt()]!;
    await dialog.get<HTMLInputElement>('input[type="checkbox"]').setValue(true);
    hidden = once("hidden.bs.modal", chargeAt());
    await dialog.get("form").trigger("submit");
    await hidden;
    await flushPromises();
    expect(toasts()).toEqual([
      "The charge to Visa ••4242 is still going through. The invoice shows the payment once it does.",
    ]);
  });

  it("names the kinds saved when there are several to choose from", async () => {
    await open("/invoices/INV-2026-0004", { [KEPT]: kept({ saved: [visaKept, bankKept] }) }, charger);
    expect(owedButtons()[1]!.text()).toBe("Charge a saved card or bank account");
    expect(owedButtons()[1]!.find(".bi-credit-card").exists()).toBe(true);
    expect(paymentsCard().get("p").text()).toBe("No payments yet. Record one, or charge a saved card or bank account.");
    // The Payments card's offer opens the same window.
    const at = chargeAt();
    const shown = once("shown.bs.modal", at);
    await paymentsCard().findAll("p button")[1]!.trigger("click");
    await shown;
    expect(windows()[at]!.get(".modal-title").text()).toBe("Charge a saved card or bank account");
    expect(windows()[at]!.findAll('input[type="radio"]')).toHaveLength(2);
  });

  it("offers a saved PayPal account while PayPal takes payments, whatever the card provider does, with PayPal's fee", async () => {
    const pal = kept({ saved: [palKept], ready: false, methods: ["card", "paypal", "bank_account"] });
    await open("/invoices/INV-2026-0004", { [KEPT]: pal }, charger);
    expect(owedButtons().map((b) => b.text())).toEqual(["Record a payment", "Charge PayPal", "Send a reminder"]);
    const charge = owedButtons()[1]!;
    expect(charge.find(".bi-paypal").exists()).toBe(true);
    expect(paymentsCard().get("p").text()).toBe("No payments yet. Record one, or charge the saved PayPal account.");

    const at = chargeAt();
    const shown = once("shown.bs.modal", at);
    await charge.trigger("click");
    await shown;
    const dialog = windows()[at]!;
    expect(dialog.get(".modal-title").text()).toBe("Charge PayPal");
    expect(dialog.findAll(".bc-row-line").map((l) => l.text())).toEqual([
      "Invoice balance$1,038.69",
      "PayPal processing fee, 3.5%$36.35",
      "Charged now$1,075.04",
    ]);
    const made: Charged = {
      reference: "try-0003",
      status: "succeeded",
      payment: chargedVisa({
        number: "PAY-2026-0003",
        method: "paypal",
        card: "",
        last4: "",
        provider: "paypal",
        amount: 103869,
        fee: 3635,
      }),
    };
    answer(fetchMock, {
      [`GET ${INVOICE}`]: paidInFull,
      "GET /admin/invoices/overdue": { count: 0 },
      [CHARGE]: () => json(made, 201),
    });
    await dialog.get<HTMLInputElement>('input[type="checkbox"]').setValue(true);
    const hidden = once("hidden.bs.modal", at);
    await dialog.get("form").trigger("submit");
    await flushPromises();
    expect(sent(fetchMock, CHARGE)).toEqual({ invoice: "INV-2026-0004", method: 11, agreed: true });
    await hidden;
    await flushPromises();
    expect(toasts()).toEqual(["PAY-2026-0003 charged: $1,075.04 to PayPal."]);
  });

  it("names a saved PayPal account among the kinds saved", async () => {
    const pal = kept({ saved: [palKept, visaKept], methods: ["card", "paypal", "bank_account"] });
    await open("/invoices/INV-2026-0004", { [KEPT]: pal }, charger);
    expect(owedButtons()[1]!.text()).toBe("Charge a saved card or PayPal account");
    expect(owedButtons()[1]!.find(".bi-credit-card").exists()).toBe(true);
    expect(paymentsCard().get("p").text()).toBe(
      "No payments yet. Record one, or charge a saved card or PayPal account.",
    );
  });

  it("charges what the invoice still asks for, less what bank payments still clearing bring it", async () => {
    await open(
      "/invoices/INV-2026-0004",
      { [`GET ${INVOICE}`]: sentInvoice({ clearing: 50000 }), [KEPT]: kept() },
      charger,
    );
    const at = chargeAt();
    const shown = once("shown.bs.modal", at);
    await owedButtons()[1]!.trigger("click");
    await shown;
    expect(
      windows()
        [at]!.findAll(".bc-row-line")
        .map((l) => l.text()),
    ).toEqual(["Invoice balance$538.69", "Card processing fee, 3%$16.16", "Charged now$554.85"]);
  });

  it.each([
    ["nothing is saved", kept({ saved: [] })],
    ["the payment provider takes no payments", kept({ ready: false })],
    ["the card has expired", kept({ saved: [{ ...visaKept, exp_month: 11, exp_year: 2026 }] })],
    ["Settings › Payments no longer offers bank accounts", kept({ saved: [bankKept], methods: ["card"] })],
    ["only a PayPal account is saved, and PayPal takes no payments", kept({ saved: [palKept], paypal: true })],
    ["the saved cards could not be read", () => json({ error: "Something went wrong.", code: "internal" }, 500)],
  ])("offers nothing to charge when %s", async (_, answered) => {
    await open("/invoices/INV-2026-0004", { [KEPT]: answered }, charger);
    expect(owedButtons().map((b) => b.text())).toEqual(["Record a payment", "Send a reminder"]);
    expect(paymentsCard().get("p").text()).toBe("No payments yet. Record one, or send a reminder.");
    expect(chargeAt()).toBe(-1);
    expect(wrapper!.find(".alert-danger").exists()).toBe(false);
  });

  it("offers to charge only what is saved that the invoice takes", async () => {
    const both = kept({ saved: [visaKept, bankKept] });
    await open(
      "/invoices/INV-2026-0004",
      { [`GET ${INVOICE}`]: sentInvoice({ ways_off: ["bank_account"] }), [KEPT]: both },
      charger,
    );
    expect(owedButtons()[1]!.text()).toBe("Charge Visa ••4242");
    wrapper!.unmount();
    await open(
      "/invoices/INV-2026-0004",
      { [`GET ${INVOICE}`]: sentInvoice({ ways_off: ["card", "bank_account"] }), [KEPT]: both },
      charger,
    );
    expect(owedButtons().map((b) => b.text())).toEqual(["Record a payment", "Send a reminder"]);
  });

  it("reads no saved cards for a role that may not charge them, nor for an invoice owed nothing", async () => {
    await open("/invoices/INV-2026-0004", {}, recorder);
    expect(asked(fetchMock)).toEqual([`GET ${INVOICE}`, CREDIT]);
    wrapper!.unmount();
    fetchMock.mockClear();
    await open("/invoices/INV-2026-0004", { [`GET ${INVOICE}`]: paidInFull }, charger);
    expect(asked(fetchMock)).toEqual([`GET ${INVOICE}`]);
    wrapper!.unmount();
    fetchMock.mockClear();
    await open("/invoices/INV-2026-0004", { [`GET ${INVOICE}`]: voided }, charger);
    expect(asked(fetchMock)).toEqual([`GET ${INVOICE}`]);
  });

  it("offers no saved card that was read only once the invoice had been paid", async () => {
    let give: (r: Response) => void = () => {};
    const late = new Promise<Response>((resolve) => (give = resolve));
    await open("/invoices/INV-2026-0004", { [KEPT]: () => late as unknown as Response }, charger);
    await payInFull();
    give(json(kept()));
    await flushPromises();
    expect(owedButtons().map((b) => b.text())).toEqual([]);
    expect(chargeAt()).toBe(-1);
  });
});

describe("account credit on an invoice", () => {
  const APPLY = "POST /admin/payments/credit";
  // Harbor & Pine Dental's account credit: $150.00, left over from one payment.
  const held: Credit = {
    amount: 15000,
    currency: "USD",
    from: [
      {
        number: "PAY-2026-0012",
        received_on: "2026-11-14",
        credit_note: false,
        issued_on: "",
        reason: "",
        amount: 15000,
      },
    ],
  };
  const creditCard = () =>
    wrapper!.findAll(".card").find((c) => c.find(".card-header h2").exists() && c.get("h2").text() === "Credit");
  const creditAt = () => windows().findIndex((w) => w.get(".modal-title").text() === "Apply account credit");
  // What credit paid of the invoice, as its Payments card and History then list it.
  const fromCredit = paidBy({
    number: "PAY-2026-0012",
    received_on: "2026-11-14",
    amount: 15000,
    from_credit: true,
    applied_on: "2026-12-08",
    applied_by: "Sam Ortiz",
  });
  const creditEntry: HistoryEntry = {
    occurred_at: new Date(2026, 11, 8, 12, 5).toISOString(),
    actor_kind: "staff",
    actor_name: "Sam Ortiz",
    action: "payments.credit_applied",
    details: {
      number: "INV-2026-0004",
      customer: "Harbor & Pine Dental",
      amount: 15000,
      currency: "USD",
      from: [{ number: "PAY-2026-0012", amount: 15000 }],
      paid: false,
      left: 0,
      how: "staff",
    },
  };
  const partCredited: Sent = sentInvoice({
    amount_paid: 15000,
    amount_credit: 15000,
    balance: 88869,
    payments: [fromCredit],
    history: [creditEntry, ...due.history],
  });

  it("shows the customer's credit on its own card, as drawn, and applies it in a window over the invoice", async () => {
    await open("/invoices/INV-2026-0004", { [CREDIT]: held }, recorder);
    // Between what is owed and the payments, as the drawing has it.
    expect(wrapper!.findAll(".card-header h2").map((h) => h.text())).toEqual(["Credit", "Payments", "History"]);
    const card = creditCard()!;
    expect(card.get(".card-body > div").text()).toBe("Account credit$150.00");
    expect(card.get(".card-body > div b").classes()).toContain("bc-money");
    expect(card.get("p").text()).toBe("From PAY-2026-0012.");
    const apply = card.get("button");
    expect(apply.text()).toBe("Apply to this invoice");

    const shown = once("shown.bs.modal", creditAt());
    await apply.trigger("click");
    await shown;
    const at = creditAt();
    const dialog = windows()[at]!;
    expect(dialog.get(".modal-body p").text()).toBe("Harbor & Pine Dental has $150.00 of credit from PAY-2026-0012.");
    expect(dialog.get<HTMLInputElement>(".modal-body input").element.value).toBe("150.00");
    answer(fetchMock, {
      [`GET ${INVOICE}`]: partCredited,
      "GET /admin/invoices/overdue": { count: 0 },
      [CREDIT]: { amount: 0, currency: "USD", from: [] },
      [APPLY]: {
        number: "INV-2026-0004",
        status: "due",
        amount_paid: 15000,
        amount_credit: 15000,
        balance: 88869,
        paid_on: "",
      },
    });
    const hidden = once("hidden.bs.modal", at);
    await dialog.get("form").trigger("submit");
    await flushPromises();
    expect(sent(fetchMock, APPLY)).toEqual({ invoice: "INV-2026-0004", amount: 15000 });
    await hidden;
    await flushPromises();
    expect(toasts()).toEqual(["$150.00 of account credit applied to INV-2026-0004."]);
    // The rail's count, the invoice and the credit are read again.
    expect(asked(fetchMock)).toEqual([
      `GET ${INVOICE}`,
      CREDIT,
      APPLY,
      "GET /admin/invoices/overdue",
      `GET ${INVOICE}`,
      CREDIT,
    ]);
    // With none left, the card is gone; the sheet says what credit paid, the Payments card lists it, on the day it was
    // applied and by whom, and History says so.
    expect(creditCard()).toBeUndefined();
    expect(wrapper!.findAll(".bc-totals dt").map((d) => d.text())).toEqual([
      "Subtotal",
      "Maine sales tax 5.5% on $558.00",
      "Total",
      "Credit applied",
      "Balance due",
    ]);
    expect(paymentsCard().get("li div.small").text()).toBe(
      "Dec 8, 2026 · Account credit from PAY-2026-0012 · applied by Sam Ortiz",
    );
    expect(paymentsCard().get("li a").text()).toBe("$150.00 · PAY-2026-0012");
    expect(history()[0]).toBe("Paid $150.00 from account credit, applied by Sam Ortiz | Today, 12:05 PM");
  });

  it("shows the credit without Apply to a role that may not record payments, and none in another currency", async () => {
    await open("/invoices/INV-2026-0004", { [CREDIT]: held }, biller);
    expect(creditCard()!.get("p").text()).toBe("From PAY-2026-0012.");
    expect(creditCard()!.find("button").exists()).toBe(false);
    wrapper!.unmount();
    fetchMock.mockClear();
    await open("/invoices/INV-2026-0004", { [CREDIT]: { ...held, currency: "EUR" } }, recorder);
    expect(asked(fetchMock)).toEqual([`GET ${INVOICE}`, CREDIT]);
    expect(creditCard()).toBeUndefined();
    wrapper!.unmount();
    fetchMock.mockClear();
    // Nothing is owed on one paid or void, so no credit is read for it.
    await open("/invoices/INV-2026-0004", { [`GET ${INVOICE}`]: paidInFull, [CREDIT]: held }, recorder);
    expect(asked(fetchMock)).toEqual([`GET ${INVOICE}`]);
    expect(creditCard()).toBeUndefined();
  });

  it("says a credit note's credit by why it was given, as drawn, and the numbers of several", async () => {
    // Summit Peak HOA's credit note, kept as their credit; a reason that ends its own sentence is not ended twice.
    const note = {
      number: "CN-2026-0007",
      received_on: "",
      credit_note: true,
      issued_on: "2026-12-02",
      reason: "Community website down Nov 12–14.",
      amount: 15000,
    };
    await open("/invoices/INV-2026-0004", { [CREDIT]: { ...held, from: [note] } }, recorder);
    expect(creditCard()!.get("p").text()).toBe("From CN-2026-0007: Community website down Nov 12–14.");
    wrapper!.unmount();
    await open(
      "/invoices/INV-2026-0004",
      { [CREDIT]: { ...held, amount: 30000, from: [...held.from, { ...note, number: "CN-2026-0008" }] } },
      recorder,
    );
    expect(creditCard()!.get("p").text()).toBe("From PAY-2026-0012 and CN-2026-0008.");
  });

  it("opens Apply on its own when the address asks, once, and leaves the ask be for a role that may not", async () => {
    const shown = new Promise<void>((resolve) =>
      document.body.addEventListener("shown.bs.modal", () => resolve(), { once: true }),
    );
    const router = await open("/invoices/INV-2026-0004?apply=credit#top", { [CREDIT]: held }, recorder);
    await shown;
    await flushPromises();
    const dialog = windows()[creditAt()]!;
    expect(dialog.element.classList).toContain("show");
    // It starts afresh, as it does when Apply is clicked.
    expect(dialog.get<HTMLInputElement>(".modal-body input").element.value).toBe("150.00");
    expect(router.currentRoute.value.fullPath).toBe("/invoices/INV-2026-0004#top");
    wrapper!.unmount();
    const again = await open("/invoices/INV-2026-0004?apply=credit", { [CREDIT]: held }, biller);
    expect(creditCard()!.find("button").exists()).toBe(false);
    expect(again.currentRoute.value.query).toEqual({ apply: "credit" });
  });

  it("shows no credit that was read only once the invoice had been paid", async () => {
    let give: (r: Response) => void = () => {};
    const late = new Promise<Response>((resolve) => (give = resolve));
    await open("/invoices/INV-2026-0004", { [CREDIT]: () => late as unknown as Response }, recorder);
    await payInFull();
    give(json(held));
    await flushPromises();
    expect(wrapper!.get("h1").text()).toBe("INV-2026-0004Paid");
    expect(creditCard()).toBeUndefined();
  });

  it("offers no Apply while what is left is a bank payment still clearing", async () => {
    await open(
      "/invoices/INV-2026-0004",
      { [`GET ${INVOICE}`]: sentInvoice({ clearing: 103869 }), [CREDIT]: held },
      recorder,
    );
    expect(creditCard()!.find("button").exists()).toBe(false);
  });

  it("says an invoice credit paid in full was paid from it, and offers no receipt or refund from it", async () => {
    const creditPaid = sentInvoice({
      status: "paid",
      amount_paid: 103869,
      amount_credit: 103869,
      balance: 0,
      paid_on: "2026-12-08",
      payments: [{ ...fromCredit, amount: 103869 }],
    });
    const refunder: Staff = { ...recorder, permissions: [...recorder.permissions, "payments.refund"] };
    await open("/invoices/INV-2026-0004", { [`GET ${INVOICE}`]: creditPaid }, refunder);
    expect(wrapper!.get(".alert-success").text()).toBe(
      "Paid from account credit on December 8, 2026: $1,038.69, applied by Sam Ortiz.",
    );
    expect(summary().get("p").text()).toBe("Paid Dec 8 from account credit");
    // Its payment's receipt says nothing of this invoice, and that payment is refunded from its own page.
    expect(summary().find(".d-grid").exists()).toBe(false);
  });
});

describe("an invoice autopay could not charge", () => {
  const TRIES = "GET /admin/payments/tries/INV-2026-0004";
  const TRY = "POST /admin/payments/tries/INV-2026-0004";
  const ASK = "POST /admin/payments/tries/INV-2026-0004/card-requests";
  const KEPT = "GET /admin/payments/methods/harbor-pine-dental";
  const FAILING = "GET /admin/subscriptions/failing";
  // A member of Billing, who charges saved cards, asks for new ones and changes how autopay retries.
  const billing: Staff = {
    ...recorder,
    permissions: [...recorder.permissions, "payments.charge", "autopay.turn_on", "settings.read", "settings.payments"],
  };
  const retrying = sentInvoice({ autopay: "retrying" });
  // The invoice once Try now went through: autopay charged the Visa for all of it, its card fee on top.
  const paidByAutopay = sentInvoice({
    status: "paid",
    autopay: "charged",
    amount_paid: 103869,
    balance: 0,
    paid_on: "2026-12-08",
    payments: [
      paidBy({
        number: "PAY-2026-0009",
        method: "card",
        reference: "",
        provider: "stripe",
        card: "visa",
        last4: "4242",
        fee: 3116,
        recorded_by: "",
        autopay: true,
      }),
    ],
  });
  const notice = () => wrapper!.get('[data-test="autopay-notice"]');
  const autopayCard = () => wrapper!.get('[data-test="autopay-card"]');
  const answers = (more: Answers = {}): Answers => ({
    [`GET ${INVOICE}`]: retrying,
    "GET /admin/invoices/overdue": { count: 0 },
    [KEPT]: kept(),
    [TRIES]: retryingAutopay(),
    [FAILING]: { count: 0 },
    ...more,
  });

  it("says why autopay was declined and when it tries again, over its tries, as the drawing has them", async () => {
    await open("/invoices/INV-2026-0004", answers(), billing);
    expect(asked(fetchMock)).toEqual([`GET ${INVOICE}`, KEPT, CREDIT, TRIES]);
    expect(notice().classes()).toEqual(expect.arrayContaining(["alert-danger", "bc-alert-acts"]));
    expect(notice().get(".flex-grow-1").text()).toBe(
      "Autopay was declined twice: Your card has insufficient funds. BillCycle tries again on December 9, 2026, and emailed Dana Whitlock to update the card.",
    );
    expect(notice().get("b").text()).toBe("Autopay was declined twice:");
    expect(notice().get(".bc-alert-act button").text()).toBe("Try now");
    // The summary still offers to charge the card, and the card of tries comes after it.
    expect(owedButtons().map((b) => b.text())).toEqual(["Record a payment", "Charge Visa ••4242", "Send a reminder"]);
    expect(wrapper!.findAll(".card")[1]!.attributes("data-test")).toBe("autopay-card");
    expect(autopayCard().get("h2").text()).toBe("Autopay");
    expect(autopayCard().get(".bc-sub").text()).toBe("Visa ••4242 · expires 08/28");
    expect(
      autopayCard()
        .findAll(".bc-tl li")
        .map((li) => li.text()),
    ).toEqual([
      "Try 3 of 4, on its ownDec 9",
      "Try 2 of 4: declined. Your card has insufficient funds.Yesterday, 7:01 AM",
      "Try 1 of 4: declined. Your card has insufficient funds.Dec 2, 7:01 AM",
    ]);
    expect(
      autopayCard()
        .findAll("button")
        .map((b) => b.text()),
    ).toEqual(["Try now", "Ask for a new card"]);
  });

  it("tries again now from the notice, says what it made, and reads the invoice again, paid by autopay", async () => {
    await open("/invoices/INV-2026-0004", answers(), billing);
    const made: Charged = {
      reference: "try-0009",
      status: "succeeded",
      payment: chargedVisa({ number: "PAY-2026-0009", amount: 103869, fee: 3116 }),
    };
    answer(fetchMock, answers({ [`GET ${INVOICE}`]: paidByAutopay, [TRY]: () => json(made, 201) }));
    await notice().get("button").trigger("click");
    await flushPromises();
    expect(toasts()).toEqual(["PAY-2026-0009 charged: $1,069.85 to Visa ••4242."]);
    expect(asked(fetchMock).slice(4)).toEqual(
      expect.arrayContaining([TRY, FAILING, "GET /admin/invoices/overdue", `GET ${INVOICE}`]),
    );
    // Paid, there are no tries to read again, and nothing to say of them.
    expect(asked(fetchMock).filter((a) => a === TRIES)).toHaveLength(1);
    expect(wrapper!.find('[data-test="autopay-notice"]').exists()).toBe(false);
    expect(wrapper!.find('[data-test="autopay-card"]').exists()).toBe(false);
    // As the drawing says one autopay paid: the alert, with where the receipt went, the box and the Payments card.
    const alert = wrapper!.get(".alert-success");
    expect(alert.text()).toBe(
      "Paid by autopay on December 8, 2026: $1,038.69 and a $31.16 card fee, to Visa ••4242. The receipt went to office@harborpine.example and 2 others.",
    );
    expect(alert.get("b").text()).toBe("Paid by autopay");
    expect(summary().get("p").text()).toBe("Paid Dec 8 by autopay");
    expect(paymentsCard().get("li div.small").text()).toBe("Dec 8, 2026 · Visa ••4242 · autopay");
  });

  it("says an invoice autopay paid from a PayPal account was paid with PayPal, its fee PayPal's", async () => {
    const pal = (fee: number) =>
      sentInvoice({
        ...paidByAutopay,
        payments: [
          paidBy({
            ...paidByAutopay.payments[0]!,
            method: "paypal",
            provider: "paypal",
            card: "",
            last4: "",
            fee,
          }),
        ],
      });
    await open("/invoices/INV-2026-0004", answers({ [`GET ${INVOICE}`]: pal(3635) }), billing);
    expect(wrapper!.get(".alert-success").text()).toBe(
      "Paid by autopay on December 8, 2026: $1,038.69 and a $36.35 PayPal fee, with PayPal. The receipt went to office@harborpine.example and 2 others.",
    );
    wrapper!.unmount();
    await open("/invoices/INV-2026-0004", answers({ [`GET ${INVOICE}`]: pal(0) }), billing);
    expect(wrapper!.get(".alert-success").text()).toBe(
      "Paid by autopay on December 8, 2026: $1,038.69, with PayPal. The receipt went to office@harborpine.example and 2 others.",
    );
  });

  it("says a try declined now on the card, under its tries read again", async () => {
    await open("/invoices/INV-2026-0004", answers(), billing);
    const declined = () =>
      json(
        {
          error: "The bank declined the card: Your card has insufficient funds.",
          code: "payment_failed",
          details: { code: "insufficient_funds", reference: "try-0010" },
        },
        402,
      );
    const three = retryingAutopay({
      tries: [declinedTry(1, 2), declinedTry(2, 7), declinedTry(3, 8, { by: "Sam Ortiz" })],
      next: "2026-12-16",
    });
    answer(fetchMock, answers({ [TRIES]: three, [TRY]: declined }));
    await autopayCard().get("button.btn-primary").trigger("click");
    await flushPromises();
    expect(toasts()).toEqual([]);
    expect(asked(fetchMock).slice(4)).toEqual(
      expect.arrayContaining([TRY, FAILING, "GET /admin/invoices/overdue", `GET ${INVOICE}`, TRIES]),
    );
    expect(autopayCard().get('[role="alert"]').text()).toBe(
      "The bank declined the card: Your card has insufficient funds.",
    );
    expect(autopayCard().findAll(".bc-tl li")[1]!.text()).toContain(
      "Try 3 of 4: declined. Your card has insufficient funds. Tried now by Sam Ortiz.",
    );
    expect(notice().get(".flex-grow-1").text()).toContain("Autopay was declined 3 times:");
    expect(notice().get(".flex-grow-1").text()).toContain("BillCycle tries again on December 16, 2026");
  });

  it("names the one address the receipt of a payment by autopay went to", async () => {
    const one = { ...paidByAutopay, receipt_to: ["office@harborpine.example"] };
    await open("/invoices/INV-2026-0004", answers({ [`GET ${INVOICE}`]: one }), billing);
    expect(wrapper!.get(".alert-success").text()).toMatch(/ The receipt went to office@harborpine\.example\.$/);
  });

  it("shows no tries that were read only once the invoice had been paid", async () => {
    let give: (r: Response) => void = () => {};
    const late = new Promise<Response>((resolve) => (give = resolve));
    await open("/invoices/INV-2026-0004", answers({ [TRIES]: () => late as unknown as Response }), recorder);
    await payInFull();
    give(json(retryingAutopay()));
    await flushPromises();
    expect(wrapper!.get("h1").text()).toBe("INV-2026-0004Paid");
    expect(wrapper!.find('[data-test="autopay-notice"]').exists()).toBe(false);
    expect(wrapper!.find('[data-test="autopay-card"]').exists()).toBe(false);
  });

  it("asks the customer for a new card, and says whom it emailed", async () => {
    await open("/invoices/INV-2026-0004", answers({ [ASK]: () => new Response(null, { status: 204 }) }), billing);
    const ask = autopayCard().findAll("button")[1]!;
    await ask.trigger("click");
    await flushPromises();
    expect(asked(fetchMock)).toContain(ASK);
    expect(toasts()).toEqual(["Dana Whitlock was emailed for a new card."]);
    // History says so, once the invoice is read again.
    expect(asked(fetchMock).slice(-2)).toEqual([`GET ${INVOICE}`, TRIES]);
  });

  it("names the customer where they have named nobody to write to", async () => {
    const unnamed = { contact: "", customer: harborRef };
    await open(
      "/invoices/INV-2026-0004",
      answers({ [TRIES]: retryingAutopay(unnamed), [ASK]: () => new Response(null, { status: 204 }) }),
      billing,
    );
    expect(notice().get(".flex-grow-1").text()).toBe(
      "Autopay was declined twice: Your card has insufficient funds. BillCycle tries again on December 9, 2026, and emailed Harbor & Pine Dental to update the card.",
    );
    await autopayCard().findAll("button")[1]!.trigger("click");
    await flushPromises();
    expect(toasts()).toEqual(["Harbor & Pine Dental was emailed for a new card."]);

    wrapper!.unmount();
    const approve = declinedTry(1, 2, { code: "authentication_required" });
    await open(
      "/invoices/INV-2026-0004",
      answers({
        [`GET ${INVOICE}`]: sentInvoice({ autopay: "kept_due" }),
        [TRIES]: retryingAutopay({ ...unnamed, state: "kept_due", next: "", tries: [approve], asked: false }),
      }),
      billing,
    );
    expect(notice().get(".flex-grow-1").text()).toMatch(/ the invoice stays due for Harbor & Pine Dental to pay\.$/);
  });

  it("says when BillCycle tries again without saying it emailed anybody, and that no try is left", async () => {
    await open("/invoices/INV-2026-0004", answers({ [TRIES]: retryingAutopay({ asked: false }) }), billing);
    expect(notice().get(".flex-grow-1").text()).toBe(
      "Autopay was declined twice: Your card has insufficient funds. BillCycle tries again on December 9, 2026.",
    );

    wrapper!.unmount();
    await open(
      "/invoices/INV-2026-0004",
      answers({ [TRIES]: retryingAutopay({ next: "", tries: [declinedTry(1, 2, { reason: "" })] }) }),
      billing,
    );
    expect(notice().get(".flex-grow-1").text()).toBe("Autopay was declined once: There is no try left to make.");
  });

  it("says it emailed the customer to update the PayPal account autopay could not charge, by its address", async () => {
    const pal = {
      method: "paypal" as const,
      card: "",
      last4: "",
      payer_email: "office@harborpine.example",
      reason: "The instrument presented was declined.",
    };
    await open(
      "/invoices/INV-2026-0004",
      answers({ [TRIES]: retryingAutopay({ tries: [declinedTry(1, 2, pal)], method: palKept }) }),
      billing,
    );
    expect(notice().get(".flex-grow-1").text()).toBe(
      "Autopay was declined once: The instrument presented was declined. BillCycle tries again on December 9, 2026, and emailed Dana Whitlock to update PayPal (office@harborpine.example).",
    );
    expect(
      autopayCard()
        .findAll("button")
        .map((b) => b.text()),
    ).toEqual(["Try now", "Ask to update PayPal"]);
  });

  it.each([
    [
      "kept due, autopay paused",
      "kept_due",
      true,
      "That was the last try, so the invoice stays due, and autopay is paused for Harbor & Pine Dental until they update the card.",
    ],
    ["kept due", "kept_due", false, "That was the last try, so the invoice stays due."],
    [
      "uncollectible, autopay paused",
      "uncollectible",
      true,
      "That was the last try, so the invoice is marked uncollectible, and autopay is paused for Harbor & Pine Dental until they update the card.",
    ],
    ["uncollectible", "uncollectible", false, "That was the last try, so the invoice is marked uncollectible."],
  ] as const)("says what the last try left: %s", async (_, state, paused, said) => {
    const four = [1, 2, 3, 4].map((n) => declinedTry(n, n + 1));
    await open(
      "/invoices/INV-2026-0004",
      answers({
        [`GET ${INVOICE}`]: sentInvoice({ autopay: state }),
        [TRIES]: retryingAutopay({ state, next: "", tries: four, paused, method: paused ? null : visaKept }),
      }),
      billing,
    );
    expect(notice().get(".flex-grow-1").text()).toBe(
      `Autopay was declined 4 times: Your card has insufficient funds. ${said}`,
    );
    // There is no try to make now; a new card can be asked for.
    expect(notice().find("button").exists()).toBe(false);
    expect(
      autopayCard()
        .findAll("button")
        .map((b) => b.text()),
    ).toEqual(["Ask for a new card"]);
  });

  // A payment the bank wanted the customer to approve is said in BillCycle's words, not Stripe's for its developers,
  // and autopay tries the invoice no more: it stays due for the customer to pay.
  it.each([
    [
      true,
      "Autopay was declined once: The bank wants the customer to approve this payment themselves. Autopay can't, so it doesn't try again: the invoice stays due, and Dana Whitlock was emailed its link to pay it.",
    ],
    [
      false,
      "Autopay was declined once: The bank wants the customer to approve this payment themselves. Autopay can't, so it doesn't try again: the invoice stays due for Dana Whitlock to pay.",
    ],
  ])("says a payment the bank wants approved is left to the customer (emailed %s)", async (emailed, said) => {
    const approve = declinedTry(1, 2, {
      code: "authentication_required",
      reason:
        "This payment requires authentication. If the customer is off session, ask them to return to your application and complete the payment.",
    });
    await open(
      "/invoices/INV-2026-0004",
      answers({
        [`GET ${INVOICE}`]: sentInvoice({ autopay: "kept_due" }),
        [TRIES]: retryingAutopay({ state: "kept_due", next: "", tries: [approve], asked: emailed }),
      }),
      billing,
    );
    expect(notice().get(".flex-grow-1").text()).toBe(said);
    expect(notice().find("button").exists()).toBe(false);
    expect(autopayCard().text()).toContain("Try 1 of 4: declined. The bank wants the customer to approve this payment");
    expect(autopayCard().text()).not.toContain("off session");
  });

  it("offers Try now in the notice only to a role that may charge, and reads no tries of an invoice autopay did not try", async () => {
    await open("/invoices/INV-2026-0004", answers(), recorder);
    expect(notice().find("button").exists()).toBe(false);
    expect(autopayCard().findAll("button")).toHaveLength(0);

    for (const state of ["", "waiting", "charged"] as const) {
      wrapper!.unmount();
      fetchMock.mockClear();
      await open("/invoices/INV-2026-0004", answers({ [`GET ${INVOICE}`]: sentInvoice({ autopay: state }) }), billing);
      expect(asked(fetchMock)).not.toContain(TRIES);
      expect(wrapper!.find('[data-test="autopay-card"]').exists()).toBe(false);
    }
  });

  it("shows the tries of one autopay stopped trying without a notice, and nothing when they could not be read", async () => {
    await open(
      "/invoices/INV-2026-0004",
      answers({
        [`GET ${INVOICE}`]: sentInvoice({ autopay: "stopped" }),
        [TRIES]: retryingAutopay({ state: "stopped", next: "" }),
      }),
      billing,
    );
    expect(wrapper!.find('[data-test="autopay-notice"]').exists()).toBe(false);
    expect(autopayCard().get("p.small").text()).toBe(
      "Autopay stopped before its next try, so the invoice is paid by hand.",
    );

    wrapper!.unmount();
    await open(
      "/invoices/INV-2026-0004",
      answers({ [TRIES]: () => json({ error: "Something went wrong.", code: "internal" }, 500) }),
      billing,
    );
    expect(wrapper!.find('[data-test="autopay-notice"]').exists()).toBe(false);
    expect(wrapper!.find('[data-test="autopay-card"]').exists()).toBe(false);
    expect(summary().get(".bc-figure").text()).toBe("$1,038.69");
  });
});
