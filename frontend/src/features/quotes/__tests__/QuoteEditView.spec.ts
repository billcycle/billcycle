// SPDX-License-Identifier: Apache-2.0
import { DOMWrapper, flushPromises, mount, type VueWrapper } from "@vue/test-utils";
import { afterEach, beforeEach, describe, expect, it, vi } from "vitest";
import { createMemoryHistory, createRouter, type Router } from "vue-router";

import { answer, asked, held, sent, type Answers } from "@/__tests__/answer";
import { notices } from "@/__tests__/notices";
import { json, sam } from "@/__tests__/staff";
import PageView from "@/components/PageView.vue";
import { app } from "@/content/app";
import { drawn, poRequired, wantedBy } from "@/features/custom-fields/__tests__/fields";
import type { CustomField } from "@/features/custom-fields/api";
import { harbor } from "@/features/customers/__tests__/customers";
import type { Customer } from "@/features/customers/api";
import {
  choices as invoiceChoices,
  harborRef,
  kestrelRef,
  product,
  worked as invoiceWorked,
} from "@/features/invoices/__tests__/invoices";
import type { Tax } from "@/features/invoices/api";
import { visaKept } from "@/features/payments/__tests__/payments";
import type { Choices, Quote, QuoteLine, Worked } from "@/features/quotes/api";
import QuoteEditView from "@/features/quotes/QuoteEditView.vue";
import { listed, subscriptionList } from "@/features/subscriptions/__tests__/subscriptions";
import { useAdminSessionStore, type Staff } from "@/stores/adminSession";
import { useTitleStore } from "@/stores/title";
import { useToastsStore } from "@/stores/toasts";

const fetchMock = vi.fn<typeof fetch>();
beforeEach(() => {
  vi.stubGlobal("fetch", fetchMock);
  localStorage.clear();
});
// noted is what the search box lists as opened lately.
const noted = (): unknown => JSON.parse(localStorage.getItem(`${app.openedKey}-${sam.id}`) ?? "[]");
let wrapper: VueWrapper | null = null;
afterEach(() => {
  wrapper?.unmount();
  wrapper = null;
  fetchMock.mockReset();
  vi.unstubAllGlobals();
  vi.useRealTimers();
});

const biller: Staff = { ...sam, role: "billing", permissions: ["customers.read", "documents.write"] };

// Kestrel Law, in Vermont, who has nowhere set for their invoices to go.
const kestrel: Customer = {
  ...harbor,
  slug: "kestrel-law",
  name: "Kestrel Law",
  contact: "",
  email: "billing@kestrel.example",
  send_to: [],
  quotes_to: ["billing@kestrel.example"],
  city: "Burlington",
  region: "VT",
  currency: "ZZZ",
};
const maine = (base: number, amount: number): Tax => ({
  kind: "state",
  region: "ME",
  town: "",
  name: "",
  rate: "5.5",
  base,
  amount,
  registration: "",
});

// What the editor offers: today, 30 days to a quote, and the number the next one saved takes.
const choices: Choices = {
  today: "2026-12-08",
  days: 30,
  next_number: "QUO-2026-0094",
  currency: "USD",
  tax_by: "location",
  show_rates: false,
  business: invoiceChoices.business,
  customers: [harborRef, kestrelRef],
  preparers: [
    { id: sam.id, name: "Sam Ortiz" },
    { id: 7, name: "Riley Chen" },
  ],
  deposit: 0,
};

const line = (more: Partial<QuoteLine & { amount: number }>): QuoteLine & { amount: number } => ({
  kind: "item",
  product: "",
  description: "",
  details: "",
  quantity: 1000,
  unit_price: 0,
  taxable: false,
  discount_percent: 0,
  discount_amount: 0,
  monthly: false,
  amount: 0,
  ...more,
});

// The draft for Harbor & Pine Dental's second office: setup and two workstations billed once, ten percent off them,
// and website care every month, with Maine's tax on what is left of the workstations.
const kept: Quote = {
  number: "QUO-2026-0093",
  status: "draft",
  customer: harborRef,
  send_to: ["billing@harborpine.example", "dana@harborpine.example"],
  title: "Second office",
  issued_on: "2026-12-05",
  valid_until: "2027-01-04",
  currency: "USD",
  note: "Prices hold for 30 days.",
  prepared_by: { id: 7, name: "Riley Chen" },
  lines: [
    line({ description: "Network setup", details: "Cabling and Wi-Fi", unit_price: 240_000, amount: 240_000 }),
    line({ description: "Website care", product: "web-care", unit_price: 15_000, monthly: true, amount: 15_000 }),
    line({ description: "Desktop workstation", quantity: 2000, unit_price: 62_000, taxable: true, amount: 124_000 }),
    line({ kind: "discount", description: "Discount", quantity: 0, discount_percent: 10_000, amount: -36_400 }),
  ],
  taxes: [maine(111_600, 6138)],
  subtotal: 327_600,
  tax_total: 6138,
  total: 333_738,
  monthly_total: 15_000,
  one_time_as: "invoice",
  deposit_percent: 0,
  deposit: 0,
  monthly_as: "own",
  subscription: null,
  signed_copy: true,
  decision: null,
  started: null,
  created_by: "Sam Ortiz",
  created_at: "2026-12-05T14:00:00Z",
  updated_at: "2026-12-05T14:00:00Z",
  today: "2026-12-05",
  version: 0,
  sent_at: null,
  sent_by: "",
  sent_on: "",
  sent_as: null,
  viewed_at: null,
  viewed_by: "",
  reminded_at: null,
  link: "",
  stands: [],
  fields: {},
};

const WORK = "POST /admin/quotes/work-out";
const QUOTE = "/admin/quotes/QUO-2026-0093";
const worked = (lines: number[], more: Partial<Worked> = {}): Worked => ({
  ...invoiceWorked(lines),
  monthly: 0,
  ...more,
});
// What the server works out for the draft as it was kept.
const keptWorked: Worked = {
  lines: [240_000, 15_000, 124_000, -36_400],
  subtotal: 327_600,
  taxes: [maine(111_600, 6138)],
  tax_total: 6138,
  total: 333_738,
  monthly: 15_000,
  none: "",
  by: "location",
  including_tax: false,
};
const refused = (error: string, field?: string) => () =>
  json({ error, code: "validation", details: field ? { field } : {} }, 422);
// pending is an answer that never comes, or comes when it is let go.
function pending(): { answer: () => Response; release: (r: Response) => void } {
  let release: (r: Response) => void = () => {};
  const waiting = new Promise<Response>((resolve) => (release = resolve));
  return { answer: () => waiting as unknown as Response, release: (r) => release(r) };
}

const answers = (more: Answers = {}): Answers => ({
  "GET /admin/quotes/choices": choices,
  "GET /admin/custom-fields": { items: [] },
  "GET /admin/customers/harbor-pine-dental": harbor,
  "GET /admin/customers/kestrel-law": kestrel,
  [WORK]: worked([]),
  "POST /admin/quotes": kept,
  [`GET ${QUOTE}`]: kept,
  [`PUT ${QUOTE}`]: kept,
  [`DELETE ${QUOTE}`]: () => new Response(null, { status: 204 }),
  "GET /admin/subscriptions": subscriptionList([]),
  "GET /admin/products": {
    items: [
      product(),
      product({ slug: "web-care", name: "Website care", kind: "recurring", unit: "month", price: 15_000 }),
      product({ slug: "domain", name: "Domain", kind: "recurring", unit: "year", price: 2000 }),
    ],
    total: 3,
    limit: 100,
    offset: 0,
  },
  ...more,
});

const Blank = { template: "<p>page</p>" };
async function open(at: string, more: Answers = {}, me: Staff = biller): Promise<Router> {
  useAdminSessionStore().me = me;
  answer(fetchMock, answers(more));
  const router = createRouter({
    history: createMemoryHistory(),
    routes: [
      { path: "/quotes", name: "admin-quotes", component: Blank },
      { path: "/quotes/new", name: "admin-quote-new", component: QuoteEditView },
      { path: "/quotes/:number/edit", name: "admin-quote-edit", component: QuoteEditView },
      { path: "/quotes/:number", name: "admin-quote", component: { template: "<p>quote page</p>" } },
      { path: "/customers/:slug", name: "admin-customer", component: Blank },
      { path: "/settings/invoicing", name: "admin-settings-invoicing", component: Blank },
      { path: "/:pathMatch(.*)*", name: "admin-not-found", component: { template: "<p>Page not found</p>" } },
    ],
  });
  await router.push(at);
  // Shown as the frame shows it: each quote's editor is a page of its own, and so is a new quote's, which stays as it
  // takes the address of the draft it is first saved as.
  wrapper = mount(PageView, { global: { plugins: [router] }, attachTo: document.body });
  await settle();
  return router;
}

// settle lets what the page asks for come back: with the clock stopped, after ms of it; the totals' first asking
// goes at once.
async function settle(ms = 0): Promise<void> {
  await flushPromises();
  if (vi.isFakeTimers()) {
    await vi.advanceTimersByTimeAsync(ms);
  } else {
    await new Promise((resolve) => setTimeout(resolve, ms));
  }
  await flushPromises();
}

// labelled is the control a label names, and the column it is in.
function labelled(label: string): { control: DOMWrapper<HTMLElement>; col: DOMWrapper<HTMLElement> } {
  for (const l of wrapper!.findAll("label")) {
    const words = l
      .text()
      .replace(/\s*\*$/, "")
      .replace(/\s*\(optional\)$/, "")
      .trim();
    const control = wrapper!.find<HTMLElement>(`[id="${l.attributes("for")}"]`);
    if (words === label && control.exists()) {
      return { control, col: new DOMWrapper(l.element.parentElement!) };
    }
  }
  throw new Error(`no field called ${label}`);
}
const field = (label: string) => labelled(label).control;
const value = (label: string) => (field(label).element as HTMLInputElement).value;
const options = (label: string) =>
  field(label)
    .findAll("option")
    .map((o) => o.text());
const feedback = (label: string) => labelled(label).col.find(".invalid-feedback");
const chips = () => wrapper!.findAll(".bc-admin-to .badge .text-truncate").map((s) => s.text());
const tableRows = () => wrapper!.findAll("table.bc-lines-edit tbody tr");
const descriptions = () =>
  tableRows().map((tr) => (tr.get('[data-part="description"]').element as HTMLInputElement).value);
const billed = () =>
  tableRows().map((tr) => {
    const select = tr.find<HTMLSelectElement>('select[aria-label="Billed"]');
    return select.exists() ? select.element.value : "";
  });
const amounts = () => tableRows().map((tr) => tr.get("td.bc-money").text());
const totals = () =>
  wrapper!
    .findAll(".bc-admin-totals .bc-row-line")
    .map((r) => [...r.element.children].map((c) => c.textContent!.trim()));
const head = () => wrapper!.get(".bc-head");
const answering = () => wrapper!.get('[data-test="answering"]');
const saveButton = () => wrapper!.findAll(".bc-head .bc-acts button").find((b) => b.text() === "Save draft")!;
const works = () => asked(fetchMock).filter((a) => a === WORK);
const toasts = () => useToastsStore().items.map((t) => t.message);
// once is when the window next says it has opened or closed: Bootstrap takes a moment over each.
async function once(event: "shown.bs.modal" | "hidden.bs.modal"): Promise<void> {
  const el = document.body.querySelector(".modal")!;
  await new Promise<void>((resolve) => el.addEventListener(event, () => resolve(), { once: true }));
  await flushPromises();
}
const win = () => new DOMWrapper(document.body.querySelector<HTMLElement>(".modal")!);
async function typeLine(row: number, description: string, price: string): Promise<void> {
  const tr = tableRows()[row]!;
  await tr.get('[data-part="description"]').setValue(description);
  await tr.get('input[aria-label="Rate"]').setValue(price);
}

describe("a new quote", () => {
  it("is dated today, good for the days Settings gives, says the number it takes, and has one line to type on", async () => {
    await open("/quotes/new");
    expect(wrapper!.get("h1").text()).toBe("New quote");
    expect(wrapper!.find("h1 .bc-badge").exists()).toBe(false);
    expect(head().get(".bc-sub").text()).toBe("It takes the number QUO-2026-0094 when saved.");
    expect(useTitleStore().own).toBe("New quote");
    expect(useTitleStore().crumb).toBe("");
    expect(
      head()
        .findAll(".bc-acts button")
        .map((b) => b.text()),
    ).toEqual(["Save draft"]);
    const views = wrapper!.findAll(".bc-tabs a");
    expect(views.map((a) => a.text())).toEqual(["Edit", "Preview"]);
    expect(views[0]!.attributes("aria-current")).toBe("page");
    expect(views[1]!.attributes("href")).toBe("/quotes/new?view=preview");

    expect(options("Customer")).toEqual(["Choose a customer", "Harbor & Pine Dental", "Kestrel Law"]);
    expect(value("Customer")).toBe("");
    expect(field("Send to").attributes("placeholder")).toBe("Filled in with the customer");
    expect(field("Title").attributes("placeholder")).toBe("What it is for, printed on the quote");
    expect(value("Quote date")).toBe("2026-12-08");
    expect(value("Valid until")).toBe("2027-01-07");
    expect(value("Number")).toBe("QUO-2026-0094");
    expect(field("Number").attributes("readonly")).toBeDefined();
    expect(labelled("Number").col.get(".form-text").text()).toBe("Given when it is saved");
    // Whoever writes it prepares it.
    expect(options("Prepared by")).toEqual(["Sam Ortiz", "Riley Chen"]);
    expect(value("Prepared by")).toBe(String(sam.id));

    expect(descriptions()).toEqual([""]);
    expect(billed()).toEqual(["false"]);
    expect(amounts()).toEqual(["$0.00"]);
    // With no customer, there is no tax to come between the subtotal and the total, and no subtotal.
    expect(totals()).toEqual([
      ["Sales tax", "From the customer’s address"],
      ["One-time total", "$0.00"],
      ["Then every month", "$0.00"],
    ]);
    expect(field("Note to the customer").attributes("placeholder")).toBe("Printed under the lines");
    // How the customer approves it, until its last day, and where the terms they agree to are worded, as drawn.
    expect(answering().get("h2").text()).toBe("Approving");
    expect(
      answering()
        .findAll("p")
        .map((p) => p.text()),
    ).toEqual([
      "They approve with their name typed and the terms ticked, from the email link or the portal, until January 7, 2027.",
      "The wording of the terms is in Settings › Invoices & quotes. Staff can also record an approval given by phone or on paper.",
    ]);
    expect(answering().get("a").attributes("href")).toBe("/settings/invoicing");
    // The totals are asked for at once, with what they need and nothing else.
    expect(works()).toHaveLength(1);
    expect(sent(fetchMock, WORK)).toEqual({
      customer: "",
      send_to: [],
      title: "",
      issued_on: "2026-12-08",
      valid_until: "",
      note: "",
      prepared_by: 0,
      lines: [],
      one_time_as: "invoice",
      deposit_percent: 0,
      monthly_as: "own",
      subscription: 0,
      signed_copy: false,
    });
  });

  it("is prepared by nobody named yet for whoever may not write quotes, until somebody is chosen", async () => {
    await open("/quotes/new", {}, { ...biller, id: 42 });
    expect(value("Prepared by")).toBe("0");
    expect(options("Prepared by")).toEqual(["", "Sam Ortiz", "Riley Chen"]);
    await field("Prepared by").setValue("7");
    expect(options("Prepared by")).toEqual(["Sam Ortiz", "Riley Chen"]);
  });

  it("goes where the chosen customer's quotes go, and lets go of them when none is chosen", async () => {
    await open("/quotes/new", {
      // Dana, their contact, turned quotes off in the portal.
      "GET /admin/customers/harbor-pine-dental": { ...harbor, quotes_to: ["billing@harborpine.example"] },
    });
    await field("Customer").setValue("harbor-pine-dental");
    await settle(300);
    expect(chips()).toEqual(["billing@harborpine.example"]);
    expect(field("Send to").attributes("placeholder")).toBe("Add a recipient");
    expect(sent(fetchMock, WORK)).toMatchObject({ customer: "harbor-pine-dental" });
    await field("Customer").setValue("");
    await settle();
    expect(chips()).toEqual([]);
    expect(field("Send to").attributes("placeholder")).toBe("Filled in with the customer");
  });

  it("starts with the customer a customer's page asks for, and none it cannot be for", async () => {
    await open("/quotes/new?customer=harbor-pine-dental");
    expect(value("Customer")).toBe("harbor-pine-dental");
    expect(chips()).toEqual(["billing@harborpine.example", "dana@harborpine.example"]);
    wrapper!.unmount();
    await open("/quotes/new?customer=gone-co");
    expect(value("Customer")).toBe("");
  });

  it("keeps the addresses typed while the chosen customer is read", async () => {
    const slow = pending();
    await open("/quotes/new", { "GET /admin/customers/harbor-pine-dental": slow.answer });
    await field("Customer").setValue("harbor-pine-dental");
    await field("Send to").setValue("ap@harborpine.example");
    await field("Send to").trigger("keydown", { key: "Enter" });
    slow.release(json(harbor));
    await settle();
    expect(chips()).toEqual(["ap@harborpine.example"]);
  });

  it("says when the customer could not be read, under the field, until another is chosen", async () => {
    await open("/quotes/new", {
      "GET /admin/customers/kestrel-law": () => json({ error: "internal error", code: "internal_error" }, 500),
    });
    await field("Customer").setValue("kestrel-law");
    await settle();
    expect(feedback("Customer").text()).toBe("Something went wrong on the server. Try again in a moment.");
    expect(chips()).toEqual([]);
    await field("Customer").setValue("harbor-pine-dental");
    await settle();
    expect(feedback("Customer").exists()).toBe(false);
  });

  it("keeps only the customer last chosen, whichever answers first", async () => {
    const slow = pending();
    await open("/quotes/new", { "GET /admin/customers/kestrel-law": slow.answer });
    await field("Customer").setValue("kestrel-law");
    await field("Customer").setValue("harbor-pine-dental");
    await settle();
    slow.release(json(kestrel));
    await settle();
    expect(chips()).toEqual(["billing@harborpine.example", "dana@harborpine.example"]);
    // Nor does one that fails late say so under another.
    const failing = pending();
    answer(fetchMock, answers({ "GET /admin/customers/kestrel-law": failing.answer }));
    await field("Customer").setValue("kestrel-law");
    await field("Customer").setValue("harbor-pine-dental");
    await settle();
    failing.release(json({ error: "internal error", code: "internal_error" }, 500));
    await settle();
    expect(feedback("Customer").exists()).toBe(false);
  });

  it("works the totals out a moment after the lines change, each line billed once or every month", async () => {
    await open("/quotes/new?customer=harbor-pine-dental", {
      [WORK]: worked([30_000], { taxes: [maine(30_000, 1650)], tax_total: 1650, total: 31_650 }),
    });
    vi.useFakeTimers();
    const before = works().length;
    await typeLine(0, "Cabling", "300");
    await tableRows()[0]!.get('select[aria-label="Tax"]').setValue("true");
    await settle(299);
    expect(works()).toHaveLength(before);
    await settle(1);
    expect(works()).toHaveLength(before + 1);
    expect(sent(fetchMock, WORK)).toMatchObject({
      customer: "harbor-pine-dental",
      issued_on: "2026-12-08",
      lines: [{ description: "Cabling", unit_price: 30_000, taxable: true, monthly: false }],
    });
    expect(amounts()).toEqual(["$300.00"]);
    expect(totals()).toEqual([
      ["One-time subtotal", "$300.00"],
      ["Maine sales tax 5.5%", "$16.50"],
      ["One-time total", "$316.50"],
      ["Then every month", "$0.00"],
    ]);

    // Billed every month, it comes to as much a month, and to nothing once.
    answer(fetchMock, answers({ [WORK]: worked([30_000], { subtotal: 0, total: 0, monthly: 30_000 }) }));
    await tableRows()[0]!.get('select[aria-label="Billed"]').setValue("true");
    await settle(300);
    expect(sent(fetchMock, WORK)).toMatchObject({ lines: [{ description: "Cabling", monthly: true }] });
    expect(amounts()).toEqual(["$300.00/mo"]);
    expect(totals()).toEqual([
      ["One-time subtotal", "$0.00"],
      ["One-time total", "$0.00"],
      ["Then every month", "$300.00"],
    ]);

    // What the totals do not need asks nothing.
    const asking = works().length;
    await field("Title").setValue("Office move");
    await field("Valid until").setValue("2027-01-31");
    await field("Note to the customer").setValue("Thank you.");
    await field("Prepared by").setValue("7");
    await settle(300);
    expect(works()).toHaveLength(asking);
  });

  // What the lines came to before they changed is nothing to what is typed now.
  it.each<[string, () => Response]>([
    ["worked out", () => json(worked([10_000]))],
    ["refused", () => json({ error: "The tax could not be worked out.", code: "conflict" }, 409)],
  ])("keeps the totals of the lines as they are when those asked for before are %s late", async (_what, late) => {
    await open("/quotes/new?customer=harbor-pine-dental");
    vi.useFakeTimers();
    const before = pending();
    answer(fetchMock, answers({ [WORK]: before.answer }));
    await typeLine(0, "Cabling", "100");
    await settle(300);
    answer(fetchMock, answers({ [WORK]: worked([30_000]) }));
    await typeLine(0, "Cabling", "300");
    await settle(300);
    before.release(late());
    await settle();
    expect(amounts()).toEqual(["$300.00"]);
    expect(wrapper!.find(".bc-admin-totals .text-danger").exists()).toBe(false);
  });

  it("adds a discount under the lines, which comes off what is billed once", async () => {
    await open("/quotes/new?customer=harbor-pine-dental");
    vi.useFakeTimers();
    await typeLine(0, "Cabling", "300");
    await wrapper!
      .findAll(".bc-admin-strip button")
      .find((b) => b.text() === "Add a discount")!
      .trigger("click");
    await settle();
    expect(descriptions()).toEqual(["Cabling", "Discount"]);
    // So it is not asked how often it is billed.
    expect(billed()).toEqual(["false", ""]);
    await tableRows()[1]!.get('[data-part="off"]').setValue("10");
    await settle(300);
    expect(sent(fetchMock, WORK)).toMatchObject({
      lines: [
        { description: "Cabling", monthly: false },
        { kind: "discount", discount_percent: 10_000, monthly: false },
      ],
    });
  });

  it("names no last day while the quote has no date to count it from", async () => {
    const router = await open("/quotes/new?customer=harbor-pine-dental", { [WORK]: worked([30_000]) });
    vi.useFakeTimers();
    const asks = works().length;
    await field("Quote date").setValue("");
    await settle(300);
    expect(value("Valid until")).toBe("");
    expect(answering().findAll("p")[0]!.text()).toBe(
      "They approve with their name typed and the terms ticked, from the email link or the portal.",
    );
    // Nor is there a day to work the tax out on.
    expect(works()).toHaveLength(asks);
    await router.push("/quotes/new?customer=harbor-pine-dental&view=preview");
    await settle();
    expect(wrapper!.findAll(".col-xl-4 .card")[0]!.text()).not.toContain("Valid until");
  });

  it("fills the empty line in from a product, every month for one that recurs by the month", async () => {
    await open("/quotes/new?customer=harbor-pine-dental");
    const menu = () => wrapper!.get(".bc-admin-strip button[data-bs-toggle]");
    const pick = async (name: string): Promise<void> => {
      await menu().trigger("click");
      await settle();
      await wrapper!
        .findAll(".bc-admin-addmenu-list .dropdown-item")
        .find((b) => b.text().includes(name))!
        .trigger("click");
    };
    await pick("Website care");
    expect(descriptions()).toEqual(["Website care"]);
    expect(billed()).toEqual(["true"]);
    await pick("Domain");
    await pick("Desktop workstation");
    expect(descriptions()).toEqual(["Website care", "Domain", "Desktop workstation"]);
    expect(billed()).toEqual(["true", "false", "false"]);
    await settle(300);
    expect(sent(fetchMock, WORK)).toMatchObject({
      lines: [
        { product: "web-care", monthly: true },
        { product: "domain", monthly: false },
        { product: "desktop-workstation", monthly: false },
      ],
    });
    // A blank line from the menu, with the focus in it.
    await menu().trigger("click");
    await settle();
    await wrapper!
      .findAll(".bc-admin-addmenu > .dropdown-item")
      .find((b) => b.text() === "Blank line")!
      .trigger("click");
    expect(descriptions()).toEqual(["Website care", "Domain", "Desktop workstation", ""]);
  });

  it("follows the quote date with the last day it is valid, until a day is typed in it", async () => {
    await open("/quotes/new");
    await field("Quote date").setValue("2026-12-10");
    expect(value("Valid until")).toBe("2027-01-09");
    await field("Valid until").setValue("2027-01-31");
    await field("Quote date").setValue("2026-12-12");
    expect(value("Valid until")).toBe("2027-01-31");
    // A day typed that is the one it would follow to is following.
    await field("Valid until").setValue("2027-01-11");
    await field("Quote date").setValue("2026-12-15");
    expect(value("Valid until")).toBe("2027-01-14");
    // With no quote date, it waits for one, and the totals are not asked for.
    vi.useFakeTimers();
    const before = works().length;
    await field("Quote date").setValue("");
    await settle(300);
    expect(value("Valid until")).toBe("");
    expect(works()).toHaveLength(before);
    expect(answering().get("p").text()).toBe(
      "They approve with their name typed and the terms ticked, from the email link or the portal.",
    );
  });

  it("is saved with everything typed, which numbers it, and goes to its address without reading it again", async () => {
    const router = await open("/quotes/new?customer=harbor-pine-dental", { [WORK]: worked([50_000]) });
    await field("Title").setValue("Second office");
    await typeLine(0, "Network setup", "500");
    await tableRows()[0]!.get('select[aria-label="Billed"]').setValue("true");
    await field("Valid until").setValue("2027-01-31");
    await field("Note to the customer").setValue("Prices hold for 30 days.");
    await field("Prepared by").setValue("7");
    await saveButton().trigger("click");
    await settle();
    expect(sent(fetchMock, "POST /admin/quotes")).toEqual({
      customer: "harbor-pine-dental",
      send_to: ["billing@harborpine.example", "dana@harborpine.example"],
      title: "Second office",
      issued_on: "2026-12-08",
      valid_until: "2027-01-31",
      note: "Prices hold for 30 days.",
      prepared_by: 7,
      lines: [
        {
          kind: "item",
          product: "",
          description: "Network setup",
          details: "",
          quantity: 1000,
          unit_price: 50_000,
          taxable: false,
          discount_percent: 0,
          discount_amount: 0,
          monthly: true,
        },
      ],
      one_time_as: "invoice",
      deposit_percent: 0,
      monthly_as: "own",
      subscription: 0,
      signed_copy: true,
      fields: {},
    });
    expect(toasts()).toEqual(["Draft saved."]);
    expect(router.currentRoute.value.fullPath).toBe("/quotes/QUO-2026-0093/edit");
    expect(asked(fetchMock)).not.toContain(`GET ${QUOTE}`);
    expect(noted()).toEqual(["quote:QUO-2026-0093"]);
    expect(wrapper!.get("h1 span").text()).toBe("QUO-2026-0093");
    expect(wrapper!.get("h1 .bc-badge").text()).toBe("Draft");
    expect(head().get(".bc-sub").text()).toBe("Harbor & Pine Dental · Second office");
    expect(head().get(".bc-sub a").attributes("href")).toBe("/customers/harbor-pine-dental");
    expect(useTitleStore().crumb).toBe("QUO-2026-0093");
    expect(value("Number")).toBe("QUO-2026-0093");
    expect(labelled("Number").col.find(".form-text").exists()).toBe(false);
    // What was kept is put back in the form.
    expect(descriptions()).toEqual(["Network setup", "Website care", "Desktop workstation", "Discount"]);
    expect(head().find('button[aria-label="More"]').exists()).toBe(true);
  });

  it("keeps the preview in the new quote's address when it is saved from there", async () => {
    const router = await open("/quotes/new?customer=harbor-pine-dental&view=preview");
    await saveButton().trigger("click");
    await settle();
    expect(router.currentRoute.value.fullPath).toBe("/quotes/QUO-2026-0093/edit?view=preview");
  });

  it("waits to save while a number on a line cannot be read, which is said under it", async () => {
    await open("/quotes/new?customer=harbor-pine-dental");
    await typeLine(0, "Cabling", "lots");
    expect(tableRows()[0]!.get(".invalid-feedback").text()).toBe("Type the rate as a number, such as 125.00.");
    await saveButton().trigger("click");
    await settle();
    expect(asked(fetchMock)).not.toContain("POST /admin/quotes");
    // The form's Enter saves as Save draft does.
    await tableRows()[0]!.get('input[aria-label="Rate"]').setValue("125");
    await wrapper!.get("form").trigger("submit");
    await settle();
    expect(asked(fetchMock)).toContain("POST /admin/quotes");
  });

  it("is filled in from the quote it is a copy of, dated today and prepared by whoever copies it", async () => {
    await open("/quotes/new?from=QUO-2026-0093");
    expect(asked(fetchMock)).toContain(`GET ${QUOTE}`);
    expect(wrapper!.get("h1").text()).toBe("New quote");
    expect(value("Customer")).toBe("harbor-pine-dental");
    expect(chips()).toEqual(["billing@harborpine.example", "dana@harborpine.example"]);
    expect(value("Title")).toBe("Second office");
    expect(value("Quote date")).toBe("2026-12-08");
    expect(value("Valid until")).toBe("2027-01-07");
    expect(value("Prepared by")).toBe(String(sam.id));
    expect(value("Note to the customer")).toBe("Prices hold for 30 days.");
    expect(descriptions()).toEqual(["Network setup", "Website care", "Desktop workstation", "Discount"]);
    expect(billed()).toEqual(["false", "true", "false", ""]);
    // A quote kept with no lines gives the copy an empty one to type on; the copy asks for the signed copy as the
    // quote it copies did.
    wrapper!.unmount();
    await open("/quotes/new?from=QUO-2026-0093", { [`GET ${QUOTE}`]: { ...kept, lines: [], signed_copy: false } });
    expect(descriptions()).toEqual([""]);
    const copyAsks = wrapper!.get<HTMLInputElement>('[data-test="signed-copy"] input[role="switch"]');
    expect(copyAsks.element.checked).toBe(false);
    // It asks for the deposit the quote did, rather than the one Settings gives a new quote.
    wrapper!.unmount();
    await open("/quotes/new?from=QUO-2026-0093", {
      "GET /admin/quotes/choices": { ...choices, deposit: 25 },
      [`GET ${QUOTE}`]: { ...kept, one_time_as: "deposit", deposit_percent: 40 },
    });
    const deposit = wrapper!.get('[data-test="deposit"]');
    expect(deposit.get<HTMLInputElement>('input[role="switch"]').element.checked).toBe(true);
    expect(deposit.get<HTMLInputElement>('input[aria-label="Deposit, percent"]').element.value).toBe("40");
  });

  it("asks for nothing until the quote it is a copy of has been read, which would write over it", async () => {
    const late = held();
    await open("/quotes/new?from=QUO-2026-0093", { [`GET ${QUOTE}`]: () => late.answer() });
    expect(wrapper!.get("h1").text()).toBe("New quote");
    expect(wrapper!.find("form").exists()).toBe(false);
    expect(saveButton().attributes("disabled")).toBeDefined();
    await late.give(kept);
    expect(value("Title")).toBe("Second office");
    expect(saveButton().attributes("disabled")).toBeUndefined();
  });

  it("says when the quote it is a copy of could not be read", async () => {
    await open("/quotes/new?from=QUO-2026-0093", {
      [`GET ${QUOTE}`]: () => json({ error: "internal error", code: "internal_error" }, 500),
    });
    expect(wrapper!.get(".alert-danger").text()).toBe("Something went wrong on the server. Try again in a moment.");
    expect(value("Customer")).toBe("");
  });

  it("previews nothing before a customer is chosen", async () => {
    await open("/quotes/new?view=preview");
    expect(wrapper!.find(".bc-sheet").exists()).toBe(false);
    expect(wrapper!.get(".bc-preview-pane").text()).toBe("Choose a customer to see the quote as they will.");
    expect(wrapper!.text()).not.toContain("Ready to send");
  });

  it("says in Preview why it has no quote to show once a customer is chosen, and nothing while they are read", async () => {
    const pane = () => wrapper!.get(".bc-preview-pane");
    const failing = () => json({ error: "internal error", code: "internal_error" }, 500);
    const at = "/quotes/new?customer=harbor-pine-dental&view=preview";
    await open(at, { "GET /admin/customers/harbor-pine-dental": failing });
    expect(pane().find(".bc-sheet").exists()).toBe(false);
    expect(pane().get("[role=alert]").text()).toBe("Something went wrong on the server. Try again in a moment.");
    wrapper!.unmount();
    await open(at, { [WORK]: failing });
    expect(pane().get("[role=alert]").text()).toBe("Something went wrong on the server. Try again in a moment.");
    wrapper!.unmount();
    await open(at, { "GET /admin/customers/harbor-pine-dental": pending().answer });
    expect(pane().text()).toBe("");
  });
});

describe("a draft quote", () => {
  it("opens as it was kept, with what it came to until the server works it out again", async () => {
    const work = pending();
    await open(`/quotes/QUO-2026-0093/edit`, { [WORK]: work.answer });
    expect(asked(fetchMock)).toContain(`GET ${QUOTE}`);
    expect(noted()).toEqual(["quote:QUO-2026-0093"]);
    expect(useTitleStore().own).toBe("QUO-2026-0093");
    expect(value("Customer")).toBe("harbor-pine-dental");
    expect(chips()).toEqual(["billing@harborpine.example", "dana@harborpine.example"]);
    expect(value("Title")).toBe("Second office");
    expect(value("Quote date")).toBe("2026-12-05");
    expect(value("Valid until")).toBe("2027-01-04");
    expect(value("Number")).toBe("QUO-2026-0093");
    expect(value("Prepared by")).toBe("7");
    expect(value("Note to the customer")).toBe("Prices hold for 30 days.");
    expect(descriptions()).toEqual(["Network setup", "Website care", "Desktop workstation", "Discount"]);
    expect(billed()).toEqual(["false", "true", "false", ""]);
    expect(amounts()).toEqual(["$2,400.00", "$150.00/mo", "$1,240.00", "−$364.00"]);
    expect(totals()).toEqual([
      ["One-time subtotal", "$3,276.00"],
      ["Maine sales tax 5.5%", "$61.38"],
      ["One-time total", "$3,337.38"],
      ["Then every month", "$150.00"],
    ]);
    // The day it is valid until follows the quote date, as it is the one it would follow to.
    await field("Quote date").setValue("2026-12-06");
    expect(value("Valid until")).toBe("2027-01-05");
  });

  it("keeps a last day of its own, a customer since archived and a preparer who no longer writes quotes", async () => {
    await open(`/quotes/QUO-2026-0093/edit`, {
      [`GET ${QUOTE}`]: {
        ...kept,
        customer: { slug: "gone-co", name: "Gone Co" },
        title: "",
        valid_until: "2027-01-31",
        prepared_by: { id: 99, name: "Jo Former" },
        lines: [],
        taxes: [],
        subtotal: 0,
        tax_total: 0,
        total: 0,
        monthly_total: 0,
      },
      "GET /admin/customers/gone-co": { ...harbor, slug: "gone-co", name: "Gone Co" },
    });
    expect(options("Customer")).toEqual(["Choose a customer", "Gone Co", "Harbor & Pine Dental", "Kestrel Law"]);
    expect(options("Prepared by")).toEqual(["Jo Former", "Sam Ortiz", "Riley Chen"]);
    expect(value("Valid until")).toBe("2027-01-31");
    await field("Quote date").setValue("2026-12-06");
    expect(value("Valid until")).toBe("2027-01-31");
    // A draft kept with no lines has an empty one to type on, and one without a title is said by its customer alone.
    expect(descriptions()).toEqual([""]);
    expect(head().get(".bc-sub").text()).toBe("Gone Co");
    expect(head().get(".bc-sub a").attributes("href")).toBe("/customers/gone-co");
  });

  it("saves its changes with everything, and puts back what was kept", async () => {
    await open(`/quotes/QUO-2026-0093/edit`, {
      [WORK]: keptWorked,
      [`PUT ${QUOTE}`]: { ...kept, title: "Second office, phones too" },
    });
    await field("Title").setValue("Second office, phones too");
    await saveButton().trigger("click");
    await settle();
    expect(sent(fetchMock, `PUT ${QUOTE}`)).toMatchObject({
      customer: "harbor-pine-dental",
      title: "Second office, phones too",
      issued_on: "2026-12-05",
      valid_until: "2027-01-04",
      prepared_by: 7,
      lines: [
        expect.objectContaining({ description: "Network setup", monthly: false }),
        expect.objectContaining({ description: "Website care", product: "web-care", monthly: true }),
        expect.objectContaining({ description: "Desktop workstation", taxable: true }),
        expect.objectContaining({ kind: "discount", discount_percent: 10_000, monthly: false }),
      ],
    });
    expect(toasts()).toEqual(["Draft saved."]);
    expect(head().get(".bc-sub").text()).toBe("Harbor & Pine Dental · Second office, phones too");
  });

  it("says which quote was saved once the page has been left", async () => {
    const put = pending();
    const router = await open("/quotes/QUO-2026-0093/edit", { [WORK]: keptWorked, [`PUT ${QUOTE}`]: put.answer });
    await saveButton().trigger("click");
    await router.push("/nowhere");
    put.release(json(kept));
    await flushPromises();
    expect(notices()).toEqual(["QUO-2026-0093 Draft saved."]);
  });

  it("says whose quote was saved once the page of a new one has been left, before it had a number", async () => {
    const post = pending();
    const router = await open("/quotes/new?customer=harbor-pine-dental", {
      [WORK]: keptWorked,
      "POST /admin/quotes": post.answer,
    });
    await saveButton().trigger("click");
    await router.push("/nowhere");
    post.release(json(kept, 201));
    await flushPromises();
    expect(notices()).toEqual(["Harbor & Pine Dental Draft saved."]);
  });

  it("keeps what is typed while it is being saved, takes the rest as kept, and is saved once at a time", async () => {
    const put = pending();
    await open(`/quotes/QUO-2026-0093/edit`, { [WORK]: keptWorked, [`PUT ${QUOTE}`]: put.answer });
    await field("Note to the customer").setValue("  Thank you. ");
    await saveButton().trigger("click");
    await flushPromises();
    expect(saveButton().attributes("disabled")).toBeDefined();
    await wrapper!.get("form").trigger("submit");
    await field("Title").setValue("Typed meanwhile");
    put.release(json({ ...kept, title: "Kept", note: "Thank you." }));
    await settle();
    expect(asked(fetchMock).filter((a) => a === `PUT ${QUOTE}`)).toHaveLength(1);
    expect(value("Title")).toBe("Typed meanwhile");
    expect(value("Note to the customer")).toBe("Thank you.");
    expect(head().get(".bc-sub").text()).toBe("Harbor & Pine Dental · Kept");
    expect(saveButton().attributes("disabled")).toBeUndefined();
  });

  it("keeps the lines typed and the customer chosen while it is being saved, and works out what they come to", async () => {
    const put = pending();
    await open(`/quotes/QUO-2026-0093/edit`, { [WORK]: keptWorked, [`PUT ${QUOTE}`]: put.answer });
    expect(amounts()).toEqual(["$2,400.00", "$150.00/mo", "$1,240.00", "−$364.00"]);
    await saveButton().trigger("click");
    await field("Customer").setValue("kestrel-law");
    await tableRows()[0]!.get('[data-part="description"]').setValue("Network setup, two floors");
    put.release(json(kept));
    await settle(400);
    expect(value("Customer")).toBe("kestrel-law");
    expect(chips()).toEqual(["billing@kestrel.example"]);
    expect(descriptions()[0]).toBe("Network setup, two floors");
    // Kestrel Law is billed in a currency of its own.
    expect(amounts().map((a) => a.replace("ZZZ\u00a0", "$"))).toEqual([
      "$2,400.00",
      "$150.00/mo",
      "$1,240.00",
      "−$364.00",
    ]);
    expect(sent(fetchMock, WORK)).toMatchObject({ customer: "kestrel-law" });
  });

  it("says what the server refused under the field it names, until the field is changed", async () => {
    await open(`/quotes/QUO-2026-0093/edit`, {
      [WORK]: keptWorked,
      [`PUT ${QUOTE}`]: refused("“dana@” is not an email address.", "send_to"),
    });
    await saveButton().trigger("click");
    await settle();
    expect(toasts()).toEqual([]);
    expect(labelled("Send to").col.get(".invalid-feedback").text()).toBe("“dana@” is not an email address.");
    await wrapper!.findAll(".bc-admin-to .btn-close")[1]!.trigger("click");
    expect(labelled("Send to").col.find(".invalid-feedback").exists()).toBe(false);

    for (const [name, label] of [
      ["title", "Title"],
      ["issued_on", "Quote date"],
      ["valid_until", "Valid until"],
      ["note", "Note to the customer"],
      ["prepared_by", "Prepared by"],
      ["customer", "Customer"],
    ] as const) {
      answer(fetchMock, answers({ [WORK]: keptWorked, [`PUT ${QUOTE}`]: refused(`${name} is wrong.`, name) }));
      await saveButton().trigger("click");
      await settle();
      expect(feedback(label).text(), name).toBe(`${name} is wrong.`);
    }
    await field("Title").setValue("Changed");
    expect(feedback("Customer").text()).toBe("customer is wrong.");
    await field("Customer").setValue("kestrel-law");
    await settle();
    expect(feedback("Customer").exists()).toBe(false);
  });

  it("says a refusal of a line under it, of the lines under the totals, and of nothing it shows over the form", async () => {
    await open(`/quotes/QUO-2026-0093/edit`, {
      [WORK]: keptWorked,
      [`PUT ${QUOTE}`]: refused("A quantity is above nothing.", "lines.2.quantity"),
    });
    await saveButton().trigger("click");
    await settle();
    expect(tableRows()[2]!.get(".invalid-feedback").text()).toBe("A quantity is above nothing.");
    await tableRows()[2]!.get('input[aria-label="Quantity"]').setValue("3");
    expect(wrapper!.find("table .invalid-feedback").exists()).toBe(false);

    answer(
      fetchMock,
      answers({ [WORK]: keptWorked, [`PUT ${QUOTE}`]: refused("A quote can have 200 lines at most.", "lines") }),
    );
    await saveButton().trigger("click");
    await settle();
    expect(wrapper!.get(".bc-admin-totals .text-danger").text()).toBe("A quote can have 200 lines at most.");
    answer(
      fetchMock,
      answers({
        [WORK]: keptWorked,
        [`PUT ${QUOTE}`]: () =>
          json({ error: "This quote was sent, and is kept as it was sent.", code: "conflict" }, 409),
      }),
    );
    await saveButton().trigger("click");
    await settle();
    expect(wrapper!.get(".alert-danger").text()).toBe("This quote was sent, and is kept as it was sent.");
    // A line refused that has since gone is said nowhere.
    answer(fetchMock, answers({ [WORK]: keptWorked, [`PUT ${QUOTE}`]: refused("Nine is wrong.", "lines.9.quantity") }));
    await saveButton().trigger("click");
    await settle();
    expect(wrapper!.find("table .invalid-feedback").exists()).toBe(false);
  });

  it("says what the totals' asking was refused under the field it names, or under the totals", async () => {
    await open(`/quotes/QUO-2026-0093/edit`, {
      [WORK]: refused("There is no customer harbor-pine-dental.", "customer"),
    });
    expect(feedback("Customer").text()).toBe("There is no customer harbor-pine-dental.");
    wrapper!.unmount();
    await open(`/quotes/QUO-2026-0093/edit`, { [WORK]: refused("The tax could not be worked out.") });
    expect(wrapper!.get(".bc-admin-totals .text-danger").text()).toBe("The tax could not be worked out.");
    expect(wrapper!.find(".alert-danger").exists()).toBe(false);
    wrapper!.unmount();
    await open(`/quotes/QUO-2026-0093/edit`, {
      [WORK]: refused("A rate is 10,000,000.00 at most.", "lines.3.discount"),
    });
    expect(tableRows()[3]!.get(".invalid-feedback").text()).toBe("A rate is 10,000,000.00 at most.");
  });

  it("names the tax on lines with nothing taxable, and says why there is none", async () => {
    const at = async (more: Partial<Worked>): Promise<void> => {
      wrapper?.unmount();
      await open(`/quotes/QUO-2026-0093/edit`, { [WORK]: { ...keptWorked, ...more } });
    };
    await at({ taxes: [maine(0, 0)] });
    expect(totals()[1]).toEqual(["Maine sales tax 5.5%", "No taxable lines"]);
    await at({ taxes: [], none: "exempt" });
    expect(totals()[1]).toEqual(["Sales tax", "Exempt"]);
    await at({ taxes: [], none: "" });
    expect(totals().map((t) => t[0])).toEqual(["One-time subtotal", "One-time total", "Then every month"]);
    await at({ taxes: [], none: "no_customer" });
    expect(totals()[1]).toEqual(["Sales tax", "From the customer’s address"]);
  });

  it("previews the quote as the customer will read it, beside what sending it will say", async () => {
    const router = await open(`/quotes/QUO-2026-0093/edit`, { [WORK]: keptWorked });
    await router.push(wrapper!.findAll(".bc-tabs a")[1]!.attributes("href")!);
    await settle();
    expect(router.currentRoute.value.fullPath).toBe("/quotes/QUO-2026-0093/edit?view=preview");
    expect(wrapper!.findAll(".bc-tabs a")[1]!.attributes("aria-current")).toBe("page");
    // Hidden by d-none, which d-grid's !important does not overrule as it would v-show's style.
    expect(wrapper!.get("form").classes()).toContain("d-none");
    const sheet = wrapper!.get(".bc-sheet");
    expect(sheet.findAll(".bc-sheet-facts dd").map((d) => d.text())).toEqual([
      "QUO-2026-0093",
      "Dec 5, 2026",
      "Jan 4, 2027",
    ]);
    expect(sheet.findAll("tr.group").map((tr) => tr.text())).toEqual(["One-time", "Every month"]);
    expect(sheet.findAll(".bc-lines tbody tr")).toHaveLength(6);
    expect(sheet.get(".bc-totals dd.total").text()).toBe("$3,337.38");
    expect(sheet.findAll(".bc-sheet-message").map((p) => p.text())).toEqual(["Prices hold for 30 days."]);
    const checks = wrapper!.findAll(".col-xl-4 .card");
    expect(checks.map((c) => c.get("h2").text())).toEqual(["Ready to send", "What they see"]);
    expect(checks[0]!.findAll("li").map((li) => li.text())).toEqual([
      "Goes to billing@harborpine.example, dana@harborpine.example",
      "In English and US dollars, as set for Harbor & Pine Dental",
      "$3,337.38 once, then $150.00 a month",
      "Valid until January 4, 2027",
    ]);
    expect(checks[1]!.text()).toContain(
      "The preview is the quote as Dana Whitfield will see it: the one-time lines and the monthly ones apart.",
    );
    // Billing write quotes but do not send them, so the checks end without a Send.
    expect(checks[0]!.find("button").exists()).toBe(false);
    expect(checks[0]!.get("ul").classes()).toContain("mb-0");
    // Back to Edit, as it was left.
    await router.push(wrapper!.findAll(".bc-tabs a")[0]!.attributes("href")!);
    await settle();
    expect(router.currentRoute.value.fullPath).toBe("/quotes/QUO-2026-0093/edit");
    expect(wrapper!.get("form").classes()).not.toContain("d-none");
    expect(wrapper!.find(".bc-sheet").exists()).toBe(false);
  });

  it("previews without a line taken off, before the totals are worked out without it", async () => {
    const router = await open(`/quotes/QUO-2026-0093/edit`, { [WORK]: keptWorked });
    await tableRows()[1]!.get('button[aria-label="Remove the line"]').trigger("click");
    await router.push("/quotes/QUO-2026-0093/edit?view=preview");
    await flushPromises();
    const sheet = wrapper!.get(".bc-sheet");
    expect(sheet.text()).toContain("Network setup");
    expect(sheet.text()).not.toContain("Website care");
  });

  it("says in the checks what is billed once alone, by the currency's code when it has no word, to nobody yet", async () => {
    await open(`/quotes/QUO-2026-0093/edit?view=preview`, {
      [`GET ${QUOTE}`]: { ...kept, customer: kestrelRef, send_to: [], currency: "ZZZ" },
      [WORK]: { ...keptWorked, monthly: 0 },
    });
    expect(
      wrapper!
        .findAll(".col-xl-4 .card")[0]!
        .findAll("li")
        .map((li) => li.text()),
    ).toEqual(["In English and ZZZ, as set for Kestrel Law", "ZZZ\u00a03,337.38 once", "Valid until January 4, 2027"]);
    // Who sees it, without a contact, is the customer.
    expect(wrapper!.findAll(".col-xl-4 .card")[1]!.text()).toContain(
      "The preview is the quote as Kestrel Law will see",
    );
  });

  it("opens its PDF and starts a new quote from it, from More", async () => {
    const router = await open(`/quotes/QUO-2026-0093/edit`, { [WORK]: keptWorked });
    const items = head().findAll(".dropdown-menu .dropdown-item");
    expect(items.map((i) => i.text())).toEqual(["PDF", "Copy into a new quote", "Delete draft"]);
    expect(items[0]!.attributes()).toMatchObject({
      href: "/api/v1/admin/quotes/QUO-2026-0093/pdf",
      target: "_blank",
      rel: "noopener",
    });
    expect(items[1]!.attributes("href")).toBe("/quotes/new?from=QUO-2026-0093");
    await router.push(items[1]!.attributes("href")!);
    await settle();
    expect(wrapper!.get("h1").text()).toBe("New quote");
    expect(value("Title")).toBe("Second office");
    expect(value("Number")).toBe("QUO-2026-0094");
  });

  it("is deleted from More, once asked, and the list says so", async () => {
    const router = await open(`/quotes/QUO-2026-0093/edit`, { [WORK]: keptWorked });
    await head().get('button[aria-label="More"]').trigger("click");
    const shown = once("shown.bs.modal");
    await head().get(".dropdown-menu .text-danger").trigger("click");
    await shown;
    expect(win().get(".modal-title").text()).toBe("Delete QUO-2026-0093?");
    expect(win().get(".modal-body").text()).toBe(
      "Its number is not given to another quote. Activity keeps a line saying it was deleted.",
    );
    expect(
      win()
        .findAll(".modal-footer button")
        .map((b) => b.text()),
    ).toEqual(["Keep it", "Delete draft"]);
    const hidden = once("hidden.bs.modal");
    await win().get("form").trigger("submit");
    await flushPromises();
    expect(asked(fetchMock)).toContain(`DELETE ${QUOTE}`);
    // The list, which says so, once the window has gone.
    expect([toasts(), router.currentRoute.value.name]).toEqual([[], "admin-quote-edit"]);
    await hidden;
    expect([toasts(), router.currentRoute.value.name]).toEqual([["Deleted QUO-2026-0093."], "admin-quotes"]);
  });

  it("goes to the list all the same when the window was closed before the draft was deleted", async () => {
    const late = held();
    const router = await open(`/quotes/QUO-2026-0093/edit`, { [WORK]: keptWorked, [`DELETE ${QUOTE}`]: late.answer });
    const shown = once("shown.bs.modal");
    await head().get(".dropdown-menu .text-danger").trigger("click");
    await shown;
    await win().get("form").trigger("submit");
    const hidden = once("hidden.bs.modal");
    await win().get(".modal-footer button").trigger("click");
    await hidden;
    expect([toasts(), router.currentRoute.value.name]).toEqual([[], "admin-quote-edit"]);
    await late.give(new Response(null, { status: 204 }));
    expect([toasts(), router.currentRoute.value.name]).toEqual([["Deleted QUO-2026-0093."], "admin-quotes"]);
  });

  it("is kept when the window is closed without deleting it", async () => {
    const router = await open(`/quotes/QUO-2026-0093/edit`, { [WORK]: keptWorked });
    const shown = once("shown.bs.modal");
    await head().get(".dropdown-menu .text-danger").trigger("click");
    await shown;
    const hidden = once("hidden.bs.modal");
    await win().get(".modal-footer button").trigger("click");
    await hidden;
    expect(asked(fetchMock)).not.toContain(`DELETE ${QUOTE}`);
    expect(router.currentRoute.value.name).toBe("admin-quote-edit");
  });

  it("says when it could not be deleted, in the window", async () => {
    await open(`/quotes/QUO-2026-0093/edit`, {
      [WORK]: keptWorked,
      [`DELETE ${QUOTE}`]: () => json({ error: "Only a draft can be deleted.", code: "conflict" }, 409),
    });
    const shown = once("shown.bs.modal");
    await head().get(".dropdown-menu .text-danger").trigger("click");
    await shown;
    await win().get("form").trigger("submit");
    await settle();
    expect(win().get(".alert-danger").text()).toBe("Only a draft can be deleted.");
    expect(toasts()).toEqual([]);
  });

  it("has no Delete for a quote that was sent, which says where it stands", async () => {
    await open(`/quotes/QUO-2026-0093/edit`, { [`GET ${QUOTE}`]: { ...kept, status: "pending" }, [WORK]: keptWorked });
    expect(wrapper!.get("h1 .bc-badge").text()).toBe("Pending");
    expect(
      head()
        .findAll(".dropdown-menu .dropdown-item")
        .map((i) => i.text()),
    ).toEqual(["PDF", "Copy into a new quote"]);
  });

  it("is the not-found page, at the address asked for, for a quote nobody has", async () => {
    const router = await open("/quotes/QUO-2026-0009/edit?from=list", {
      "GET /admin/quotes/QUO-2026-0009": () =>
        json({ error: "There is no quote QUO-2026-0009.", code: "not_found" }, 404),
    });
    expect(router.currentRoute.value.name).toBe("admin-not-found");
    expect(router.currentRoute.value.fullPath).toBe("/quotes/QUO-2026-0009/edit?from=list");
  });

  it("says when it could not be read, and when the editor's choices could not", async () => {
    await open(`/quotes/QUO-2026-0093/edit`, {
      [`GET ${QUOTE}`]: () => json({ error: "internal error", code: "internal_error" }, 500),
    });
    expect(wrapper!.get(".alert-danger").text()).toBe("Something went wrong on the server. Try again in a moment.");
    expect(wrapper!.find("form").exists()).toBe(false);
    wrapper!.unmount();
    await open("/quotes/new", {
      "GET /admin/quotes/choices": () => json({ error: "internal error", code: "internal_error" }, 500),
    });
    expect(wrapper!.get(".alert-danger").text()).toBe("Something went wrong on the server. Try again in a moment.");
    expect(wrapper!.find("form").exists()).toBe(false);
    expect(saveButton().attributes("disabled")).toBeDefined();
  });

  it("says when the custom fields could not be read, and shows no form without them", async () => {
    await open(`/quotes/QUO-2026-0093/edit`, {
      "GET /admin/custom-fields": () => json({ error: "Your role cannot see them.", code: "forbidden" }, 403),
    });
    expect(wrapper!.get(".alert-danger").text()).toBe("Your role cannot see them.");
    expect(wrapper!.find("form").exists()).toBe(false);
  });

  it("reads another quote when the address names it, and starts afresh at a new quote's", async () => {
    const router = await open(`/quotes/QUO-2026-0093/edit`, {
      [WORK]: keptWorked,
      "GET /admin/quotes/QUO-2026-0095": { ...kept, number: "QUO-2026-0095", title: "Hosting" },
    });
    await router.push("/quotes/QUO-2026-0095/edit");
    await settle();
    expect(value("Title")).toBe("Hosting");
    expect(value("Customer")).toBe("harbor-pine-dental");
    await router.push("/quotes/new");
    await settle();
    expect(value("Title")).toBe("");
    expect(value("Customer")).toBe("");
    expect(descriptions()).toEqual([""]);
    expect(wrapper!.get("h1").text()).toBe("New quote");
  });

  it("asks nothing more once it is gone", async () => {
    const work = pending();
    await open(`/quotes/QUO-2026-0093/edit`, { [WORK]: work.answer });
    vi.useFakeTimers();
    await typeLine(0, "Network setup, more", "2500");
    wrapper!.unmount();
    wrapper = null;
    const before = works().length;
    await vi.advanceTimersByTimeAsync(300);
    expect(works()).toHaveLength(before);
    const last = fetchMock.mock.calls.filter(([, init]) => init?.method === "POST").at(-1)!;
    expect(last[1]!.signal!.aborted).toBe(true);
  });
});

describe("sending from the editor", () => {
  // Billing, who sends quotes too.
  const sender: Staff = { ...biller, permissions: [...biller.permissions, "quotes.send", "invoices.send"] };
  const email = {
    to: ["billing@harborpine.example"],
    subject: "Quote: Second office",
    message: "Hi Dana,\n\nHere is the quote.",
    attach_pdf: true,
    valid_until: "2027-01-07",
  };
  const OUTGOING = `GET ${QUOTE}/outgoing`;
  const SEND = `POST ${QUOTE}/send`;
  const sendButton = () => wrapper!.findAll(".bc-head .bc-acts button").find((b) => b.text() === "Send")!;
  const headButtons = () =>
    wrapper!
      .findAll(".bc-head .bc-acts > button, .bc-head .bc-acts > .dropdown > button")
      .map((b) => b.text() || b.attributes("aria-label"));

  it("sends a draft as the editor has it, to where it says, and opens the quote's page", async () => {
    const router = await open(
      "/quotes/QUO-2026-0093/edit",
      { [OUTGOING]: email, [SEND]: { ...kept, status: "pending" } },
      sender,
    );
    expect(headButtons()).toEqual(["Save draft", "Send", "More"]);
    expect(sendButton().classes()).toContain("btn-primary");
    await field("Title").setValue("Second office, phones");
    const shown = once("shown.bs.modal");
    await sendButton().trigger("click");
    await shown;
    expect(asked(fetchMock)).toContain(`${OUTGOING}?title=Second+office%2C+phones`);
    expect(win().get(".modal-title").text()).toBe("Send QUO-2026-0093");
    // The editor's Send to, not what the template found.
    expect(
      win()
        .findAll(".bc-admin-to .badge .text-truncate")
        .map((c) => c.text()),
    ).toEqual(["billing@harborpine.example", "dana@harborpine.example"]);
    // The note names whom the quote is for as the editor calls its contact.
    expect(win().get('[role="note"]').text()).toBe(
      "The email’s Review quote button opens this quote only. Dana can approve it there with a typed name, or decline it with a reason.",
    );
    const hidden = once("hidden.bs.modal");
    await win().get("form").trigger("submit");
    await settle();
    await hidden;
    await settle();
    const body = sent(fetchMock, SEND) as { to: string[]; quote: { title: string; lines: unknown[] } };
    expect(body.to).toEqual(["billing@harborpine.example", "dana@harborpine.example"]);
    expect(body.quote.title).toBe("Second office, phones");
    expect(body.quote.lines).toHaveLength(4);
    expect(toasts()).toEqual(["Sent QUO-2026-0093 to billing@harborpine.example, dana@harborpine.example."]);
    expect(router.currentRoute.value.fullPath).toBe("/quotes/QUO-2026-0093");
  });

  it("sends from the Preview's Send, filling the card under what sending will say, as from the head", async () => {
    await open("/quotes/QUO-2026-0093/edit?view=preview", { [OUTGOING]: email }, sender);
    const ready = wrapper!.findAll(".col-xl-4 .card").find((c) => c.get("h2").text() === "Ready to send")!;
    expect(ready.get("ul").classes()).toContain("mb-3");
    const send = ready.get(".d-grid > button");
    expect(send.text()).toBe("Send");
    expect(send.classes()).toEqual(expect.arrayContaining(["btn-primary", "d-inline-flex"]));
    expect(send.find(".bi-send").exists()).toBe(true);
    const shown = once("shown.bs.modal");
    await send.trigger("click");
    await shown;
    expect(win().get(".modal-title").text()).toBe("Send QUO-2026-0093");
  });

  it("keeps the template's addresses when the editor has none", async () => {
    await open("/quotes/QUO-2026-0093/edit", { [`GET ${QUOTE}`]: { ...kept, send_to: [] }, [OUTGOING]: email }, sender);
    const shown = once("shown.bs.modal");
    await sendButton().trigger("click");
    await shown;
    expect(
      win()
        .findAll(".bc-admin-to .badge .text-truncate")
        .map((c) => c.text()),
    ).toEqual(["billing@harborpine.example"]);
  });

  it("saves a new quote first, to number it, then opens the window", async () => {
    const router = await open("/quotes/new?customer=harbor-pine-dental", { [OUTGOING]: email }, sender);
    expect(headButtons()).toEqual(["Save draft", "Send"]);
    await typeLine(0, "Network setup", "500");
    await sendButton().trigger("click");
    await settle();
    expect(asked(fetchMock)).toContain("POST /admin/quotes");
    expect(router.currentRoute.value.fullPath).toBe("/quotes/QUO-2026-0093/edit");
    // The window is made once the quote has its number, after the window that deletes a draft.
    const sending = [...document.body.querySelectorAll(".modal")].find(
      (m) => m.querySelector(".modal-title")?.textContent === "Send QUO-2026-0093",
    )!;
    if (!sending.classList.contains("show")) {
      await new Promise<void>((resolve) => sending.addEventListener("shown.bs.modal", () => resolve(), { once: true }));
    }
    await settle();
    // What was kept is in the editor by then, and the email names what it is for.
    expect(asked(fetchMock)).toContain(`${OUTGOING}?title=Second+office`);
  });

  it("opens no window while a number cannot be read, or a new quote's save is refused", async () => {
    await open(
      "/quotes/new?customer=harbor-pine-dental",
      { "POST /admin/quotes": refused("Choose who the quote is for.", "customer") },
      sender,
    );
    await typeLine(0, "Cabling", "lots");
    await sendButton().trigger("click");
    await settle();
    expect(asked(fetchMock)).not.toContain("POST /admin/quotes");
    await tableRows()[0]!.get('input[aria-label="Rate"]').setValue("125");
    await sendButton().trigger("click");
    await settle();
    expect(asked(fetchMock)).toContain("POST /admin/quotes");
    expect(document.body.querySelector(".modal.show")).toBeNull();
    expect(feedback("Customer").text()).toBe("Choose who the quote is for.");
  });

  it("changes a quote waiting on its customer only as it is sent again, for the same customer", async () => {
    await open(
      "/quotes/QUO-2026-0093/edit",
      { [`GET ${QUOTE}`]: { ...kept, status: "pending", version: 1 }, [OUTGOING]: email },
      sender,
    );
    expect(headButtons()).toEqual(["Send", "More"]);
    expect(wrapper!.get("h1 .bc-badge").text()).toBe("Pending");
    expect((field("Customer").element as HTMLSelectElement).disabled).toBe(true);
    expect(wrapper!.findAll(".dropdown-menu li").map((l) => l.text())).toEqual(["PDF", "Copy into a new quote"]);
  });

  it("opens the page of a quote answered or run out instead", async () => {
    const router = await open("/quotes/QUO-2026-0093/edit", { [`GET ${QUOTE}`]: { ...kept, status: "expired" } });
    expect(router.currentRoute.value.fullPath).toBe("/quotes/QUO-2026-0093");
    expect(wrapper!.text()).toBe("quote page");
  });
});

describe("what approving a quote does", () => {
  const card = () => wrapper!.get('[data-test="approving"]');
  const groupNames = () =>
    card()
      .findAll(".bc-label")
      .map((l) => l.text());
  // Each group's radios, as "(•) label | help".
  const groups = () =>
    card()
      .findAll('[role="radiogroup"]')
      .map((g) =>
        g.findAll(".form-check").map((c) => {
          const on = (c.get("input").element as HTMLInputElement).checked ? "(•)" : "( )";
          const help = c.find(".form-text");
          return `${on} ${c.get("label").text()}${help.exists() ? ` | ${help.text()}` : ""}`;
        }),
      );
  const pick = (label: string) =>
    card()
      .findAll(".form-check")
      .find((c) => c.get("label").text().startsWith(label))!
      .get("input")
      .setValue(true);
  const deposit = () => wrapper!.get('[data-test="deposit"]');
  const asking = () => deposit().get<HTMLInputElement>('input[role="switch"]');
  const percent = () => deposit().get<HTMLInputElement>('input[aria-label="Deposit, percent"]');
  const comesTo = () => deposit().get(".col-7").text();
  const signedCopy = () => card().get('[data-test="signed-copy"]');

  // Harbor & Pine Dental's subscriptions: Website & online store, $320.00 a month charged to their Visa, and Phones,
  // paused and emailed to pay, which the monthly lines can join; and those they cannot: one ended, one yearly, one
  // every three months, one in another currency and one they cancelled.
  const theirs = subscriptionList([
    listed(3, { name: "Old hosting", status: "ended" }),
    listed(4, {
      name: "Website & online store",
      status: "active",
      amount: 32_000,
      monthly: 32_000,
      charges: { status: "on", method: visaKept, charge_on: "issued", fixed: false },
    }),
    listed(5, { name: "Domain", every_unit: "years", monthly: 167 }),
    listed(6, { name: "Backups", every_count: 3 }),
    listed(7, { name: "Hosting in Canada", currency: "CAD" }),
    listed(8, {
      name: "Email",
      cancelled: { at: "2026-12-01T15:00:00Z", by: "Dana Whitfield", reason: "", ends_on: "2026-12-31" },
    }),
    listed(9, { name: "Phones", status: "paused", amount: 9000, monthly: 9000 }),
  ]);

  it("starts with the deposit Settings asks for, and the first subscription the monthly lines can join", async () => {
    await open("/quotes/new?customer=harbor-pine-dental", {
      "GET /admin/quotes/choices": { ...choices, deposit: 25 },
      [WORK]: worked([405_000], { monthly: 15_000 }),
      "GET /admin/subscriptions": theirs,
    });
    expect(asked(fetchMock)).toContain("GET /admin/subscriptions?customer=harbor-pine-dental&limit=100");
    expect(card().get("h2").text()).toBe("When they approve");
    expect(card().get(".bc-sub").text()).toBe("What approving sets going, on its own");
    expect(groupNames()).toEqual(["The one-time part, $4,050.00", "The monthly part, $150.00 a month"]);
    expect(groups()).toEqual([
      [
        "(•) Send the deposit invoice, $1,012.50 | It is drafted now and goes out the moment Dana approves. The other $3,037.50 is invoiced when the work is done.",
        "( ) Invoice all $4,050.00 at once",
        "( ) Nothing yet; I will invoice it",
        "( ) Bill it with the subscription's next invoice",
      ],
      [
        "(•) Add it to Website & online store, which becomes $470.00 a month | From its first run after approval. Charged to Visa ••4242 by autopay, as now.",
        "( ) Add it to Phones, which becomes $240.00 a month | From its first run after approval. Emailed to pay, as now.",
        "( ) Start a subscription of its own",
      ],
    ]);
    // The signed copy is emailed when they approve, unless switched off, as drawn.
    expect(signedCopy().text()).toBe("Email Dana a signed copy when they approve");
    expect(signedCopy().get<HTMLInputElement>('input[role="switch"]').element.checked).toBe(true);
    expect(card().find("hr").exists()).toBe(true);
    expect(deposit().get("h2").text()).toBe("Deposit");
    expect(asking().element.checked).toBe(true);
    expect(percent().element.value).toBe("25");
    expect(comesTo()).toBe("$1,012.50 of $4,050.00");
    expect(deposit().text()).toContain("Invoiced the moment they approve, due on receipt.");
    expect(totals()).toContainEqual(["Deposit on approval, 25%", "$1,012.50"]);

    // Another percent is worked out at once; another subscription, or one of its own, is chosen by its radio.
    await percent().setValue("50");
    expect(comesTo()).toBe("$2,025.00 of $4,050.00");
    expect(groups()[0]![0]).toBe(
      "(•) Send the deposit invoice, $2,025.00 | It is drafted now and goes out the moment Dana approves. The other $2,025.00 is invoiced when the work is done.",
    );
    await pick("Add it to Phones");
    await signedCopy().get('input[role="switch"]').setValue(false);
    await saveButton().trigger("click");
    await settle();
    expect(sent(fetchMock, "POST /admin/quotes")).toMatchObject({
      signed_copy: false,
      one_time_as: "deposit",
      deposit_percent: 50,
      monthly_as: "add",
      subscription: 9,
    });
  });

  it("bills the one-time part with the subscription's first or next invoice, while it bills something monthly", async () => {
    await open("/quotes/new?customer=harbor-pine-dental", {
      [WORK]: worked([405_000], { monthly: 15_000 }),
      "GET /admin/subscriptions": theirs,
    });
    await pick("Bill it with");
    expect(groups()[0]!.at(-1)).toBe("(•) Bill it with the subscription's next invoice");
    await pick("Start a subscription of its own");
    expect(groups()[0]!.at(-1)).toBe("(•) Bill it with the subscription's first invoice");
    await saveButton().trigger("click");
    await settle();
    expect(sent(fetchMock, "POST /admin/quotes")).toMatchObject({ one_time_as: "subscription", monthly_as: "own" });

    // With nothing billed every month there is no subscription to bill it with, and it is invoiced at once.
    await pick("Bill it with");
    vi.useFakeTimers();
    answer(fetchMock, answers({ [WORK]: worked([405_000]) }));
    await typeLine(0, "Cabling", "4050");
    await settle(300);
    expect(groups()[0]).toEqual(["(•) Invoice all $4,050.00 at once", "( ) Nothing yet; I will invoice it"]);
  });

  it.each([
    ["Ledyard Bank ••3307", { method: "bank_account" as const, brand: "", bank: "Ledyard Bank", last4: "3307" }],
    ["PayPal", { method: "paypal" as const, brand: "", bank: "", last4: "" }],
  ])("says a subscription is charged to %s, where autopay charges it", async (name, method) => {
    await open("/quotes/new?customer=harbor-pine-dental", {
      [WORK]: worked([], { monthly: 15_000 }),
      "GET /admin/subscriptions": subscriptionList([
        listed(4, {
          name: "Website & online store",
          status: "active",
          amount: 32_000,
          monthly: 32_000,
          charges: { status: "on", method, charge_on: "issued", fixed: false },
        }),
      ]),
    });
    expect(groups()[0]![0]).toBe(
      `(•) Add it to Website & online store, which becomes $470.00 a month | From its first run after approval. Charged to ${name} by autopay, as now.`,
    );
  });

  it("turns the deposit off by choosing another way, and back on with its percent as it was", async () => {
    await open("/quotes/QUO-2026-0093/edit", {
      [`GET ${QUOTE}`]: { ...kept, one_time_as: "later", signed_copy: false },
      [WORK]: keptWorked,
      "GET /admin/subscriptions": theirs,
    });
    // Kept without the signed copy, which stays off.
    expect(signedCopy().get<HTMLInputElement>('input[role="switch"]').element.checked).toBe(false);
    // Kept as nothing yet, with no deposit: the switch is off, and the deposit is not one of the ways.
    expect(groups()[0]).toEqual([
      "( ) Invoice all $3,337.38 at once",
      "(•) Nothing yet; I will invoice it",
      "( ) Bill it with the subscription's first invoice",
    ]);
    expect(asking().element.checked).toBe(false);
    expect(percent().element.value).toBe("");
    expect(percent().attributes("placeholder")).toBe("25");
    expect(comesTo()).toBe("of the one-time total");
    // Kept with a subscription of its own, which stays chosen while there are others to join.
    expect(groups()[1]!.at(-1)).toBe("(•) Start a subscription of its own");

    await asking().setValue(true);
    expect(groups()[0]![0]).toBe(
      "(•) Send the deposit invoice | It is drafted now and goes out the moment Dana approves. The other $3,337.38 is invoiced when the work is done.",
    );
    await percent().setValue("50");
    expect(groups()[0]![0]).toMatch(/^\(•\) Send the deposit invoice, \$1,668\.69 \| /);
    expect(totals()).toContainEqual(["Deposit on approval, 50%", "$1,668.69"]);
    await pick("Invoice all");
    expect(asking().element.checked).toBe(false);
    expect(groups()[0]).toEqual([
      "(•) Invoice all $3,337.38 at once",
      "( ) Nothing yet; I will invoice it",
      "( ) Bill it with the subscription's first invoice",
    ]);
    expect(percent().element.value).toBe("50");
    expect(totals().map((r) => r[0])).not.toContain("Deposit on approval, 50%");
    await asking().setValue(true);
    expect(groups()[0]![0]).toMatch(/^\(•\) Send the deposit invoice, \$1,668\.69/);
    await asking().setValue(false);
    expect(groups()[0]![0]).toBe("(•) Invoice all $3,337.38 at once");
    // Typing a percent asks for it again.
    await percent().setValue("40");
    expect(asking().element.checked).toBe(true);
    await saveButton().trigger("click");
    await settle();
    expect(sent(fetchMock, `PUT ${QUOTE}`)).toMatchObject({
      one_time_as: "deposit",
      deposit_percent: 40,
      monthly_as: "own",
      subscription: 0,
      signed_copy: false,
    });
  });

  it("keeps the subscription a draft joins, which is shown when it can no longer take the lines", async () => {
    const legacy = {
      id: 11,
      name: "Legacy care",
      status: "ended" as const,
      amount: 50_000,
      monthly: 50_000,
      charges: null,
      starts_on: "2025-01-01",
    };
    await open("/quotes/QUO-2026-0093/edit", {
      [`GET ${QUOTE}`]: { ...kept, monthly_as: "add", subscription: legacy },
      [WORK]: keptWorked,
      "GET /admin/subscriptions": theirs,
    });
    expect(groups()[1]).toEqual([
      "( ) Add it to Website & online store, which becomes $470.00 a month | From its first run after approval. Charged to Visa ••4242 by autopay, as now.",
      "( ) Add it to Phones, which becomes $240.00 a month | From its first run after approval. Emailed to pay, as now.",
      "(•) Add it to Legacy care, which becomes $650.00 a month | From its first run after approval. Emailed to pay, as now.",
      "( ) Start a subscription of its own",
    ]);
    await saveButton().trigger("click");
    await settle();
    expect(sent(fetchMock, `PUT ${QUOTE}`)).toMatchObject({ monthly_as: "add", subscription: 11 });
    // Chosen afresh with the customer, from what they have now.
    await field("Customer").setValue("kestrel-law");
    await settle();
    expect(groups()[1]).toEqual(["(•) Start a subscription of its own"]);
  });

  it("says what the server refused of it under the part it names, until that part is changed", async () => {
    await open("/quotes/QUO-2026-0093/edit", {
      [WORK]: keptWorked,
      "GET /admin/subscriptions": theirs,
      [`PUT ${QUOTE}`]: refused("A deposit is 1% to 99% of the one-time total.", "deposit_percent"),
    });
    await percent().setValue("100");
    expect(comesTo()).toBe("of the one-time total");
    await saveButton().trigger("click");
    await settle();
    expect(sent(fetchMock, `PUT ${QUOTE}`)).toMatchObject({ one_time_as: "deposit", deposit_percent: 100 });
    expect(percent().classes()).toContain("is-invalid");
    expect(deposit().get(".invalid-feedback").text()).toBe("A deposit is 1% to 99% of the one-time total.");
    // Emptied, the deposit is asked for still, of nothing, for the server to refuse as well.
    await percent().setValue("");
    expect(deposit().find(".invalid-feedback").exists()).toBe(false);
    expect(asking().element.checked).toBe(true);
    await saveButton().trigger("click");
    await settle();
    expect(sent(fetchMock, `PUT ${QUOTE}`)).toMatchObject({ one_time_as: "deposit", deposit_percent: 0 });
    expect(deposit().get(".invalid-feedback").text()).toBe("A deposit is 1% to 99% of the one-time total.");
    await percent().setValue("10");
    expect(deposit().find(".invalid-feedback").exists()).toBe(false);

    for (const [error, name, part, next] of [
      ["Choose what approving does with the one-time part.", "one_time_as", 0, "Nothing yet"],
      ["Choose what approving does with the monthly part.", "monthly_as", 1, "Add it to Phones"],
      ["Phones has ended.", "subscription", 1, "Start a subscription of its own"],
    ] as const) {
      answer(
        fetchMock,
        answers({ [WORK]: keptWorked, "GET /admin/subscriptions": theirs, [`PUT ${QUOTE}`]: refused(error, name) }),
      );
      await saveButton().trigger("click");
      await settle();
      expect(
        card()
          .findAll('[role="alert"]')
          .map((a) => a.text()),
      ).toEqual([error]);
      expect(card().get('[role="alert"]').element.previousElementSibling!.getAttribute("role")).toBe("radiogroup");
      expect(card().findAll('[role="radiogroup"]')[part]!.element.nextElementSibling!.textContent!.trim()).toBe(error);
      await pick(next);
      expect(card().find('[role="alert"]').exists()).toBe(false);
    }
  });

  it("asks for a customer first, and shows only the parts the quote bills", async () => {
    await open("/quotes/new");
    expect(card().text()).toContain(
      "Choose a customer, then say what approving does: invoice the one-time part now or ask for a deposit, and add the monthly lines to their subscription or start one.",
    );
    expect(card().find(".bc-sub").exists()).toBe(false);
    expect(card().find('[role="radiogroup"]').exists()).toBe(false);
    expect(card().find('[data-test="signed-copy"]').exists()).toBe(false);
    expect(asked(fetchMock).some((a) => a.startsWith("GET /admin/subscriptions"))).toBe(false);
    wrapper!.unmount();

    // Nothing monthly: the one-time part alone, and the deposit's help says "they" for a customer with no contact.
    await open("/quotes/new?customer=kestrel-law", {
      "GET /admin/quotes/choices": { ...choices, deposit: 20 },
      [WORK]: worked([100_000]),
    });
    expect(groupNames()).toEqual(["The one-time part, ZZZ\u00a01,000.00"]);
    expect(groups()[0]![0]).toBe(
      "(•) Send the deposit invoice, ZZZ\u00a0200.00 | It is drafted now and goes out the moment they approve. The other ZZZ\u00a0800.00 is invoiced when the work is done.",
    );
    expect(signedCopy().text()).toBe("Email them a signed copy when they approve");
    wrapper!.unmount();

    // Monthly alone: the monthly part alone, with a subscription of its own when theirs cannot be read.
    await open("/quotes/new?customer=harbor-pine-dental", {
      [WORK]: worked([], { monthly: 15_000 }),
      "GET /admin/subscriptions": () => json({ error: "internal error", code: "internal_error" }, 500),
    });
    expect(groupNames()).toEqual(["The monthly part, $150.00 a month"]);
    expect(groups()).toEqual([["(•) Start a subscription of its own"]]);
  });

  it("keeps the subscriptions of the customer last chosen, whichever answers first", async () => {
    const slow = pending();
    const retainer = listed(12, {
      name: "Retainer",
      currency: "ZZZ",
      customer: { slug: "kestrel-law", name: "Kestrel Law" },
    });
    await open("/quotes/new?customer=harbor-pine-dental", {
      [WORK]: worked([100_000], { monthly: 15_000 }),
      "GET /admin/subscriptions?customer=harbor-pine-dental&limit=100": slow.answer,
      "GET /admin/subscriptions?customer=kestrel-law&limit=100": subscriptionList([retainer]),
    });
    await field("Customer").setValue("kestrel-law");
    await settle();
    slow.release(json(theirs));
    await settle();
    expect(groups()[1]).toEqual([
      "(•) Add it to Retainer, which becomes ZZZ\u00a01,100.00 a month | From its first run after approval. Emailed to pay, as now.",
      "( ) Start a subscription of its own",
    ]);
    // One that fails too late is let go of as well.
    wrapper!.unmount();
    const failing = pending();
    await open("/quotes/new?customer=harbor-pine-dental", {
      [WORK]: worked([100_000], { monthly: 15_000 }),
      "GET /admin/subscriptions?customer=harbor-pine-dental&limit=100": failing.answer,
      "GET /admin/subscriptions?customer=kestrel-law&limit=100": subscriptionList([retainer]),
    });
    await field("Customer").setValue("kestrel-law");
    await settle();
    failing.release(json({ error: "internal error", code: "internal_error" }, 500));
    await settle();
    expect(groups()[1]![0]).toMatch(/^\(•\) Add it to Retainer/);
  });

  it("keeps a subscription of its own chosen while the customer's are read", async () => {
    const slow = pending();
    const draft = {
      ...kept,
      monthly_as: "add" as const,
      subscription: { id: 5, name: "Website care", monthly: 7900, charges: null },
    };
    await open("/quotes/QUO-2026-0093/edit", {
      [`GET ${QUOTE}`]: draft,
      [WORK]: worked([100_000], { monthly: 15_000 }),
      "GET /admin/subscriptions?customer=kestrel-law&limit=100": slow.answer,
    });
    await field("Customer").setValue("kestrel-law");
    await settle();
    await pick("Start a subscription of its own");
    slow.release(json(subscriptionList([listed(12, { name: "Retainer", currency: "ZZZ" })])));
    await settle();
    expect(groups()[1]!.map((o) => o.slice(0, 32))).toEqual([
      "( ) Add it to Retainer, which be",
      "(•) Start a subscription of its ",
    ]);
  });

  it("previews the deposit under the total, and says so in the checks", async () => {
    await open("/quotes/QUO-2026-0093/edit?view=preview", {
      [`GET ${QUOTE}`]: { ...kept, one_time_as: "deposit", deposit_percent: 50, deposit: 166_869 },
      [WORK]: keptWorked,
    });
    const sheet = wrapper!.get(".bc-sheet");
    expect(sheet.findAll(".bc-totals .due").map((d) => d.text())).toEqual(["Deposit on approval, 50%", "$1,668.69"]);
    const checks = wrapper!.findAll(".col-xl-4 .card");
    expect(checks[0]!.findAll("li").map((li) => li.text())).toContain("A 50% deposit, $1,668.69, invoiced on approval");
    expect(checks[1]!.text()).toContain(
      "The preview is the quote as Dana Whitfield will see it: the one-time lines and the monthly ones apart, and the deposit under the total.",
    );
  });
});

describe("the quote's custom fields", () => {
  // A purchase order on quotes, required while the customer's PO required is yes.
  const quotePO: CustomField = {
    ...wantedBy,
    id: 8,
    kind: "text",
    name: "Quote PO",
    var: "quote_po",
    required: true,
    required_when: "po_required",
  };
  const shownRequired: CustomField = { ...poRequired, on_pdf: true };
  const fields = { "GET /admin/custom-fields": { items: [...drawn(), quotePO] } };
  const col = (label: string) => labelled(label).col;

  it("asks for those on quotes at the end of Customer and dates, required as the customer says", async () => {
    await open("/quotes/QUO-2026-0093/edit", {
      ...fields,
      [`GET ${QUOTE}`]: { ...kept, fields: { wanted_by: "2027-01-15" } },
      "GET /admin/customers/harbor-pine-dental": { ...harbor, fields: { po_required: "yes" } },
    });
    const card = wrapper!.findAll(".card").find((c) => c.find("h2").text() === "Customer and dates")!;
    expect(
      card
        .findAll(".form-label")
        .slice(-3)
        .map((l) => l.text().replace(/\s+/g, " ")),
    ).toEqual(["Prepared by", "Wanted by (optional)", "Quote PO *"]);
    expect(col("Wanted by").classes()).toEqual(["col-md-6", "col-xl-4"]);
    expect(col("Wanted by").get(".form-text").text()).toBe("A custom field, set in Settings › Custom fields.");
    expect(value("Wanted by")).toBe("2027-01-15");
  });

  it("saves every field, and says under one what the server refused", async () => {
    let refusal = true;
    await open("/quotes/QUO-2026-0093/edit", {
      ...fields,
      [`PUT ${QUOTE}`]: () =>
        refusal
          ? json(
              {
                error: "Wanted by takes a date, as YYYY-MM-DD.",
                code: "validation_failed",
                details: { field: "fields.wanted_by" },
              },
              422,
            )
          : json(kept),
    });
    await field("Quote PO").setValue("PO-77");
    await saveButton().trigger("click");
    await settle();
    expect((sent(fetchMock, `PUT ${QUOTE}`) as { fields: unknown }).fields).toEqual({
      wanted_by: "",
      quote_po: "PO-77",
    });
    expect(feedback("Wanted by").text()).toBe("Wanted by takes a date, as YYYY-MM-DD.");
    expect(wrapper!.find(".alert-danger").exists()).toBe(false);
    refusal = false;
    await saveButton().trigger("click");
    await settle();
    expect(feedback("Wanted by").exists()).toBe(false);
  });

  it("saves one that takes several as none of them while none is chosen", async () => {
    const sites: CustomField = {
      ...wantedBy,
      id: 9,
      kind: "several_of",
      name: "Sites",
      var: "sites",
      choices: ["Main Street", "Harbor Road"],
    };
    await open("/quotes/QUO-2026-0093/edit", { "GET /admin/custom-fields": { items: [sites] } });
    await saveButton().trigger("click");
    await settle();
    expect(sent(fetchMock, `PUT ${QUOTE}`)).toMatchObject({ fields: { sites: [] } });
  });

  it("previews them as the quote sent will print them", async () => {
    await open("/quotes/QUO-2026-0093/edit?view=preview", {
      "GET /admin/custom-fields": { items: [shownRequired, wantedBy, quotePO] },
      [`GET ${QUOTE}`]: { ...kept, fields: { wanted_by: "2027-01-15", quote_po: "PO-77" } },
      [WORK]: worked([240_000, 15_000, 124_000, -36_400]),
    });
    const sheet = wrapper!.get(".bc-sheet");
    expect(sheet.findAll(".bc-sheet-facts dt").map((d) => d.text())).toEqual([
      "Quote",
      "Date",
      "Valid until",
      "Wanted by",
      "Quote PO",
    ]);
    expect(
      sheet
        .findAll(".bc-sheet-facts dd")
        .map((d) => d.text())
        .slice(3),
    ).toEqual(["Jan 15, 2027", "PO-77"]);
    // The customer's PO required, shown on the PDF, is no until it is yes.
    expect(sheet.get(".bc-sheet-party").text()).toContain("PO required: No");
  });
});
