// SPDX-License-Identifier: Apache-2.0
import { flushPromises, mount, type VueWrapper } from "@vue/test-utils";
import { afterEach, beforeEach, describe, expect, it, vi } from "vitest";
import { createMemoryHistory, createRouter } from "vue-router";

import { answer, asked, sent, type Answers } from "@/__tests__/answer";
import { json, sam } from "@/__tests__/staff";
import type { Count, InUse, Setting, Settings, Value } from "@/features/settings/api";
import InvoicingView from "@/features/settings/InvoicingView.vue";
import { useAdminSessionStore, type Staff } from "@/stores/adminSession";
import { useToastsStore } from "@/stores/toasts";

const fetchMock = vi.fn<typeof fetch>();
beforeEach(() => {
  vi.stubGlobal("fetch", fetchMock);
  // A day is said without its year when it is this year's.
  vi.useFakeTimers({ now: new Date(2026, 11, 8, 12), toFake: ["Date"] });
});
let wrapper: VueWrapper | null = null;
afterEach(() => {
  wrapper?.unmount();
  wrapper = null;
  fetchMock.mockReset();
  vi.unstubAllGlobals();
  vi.useRealTimers();
});

const admin: Staff = { ...sam, permissions: [...sam.permissions, "settings.billing"] };
const viewer: Staff = { ...sam, role: "viewer", permissions: ["settings.read"] };
const alex = { at: "2026-11-02T14:00:00Z", by: "Alex Rivera" };
const now = { at: "2026-12-08T15:00:00Z", by: "Sam Ortiz" };

// setting is a setting at its default, as the server sends it.
const setting = (name: string, value: Value, more: Partial<Setting> = {}): Setting => ({
  name,
  kind: typeof value === "boolean" ? "boolean" : typeof value === "number" ? "integer" : "text",
  value,
  default: value,
  secret: false,
  set: false,
  recent: false,
  choices: null,
  required: false,
  pinned: "",
  changed: null,
  ...more,
});

// settings are Settings › Invoices & quotes as first start leaves them, but for the terms a new customer starts on,
// which Alex Rivera changed to Net 15, with the business in New York's time and 25 customers on Net 15 and 15 on Net 30.
function settings(change: Record<string, Partial<Setting>> = {}, inUse: Partial<InUse> = {}): Settings {
  const invoicing = [
    setting("invoice_format", "INV-{year}-{number}"),
    setting("invoice_digits", 4, { choices: ["1", "2", "3", "4", "5", "6"] }),
    setting("payment_format", "PAY-{year}-{number}"),
    setting("payment_digits", 4, { choices: ["1", "2", "3", "4", "5", "6"] }),
    setting("credit_note_format", "CN-{year}-{number}"),
    setting("credit_note_digits", 4, { choices: ["1", "2", "3", "4", "5", "6"] }),
    setting("quote_format", "QUO-{year}-{number}"),
    setting("quote_digits", 4, { choices: ["1", "2", "3", "4", "5", "6"] }),
    setting("quote_days", 30),
    setting("quote_deposit", 0),
    setting("restart_each_year", true),
    setting("payment_terms", 15, { default: 30, choices: ["0", "7", "15", "30", "45", "60"], changed: alex }),
    setting("invoice_note", ""),
    setting("quote_terms", ""),
    setting("paper_size", "letter", { choices: ["letter", "a4"] }),
    setting("attach_pdf", true),
    setting("pdf_name", "{number} {customer}.pdf"),
    setting("stamps", true),
  ].map((s) => ({ ...s, ...change[s.name] }));
  return {
    sections: [
      {
        name: "general",
        settings: [setting("time_zone", "America/New_York", { default: "UTC", required: true, changed: alex })].map(
          (s) => ({ ...s, ...change[s.name] }),
        ),
      },
      { name: "invoicing", settings: invoicing },
    ],
    health: {},
    debug_ends_at: null,
    in_use: { currencies: {}, languages: {}, terms: { "15": 25, "30": 15 }, ...inUse },
    stripe: { webhook_url: "", events: [], last_event_at: null, wallets: null },
    paypal: { webhook_url: "", events: [], last_event_at: null, payments: 0, ready: false, saving: false, autopay: 0 },
    online: false,
    paying: null,
    expiring: [],
    late_fee_figures: { count: 0, totals: [], example: null },
    pictures: { logo: "", logo_dark: "", icon: "" },
    last_code: null,
    charge_days: { issued: 0, due: 0 },
    bank_autopay: 0,
  };
}

// count is the invoices' count as the server sends it: 435 numbered this year, the next the 436th. The payments' has
// 52 recorded this year, the next the 53rd, and the credit notes' 7 issued, the next the 8th.
const count = (more: Partial<Count> = {}): Count => ({
  kind: "invoice",
  year: 2026,
  next: 436,
  issued: 435,
  skipped: 0,
  raised_at: null,
  raised_by: "",
  ...more,
});

const paymentCount = count({ kind: "payment", next: 53, issued: 52 });
const creditNoteCount = count({ kind: "credit_note", next: 8, issued: 7 });
const quoteCount = count({ kind: "quote", next: 94, issued: 93 });

const SAVE = "PATCH /admin/settings/invoicing";
// CUSTOMERS is the first page of the customer list, of one, which the file name's example is written to: only the
// name of the customer on it is read.
const CUSTOMERS = "GET /admin/customers?limit=1";
const customers = (...names: string[]) => ({ items: names.map((name) => ({ name })), total: names.length });
const answers = (more: Answers = {}): Answers => ({
  "GET /admin/settings": settings(),
  "GET /admin/counters": { items: [count(), quoteCount, creditNoteCount, paymentCount] },
  [CUSTOMERS]: customers("Harbor & Pine Dental"),
  ...more,
});
// saved answers a save with the settings as they then stand.
const saved = (values: Record<string, Value>, inUse: Partial<InUse> = {}) =>
  json({
    changed: Object.keys(values),
    cleared: [],
    settings: settings(
      Object.fromEntries(Object.entries(values).map(([name, value]) => [name, { value, changed: now }])),
      inUse,
    ),
  });

const Blank = { template: "<p>page</p>" };
async function open(more: Answers = {}, me: Staff = admin): Promise<VueWrapper> {
  useAdminSessionStore().me = me;
  answer(fetchMock, answers(more));
  const router = createRouter({
    history: createMemoryHistory(),
    routes: [
      { path: "/settings/general", name: "admin-settings-general", component: Blank },
      { path: "/settings/branding", name: "admin-settings-branding", component: Blank },
      { path: "/settings/invoicing", name: "admin-settings-invoicing", component: InvoicingView },
      { path: "/settings/taxes", name: "admin-settings-taxes", component: Blank },
      { path: "/settings/payments", name: "admin-settings-payments", component: Blank },
      { path: "/settings/autopay", name: "admin-settings-autopay", component: Blank },
      { path: "/settings/late-fees", name: "admin-settings-late-fees", component: Blank },
      { path: "/settings/custom-fields", name: "admin-settings-custom-fields", component: Blank },
      { path: "/settings/portal", name: "admin-settings-portal", component: Blank },
      { path: "/settings/templates", name: "admin-settings-templates", component: Blank },
      { path: "/settings/mail", name: "admin-settings-mail", component: Blank },
      { path: "/settings/signin", name: "admin-settings-signin", component: Blank },
      { path: "/settings/team", name: "admin-settings-team", component: Blank },
      { path: "/settings/roles", name: "admin-settings-roles", component: Blank },
      { path: "/settings/server", name: "admin-settings-server", component: Blank },
    ],
  });
  await router.push("/settings/invoicing");
  wrapper = mount(InvoicingView, { global: { plugins: [router] }, attachTo: document.body });
  await flushPromises();
  return wrapper;
}

// row is the row of a setting, found by its title.
function row(w: VueWrapper, title: string) {
  const found = w.findAll(".bc-set").find((r) => r.get("h3").text() === title);
  if (!found) {
    throw new Error(`no row ${title}`);
  }
  return found;
}
// source is a row's source line as it reads.
const source = (w: VueWrapper, title: string): string =>
  row(w, title)
    .get(".src")
    .findAll(":scope > *")
    .map((part) => part.text())
    .join(" ");
const help = (w: VueWrapper, title: string): string => row(w, title).get("p").text();
// section is a section of the page, found by its title.
function section(w: VueWrapper, title: string) {
  const found = w.findAll("section.card").find((s) => s.get("h2").text() === title);
  if (!found) {
    throw new Error(`no section ${title}`);
  }
  return found;
}
function button(w: VueWrapper, label: string) {
  const found = w.findAll("button").find((b) => b.text() === label);
  if (!found) {
    throw new Error(`no button ${label}`);
  }
  return found;
}
const bar = (w: VueWrapper) => w.get(".bc-savebar .grow").text();
const note = (w: VueWrapper) => w.find(".alert-info[role=note]");
const toasts = () => useToastsStore().items.map((i) => i.message);
async function save(w: VueWrapper): Promise<void> {
  await w.get("form").trigger("submit");
  await flushPromises();
}

// once is when a window next says it has opened or closed: Bootstrap takes a moment over each.
async function once(el: Element, event: "shown.bs.modal" | "hidden.bs.modal"): Promise<void> {
  await new Promise<void>((resolve) => el.addEventListener(event, () => resolve(), { once: true }));
  await flushPromises();
}

describe("Settings › Invoices & quotes", () => {
  it("shows each setting as drawn, saying where its value came from", async () => {
    const w = await open();
    expect(w.get(".bc-sub").text()).toBe(
      "How documents are numbered, the terms they carry, what they say, and the PDF.",
    );
    expect(w.findAll("section.card h2").map((h) => h.text())).toEqual([
      "Numbers",
      "Terms",
      "What documents say",
      "PDF",
    ]);
    expect(section(w, "Numbers").get(".bc-sec-head p").text()).toBe(
      "Each counter counts on its own. {year} is the year the document takes its number, and {number} its place in that year.",
    );

    const number = row(w, "Invoice numbers");
    expect(number.get<HTMLInputElement>("input").element.value).toBe("INV-{year}-{number}");
    expect(number.get("input").classes()).toContain("font-monospace");
    expect(number.get<HTMLSelectElement>("select").element.value).toBe("4");
    expect(number.findAll("option").map((o) => o.text())).toEqual([
      "1 digit",
      "2 digits",
      "3 digits",
      "4 digits",
      "5 digits",
      "6 digits",
    ]);
    expect(number.get(".small.mt-2").text()).toBe("Next: INV-2026-0436");
    expect(number.get(".small.mt-2 b").classes()).toContain("font-monospace");
    expect(source(w, "Invoice numbers")).toBe("Default: INV-{year}-{number}, 4 digits");
    // The credit note number's row and the payment number's are under the invoice number's, in the drawing's order,
    // each as its form and digits with the next under them.
    expect(
      section(w, "Numbers")
        .findAll(".bc-set h3")
        .map((h) => h.text())
        .slice(0, 4),
    ).toEqual(["Invoice numbers", "Quote numbers", "Credit note numbers", "Payment numbers"]);
    const quote = row(w, "Quote numbers");
    expect(quote.get<HTMLInputElement>("input").element.value).toBe("QUO-{year}-{number}");
    expect(quote.get("input").attributes("aria-label")).toBe("Quote numbers, form");
    expect(quote.get<HTMLSelectElement>("select").element.value).toBe("4");
    expect(quote.get(".small.mt-2").text()).toBe("Next: QUO-2026-0094");
    expect(source(w, "Quote numbers")).toBe("Default: QUO-{year}-{number}, 4 digits");
    const creditNote = row(w, "Credit note numbers");
    expect(creditNote.get<HTMLInputElement>("input").element.value).toBe("CN-{year}-{number}");
    expect(creditNote.get("input").attributes("aria-label")).toBe("Credit note numbers, form");
    expect(creditNote.get<HTMLSelectElement>("select").element.value).toBe("4");
    expect(creditNote.get(".small.mt-2").text()).toBe("Next: CN-2026-0008");
    expect(source(w, "Credit note numbers")).toBe("Default: CN-{year}-{number}, 4 digits");
    const payment = row(w, "Payment numbers");
    expect(payment.get<HTMLInputElement>("input").element.value).toBe("PAY-{year}-{number}");
    expect(payment.get("input").attributes("aria-label")).toBe("Payment numbers, form");
    expect(payment.get<HTMLSelectElement>("select").element.value).toBe("4");
    expect(payment.get(".small.mt-2").text()).toBe("Next: PAY-2026-0053");
    expect(help(w, "Payment numbers")).toBe("Each receipt has the same number, as RCT-2026-0053.");
    expect(source(w, "Payment numbers")).toBe("Default: PAY-{year}-{number}, 4 digits");

    expect(help(w, "Start again each year")).toBe("On January 1, Eastern time, each counter starts again at 1.");
    expect(row(w, "Start again each year").get<HTMLInputElement>("input").element.checked).toBe(true);
    expect(source(w, "Start again each year")).toBe("Default: on");
    expect(row(w, "Next invoice number").get(".font-monospace").text()).toBe("INV-2026-0436");
    expect(help(w, "Next invoice number")).toBe("Can go up, never down, so no number is ever used twice.");
    expect(source(w, "Next invoice number")).toBe("Default: the next in order");
    expect(row(w, "No gaps").text()).toContain("Always on");
    expect(source(w, "No gaps")).toBe("435 invoices numbered this year, none missing");
    expect(note(w).exists()).toBe(false);

    const terms = row(w, "Payment terms").get<HTMLSelectElement>("select");
    expect(terms.element.value).toBe("15");
    expect(terms.findAll("option").map((o) => o.text())).toEqual([
      "Due on receipt",
      "Net 7",
      "Net 15",
      "Net 30",
      "Net 45",
      "Net 60",
    ]);
    expect(help(w, "Payment terms")).toBe(
      "Where a new customer starts. A customer’s own terms win: 25 are on Net 15 and 15 on Net 30.",
    );
    expect(source(w, "Payment terms")).toBe("Changed by Alex Rivera, Nov 2 · default Net 30 Reset");
    // How long a quote is good for is the terms' last row, as drawn: its days, typed, with the word after them.
    const days = row(w, "Quotes are good for");
    expect(days.get<HTMLInputElement>("input").element.value).toBe("30");
    expect(days.get("input").attributes("aria-label")).toBe("Days a quote is good for");
    expect(days.get(".input-group-text").text()).toBe("days");
    expect(help(w, "Quotes are good for")).toBe(
      "After that a quote is Expired, and cannot be approved until it is sent again.",
    );
    expect(source(w, "Quotes are good for")).toBe("Default: 30 days");

    expect(row(w, "Note on invoices").get<HTMLTextAreaElement>("textarea").element.value).toBe("");
    expect(help(w, "Note on invoices")).toBe("At the foot of every invoice. A subscription can add its own.");
    expect(source(w, "Note on invoices")).toBe("Default: none");
    const papers = row(w, "Paper").findAll("button");
    expect(papers.map((b) => [b.text(), b.attributes("aria-pressed"), b.classes("active")])).toEqual([
      ["Letter", "true", true],
      ["A4", "false", false],
    ]);
    expect(source(w, "Paper")).toBe("Default: Letter");
    expect(help(w, "Attach the PDF to emails")).toBe("The email links to the invoice either way.");
    expect(source(w, "Attach the PDF to emails")).toBe("Default: on");
    expect(row(w, "File name").get<HTMLInputElement>("input").element.value).toBe("{number} {customer}.pdf");
    expect(help(w, "File name")).toBe("As INV-2026-0436 Harbor & Pine Dental.pdf");
    expect(source(w, "File name")).toBe("Default: {number} {customer}.pdf");
    expect(help(w, "Stamps")).toBe("Overdue and Void, pressed beside who the bill is to, as on screen.");
    expect(source(w, "Stamps")).toBe("Default: on");

    expect(bar(w)).toBe("Every change here is saved when you press Save, and logged under Activity.");
    expect(w.get<HTMLButtonElement>('button[type="submit"]').element.disabled).toBe(true);
    // Invoices & quotes is the first of Billing in the side nav, after Business's General and Branding, and before
    // Taxes, Payments, Autopay & retries and Late fees; Custom fields, Customer portal and Email templates are
    // Customers'.
    expect(w.findAll(".bc-sidenav a").map((a) => a.text())).toEqual([
      "General",
      "Branding",
      "Invoices & quotes",
      "Taxes",
      "Payments",
      "Autopay & retries",
      "Late fees",
      "Custom fields",
      "Customer portal",
      "Email templates",
      "Sending mail",
      "Staff sign-in",
      "Team",
      "Roles",
      "Server",
    ]);
  });

  it("writes the next number in the form as it is typed, and saves the form and its digits as one change", async () => {
    const w = await open({
      [SAVE]: () => saved({ invoice_format: "{year}-{number}", invoice_digits: 5 }),
    });
    const number = row(w, "Invoice numbers");
    await number.get("input").setValue("{year}-{number}");
    await number.get("select").setValue("5");
    expect(number.get(".small.mt-2").text()).toBe("Next: 2026-00436");
    expect(note(w).text()).toBe(
      "Invoices already sent keep their numbers. The new form starts with the next one, 2026-00436.",
    );
    expect(source(w, "Invoice numbers")).toBe("Not saved yet · was INV-{year}-{number}, 4 digits");
    expect(bar(w)).toBe("1 unsaved change · numbers already sent stay as they are");
    // The next invoice takes the number the saved form gives until the new one is saved.
    expect(row(w, "Next invoice number").get(".font-monospace").text()).toBe("INV-2026-0436");

    await save(w);
    expect(sent(fetchMock, SAVE)).toEqual({ invoice_format: "{year}-{number}", invoice_digits: 5 });
    expect(toasts()).toEqual(["Saved."]);
    expect(row(w, "Next invoice number").get(".font-monospace").text()).toBe("2026-00436");
    expect(source(w, "Invoice numbers")).toBe(
      "Changed by Sam Ortiz, Dec 8 · default INV-{year}-{number}, 4 digits Reset",
    );
    expect(note(w).exists()).toBe(false);
    // The count is read again as the settings now are.
    expect(asked(fetchMock).filter((a) => a === "GET /admin/counters")).toHaveLength(2);

    // Reset puts both defaults back, as a change to save.
    await row(w, "Invoice numbers").get(".src button").trigger("click");
    expect(row(w, "Invoice numbers").get<HTMLInputElement>("input").element.value).toBe("INV-{year}-{number}");
    expect(row(w, "Invoice numbers").get<HTMLSelectElement>("select").element.value).toBe("4");
    expect(bar(w)).toBe("1 unsaved change · numbers already sent stay as they are");
  });

  it("writes the next payment number as its form is typed, and saves its form and digits as one change of their own", async () => {
    const w = await open({
      [SAVE]: () => saved({ payment_format: "P{year}-{number}", payment_digits: 5 }),
    });
    const payment = row(w, "Payment numbers");
    await payment.get("input").setValue("P{year}-{number}");
    await payment.get("select").setValue("5");
    expect(payment.get(".small.mt-2").text()).toBe("Next: P2026-00053");
    // The receipt shares the number of a payment of any form.
    expect(help(w, "Payment numbers")).toBe("Each receipt has the same number, as RCT-P2026-00053.");
    expect(note(w).text()).toBe(
      "Payments already recorded keep their numbers. The new form starts with the next one, P2026-00053.",
    );
    expect(source(w, "Payment numbers")).toBe("Not saved yet · was PAY-{year}-{number}, 4 digits");
    expect(bar(w)).toBe("1 unsaved change · numbers already sent stay as they are");
    // The invoice number is a row of its own, so changing it too is a second change, and putting it back undoes it.
    await row(w, "Invoice numbers").get("input").setValue("{year}-{number}");
    expect(bar(w)).toBe("2 unsaved changes · numbers already sent stay as they are");
    await row(w, "Invoice numbers").get("input").setValue("INV-{year}-{number}");
    expect(bar(w)).toBe("1 unsaved change · numbers already sent stay as they are");

    await save(w);
    expect(sent(fetchMock, SAVE)).toEqual({ payment_format: "P{year}-{number}", payment_digits: 5 });
    expect(source(w, "Payment numbers")).toBe(
      "Changed by Sam Ortiz, Dec 8 · default PAY-{year}-{number}, 4 digits Reset",
    );
    expect(note(w).exists()).toBe(false);

    // Reset puts both of the payment number's defaults back, and leaves the invoice number alone.
    await row(w, "Payment numbers").get(".src button").trigger("click");
    expect(row(w, "Payment numbers").get<HTMLInputElement>("input").element.value).toBe("PAY-{year}-{number}");
    expect(row(w, "Payment numbers").get<HTMLSelectElement>("select").element.value).toBe("4");
    expect(row(w, "Invoice numbers").get<HTMLInputElement>("input").element.value).toBe("INV-{year}-{number}");
    expect(bar(w)).toBe("1 unsaved change · numbers already sent stay as they are");
  });

  it("writes the next credit note number as its form is typed, and saves its form and digits as one change of their own", async () => {
    const w = await open({
      [SAVE]: () => saved({ credit_note_format: "CR-{year}-{number}", credit_note_digits: 3 }),
    });
    const creditNote = row(w, "Credit note numbers");
    await creditNote.get("input").setValue("CR-{year}-{number}");
    await creditNote.get("select").setValue("3");
    expect(creditNote.get(".small.mt-2").text()).toBe("Next: CR-2026-008");
    expect(note(w).text()).toBe(
      "Credit notes already issued keep their numbers. The new form starts with the next one, CR-2026-008.",
    );
    expect(source(w, "Credit note numbers")).toBe("Not saved yet · was CN-{year}-{number}, 4 digits");
    expect(bar(w)).toBe("1 unsaved change · numbers already sent stay as they are");
    // The payment number is a row of its own, so changing it too is a second change.
    await row(w, "Payment numbers").get("input").setValue("P-{year}-{number}");
    expect(bar(w)).toBe("2 unsaved changes · numbers already sent stay as they are");
    await row(w, "Payment numbers").get("input").setValue("PAY-{year}-{number}");

    await save(w);
    expect(sent(fetchMock, SAVE)).toEqual({ credit_note_format: "CR-{year}-{number}", credit_note_digits: 3 });
    expect(source(w, "Credit note numbers")).toBe(
      "Changed by Sam Ortiz, Dec 8 · default CN-{year}-{number}, 4 digits Reset",
    );
    expect(note(w).exists()).toBe(false);

    // Reset puts both of the credit note number's defaults back, and leaves the others alone.
    await row(w, "Credit note numbers").get(".src button").trigger("click");
    expect(row(w, "Credit note numbers").get<HTMLInputElement>("input").element.value).toBe("CN-{year}-{number}");
    expect(row(w, "Credit note numbers").get<HTMLSelectElement>("select").element.value).toBe("4");
    expect(row(w, "Payment numbers").get<HTMLInputElement>("input").element.value).toBe("PAY-{year}-{number}");
    expect(bar(w)).toBe("1 unsaved change · numbers already sent stay as they are");
  });

  it("says a new credit note form starts with the next one without naming it while the count is unknown", async () => {
    const w = await open({ "GET /admin/counters": { items: [count(), paymentCount] } });
    const creditNote = row(w, "Credit note numbers");
    expect(creditNote.find(".small.mt-2").exists()).toBe(false);
    await creditNote.get("input").setValue("CR-{year}-{number}");
    expect(note(w).text()).toBe(
      "Credit notes already issued keep their numbers. The new form starts with the next one.",
    );
  });

  it("marks the credit note number's row when a refusal names its form or its digits", async () => {
    const w = await open({
      [SAVE]: () =>
        json(
          {
            error: "The credit note number must have {number} in it, once.",
            code: "validation_failed",
            details: { setting: "credit_note_format" },
          },
          422,
        ),
    });
    await row(w, "Credit note numbers").get("input").setValue("CN-{year}");
    await save(w);
    expect(row(w, "Credit note numbers").get(".invalid-feedback").text()).toBe(
      "The credit note number must have {number} in it, once.",
    );
    expect(row(w, "Credit note numbers").get("input").classes()).toContain("is-invalid");
    expect(row(w, "Payment numbers").find(".invalid-feedback").exists()).toBe(false);
  });

  it("writes the next quote number as its form is typed, and saves its form and digits as one change of their own", async () => {
    const w = await open({
      [SAVE]: () => saved({ quote_format: "Q-{year}-{number}", quote_digits: 5 }),
    });
    const quote = row(w, "Quote numbers");
    await quote.get("input").setValue("Q-{year}-{number}");
    await quote.get("select").setValue("5");
    expect(quote.get(".small.mt-2").text()).toBe("Next: Q-2026-00094");
    expect(note(w).text()).toBe(
      "Quotes already saved keep their numbers. The new form starts with the next one, Q-2026-00094.",
    );
    expect(source(w, "Quote numbers")).toBe("Not saved yet · was QUO-{year}-{number}, 4 digits");
    expect(bar(w)).toBe("1 unsaved change · numbers already sent stay as they are");

    await save(w);
    expect(sent(fetchMock, SAVE)).toEqual({ quote_format: "Q-{year}-{number}", quote_digits: 5 });
    expect(source(w, "Quote numbers")).toBe(
      "Changed by Sam Ortiz, Dec 8 · default QUO-{year}-{number}, 4 digits Reset",
    );
    expect(note(w).exists()).toBe(false);

    // Reset puts both of the quote number's defaults back.
    await row(w, "Quote numbers").get(".src button").trigger("click");
    expect(row(w, "Quote numbers").get<HTMLInputElement>("input").element.value).toBe("QUO-{year}-{number}");
    expect(row(w, "Quote numbers").get<HTMLSelectElement>("select").element.value).toBe("4");
  });

  it("says a new quote form starts with the next one without naming it while the count is unknown", async () => {
    const w = await open({ "GET /admin/counters": { items: [count(), paymentCount] } });
    const quote = row(w, "Quote numbers");
    expect(quote.find(".small.mt-2").exists()).toBe(false);
    await quote.get("input").setValue("Q-{year}-{number}");
    expect(note(w).text()).toBe("Quotes already saved keep their numbers. The new form starts with the next one.");
  });

  it("saves the days a quote is good for as a number, and leaves the server to refuse what is not one", async () => {
    const w = await open({
      [SAVE]: () =>
        json(
          {
            error: "The days a quote is good for must be a whole number from 1 to 365.",
            code: "validation_failed",
            details: { setting: "quote_days" },
          },
          422,
        ),
    });
    const days = row(w, "Quotes are good for");
    await days.get("input").setValue("4 weeks");
    expect(source(w, "Quotes are good for")).toBe("Not saved yet · was 30 days");
    expect(bar(w)).toBe("1 unsaved change");
    await save(w);
    expect(sent(fetchMock, SAVE)).toEqual({ quote_days: "4 weeks" });
    expect(row(w, "Quotes are good for").get(".invalid-feedback").text()).toBe(
      "The days a quote is good for must be a whole number from 1 to 365.",
    );
    expect(row(w, "Quotes are good for").get("input").classes()).toContain("is-invalid");

    answer(fetchMock, answers({ [SAVE]: () => saved({ quote_days: 45 }) }));
    await row(w, "Quotes are good for").get("input").setValue("45");
    await save(w);
    expect(sent(fetchMock, SAVE)).toEqual({ quote_days: 45 });
    expect(source(w, "Quotes are good for")).toBe("Changed by Sam Ortiz, Dec 8 · default 30 days Reset");
  });

  it("starts a new quote with no deposit, and saves the one typed as a number", async () => {
    const w = await open({ [SAVE]: () => saved({ quote_deposit: 25 }) });
    expect(help(w, "Deposit on a new quote")).toBe("Where a new quote starts. Each quote can ask for its own.");
    expect(row(w, "Deposit on a new quote").get<HTMLInputElement>("input").element.value).toBe("0");
    expect(row(w, "Deposit on a new quote").get(".input-group-text").text()).toBe("%");
    expect(source(w, "Deposit on a new quote")).toBe("Default: none");
    await row(w, "Deposit on a new quote").get("input").setValue("25 %");
    expect(source(w, "Deposit on a new quote")).toBe("Not saved yet · was none");
    await save(w);
    expect(sent(fetchMock, SAVE)).toEqual({ quote_deposit: 25 });
    expect(source(w, "Deposit on a new quote")).toBe("Changed by Sam Ortiz, Dec 8 · default none Reset");
    // What is no number is sent as it was typed, for the server to refuse.
    await row(w, "Deposit on a new quote").get("input").setValue("a quarter");
    await save(w);
    expect(sent(fetchMock, SAVE)).toEqual({ quote_deposit: "a quarter" });
  });

  it("shows BillCycle's terms on quotes until others are typed, and keeps BillCycle's when they are typed again", async () => {
    const own = "Approving this quote accepts the work and the prices above. What approving starts is listed with it.";
    const ours = "Work starts within ten business days.\n\nEquipment stays ours until it is paid for.";
    const w = await open({ [SAVE]: () => saved({ quote_terms: ours }) });
    expect(help(w, "Terms on quotes")).toBe("Shown above Approve, and agreed to with the customer's typed name.");
    const box = row(w, "Terms on quotes").get<HTMLTextAreaElement>("textarea");
    expect(box.element.value).toBe(own);
    expect(source(w, "Terms on quotes")).toBe("Default: BillCycle's wording");
    await box.setValue(ours);
    expect(source(w, "Terms on quotes")).toBe("Not saved yet · was BillCycle's wording");
    await box.setValue(`${own} `);
    expect(source(w, "Terms on quotes")).toBe("Default: BillCycle's wording");
    await box.setValue(ours);
    await save(w);
    expect(sent(fetchMock, SAVE)).toEqual({ quote_terms: ours });
    expect(source(w, "Terms on quotes")).toBe("Changed by Sam Ortiz, Dec 8 · default BillCycle's wording Reset");
  });

  // How to pay is what an invoice sent now says, word for word, as the sheet and the PDF say it: changed on Payments and
  // General, it is shown here only, with where it comes from.
  it("shows how an invoice sent now says to pay it, as Payments and General have it", async () => {
    const business = (address: string, legalName: string) => [
      setting("time_zone", "America/New_York"),
      setting("business_name", "Fjord Works"),
      setting("legal_name", legalName),
      setting("address", address),
      setting("currency", "USD"),
    ];
    const withPaying = (paying: Settings["paying"], general = business("12 Church Street", "Fjord Works LLC")) => {
      const s = settings();
      return { ...s, paying, sections: [{ name: "general", settings: general }, s.sections[1]!] };
    };
    const paying = {
      site: "billing.fjordworks.example",
      methods: ["card", "paypal", "bank_account"],
      fee_percent: 3,
      fee_fixed: 0,
      paypal_fee_percent: 3.5,
      paypal_fee_fixed: 0,
      online_only: false,
    };
    let w = await open({ "GET /admin/settings": withPaying(paying) });
    expect(help(w, "How to pay")).toBe("Written from Payments and General, so it always matches what is offered.");
    expect(row(w, "How to pay").get("[data-test=how-to-pay]").text()).toBe(
      "Pay online at billing.fjordworks.example: card (a 3% processing fee is added), PayPal (a 3.5% fee) or bank " +
        "account (no fee). Checks to Fjord Works LLC, at the address above.",
    );
    expect(source(w, "How to pay")).toBe("Follows Payments");
    expect(row(w, "How to pay").findAll("input, textarea, select, button")).toHaveLength(0);
    // Checks go to the business by its own name when it has no legal one.
    w.unmount();
    w = await open({ "GET /admin/settings": withPaying(null, business("12 Church Street", "")) });
    expect(row(w, "How to pay").get("[data-test=how-to-pay]").text()).toBe(
      "Checks to Fjord Works, at the address above.",
    );
    // With nothing to say, it says when it will say something.
    w.unmount();
    w = await open({ "GET /admin/settings": withPaying(null, business("", "")) });
    expect(row(w, "How to pay").get("[data-test=how-to-pay]").text()).toBe(
      "Nothing, until a way to pay online is offered or the business has an address for checks.",
    );
  });

  it("says a new payment form starts with the next one without naming it while the payments' count is unknown", async () => {
    const w = await open({ "GET /admin/counters": { items: [count()] } });
    const payment = row(w, "Payment numbers");
    expect(payment.find(".small.mt-2").exists()).toBe(false);
    expect(help(w, "Payment numbers")).toBe("Each receipt has the same number.");
    await payment.get("input").setValue("P-{year}-{number}");
    expect(note(w).text()).toBe("Payments already recorded keep their numbers. The new form starts with the next one.");
  });

  it("marks the payment number's row when a refusal names its form or its digits", async () => {
    const w = await open({
      [SAVE]: () =>
        json(
          {
            error: "The payment number must have {number} in it, once.",
            code: "validation_failed",
            details: { setting: "payment_digits" },
          },
          422,
        ),
    });
    await row(w, "Payment numbers").get("input").setValue("PAY-{year}");
    await save(w);
    expect(row(w, "Payment numbers").get(".invalid-feedback").text()).toBe(
      "The payment number must have {number} in it, once.",
    );
    expect(row(w, "Payment numbers").get("select").classes()).toContain("is-invalid");
    expect(row(w, "Invoice numbers").find(".invalid-feedback").exists()).toBe(false);
  });

  it("says when a year starts by the business's time zone, and a number's place in the count when years run on", async () => {
    const w = await open({
      "GET /admin/settings": settings({ time_zone: { value: "Europe/Paris" } }),
    });
    expect(help(w, "Start again each year")).toBe(
      "On January 1 in the Europe/Paris time zone, each counter starts again at 1.",
    );
    await row(w, "Start again each year").get("input").setValue(false);
    expect(section(w, "Numbers").get(".bc-sec-head p").text()).toBe(
      "Each counter counts on its own. {year} is the year the document takes its number, and {number} its place in the count.",
    );
    expect(source(w, "Start again each year")).toBe("Not saved yet · was on");
    expect(bar(w)).toBe("1 unsaved change · numbers already sent stay as they are");
  });

  it("says how many customers are on each terms, in the order they are offered, and nothing without customers", async () => {
    let w = await open({ "GET /admin/settings": settings({}, { terms: {} }) });
    expect(help(w, "Payment terms")).toBe("Where a new customer starts. A customer’s own terms win.");
    w.unmount();

    w = await open({ "GET /admin/settings": settings({}, { terms: { "30": 1 } }) });
    expect(help(w, "Payment terms")).toBe("Where a new customer starts. A customer’s own terms win: 1 is on Net 30.");
    w.unmount();

    // Terms brought in from elsewhere come after those offered.
    w = await open({
      "GET /admin/settings": settings({}, { terms: { "120": 4, "90": 1, "45": 3, "0": 2, "7": 0 } }),
      [SAVE]: () => saved({ payment_terms: 30 }, { terms: { "120": 4, "90": 1, "45": 3, "0": 2 } }),
    });
    expect(help(w, "Payment terms")).toBe(
      "Where a new customer starts. A customer’s own terms win: 2 are on Due on receipt, 3 on Net 45, 1 on Net 90, " +
        "and 4 on Net 120.",
    );
    await row(w, "Payment terms").get("select").setValue("30");
    expect(source(w, "Payment terms")).toBe("Not saved yet · was Net 15");
    expect(bar(w)).toBe("1 unsaved change");
    await save(w);
    expect(sent(fetchMock, SAVE)).toEqual({ payment_terms: 30 });
    expect(source(w, "Payment terms")).toBe("Changed by Sam Ortiz, Dec 8 · default Net 30 Reset");
  });

  it("saves the note, the paper, the attachment, the file name and the stamps together", async () => {
    const values = {
      invoice_note: "Thank you for your business.\nQuestions: billing@harborpine.example",
      paper_size: "a4",
      attach_pdf: false,
      pdf_name: "{number}.pdf",
      stamps: false,
    };
    const w = await open({ [SAVE]: () => saved(values) });
    await row(w, "Note on invoices").get("textarea").setValue(values.invoice_note);
    await button(w, "A4").trigger("click");
    expect(
      row(w, "Paper")
        .findAll("button")
        .map((b) => b.attributes("aria-pressed")),
    ).toEqual(["false", "true"]);
    expect(source(w, "Paper")).toBe("Not saved yet · was Letter");
    await row(w, "Attach the PDF to emails").get("input").setValue(false);
    await row(w, "File name").get("input").setValue("{number}.pdf");
    await row(w, "Stamps").get("input").setValue(false);
    expect(source(w, "Stamps")).toBe("Not saved yet · was on");
    expect(bar(w)).toBe("5 unsaved changes");
    await save(w);
    expect(sent(fetchMock, SAVE)).toEqual(values);
    // The note's lines are said as one, and Reset takes it back to none.
    expect(source(w, "Note on invoices")).toBe("Changed by Sam Ortiz, Dec 8 · default none Reset");
    await row(w, "Note on invoices").get(".src button").trigger("click");
    expect(source(w, "Note on invoices")).toBe(
      "Not saved yet · was Thank you for your business. Questions: billing@harborpine.example",
    );
    expect(row(w, "Paper").find(".src").text()).toContain("Changed by Sam Ortiz");
  });

  it("puts each row back to its default with Reset, as changes to save", async () => {
    const values = {
      restart_each_year: false,
      payment_terms: 15,
      quote_days: 45,
      quote_deposit: 25,
      quote_terms: "Work starts within ten business days.",
      paper_size: "a4",
      attach_pdf: false,
      pdf_name: "{number}.pdf",
      stamps: false,
    };
    const w = await open({
      "GET /admin/settings": settings(
        Object.fromEntries(Object.entries(values).map(([name, value]) => [name, { value, changed: alex }])),
      ),
      [SAVE]: () => saved({}),
    });
    for (const title of [
      "Start again each year",
      "Payment terms",
      "Quotes are good for",
      "Deposit on a new quote",
      "Terms on quotes",
      "Paper",
      "Attach the PDF to emails",
      "File name",
      "Stamps",
    ]) {
      await row(w, title).get(".src button").trigger("click");
      expect(source(w, title), title).toMatch(/^Not saved yet · was /);
    }
    expect(bar(w)).toBe("9 unsaved changes · numbers already sent stay as they are");
    await save(w);
    expect(sent(fetchMock, SAVE)).toEqual({
      restart_each_year: true,
      payment_terms: 30,
      quote_days: 30,
      quote_deposit: 0,
      quote_terms: "",
      paper_size: "letter",
      attach_pdf: true,
      pdf_name: "{number} {customer}.pdf",
      stamps: true,
    });
  });

  it("sends nothing while nothing is changed", async () => {
    const w = await open();
    await save(w);
    expect(asked(fetchMock)).not.toContain(SAVE);
    expect(toasts()).toEqual([]);
  });

  it("marks the row a refusal names, and says one it has no row for above the bar", async () => {
    const refusal = (setting: string, error: string) => () =>
      json({ error, code: "validation_failed", details: { setting } }, 422);
    const w = await open({
      [SAVE]: refusal("invoice_format", "The invoice number must have {number} in it, once."),
    });
    await row(w, "Invoice numbers").get("input").setValue("INV-{year}");
    await save(w);
    expect(row(w, "Invoice numbers").get(".invalid-feedback").text()).toBe(
      "The invoice number must have {number} in it, once.",
    );
    expect(row(w, "Invoice numbers").get("input").classes()).toContain("is-invalid");
    expect(w.find(".alert-danger").exists()).toBe(false);

    answer(fetchMock, answers({ [SAVE]: refusal("estimate_format", "That is not a setting.") }));
    await save(w);
    expect(w.get(".alert-danger").text()).toBe("That is not a setting.");
    expect(toasts()).toEqual([]);
  });
});

describe("the count invoices are numbered by", () => {
  it("says when no invoice has been numbered this year, and one", async () => {
    let w = await open({ "GET /admin/counters": { items: [count({ next: 1, issued: 0 })] } });
    expect(source(w, "No gaps")).toBe("No invoices numbered yet this year");
    expect(row(w, "Next invoice number").get(".font-monospace").text()).toBe("INV-2026-0001");
    w.unmount();
    w = await open({ "GET /admin/counters": { items: [count({ next: 2, issued: 1 })] } });
    expect(source(w, "No gaps")).toBe("1 invoice numbered this year, none missing");
  });

  it("raises the next number in its window, then says who raised it and what was skipped", async () => {
    const raised = count({ next: 500, skipped: 64, raised_at: now.at, raised_by: "Sam Ortiz" });
    const w = await open({ "PUT /admin/counters/invoice": raised });
    const win = document.body.querySelector<HTMLElement>(".modal")!;
    const shown = once(win, "shown.bs.modal");
    await button(w, "Raise it").trigger("click");
    await shown;
    expect(win.querySelector(".modal-title")!.textContent).toBe("Raise the next invoice number");
    const field = win.querySelector<HTMLInputElement>("input")!;
    field.value = "500";
    field.dispatchEvent(new Event("input"));
    const hidden = once(win, "hidden.bs.modal");
    win.querySelector("form")!.dispatchEvent(new Event("submit"));
    await flushPromises();
    await hidden;
    expect(sent(fetchMock, "PUT /admin/counters/invoice")).toEqual({ next: 500 });
    expect(row(w, "Next invoice number").get(".font-monospace").text()).toBe("INV-2026-0500");
    expect(source(w, "Next invoice number")).toBe("Raised by Sam Ortiz, Dec 8");
    expect(source(w, "No gaps")).toBe("435 invoices numbered this year, none missing · 64 skipped");
    expect(row(w, "Invoice numbers").get(".small.mt-2").text()).toBe("Next: INV-2026-0500");
    expect(toasts()).toEqual(["The next invoice is now INV-2026-0500."]);
  });

  it("says why the count could not be read, and shows the settings without it", async () => {
    const w = await open({ "GET /admin/counters": () => json({ error: "The database is not answering." }, 503) });
    expect(w.get(".alert-danger").text()).toBe("The database is not answering.");
    expect(row(w, "Invoice numbers").find(".small.mt-2").exists()).toBe(false);
    expect(row(w, "Next invoice number").find(".font-monospace").exists()).toBe(false);
    expect(button(w, "Raise it").attributes("disabled")).toBeDefined();
    expect(row(w, "No gaps").find(".src").exists()).toBe(false);
    expect(w.findAll("section.card")).toHaveLength(4);
    // A form changed without a count to write its next number with still says what saving it leaves alone.
    await row(w, "Invoice numbers").get("input").setValue("{year}-{number}");
    expect(note(w).text()).toBe("Invoices already sent keep their numbers. The new form starts with the next one.");
    // Nor is there a number for the file name's example, so its help says what the names stand for.
    expect(help(w, "File name")).toBe(
      "{number} is the invoice’s number, and {customer} the name of the customer it is to.",
    );
  });

  it("writes the file name's example as the forms are typed, the names in it as the server puts them", async () => {
    const w = await open({ [CUSTOMERS]: customers('Kestrel Law: "North"') });
    expect(help(w, "File name")).toBe("As INV-2026-0436 Kestrel Law North.pdf");
    await row(w, "File name").get("input").setValue("{customer} - {number}.pdf");
    expect(help(w, "File name")).toBe("As Kestrel Law North - INV-2026-0436.pdf");
    await row(w, "Invoice numbers").get("input").setValue("{year}-{number}");
    await row(w, "Invoice numbers").get("select").setValue("5");
    expect(help(w, "File name")).toBe("As Kestrel Law North - 2026-00436.pdf");
  });

  it.each([
    ["no customer yet", () => customers()],
    ["the customers not read", () => () => json({ error: "The database is not answering." }, 503)],
  ])("says what the file name's names stand for with %s, but writes a form without the customer", async (_, list) => {
    const w = await open({ [CUSTOMERS]: list() });
    expect(help(w, "File name")).toBe(
      "{number} is the invoice’s number, and {customer} the name of the customer it is to.",
    );
    await row(w, "File name").get("input").setValue("{number}.pdf");
    expect(help(w, "File name")).toBe("As INV-2026-0436.pdf");
  });
});

describe("whoever may only look", () => {
  it("sees it all, and can change none of it", async () => {
    const w = await open({}, viewer);
    expect(w.get("fieldset").attributes("disabled")).toBeDefined();
    expect(bar(w)).toBe("Your role can look at these settings, not change them.");
    expect(row(w, "Next invoice number").get(".font-monospace").text()).toBe("INV-2026-0436");
  });
});

describe("a page that cannot be read", () => {
  it("says why the settings could not be read", async () => {
    const w = await open({ "GET /admin/settings": () => json({ error: "The database is not answering." }, 503) });
    expect(w.get(".alert-danger").text()).toBe("The database is not answering.");
    expect(w.find("form").exists()).toBe(false);
  });
});
