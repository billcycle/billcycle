// SPDX-License-Identifier: Apache-2.0
import { DOMWrapper, flushPromises, mount, type VueWrapper } from "@vue/test-utils";
import { afterEach, beforeEach, describe, expect, it, vi } from "vitest";
import { createMemoryHistory, createRouter, type Router } from "vue-router";

import { answer, asked, sent, type Answers } from "@/__tests__/answer";
import { notices } from "@/__tests__/notices";
import { json, sam } from "@/__tests__/staff";
import PageView from "@/components/PageView.vue";
import { harbor } from "@/features/customers/__tests__/customers";
import type { Customer } from "@/features/customers/api";
import { choices, product } from "@/features/invoices/__tests__/invoices";
import AddLineMenu from "@/features/invoices/components/AddLineMenu.vue";
import { autopayByCode, autopayOff, bankKept, staffAutopay } from "@/features/payments/__tests__/payments";
import type { Run, SubscriptionForm, Worked } from "@/features/subscriptions/api";
import SubscriptionEditView from "@/features/subscriptions/SubscriptionEditView.vue";
import { useAdminSessionStore, type Staff } from "@/stores/adminSession";
import { useTitleStore } from "@/stores/title";
import { useToastsStore } from "@/stores/toasts";

import { subscription } from "./subscriptions";

const fetchMock = vi.fn<typeof fetch>();
// The days are said as this year's, which leaves the year out, on the tests' today; and the moment the page waits once
// typing stops passes as the tests say (settle).
beforeEach(() => {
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

const sender: Staff = { ...sam, role: "billing", permissions: ["customers.read", "documents.write", "invoices.send"] };

// Kestrel Law, on Net 30, whose invoices go to one address.
const kestrel: Customer = {
  ...harbor,
  slug: "kestrel-law",
  name: "Kestrel Law",
  contact: "Maya Brooks",
  email: "billing@kestrel.example",
  send_to: ["billing@kestrel.example"],
  terms_days: 30,
};

const WORK = "POST /admin/subscriptions/work-out";
const HARBOR_AUTOPAY = "GET /admin/payments/autopay/harbor-pine-dental";
const ONE = "/admin/subscriptions/7";
// Three runs a month apart from January 1, due on Net 30.
const RUNS: Run[] = [
  { on: "2027-01-01", due_on: "2027-01-31" },
  { on: "2027-02-01", due_on: "2027-03-03" },
  { on: "2027-03-01", due_on: "2027-03-31" },
];
const worked = (lines: number[], next: Run[] = RUNS): Worked => ({
  lines,
  amount: lines.reduce((sum, n) => sum + n, 0),
  next,
});
const refused = (error: string, field?: string) => () =>
  json({ error, code: "validation", details: field ? { field } : {} }, 422);

const failing = () => json({ error: "internal error", code: "internal_error" }, 500);
// held is an answer that comes when it is let go.
function held(): { answer: () => Promise<Response>; release: (r: Response) => void } {
  let release: (r: Response) => void = () => {};
  const waiting = new Promise<Response>((resolve) => (release = resolve));
  return { answer: () => waiting, release: (r) => release(r) };
}

const answers = (more: Answers = {}): Answers => ({
  "GET /admin/invoices/choices": choices,
  "GET /admin/customers/harbor-pine-dental": harbor,
  "GET /admin/customers/kestrel-law": kestrel,
  // Autopay is off for both, unless a test says otherwise.
  [HARBOR_AUTOPAY]: autopayOff(),
  "GET /admin/payments/autopay/kestrel-law": autopayOff(),
  "GET /admin/payments/autopay/gone-co": autopayOff(),
  "GET /admin/products": { items: [product()], total: 1, limit: 100, offset: 0 },
  [WORK]: worked([]),
  "POST /admin/subscriptions": subscription(),
  [`GET ${ONE}`]: subscription(),
  [`PUT ${ONE}`]: subscription(),
  ...more,
});

const Blank = { template: "<p>page</p>" };
async function open(at: string, more: Answers = {}, me: Staff = sender): Promise<Router> {
  useAdminSessionStore().me = me;
  answer(fetchMock, answers(more));
  const router = createRouter({
    history: createMemoryHistory(),
    routes: [
      { path: "/subscriptions", name: "admin-subscriptions", component: Blank },
      { path: "/subscriptions/new", name: "admin-subscription-new", component: SubscriptionEditView },
      { path: "/subscriptions/:id(\\d+)", name: "admin-subscription", component: Blank },
      { path: "/subscriptions/:id(\\d+)/edit", name: "admin-subscription-edit", component: SubscriptionEditView },
      { path: "/customers/:slug", name: "admin-customer", component: Blank },
      { path: "/customers/:slug/payment-methods", name: "admin-customer-methods", component: Blank },
      { path: "/:pathMatch(.*)*", name: "admin-not-found", component: { template: "<p>Page not found</p>" } },
    ],
  });
  await router.push(at);
  // Shown as the frame shows it: each subscription's form is a page of its own, and so is a new one's.
  wrapper = mount(PageView, { global: { plugins: [router] }, attachTo: document.body });
  await settle();
  return router;
}

// settle lets what the page asks for come back, after ms: the runs' first asking goes at once, the rest a moment after
// typing stops.
async function settle(ms = 0): Promise<void> {
  await flushPromises();
  await vi.advanceTimersByTimeAsync(ms);
  await flushPromises();
}

// labelled is the control a label names, with the column it is in.
function labelled(label: string): { control: DOMWrapper<HTMLElement>; col: DOMWrapper<HTMLElement> } {
  for (const l of wrapper!.findAll("label")) {
    const words = l
      .text()
      .replace(/\s*\*$/, "")
      .trim();
    const control = wrapper!.find<HTMLElement>(`[id="${l.attributes("for")}"]`);
    if (words === label && control.exists()) {
      return { control, col: new DOMWrapper(l.element.closest<HTMLElement>(".col-12, .col-md-6, .form-check")!) };
    }
  }
  throw new Error(`no field called ${label}`);
}
const field = (label: string) => labelled(label).control;
// NOTE is the note's label, which says it is optional.
const NOTE = "Note to the customer (optional)";
const value = (label: string) => (field(label).element as HTMLInputElement).value;
const named = (aria: string) => wrapper!.get<HTMLInputElement>(`[aria-label="${aria}"]`);
const help = (label: string) => wrapper!.get(`[id="${field(label).attributes("aria-describedby")}"]`).text();
const feedback = (label: string) => labelled(label).col.find(".invalid-feedback");
const tableRows = () => wrapper!.findAll("table.bc-lines-edit tbody tr");
const amounts = () => tableRows().map((tr) => tr.get("td.bc-money").text());
const eachInvoice = () => wrapper!.get(".bc-admin-totals .bc-row-line").text();
const card = (title: string) => wrapper!.findAll(".card").find((c) => c.find(".card-header h2").text() === title);
const runs = () =>
  card("The next three")!
    .findAll("li")
    .map((li) => [
      li.get(".bc-org").text(),
      li.get(".fw-semibold").text(),
      li.get(".small").text(),
      li.get(".bc-money").text(),
    ]);
const waits = () => card("The next three")!.get(".card-body p").text();
// What is said under the Ends choices.
const endsFeedback = () =>
  new DOMWrapper(wrapper!.get("[role=radiogroup]").element.parentElement!).find(".invalid-feedback");
const works = () => asked(fetchMock).filter((a) => a === WORK);
const lastWork = () => sent(fetchMock, WORK) as SubscriptionForm;
const save = () => wrapper!.findAll(".bc-head .bc-acts button").find((b) => /^Save/.test(b.text()))!;
const toasts = () => useToastsStore().items.map((t) => t.message);
async function typeLine(row: number, description: string, price: string): Promise<void> {
  const tr = tableRows()[row]!;
  await tr.get('[data-part="description"]').setValue(description);
  await tr.get('input[aria-label="Rate"]').setValue(price);
}

describe("a new subscription", () => {
  it("starts on the first of next month, every month on the day it starts, on new customers' terms, as drawn", async () => {
    await open("/subscriptions/new");
    expect(wrapper!.get("h1").text()).toBe("New subscription");
    expect(wrapper!.find("h1 .bc-badge").exists()).toBe(false);
    expect(wrapper!.get(".bc-head .bc-sub").text()).toBe(
      "It issues an invoice on a schedule, and charges it when autopay is on for the customer.",
    );
    expect(useTitleStore().own).toBe("New subscription");
    expect(useTitleStore().crumb).toBe("New");
    const acts = wrapper!.findAll(".bc-head .bc-acts > *");
    expect(acts.map((a) => a.text())).toEqual(["Cancel", "Save and schedule"]);
    expect(acts[0]!.attributes("href")).toBe("/subscriptions");

    expect(
      field("Customer")
        .findAll("option")
        .map((o) => o.text()),
    ).toEqual(["Choose a customer", "Harbor & Pine Dental", "Kestrel Law"]);
    expect(value("Customer")).toBe("");
    expect(field("Customer").attributes("disabled")).toBeUndefined();
    expect(field("Name").attributes("placeholder")).toBe("What it bills for, such as Website care");
    expect(help("Name")).toBe("Shown on each invoice and in the portal.");

    const lines = card("What each invoice bills")!;
    expect(lines.get(".bc-sub").text()).toBe("{month} and {year} are filled in on each run, as January 2027.");
    expect(tableRows()).toHaveLength(1);
    expect(eachInvoice()).toBe("Each invoice$0.00");
    // Only Add a line, as drawn: Add a discount is in its menu.
    expect(lines.find(".bc-admin-strip .btn-link").exists()).toBe(false);

    expect(value("Every")).toBe("1");
    expect(named("Unit").element.value).toBe("months");
    expect(
      named("Unit")
        .findAll("option")
        .map((o) => o.text()),
    ).toEqual(["days", "weeks", "months", "years"]);
    expect(named("Day of the month").element.value).toBe("1");
    expect(value("Starts")).toBe("2027-01-01");
    expect(field("Starts").attributes("min")).toBe("2026-12-08");
    expect(
      field("Payment terms")
        .findAll("option")
        .map((o) => o.text()),
    ).toEqual(["Due on receipt", "Net 7", "Net 15", "Net 30", "Net 45", "Net 60"]);
    expect(value("Payment terms")).toBe("30");
    expect((field("Never; it runs until it is ended").element as HTMLInputElement).checked).toBe(true);

    const sendItself = field("Send by itself").element as HTMLInputElement;
    expect(sendItself.checked).toBe(true);
    expect(help("Send by itself")).toBe(
      "Issued and emailed on the day. Off: made as a draft, for you to check and send.",
    );
    const chargeItself = field("Charge by itself").element as HTMLInputElement;
    expect([chargeItself.checked, chargeItself.disabled]).toEqual([false, true]);
    expect(help("Charge by itself")).toBe(
      "Choose a customer first. It can be on only when autopay is on for the customer.",
    );
    // Its own note to the customer, which the drawing's settings say it can add to each invoice's.
    expect(card("Notes")).toBeDefined();
    expect(value(NOTE)).toBe("");
    expect(field(NOTE).attributes("placeholder")).toBe("Printed under the lines of each invoice");

    // The runs are worked out at once, from the schedule as it starts, with no line ready to be.
    expect(works()).toHaveLength(1);
    expect(lastWork()).toEqual({
      customer: "",
      name: "",
      send_itself: false,
      charge_itself: false,
      note: "",
      lines: [],
      every_count: 1,
      every_unit: "months",
      on_day: 1,
      starts_on: "2027-01-01",
      terms_days: 30,
      ends: "never",
      ends_on: "",
      ends_after: 0,
      made: 0,
    });
    expect(card("The next three")!.get(".bc-sub").text()).toBe("Worked out from the schedule as set");
    expect(runs()).toEqual([
      ["1", "January 1, 2027", "Issued and emailed", "$0.00"],
      ["1", "February 1, 2027", "Issued and emailed", "$0.00"],
      ["1", "March 1, 2027", "Issued and emailed", "$0.00"],
    ]);
    expect(card("What it makes")!.get("p").text()).toBe(
      "Each run issues an invoice with these lines, numbered in the year’s sequence, and emails it with a link that opens that invoice only.",
    );
    expect(card("When changes apply")).toBeUndefined();
  });

  it("offers to turn autopay on with a support code, for a role that may, while Settings let staff", async () => {
    const turner: Staff = { ...sender, permissions: [...sender.permissions, "autopay.turn_on"] };
    await open("/subscriptions/new", { [HARBOR_AUTOPAY]: autopayByCode() }, turner);
    await field("Customer").setValue("harbor-pine-dental");
    await settle(300);
    expect(help("Charge by itself")).toBe(
      "Autopay is off for Harbor & Pine Dental. Dana can turn it on in the portal, or, when they ask you to, you can " +
        "turn it on with a support code they read back. It would charge on the issue date, the customer's choice.",
    );
    const link = wrapper!.findAll("a").find((a) => a.text() === "Turn on with a support code")!;
    expect(link.attributes("href")).toBe("/customers/harbor-pine-dental/payment-methods?code=");
    wrapper!.unmount();

    // A role that may not is told only of the portal, with no way to the code.
    await open("/subscriptions/new", { [HARBOR_AUTOPAY]: autopayByCode() });
    await field("Customer").setValue("harbor-pine-dental");
    await settle(300);
    expect(help("Charge by itself")).toBe(
      "Autopay is off for Harbor & Pine Dental. Dana can turn it on in the portal. It would charge on the issue date, " +
        "the customer's choice.",
    );
    expect(wrapper!.findAll("a").some((a) => a.text() === "Turn on with a support code")).toBe(false);
  });

  it("sends the contact a link to turn autopay on themselves, for a role that may, from one already made", async () => {
    const turner: Staff = { ...sender, permissions: [...sender.permissions, "autopay.turn_on"] };
    const LINK = "POST /admin/payments/autopay/harbor-pine-dental/links";
    const send = () => wrapper!.findAll("button").find((b) => b.text() === "Send them the link");
    await open("/subscriptions/7/edit", { [LINK]: () => json({ sent_to: "office@harborpine.example" }, 201) }, turner);
    await send()!.trigger("click");
    await settle();
    expect(sent(fetchMock, LINK)).toEqual({ subscription: 7 });
    expect(toasts()).toContain("A link to turn on autopay is on its way to office@harborpine.example.");
    wrapper!.unmount();

    // A refusal is said each time it is refused, and the form stays as it was.
    const tooMany = "5 sign-in links have gone to office@harborpine.example in the last 15 minutes.";
    await open("/subscriptions/7/edit", { [LINK]: () => json({ error: tooMany, code: "rate_limited" }, 429) }, turner);
    useToastsStore().items = [];
    for (const times of [1, 2]) {
      await send()!.trigger("click");
      await settle();
      expect(toasts()).toEqual(Array(times).fill(tooMany));
      expect(send()!.attributes("disabled")).toBeUndefined();
    }
    wrapper!.unmount();

    // Not for a new one, which has no page in the portal yet; nor for one that has ended; nor for a role that may not.
    await open("/subscriptions/new", {}, turner);
    await field("Customer").setValue("harbor-pine-dental");
    await settle(300);
    expect(send()).toBeUndefined();
    wrapper!.unmount();
    await open("/subscriptions/7/edit", { [`GET ${ONE}`]: subscription({ status: "ended" }) }, turner);
    expect(send()).toBeUndefined();
    wrapper!.unmount();
    await open("/subscriptions/7/edit");
    expect(send()).toBeUndefined();
  });

  it("takes the customer's terms, and says who each invoice is emailed to, or that each is made as a draft", async () => {
    await open("/subscriptions/new", { [WORK]: worked([], [{ on: "2027-01-01", due_on: "2027-01-16" }]) });
    await field("Customer").setValue("harbor-pine-dental");
    await settle(300);
    expect(value("Payment terms")).toBe("15");
    expect(help("Send by itself")).toBe(
      "Issued and emailed to its 2 recipients on the day. Off: made as a draft, for you to check and send.",
    );
    expect(help("Charge by itself")).toBe(
      "Autopay is off for Harbor & Pine Dental. Dana can turn it on in the portal. It would charge on the issue date, " +
        "the customer's choice.",
    );
    // The terms are among what the runs are worked out from: the due days follow them.
    expect(lastWork().terms_days).toBe(15);
    expect(runs()).toEqual([["1", "January 1, 2027", "Emailed to Dana Whitfield, due Jan 16, 2027", "$0.00"]]);

    await field("Customer").setValue("kestrel-law");
    await settle(300);
    expect(value("Payment terms")).toBe("30");
    expect(help("Send by itself")).toBe(
      "Issued and emailed to billing@kestrel.example on the day. Off: made as a draft, for you to check and send.",
    );

    await field("Send by itself").setValue(false);
    await settle();
    expect(runs()[0]![2]).toBe("Made as a draft, due Jan 16, 2027");
    expect(card("What it makes")!.get("p").text()).toBe(
      "Each run makes a draft invoice with these lines, for you to check and send. It is numbered in the year’s sequence when it is sent.",
    );
    // Whether it sends itself changes none of its runs, so nothing more is asked.
    const asking = works().length;
    await field("Customer").setValue("");
    await settle(300);
    expect(runs()[0]![2]).toBe("Made as a draft, for you to check and send");
    await field("Send by itself").setValue(true);
    expect(runs()[0]![2]).toBe("Issued and emailed");
    expect(help("Charge by itself")).toBe(
      "Choose a customer first. It can be on only when autopay is on for the customer.",
    );
    expect(works()).toHaveLength(asking);
  });

  it("says who each invoice is emailed to by the first address, or the customer's name, with no contact", async () => {
    const unnamed = { ...kestrel, contact: "" };
    const work = { [WORK]: worked([], [{ on: "2027-01-01", due_on: "2027-01-31" }]) };
    await open("/subscriptions/new?customer=kestrel-law", { ...work, "GET /admin/customers/kestrel-law": unnamed });
    expect(runs()[0]![2]).toBe("Emailed to billing@kestrel.example, due Jan 31, 2027");
    wrapper!.unmount();
    await open("/subscriptions/new?customer=kestrel-law", {
      ...work,
      "GET /admin/customers/kestrel-law": { ...unnamed, email: "", send_to: [] },
    });
    expect(runs()[0]![2]).toBe("Emailed to Kestrel Law, due Jan 31, 2027");
    expect(help("Send by itself")).toBe(
      "Issued and emailed on the day. Off: made as a draft, for you to check and send.",
    );
  });

  it.each<[string, () => Response, () => Response]>([
    ["read", () => json(kestrel), () => json(staffAutopay())],
    ["refused", failing, failing],
  ])("keeps to the customer last chosen when what it asked of the one before is %s late", async (_what, c, a) => {
    const before = held();
    const autopayBefore = held();
    await open("/subscriptions/new", {
      "GET /admin/customers/kestrel-law": before.answer,
      "GET /admin/payments/autopay/kestrel-law": autopayBefore.answer,
    });
    await field("Customer").setValue("kestrel-law");
    await field("Customer").setValue("harbor-pine-dental");
    await settle();
    before.release(c());
    autopayBefore.release(a());
    await settle();
    expect([value("Customer"), value("Payment terms")]).toEqual(["harbor-pine-dental", "15"]);
    expect(feedback("Customer").exists()).toBe(false);
    expect(wrapper!.find(".alert-danger").exists()).toBe(false);
    expect((field("Charge by itself").element as HTMLInputElement).checked).toBe(false);
    expect(help("Charge by itself")).toMatch(/^Autopay is off for Harbor & Pine Dental\./);
  });

  it("starts with the customer its address names, and says when they could not be read", async () => {
    await open("/subscriptions/new?customer=kestrel-law");
    expect(value("Customer")).toBe("kestrel-law");
    expect(value("Payment terms")).toBe("30");
    wrapper!.unmount();
    await open("/subscriptions/new?customer=nobody");
    expect(value("Customer")).toBe("");
    wrapper!.unmount();
    await open("/subscriptions/new", {
      "GET /admin/customers/kestrel-law": () => json({ error: "internal error", code: "internal_error" }, 500),
    });
    await field("Customer").setValue("kestrel-law");
    await settle();
    expect(feedback("Customer").text()).toBe("Something went wrong on the server. Try again in a moment.");
  });

  it("works out what each invoice bills and its runs as the lines and the schedule are typed", async () => {
    await open("/subscriptions/new", { [WORK]: worked([95_000]) });
    await typeLine(0, "Website care, {month} {year}", "950");
    await settle(300);
    expect(lastWork().lines).toEqual([
      {
        kind: "item",
        product: "",
        description: "Website care, {month} {year}",
        details: "",
        quantity: 1000,
        unit_price: 95_000,
        taxable: false,
        discount_percent: 0,
        discount_amount: 0,
      },
    ]);
    expect(amounts()).toEqual(["$950.00"]);
    expect(eachInvoice()).toBe("Each invoice$950.00");
    expect(runs()[0]![3]).toBe("$950.00");

    // A schedule in weeks runs on no day of the month.
    await named("Unit").setValue("weeks");
    expect(wrapper!.find('[aria-label="Day of the month"]').exists()).toBe(false);
    await settle(300);
    expect([lastWork().every_unit, lastWork().on_day]).toEqual(["weeks", 0]);

    // A number emptied to be typed again leaves the runs waiting, and asks nothing until it is typed.
    const asking = works().length;
    await field("Every").setValue("");
    await settle(300);
    expect(waits()).toBe("Its runs are worked out once it has a start and a schedule.");
    expect(works()).toHaveLength(asking);
    // The lines are still worked out, by the schedule as it last was.
    await typeLine(0, "Website care", "950");
    await settle(300);
    expect([lastWork().every_count, lastWork().lines[0]!.description]).toEqual([1, "Website care"]);
    await field("Every").setValue("2");
    await settle(300);
    expect(lastWork().every_count).toBe(2);
    expect(runs()).toHaveLength(3);
  });

  it.each<[string, () => Response]>([
    ["worked out", () => json(worked([10_000]))],
    ["refused", refused("A price is 10,000,000.00 at most.", "lines")],
  ])("keeps only the answer to the last asking when the one given up is %s late", async (_what, late) => {
    const first = held();
    await open("/subscriptions/new");
    answer(fetchMock, answers({ [WORK]: first.answer }));
    await typeLine(0, "Website care", "100");
    await settle(300);
    answer(fetchMock, answers({ [WORK]: worked([20_000]) }));
    await typeLine(0, "Website care", "200");
    await settle(300);
    first.release(late());
    await settle();
    expect(amounts()).toEqual(["$200.00"]);
    expect(eachInvoice()).toBe("Each invoice$200.00");
    expect(wrapper!.find(".bc-admin-totals [role=alert]").exists()).toBe(false);
  });

  it("runs on the day it starts until a day of the month is typed, and after on the day typed", async () => {
    await open("/subscriptions/new");
    await field("Starts").setValue("2027-01-20");
    await settle(300);
    expect(named("Day of the month").element.value).toBe("20");
    expect(lastWork().on_day).toBe(20);
    expect(card("What each invoice bills")!.get(".bc-sub").text()).toContain("as January 2027.");

    const day = named("Day of the month");
    await day.setValue("");
    // Emptied to type another, the field stays empty while it is typed in, and the day still follows the start.
    expect(day.element.value).toBe("");
    await day.setValue("5");
    await settle(300);
    expect(lastWork().on_day).toBe(5);
    await field("Starts").setValue("2027-02-10");
    await settle(300);
    expect([lastWork().starts_on, lastWork().on_day]).toEqual(["2027-02-10", 5]);
    // Typed back to the start's own day, it follows the start again.
    await day.setValue("10");
    await day.trigger("blur");
    await field("Starts").setValue("2027-02-12");
    await settle(300);
    expect(day.element.value).toBe("12");
    expect(lastWork().on_day).toBe(12);
    // A start left empty leaves the runs waiting, and the example is this month's.
    await field("Starts").setValue("");
    await settle(300);
    expect(waits()).toBe("Its runs are worked out once it has a start and a schedule.");
    expect(card("What each invoice bills")!.get(".bc-sub").text()).toContain("as December 2026.");
  });

  it("ends on a day, or after so many invoices, chosen by typing either, and says when it runs no more", async () => {
    await open("/subscriptions/new");
    await field("After").setValue(true);
    await settle(300);
    // After, with no number yet, waits for one.
    expect(waits()).toBe("Its runs are worked out once it has a start and a schedule.");
    answer(fetchMock, answers({ [WORK]: worked([], RUNS.slice(0, 2)) }));
    await named("Number of invoices").setValue("2");
    await settle(300);
    expect([lastWork().ends, lastWork().ends_after, lastWork().ends_on]).toEqual(["after", 2, ""]);
    expect(runs()).toHaveLength(2);

    answer(fetchMock, answers({ [WORK]: worked([], []) }));
    await named("End date").setValue("2026-12-31");
    await settle(300);
    expect((field("On").element as HTMLInputElement).checked).toBe(true);
    expect([lastWork().ends, lastWork().ends_on, lastWork().ends_after]).toEqual(["on", "2026-12-31", 0]);
    expect(waits()).toBe("It ends before it runs again.");
    await field("Never; it runs until it is ended").setValue(true);
    await settle(300);
    expect(lastWork().ends).toBe("never");
    // The day typed before is kept for when On is chosen again.
    await field("On").setValue(true);
    await settle(300);
    expect([lastWork().ends, lastWork().ends_on]).toEqual(["on", "2026-12-31"]);
  });

  it("adds a product, a discount and an empty line from Add a line", async () => {
    await open("/subscriptions/new");
    const menu = wrapper!.getComponent(AddLineMenu);
    // A product fills in the empty line it starts with, and then takes a line of its own.
    menu.vm.$emit("product", product());
    await settle();
    expect(tableRows().map((tr) => (tr.get('[data-part="description"]').element as HTMLInputElement).value)).toEqual([
      "Desktop workstation",
    ]);
    menu.vm.$emit("product", product({ slug: "web-care", name: "Website care" }));
    menu.vm.$emit("discount");
    menu.vm.$emit("blank");
    await settle(300);
    expect(tableRows().map((tr) => (tr.get('[data-part="description"]').element as HTMLInputElement).value)).toEqual([
      "Desktop workstation",
      "Website care",
      "Discount",
      "",
    ]);
  });

  it("says under each field what the server refused, until it is changed", async () => {
    await open("/subscriptions/new", { [WORK]: refused("A subscription runs every 1 to 99 months.", "every_count") });
    // What is no number is sent as none, for the server to say what it takes.
    await field("Every").setValue("two");
    await settle(300);
    expect(lastWork().every_count).toBe(0);
    expect(labelled("Every").col.get(".invalid-feedback").text()).toBe("A subscription runs every 1 to 99 months.");
    expect(field("Every").classes()).toContain("is-invalid");

    answer(fetchMock, answers({ [WORK]: () => json({ error: "internal error", code: "internal_error" }, 500) }));
    await field("Every").setValue("1");
    await settle(300);
    expect(labelled("Every").col.find(".invalid-feedback").exists()).toBe(false);
    expect(wrapper!.get(".bc-admin-totals [role=alert]").text()).toBe(
      "Something went wrong on the server. Try again in a moment.",
    );

    const refusals: [string, string, () => DOMWrapper<Element>][] = [
      ["customer", "Choose who the subscription bills.", () => feedback("Customer")],
      ["name", "Say what it bills for, as each invoice will.", () => feedback("Name")],
      ["every_unit", "A subscription runs every so many days, weeks, months or years.", () => feedback("Every")],
      ["on_day", "A day of the month is 1 to 31.", () => feedback("Every")],
      ["starts_on", "A subscription starts today or later.", () => feedback("Starts")],
      ["terms_days", "Terms are 0 to 365 days.", () => feedback("Payment terms")],
      ["ends", "A subscription ends never, on a day, or after so many invoices.", endsFeedback],
      ["ends_on", "It cannot end before it starts.", endsFeedback],
      ["ends_after", "It ends after 1 to 999 invoices.", endsFeedback],
      ["note", "That is too long: 1000 characters at most.", () => card("Notes")!.find(".invalid-feedback")],
      ["lines", "Add what each invoice bills.", () => wrapper!.find(".bc-admin-totals [role=alert]")],
    ];
    for (const [name, words, under] of refusals) {
      answer(fetchMock, answers({ "POST /admin/subscriptions": refused(words, name) }));
      await save().trigger("click");
      await settle();
      expect(under().text()).toBe(words);
    }
    // One refused for no field is said over the form.
    answer(fetchMock, answers({ "POST /admin/subscriptions": refused("Something is not right.") }));
    await save().trigger("click");
    await settle();
    expect(wrapper!.get(".alert-danger").text()).toBe("Something is not right.");
    // A refusal of a line's price is said under it, and goes once the line changes.
    answer(
      fetchMock,
      answers({ "POST /admin/subscriptions": refused("A price is not below nothing.", "lines.0.unit_price") }),
    );
    await save().trigger("click");
    await settle();
    expect(tableRows()[0]!.text()).toContain("A price is not below nothing.");
    await typeLine(0, "Website care", "950");
    expect(tableRows()[0]!.text()).not.toContain("A price is not below nothing.");
  });

  it("says nothing of a line refused once the line has been taken away", async () => {
    const saving = held();
    await open("/subscriptions/new", { "POST /admin/subscriptions": saving.answer });
    await typeLine(0, "Website care", "950");
    wrapper!.getComponent(AddLineMenu).vm.$emit("product", product());
    await settle();
    await save().trigger("click");
    await tableRows()[1]!.get('button[aria-label="Remove the line"]').trigger("click");
    saving.release(refused("There is no product hw-7020.", "lines.1.product")());
    await settle();
    expect(tableRows()).toHaveLength(1);
    expect(wrapper!.find("table .invalid-feedback").exists()).toBe(false);
    expect(wrapper!.find(".alert-danger").exists()).toBe(false);
    expect(save().attributes("disabled")).toBeUndefined();
  });

  it("takes the terms of the customer chosen, unless others are set while they are read", async () => {
    for (const set of ["7", ""]) {
      const reading = held();
      await open("/subscriptions/new", { "GET /admin/customers/kestrel-law": reading.answer });
      await field("Customer").setValue("kestrel-law");
      if (set) {
        await field("Payment terms").setValue(set);
      }
      reading.release(json(kestrel));
      await settle();
      expect(value("Payment terms")).toBe(set || "30");
      wrapper!.unmount();
      wrapper = null;
    }
  });

  it("waits for a price that cannot be read, said under it already, before saving", async () => {
    await open("/subscriptions/new");
    await typeLine(0, "Website care", "nine fifty");
    await save().trigger("click");
    await settle();
    expect(asked(fetchMock)).not.toContain("POST /admin/subscriptions");
  });

  it("saves and schedules it, and goes to its page", async () => {
    const router = await open("/subscriptions/new?customer=harbor-pine-dental", { [WORK]: worked([95_000]) });
    await field("Name").setValue("Website care");
    await typeLine(0, "Website care, {month} {year}", "950");
    await named("Unit").setValue("years");
    await field(NOTE).setValue("Thank you for being with us.");
    await save().trigger("click");
    await settle();
    expect(sent(fetchMock, "POST /admin/subscriptions")).toEqual({
      customer: "harbor-pine-dental",
      name: "Website care",
      lines: [
        {
          kind: "item",
          product: "",
          description: "Website care, {month} {year}",
          details: "",
          quantity: 1000,
          unit_price: 95_000,
          taxable: false,
          discount_percent: 0,
          discount_amount: 0,
        },
      ],
      every_count: 1,
      every_unit: "years",
      on_day: 1,
      starts_on: "2027-01-01",
      terms_days: 15,
      ends: "never",
      ends_on: "",
      ends_after: 0,
      send_itself: true,
      charge_itself: false,
      note: "Thank you for being with us.",
      made: 0,
    });
    expect(toasts()).toContain("Subscription scheduled");
    expect(router.currentRoute.value.fullPath).toBe("/subscriptions/7");
  });

  it.each<[string, () => Promise<void>, Partial<SubscriptionForm>]>([
    [
      "in weeks, until a day",
      async () => {
        await named("Unit").setValue("weeks");
        await named("End date").setValue("2027-06-30");
      },
      { every_unit: "weeks", on_day: 0, ends: "on", ends_on: "2027-06-30", ends_after: 0 },
    ],
    [
      "for so many invoices, on terms of its own",
      async () => {
        await named("Number of invoices").setValue("12");
        await field("Payment terms").setValue("7");
      },
      { every_unit: "months", on_day: 1, ends: "after", ends_on: "", ends_after: 12, terms_days: 7 },
    ],
  ])("saves the schedule as it was set: %s", async (_what, set, kept) => {
    await open("/subscriptions/new?customer=harbor-pine-dental");
    await field("Name").setValue("Website care");
    await set();
    await save().trigger("click");
    await settle();
    expect(sent(fetchMock, "POST /admin/subscriptions")).toMatchObject(kept);
  });

  it("says when the choices could not be read", async () => {
    await open("/subscriptions/new", {
      "GET /admin/invoices/choices": () => json({ error: "internal error", code: "internal_error" }, 500),
    });
    expect(wrapper!.get(".alert-danger").text()).toBe("Something went wrong on the server. Try again in a moment.");
    expect(wrapper!.find("form").exists()).toBe(false);
    expect(save().attributes("disabled")).toBeDefined();
  });
});

describe("changing a subscription", () => {
  it("opens it as it was kept, with when changes apply, and saves the changes", async () => {
    const router = await open("/subscriptions/7/edit", { [WORK]: worked([95_000]) });
    expect(wrapper!.get("h1").text()).toBe("Website careScheduled");
    expect(wrapper!.get(".bc-head .bc-sub").text()).toBe("Harbor & Pine Dental · $950.00 a month");
    expect(wrapper!.get(".bc-head .bc-sub a").attributes("href")).toBe("/customers/harbor-pine-dental");
    expect(useTitleStore().own).toBe("Website care");
    expect(useTitleStore().crumb).toBe("Harbor & Pine Dental");
    const acts = wrapper!.findAll(".bc-head .bc-acts > *");
    expect(acts.map((a) => a.text())).toEqual(["Cancel", "Save changes"]);
    expect(acts[0]!.attributes("href")).toBe("/subscriptions/7");

    expect(value("Customer")).toBe("harbor-pine-dental");
    expect(field("Customer").attributes("disabled")).toBeUndefined();
    expect(value("Name")).toBe("Website care");
    expect(amounts()).toEqual(["$950.00"]);
    expect(value("Every")).toBe("1");
    expect(named("Day of the month").element.value).toBe("1");
    expect(value("Starts")).toBe("2027-01-01");
    expect(value("Payment terms")).toBe("15");
    expect(card("What it makes")).toBeUndefined();
    // The customer's contact is told of a new amount, as the drawing says.
    expect(
      card("When changes apply")!
        .findAll("p")
        .map((p) => p.text()),
    ).toEqual([
      "Changes apply from the next run, Jan 1, 2027. Invoices already issued stay as they are.",
      "Dana Whitfield is emailed when the amount changes.",
    ]);

    await field("Name").setValue("Website care and hosting");
    await save().trigger("click");
    await settle();
    expect(sent(fetchMock, `PUT ${ONE}`)).toMatchObject({
      customer: "harbor-pine-dental",
      name: "Website care and hosting",
      // The line goes back with its ID, so that a line a quote added stays the quote's.
      lines: [{ id: 41, description: "Website care, {month} {year}", unit_price: 95000 }],
      every_count: 1,
      every_unit: "months",
      on_day: 1,
      starts_on: "2027-01-01",
      terms_days: 15,
      ends: "never",
      send_itself: true,
    });
    expect(toasts()).toContain("Subscription saved");
    expect(router.currentRoute.value.fullPath).toBe("/subscriptions/7");
  });

  it("says which was saved once the page has been left", async () => {
    const put = held();
    const router = await open("/subscriptions/7/edit", { [WORK]: worked([95_000]), [`PUT ${ONE}`]: put.answer });
    await save().trigger("click");
    await router.push("/nowhere");
    put.release(json(subscription()));
    await flushPromises();
    expect(notices()).toEqual(["Website care Subscription saved"]);
  });

  it("keeps a day typed apart from its start, a kept end and its note, as they were kept", async () => {
    await open("/subscriptions/7/edit", {
      [`GET ${ONE}`]: subscription({ on_day: 15, ends: "after", ends_after: 12, lines: [], note: "Thank you." }),
    });
    expect(value(NOTE)).toBe("Thank you.");
    expect(named("Day of the month").element.value).toBe("15");
    expect((field("After").element as HTMLInputElement).checked).toBe(true);
    expect(named("Number of invoices").element.value).toBe("12");
    // Kept with no lines, it has an empty one to type on.
    expect(tableRows()).toHaveLength(1);
    wrapper!.unmount();
    await open("/subscriptions/7/edit", {
      [`GET ${ONE}`]: subscription({ ends: "on", ends_on: "2027-12-31", every_unit: "days", on_day: 0 }),
    });
    expect(named("End date").element.value).toBe("2027-12-31");
    expect(wrapper!.find('[aria-label="Day of the month"]').exists()).toBe(false);
  });

  it("keeps the customer and the start of one that has run, and works its runs out from its next", async () => {
    await open("/subscriptions/7/edit", {
      [`GET ${ONE}`]: subscription({
        status: "active",
        customer: { slug: "gone-co", name: "Gone Co" },
        starts_on: "2026-09-01",
        next_run_on: "2027-01-01",
        runs: 4,
        this_year: { count: 4, total: 380000 },
      }),
      "GET /admin/customers/gone-co": { ...harbor, slug: "gone-co", name: "Gone Co", contact: "" },
    });
    // An archived customer is offered no more, but the field still says who it bills.
    expect(
      field("Customer")
        .findAll("option")
        .map((o) => o.text()),
    ).toEqual(["Choose a customer", "Gone Co", "Harbor & Pine Dental", "Kestrel Law"]);
    expect(field("Customer").attributes("disabled")).toBeDefined();
    expect(help("Customer")).toBe("It bills the same customer for good once it has made an invoice.");
    expect(value("Started")).toBe("Sep 1, 2026");
    expect(field("Started").attributes("readonly")).toBeDefined();
    expect(help("Started")).toBe("4 invoices this year");
    // With no contact, the customer is who is emailed.
    expect(card("When changes apply")!.findAll("p")[1]!.text()).toBe("Gone Co is emailed when the amount changes.");
    await field("Every").setValue("2");
    await settle(300);
    // Its runs to come are worked out from its next, counting the four invoices it made against an end.
    expect([lastWork().starts_on, lastWork().made]).toEqual(["2027-01-01", 4]);
  });

  it("offers terms of its own among the others", async () => {
    await open("/subscriptions/7/edit", { [`GET ${ONE}`]: subscription({ terms_days: 21 }) });
    expect(value("Payment terms")).toBe("21");
    expect(
      field("Payment terms")
        .findAll("option")
        .map((o) => o.text()),
    ).toEqual(["Due on receipt", "Net 7", "Net 15", "Net 21", "Net 30", "Net 45", "Net 60"]);
  });

  it("shows one that has ended as it ended, with nothing to save", async () => {
    await open("/subscriptions/7/edit", {
      [`GET ${ONE}`]: subscription({ status: "ended", next_run_on: null, next: [] }),
    });
    expect(wrapper!.get(".alert-secondary").text()).toBe("This subscription has ended, and is kept as it ended.");
    expect(wrapper!.get("fieldset").attributes("disabled")).toBeDefined();
    expect(save()).toBeUndefined();
    expect(card("When changes apply")).toBeUndefined();
  });

  it("says the server's refusal of a change over the form", async () => {
    await open("/subscriptions/7/edit", {
      [`PUT ${ONE}`]: () =>
        json({ error: "This subscription has ended, and is kept as it ended.", code: "conflict" }, 409),
    });
    await save().trigger("click");
    await settle();
    expect(wrapper!.get(".alert-danger").text()).toBe("This subscription has ended, and is kept as it ended.");
  });

  it("is the not-found page for one nobody has, and says when one could not be read", async () => {
    const router = await open("/subscriptions/99/edit", {
      "GET /admin/subscriptions/99": () => json({ error: "There is no subscription 99.", code: "not_found" }, 404),
    });
    expect(wrapper!.text()).toBe("Page not found");
    expect(router.currentRoute.value.fullPath).toBe("/subscriptions/99/edit");
    wrapper!.unmount();
    await open("/subscriptions/7/edit", {
      [`GET ${ONE}`]: () => json({ error: "internal error", code: "internal_error" }, 500),
    });
    expect(wrapper!.get(".alert-danger").text()).toBe("Something went wrong on the server. Try again in a moment.");
    expect(wrapper!.find("form").exists()).toBe(false);
  });

  it("reads another when the address names it, and starts afresh for a new one", async () => {
    const router = await open("/subscriptions/7/edit");
    answer(fetchMock, answers({ "GET /admin/subscriptions/8": subscription({ id: 8, name: "Managed hosting" }) }));
    await router.push("/subscriptions/8/edit");
    await settle();
    expect(value("Name")).toBe("Managed hosting");
    await router.push("/subscriptions/new");
    await settle();
    expect(value("Name")).toBe("");
    expect(wrapper!.get("h1").text()).toBe("New subscription");
  });
});

describe("what is typed while a subscription is being saved", () => {
  const PUT = `PUT ${ONE}`;
  const POST = "POST /admin/subscriptions";
  const at = (router: Router) => router.currentRoute.value.fullPath;

  it("stays in the editor, still to be saved, with the rest as the server keeps it", async () => {
    const saving = held();
    const router = await open("/subscriptions/7/edit", { [PUT]: saving.answer, [WORK]: worked([95_000]) });
    await field("Name").setValue(" Website  care, yearly ");
    await save().trigger("click");
    await field(NOTE).setValue("Thank you.");
    await named("Unit").setValue("years");
    saving.release(json({ ...subscription(), name: "Website care, yearly", note: "" }));
    await settle();
    expect(at(router)).toBe("/subscriptions/7/edit");
    expect([value("Name"), value(NOTE), named("Unit").element.value]).toEqual([
      "Website care, yearly",
      "Thank you.",
      "years",
    ]);
    // What its line comes to is as it was kept, and the next runs wait for the schedule typed since to be worked out.
    expect(amounts()).toEqual(["$950.00"]);
    expect(card("The next three")!.find(".card-body p").exists()).toBe(true);
    expect(wrapper!.get("h1").text()).toContain("Website care, yearly");
    expect(notices()).toEqual(["Subscription saved What you changed since is not saved yet."]);

    answer(fetchMock, answers({ [PUT]: subscription() }));
    await save().trigger("click");
    await settle();
    expect(sent(fetchMock, PUT)).toMatchObject({ note: "Thank you.", every_unit: "years" });
    expect(at(router)).toBe("/subscriptions/7");
  });

  it("keeps a line typed in since as it is typed", async () => {
    const saving = held();
    await open("/subscriptions/7/edit", { [PUT]: saving.answer, [WORK]: worked([95_000]) });
    await save().trigger("click");
    await typeLine(0, "Website care and hosting", "1200");
    saving.release(json(subscription()));
    await settle();
    const description = tableRows()[0]!.get<HTMLTextAreaElement>('[data-part="description"]');
    expect(description.element.value).toBe("Website care and hosting");
    expect(save().attributes("disabled")).toBeUndefined();
  });

  it("goes on with one just made as its own, so that it is not made twice", async () => {
    const making = held();
    const router = await open("/subscriptions/new?customer=harbor-pine-dental", { [POST]: making.answer });
    await field("Name").setValue("Website care");
    await typeLine(0, "Website care, {month} {year}", "950");
    await save().trigger("click");
    await field(NOTE).setValue("Thank you.");
    making.release(json(subscription(), 201));
    await settle();
    expect(at(router)).toBe("/subscriptions/7/edit");
    expect(value(NOTE)).toBe("Thank you.");
    expect(wrapper!.get("h1").text()).toBe("Website careScheduled");

    answer(fetchMock, answers({ [PUT]: subscription() }));
    await save().trigger("click");
    await settle();
    expect(sent(fetchMock, PUT)).toMatchObject({ name: "Website care", note: "Thank you." });
    expect(asked(fetchMock).filter((a) => a === POST)).toHaveLength(1);
    expect(at(router)).toBe("/subscriptions/7");
  });
});

describe("charging a subscription by itself", () => {
  const charge = () => field("Charge by itself").element as HTMLInputElement;
  // The switch by its label, which names the method autopay charges once it is on.
  const chargeTo = (label: string) => field(label).element as HTMLInputElement;
  const POST = "POST /admin/subscriptions";

  it("is on from the start for a customer on autopay, says the method, the day and who, and the runs are charged", async () => {
    await open("/subscriptions/new", {
      [WORK]: worked([], [{ on: "2027-01-01", due_on: "2027-01-16" }]),
      [HARBOR_AUTOPAY]: staffAutopay(),
    });
    await field("Customer").setValue("harbor-pine-dental");
    await settle(300);
    const on = chargeTo("Charge by itself, to Visa ••4242");
    expect([on.checked, on.disabled]).toEqual([true, false]);
    expect(help("Charge by itself, to Visa ••4242")).toBe(
      "Charged on the issue date, the customer's choice. Dana Whitlock turned on autopay in the portal. A declined charge is tried again 3, 7 and 14 days later.",
    );
    expect(runs()[0]![2]).toBe("Charged to Visa ••4242");
    // Turned off, each invoice is emailed to pay again; on, it is charged, and saved so.
    await field("Charge by itself, to Visa ••4242").setValue(false);
    expect(runs()[0]![2]).toBe("Emailed to Dana Whitfield, due Jan 16, 2027");
    await field("Charge by itself, to Visa ••4242").setValue(true);
    expect(runs()[0]![2]).toBe("Charged to Visa ••4242");
    await field("Name").setValue("Website care");
    await typeLine(0, "Website care, {month} {year}", "950");
    await settle(300);
    await save().trigger("click");
    await settle();
    expect((sent(fetchMock, POST) as SubscriptionForm).charge_itself).toBe(true);
  });

  it("says a bank account, a support code and a day fixed, who turned it on, the retries, and that a paused autopay waits", async () => {
    const cases: [string, Parameters<typeof staffAutopay>[0], string, string, string][] = [
      [
        "a bank account, by a support code, on a day fixed",
        {
          method: bankKept,
          charge_on: "due",
          fixed: true,
          agreement: { how: "support_code", agreed_by: "Dana Whitlock", agreed_at: "2026-12-01T15:05:00Z" },
          retries: [1],
        },
        "Charge by itself, to Ledyard Bank ••3307",
        "Charged on the due date, as Settings › Autopay fixes it. Dana Whitlock turned on autopay with a support code. A declined charge is tried again 1 day later.",
        "Charged to Ledyard Bank ••3307",
      ],
      [
        "no agreement to name who, and one try",
        { agreement: null, charge_on: "due", retries: [] },
        "Charge by itself, to Visa ••4242",
        "Charged on the due date, the customer's choice. Dana Whitfield turned on autopay in the portal. A declined charge is not tried again.",
        "Charged to Visa ••4242",
      ],
      [
        "paused",
        { status: "paused", method: null },
        "Charge by itself",
        "Autopay is paused: it waits for Dana to choose another card or bank account in the portal.",
        "Emailed to Dana Whitfield, due Jan 16, 2027",
      ],
      [
        "paused, while a PayPal account can be saved",
        { status: "paused", method: null, kinds: ["card", "bank_account", "paypal"] },
        "Charge by itself",
        "Autopay is paused: it waits for Dana to choose another card, bank account or PayPal account in the portal.",
        "Emailed to Dana Whitfield, due Jan 16, 2027",
      ],
      [
        "paused by Settings",
        { status: "paused", method: null, left_out: "bank_account" },
        "Charge by itself",
        "Autopay is paused: it waits for Dana to choose another method in the portal.",
        "Emailed to Dana Whitfield, due Jan 16, 2027",
      ],
    ];
    for (const [name, more, label, said, run] of cases) {
      await open("/subscriptions/new", {
        [WORK]: worked([], [{ on: "2027-01-01", due_on: "2027-01-16" }]),
        [HARBOR_AUTOPAY]: staffAutopay(more),
      });
      await field("Customer").setValue("harbor-pine-dental");
      await settle(300);
      expect([chargeTo(label).checked, chargeTo(label).disabled], name).toEqual([true, false]);
      expect(help(label), name).toBe(said);
      expect(runs()[0]![2], name).toBe(run);
      wrapper!.unmount();
      wrapper = null;
    }
    // A customer who names no contact turned it on by their own name.
    await open("/subscriptions/new", {
      "GET /admin/customers/harbor-pine-dental": { ...harbor, contact: "" },
      [HARBOR_AUTOPAY]: staffAutopay({ agreement: null }),
    });
    await field("Customer").setValue("harbor-pine-dental");
    await settle(300);
    expect(help("Charge by itself, to Visa ••4242")).toBe(
      "Charged on the issue date, the customer's choice. Harbor & Pine Dental turned on autopay in the portal. A declined charge is tried again 3, 7 and 14 days later.",
    );
  });

  it("keeps what one being changed was kept with, and is off while autopay is", async () => {
    await open("/subscriptions/7/edit", {
      [`GET ${ONE}`]: subscription({ charge_itself: false }),
      [HARBOR_AUTOPAY]: staffAutopay(),
    });
    expect([
      chargeTo("Charge by itself, to Visa ••4242").checked,
      chargeTo("Charge by itself, to Visa ••4242").disabled,
    ]).toEqual([false, false]);
    wrapper!.unmount();
    wrapper = null;
    await open("/subscriptions/7/edit", { [`GET ${ONE}`]: subscription({ charge_itself: true }) });
    expect([charge().checked, charge().disabled]).toEqual([false, true]);
    expect(help("Charge by itself")).toBe(
      "Autopay is off for Harbor & Pine Dental. Dana can turn it on in the portal. It would charge on the issue date, " +
        "the customer's choice.",
    );
    // Another customer, chosen while it is still to run, keeps it as it is.
    await field("Customer").setValue("kestrel-law");
    await settle(300);
    expect(charge().checked).toBe(false);
  });

  it("reads autopay again when the server says it was turned off, and says why", async () => {
    let autopay = staffAutopay();
    await open("/subscriptions/new", {
      [HARBOR_AUTOPAY]: () => json(autopay),
      "POST /admin/subscriptions": () =>
        json(
          {
            error:
              "Autopay is off for Harbor & Pine Dental: each invoice is emailed for them to pay until they turn it on.",
            code: "autopay_off",
            details: { field: "charge_itself" },
          },
          409,
        ),
    });
    await field("Customer").setValue("harbor-pine-dental");
    await field("Name").setValue("Website care");
    await typeLine(0, "Website care, {month} {year}", "950");
    await settle(300);
    autopay = autopayOff();
    await save().trigger("click");
    await settle();
    expect(wrapper!.get(".alert-danger").text()).toBe(
      "Autopay is off for Harbor & Pine Dental: each invoice is emailed for them to pay until they turn it on.",
    );
    expect(asked(fetchMock).filter((a) => a === HARBOR_AUTOPAY)).toHaveLength(2);
    expect([charge().checked, charge().disabled]).toEqual([false, true]);
  });

  it("says when autopay could not be read, and forgets it once no customer is chosen", async () => {
    await open("/subscriptions/new", {
      [HARBOR_AUTOPAY]: () => json({ error: "Something went wrong.", code: "internal" }, 500),
    });
    await field("Customer").setValue("harbor-pine-dental");
    await settle(300);
    expect(labelled("Charge by itself").col.element.parentElement!.querySelector(".alert-danger")!.textContent).toBe(
      "Something went wrong.",
    );
    expect(charge().disabled).toBe(true);
    await field("Customer").setValue("");
    await settle(300);
    expect(wrapper!.find(".alert-danger").exists()).toBe(false);
    expect(help("Charge by itself")).toBe(
      "Choose a customer first. It can be on only when autopay is on for the customer.",
    );
  });

  it("keeps the autopay of the customer chosen last, when another's answer comes after", async () => {
    await open("/subscriptions/new", { [HARBOR_AUTOPAY]: staffAutopay() });
    await field("Customer").setValue("harbor-pine-dental");
    await field("Customer").setValue("kestrel-law");
    await settle(300);
    expect([charge().checked, charge().disabled]).toEqual([false, true]);
    expect(help("Charge by itself")).toMatch(/^Autopay is off for Kestrel Law\. Maya can turn it on/);
  });
});
