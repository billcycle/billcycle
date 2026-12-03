// SPDX-License-Identifier: Apache-2.0
import { DOMWrapper, flushPromises, mount, type VueWrapper } from "@vue/test-utils";
import { afterEach, beforeEach, describe, expect, it, vi } from "vitest";
import { createMemoryHistory, createRouter, type Router } from "vue-router";

import { answer, asked, held, sent, type Answers } from "@/__tests__/answer";
import { notices } from "@/__tests__/notices";
import { json, sam } from "@/__tests__/staff";
import PageView from "@/components/PageView.vue";
import { app } from "@/content/app";
import { accountManager, drawn, poNumber, poRequired } from "@/features/custom-fields/__tests__/fields";
import type { CustomField } from "@/features/custom-fields/api";
import { harbor, juniper } from "@/features/customers/__tests__/customers";
import type { Customer } from "@/features/customers/api";
import type { Draft, Email, Tax } from "@/features/invoices/api";
import { move, unbilledMove } from "@/features/projects/__tests__/projects";
import type { Project } from "@/features/projects/api";
import InvoiceEditView from "@/features/invoices/InvoiceEditView.vue";
import { autopaid, autopayOff, staffAutopay } from "@/features/payments/__tests__/payments";
import { useAdminSessionStore, type Staff } from "@/stores/adminSession";
import { useTitleStore } from "@/stores/title";
import { useToastsStore } from "@/stores/toasts";

import { choices, draft, product, schedule, sentInvoice, worked } from "./invoices";

const fetchMock = vi.fn<typeof fetch>();
beforeEach(() => {
  vi.stubGlobal("fetch", fetchMock);
  localStorage.clear();
});
// noted is what the search box lists as opened lately.
const noted = (): unknown => JSON.parse(localStorage.getItem(`${app.openedKey}-${sam.id}`) ?? "[]");
let wrapper: VueWrapper | null = null;
// jsdom's own offsetParent, which a test that lays the page out for itself puts back.
const offsetParent = Object.getOwnPropertyDescriptor(HTMLElement.prototype, "offsetParent")!;
afterEach(() => {
  wrapper?.unmount();
  wrapper = null;
  fetchMock.mockReset();
  vi.unstubAllGlobals();
  vi.useRealTimers();
  Object.defineProperty(HTMLElement.prototype, "offsetParent", offsetParent);
});

const biller: Staff = { ...sam, role: "billing", permissions: ["customers.read", "documents.write"] };
// sender is Billing as it is: a role that writes invoices and sends them.
const sender: Staff = { ...biller, permissions: [...biller.permissions, "invoices.send"] };

// Kestrel Law, in Vermont, on Net 30.
const kestrel: Customer = {
  ...harbor,
  slug: "kestrel-law",
  name: "Kestrel Law",
  contact: "Maya Brooks",
  email: "billing@kestrel.example",
  send_to: ["billing@kestrel.example"],
  address_line2: "",
  city: "Burlington",
  region: "VT",
  postcode: "05401",
  terms_days: 30,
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

const WORK = "POST /admin/invoices/work-out";
const DRAFT = "/admin/invoices/drafts/4";
// What the server works out for the draft as it was kept.
const draftWorked = worked([50_000, 62_000, -11_200], {
  subtotal: 100_800,
  taxes: draft.taxes,
  tax_total: 3069,
  total: 103_869,
});
const refused = (error: string, field?: string) => () =>
  json({ error, code: "validation", details: field ? { field } : {} }, 422);
const failing = () => json({ error: "internal error", code: "internal_error" }, 500);
// pending is an answer that never comes, or comes when it is let go.
function pending(): { answer: () => Response; release: (r: Response) => void } {
  let release: (r: Response) => void = () => {};
  const waiting = new Promise<Response>((resolve) => (release = resolve));
  return { answer: () => waiting as unknown as Response, release: (r) => release(r) };
}

// The email the customer's template writes for the draft as kept, which sending numbers INV-2026-0004.
const email: Email = {
  to: ["billing@harborpine.example", "dana@harborpine.example"],
  subject: "New invoice: Website care, December",
  message: "Hi Dana,\n\n\nHere is invoice INV-2026-0004, for Website care, December.\n",
  number: "INV-2026-0004",
  attach_pdf: true,
  paying: [],
  credit: 0,
};

const answers = (more: Answers = {}): Answers => ({
  "GET /admin/invoices/choices": choices,
  "GET /admin/custom-fields": { items: [] },
  "GET /admin/customers/harbor-pine-dental": harbor,
  "GET /admin/customers/kestrel-law": kestrel,
  "GET /admin/payments/autopay/harbor-pine-dental": autopayOff(),
  "GET /admin/payments/autopay/kestrel-law": autopayOff(),
  [WORK]: worked([]),
  "POST /admin/invoices": draft,
  [`GET ${DRAFT}`]: draft,
  [`PUT ${DRAFT}`]: draft,
  [`DELETE ${DRAFT}`]: () => new Response(null, { status: 204 }),
  [`GET ${DRAFT}/email`]: email,
  "GET /admin/invoices/overdue": { count: 0 },
  "GET /admin/products": { items: [product()], total: 1, limit: 100, offset: 0 },
  ...more,
});

const Blank = { template: "<p>page</p>" };
async function open(at: string, more: Answers = {}, me: Staff = biller): Promise<Router> {
  useAdminSessionStore().me = me;
  answer(fetchMock, answers(more));
  const router = createRouter({
    history: createMemoryHistory(),
    routes: [
      { path: "/invoices", name: "admin-invoices", component: Blank },
      { path: "/invoices/new", name: "admin-invoice-new", component: InvoiceEditView },
      { path: "/invoices/drafts/:id(\\d+)", name: "admin-invoice-draft", component: InvoiceEditView },
      { path: "/invoices/:number", name: "admin-invoice", component: Blank },
      { path: "/customers/:slug", name: "admin-customer", component: Blank },
      { path: "/projects/:id", name: "admin-project", component: Blank },
      { path: "/quotes/:number", name: "admin-quote", component: Blank },
      { path: "/settings/templates/:kind", name: "admin-settings-template", component: Blank },
      { path: "/:pathMatch(.*)*", name: "admin-not-found", component: { template: "<p>Page not found</p>" } },
    ],
  });
  await router.push(at);
  // Shown as the frame shows it: each draft is a page of its own, and so is a new invoice's, which stays as it takes the
  // address of the draft it is first saved as.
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

// field is the control a label names; tag tells apart two labels with the same words.
function labelled(label: string, tag = ""): { control: DOMWrapper<HTMLElement>; col: DOMWrapper<HTMLElement> } {
  for (const l of wrapper!.findAll("label")) {
    const words = l
      .text()
      .replace(/\s*\*$/, "")
      .replace(/\s*\(optional\)$/, "")
      .trim();
    const control = wrapper!.find<HTMLElement>(`[id="${l.attributes("for")}"]`);
    if (words === label && control.exists() && (!tag || control.element.tagName.toLowerCase() === tag)) {
      return { control, col: new DOMWrapper(l.element.parentElement!) };
    }
  }
  throw new Error(`no field called ${label}`);
}
const field = (label: string, tag = "") => labelled(label, tag).control;
const value = (label: string, tag = "") => (field(label, tag).element as HTMLInputElement).value;
const feedback = (label: string, tag = "") => labelled(label, tag).col.find(".invalid-feedback");
const chips = () => wrapper!.findAll(".bc-admin-to .badge .text-truncate").map((s) => s.text());
const tableRows = () => wrapper!.findAll("table.bc-lines-edit tbody tr");
const descriptions = () =>
  tableRows().map((tr) => (tr.get('[data-part="description"]').element as HTMLInputElement).value);
const amounts = () => tableRows().map((tr) => tr.get("td.bc-money").text());
const totals = () =>
  wrapper!
    .findAll(".bc-admin-totals .bc-row-line")
    .map((r) => [...r.element.children].map((c) => c.textContent!.trim()));
const linesSub = () =>
  wrapper!
    .findAll(".card-header")
    .find((h) => h.text().startsWith("Lines"))!
    .get(".bc-sub")
    .text();
const saveButton = () => wrapper!.findAll(".bc-head .bc-acts button").find((b) => b.text() === "Save draft")!;
// The Reminders card's switch, and the line under it.
const reminding = () => field("Send reminders").element as HTMLInputElement;
const remindersLine = () => wrapper!.get(`[id="${field("Send reminders").attributes("aria-describedby")}"]`).text();
const works = () => asked(fetchMock).filter((a) => a === WORK);
const toasts = () => useToastsStore().items.map((t) => t.message);
// once is when the window next says it has opened or closed: Bootstrap takes a moment over each.
async function once(event: "shown.bs.modal" | "hidden.bs.modal"): Promise<void> {
  const el = document.body.querySelector(".modal")!;
  await new Promise<void>((resolve) => el.addEventListener(event, () => resolve(), { once: true }));
  await flushPromises();
}
const win = () => new DOMWrapper(document.body.querySelector<HTMLElement>(".modal")!);
// opened is the window that is open, once it has finished opening, which is when it takes the focus: one drawn already
// open says so as it is drawn, before anybody could wait on it.
async function opened(): Promise<DOMWrapper<HTMLElement>> {
  for (let tries = 0; tries < 100; tries++) {
    const open = document.body.querySelector<HTMLElement>(".modal.show");
    if (open?.contains(document.activeElement)) {
      return new DOMWrapper(open);
    }
    await new Promise((resolve) => setTimeout(resolve, 10));
  }
  throw new Error("no window opened");
}
// The table is taken to be what is on the screen, as it is from md up; jsdom lays nothing out.
function onTheScreen(): void {
  Object.defineProperty(HTMLElement.prototype, "offsetParent", {
    configurable: true,
    get(this: HTMLElement) {
      return this.closest("table") ? document.body : null;
    },
  });
}
async function typeLine(row: number, description: string, price: string, more: { quantity?: string } = {}) {
  const tr = tableRows()[row]!;
  await tr.get('[data-part="description"]').setValue(description);
  if (more.quantity !== undefined) {
    await tr.get('input[aria-label="Quantity"]').setValue(more.quantity);
  }
  await tr.get('input[aria-label="Rate"]').setValue(price);
}

describe("a new invoice", () => {
  it("is dated today, on the terms new customers start with, with one empty line to type on", async () => {
    await open("/invoices/new");
    expect(wrapper!.get("h1").text()).toBe("New invoice");
    expect(wrapper!.find("h1 .bc-badge").exists()).toBe(false);
    expect(wrapper!.get(".bc-head .bc-sub").text()).toBe("No number until it is sent");
    expect(useTitleStore().own).toBe("New invoice");
    expect(useTitleStore().crumb).toBe("");
    expect(wrapper!.findAll(".bc-head .bc-acts button").map((b) => b.text())).toEqual(["Save draft"]);
    const views = wrapper!.findAll(".bc-tabs a");
    expect(views.map((a) => a.text())).toEqual(["Edit", "Preview"]);
    expect(views[0]!.attributes("aria-current")).toBe("page");
    expect(views[1]!.attributes("href")).toBe("/invoices/new?view=preview");

    expect(
      field("Customer")
        .findAll("option")
        .map((o) => o.text()),
    ).toEqual(["Choose a customer", "Harbor & Pine Dental", "Kestrel Law"]);
    expect(value("Customer")).toBe("");
    expect(field("Send to").attributes("placeholder")).toBe("Filled in with the customer");
    expect(field("Title").attributes("placeholder")).toBe("What it is for, printed on the invoice");
    expect(value("Issue date")).toBe("2026-12-08");
    expect(
      field("Terms", "select")
        .findAll("option")
        .map((o) => o.text()),
    ).toEqual(["Due on receipt", "Net 7", "Net 15", "Net 30", "Net 45", "Net 60"]);
    expect(value("Terms", "select")).toBe("30");
    expect(value("Due")).toBe("2027-01-07");
    expect(value("Number")).toBe("INV-2026-0002");
    expect(field("Number").attributes("readonly")).toBeDefined();
    expect(labelled("Number").col.get(".form-text").text()).toBe("Given when it is sent");

    expect(linesSub()).toBe(
      "Drag to reorder. Products bring their price, and whether they are taxable; the customer’s address sets the rate.",
    );
    expect(descriptions()).toEqual([""]);
    // With nothing typed on it, the line comes to nothing, and its rate shows nothing in the currency's places.
    expect(amounts()).toEqual(["$0.00"]);
    expect(tableRows()[0]!.get("td.bc-money").classes()).not.toContain("text-body-secondary");
    expect(tableRows()[0]!.get('input[aria-label="Rate"]').attributes("placeholder")).toBe("0.00");
    expect((tableRows()[0]!.get('input[aria-label="Rate"]').element as HTMLInputElement).value).toBe("");
    expect(totals()).toEqual([
      ["Subtotal", "$0.00"],
      ["Sales tax", "From the customer’s address"],
      ["Total", "$0.00"],
    ]);
    expect(value("Terms", "textarea")).toBe("Payment is due within 30 days.");
    expect(labelled("Terms", "textarea").col.get(".form-text").text()).toBe(
      "Written from the terms, until it is changed for this invoice.",
    );
    // The totals are asked for at once, with what they need and nothing else.
    expect(works()).toHaveLength(1);
    expect(sent(fetchMock, WORK)).toEqual({
      customer: "",
      send_to: [],
      title: "",
      issued_on: "2026-12-08",
      terms_days: 30,
      due_on: "",
      note: "",
      terms_text: "",
      lines: [],
    });
  });

  it("puts a dash for what a line comes to until it can be worked out", async () => {
    await open("/invoices/new");
    // A rate with nothing it is for is not worked out.
    await tableRows()[0]!.get('input[aria-label="Rate"]').setValue("150");
    await flushPromises();
    expect(amounts()).toEqual(["—"]);
    expect(tableRows()[0]!.get("td.bc-money").classes()).toContain("text-body-secondary");
  });

  it("goes where the chosen customer's invoices go, on their terms, and lets go of them when none is chosen", async () => {
    await open("/invoices/new");
    await field("Customer").setValue("harbor-pine-dental");
    await settle();
    expect(asked(fetchMock)).toContain("GET /admin/customers/harbor-pine-dental");
    expect(chips()).toEqual(["billing@harborpine.example", "dana@harborpine.example"]);
    expect(field("Send to").attributes("placeholder")).toBe("Add a recipient");
    expect(value("Terms", "select")).toBe("15");
    expect(value("Due")).toBe("2026-12-23");
    expect(linesSub()).toBe(
      "Drag to reorder. Products bring their price, and whether they are taxable; Harbor & Pine Dental’s address sets the rate.",
    );
    await field("Customer").setValue("kestrel-law");
    await settle();
    expect(chips()).toEqual(["billing@kestrel.example"]);
    expect(value("Terms", "select")).toBe("30");
    await field("Customer").setValue("");
    await settle();
    expect(chips()).toEqual([]);
    expect(field("Send to").attributes("placeholder")).toBe("Filled in with the customer");
    expect(linesSub()).toContain("the customer’s address sets the rate.");
  });

  it("keeps the terms, the due day and the addresses set while the chosen customer is read", async () => {
    const slow = pending();
    await open("/invoices/new", { "GET /admin/customers/harbor-pine-dental": slow.answer });
    await field("Customer").setValue("harbor-pine-dental");
    await field("Terms", "select").setValue("45");
    await field("Due").setValue("2027-02-01");
    slow.release(json(harbor));
    await settle();
    expect(value("Terms", "select")).toBe("45");
    expect(value("Due")).toBe("2027-02-01");
    expect(chips()).toEqual(["billing@harborpine.example", "dana@harborpine.example"]);
    wrapper!.unmount();

    const late = pending();
    await open("/invoices/new", { "GET /admin/customers/harbor-pine-dental": late.answer });
    await field("Customer").setValue("harbor-pine-dental");
    await field("Send to").setValue("ap@harborpine.example");
    await field("Send to").trigger("keydown", { key: "Enter" });
    late.release(json(harbor));
    await settle();
    expect(chips()).toEqual(["ap@harborpine.example"]);
    expect(value("Terms", "select")).toBe("15");
  });

  it("starts with the customer a customer's page asks for, and with none it cannot invoice", async () => {
    await open("/invoices/new?customer=harbor-pine-dental");
    expect(value("Customer")).toBe("harbor-pine-dental");
    expect(chips()).toEqual(["billing@harborpine.example", "dana@harborpine.example"]);
    wrapper!.unmount();
    await open("/invoices/new?customer=gone-co");
    expect(value("Customer")).toBe("");
    expect(asked(fetchMock)).not.toContain("GET /admin/customers/gone-co");
  });

  it("says when the customer could not be read, under the field, until another is chosen", async () => {
    await open("/invoices/new", {
      "GET /admin/customers/kestrel-law": () => json({ error: "internal error", code: "internal_error" }, 500),
    });
    await field("Customer").setValue("kestrel-law");
    await settle();
    expect(field("Customer").classes()).toContain("is-invalid");
    expect(feedback("Customer").text()).toBe("Something went wrong on the server. Try again in a moment.");
    expect(chips()).toEqual([]);
    await field("Customer").setValue("harbor-pine-dental");
    await settle();
    expect(feedback("Customer").exists()).toBe(false);
  });

  it.each<[string, () => Response, () => Response]>([
    ["read", () => json(kestrel), () => json(staffAutopay())],
    ["refused", failing, failing],
  ])("keeps to the customer last chosen when what it asked of the one before is %s late", async (_what, c, a) => {
    const before = pending();
    const autopayBefore = pending();
    await open("/invoices/new", {
      "GET /admin/customers/kestrel-law": before.answer,
      "GET /admin/payments/autopay/kestrel-law": autopayBefore.answer,
    });
    await field("Customer").setValue("kestrel-law");
    await field("Customer").setValue("harbor-pine-dental");
    await settle();
    before.release(c());
    autopayBefore.release(a());
    await settle();
    expect(value("Customer")).toBe("harbor-pine-dental");
    expect(chips()).toEqual(["billing@harborpine.example", "dana@harborpine.example"]);
    expect(value("Terms", "select")).toBe("15");
    expect(feedback("Customer").exists()).toBe(false);
    expect(wrapper!.get('[data-test="autopay-card"] .card-body').text()).toBe(
      "Harbor & Pine Dental does not pay by autopay: they pay this invoice from the email or the portal.",
    );
  });

  it("works the totals out a moment after the lines change, from the lines ready to be", async () => {
    await open("/invoices/new?customer=harbor-pine-dental", {
      [WORK]: worked([30_000], { taxes: [maine(30_000, 1650)], tax_total: 1650, total: 31_650 }),
    });
    vi.useFakeTimers();
    const before = works().length;
    await typeLine(0, "Cabling", "150", { quantity: "2" });
    await tableRows()[0]!.get('select[aria-label="Tax"]').setValue("true");
    await settle(299);
    expect(works()).toHaveLength(before);
    await settle(1);
    expect(works()).toHaveLength(before + 1);
    expect(sent(fetchMock, WORK)).toMatchObject({
      customer: "harbor-pine-dental",
      send_to: [],
      title: "",
      terms_days: 15,
      lines: [
        {
          kind: "item",
          product: "",
          description: "Cabling",
          details: "",
          quantity: 2000,
          unit_price: 15_000,
          taxable: true,
          discount_percent: 0,
          discount_amount: 0,
        },
      ],
    });
    expect(amounts()).toEqual(["$300.00"]);
    expect(totals()).toEqual([
      ["Subtotal", "$300.00"],
      ["Maine sales tax 5.5%", "$16.50"],
      ["Total", "$316.50"],
    ]);
    // What the totals do not need asks nothing.
    await field("Title").setValue("Office move");
    await field("Note to the customer").setValue("Thank you.");
    await settle(300);
    expect(works()).toHaveLength(before + 1);
    // Nothing is asked while the issue day is empty.
    await field("Issue date").setValue("");
    await settle(300);
    expect(works()).toHaveLength(before + 1);
  });

  it.each<[string, () => Response]>([
    ["worked out", () => json(worked([10_000]))],
    ["refused", refused("A rate is 10,000,000.00 at most.", "lines")],
  ])("keeps only the answer to the last asking when the one given up is %s late", async (_what, late) => {
    const first = pending();
    await open("/invoices/new?customer=harbor-pine-dental");
    vi.useFakeTimers();
    answer(fetchMock, answers({ [WORK]: first.answer }));
    await typeLine(0, "Cabling", "100");
    await settle(300);
    answer(fetchMock, answers({ [WORK]: worked([20_000]) }));
    await tableRows()[0]!.get('input[aria-label="Rate"]').setValue("200");
    await settle(300);
    expect(amounts()).toEqual(["$200.00"]);
    first.release(late());
    await settle();
    expect(amounts()).toEqual(["$200.00"]);
    expect(wrapper!.find(".bc-admin-totals .text-danger").exists()).toBe(false);
    const signals = fetchMock.mock.calls.filter(([, init]) => init?.method === "POST").map(([, init]) => init!.signal!);
    expect(signals.at(-2)!.aborted).toBe(true);
  });

  it("names the tax on lines with nothing taxable, and says why there is none", async () => {
    // The customer's terms come a moment after the page, and the totals are asked for a moment after that.
    vi.useFakeTimers();
    const at = async (path: string, more: Answers = {}): Promise<void> => {
      wrapper?.unmount();
      await open(path, more);
      await settle(300);
    };
    await at("/invoices/new?customer=harbor-pine-dental", { [WORK]: worked([], { taxes: [maine(0, 0)] }) });
    expect(totals()[1]).toEqual(["Maine sales tax 5.5%", "No taxable lines"]);
    await at("/invoices/new?customer=harbor-pine-dental", { [WORK]: worked([], { none: "exempt" }) });
    expect(totals()[1]).toEqual(["Sales tax", "Exempt"]);
    await at("/invoices/new?customer=harbor-pine-dental", { [WORK]: worked([], { none: "not_registered" }) });
    expect(totals()[1]).toEqual(["Sales tax", "None: not registered in Maine"]);
    await at("/invoices/new?customer=juniper-ridge-veterinary", {
      "GET /admin/invoices/choices": {
        ...choices,
        customers: [...choices.customers, { slug: juniper.slug, name: juniper.name }],
      },
      "GET /admin/customers/juniper-ridge-veterinary": juniper,
      [WORK]: worked([], { none: "no_place" }),
    });
    expect(totals()[1]).toEqual(["Sales tax", "None until the address says where they are"]);
    // No tax and no reason: nothing to say.
    await at("/invoices/new?customer=harbor-pine-dental");
    expect(totals()).toEqual([
      ["Subtotal", "$0.00"],
      ["Total", "$0.00"],
    ]);
    await at("/invoices/new", { [WORK]: worked([], { none: "no_customer" }) });
    expect(totals()[1]).toEqual(["Sales tax", "From the customer’s address"]);
  });

  it("says the lines without the address's rate where the business charges one rate", async () => {
    await open("/invoices/new", { "GET /admin/invoices/choices": { ...choices, tax_by: "one_rate" } });
    expect(linesSub()).toBe("Drag to reorder. Products bring their price, and whether they are taxable.");
  });

  it("fills the empty line in with a product, adds a discount and a blank line, and puts the focus in each", async () => {
    await open("/invoices/new?customer=harbor-pine-dental");
    onTheScreen();
    const menu = () => wrapper!.get(".bc-admin-strip button[data-bs-toggle]");
    await menu().trigger("click");
    await settle();
    await wrapper!.get(".bc-admin-addmenu-list .dropdown-item").trigger("click");
    expect(descriptions()).toEqual(["Desktop workstation"]);
    expect((tableRows()[0]!.get('input[aria-label="Rate"]').element as HTMLInputElement).value).toBe("620.00");

    await wrapper!
      .findAll(".bc-admin-strip button")
      .find((b) => b.text() === "Add a discount")!
      .trigger("click");
    await flushPromises();
    expect(descriptions()).toEqual(["Desktop workstation", "Discount"]);
    expect(document.activeElement).toBe(tableRows()[1]!.get('[data-part="off"]').element);

    await menu().trigger("click");
    await settle();
    await wrapper!
      .findAll(".bc-admin-addmenu > .dropdown-item")
      .find((b) => b.text() === "Blank line")!
      .trigger("click");
    await flushPromises();
    expect(descriptions()).toEqual(["Desktop workstation", "Discount", ""]);
    expect(document.activeElement).toBe(tableRows()[2]!.get('[data-part="description"]').element);

    // A product goes on a line of its own when the last line has something on it.
    await tableRows()[2]!.get('[data-part="description"]').setValue("Setup");
    await menu().trigger("click");
    await settle();
    await wrapper!.get(".bc-admin-addmenu-list .dropdown-item").trigger("click");
    expect(descriptions()).toEqual(["Desktop workstation", "Discount", "Setup", "Desktop workstation"]);
    // The menu's Discount does what Add a discount does.
    await menu().trigger("click");
    await settle();
    await wrapper!
      .findAll(".bc-admin-addmenu > .dropdown-item")
      .find((b) => b.text().startsWith("Discount"))!
      .trigger("click");
    expect(descriptions()).toHaveLength(5);
  });

  it("follows the issue day and the terms with the due day, until a day is typed in it", async () => {
    await open("/invoices/new");
    await field("Issue date").setValue("2026-12-10");
    expect(value("Due")).toBe("2027-01-09");
    await field("Due").setValue("2027-01-31");
    await field("Issue date").setValue("2026-12-12");
    expect(value("Due")).toBe("2027-01-31");
    // Choosing terms makes it follow them again.
    await field("Terms", "select").setValue("45");
    expect(value("Due")).toBe("2027-01-26");
    // A day typed that is the one it would follow to is following.
    await field("Due").setValue("2027-01-31");
    await field("Due").setValue("2027-01-26");
    await field("Issue date").setValue("2026-12-15");
    expect(value("Due")).toBe("2027-01-29");
  });

  it("writes the terms printed from the terms until they are changed, and again once emptied and left", async () => {
    await open("/invoices/new");
    const terms = () => field("Terms", "textarea");
    const help = () => labelled("Terms", "textarea").col.get(".form-text").text();
    await terms().setValue("Payment is due within 30 days. Late payments pay 1.5% a month.");
    expect(help()).toBe("Changed for this invoice. Emptied, it is written from the terms again.");
    await terms().trigger("blur");
    await field("Terms", "select").setValue("15");
    expect(value("Terms", "textarea")).toBe("Payment is due within 30 days. Late payments pay 1.5% a month.");
    // Emptied, it stays empty while it is typed in, and is written from the terms once it is left.
    await terms().setValue("");
    expect(value("Terms", "textarea")).toBe("");
    expect(help()).toBe("Written from the terms, until it is changed for this invoice.");
    await terms().trigger("blur");
    expect(value("Terms", "textarea")).toBe("Payment is due within 15 days.");
    // The terms in words, typed, are the terms in words.
    await terms().setValue("Payment is due within 15 days. ");
    expect(help()).toBe("Written from the terms, until it is changed for this invoice.");
  });

  it("saves a new draft with everything typed, says so, and goes to its address without reading it again", async () => {
    const router = await open("/invoices/new?customer=harbor-pine-dental", { [WORK]: worked([50_000]) });
    await field("Title").setValue("Website care, December");
    await typeLine(0, "Website care", "500");
    await saveButton().trigger("click");
    await settle();
    expect(sent(fetchMock, "POST /admin/invoices")).toEqual({
      customer: "harbor-pine-dental",
      send_to: ["billing@harborpine.example", "dana@harborpine.example"],
      title: "Website care, December",
      issued_on: "2026-12-08",
      terms_days: 15,
      due_on: "",
      note: "",
      terms_text: "",
      reminders: true,
      late_fees: true,
      autopay: false,
      ways_off: [],
      parts: true,
      lines: [
        {
          kind: "item",
          product: "",
          description: "Website care",
          details: "",
          quantity: 1000,
          unit_price: 50_000,
          taxable: false,
          discount_percent: 0,
          discount_amount: 0,
        },
      ],
      fields: {},
    });
    expect(toasts()).toEqual(["Draft saved."]);
    expect(router.currentRoute.value.fullPath).toBe("/invoices/drafts/4");
    expect(asked(fetchMock)).not.toContain(`GET ${DRAFT}`);
    expect(noted()).toEqual(["invoice:4"]);
    expect(wrapper!.get("h1 span").text()).toBe("Draft invoice");
    expect(wrapper!.get("h1 .bc-badge").text()).toBe("Draft");
    expect(wrapper!.get(".bc-head .bc-sub").text()).toBe(
      "Harbor & Pine Dental · Website care, December · no number until it is sent",
    );
    expect(wrapper!.get(".bc-head .bc-sub a").attributes("href")).toBe("/customers/harbor-pine-dental");
    expect(useTitleStore().crumb).toBe("Draft");
    // What was kept is put back in the form.
    expect(descriptions()).toEqual(["Website care", "Desktop workstation", "Discount"]);
    expect(wrapper!.find('.bc-head button[aria-label="More"]').exists()).toBe(true);
  });

  it("saves a blank line as nothing, a due day typed and terms changed as typed", async () => {
    await open("/invoices/new?customer=harbor-pine-dental");
    await field("Due").setValue("2027-01-31");
    await field("Terms", "textarea").setValue("Net 30, by check.");
    await saveButton().trigger("click");
    await settle();
    expect(sent(fetchMock, "POST /admin/invoices")).toMatchObject({
      due_on: "2027-01-31",
      terms_text: "Net 30, by check.",
      lines: [expect.objectContaining({ description: "", unit_price: 0 })],
    });
  });

  it("is reminded as set for the customer, unless it is left out of reminders", async () => {
    await open("/invoices/new");
    expect(wrapper!.findAll(".card-header h2").map((h) => h.text())).toContain("Reminders");
    expect(reminding().checked).toBe(true);
    expect(reminding().disabled).toBe(false);
    expect(remindersLine()).toBe("As set for the customer.");
    await field("Customer").setValue("harbor-pine-dental");
    await settle();
    expect(remindersLine()).toBe("As set for Harbor & Pine Dental.");
    await field("Send reminders").setValue(false);
    await saveButton().trigger("click");
    await settle();
    expect(sent(fetchMock, "POST /admin/invoices")).toMatchObject({ reminders: false });
  });

  it("is left out of reminders with a customer who is, and keeps what it was set to for if they are put back", async () => {
    await open("/invoices/new?customer=harbor-pine-dental", {
      "GET /admin/customers/harbor-pine-dental": { ...harbor, reminders: false },
    });
    expect(reminding().checked).toBe(false);
    expect(reminding().disabled).toBe(true);
    expect(remindersLine()).toBe("Harbor & Pine Dental is left out of reminders, on their page.");
    await saveButton().trigger("click");
    await settle();
    expect(sent(fetchMock, "POST /admin/invoices")).toMatchObject({ reminders: true });
    // Another customer, who is reminded, has it reminded again.
    await field("Customer").setValue("kestrel-law");
    await settle();
    expect(reminding().checked).toBe(true);
    expect(reminding().disabled).toBe(false);
    expect(remindersLine()).toBe("As set for Kestrel Law.");
  });

  it("keeps the preview in the new draft's address when it is saved from there", async () => {
    const router = await open("/invoices/new?customer=harbor-pine-dental&view=preview");
    await saveButton().trigger("click");
    await settle();
    expect(router.currentRoute.value.fullPath).toBe("/invoices/drafts/4?view=preview");
  });

  it("waits to save while a number on a line cannot be read, which is said under it", async () => {
    await open("/invoices/new?customer=harbor-pine-dental");
    await typeLine(0, "Cabling", "lots");
    expect(tableRows()[0]!.get(".invalid-feedback").text()).toBe("Type the rate as a number, such as 125.00.");
    await saveButton().trigger("click");
    await settle();
    expect(asked(fetchMock)).not.toContain("POST /admin/invoices");
    // The form's Enter saves as Save draft does.
    await tableRows()[0]!.get('input[aria-label="Rate"]').setValue("125");
    await wrapper!.get("form").trigger("submit");
    await settle();
    expect(asked(fetchMock)).toContain("POST /admin/invoices");
  });
});

describe("a draft", () => {
  it("opens as it was kept, with what it came to until the server works it out again", async () => {
    const work = pending();
    await open("/invoices/drafts/4", { [WORK]: work.answer });
    expect(asked(fetchMock)).toContain(`GET ${DRAFT}`);
    expect(noted()).toEqual(["invoice:4"]);
    expect(useTitleStore().own).toBe("Draft invoice");
    expect(value("Customer")).toBe("harbor-pine-dental");
    expect(chips()).toEqual(["billing@harborpine.example", "dana@harborpine.example"]);
    expect(value("Title")).toBe("Website care, December");
    expect(value("Issue date")).toBe("2026-12-07");
    expect(value("Terms", "select")).toBe("15");
    expect(value("Due")).toBe("2026-12-22");
    expect(descriptions()).toEqual(["Website care", "Desktop workstation", "Discount"]);
    expect(amounts()).toEqual(["$500.00", "$620.00", "−$112.00"]);
    expect(totals()).toEqual([
      ["Subtotal", "$1,008.00"],
      ["Maine sales tax 5.5%", "$30.69"],
      ["Total", "$1,038.69"],
    ]);
    expect(value("Terms", "textarea")).toBe("Payment is due within 15 days.");
  });

  it("keeps a due day of its own, terms of its own, and a customer since archived among the choices", async () => {
    await open("/invoices/drafts/4", {
      [`GET ${DRAFT}`]: {
        ...draft,
        customer: { slug: "gone-co", name: "Gone Co" },
        terms_days: 20,
        due_on: "2027-01-15",
        terms_text: "Net 20, by check.",
        lines: [],
        taxes: [],
        subtotal: 0,
        tax_total: 0,
        total: 0,
      },
      "GET /admin/customers/gone-co": {
        ...harbor,
        slug: "gone-co",
        name: "Gone Co",
        archived_at: "2026-12-07T16:00:00Z",
      },
    });
    expect(
      field("Customer")
        .findAll("option")
        .map((o) => o.text()),
    ).toEqual(["Choose a customer", "Gone Co", "Harbor & Pine Dental", "Kestrel Law"]);
    expect(
      field("Terms", "select")
        .findAll("option")
        .map((o) => o.text()),
    ).toContain("Net 20");
    expect(value("Terms", "select")).toBe("20");
    expect(value("Due")).toBe("2027-01-15");
    expect(value("Terms", "textarea")).toBe("Net 20, by check.");
    expect(labelled("Terms", "textarea").col.get(".form-text").text()).toBe(
      "Changed for this invoice. Emptied, it is written from the terms again.",
    );
    // A draft kept with no lines has an empty one to type on.
    expect(descriptions()).toEqual([""]);
    expect(wrapper!.get(".bc-head .bc-sub").text()).toBe(
      "Gone Co · Website care, December · no number until it is sent",
    );
  });

  it("says a draft without a title by its customer alone", async () => {
    await open("/invoices/drafts/4", { [`GET ${DRAFT}`]: { ...draft, title: "" }, [WORK]: draftWorked });
    expect(wrapper!.get(".bc-head .bc-sub").text()).toBe("Harbor & Pine Dental · no number until it is sent");
  });

  it("saves its changes with everything, and puts back what was kept", async () => {
    await open("/invoices/drafts/4", {
      [WORK]: draftWorked,
      [`PUT ${DRAFT}`]: { ...draft, title: "Website care, January" },
    });
    await field("Title").setValue("Website care, January");
    await saveButton().trigger("click");
    await settle();
    expect(sent(fetchMock, `PUT ${DRAFT}`)).toMatchObject({
      customer: "harbor-pine-dental",
      title: "Website care, January",
      issued_on: "2026-12-07",
      terms_days: 15,
      due_on: "",
      lines: [
        expect.objectContaining({ description: "Website care", product: "web-care", unit_price: 50_000 }),
        expect.objectContaining({ description: "Desktop workstation", taxable: true }),
        expect.objectContaining({ kind: "discount", discount_percent: 10_000, discount_amount: 0 }),
      ],
    });
    expect(toasts()).toEqual(["Draft saved."]);
    expect(wrapper!.get(".bc-head .bc-sub").text()).toBe(
      "Harbor & Pine Dental · Website care, January · no number until it is sent",
    );
  });

  it("says whose draft was saved once the page has been left", async () => {
    const put = pending();
    const router = await open("/invoices/drafts/4", { [WORK]: draftWorked, [`PUT ${DRAFT}`]: put.answer });
    await saveButton().trigger("click");
    await router.push("/nowhere");
    put.release(json(draft));
    await flushPromises();
    expect(notices()).toEqual(["Harbor & Pine Dental Draft saved."]);
  });

  it("says whose draft was not saved, and why, once the page has been left", async () => {
    const put = held();
    const router = await open("/invoices/drafts/4", { [WORK]: draftWorked, [`PUT ${DRAFT}`]: put.answer });
    await saveButton().trigger("click");
    await router.push("/nowhere");
    await put.give(json({ error: "This invoice was sent, and is kept as it was sent.", code: "conflict" }, 409));
    expect(notices()).toEqual(["Harbor & Pine Dental This invoice was sent, and is kept as it was sent."]);
  });

  it("opens left out of reminders when it was kept so, and is put back in them", async () => {
    await open("/invoices/drafts/4", {
      [WORK]: draftWorked,
      [`GET ${DRAFT}`]: { ...draft, reminders: false },
      [`PUT ${DRAFT}`]: { ...draft, reminders: false },
    });
    expect(reminding().checked).toBe(false);
    expect(reminding().disabled).toBe(false);
    expect(remindersLine()).toBe("As set for Harbor & Pine Dental.");
    await saveButton().trigger("click");
    await settle();
    expect(sent(fetchMock, `PUT ${DRAFT}`)).toMatchObject({ reminders: false });
    await field("Send reminders").setValue(true);
    await saveButton().trigger("click");
    await settle();
    expect(sent(fetchMock, `PUT ${DRAFT}`)).toMatchObject({ reminders: true });
  });

  it("keeps what is typed while it is being saved, takes the rest as kept, and is saved once at a time", async () => {
    const put = pending();
    await open("/invoices/drafts/4", { [WORK]: draftWorked, [`PUT ${DRAFT}`]: put.answer });
    await field("Note to the customer").setValue("  Thank you. ");
    await saveButton().trigger("click");
    await flushPromises();
    expect(saveButton().attributes("disabled")).toBeDefined();
    await wrapper!.get("form").trigger("submit");
    await field("Title").setValue("Typed meanwhile");
    put.release(json({ ...draft, title: "Kept", note: "Thank you." }));
    await settle();
    expect(asked(fetchMock).filter((a) => a === `PUT ${DRAFT}`)).toHaveLength(1);
    expect(value("Title")).toBe("Typed meanwhile");
    expect(value("Note to the customer")).toBe("Thank you.");
    expect(wrapper!.get(".bc-head .bc-sub").text()).toBe("Harbor & Pine Dental · Kept · no number until it is sent");
    expect(saveButton().attributes("disabled")).toBeUndefined();
  });

  it("keeps the lines typed and the customer chosen while it is being saved, and works out what they come to", async () => {
    const put = pending();
    await open("/invoices/drafts/4", { [WORK]: draftWorked, [`PUT ${DRAFT}`]: put.answer });
    await saveButton().trigger("click");
    await field("Customer").setValue("kestrel-law");
    await tableRows()[0]!.get('[data-part="description"]').setValue("Website care, two sites");
    answer(fetchMock, answers({ [WORK]: worked([100_000, 62_000, -16_200]) }));
    put.release(json(draft));
    await settle(400);
    expect(value("Customer")).toBe("kestrel-law");
    expect(chips()).toEqual(["billing@kestrel.example"]);
    expect(descriptions()).toEqual(["Website care, two sites", "Desktop workstation", "Discount"]);
    expect(amounts()).toEqual(["$1,000.00", "$620.00", "−$162.00"]);
    expect(sent(fetchMock, WORK)).toMatchObject({ customer: "kestrel-law" });
  });

  it("says what the server refused under the field it names, until the field is changed", async () => {
    await open("/invoices/drafts/4", {
      [WORK]: draftWorked,
      [`PUT ${DRAFT}`]: refused("“dana@” is not an email address.", "send_to"),
    });
    await saveButton().trigger("click");
    await settle();
    expect(toasts()).toEqual([]);
    expect(feedback("Send to").text()).toBe("“dana@” is not an email address.");
    expect(wrapper!.get(".bc-admin-to").classes()).toContain("is-invalid");
    await wrapper!.findAll(".bc-admin-to .btn-close")[1]!.trigger("click");
    expect(feedback("Send to").exists()).toBe(false);

    for (const [name, label, tag] of [
      ["title", "Title", ""],
      ["issued_on", "Issue date", ""],
      ["terms_days", "Terms", "select"],
      ["due_on", "Due", ""],
      ["note", "Note to the customer", ""],
      ["terms_text", "Terms", "textarea"],
      ["customer", "Customer", ""],
    ] as const) {
      answer(fetchMock, answers({ [WORK]: draftWorked, [`PUT ${DRAFT}`]: refused(`${name} is wrong.`, name) }));
      await saveButton().trigger("click");
      await settle();
      expect(feedback(label, tag).text(), name).toBe(`${name} is wrong.`);
    }
  });

  it("says what the server refused of a line under it, wherever the line is moved, until it is changed", async () => {
    await open("/invoices/drafts/4", {
      [WORK]: draftWorked,
      [`PUT ${DRAFT}`]: refused("A quantity is above nothing.", "lines.1.quantity"),
    });
    await saveButton().trigger("click");
    await settle();
    expect(tableRows()[1]!.get(".invalid-feedback").text()).toBe("A quantity is above nothing.");
    await tableRows()[1]!.get(".bc-handle button").trigger("keydown", { key: "ArrowUp" });
    await flushPromises();
    expect(descriptions()[0]).toBe("Desktop workstation");
    expect(tableRows()[0]!.get(".invalid-feedback").text()).toBe("A quantity is above nothing.");
    expect(tableRows()[1]!.find(".invalid-feedback").exists()).toBe(false);
    await tableRows()[0]!.get('input[aria-label="Quantity"]').setValue("2");
    expect(wrapper!.find("table .invalid-feedback").exists()).toBe(false);
  });

  it("says nothing of a line refused once the line has been taken away", async () => {
    const put = pending();
    await open("/invoices/drafts/4", { [WORK]: draftWorked, [`PUT ${DRAFT}`]: put.answer });
    await saveButton().trigger("click");
    await tableRows()[1]!.get('button[aria-label="Remove the line"]').trigger("click");
    put.release(refused("A quantity is above nothing.", "lines.1.quantity")());
    await settle();
    expect(descriptions()).toEqual(["Website care", "Discount"]);
    expect(wrapper!.find("table .invalid-feedback").exists()).toBe(false);
    expect(wrapper!.find(".alert-danger").exists()).toBe(false);
    expect(saveButton().attributes("disabled")).toBeUndefined();
  });

  it("says a refusal of the lines as a whole under the totals, and one of nothing it shows over the form", async () => {
    await open("/invoices/drafts/4", {
      [WORK]: draftWorked,
      [`PUT ${DRAFT}`]: refused("An invoice can have 200 lines at most.", "lines"),
    });
    await saveButton().trigger("click");
    await settle();
    expect(wrapper!.get(".bc-admin-totals .text-danger").text()).toBe("An invoice can have 200 lines at most.");
    answer(
      fetchMock,
      answers({ [WORK]: draftWorked, [`PUT ${DRAFT}`]: refused("The currency cannot change.", "currency") }),
    );
    await saveButton().trigger("click");
    await settle();
    expect(wrapper!.get(".alert-danger").text()).toBe("The currency cannot change.");
    answer(fetchMock, answers({ [WORK]: draftWorked, [`PUT ${DRAFT}`]: refused("There is no draft 4.") }));
    await saveButton().trigger("click");
    await settle();
    expect(wrapper!.get(".alert-danger").text()).toBe("There is no draft 4.");
  });

  it("says what the totals' asking was refused under the field it names, or under the totals", async () => {
    await open("/invoices/drafts/4", {
      [WORK]: refused("There is no customer harbor-pine-dental.", "customer"),
    });
    expect(feedback("Customer").text()).toBe("There is no customer harbor-pine-dental.");
    wrapper!.unmount();
    await open("/invoices/drafts/4", { [WORK]: refused("An invoice comes to 10,000,000,000.00 at most.", "lines") });
    expect(wrapper!.get(".bc-admin-totals .text-danger").text()).toBe("An invoice comes to 10,000,000,000.00 at most.");
    wrapper!.unmount();
    await open("/invoices/drafts/4", { [WORK]: refused("The tax could not be worked out.") });
    expect(wrapper!.get(".bc-admin-totals .text-danger").text()).toBe("The tax could not be worked out.");
    expect(wrapper!.find(".alert-danger").exists()).toBe(false);
    wrapper!.unmount();
    await open("/invoices/drafts/4", { [WORK]: refused("A rate is 10,000,000.00 at most.", "lines.2.discount") });
    expect(tableRows()[2]!.get(".invalid-feedback").text()).toBe("A rate is 10,000,000.00 at most.");
  });

  it("previews the invoice as the customer will read it, with the number it takes when it is sent", async () => {
    const router = await open("/invoices/drafts/4", { [WORK]: draftWorked });
    await router.push(wrapper!.findAll(".bc-tabs a")[1]!.attributes("href")!);
    await settle();
    expect(router.currentRoute.value.fullPath).toBe("/invoices/drafts/4?view=preview");
    expect(wrapper!.findAll(".bc-tabs a")[1]!.attributes("aria-current")).toBe("page");
    // Hidden by d-none, which d-grid's !important does not overrule as it would v-show's style.
    expect(wrapper!.get("form").classes()).toContain("d-none");
    expect(wrapper!.get("form").classes()).not.toContain("d-grid");
    const sheet = wrapper!.get(".bc-sheet");
    expect(sheet.findAll(".bc-sheet-facts dd").map((d) => d.text())).toEqual([
      "INV-2026-0002",
      "Dec 7, 2026",
      "Dec 22, 2026",
      "Net 15",
    ]);
    expect(sheet.findAll(".bc-lines tbody tr")).toHaveLength(3);
    expect(sheet.findAll(".bc-lines th").map((th) => th.text())).not.toContain("Tax");
    expect(sheet.get(".bc-totals dd.total").text()).toBe("$1,038.69");
    expect(sheet.get(".bc-sheet-party b").text()).toBe("Harbor & Pine Dental");
    expect(sheet.findAll(".bc-sheet-message").map((p) => p.text())).toEqual(["Thank you for your business."]);
    expect(sheet.text()).toContain("TermsPayment is due within 15 days.");
    // Back to Edit, as it was left.
    await router.push(wrapper!.findAll(".bc-tabs a")[0]!.attributes("href")!);
    await settle();
    expect(router.currentRoute.value.fullPath).toBe("/invoices/drafts/4");
    expect(wrapper!.get("form > fieldset").classes()).toContain("d-grid");
    expect(wrapper!.get("form").classes()).not.toContain("d-none");
    expect(wrapper!.find(".bc-sheet").exists()).toBe(false);
  });

  it("leaves a line just taken away out of the preview, before the totals without it have come", async () => {
    const router = await open("/invoices/drafts/4", { [WORK]: draftWorked });
    answer(fetchMock, answers({ [WORK]: pending().answer }));
    await tableRows()[1]!.get('button[aria-label="Remove the line"]').trigger("click");
    await router.push("/invoices/drafts/4?view=preview");
    await settle();
    const lines = wrapper!.findAll(".bc-sheet .bc-lines tbody tr").map((tr) => tr.text());
    expect(lines).toHaveLength(2);
    expect(lines[0]).toContain("Website care");
    expect(lines[1]).toContain("Discount");
  });

  it("takes the deposit off a draft for the rest of a quote, in its totals and its preview", async () => {
    const rest = { ...draft, total: 78_869, deposit: { amount: 25_000, number: "INV-2026-0042" } };
    const router = await open("/invoices/drafts/4", { [`GET ${DRAFT}`]: rest, [WORK]: draftWorked });
    expect(totals()).toEqual([
      ["Subtotal", "$1,008.00"],
      ["Maine sales tax 5.5%", "$30.69"],
      ["Deposit, INV-2026-0042", "−$250.00"],
      ["Total", "$788.69"],
    ]);
    await router.push(wrapper!.findAll(".bc-tabs a")[1]!.attributes("href")!);
    await settle();
    const sheet = wrapper!.get(".bc-sheet");
    expect(sheet.findAll(".bc-totals dt").map((d) => d.text())).toContain("Deposit, INV-2026-0042");
    expect(sheet.get(".bc-totals dd.total").text()).toBe("$788.69");
    expect(sheet.get(".bc-totals dd.due").text()).toBe("$788.69");
    // A deposit invoice not sent yet has no number to name.
    wrapper!.unmount();
    const unsent = { ...rest, deposit: { amount: 25_000, number: "" } };
    await open("/invoices/drafts/4", { [`GET ${DRAFT}`]: unsent, [WORK]: draftWorked });
    expect(totals()[2]).toEqual(["Deposit", "−$250.00"]);
  });

  it("previews how the invoice will say it can be paid online, as one sent now would", async () => {
    const paying = {
      site: "billing.fjordworks.example",
      methods: ["card"],
      fee_percent: 3,
      fee_fixed: 0,
      paypal_fee_percent: 0,
      paypal_fee_fixed: 0,
    };
    await open("/invoices/drafts/4?view=preview", {
      [WORK]: draftWorked,
      "GET /admin/invoices/choices": { ...choices, paying, tax_heading: true },
    });
    expect(wrapper!.get(".bc-sheet-word").text()).toBe("Tax invoice");
    expect(wrapper!.get(".bc-sheet-notes > div").text()).toBe(
      "PayingPay online at billing.fjordworks.example: card (a 3% processing fee is added). " +
        "Checks to Fjord Works LLC, at the address above.",
    );
  });

  it("previews a draft in another currency than bank payments are taken in as payable by card alone", async () => {
    const paying = {
      site: "billing.fjordworks.example",
      methods: ["card", "bank_account"],
      fee_percent: 3,
      fee_fixed: 0,
      paypal_fee_percent: 0,
      paypal_fee_fixed: 0,
    };
    const note = () => wrapper!.get(".bc-sheet-notes > div").text();
    await open("/invoices/drafts/4?view=preview", {
      [WORK]: draftWorked,
      "GET /admin/invoices/choices": { ...choices, paying },
      "GET /admin/customers/harbor-pine-dental": { ...harbor, currency: "CAD" },
    });
    expect(note()).toBe(
      "PayingPay online at billing.fjordworks.example: card (a 3% processing fee is added). " +
        "Checks to Fjord Works LLC, at the address above.",
    );
    // With bank accounts alone offered, it says how to pay by check.
    wrapper!.unmount();
    await open("/invoices/drafts/4?view=preview", {
      [WORK]: draftWorked,
      "GET /admin/invoices/choices": { ...choices, paying: { ...paying, methods: ["bank_account"] } },
      "GET /admin/customers/harbor-pine-dental": { ...harbor, currency: "CAD" },
    });
    expect(note()).toBe("PayingChecks to Fjord Works LLC, at the address above.");
  });

  it("previews PayPal among the ways to pay, with its fee, but for a draft in a currency PayPal refuses", async () => {
    const paying = {
      site: "billing.fjordworks.example",
      methods: ["card", "paypal", "bank_account"],
      fee_percent: 3,
      fee_fixed: 0,
      paypal_fee_percent: 3.5,
      paypal_fee_fixed: 0,
    };
    const note = () => wrapper!.get(".bc-sheet-notes > div").text();
    await open("/invoices/drafts/4?view=preview", {
      [WORK]: draftWorked,
      "GET /admin/invoices/choices": { ...choices, paying },
    });
    expect(note()).toBe(
      "PayingPay online at billing.fjordworks.example: card (a 3% processing fee is added), PayPal (a 3.5% fee) or " +
        "bank account (no fee). Checks to Fjord Works LLC, at the address above.",
    );
    // In forints, neither a bank account nor PayPal pays it, and the card is left.
    wrapper!.unmount();
    await open("/invoices/drafts/4?view=preview", {
      [WORK]: draftWorked,
      "GET /admin/invoices/choices": { ...choices, paying },
      "GET /admin/customers/harbor-pine-dental": { ...harbor, currency: "HUF" },
    });
    expect(note()).toBe(
      "PayingPay online at billing.fjordworks.example: card (a 3% processing fee is added). " +
        "Checks to Fjord Works LLC, at the address above.",
    );
  });

  it("previews the invoice of a customer whose processing fees are waived with no fee, as it will be sent", async () => {
    const paying = {
      site: "billing.fjordworks.example",
      methods: ["card", "paypal", "bank_account"],
      fee_percent: 3,
      fee_fixed: 30,
      paypal_fee_percent: 3.5,
      paypal_fee_fixed: 0,
    };
    await open("/invoices/drafts/4?view=preview", {
      [WORK]: draftWorked,
      "GET /admin/invoices/choices": { ...choices, paying },
      "GET /admin/customers/harbor-pine-dental": { ...harbor, fees: false },
    });
    expect(wrapper!.get(".bc-sheet-notes > div").text()).toBe(
      "PayingPay online at billing.fjordworks.example: card, PayPal or bank account. " +
        "Checks to Fjord Works LLC, at the address above.",
    );
  });

  it("leads from the email to the template it is written from, for a role that may see the settings", async () => {
    await open(
      "/invoices/drafts/4?view=preview",
      { [WORK]: draftWorked },
      {
        ...sender,
        permissions: [...sender.permissions, "settings.read"],
      },
    );
    const template = wrapper!.findAll(".col-xl-4 .card")[0]!.get(".card-header .bc-acts a");
    expect(template.text()).toBe("Template");
    expect(template.attributes("href")).toBe("/settings/templates/invoice");
    expect(template.classes()).toEqual(expect.arrayContaining(["btn-sm", "btn-outline-secondary"]));
  });

  it("previews beside a kept draft the email sending sends, and what sending will do", async () => {
    await open("/invoices/drafts/4?view=preview", { [WORK]: draftWorked }, sender);
    const [mail, ready] = wrapper!.findAll(".col-xl-4 .card");
    expect(mail!.get("h2").text()).toBe("The email");
    // Template leads to the template only for a role that may see the settings.
    expect(mail!.find(".card-header .bc-acts").exists()).toBe(false);
    expect(mail!.findAll("dt").map((d) => d.text())).toEqual(["From", "To", "Subject"]);
    const [from, to, subject] = mail!.findAll("dd");
    expect(from!.text().replace(/\s+/g, " ")).toBe("Fjord Works <billing@fjordworks.example>");
    // The address whole, on the name's line if it fits, parted after its @ only when it must be.
    expect(from!.get("span").html()).toContain("&lt;billing@<wbr>fjordworks.example&gt;");
    expect(to!.findAll("span").map((a) => a.text())).toEqual(["billing@harborpine.example", "dana@harborpine.example"]);
    expect(subject!.text()).toBe("New invoice: Website care, December");
    // The message, a paragraph at a time, then the amount and the due day under it, as the email has them.
    expect(mail!.findAll(".bc-mail-para").map((p) => p.text())).toEqual([
      "Hi Dana,",
      "Here is invoice INV-2026-0004, for Website care, December.",
    ]);
    expect(mail!.get(".fs-5").text()).toBe("$1,038.69");
    expect(mail!.get(".fs-5 + p").text()).toBe("Due December 22, 2026");
    expect(mail!.get(".btn-primary").text()).toBe("View invoice");
    expect(mail!.get(".btn-primary").attributes("aria-hidden")).toBe("true");
    expect(mail!.get(".btn-primary + p").text()).toBe("The button opens this invoice only.");
    expect(ready!.get("h2").text()).toBe("Ready to send");
    expect(ready!.findAll("li").map((li) => li.text())).toEqual([
      "Due December 22, 2026, net 15",
      "In English and US dollars, as set for Harbor & Pine Dental",
      "Not charged by autopay",
      "Takes the number INV-2026-0004",
    ]);
    expect(ready!.get("ul").classes()).toContain("mb-3");
    expect(ready!.get("button").text()).toBe("Send");
    // Send fills the card with its icon and words at the left, as the drawing draws it.
    expect(ready!.find("button .bi-send").exists()).toBe(true);
    expect(ready!.get("button").classes()).toContain("d-inline-flex");
    expect(ready!.get("button").classes()).not.toContain("justify-content-center");
  });

  it("offers in the email to pay the draft, by the ways named, while it can be paid online, and checks them", async () => {
    await open("/invoices/drafts/4?view=preview", {
      [WORK]: draftWorked,
      [`GET ${DRAFT}/email`]: { ...email, paying: ["card", "paypal", "bank_account"] },
    });
    const [mail, ready] = wrapper!.findAll(".col-xl-4 .card");
    expect(mail!.get(".btn-primary").text()).toBe("View and pay invoice");
    expect(mail!.get(".btn-primary + p").text()).toBe(
      "The button opens this invoice only, to pay by card, PayPal or bank account.",
    );
    expect(ready!.findAll("li").map((li) => li.text())).toEqual([
      "Due December 22, 2026, net 15",
      "In English and US dollars, as set for Harbor & Pine Dental",
      "Card, PayPal and bank account payments on",
      "Not charged by autopay",
      "Takes the number INV-2026-0004",
    ]);
  });

  it("names the one way a draft can be paid online", async () => {
    await open("/invoices/drafts/4?view=preview", {
      [WORK]: draftWorked,
      [`GET ${DRAFT}/email`]: { ...email, paying: ["card"] },
    });
    const [mail, ready] = wrapper!.findAll(".col-xl-4 .card");
    expect(mail!.get(".btn-primary + p").text()).toBe("The button opens this invoice only, to pay by card.");
    expect(ready!.findAll("li").map((li) => li.text())).toContain("Card payments on");
  });

  it("says in the email what account credit takes off the draft as it is sent, and checks it", async () => {
    await open("/invoices/drafts/4?view=preview", {
      [WORK]: draftWorked,
      [`GET ${DRAFT}/email`]: { ...email, credit: 5000, paying: ["card"] },
    });
    const [mail, ready] = wrapper!.findAll(".col-xl-4 .card");
    // What is left to pay, when it is due, and under that what the credit paid, as the email has them.
    expect(mail!.get(".fs-5").text()).toBe("$988.69");
    expect(mail!.get(".fs-5 + p").text()).toBe("Due December 22, 2026");
    expect(mail!.get(".fs-5 + p").classes()).toContain("mb-0");
    expect(mail!.get(".fs-5 + p + p").text()).toBe("$50.00 of your account credit came off it.");
    expect(mail!.get(".btn-primary").text()).toBe("View and pay invoice");
    expect(ready!.findAll("li").map((li) => li.text())).toEqual([
      "Due December 22, 2026, net 15",
      "In English and US dollars, as set for Harbor & Pine Dental",
      "Card payments on",
      "$50.00 of account credit comes off it when it is sent",
      "Not charged by autopay",
      "Takes the number INV-2026-0004",
    ]);
  });

  it("says in the email that account credit pays all of the draft as it is sent, which leaves nothing to pay", async () => {
    await open("/invoices/drafts/4?view=preview", {
      [WORK]: draftWorked,
      [`GET ${DRAFT}/email`]: { ...email, credit: 103869 },
    });
    const [mail, ready] = wrapper!.findAll(".col-xl-4 .card");
    expect(mail!.get(".fs-5").text()).toBe("$1,038.69");
    expect(mail!.get(".fs-5 + p").text()).toBe("Paid from your account credit");
    expect(mail!.get(".fs-5 + p").classes()).toContain("mb-3");
    expect(mail!.text()).not.toContain("came off it");
    expect(mail!.get(".btn-primary").text()).toBe("View invoice");
    expect(ready!.findAll("li").map((li) => li.text())).toEqual([
      "Due December 22, 2026, net 15",
      "In English and US dollars, as set for Harbor & Pine Dental",
      "Paid in full from account credit when it is sent",
      "Not charged by autopay",
      "Takes the number INV-2026-0004",
    ]);
  });

  it("says a draft due on receipt so, and has no Send beside the checks for a role that may not send", async () => {
    await open(
      "/invoices/drafts/4?view=preview",
      { [`GET ${DRAFT}`]: { ...draft, terms_days: 0, due_on: "2026-12-07" }, [WORK]: draftWorked },
      biller,
    );
    const ready = wrapper!.findAll(".col-xl-4 .card")[1]!;
    expect(ready.findAll("li")[0]!.text()).toBe("Due December 7, 2026, on receipt");
    expect(ready.get("ul").classes()).toContain("mb-0");
    expect(ready.find("button").exists()).toBe(false);
    expect(wrapper!.findAll(".bc-head .bc-acts > button").map((b) => b.text())).toEqual(["Save draft"]);
  });

  it("says a currency it has no word for by its code in the checks", async () => {
    await open(
      "/invoices/drafts/4?view=preview",
      {
        [`GET ${DRAFT}`]: { ...draft, currency: "XTS" },
        "GET /admin/customers/harbor-pine-dental": { ...harbor, currency: "XTS" },
        [WORK]: draftWorked,
      },
      sender,
    );
    expect(wrapper!.findAll(".col-xl-4 .card")[1]!.findAll("li")[1]!.text()).toBe(
      "In English and XTS, as set for Harbor & Pine Dental",
    );
  });

  it("says when the email could not be read, without the checks", async () => {
    await open(
      "/invoices/drafts/4?view=preview",
      {
        [WORK]: draftWorked,
        [`GET ${DRAFT}/email`]: () => json({ error: "internal error", code: "internal_error" }, 500),
      },
      sender,
    );
    const cards = wrapper!.findAll(".col-xl-4 .card");
    expect(cards).toHaveLength(1);
    expect(cards[0]!.get(".alert-danger").text()).toBe("Something went wrong on the server. Try again in a moment.");
  });

  it("asks for the email again each time the draft is kept, and keeps only the latest", async () => {
    await open(
      "/invoices/drafts/4?view=preview",
      { [WORK]: draftWorked, [`PUT ${DRAFT}`]: { ...draft, title: "Website care, January" } },
      sender,
    );
    const emails = () => asked(fetchMock).filter((a) => a === `GET ${DRAFT}/email`);
    expect(emails()).toHaveLength(1);
    answer(
      fetchMock,
      answers({
        [WORK]: draftWorked,
        [`PUT ${DRAFT}`]: { ...draft, title: "Website care, January" },
        [`GET ${DRAFT}/email`]: { ...email, subject: "New invoice: Website care, January" },
      }),
    );
    await saveButton().trigger("click");
    await settle();
    expect(emails()).toHaveLength(2);
    expect(wrapper!.findAll(".col-xl-4 .card")[0]!.findAll("dd")[2]!.text()).toBe("New invoice: Website care, January");
  });

  it("leaves an email asked for before the draft was kept again where it is, and one refused for it too", async () => {
    const kept = { [WORK]: draftWorked, [`PUT ${DRAFT}`]: { ...draft, title: "Website care, January" } };
    const newer = { ...kept, [`GET ${DRAFT}/email`]: { ...email, subject: "New invoice: Website care, January" } };
    const subject = () => wrapper!.findAll(".col-xl-4 .card")[0]!.findAll("dd")[2]!.text();
    for (const late of [() => json(email), () => json({ error: "internal error", code: "internal_error" }, 500)]) {
      const slow = pending();
      await open("/invoices/drafts/4?view=preview", { ...kept, [`GET ${DRAFT}/email`]: slow.answer }, sender);
      answer(fetchMock, answers(newer));
      await saveButton().trigger("click");
      await settle();
      expect(subject()).toBe("New invoice: Website care, January");
      slow.release(late());
      await settle();
      expect(subject()).toBe("New invoice: Website care, January");
      expect(wrapper!.find(".col-xl-4 .alert-danger").exists()).toBe(false);
      wrapper!.unmount();
    }
  });

  it("is sent from Send, which keeps it first, quietly, and then goes to the invoice it now is", async () => {
    const router = await open(
      "/invoices/drafts/4",
      {
        [WORK]: draftWorked,
        [`POST ${DRAFT}/send`]: sentInvoice(),
      },
      sender,
    );
    const head = () => wrapper!.findAll(".bc-head .bc-acts > button");
    expect(head().map((b) => b.text())).toEqual(["Save draft", "Send"]);
    const shown = once("shown.bs.modal");
    await head()[1]!.trigger("click");
    await settle();
    await shown;
    // Kept first, saying nothing of it.
    expect(asked(fetchMock)).toContain(`PUT ${DRAFT}`);
    expect(toasts()).toEqual([]);
    const send = new DOMWrapper(document.body.querySelectorAll<HTMLElement>(".modal")[0]!);
    expect(send.get(".modal-title").text()).toBe("Send the invoice to Harbor & Pine Dental");
    expect(send.get(".alert-info").text()).toBe(
      "Sending gives it the number INV-2026-0004. The email’s View invoice button opens this invoice only.",
    );
    const hidden = once("hidden.bs.modal");
    await send.get("form").trigger("submit");
    await settle();
    expect(sent(fetchMock, `POST ${DRAFT}/send`)).toEqual({
      to: email.to,
      subject: email.subject,
      message: email.message,
      attach_pdf: true,
      number: "INV-2026-0004",
    });
    await hidden;
    await settle();
    expect(toasts()).toEqual(["Sent INV-2026-0004 to billing@harborpine.example and dana@harborpine.example."]);
    expect(asked(fetchMock)).toContain("GET /admin/invoices/overdue");
    expect(router.currentRoute.value.fullPath).toBe("/invoices/INV-2026-0004");
  });

  it("keeps again what is typed while Send keeps it, before the window opens on it", async () => {
    const puts = [pending(), pending()];
    const [first, second] = puts;
    await open("/invoices/drafts/4", { [WORK]: draftWorked, [`PUT ${DRAFT}`]: () => puts.shift()!.answer() }, sender);
    await wrapper!.findAll(".bc-head .bc-acts > button")[1]!.trigger("click");
    await field("Title").setValue("Website care, January");
    first!.release(json(draft));
    await settle();
    expect(sent(fetchMock, `PUT ${DRAFT}`)).toMatchObject({ title: "Website care, January" });
    expect(document.body.querySelector(".modal.show")).toBeNull();
    second!.release(json({ ...draft, title: "Website care, January" }));
    await settle();
    expect((await opened()).get(".modal-title").text()).toBe("Send the invoice to Harbor & Pine Dental");
    expect(asked(fetchMock).filter((a) => a === `PUT ${DRAFT}`)).toHaveLength(2);
    expect(toasts()).toEqual([]);
  });

  it("is sent from the checks beside its preview, as from the head", async () => {
    await open("/invoices/drafts/4?view=preview", { [WORK]: draftWorked }, sender);
    const shown = once("shown.bs.modal");
    await wrapper!.findAll(".col-xl-4 .card")[1]!.get("button").trigger("click");
    await settle();
    await shown;
    expect(document.body.querySelector(".modal.show .modal-title")!.textContent).toBe(
      "Send the invoice to Harbor & Pine Dental",
    );
  });

  it("opens no send window when it could not be kept, and says why", async () => {
    await open(
      "/invoices/drafts/4",
      { [WORK]: draftWorked, [`PUT ${DRAFT}`]: refused("Choose who the invoice is to.", "customer") },
      sender,
    );
    await wrapper!.findAll(".bc-head .bc-acts > button")[1]!.trigger("click");
    await settle();
    expect(feedback("Customer").text()).toBe("Choose who the invoice is to.");
    expect(document.body.querySelector(".modal.show")).toBeNull();
    expect(asked(fetchMock)).not.toContain(`GET ${DRAFT}/email`);
  });

  it("keeps a new invoice as a draft first, at its own address, and sends it from there", async () => {
    const router = await open("/invoices/new?customer=harbor-pine-dental", { [WORK]: draftWorked }, sender);
    await typeLine(0, "Website care", "500");
    await settle(300);
    await wrapper!.findAll(".bc-head .bc-acts > button")[1]!.trigger("click");
    await settle();
    // The send window is drawn once the draft has its address, and opens as it is drawn.
    const send = await opened();
    expect(send.get(".modal-title").text()).toBe("Send the invoice to Harbor & Pine Dental");
    expect(asked(fetchMock)).toContain("POST /admin/invoices");
    expect(router.currentRoute.value.fullPath).toBe("/invoices/drafts/4");
    expect(toasts()).toEqual([]);
    expect(asked(fetchMock)).toContain(`GET ${DRAFT}/email`);
  });

  it("previews nothing before a customer is chosen", async () => {
    await open("/invoices/new?view=preview");
    expect(wrapper!.find(".bc-sheet").exists()).toBe(false);
    expect(wrapper!.get(".bc-preview-pane").text()).toBe("Choose a customer to see the invoice as they will.");
  });

  it("says in Preview why it has no invoice to show once a customer is chosen, and nothing while they are read", async () => {
    const pane = () => wrapper!.get(".bc-preview-pane");
    await open("/invoices/drafts/4?view=preview", {
      [WORK]: draftWorked,
      "GET /admin/customers/harbor-pine-dental": failing,
    });
    expect(pane().find(".bc-sheet").exists()).toBe(false);
    expect(pane().get("[role=alert]").text()).toBe("Something went wrong on the server. Try again in a moment.");
    // The email is the server's, and is shown; what sending will do is said of the customer, and is not.
    expect(wrapper!.findAll(".col-xl-4 .card h2").map((h) => h.text())).toEqual(["The email"]);
    wrapper!.unmount();
    await open("/invoices/new?customer=harbor-pine-dental&view=preview", { [WORK]: failing });
    // Their terms, read with them, have the totals asked for again a moment later.
    await settle(300);
    expect(pane().get("[role=alert]").text()).toBe("Something went wrong on the server. Try again in a moment.");
    wrapper!.unmount();
    await open("/invoices/new?customer=harbor-pine-dental&view=preview", {
      "GET /admin/customers/harbor-pine-dental": pending().answer,
    });
    expect(pane().text()).toBe("");
  });

  it("is deleted from More, once asked, and the list says so", async () => {
    const router = await open("/invoices/drafts/4", { [WORK]: draftWorked });
    await wrapper!.get('.bc-head button[aria-label="More"]').trigger("click");
    const shown = once("shown.bs.modal");
    await wrapper!.get(".bc-head .dropdown-menu .text-danger").trigger("click");
    await shown;
    expect(win().get(".modal-title").text()).toBe("Delete this draft?");
    expect(win().get(".modal-body").text()).toBe(
      "It has no number yet, so no number is skipped. Activity keeps a line saying it was deleted.",
    );
    expect(
      win()
        .findAll(".modal-footer button")
        .map((b) => b.text()),
    ).toEqual(["Keep it", "Delete draft"]);
    const hidden = once("hidden.bs.modal");
    await win().get("form").trigger("submit");
    await flushPromises();
    expect(asked(fetchMock)).toContain(`DELETE ${DRAFT}`);
    // The list, which says so, once the window has gone.
    expect([toasts(), router.currentRoute.value.name]).toEqual([[], "admin-invoice-draft"]);
    await hidden;
    expect([toasts(), router.currentRoute.value.name]).toEqual([["Draft deleted."], "admin-invoices"]);
  });

  it("goes to the list all the same when the window was closed before the draft was deleted", async () => {
    const late = held();
    const router = await open("/invoices/drafts/4", { [WORK]: draftWorked, [`DELETE ${DRAFT}`]: late.answer });
    const shown = once("shown.bs.modal");
    await wrapper!.get(".bc-head .dropdown-menu .text-danger").trigger("click");
    await shown;
    await win().get("form").trigger("submit");
    const hidden = once("hidden.bs.modal");
    await win().get(".modal-footer button").trigger("click");
    await hidden;
    expect([toasts(), router.currentRoute.value.name]).toEqual([[], "admin-invoice-draft"]);
    await late.give(new Response(null, { status: 204 }));
    expect([toasts(), router.currentRoute.value.name]).toEqual([["Draft deleted."], "admin-invoices"]);
  });

  it("is kept when the window is closed without deleting it", async () => {
    const router = await open("/invoices/drafts/4", { [WORK]: draftWorked });
    const shown = once("shown.bs.modal");
    await wrapper!.get(".bc-head .dropdown-menu .text-danger").trigger("click");
    await shown;
    const hidden = once("hidden.bs.modal");
    await win().get(".modal-footer button").trigger("click");
    await hidden;
    expect(asked(fetchMock)).not.toContain(`DELETE ${DRAFT}`);
    expect(router.currentRoute.value.name).toBe("admin-invoice-draft");
  });

  it("says when it could not be deleted, in the window", async () => {
    await open("/invoices/drafts/4", {
      [WORK]: draftWorked,
      [`DELETE ${DRAFT}`]: () => json({ error: "Only a draft can be deleted.", code: "conflict" }, 409),
    });
    const shown = once("shown.bs.modal");
    await wrapper!.get(".bc-head .dropdown-menu .text-danger").trigger("click");
    await shown;
    await win().get("form").trigger("submit");
    await settle();
    expect(win().get(".alert-danger").text()).toBe("Only a draft can be deleted.");
    expect(toasts()).toEqual([]);
  });

  it("says in a notice when it could not be deleted, once the window was closed", async () => {
    const late = held();
    const router = await open("/invoices/drafts/4", { [WORK]: draftWorked, [`DELETE ${DRAFT}`]: late.answer });
    const shown = once("shown.bs.modal");
    await wrapper!.get(".bc-head .dropdown-menu .text-danger").trigger("click");
    await shown;
    await win().get("form").trigger("submit");
    const hidden = once("hidden.bs.modal");
    await win().get(".modal-footer button").trigger("click");
    await hidden;
    await late.give(json({ error: "Only a draft can be deleted.", code: "conflict" }, 409));
    expect([toasts(), router.currentRoute.value.name]).toEqual([
      ["Only a draft can be deleted."],
      "admin-invoice-draft",
    ]);
  });

  it("is the not-found page, at the address asked for, for a draft nobody has", async () => {
    const router = await open("/invoices/drafts/9?from=list", {
      "GET /admin/invoices/drafts/9": () => json({ error: "There is no draft 9.", code: "not_found" }, 404),
    });
    expect(router.currentRoute.value.name).toBe("admin-not-found");
    expect(router.currentRoute.value.fullPath).toBe("/invoices/drafts/9?from=list");
  });

  it("is its quote's page, in its place, for the deposit a quote holds, which is changed with the quote", async () => {
    const router = await open("/invoices/drafts/4", { [`GET ${DRAFT}`]: { ...draft, held_by: "QUO-2026-0093" } });
    expect(router.currentRoute.value.fullPath).toBe("/quotes/QUO-2026-0093");
    expect(noted()).toEqual([]);
    expect(asked(fetchMock)).not.toContain(WORK);
  });

  it("says when it could not be read, and when the editor's choices could not", async () => {
    await open("/invoices/drafts/4", {
      [`GET ${DRAFT}`]: () => json({ error: "internal error", code: "internal_error" }, 500),
    });
    expect(wrapper!.get(".alert-danger").text()).toBe("Something went wrong on the server. Try again in a moment.");
    expect(wrapper!.find("form").exists()).toBe(false);
    wrapper!.unmount();
    await open("/invoices/new", {
      "GET /admin/invoices/choices": () => json({ error: "internal error", code: "internal_error" }, 500),
    });
    expect(wrapper!.get(".alert-danger").text()).toBe("Something went wrong on the server. Try again in a moment.");
    expect(wrapper!.find("form").exists()).toBe(false);
    expect(saveButton().attributes("disabled")).toBeDefined();
  });

  it("reads another draft when the address names it, and starts afresh at a new invoice's", async () => {
    const router = await open("/invoices/drafts/4", {
      [WORK]: draftWorked,
      "GET /admin/invoices/drafts/5": { ...draft, id: 5, title: "Hosting, December" },
    });
    await router.push("/invoices/drafts/5");
    await settle();
    expect(value("Title")).toBe("Hosting, December");
    await router.push("/invoices/new");
    await settle();
    expect(value("Title")).toBe("");
    expect(value("Customer")).toBe("");
    expect(descriptions()).toEqual([""]);
    expect(wrapper!.get("h1").text()).toBe("New invoice");
  });

  it("asks nothing more once it is gone", async () => {
    const work = pending();
    await open("/invoices/drafts/4", { [WORK]: work.answer });
    vi.useFakeTimers();
    await field("Title").setValue("Typed");
    await typeLine(0, "Website care, more", "510");
    wrapper!.unmount();
    wrapper = null;
    const before = works().length;
    await vi.advanceTimersByTimeAsync(300);
    expect(works()).toHaveLength(before);
    const last = fetchMock.mock.calls.filter(([, init]) => init?.method === "POST").at(-1)!;
    expect(last[1]!.signal!.aborted).toBe(true);
  });
});

describe("the editor's late fees", () => {
  // Settings › Late fees adding them as the drawing has it: 1.5% a month, at least $25.00, from 14 days after the due
  // date, at most 3 times.
  const rule = { percent: 1.5, smallest: 2500, after: 14, every: 30, most: 3 };
  const adding = { "GET /admin/invoices/choices": { ...choices, late_fee: rule } };
  const fees = () => field("Add late fees if it goes overdue").element as HTMLInputElement;
  const terms = () => value("Terms", "textarea");
  const sentence = "A late fee of 1.5% a month, at least $25.00, is added from 14 days after the due date.";

  it("offers to leave it out of late fees, and states the rule in its terms while it takes them, as the drawing has it", async () => {
    await open("/invoices/new?customer=harbor-pine-dental", adding);
    expect(fees().checked).toBe(true);
    expect(fees().disabled).toBe(false);
    expect(fees().getAttribute("role")).toBe("switch");
    // One line under both switches says they are as set for the customer.
    expect(field("Add late fees if it goes overdue").attributes("aria-describedby")).toBe(
      field("Send reminders").attributes("aria-describedby"),
    );
    expect(remindersLine()).toBe("As set for Harbor & Pine Dental.");
    expect(terms()).toBe(`Payment is due within 15 days. ${sentence}`);
    // On other terms, the terms say so before the rule.
    await field("Terms", "select").setValue("0");
    expect(terms()).toBe(`Payment is due on receipt. ${sentence}`);
    await field("Terms", "select").setValue("15");
    // Left out, the terms say nothing of a late fee, and the draft is kept so.
    await field("Add late fees if it goes overdue").setValue(false);
    expect(terms()).toBe("Payment is due within 15 days.");
    await saveButton().trigger("click");
    await settle();
    expect(sent(fetchMock, "POST /admin/invoices")).toMatchObject({ late_fees: false, terms_text: "" });
  });

  it("keeps the terms written from the terms when the rule's sentence is typed back", async () => {
    await open("/invoices/new?customer=harbor-pine-dental", adding);
    await field("Terms", "textarea").setValue("Payment is due within 15 days.");
    await field("Terms", "textarea").trigger("blur");
    await saveButton().trigger("click");
    await settle();
    expect(sent(fetchMock, "POST /admin/invoices")).toMatchObject({
      late_fees: true,
      terms_text: "Payment is due within 15 days.",
    });
    await field("Terms", "textarea").setValue(`Payment is due within 15 days. ${sentence}`);
    await saveButton().trigger("click");
    await settle();
    expect(sent(fetchMock, `PUT ${DRAFT}`)).toMatchObject({ terms_text: "" });
  });

  it("has no late fees while Settings › Late fees adds none, nor a word of them in its terms", async () => {
    await open("/invoices/new?customer=harbor-pine-dental");
    expect(() => field("Add late fees if it goes overdue")).toThrow();
    expect(terms()).toBe("Payment is due within 15 days.");
    expect(remindersLine()).toBe("As set for Harbor & Pine Dental.");
    // A customer left out of late fees is not said to be, as there are none to be left out of.
    wrapper!.unmount();
    wrapper = null;
    await open("/invoices/new?customer=harbor-pine-dental", {
      "GET /admin/customers/harbor-pine-dental": { ...harbor, late_fees: false },
    });
    expect(remindersLine()).toBe("As set for Harbor & Pine Dental.");
  });

  it.each<[string, Partial<Customer>, string, boolean]>([
    ["late fees", { late_fees: false }, "Harbor & Pine Dental is left out of late fees, on their page.", true],
    [
      "reminders and late fees",
      { late_fees: false, reminders: false },
      "Harbor & Pine Dental is left out of reminders and late fees, on their page.",
      false,
    ],
  ])(
    "is left out of %s with a customer who is, and keeps what it was set to for if they are put back",
    async (_, more, line, reminded) => {
      await open("/invoices/new?customer=harbor-pine-dental", {
        ...adding,
        "GET /admin/customers/harbor-pine-dental": { ...harbor, ...more },
      });
      expect(fees().checked).toBe(false);
      expect(fees().disabled).toBe(true);
      expect(reminding().checked).toBe(reminded);
      expect(remindersLine()).toBe(line);
      expect(terms()).toBe("Payment is due within 15 days.");
      await saveButton().trigger("click");
      await settle();
      expect(sent(fetchMock, "POST /admin/invoices")).toMatchObject({ late_fees: true, reminders: true });
      // Another customer, who takes late fees, has it take them again.
      await field("Customer").setValue("kestrel-law");
      await settle();
      expect(fees().checked).toBe(true);
      expect(fees().disabled).toBe(false);
      expect(remindersLine()).toBe("As set for Kestrel Law.");
      expect(terms()).toBe(`Payment is due within 30 days. ${sentence}`);
    },
  );

  it("opens left out of late fees when it was kept so, and is put back under the rule", async () => {
    await open("/invoices/drafts/4", {
      ...adding,
      [WORK]: draftWorked,
      [`GET ${DRAFT}`]: { ...draft, late_fees: false },
      [`PUT ${DRAFT}`]: { ...draft, late_fees: false },
    });
    expect(fees().checked).toBe(false);
    expect(fees().disabled).toBe(false);
    expect(terms()).toBe("Payment is due within 15 days.");
    await field("Add late fees if it goes overdue").setValue(true);
    expect(terms()).toBe(`Payment is due within 15 days. ${sentence}`);
    await saveButton().trigger("click");
    await settle();
    expect(sent(fetchMock, `PUT ${DRAFT}`)).toMatchObject({ late_fees: true });
  });
});

describe("a draft sent later", () => {
  // Times are said as this year's, which leaves the year out, so the clock is held at a day in the year they are of.
  beforeEach(() => vi.setSystemTime(new Date(2026, 11, 8, 12, 0)));

  const waiting = { ...draft, schedule: schedule() };
  const notSent = {
    ...draft,
    schedule: schedule({
      failed_at: "2026-12-09T13:00:00Z",
      problem: "Harbor & Pine Dental is archived: bring them back to send them an invoice.",
    }),
  };
  const head = () => wrapper!.findAll(".bc-head .bc-acts > button").map((b) => b.text());
  const badge = () => wrapper!.get(".bc-head .bc-badge");
  const fieldset = () => wrapper!.get<HTMLFieldSetElement>("form > fieldset");

  it("is scheduled from the send window, and stays on its page, saying when it goes", async () => {
    const router = await open(
      "/invoices/drafts/4",
      { [WORK]: draftWorked, [`POST ${DRAFT}/schedule`]: waiting },
      sender,
    );
    const shown = once("shown.bs.modal");
    await wrapper!.findAll(".bc-head .bc-acts > button")[1]!.trigger("click");
    await settle();
    await shown;
    expect(asked(fetchMock)).toContain(`PUT ${DRAFT}`);
    const items = win().findAll(".modal-footer .dropdown-item");
    expect(items.map((i) => i.text())).toEqual([
      "Tomorrow morningWed, Dec 9, 8:00 AM",
      "Monday morningMon, Dec 14, 8:00 AM",
      "Choose a day and time…",
    ]);
    const hidden = once("hidden.bs.modal");
    await items[0]!.trigger("click");
    await settle();
    expect(sent(fetchMock, `POST ${DRAFT}/schedule`)).toEqual({
      to: email.to,
      subject: email.subject,
      message: email.message,
      attach_pdf: true,
      number: "INV-2026-0004",
      at: "2026-12-09T08:00",
    });
    await hidden;
    await settle();
    expect(toasts()).toEqual([
      "Scheduled to be sent Wed, Dec 9, 8:00 AM, to billing@harborpine.example and dana@harborpine.example.",
    ]);
    expect(router.currentRoute.value.fullPath).toBe("/invoices/drafts/4");
    expect(badge().text()).toBe("Scheduled");
    expect(wrapper!.find(".alert-info").exists()).toBe(true);
  });

  it("chooses from the day and time zone of the business, and offers no time after the draft as kept is due", async () => {
    await open(
      "/invoices/drafts/4",
      {
        "GET /admin/invoices/choices": { ...choices, time_zone: "America/Chicago" },
        [WORK]: draftWorked,
        [`PUT ${DRAFT}`]: { ...draft, due_on: "2026-12-09" },
      },
      sender,
    );
    const shown = once("shown.bs.modal");
    await wrapper!.findAll(".bc-head .bc-acts > button")[1]!.trigger("click");
    await settle();
    await shown;
    const items = win().findAll(".modal-footer .dropdown-item");
    expect(items.map((i) => i.text())).toEqual(["Tomorrow morningWed, Dec 9, 8:00 AM", "Choose a day and time…"]);
    await items[1]!.trigger("click");
    await flushPromises();
    expect(win().get("fieldset .form-text").text()).toBe("Central time, where the business is.");
    expect(win().get('input[type="date"]').attributes("max")).toBe("2026-12-09");
  });

  it("says when it goes, to whom and who scheduled it, and is kept as it is until the send is cancelled", async () => {
    await open(
      "/invoices/drafts/4",
      { [`GET ${DRAFT}`]: waiting, [WORK]: draftWorked, [`DELETE ${DRAFT}/schedule`]: draft },
      sender,
    );
    expect(badge().text()).toBe("Scheduled");
    expect(badge().attributes("data-tone")).toBe("accent");
    const alert = wrapper!.get(".alert-info");
    expect(alert.attributes("role")).toBe("status");
    expect(alert.get(".flex-grow-1").text()).toBe(
      "Sends Wed, Dec 9, 8:00 AM. To billing@harborpine.example and dana@harborpine.example, as Sam Ortiz scheduled it. Until then it stays as it is: cancel the send to change it.",
    );
    // Nothing that would change it: Save draft and More are put away, and the form cannot be typed in.
    expect(head()).toEqual(["Send"]);
    expect(wrapper!.find('.bc-head button[aria-label="More"]').exists()).toBe(false);
    expect(fieldset().element.disabled).toBe(true);

    await alert.get("button").trigger("click");
    await settle();
    expect(asked(fetchMock)).toContain(`DELETE ${DRAFT}/schedule`);
    expect(toasts()).toEqual(["The send is cancelled, and the draft can be changed again."]);
    expect(badge().text()).toBe("Draft");
    expect(badge().attributes("data-tone")).toBeUndefined();
    expect(wrapper!.find(".alert-info").exists()).toBe(false);
    expect(head()).toEqual(["Save draft", "Send"]);
    expect(fieldset().element.disabled).toBe(false);
  });

  it("opens the send window without keeping it first, to send it now or schedule it again", async () => {
    await open("/invoices/drafts/4", { [`GET ${DRAFT}`]: waiting, [WORK]: draftWorked }, sender);
    const shown = once("shown.bs.modal");
    await wrapper!.get(".bc-head .bc-acts > button").trigger("click");
    await settle();
    await shown;
    expect(asked(fetchMock)).not.toContain(`PUT ${DRAFT}`);
    expect(win().get(".alert-info").text()).toBe(
      "Scheduled to be sent Wed, Dec 9, 8:00 AM. Sending it now gives it the number INV-2026-0004 and calls off the send; Send later chooses another time.",
    );
  });

  it("says when its send could not be cancelled, and stays as it is", async () => {
    await open(
      "/invoices/drafts/4",
      {
        [`GET ${DRAFT}`]: waiting,
        [WORK]: draftWorked,
        [`DELETE ${DRAFT}/schedule`]: () =>
          json({ error: "This draft is not scheduled to be sent.", code: "conflict" }, 409),
      },
      sender,
    );
    await wrapper!.get(".alert-info button").trigger("click");
    await settle();
    expect(wrapper!.get(".alert-info [role=alert]").text()).toBe("This draft is not scheduled to be sent.");
    expect(toasts()).toEqual([]);
    expect(badge().text()).toBe("Scheduled");
  });

  it("previews with when it goes and the number it takes as things stand", async () => {
    await open("/invoices/drafts/4?view=preview", { [`GET ${DRAFT}`]: waiting, [WORK]: draftWorked }, sender);
    const ready = wrapper!.findAll(".col-xl-4 .card")[1]!;
    expect(ready.findAll("li").map((li) => li.text())[3]).toBe(
      "Sends Wed, Dec 9, 8:00 AM, with the next number: INV-2026-0004 as things stand",
    );
  });

  it("shows a role that may not send when it goes, without cancelling it", async () => {
    await open("/invoices/drafts/4", { [`GET ${DRAFT}`]: waiting, [WORK]: draftWorked }, biller);
    expect(wrapper!.get(".alert-info").find("button").exists()).toBe(false);
    expect(head()).toEqual([]);
  });

  it("says why a send could not be made over its form, which can be changed, until it is dismissed", async () => {
    await open(
      "/invoices/drafts/4",
      { [`GET ${DRAFT}`]: notSent, [WORK]: draftWorked, [`DELETE ${DRAFT}/schedule`]: draft },
      sender,
    );
    const alert = wrapper!.get(".alert-danger");
    expect(alert.attributes("role")).toBe("alert");
    expect(alert.get(".flex-grow-1").text()).toBe(
      "Not sent as scheduled, Wed, Dec 9, 8:00 AM. Harbor & Pine Dental is archived: bring them back to send them an invoice.",
    );
    expect(badge().text()).toBe("Draft");
    expect(head()).toEqual(["Save draft", "Send"]);
    expect(fieldset().element.disabled).toBe(false);
    await field("Title").setValue("Website care, December and January");

    await alert.get("button").trigger("click");
    await settle();
    expect(asked(fetchMock)).toContain(`DELETE ${DRAFT}/schedule`);
    expect(wrapper!.find(".alert-danger").exists()).toBe(false);
    expect(toasts()).toEqual([]);
    // What was typed stays, to be kept.
    expect(value("Title")).toBe("Website care, December and January");
  });

  it("says when a send that could not be made could not be dismissed", async () => {
    await open(
      "/invoices/drafts/4",
      {
        [`GET ${DRAFT}`]: notSent,
        [WORK]: draftWorked,
        [`DELETE ${DRAFT}/schedule`]: () => {
          throw new TypeError("Failed to fetch");
        },
      },
      sender,
    );
    await wrapper!.get(".alert-danger button").trigger("click");
    await settle();
    expect(wrapper!.get(".alert-danger .flex-grow-1 div").text()).toBe(
      "Couldn't reach the server. Check your connection and try again.",
    );
    expect(wrapper!.find(".alert-danger button").exists()).toBe(true);
  });
});

describe("the editor's Autopay card", () => {
  const HARBOR_AUTOPAY = "GET /admin/payments/autopay/harbor-pine-dental";
  const card = () => wrapper!.get('[data-test="autopay-card"]');
  const body = () => card().get(".card-body");
  const tick = () => field("Charge this invoice to it too, when it is sent").element as HTMLInputElement;
  const ready = () =>
    wrapper!
      .findAll(".col-xl-4 .card")
      .find((c) => c.get("h2").text() === "Ready to send")!
      .findAll("li")
      .map((li) => li.text());

  it("asks for a customer first, then says whether they pay by autopay", async () => {
    await open("/invoices/new");
    expect(card().get("h2").text()).toBe("Autopay");
    // Beside the notes, before Reminders, as drawn.
    expect(wrapper!.findAll(".col-lg-5 .card h2").map((h) => h.text())).toEqual(["Autopay", "Reminders"]);
    expect(body().text()).toBe("Choose a customer to see whether they pay by autopay.");
    await field("Customer").setValue("kestrel-law");
    await settle();
    expect(body().text()).toBe(
      "Kestrel Law does not pay by autopay: they pay this invoice from the email or the portal.",
    );
    expect(card().find("input").exists()).toBe(false);
    await saveButton().trigger("click");
    await settle();
    expect(sent(fetchMock, "POST /admin/invoices")).toMatchObject({ autopay: false });
  });

  it("names the card autopay charges and what it pays, with the tick and whose agreement it needs, as drawn", async () => {
    await open("/invoices/drafts/4", {
      [HARBOR_AUTOPAY]: staffAutopay(),
      [`PUT ${DRAFT}`]: { ...draft, autopay: true },
    });
    expect(card().get(".bc-brand").text()).toBe("VISA");
    expect(card().get(".fw-semibold").text()).toBe("Visa ••4242");
    expect(card().get(".fw-semibold + .small").text()).toBe(
      "Pays Managed IT & website care by autopay, on the issue date, their choice",
    );
    expect(tick().checked).toBe(false);
    expect(wrapper!.get(`[id="${tick().getAttribute("aria-describedby")}"]`).text()).toBe(
      "Only if Dana agreed to this invoice being charged. Otherwise they pay it from the email or the portal.",
    );
    await field("Charge this invoice to it too, when it is sent").setValue(true);
    await saveButton().trigger("click");
    await settle();
    expect(sent(fetchMock, `PUT ${DRAFT}`)).toMatchObject({ autopay: true });
    expect(tick().checked).toBe(true);
  });

  it("charges a customer charged on the due date on its due date, and names every subscription autopay pays", async () => {
    await open("/invoices/drafts/4", {
      [HARBOR_AUTOPAY]: staffAutopay({
        charge_on: "due",
        fixed: true,
        subscriptions: [
          autopaid(1),
          autopaid(2, { name: "Hosting" }),
          autopaid(3, { name: "Old site", charges: false }),
        ],
      }),
    });
    expect(card().get(".fw-semibold + .small").text()).toBe(
      "Pays Managed IT & website care and Hosting by autopay, on the due date, as Settings › Autopay fixes it",
    );
    expect(field("Charge this invoice to it too, on the due date, Dec 22").exists()).toBe(true);
    // With no subscription for it to pay, it says autopay pays, and on what day.
    wrapper!.unmount();
    await open("/invoices/drafts/4", { [HARBOR_AUTOPAY]: staffAutopay({ subscriptions: [] }) });
    expect(card().get(".fw-semibold + .small").text()).toBe("Pays by autopay, on the issue date, their choice");
  });

  it("says autopay charges a draft whose subscription charges itself, with no tick", async () => {
    await open("/invoices/drafts/4", {
      [`GET ${DRAFT}`]: { ...draft, subscription: 1 },
      [HARBOR_AUTOPAY]: staffAutopay(),
    });
    expect(card().find("input").exists()).toBe(false);
    expect(card().get("p").text()).toBe(
      "Its subscription charges itself, so autopay charges this invoice too once it is sent.",
    );
    // One autopay does not pay offers the tick.
    wrapper!.unmount();
    await open("/invoices/drafts/4", {
      [`GET ${DRAFT}`]: { ...draft, subscription: 1 },
      [HARBOR_AUTOPAY]: staffAutopay({ subscriptions: [autopaid(1, { charges: false })] }),
    });
    expect(tick().checked).toBe(false);
  });

  it("says autopay is paused for want of another method, and sends the tick off", async () => {
    await open("/invoices/drafts/4", {
      [`GET ${DRAFT}`]: { ...draft, autopay: true },
      [HARBOR_AUTOPAY]: staffAutopay({ status: "paused", method: null }),
    });
    expect(body().text()).toBe(
      "Autopay is paused for Harbor & Pine Dental until they choose another card or bank account: they pay this invoice from the email or the portal.",
    );
    await saveButton().trigger("click");
    await settle();
    expect(sent(fetchMock, `PUT ${DRAFT}`)).toMatchObject({ autopay: false });
  });

  it("names a PayPal account among the ways a paused autopay waits for, while one can be saved", async () => {
    await open("/invoices/drafts/4", {
      [`GET ${DRAFT}`]: { ...draft, autopay: true },
      [HARBOR_AUTOPAY]: staffAutopay({ status: "paused", method: null, kinds: ["card", "bank_account", "paypal"] }),
    });
    expect(body().text()).toBe(
      "Autopay is paused for Harbor & Pine Dental until they choose another card, bank account or PayPal account: they pay this invoice from the email or the portal.",
    );
  });

  it("names no way while autopay is kept from the one it charged, as another like it would not do", async () => {
    await open("/invoices/drafts/4", {
      [`GET ${DRAFT}`]: { ...draft, autopay: true },
      [HARBOR_AUTOPAY]: staffAutopay({ status: "paused", method: null, left_out: "bank_account" }),
    });
    expect(body().text()).toBe(
      "Autopay is paused for Harbor & Pine Dental until they choose another method: they pay this invoice from the email or the portal.",
    );
  });

  it("keeps the draft's tick as it is while the customer's autopay cannot be read, and says why", async () => {
    await open("/invoices/drafts/4", {
      [`GET ${DRAFT}`]: { ...draft, autopay: true },
      [HARBOR_AUTOPAY]: () => json({ error: "Something went wrong.", code: "internal" }, 500),
    });
    expect(card().get(".alert-danger").text()).toBe("Something went wrong.");
    await saveButton().trigger("click");
    await settle();
    expect(sent(fetchMock, `PUT ${DRAFT}`)).not.toHaveProperty("autopay");
  });

  it("says under the card why the tick is refused once autopay was turned off, and reads it again", async () => {
    let reads = 0;
    await open("/invoices/drafts/4", {
      [HARBOR_AUTOPAY]: () => json(reads++ === 0 ? staffAutopay() : autopayOff()),
      [`PUT ${DRAFT}`]: () =>
        json(
          {
            error: "Autopay is off for Harbor & Pine Dental: they pay this invoice from the email or the portal.",
            code: "autopay_off",
            details: { field: "autopay" },
          },
          409,
        ),
    });
    await field("Charge this invoice to it too, when it is sent").setValue(true);
    await saveButton().trigger("click");
    await settle();
    expect(asked(fetchMock).filter((a) => a === HARBOR_AUTOPAY)).toHaveLength(2);
    expect(card().get('[role="alert"]').text()).toBe(
      "Autopay is off for Harbor & Pine Dental: they pay this invoice from the email or the portal.",
    );
    expect(body().text()).toContain("Harbor & Pine Dental does not pay by autopay");
    expect(wrapper!.find(".alert-danger").exists()).toBe(false);
  });

  it("names the customer though the rest of them could not be read, and whose agreement the tick needs", async () => {
    const unread = {
      "GET /admin/customers/harbor-pine-dental": () => json({ error: "internal error", code: "internal_error" }, 500),
    };
    await open("/invoices/drafts/4", unread);
    expect(body().text()).toBe(
      "Harbor & Pine Dental does not pay by autopay: they pay this invoice from the email or the portal.",
    );
    expect(linesSub()).toContain("Harbor & Pine Dental’s address sets the rate.");
    wrapper!.unmount();
    await open("/invoices/drafts/4", { ...unread, [HARBOR_AUTOPAY]: staffAutopay() });
    expect(wrapper!.get(`[id="${tick().getAttribute("aria-describedby")}"]`).text()).toBe(
      "Only if Harbor & Pine Dental agreed to this invoice being charged. Otherwise they pay it from the email or the portal.",
    );
  });

  it("says in the checks beside Preview whether autopay charges it, and to what", async () => {
    await open("/invoices/drafts/4?view=preview", { [WORK]: draftWorked }, sender);
    expect(ready()).toContain("Not charged by autopay");
    wrapper!.unmount();
    await open(
      "/invoices/drafts/4?view=preview",
      { [WORK]: draftWorked, [`GET ${DRAFT}`]: { ...draft, autopay: true }, [HARBOR_AUTOPAY]: staffAutopay() },
      sender,
    );
    expect(ready()).toEqual([
      "Due December 22, 2026, net 15",
      "In English and US dollars, as set for Harbor & Pine Dental",
      "Charged to Visa ••4242 by autopay when it is sent",
      "Takes the number INV-2026-0004",
    ]);
    wrapper!.unmount();
    await open(
      "/invoices/drafts/4?view=preview",
      {
        [WORK]: draftWorked,
        [`GET ${DRAFT}`]: { ...draft, subscription: 1 },
        [HARBOR_AUTOPAY]: staffAutopay({ charge_on: "due" }),
      },
      sender,
    );
    expect(ready()).toContain("Charged to Visa ••4242 by autopay on December 22, 2026");
    // Nothing is said of autopay when it could not be read.
    wrapper!.unmount();
    await open("/invoices/drafts/4?view=preview", { [WORK]: draftWorked, [HARBOR_AUTOPAY]: failing }, sender);
    expect(ready()).toEqual([
      "Due December 22, 2026, net 15",
      "In English and US dollars, as set for Harbor & Pine Dental",
      "Takes the number INV-2026-0004",
    ]);
  });
});

describe("the editor's How they can pay", () => {
  const paying = {
    site: "billing.fjordworks.example",
    methods: ["card", "paypal", "bank_account"],
    fee_percent: 3,
    fee_fixed: 0,
    paypal_fee_percent: 3.5,
    paypal_fee_fixed: 0,
    online_only: false,
  };
  const offering = { "GET /admin/invoices/choices": { ...choices, paying, least: 5000 }, [WORK]: draftWorked };
  const card = () => wrapper!.find('[data-test="how-they-pay"]');
  const labels = () =>
    card()
      .findAll(".form-check-label")
      .map((l) => l.text());
  const note = () => wrapper!.get(".bc-sheet-notes > div").text();
  const ready = () =>
    wrapper!
      .findAll(".col-xl-4 .card")
      .find((c) => c.get("h2").text() === "Ready to send")!
      .findAll("li")
      .map((li) => li.text());
  const show = async (tab: "Edit" | "Preview") => {
    await wrapper!
      .findAll("button, a")
      .find((b) => b.text() === tab)!
      .trigger("click");
    await settle();
  };

  it("stands over Autopay with every way on, and keeps the ways and the part payments turned off", async () => {
    await open("/invoices/drafts/4", {
      ...offering,
      [`PUT ${DRAFT}`]: { ...draft, ways_off: ["card", "by_hand"], parts: false },
    });
    expect(wrapper!.findAll(".col-lg-5 .card h2").map((h) => h.text())).toEqual([
      "How they can pay",
      "Autopay",
      "Reminders",
    ]);
    expect(labels()).toEqual([
      "Card, with the 3% fee",
      "PayPal, with the 3.5% fee",
      "US bank account, no fee",
      "Check or bank transfer, recorded by staff",
      "Allow part payments, at least $50.00",
    ]);
    await field("Card, with the 3% fee").setValue(false);
    await field("Check or bank transfer, recorded by staff").setValue(false);
    await field("Allow part payments, at least $50.00").setValue(false);
    await saveButton().trigger("click");
    await settle();
    expect(sent(fetchMock, `PUT ${DRAFT}`)).toMatchObject({ ways_off: ["card", "by_hand"], parts: false });
    expect((field("Card, with the 3% fee").element as HTMLInputElement).checked).toBe(false);
  });

  it("opens with what the draft turned off, and previews the invoice paid by the ways left alone", async () => {
    await open("/invoices/drafts/4", {
      ...offering,
      [`GET ${DRAFT}`]: { ...draft, ways_off: ["paypal"], parts: false },
    });
    expect((field("PayPal, with the 3.5% fee").element as HTMLInputElement).checked).toBe(false);
    expect((field("Allow part payments, at least $50.00").element as HTMLInputElement).checked).toBe(false);
    await show("Preview");
    expect(note()).toBe(
      "PayingPay online at billing.fjordworks.example: card (a 3% processing fee is added) or bank account (no fee). " +
        "Checks to Fjord Works LLC, at the address above.",
    );
    await show("Edit");
    await field("Card, with the 3% fee").setValue(false);
    await field("Check or bank transfer, recorded by staff").setValue(false);
    await show("Preview");
    expect(note()).toBe("PayingPay online at billing.fjordworks.example: bank account (no fee).");
  });

  it("says how to pay by check once every way online is off, whatever is ticked, and checks it", async () => {
    await open("/invoices/drafts/4?view=preview", {
      ...offering,
      [`GET ${DRAFT}`]: { ...draft, ways_off: ["card", "paypal", "bank_account"] },
    });
    expect(note()).toBe("PayingChecks to Fjord Works LLC, at the address above.");
    expect(ready()).toContain("Paid by check or bank transfer");
    // While nothing is taken online there is nothing to turn off, and the checks say nothing of paying.
    wrapper!.unmount();
    await open("/invoices/drafts/4?view=preview", { [WORK]: draftWorked });
    expect(card().exists()).toBe(false);
    expect(ready()).not.toContain("Paid by check or bank transfer");
  });

  it("offers the ways an invoice in the customer's currency can be paid by", async () => {
    await open("/invoices/drafts/4", {
      ...offering,
      "GET /admin/customers/harbor-pine-dental": { ...harbor, currency: "HUF", fees: false },
    });
    // Neither a bank account nor PayPal pays in forints, and the customer pays no fees.
    expect(labels().slice(0, 2)).toEqual(["Card", "Check or bank transfer, recorded by staff"]);
  });

  it("says what the server refused of the ways, until one is turned on or off", async () => {
    await open("/invoices/drafts/4", {
      ...offering,
      [`PUT ${DRAFT}`]: refused("Leave at least one way to pay it.", "ways_off"),
    });
    await saveButton().trigger("click");
    await settle();
    expect(card().get('[role="alert"]').text()).toBe("Leave at least one way to pay it.");
    await field("Card, with the 3% fee").setValue(false);
    expect(card().find('[role="alert"]').exists()).toBe(false);
  });

  it("says autopay will not charge an invoice that does not take what autopay charges, with no tick", async () => {
    await open("/invoices/drafts/4", {
      ...offering,
      "GET /admin/payments/autopay/harbor-pine-dental": staffAutopay(),
      [`GET ${DRAFT}`]: { ...draft, autopay: true },
    });
    const autopay = () => wrapper!.get('[data-test="autopay-card"]');
    expect(autopay().find("input").exists()).toBe(true);
    await field("Card, with the 3% fee").setValue(false);
    expect(autopay().find("input").exists()).toBe(false);
    expect(autopay().text()).toContain(
      "This invoice isn’t paid by card, so autopay doesn’t charge it: Harbor & Pine Dental pays it themselves.",
    );
    await show("Preview");
    expect(ready()).toContain("Not charged by autopay");
    // The tick is as it was once the way is on again.
    await show("Edit");
    await field("Card, with the 3% fee").setValue(true);
    expect((autopay().get("input").element as HTMLInputElement).checked).toBe(true);
  });
});

describe("the invoice's custom fields", () => {
  // Batch, a note staff keep on invoices, which is not printed.
  const batch: CustomField = { ...poNumber, id: 7, name: "Batch", var: "batch", on_pdf: false, in_portal: false };
  const shownManager: CustomField = { ...accountManager, on_pdf: true };
  const fields = { "GET /admin/custom-fields": { items: [...drawn(), batch] } };
  const requiring = { ...harbor, fields: { po_required: "yes", account_manager: "Priya Nair" } };
  const col = (label: string) => labelled(label).col;
  const under = (label: string) => col(label).find(".form-text, .invalid-feedback").text();

  it("asks for those on invoices at the end of Bill to, as the drawing's PO number, required as the customer says", async () => {
    await open("/invoices/drafts/4", { ...fields, [`GET ${DRAFT}`]: { ...draft, fields: { batch: "B-7" } } });
    const bill = wrapper!.findAll(".card").find((c) => c.find("h2").text() === "Bill to")!;
    expect(
      bill
        .findAll(".form-label")
        .slice(-3)
        .map((l) => l.text().replace(/\s+/g, " ")),
    ).toEqual(["Number", "PO number (optional)", "Batch (optional)"]);
    expect(col("PO number").classes()).toEqual(["col-md-6", "col-xl-4"]);
    expect(under("PO number")).toBe("A custom field, set in Settings › Custom fields.");
    expect(value("PO number")).toBe("");
    expect(value("Batch")).toBe("B-7");

    // A customer whose PO required is yes needs one.
    wrapper!.unmount();
    await open("/invoices/drafts/4", { ...fields, "GET /admin/customers/harbor-pine-dental": requiring });
    expect(col("PO number").get(".form-label").text()).toBe("PO number *");
    expect(field("PO number").attributes("required")).toBeDefined();
  });

  it("sends every field with the draft, an empty one as nothing, and says under one what the server refused", async () => {
    let refusal: (() => Response) | null = refused(
      "PO number takes text of 500 characters at most.",
      "fields.po_number",
    );
    await open("/invoices/drafts/4", {
      ...fields,
      [WORK]: draftWorked,
      [`PUT ${DRAFT}`]: () => (refusal ? refusal() : json({ ...draft, fields: { po_number: "PO-4471" } })),
    });
    await field("PO number").setValue("PO-4471");
    await saveButton().trigger("click");
    await settle();
    expect((sent(fetchMock, `PUT ${DRAFT}`) as { fields: unknown }).fields).toEqual({
      po_number: "PO-4471",
      batch: "",
    });
    expect(feedback("PO number").text()).toBe("PO number takes text of 500 characters at most.");
    expect(field("PO number").classes()).toContain("is-invalid");
    expect(wrapper!.find(".alert-danger").exists()).toBe(false);
    // Changed, the refusal is gone.
    await field("PO number").setValue("PO-4472");
    expect(feedback("PO number").exists()).toBe(false);

    refusal = null;
    await saveButton().trigger("click");
    await settle();
    expect(value("PO number")).toBe("PO-4471");
    expect(toasts()).toEqual(["Draft saved."]);
  });

  it("sends a field of several choices with none ticked as an empty list", async () => {
    const rooms: CustomField = { ...poNumber, id: 8, name: "Rooms", var: "rooms", kind: "several_of" };
    rooms.choices = ["Front desk", "Server room"];
    await open("/invoices/drafts/4", { "GET /admin/custom-fields": { items: [rooms] }, [WORK]: draftWorked });
    await saveButton().trigger("click");
    await settle();
    expect(sent(fetchMock, `PUT ${DRAFT}`)).toMatchObject({ fields: { rooms: [] } });
  });

  it("previews them as the invoice sent will print them: its own in the facts, the customer's under Bill to", async () => {
    await open("/invoices/drafts/4?view=preview", {
      "GET /admin/custom-fields": { items: [poRequired, shownManager, poNumber, batch] },
      "GET /admin/customers/harbor-pine-dental": { ...requiring, fields: { account_manager: "Priya Nair" } },
      [`GET ${DRAFT}`]: { ...draft, fields: { po_number: "PO-4471", batch: "B-7" } },
      [WORK]: draftWorked,
    });
    const sheet = wrapper!.get(".bc-sheet");
    expect(sheet.findAll(".bc-sheet-facts dt").map((d) => d.text())).toEqual([
      "Invoice",
      "Date",
      "Due",
      "Terms",
      "PO number",
    ]);
    expect(sheet.findAll(".bc-sheet-facts dd").at(-1)!.text()).toBe("PO-4471");
    // PO required, not shown to customers, is not printed, nor Batch; Account manager is.
    expect(sheet.get(".bc-sheet-party").text()).toContain("Account manager: Priya Nair");
    expect(sheet.text()).not.toContain("PO required");
    expect(sheet.text()).not.toContain("B-7");
  });

  it("previews a yes-or-no field as yes or no, and nothing of a field left empty", async () => {
    const shownRequired: CustomField = { ...poRequired, on_pdf: true };
    const printed = async (theirs: Customer["fields"]) => {
      wrapper?.unmount();
      await open("/invoices/drafts/4?view=preview", {
        "GET /admin/custom-fields": { items: [shownRequired, shownManager, poNumber] },
        "GET /admin/customers/harbor-pine-dental": { ...harbor, fields: theirs },
        [WORK]: draftWorked,
      });
      return wrapper!.get(".bc-sheet");
    };
    const yes = await printed({ po_required: "yes" });
    expect(yes.get(".bc-sheet-party").text()).toContain("PO required: Yes");
    expect(yes.text()).not.toContain("Account manager");
    expect(yes.findAll(".bc-sheet-facts dt").map((d) => d.text())).not.toContain("PO number");
    // One never answered is no, as the server keeps it.
    expect((await printed({})).get(".bc-sheet-party").text()).toContain("PO required: No");
  });

  it("says over the form what stops the fields being read", async () => {
    await open("/invoices/new", {
      "GET /admin/custom-fields": () => json({ error: "internal error", code: "internal_error" }, 500),
    });
    expect(wrapper!.get(".alert-danger").text()).toBe("Something went wrong on the server. Try again in a moment.");
    expect(wrapper!.find("form").exists()).toBe(false);
  });
});

describe("the editor's project time", () => {
  const invoicer: Staff = { ...biller, permissions: [...biller.permissions, "time.invoice"] };
  const ref = "f".repeat(32);
  // Harbor & Pine's projects: one by the hour with time on no invoice, one whose time is all on a draft, a fixed price
  // and one billed in another currency.
  const project = (id: number, name: string, more: Partial<Project> = {}): Project => ({
    ...move,
    id,
    name,
    customer: { slug: "harbor-pine-dental", name: "Harbor & Pine Dental" },
    ...more,
  });
  const projects = {
    items: [
      project(9, "Patient portal integration", { unbilled_minutes: 75, drafted_minutes: 0 }),
      project(10, "Records archive", { unbilled_minutes: 60, drafted_minutes: 60 }),
      project(11, "New website", { billing: "fixed", unbilled_minutes: 0 }),
      project(12, "Clinic in Montreal", { currency: "CAD", unbilled_minutes: 30 }),
    ],
  };
  const unbilled = {
    ...unbilledMove(),
    project: {
      id: 9,
      name: "Patient portal integration",
      customer: { slug: "harbor-pine-dental", name: "Harbor & Pine Dental" },
      currency: "USD",
      rate: 15000,
    },
    entries: [unbilledMove().entries[0]!],
  };
  // The draft once the time is on it: a line of it under the others, billing 1.25 h of the portal's time.
  const withTime: Draft = {
    ...draft,
    lines: [
      ...draft.lines,
      {
        kind: "item",
        product: "",
        description: "Web development",
        details: "Patient portal integration, Dec 8 (time from the project)",
        quantity: 1250,
        unit_price: 15000,
        taxable: false,
        discount_percent: 0,
        discount_amount: 0,
        amount: 18750,
        time_ref: ref,
        minutes: 75,
      },
    ],
    project: {
      id: 9,
      name: "Patient portal integration",
      billing: "hourly",
      rate: 15000,
      minutes: 75,
      logged_by: ["Priya Nair", "Sam Ortiz"],
    },
  };
  const timeItem = () =>
    wrapper!.findAll(".bc-admin-addmenu > .dropdown-item").find((b) => b.text().startsWith("Time from a project"));
  async function chooseTime(): Promise<void> {
    await wrapper!.get(".bc-admin-strip button[data-bs-toggle]").trigger("click");
    await settle();
    await timeItem()!.trigger("click");
    await settle();
  }

  it("keeps the draft, offers the customer's projects with time to invoice, and puts the time chosen under the lines", async () => {
    await open(
      `${DRAFT.replace("/admin", "")}`,
      {
        "GET /admin/customers/harbor-pine-dental/projects": projects,
        "GET /admin/projects/9/unbilled": unbilled,
        [`POST ${DRAFT}/time`]: withTime,
        [WORK]: worked([50_000, 62_000, -11_200, 18_750]),
      },
      invoicer,
    );
    expect(wrapper!.find("[data-test=project-time]").exists()).toBe(false);
    await chooseTime();
    // The draft was kept first, as Send keeps it.
    expect(asked(fetchMock)).toContain(`PUT ${DRAFT}`);
    const w = await opened();
    expect(w.find(".modal-title").text()).toBe("Invoice unbilled time");
    expect(w.find("select").exists()).toBe(false);
    expect(w.find("p").text()).toBe(
      "Choose the time to put on this draft for Harbor & Pine Dental. Nothing is sent until you send the draft.",
    );
    expect(w.find("button[type=submit]").text()).toBe("Add $187.50 to the draft");
    await w.find("button[type=submit]").trigger("submit");
    await settle();
    expect(sent(fetchMock, `POST ${DRAFT}/time`)).toEqual({ project: 9, entries: [101], lines: "all" });
    expect(descriptions()).toEqual(["Website care", "Desktop workstation", "Discount", "Web development"]);
    expect(wrapper!.findAll("table [data-test=time-chip]").map((c) => c.text())).toEqual([
      "1.25 h from Patient portal integration",
    ]);
    const card = wrapper!.get("[data-test=project-time]");
    expect(card.get("h2").text()).toBe("From project time");
    expect(card.get("a").text()).toBe("Patient portal integration");
    expect(card.get(".small").text()).toBe(
      "1.25 h at $150.00 an hour, logged by Priya Nair and Sam Ortiz. Sending this invoice marks the time invoiced on the project.",
    );
    expect(useToastsStore().items.at(-1)?.message).toBe("Added the time to the draft.");
    // Saved again, the line carries its reference back, so the time stays on the draft.
    await saveButton().trigger("click");
    await settle();
    expect(
      (sent(fetchMock, `PUT ${DRAFT}`) as { lines: { time_ref?: string }[] }).lines.map((l) => l.time_ref),
    ).toEqual([undefined, undefined, undefined, ref]);
  });

  it("puts the time under lines typed after its window was closed, and keeps what was typed before it opened", async () => {
    const reading = held();
    const adding = held();
    await open(
      `${DRAFT.replace("/admin", "")}`,
      {
        "GET /admin/customers/harbor-pine-dental/projects": reading.answer,
        "GET /admin/projects/9/unbilled": unbilled,
        [`POST ${DRAFT}/time`]: adding.answer,
        [WORK]: draftWorked,
      },
      invoicer,
    );
    await chooseTime();
    await field("Title").setValue("Typed meanwhile");
    await reading.give(projects);
    const w = await opened();
    await w.find("button[type=submit]").trigger("submit");
    const hidden = new Promise((resolve) => w.element.addEventListener("hidden.bs.modal", resolve, { once: true }));
    await w.get(".modal-footer [data-bs-dismiss=modal]").trigger("click");
    await hidden;
    await tableRows()[0]!.get('[data-part="description"]').setValue("Website care, two sites");
    await adding.give(withTime);
    expect(value("Title")).toBe("Typed meanwhile");
    expect(descriptions()).toEqual(["Website care, two sites", "Desktop workstation", "Discount", "Web development"]);
    await saveButton().trigger("click");
    await settle();
    // The time stays on the draft, by the reference its line carries.
    expect(
      (sent(fetchMock, `PUT ${DRAFT}`) as { lines: { time_ref?: string }[] }).lines.map((l) => l.time_ref),
    ).toEqual([undefined, undefined, undefined, ref]);
  });

  // Two of the customer's projects with time to invoice.
  const two = {
    items: [
      project(9, "Patient portal integration", { unbilled_minutes: 75, drafted_minutes: 0 }),
      project(13, "Phones", { unbilled_minutes: 45, drafted_minutes: 0 }),
    ],
  };

  it("offers only the project a draft bills already", async () => {
    await open(
      `${DRAFT.replace("/admin", "")}`,
      {
        [`GET ${DRAFT}`]: withTime,
        [`PUT ${DRAFT}`]: withTime,
        "GET /admin/customers/harbor-pine-dental/projects": two,
        "GET /admin/projects/9/unbilled": unbilled,
      },
      invoicer,
    );
    await chooseTime();
    const w = await opened();
    expect(w.find("select").exists()).toBe(false);
    expect(asked(fetchMock)).toContain("GET /admin/projects/9/unbilled");
    expect(asked(fetchMock)).not.toContain("GET /admin/projects/13/unbilled");
  });

  it("chooses among the customer's projects when several have time, and opens again once closed", async () => {
    await open(
      `${DRAFT.replace("/admin", "")}`,
      {
        "GET /admin/customers/harbor-pine-dental/projects": two,
        "GET /admin/projects/9/unbilled": unbilled,
        "GET /admin/projects/13/unbilled": { ...unbilled, project: { ...unbilled.project, id: 13, name: "Phones" } },
      },
      invoicer,
    );
    await chooseTime();
    const w = await opened();
    expect(w.findAll("select option").map((o) => o.text())).toEqual(["Patient portal integration", "Phones"]);
    await w.get("select").setValue("13");
    await settle();
    expect(asked(fetchMock)).toContain("GET /admin/projects/13/unbilled");
    const gone = new Promise((resolve) => w.element.addEventListener("hidden.bs.modal", resolve, { once: true }));
    await w.get(".modal-footer [data-bs-dismiss=modal]").trigger("click");
    await gone;
    await chooseTime();
    expect((await opened()).get<HTMLSelectElement>("select").element.value).toBe("9");
  });

  it("offers no project while the draft could not be kept first, and says why", async () => {
    await open(
      `${DRAFT.replace("/admin", "")}`,
      {
        [`PUT ${DRAFT}`]: refused("A title is 200 characters at most.", "title"),
        "GET /admin/customers/harbor-pine-dental/projects": two,
      },
      invoicer,
    );
    await chooseTime();
    expect(feedback("Title").text()).toBe("A title is 200 characters at most.");
    expect(asked(fetchMock)).not.toContain("GET /admin/customers/harbor-pine-dental/projects");
    expect(document.body.querySelector(".modal.show")).toBeNull();
  });

  it("says when the customer has no project with time to invoice, and offers none to the roles that do not invoice time", async () => {
    await open(
      `${DRAFT.replace("/admin", "")}`,
      { "GET /admin/customers/harbor-pine-dental/projects": { items: projects.items.slice(1) } },
      invoicer,
    );
    await chooseTime();
    expect(useToastsStore().items.at(-1)?.message).toBe("Harbor & Pine Dental has no project with time to invoice.");
    expect(document.body.querySelector(".modal.show")).toBeNull();
    wrapper!.unmount();
    wrapper = null;
    await open(`${DRAFT.replace("/admin", "")}`);
    await wrapper!.get(".bc-admin-strip button[data-bs-toggle]").trigger("click");
    await settle();
    expect(timeItem()).toBeUndefined();
  });

  it("says why the projects could not be read", async () => {
    await open(
      `${DRAFT.replace("/admin", "")}`,
      {
        "GET /admin/customers/harbor-pine-dental/projects": () =>
          json({ code: "forbidden", error: "Your role cannot see them." }, 403),
      },
      invoicer,
    );
    await chooseTime();
    expect(useToastsStore().items.at(-1)?.message).toBe("Your role cannot see them.");
  });

  it("names the project of a fixed price whose milestone it bills", async () => {
    await open(
      `${DRAFT.replace("/admin", "")}`,
      {
        [`GET ${DRAFT}`]: {
          ...draft,
          project: { id: 11, name: "New website", billing: "fixed", rate: 0, minutes: 0, logged_by: [] },
        },
      },
      invoicer,
    );
    const card = wrapper!.get("[data-test=project-time]");
    expect(card.get("h2").text()).toBe("From a project");
    expect(card.get(".small").text()).toBe(
      "A milestone of its fixed price. Sending this invoice marks the milestone invoiced on the project.",
    );
    expect(wrapper!.find("[data-test=time-chip]").exists()).toBe(false);
  });
});
