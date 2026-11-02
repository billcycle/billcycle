// SPDX-License-Identifier: Apache-2.0
import { DOMWrapper, flushPromises, mount, type VueWrapper } from "@vue/test-utils";
import { afterEach, beforeEach, describe, expect, it, vi } from "vitest";
import { createMemoryHistory, createRouter, type Router } from "vue-router";

import { answer, asked, sent, type Answers } from "@/__tests__/answer";
import { json, sam } from "@/__tests__/staff";
import { harbor, juniper } from "@/features/customers/__tests__/customers";
import {
  autopayOff,
  bankKept,
  chargedVisa,
  declinedTry,
  palKept,
  retryingAutopay,
  visaKept,
} from "@/features/payments/__tests__/payments";
import type { Charged } from "@/features/payments/api";
import type { Charges, HistoryEntry, Told } from "@/features/subscriptions/api";
import SubscriptionView from "@/features/subscriptions/SubscriptionView.vue";
import { useAdminSessionStore, type Staff } from "@/stores/adminSession";
import { useTitleStore } from "@/stores/title";
import { useToastsStore } from "@/stores/toasts";
import { leaveFor } from "@/utils/leave";

import { issued, MADE, subscription } from "./subscriptions";

// Viewing the portal as the customer leaves the page, which a test cannot follow.
vi.mock("@/utils/leave", () => ({ leaveFor: vi.fn() }));

const fetchMock = vi.fn<typeof fetch>();
// The days are said as this year's, which leaves the year out, on the tests' today.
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

const sender: Staff = { ...sam, role: "billing", permissions: ["customers.read", "documents.write", "invoices.send"] };
const viewer: Staff = { ...sam, role: "viewer", permissions: ["customers.read"] };

const ONE = "GET /admin/subscriptions/7";
const HARBOR = "GET /admin/customers/harbor-pine-dental";

const Blank = { template: "<p>page</p>" };
async function open(at = "/subscriptions/7", more: Answers = {}, me: Staff = sender): Promise<Router> {
  useAdminSessionStore().me = me;
  answer(fetchMock, { [ONE]: subscription(), [HARBOR]: harbor, ...more });
  const router = createRouter({
    history: createMemoryHistory(),
    routes: [
      { path: "/subscriptions/:id(\\d+)", name: "admin-subscription", component: SubscriptionView },
      { path: "/subscriptions/:id(\\d+)/edit", name: "admin-subscription-edit", component: Blank },
      { path: "/customers/:slug/invoices", name: "admin-customer-invoices", component: Blank },
      { path: "/customers/:slug", name: "admin-customer", component: Blank },
      { path: "/invoices/drafts/:id(\\d+)", name: "admin-invoice-draft", component: Blank },
      { path: "/invoices/:number", name: "admin-invoice", component: Blank },
      { path: "/emails/:id(\\d+)", name: "admin-email-message", component: Blank },
      { path: "/settings/autopay", name: "admin-settings-autopay", component: Blank },
      { path: "/:pathMatch(.*)*", name: "admin-not-found", component: { template: "<p>Page not found</p>" } },
    ],
  });
  await router.push(at);
  wrapper = mount({ template: "<RouterView />" }, { global: { plugins: [router] }, attachTo: document.body });
  await flushPromises();
  return router;
}

// once is when a window next says it has opened or closed: Bootstrap takes a moment over each.
async function once(event: "shown.bs.modal" | "hidden.bs.modal", title: string): Promise<void> {
  const el = [...document.body.querySelectorAll(".modal")].find(
    (m) => m.querySelector(".modal-title")?.textContent === title,
  )!;
  await new Promise<void>((resolve) => el.addEventListener(event, () => resolve(), { once: true }));
  await flushPromises();
}
// The window by its title.
const dialog = (title: string) =>
  new DOMWrapper(
    [...document.body.querySelectorAll<HTMLElement>(".modal")].find(
      (m) => m.querySelector(".modal-title")?.textContent === title,
    )!,
  );
// opens clicks a button and waits for the window it opens.
async function opens(button: Pick<DOMWrapper<Element>, "trigger">, title: string): Promise<DOMWrapper<HTMLElement>> {
  const shown = once("shown.bs.modal", title);
  await button.trigger("click");
  await shown;
  return dialog(title);
}
// sends sends the window, and waits for it to close.
async function sends(title: string): Promise<void> {
  const hidden = once("hidden.bs.modal", title);
  await dialog(title).get("form").trigger("submit");
  await flushPromises();
  await hidden;
}
const actions = () => wrapper!.findAll(".bc-head .bc-acts > button, .bc-head .bc-acts > a").map((b) => b.text());
const action = (words: string) => wrapper!.findAll(".bc-head .bc-acts > button").find((b) => b.text() === words)!;
const toasts = () => useToastsStore().items.map((t) => t.message);

// running is the subscription after its December run: active, next on January 1, with the run a skip moves to.
const running = (more: Parameters<typeof subscription>[0] = {}) =>
  subscription({
    status: "active",
    starts_on: "2026-12-01",
    runs: 1,
    skip_to: "2027-02-01",
    invoices: [issued(1, "2026-12-01")],
    this_year: { count: 1, total: 95000 },
    ...more,
  });

// A card by its title.
const card = (title: string) => wrapper!.findAll(".card").find((c) => c.find(".card-header h2").text() === title)!;
const details = () =>
  card("Details")
    .findAll("dt")
    .map((dt) => [dt.text(), (dt.element.nextElementSibling as HTMLElement).textContent!.trim()]);
const history = () =>
  card("History")
    .findAll(".bc-tl li")
    .map((li) => [li.classes(), li.text()]);
const next = () => card("What happens next").get(".card-body");

describe("a subscription", () => {
  it("says what each run bills, as a line that starts at a later run makes them apart", async () => {
    const runs = (amounts: number[]) =>
      amounts.map((amount, i) => ({
        on: `2027-0${i + 1}-01`,
        due_on: `2027-0${i + 1}-16`,
        amount,
        once: 0,
      }));
    await open("/subscriptions/7", { [ONE]: subscription({ next: runs([95000, 134000, 134000]) }) });
    expect(next().get(".bc-money").text()).toBe("$950.00");
    expect(next().get("hr + div").text()).toBe("Then Feb 1, 2027 and Mar 1, 2027, $1,340.00 each.");

    wrapper!.unmount();
    await open("/subscriptions/7", { [ONE]: subscription({ next: runs([95000, 95000, 134000]) }) });
    expect(next().get("hr + div").text()).toBe("Then Feb 1, 2027, $950.00 and Mar 1, 2027, $1,340.00.");
  });

  it("says what a quote's setup adds to the first run, as drawn", async () => {
    const next0 = { on: "2027-01-01", due_on: "2027-01-16", amount: 155000, once: 60000 };
    const later = (on: string) => ({ on, due_on: on.replace("-01", "-16"), amount: 95000, once: 0 });
    await open("/subscriptions/7", {
      [ONE]: subscription({ next: [next0, later("2027-02-01"), later("2027-03-01")] }),
    });
    expect(next().get(".bc-money").text()).toBe("$1,550.00");
    expect(next().get(".bc-money + .small").text()).toBe("with the $600.00 setup");
    expect(next().get("hr + div").text()).toBe("Then Feb 1, 2027 and Mar 1, 2027, $950.00 each.");
    expect(card("The invoices it issued").get(".bc-empty p").text()).toBe(
      "The first invoice is made on January 1, 2027: Website care, $950.00, with the $600.00 setup from the quote.",
    );
  });

  it("says what its first run does, and the two after, with its details and who started it, as drawn", async () => {
    await open();
    expect(asked(fetchMock)).toEqual([ONE, HARBOR]);
    expect(wrapper!.get("h1").text()).toBe("Website careScheduled");
    expect(wrapper!.get("h1 .bc-badge").attributes("data-tone")).toBe("accent");
    expect(wrapper!.get(".bc-head .bc-sub").text()).toBe("Harbor & Pine Dental · $950.00 a month · emailed to pay");
    expect(wrapper!.get(".bc-head .bc-sub a").attributes("href")).toBe("/customers/harbor-pine-dental");
    expect(useTitleStore().own).toBe("Website care");
    expect(useTitleStore().crumb).toBe("Harbor & Pine Dental");
    const edit = wrapper!.get(".bc-head .bc-acts a");
    expect([edit.text(), edit.attributes("href")]).toEqual(["Edit", "/subscriptions/7/edit"]);

    expect(wrapper!.get(".alert-info").text()).toBe(
      "Starts January 1, 2027. Autopay is off, so the first invoice is emailed to pay.",
    );

    expect(next().get(".bc-org").text()).toBe("1");
    expect(
      next()
        .findAll(".bc-label")
        .map((l) => l.text()),
    ).toEqual(["First run", "Amount"]);
    expect(next().get(".fs-5").text()).toBe("January 1, 2027");
    expect(next().get(".small").text()).toBe(
      "In 3 weeks · an invoice issued and emailed to billing@harborpine.example and 1 other to pay",
    );
    expect(next().get(".bc-money").text()).toBe("$950.00");
    expect(next().get("hr + div").text()).toBe("Then Feb 1, 2027 and Mar 1, 2027, $950.00 each.");

    const issued = card("The invoices it issued");
    expect(issued.get(".bc-empty-title").text()).toBe("No invoices yet");
    expect(issued.get(".bc-empty p").text()).toBe(
      "The first invoice is made on January 1, 2027: Website care, $950.00.",
    );

    expect(details()).toEqual([
      ["Customer", "Harbor & Pine Dental"],
      ["Bills", "Website care, $950.00"],
      ["Every", "Month, on the 1st"],
      ["Terms", "Net 15"],
      ["Starts", "Jan 1, 2027"],
      ["Ends", "Never"],
      ["Sends itself", "Yes"],
      ["Charges itself", "No; autopay is off"],
    ]);
    expect(card("Details").get("dd a").attributes("href")).toBe("/customers/harbor-pine-dental");
    expect(card("Details").get(".card-header .bc-acts a").attributes("href")).toBe("/subscriptions/7/edit");

    expect(history()).toEqual([[[], "Sam Ortiz started it, $950.00 a monthToday, 10:04 AM"]]);
    expect(card("History").get(".bc-tl b").text()).toBe("Sam Ortiz");
  });

  it("says which quote's approval made one, and who approved it, over it and in its history", async () => {
    await open("/subscriptions/7", {
      [ONE]: subscription({
        made: { number: "QUO-2026-0090", by: "Dana Whitlock", on: "2026-12-07" },
        history: [
          {
            occurred_at: MADE,
            actor_kind: "staff",
            actor_name: "Sam Ortiz",
            action: "subscriptions.made",
            details: {
              name: "Website care",
              amount: 95000,
              currency: "USD",
              every_count: 1,
              every_unit: "months",
              quote: "QUO-2026-0090",
            },
          },
        ],
      }),
    });
    expect(wrapper!.get(".alert-info").text()).toBe(
      "Starts January 1, 2027. Made when Dana Whitlock approved QUO-2026-0090 on Dec 7. Autopay is off, so the first invoice is emailed to pay.",
    );
    expect(history()).toEqual([[["ok"], "Made by the approval of QUO-2026-0090Today, 10:04 AM"]]);
  });

  it("says when one that runs runs next, as a draft, with the one run left before it ends, and its changes", async () => {
    await open("/subscriptions/7", {
      [ONE]: subscription({
        status: "active",
        send_itself: false,
        every_count: 3,
        on_day: 15,
        starts_on: "2026-09-15",
        next_run_on: "2026-12-15",
        ends: "after",
        ends_after: 4,
        next: [
          { on: "2026-12-15", due_on: "2026-12-30", amount: 95000, once: 0 },
          { on: "2027-03-15", due_on: "2027-03-30", amount: 95000, once: 0 },
        ],
        history: [
          {
            occurred_at: MADE,
            actor_kind: "staff",
            actor_name: "Lee Park",
            action: "subscriptions.changed",
            details: {
              name: "Website care",
              amount: 95_000,
              amount_before: 90_000,
              currency: "USD",
              every_count: 3,
              every_unit: "months",
            },
          },
          {
            occurred_at: MADE,
            actor_kind: "staff",
            actor_name: "Lee Park",
            action: "subscriptions.changed",
            details: { name: "Website care", amount: 90_000, currency: "USD", every_count: 3, every_unit: "months" },
          },
          // What is not built yet is left out until it is.
          {
            occurred_at: MADE,
            actor_kind: "system",
            actor_name: "BillCycle",
            action: "subscriptions.ran",
            details: {},
          },
          {
            occurred_at: MADE,
            actor_kind: "staff",
            actor_name: "Sam Ortiz",
            action: "subscriptions.made",
            // An entry that kept no amount or schedule is said as a month of nothing, rather than lost.
            details: {},
          },
        ],
      }),
    });
    expect(wrapper!.get("h1 .bc-badge").attributes("data-tone")).toBe("ok");
    expect(wrapper!.get(".bc-head .bc-sub").text()).toBe("Harbor & Pine Dental · $950.00 a quarter · made as a draft");
    expect(wrapper!.find(".alert").exists()).toBe(false);
    expect(next().findAll(".bc-label")[0]!.text()).toBe("Next run");
    expect(next().get(".small").text()).toBe("In 7 days · an invoice made as a draft, for you to check and send");
    expect(next().get("hr + div").text()).toBe("Then Mar 15, 2027, $950.00.");
    expect(card("The invoices it issued").get(".bc-empty p").text()).toBe(
      "The first invoice is made on December 15, 2026: Website care, $950.00.",
    );
    expect(details()).toEqual([
      ["Customer", "Harbor & Pine Dental"],
      ["Bills", "Website care, $950.00"],
      ["Every", "Quarter, on the 15th"],
      ["Terms", "Net 15"],
      ["Started", "Sep 15, 2026"],
      ["Ends", "After 4 invoices"],
      ["Sends itself", "No; each is made as a draft"],
      ["Charges itself", "No; autopay is off"],
    ]);
    expect(history().map(([, words]) => words)).toEqual([
      "Lee Park changed it, from $900.00 to $950.00 a quarterToday, 10:04 AM",
      "Lee Park changed itToday, 10:04 AM",
      "Sam Ortiz started it, $0.00 a monthToday, 10:04 AM",
    ]);
  });

  it("says a paused one runs again when it resumes, and an ended one that it makes no more, with no Edit", async () => {
    await open("/subscriptions/7", {
      [ONE]: subscription({ status: "paused", paused_until: "2027-01-15", paused_by: "Sam Ortiz" }),
    });
    expect(wrapper!.get("h1 .bc-badge").attributes("data-tone")).toBe("warn");
    expect(next().findAll(".bc-label")[0]!.text()).toBe("When it resumes");
    expect(wrapper!.find(".bc-head .bc-acts a").exists()).toBe(true);
    wrapper!.unmount();

    await open("/subscriptions/7", {
      [ONE]: subscription({ status: "ended", next_run_on: null, next: [], ends: "on", ends_on: "2026-11-30" }),
    });
    expect(wrapper!.get("h1 .bc-badge").attributes("data-tone")).toBeUndefined();
    expect(next().text()).toBe("No more runsIt makes no more invoices.");
    expect(card("The invoices it issued").get(".bc-empty p").text()).toBe("");
    expect(details()[5]).toEqual(["Ends", "Nov 30, 2026"]);
    expect(wrapper!.find(".bc-head .bc-acts a").exists()).toBe(false);
    expect(card("Details").find(".card-header .bc-acts").exists()).toBe(false);
  });

  it("says one that runs once more has nothing after it", async () => {
    await open("/subscriptions/7", {
      [ONE]: subscription({ next: [{ on: "2027-01-01", due_on: "2027-01-16", amount: 95000, once: 0 }] }),
    });
    expect(next().find("hr").exists()).toBe(false);
  });

  it("names who each invoice goes to by the one address, or the customer while their addresses cannot be read", async () => {
    await open("/subscriptions/7", { [HARBOR]: { ...harbor, send_to: ["dana@harborpine.example"] } });
    expect(next().get(".small").text()).toBe(
      "In 3 weeks · an invoice issued and emailed to dana@harborpine.example to pay",
    );
    wrapper!.unmount();
    await open("/subscriptions/7", { [HARBOR]: { ...harbor, send_to: [] } });
    expect(next().get(".small").text()).toBe(
      "In 3 weeks · an invoice issued and emailed to Harbor & Pine Dental to pay",
    );
    wrapper!.unmount();
    await open("/subscriptions/7", {
      [HARBOR]: () => json({ error: "internal error", code: "internal_error" }, 500),
    });
    expect(wrapper!.find(".alert-danger").exists()).toBe(false);
    expect(next().get(".small").text()).toBe(
      "In 3 weeks · an invoice issued and emailed to Harbor & Pine Dental to pay",
    );
  });

  it("lists the invoices it issued, the newest six, with when and how each was paid, and its newest runs in its history", async () => {
    const router = await open("/subscriptions/7", {
      [ONE]: subscription({
        status: "active",
        starts_on: "2026-06-01",
        next_run_on: "2027-01-01",
        runs: 8,
        invoices: [
          issued(407, "2026-12-01", {
            standing: "paid",
            amount_paid: 95_000,
            paid_on: "2026-12-03",
            paid_with: {
              method: "check",
              reference: "3134",
              card: "",
              bank: "",
              last4: "",
              credit: false,
              autopay: false,
              charged: 0,
              paid_at: new Date(2026, 11, 3, 10, 21).toISOString(),
            },
          }),
          issued(368, "2026-11-01", { standing: "overdue" }),
          issued(323, "2026-10-01", { amount_paid: 50_000 }),
          issued(284, "2026-09-01", {
            standing: "paid",
            amount_paid: 95_000,
            paid_on: "2026-09-02",
            paid_with: {
              method: "card",
              reference: "",
              card: "visa",
              bank: "",
              last4: "4242",
              credit: false,
              autopay: false,
              charged: 0,
              paid_at: new Date(2026, 8, 2, 9, 5).toISOString(),
            },
          }),
          issued(246, "2026-08-01", {
            standing: "paid",
            amount_paid: 95_000,
            paid_on: "2026-08-05",
            paid_with: {
              method: "check",
              reference: "",
              card: "",
              bank: "",
              last4: "",
              credit: true,
              autopay: false,
              charged: 0,
              paid_at: new Date(2026, 7, 5, 8, 0).toISOString(),
            },
          }),
          issued(208, "2026-07-01", { number: null, standing: "draft", sent_at: null }),
          issued(170, "2026-06-01", { standing: "void" }),
        ],
        this_year: { count: 6, total: 570_000 },
        history: [
          {
            occurred_at: new Date(2026, 4, 20, 9, 30).toISOString(),
            actor_kind: "staff",
            actor_name: "Sam Ortiz",
            action: "subscriptions.made",
            details: { name: "Website care", amount: 95_000, currency: "USD", every_count: 1, every_unit: "months" },
          },
        ],
      }),
    });
    const card7 = card("The invoices it issued");
    expect(card7.get(".card-header .bc-sub").text()).toBe("6 invoices this year, $5,700.00");
    const rows = card7.findAll("tbody tr").map((tr) => tr.findAll("td").map((td) => td.text()));
    expect(rows).toEqual([
      ["INV-2026-0407December 2026", "Dec 1", "$950.00", "Dec 3Check 3134", "Paid"],
      ["INV-2026-0368November 2026", "Nov 1", "$950.00", "Not yet", "Overdue"],
      ["INV-2026-0323October 2026", "Oct 1", "$950.00", "Not yet", "Part paid"],
      ["INV-2026-0284September 2026", "Sep 1", "$950.00", "Sep 2Visa ••4242", "Paid"],
      ["INV-2026-0246August 2026", "Aug 1", "$950.00", "Aug 5Account credit", "Paid"],
      ["DraftJuly 2026", "Jul 1", "$950.00", "—", "Draft"],
    ]);
    expect(card7.findAll("tbody .bc-badge").map((b) => b.attributes("data-status"))).toEqual([
      "paid",
      "overdue",
      "due",
      "paid",
      "paid",
      undefined,
    ]);
    expect(card7.findAll("tbody td:first-child a").map((a) => a.attributes("href"))).toEqual([
      "/invoices/INV-2026-0407",
      "/invoices/INV-2026-0368",
      "/invoices/INV-2026-0323",
      "/invoices/INV-2026-0284",
      "/invoices/INV-2026-0246",
      "/invoices/drafts/308",
    ]);
    // It issued no more this year than it lists, so nothing leads on.
    expect(card7.find("[data-test=more]").exists()).toBe(false);

    // Its history tells of its two newest runs, green once the invoice is paid, and the payment that paid each, among
    // what staff did, the latest first: the card lists the rest.
    expect(history()).toEqual([
      [["ok"], "INV-2026-0407 paid with Check 3134Dec 3, 10:21 AM"],
      [["ok"], "Ran: INV-2026-0407, $950.00, emailed to payDec 1, 6:00 AM"],
      [[], "Ran: INV-2026-0368, $950.00, emailed to payNov 1, 6:00 AM"],
      [[], "Sam Ortiz started it, $950.00 a monthMay 20, 9:30 AM"],
    ]);

    // A row opens its invoice; a click on its link is the link's own.
    await card7.findAll("tbody tr")[1]!.find("td:nth-child(3)").trigger("click");
    await flushPromises();
    expect(router.currentRoute.value.fullPath).toBe("/invoices/INV-2026-0368");
  });

  it("says a customer without autopay who paid with PayPal pays each invoice with it, and tells of the payment", async () => {
    await open("/subscriptions/7", {
      [ONE]: subscription({
        invoices: [
          issued(382, "2026-11-15", {
            standing: "paid",
            amount_paid: 95_000,
            paid_on: "2026-11-15",
            paid_with: {
              method: "paypal",
              reference: "",
              card: "",
              bank: "",
              last4: "",
              credit: false,
              autopay: false,
              charged: 0,
              paid_at: new Date(2026, 10, 15, 10, 21).toISOString(),
            },
          }),
        ],
      }),
    });
    expect(details().at(-1)).toEqual(["Charges itself", "No; they pay each invoice with PayPal"]);
    expect(card("The invoices it issued").findAll("tbody td")[3]!.text()).toBe("Nov 15PayPal");
    // After who started it, today: the payment, and the run that made the invoice it paid.
    expect(history().slice(1)).toEqual([
      [["ok"], "INV-2026-0382 paid with PayPalNov 15, 10:21 AM"],
      [["ok"], "Ran: INV-2026-0382, $950.00, emailed to payNov 15, 6:00 AM"],
    ]);
  });

  it("leads to the customer's invoices when it issued more this year than it lists", async () => {
    const seven = ["2026-12-01", "2026-11-01", "2026-10-01", "2026-09-01", "2026-08-01", "2026-07-01", "2026-06-01"];
    await open("/subscriptions/7", {
      [ONE]: subscription({
        status: "active",
        invoices: seven.map((day, i) => issued(400 - i, day)),
        this_year: { count: 7, total: 665_000 },
      }),
    });
    const issuedCard = card("The invoices it issued");
    expect(issuedCard.findAll("tbody tr")).toHaveLength(6);
    expect(issuedCard.get("[data-test=more]").text()).toBe("6 of 7 invoices this year · See them all");
    expect(issuedCard.get("[data-test=more] a").attributes("href")).toBe("/customers/harbor-pine-dental/invoices");
  });

  it("lists a draft it made as words for a role that may not change one", async () => {
    await open(
      "/subscriptions/7",
      {
        [ONE]: subscription({
          status: "active",
          invoices: [issued(208, "2026-12-01", { number: null, standing: "draft", sent_at: null })],
          this_year: { count: 0, total: 0 },
        }),
      },
      viewer,
    );
    // A draft counts for nothing this year until it is sent, so no line says none did; it is nobody's to pay yet.
    expect(card("The invoices it issued").find(".card-header .bc-sub").exists()).toBe(false);
    const row = card("The invoices it issued").get("tbody tr");
    expect(row.find("a").exists()).toBe(false);
    expect(row.get("td").text()).toBe("DraftDecember 2026");
    expect(row.findAll("td")[3]!.text()).toBe("—");
    expect(history()).toContainEqual([[], "Ran: a draft of $950.00, for you to sendDec 1, 6:00 AM"]);
    await row.trigger("click");
    await flushPromises();
    expect(card("The invoices it issued").exists()).toBe(true);
  });

  it("says when its last run ended it, or who ended it", async () => {
    const ended = (kind: "staff" | "system", name: string) => ({
      occurred_at: MADE,
      actor_kind: kind,
      actor_name: name,
      action: "subscriptions.ended",
      details: { name: "Website care", runs: 4 },
    });
    await open("/subscriptions/7", {
      [ONE]: subscription({
        status: "ended",
        next_run_on: null,
        next: [],
        history: [ended("system", "BillCycle"), ended("staff", "Lee Park")],
      }),
    });
    expect(history().map(([, words]) => words)).toEqual([
      "Ended, its last invoice madeToday, 10:04 AM",
      "Lee Park ended itToday, 10:04 AM",
    ]);
  });

  it("says why its run waits, when its customer was archived or pays in another currency now", async () => {
    await open("/subscriptions/7", { [ONE]: subscription({ status: "active", waits: "archived" }) });
    expect(wrapper!.get(".alert-warning").text()).toBe(
      "It is not running. Harbor & Pine Dental is archived, and nobody archived is billed. Bring them back to start it again.",
    );
    wrapper!.unmount();

    await open("/subscriptions/7", {
      [ONE]: subscription({ status: "active", waits: "currency" }),
      [HARBOR]: { ...harbor, currency: "EUR" },
    });
    expect(wrapper!.get(".alert-warning").text()).toBe(
      "It is not running. Harbor & Pine Dental pays in EUR now, and it bills in USD. Check its amounts and save it to bill in EUR.",
    );
    wrapper!.unmount();

    await open("/subscriptions/7", {
      [ONE]: subscription({ status: "active", waits: "currency" }),
      [HARBOR]: () => json({ error: "internal error", code: "internal_error" }, 500),
    });
    expect(wrapper!.get(".alert-warning").text()).toBe(
      "It is not running. Harbor & Pine Dental pays in another currency now, and it bills in USD. Check its amounts and save it again.",
    );
  });

  it("offers no Edit, and nothing to do to it, to a role that may not send invoices", async () => {
    await open("/subscriptions/7", { [ONE]: running() }, viewer);
    expect(actions()).toEqual([]);
    expect(card("Details").find(".card-header .bc-acts").exists()).toBe(false);
    expect(card("What happens next").find(".card-header .bc-acts").exists()).toBe(false);
    wrapper!.unmount();
    await open(
      "/subscriptions/7",
      { [ONE]: running({ status: "paused", paused_until: "2027-02-15", paused_by: "Sam Ortiz", skip_to: null }) },
      viewer,
    );
    expect(wrapper!.get(".alert-warning").classes()).not.toContain("bc-alert-acts");
    expect(wrapper!.find(".alert-warning button").exists()).toBe(false);
  });

  it("reads another when the address names it, keeping no customer read for the one before", async () => {
    const router = await open();
    answer(fetchMock, {
      [ONE]: subscription(),
      "GET /admin/subscriptions/8": subscription({ id: 8, name: "Managed hosting" }),
      [HARBOR]: harbor,
    });
    await router.push("/subscriptions/8");
    await flushPromises();
    expect(wrapper!.get("h1").text()).toBe("Managed hostingScheduled");
    expect(asked(fetchMock).slice(-2)).toEqual(["GET /admin/subscriptions/8", HARBOR]);
  });

  // What comes of a subscription whose address has been left is about a page that is not there any more.
  it.each<[string, () => Response]>([
    ["found", () => json(subscription())],
    ["not found", () => json({ error: "There is no subscription 7.", code: "not_found" }, 404)],
    ["refused", () => json({ error: "internal error", code: "internal_error" }, 500)],
  ])("keeps to the one its address names when the one before it is %s late", async (_what, late) => {
    let before: (r: Response) => void = () => {};
    const router = await open("/subscriptions/7", {
      [ONE]: () => new Promise<Response>((resolve) => (before = resolve)),
      "GET /admin/subscriptions/8": subscription({ id: 8, name: "Managed hosting" }),
    });
    await router.push("/subscriptions/8");
    await flushPromises();
    before(late());
    await flushPromises();
    expect(router.currentRoute.value.fullPath).toBe("/subscriptions/8");
    expect(wrapper!.get("h1").text()).toBe("Managed hostingScheduled");
    expect(wrapper!.find(".alert-danger").exists()).toBe(false);
  });

  it("keeps to the customer of the one its address names when the one before's is read late", async () => {
    let before: (r: Response) => void = () => {};
    const router = await open("/subscriptions/7", {
      [HARBOR]: () => new Promise<Response>((resolve) => (before = resolve)),
      "GET /admin/subscriptions/8": subscription({
        id: 8,
        customer: { slug: "juniper-ridge-veterinary", name: "Juniper Ridge Veterinary" },
      }),
      "GET /admin/customers/juniper-ridge-veterinary": { ...juniper, send_to: ["office@juniper.example"] },
    });
    await router.push("/subscriptions/8");
    await flushPromises();
    before(json(harbor));
    await flushPromises();
    expect(next().get(".small").text()).toBe(
      "In 3 weeks · an invoice issued and emailed to office@juniper.example to pay",
    );
  });

  // A window belongs to the subscription it was opened on: left open as the address changes, as the browser's Back
  // does, it would open again by itself over the next, to end that one.
  it("does not open a window of the one left over the one gone to", async () => {
    const router = await open("/subscriptions/7", {
      [ONE]: running(),
      "GET /admin/subscriptions/8": running({ id: 8, name: "Managed hosting" }),
    });
    await opens(action("End"), "End this subscription?");
    await router.push("/subscriptions/8");
    await flushPromises();
    expect(wrapper!.get("h1").text()).toBe("Managed hostingActive");
    expect((await opens(action("Pause"), "Pause this subscription?")).classes()).toContain("show");
    expect(dialog("End this subscription?").classes()).not.toContain("show");
  });

  it("keeps to the one its address names when the one before it is resumed late, and says it was", async () => {
    let resumed: (r: Response) => void = () => {};
    const router = await open("/subscriptions/7", {
      [ONE]: running({ status: "paused", paused_until: "2027-02-15", paused_by: "Sam Ortiz", skip_to: null }),
      "POST /admin/subscriptions/7/resume": () => new Promise<Response>((resolve) => (resumed = resolve)),
      "GET /admin/subscriptions/8": running({ id: 8, name: "Managed hosting" }),
    });
    await action("Resume").trigger("click");
    await router.push("/subscriptions/8");
    await flushPromises();
    resumed(json(running()));
    await flushPromises();
    expect(wrapper!.get("h1").text()).toBe("Managed hostingActive");
    expect(toasts()).toEqual(["It runs again. The next invoice is on Jan 1, 2027."]);
  });

  it("is the not-found page for one nobody has, and says when one could not be read", async () => {
    const router = await open("/subscriptions/99", {
      "GET /admin/subscriptions/99": () => json({ error: "There is no subscription 99.", code: "not_found" }, 404),
    });
    expect(wrapper!.text()).toBe("Page not found");
    expect(router.currentRoute.value.fullPath).toBe("/subscriptions/99");
    wrapper!.unmount();
    await open("/subscriptions/7", { [ONE]: () => json({ error: "internal error", code: "internal_error" }, 500) });
    expect(wrapper!.get(".alert-danger").text()).toBe("Something went wrong on the server. Try again in a moment.");
    expect(wrapper!.find(".card").exists()).toBe(false);
  });
});

describe("acting on a subscription", () => {
  it("offers what each standing allows, as drawn: Run now and Pause while it runs, Resume paused, Start now scheduled", async () => {
    await open("/subscriptions/7", { [ONE]: running() });
    expect(actions()).toEqual(["Run now", "Pause", "Edit", "End"]);
    expect(card("What happens next").get(".card-header .bc-acts button").text()).toBe("Skip it");
    wrapper!.unmount();
    await open("/subscriptions/7", {
      [ONE]: running({ status: "paused", paused_until: "2027-02-15", paused_by: "Sam Ortiz", skip_to: null }),
    });
    expect(actions()).toEqual(["Resume", "Edit", "End"]);
    expect(action("Resume").classes()).toContain("btn-primary");
    expect(card("What happens next").find(".card-header .bc-acts").exists()).toBe(false);
    wrapper!.unmount();
    await open("/subscriptions/7");
    expect(actions()).toEqual(["Start now", "Edit", "End"]);
    wrapper!.unmount();
    await open("/subscriptions/7", { [ONE]: running({ skip_to: null }) });
    expect(card("What happens next").find(".card-header .bc-acts").exists()).toBe(false);
  });

  it("makes an active one's next invoice now, once asked, and says so", async () => {
    const after = running({
      next_run_on: "2027-02-01",
      runs: 2,
      next: [
        { on: "2027-02-01", due_on: "2027-02-16", amount: 95000, once: 0 },
        { on: "2027-03-01", due_on: "2027-03-16", amount: 95000, once: 0 },
      ],
      invoices: [issued(2, "2027-01-01"), issued(1, "2026-12-01")],
    });
    await open("/subscriptions/7", { [ONE]: running(), "POST /admin/subscriptions/7/run-now": after });
    const asking = await opens(action("Run now"), "Make the Jan 1, 2027 invoice now?");
    expect(asking.get(".modal-body p").text()).toBe(
      "Its invoice, for January, is made today and emailed to billing@harborpine.example and 1 other to pay. The schedule then moves on as though the day had come.",
    );
    await sends("Make the Jan 1, 2027 invoice now?");
    expect(asked(fetchMock)).toContain("POST /admin/subscriptions/7/run-now");
    expect(toasts()).toEqual(["The January invoice is made."]);
    expect(next().get(".fs-5").text()).toBe("February 1, 2027");
  });

  it("starts a scheduled one today, once asked, its invoice a draft when it makes drafts", async () => {
    await open("/subscriptions/7", {
      [ONE]: subscription({ send_itself: false }),
      "POST /admin/subscriptions/7/run-now": running({ send_itself: false }),
    });
    const asking = await opens(action("Start now"), "Start it today?");
    expect(asking.get(".modal-body p").text()).toBe(
      "Its first invoice, for December, is made today as a draft, for you to check and send, and its runs follow its schedule from there.",
    );
    expect(asking.get("button[type=submit]").text()).toBe("Start now");
    await sends("Start it today?");
    expect(toasts()).toEqual(["It has started, and its first invoice is made."]);
    expect(actions()).toEqual(["Run now", "Pause", "Edit", "End"]);
  });

  it("says in its window why a run cannot be made now, and stays open", async () => {
    await open("/subscriptions/7", {
      [ONE]: running(),
      "POST /admin/subscriptions/7/run-now": () =>
        json({ error: "Harbor & Pine Dental is archived, and nobody archived is billed.", code: "conflict" }, 409),
    });
    const asking = await opens(action("Run now"), "Make the Jan 1, 2027 invoice now?");
    await asking.get("form").trigger("submit");
    await flushPromises();
    expect(asking.get(".alert-danger").text()).toBe("Harbor & Pine Dental is archived, and nobody archived is billed.");
    expect(toasts()).toEqual([]);
  });

  it("makes one invoice, however quickly the window is sent", async () => {
    let made: (r: Response) => void = () => {};
    await open("/subscriptions/7", {
      [ONE]: running(),
      "POST /admin/subscriptions/7/run-now": () => new Promise<Response>((resolve) => (made = resolve)),
    });
    const title = "Make the Jan 1, 2027 invoice now?";
    const asking = await opens(action("Run now"), title);
    await asking.get("form").trigger("submit");
    await asking.get("form").trigger("submit");
    await flushPromises();
    expect(asked(fetchMock).filter((a) => a === "POST /admin/subscriptions/7/run-now")).toHaveLength(1);
    expect(asking.get("button[type=submit]").attributes("disabled")).toBeDefined();
    const hidden = once("hidden.bs.modal", title);
    made(json(running({ invoices: [issued(2, "2027-01-01"), issued(1, "2026-12-01")] })));
    await hidden;
    expect(toasts()).toEqual(["The January invoice is made."]);
  });

  it.each([
    ["Run now", "Make the Jan 1, 2027 invoice now?"],
    ["Pause", "Pause this subscription?"],
    ["Skip it", "Skip the Jan 1, 2027 run?"],
    ["End", "End this subscription?"],
  ])("puts the window %s opens away with its Cancel, doing nothing, and opens it again", async (words, title) => {
    await open("/subscriptions/7", { [ONE]: running() });
    const button = () => wrapper!.findAll("button").find((b) => b.text() === words)!;
    const asking = await opens(button(), title);
    const hidden = once("hidden.bs.modal", title);
    await asking.get(".modal-footer [data-bs-dismiss=modal]").trigger("click");
    await hidden;
    expect(asked(fetchMock).filter((a) => a.startsWith("POST"))).toEqual([]);
    expect(toasts()).toEqual([]);
    expect((await opens(button(), title)).classes()).toContain("show");
  });

  it("pauses one until a day, says so over the page, and resumes it", async () => {
    const pausedPage = running({
      status: "paused",
      paused_until: "2027-02-15",
      paused_by: "Sam Ortiz",
      skip_to: null,
      next: [
        { on: "2027-03-01", due_on: "2027-03-16", amount: 95000, once: 0 },
        { on: "2027-04-01", due_on: "2027-04-16", amount: 95000, once: 0 },
        { on: "2027-05-01", due_on: "2027-05-16", amount: 95000, once: 0 },
      ],
    });
    await open("/subscriptions/7", {
      [ONE]: running(),
      "POST /admin/subscriptions/7/pause": pausedPage,
      "POST /admin/subscriptions/7/resume": running({ next_run_on: "2027-03-01" }),
    });
    const asking = await opens(action("Pause"), "Pause this subscription?");
    expect(asking.get("input[type=date]").attributes("min")).toBe("2026-12-09");
    expect(asking.get("button[type=submit]").attributes("disabled")).toBeDefined();
    await asking.get("input[type=date]").setValue("2027-02-15");
    await sends("Pause this subscription?");
    expect(sent(fetchMock, "POST /admin/subscriptions/7/pause")).toEqual({ until: "2027-02-15" });
    expect(toasts()).toEqual(["Paused until February 15, 2027."]);
    expect(wrapper!.get(".alert-warning").text()).toBe(
      "Paused until February 15, 2027 by Sam Ortiz. No invoices are made while it is paused, and it is left out of monthly recurring. It starts again on its own with the Mar 1, 2027 invoice.Resume now",
    );
    expect(next().findAll(".bc-label")[0]!.text()).toBe("When it resumes");
    expect(actions()).toEqual(["Resume", "Edit", "End"]);

    await wrapper!.get(".alert-warning button").trigger("click");
    await flushPromises();
    expect(asked(fetchMock)).toContain("POST /admin/subscriptions/7/resume");
    expect(toasts()).toContain("It runs again. The next invoice is on Mar 1, 2027.");
    expect(wrapper!.find(".alert-warning").exists()).toBe(false);
  });

  it("says under the day why a pause is refused, and a resume that fails in a toast", async () => {
    await open("/subscriptions/7", {
      [ONE]: running({ status: "paused", paused_until: "2027-02-15", paused_by: "Sam Ortiz", skip_to: null }),
      "POST /admin/subscriptions/7/resume": () => json({ error: "internal error", code: "internal_error" }, 500),
    });
    await action("Resume").trigger("click");
    await flushPromises();
    expect(toasts()).toEqual(["Something went wrong on the server. Try again in a moment."]);
    wrapper!.unmount();

    await open("/subscriptions/7", {
      [ONE]: running(),
      "POST /admin/subscriptions/7/pause": () =>
        json(
          {
            error: "It makes no more invoices after that day: end it instead.",
            code: "validation_failed",
            details: { field: "until" },
          },
          422,
        ),
    });
    const asking = await opens(action("Pause"), "Pause this subscription?");
    await asking.get("input[type=date]").setValue("2027-06-01");
    await asking.get("form").trigger("submit");
    await flushPromises();
    expect(asking.get(".invalid-feedback").text()).toBe("It makes no more invoices after that day: end it instead.");
    await asking.get("input[type=date]").setValue("2027-05-01");
    expect(asking.find(".invalid-feedback").exists()).toBe(false);
  });

  it("asks for no pause without a day, and says in the window why one cannot be made", async () => {
    await open("/subscriptions/7", {
      [ONE]: running(),
      "POST /admin/subscriptions/7/pause": () =>
        json({ error: "Only an active subscription can be paused.", code: "conflict" }, 409),
    });
    const asking = await opens(action("Pause"), "Pause this subscription?");
    await asking.get("form").trigger("submit");
    await flushPromises();
    expect(asked(fetchMock)).not.toContain("POST /admin/subscriptions/7/pause");
    await asking.get("input[type=date]").setValue("2027-02-15");
    await asking.get("form").trigger("submit");
    await flushPromises();
    expect(asking.get(".alert-danger").text()).toBe("Only an active subscription can be paused.");
    expect(asking.find(".invalid-feedback").exists()).toBe(false);
  });

  it("resumes it once, however quickly Resume is pressed, and says when it ends rather than runs again", async () => {
    await open("/subscriptions/7", {
      [ONE]: running({ status: "paused", paused_until: "2027-02-15", paused_by: "Sam Ortiz", skip_to: null }),
      "POST /admin/subscriptions/7/resume": running({ status: "ended", next_run_on: null, next: [], skip_to: null }),
    });
    void action("Resume").trigger("click");
    await action("Resume").trigger("click");
    await flushPromises();
    expect(asked(fetchMock).filter((a) => a === "POST /admin/subscriptions/7/resume")).toHaveLength(1);
    expect(toasts()).toEqual(["It had no run left, and has ended."]);
    expect(wrapper!.get("h1 .bc-badge").text()).toBe("Ended");
  });

  it("skips the next run in the drawing's window, telling the contact unless untold, why kept for the history", async () => {
    await open("/subscriptions/7", {
      [ONE]: running(),
      "POST /admin/subscriptions/7/skip": running({ next_run_on: "2027-02-01", skip_to: "2027-03-01" }),
    });
    const asking = await opens(
      card("What happens next").get(".card-header .bc-acts button"),
      "Skip the Jan 1, 2027 run?",
    );
    expect(asking.get(".modal-body p").text()).toBe(
      "No invoice is made on January 1, 2027 and nothing is charged. The next run is February 1, 2027.",
    );
    expect(asking.get(".form-check-label").text()).toBe("Email Dana Whitfield that January is skipped");
    expect((asking.get("input[type=checkbox]").element as HTMLInputElement).checked).toBe(true);
    expect(asking.get("label.form-label").text()).toBe("Why (optional)");
    expect(asking.get("input:not([type])").attributes("placeholder")).toBe("Shown in the history, not to the customer");
    expect(asking.get("button[type=submit]").text()).toBe("Skip Jan 1, 2027");
    await asking.get("input[type=checkbox]").setValue(false);
    await asking.get("input:not([type])").setValue("Closed for renovations.");
    await sends("Skip the Jan 1, 2027 run?");
    expect(sent(fetchMock, "POST /admin/subscriptions/7/skip")).toEqual({
      email: false,
      why: "Closed for renovations.",
    });
    expect(toasts()).toEqual(["The Jan 1, 2027 run is skipped. The next is on Feb 1, 2027."]);
  });

  it("says why a skip is refused, under why until it is changed, or in the window", async () => {
    const refused = (message: string, field: string) =>
      json({ error: message, code: "validation_failed", details: { field } }, 422);
    await open("/subscriptions/7", {
      [ONE]: running(),
      "POST /admin/subscriptions/7/skip": () => refused("Use at most 500 characters.", "why"),
    });
    const asking = await opens(
      card("What happens next").get(".card-header .bc-acts button"),
      "Skip the Jan 1, 2027 run?",
    );
    await asking.get("input:not([type])").setValue("Closed, and closed, and closed.");
    await asking.get("form").trigger("submit");
    await flushPromises();
    expect(asking.get(".invalid-feedback").text()).toBe("Use at most 500 characters.");
    expect(asking.get("input:not([type])").classes()).toContain("is-invalid");
    expect(asking.find(".alert-danger").exists()).toBe(false);
    await asking.get("input:not([type])").setValue("Closed.");
    expect(asking.find(".invalid-feedback").exists()).toBe(false);

    answer(fetchMock, {
      "POST /admin/subscriptions/7/skip": () =>
        json({ error: "The Jan 1 run is its last: end it instead.", code: "conflict" }, 409),
    });
    await asking.get("form").trigger("submit");
    await flushPromises();
    expect(asking.get(".alert-danger").text()).toBe("The Jan 1 run is its last: end it instead.");
    expect(asking.find(".invalid-feedback").exists()).toBe(false);
  });

  it("ends one after its next run, on a day or now, in the drawing's window", async () => {
    await open("/subscriptions/7", {
      [ONE]: running(),
      "POST /admin/subscriptions/7/end": running({ ends: "on", ends_on: "2027-03-15" }),
    });
    let asking = await opens(action("End"), "End this subscription?");
    expect(asking.findAll(".form-check-label").map((l) => l.text())).toEqual([
      "After the next run, January 1, 2027",
      "Now",
      "On a date",
      "Email Dana Whitfield that it has ended",
    ]);
    expect((asking.get("input[value=after_next]").element as HTMLInputElement).checked).toBe(true);
    expect(asking.find("input[type=date]").exists()).toBe(false);
    await asking.get("input[value=on]").setValue(true);
    expect(asking.get("button[type=submit]").attributes("disabled")).toBeDefined();
    expect(asking.get("input[type=date]").attributes("min")).toBe("2026-12-08");
    await asking.get("input[type=date]").setValue("2027-03-15");
    await sends("End this subscription?");
    expect(sent(fetchMock, "POST /admin/subscriptions/7/end")).toEqual({ when: "on", on: "2027-03-15", email: true });
    expect(toasts()).toEqual(["It ends on March 15, 2027."]);
    expect(details()[5]).toEqual(["Ends", "Mar 15, 2027"]);

    answer(fetchMock, {
      [ONE]: running(),
      [HARBOR]: harbor,
      "POST /admin/subscriptions/7/end": running({ status: "ended", next_run_on: null, next: [], skip_to: null }),
    });
    asking = await opens(action("End"), "End this subscription?");
    await asking.get("input[value=now]").setValue(true);
    await asking.get("input[type=checkbox]").setValue(false);
    await sends("End this subscription?");
    expect(sent(fetchMock, "POST /admin/subscriptions/7/end")).toEqual({ when: "now", on: "", email: false });
    expect(toasts()).toContain("It has ended.");
    expect(actions()).toEqual([]);
  });

  it("shows it ended after its window was closed while it was being ended", async () => {
    let release: (r: Response) => void = () => {};
    await open("/subscriptions/7", {
      [ONE]: running(),
      "POST /admin/subscriptions/7/end": () =>
        new Promise<Response>((resolve) => (release = resolve)) as unknown as Response,
    });
    const asking = await opens(action("End"), "End this subscription?");
    await asking.get("form").trigger("submit");
    await flushPromises();
    const hidden = once("hidden.bs.modal", "End this subscription?");
    await asking.get('[data-bs-dismiss="modal"]').trigger("click");
    await hidden;
    expect(toasts()).toEqual([]);
    release(json(running({ ends: "on", ends_on: "2027-01-31" })));
    await flushPromises();
    expect(toasts()).toEqual(["It ends on January 31, 2027."]);
    expect(details()[5]).toEqual(["Ends", "Jan 31, 2027"]);
  });

  it("asks for no end on a day without the day, and says under it why one is refused, until it is changed", async () => {
    await open("/subscriptions/7", {
      [ONE]: running(),
      "POST /admin/subscriptions/7/end": () =>
        json({ error: "It can end today or later.", code: "validation_failed", details: { field: "on" } }, 422),
    });
    const asking = await opens(action("End"), "End this subscription?");
    await asking.get("input[value=on]").setValue(true);
    await asking.get("form").trigger("submit");
    await flushPromises();
    expect(asked(fetchMock)).not.toContain("POST /admin/subscriptions/7/end");
    await asking.get("input[type=date]").setValue("2026-12-07");
    await asking.get("form").trigger("submit");
    await flushPromises();
    expect(asking.get(".invalid-feedback").text()).toBe("It can end today or later.");
    expect(asking.get("input[type=date]").classes()).toContain("is-invalid");
    expect(asking.find(".alert-danger").exists()).toBe(false);
    await asking.get("input[type=date]").setValue("2026-12-09");
    expect(asking.find(".invalid-feedback").exists()).toBe(false);
  });

  it("says in the window why an end is refused, and why when it ends is, until another is chosen", async () => {
    await open("/subscriptions/7", {
      [ONE]: running(),
      "POST /admin/subscriptions/7/end": () =>
        json({ error: "It has no next run to end after.", code: "conflict" }, 409),
    });
    const asking = await opens(action("End"), "End this subscription?");
    await asking.get("form").trigger("submit");
    await flushPromises();
    expect(asking.get(".alert-danger").text()).toBe("It has no next run to end after.");

    const when = "Say when it ends: now, after its next run, or on a day.";
    answer(fetchMock, {
      "POST /admin/subscriptions/7/end": () =>
        json({ error: when, code: "validation_failed", details: { field: "when" } }, 422),
    });
    await asking.get("input[value=now]").setValue(true);
    await asking.get("form").trigger("submit");
    await flushPromises();
    expect(asking.get(".alert-danger").text()).toBe(when);
    await asking.get("input[value=after_next]").setValue(true);
    expect(asking.find(".alert-danger").exists()).toBe(false);
  });

  it("offers an end after the next run only while there is one", async () => {
    await open("/subscriptions/7", {
      [ONE]: running({ status: "paused", paused_until: "2027-02-15", paused_by: "", next: [], skip_to: null }),
    });
    const asking = await opens(action("End"), "End this subscription?");
    expect(asking.find("input[value=after_next]").exists()).toBe(false);
    expect((asking.get("input[value=now]").element as HTMLInputElement).checked).toBe(true);
  });

  it("tells in its history what staff did to it, and a pause that ended on its day", async () => {
    const at = (h: number) => new Date(2026, 11, 8, h, 0).toISOString();
    const entry = (h: number, action: string, details: Record<string, unknown>, system = false): HistoryEntry => ({
      occurred_at: at(h),
      actor_kind: system ? "system" : "staff",
      actor_name: system ? "BillCycle" : "Sam Ortiz",
      action,
      details,
    });
    await open("/subscriptions/7", {
      [ONE]: running({
        invoices: [],
        history: [
          entry(12, "subscriptions.start_moved", {
            number: "QUO-2026-0091",
            from: "2027-01-01",
            starts_on: "2027-03-01",
          }),
          entry(11, "subscriptions.end_set", { ends_on: "2027-03-15" }),
          entry(10, "subscriptions.skipped", { skipped: "2027-01-01", why: "Closed" }),
          entry(9, "subscriptions.resumed", {}, true),
          entry(8, "subscriptions.resumed", {}),
          entry(7, "subscriptions.paused", { until: "2027-02-15" }),
          entry(6, "subscriptions.ran_now", { run_on: "2027-01-01" }),
          entry(5, "subscriptions.started_now", { run_on: "2026-12-08" }),
          entry(4, "subscriptions.paused", { until: "soon" }),
        ],
      }),
    });
    expect(history()).toEqual([
      [[], "Sam Ortiz moved the start of QUO-2026-0091 to Mar 1, 2027Today, 12:00 PM"],
      [["warn"], "Sam Ortiz set it to end on Mar 15, 2027Today, 11:00 AM"],
      [["warn"], "Sam Ortiz skipped the Jan 1, 2027 runToday, 10:00 AM"],
      [[], "Resumed on its ownToday, 9:00 AM"],
      [[], "Sam Ortiz resumed itToday, 8:00 AM"],
      [["warn"], "Sam Ortiz paused it until Feb 15, 2027Today, 7:00 AM"],
      [[], "Sam Ortiz ran the Jan 1, 2027 run nowToday, 6:00 AM"],
      [[], "Sam Ortiz started it nowToday, 5:00 AM"],
      [["warn"], "Sam Ortiz paused it until Today, 4:00 AM"],
    ]);
  });

  it("tells in its history its customer's autopay turned on and off, and their people invited to the portal", async () => {
    const at = (h: number) => new Date(2026, 11, 8, h, 0).toISOString();
    const entry = (h: number, action: string, details: Record<string, unknown>, who = "Sam Ortiz"): HistoryEntry => ({
      occurred_at: at(h),
      actor_kind: who === "Sam Ortiz" ? "staff" : "customer",
      actor_name: who,
      action,
      details,
    });
    await open("/subscriptions/7", {
      [ONE]: running({
        invoices: [],
        history: [
          entry(10, "payments.autopay_off", { method_name: "Visa ••4242" }, "Hannah Lee"),
          entry(
            9,
            "payments.autopay_on",
            { method: "bank_account", bank: "Ledyard Bank", last4: "3307" },
            "Hannah Lee",
          ),
          entry(8, "payments.autopay_on", { method: "card", card: "visa", last4: "4242" }),
          entry(7, "portal.invited", { person: "Jamie Cole", to: "jamie@maplestreetyoga.example" }),
          entry(6, "portal.invited", { contact: "", to: "hello@maplestreetyoga.example" }),
          entry(5, "portal.invited", { contact: "Hannah Lee", to: "hello@maplestreetyoga.example" }),
        ],
      }),
    });
    expect(history()).toEqual([
      [["warn"], "Hannah Lee turned off autopayToday, 10:00 AM"],
      [["ok"], "Hannah Lee turned on autopay with Ledyard Bank ••3307Today, 9:00 AM"],
      [["ok"], "Sam Ortiz turned on autopay with Visa ••4242Today, 8:00 AM"],
      [["accent"], "Sam Ortiz invited Jamie Cole to the portalToday, 7:00 AM"],
      [["accent"], "Sam Ortiz invited hello@maplestreetyoga.example to the portalToday, 6:00 AM"],
      [["accent"], "Sam Ortiz invited Hannah Lee to the portalToday, 5:00 AM"],
    ]);
  });
});

describe("a subscription its customer cancelled", () => {
  // Harbor & Pine Dental's website care, which Dana Whitfield, its contact, cancelled in the portal on December 5,
  // giving a reason: its December run is its last, it runs to December 31, and the December invoice is still owed. Dana
  // was emailed, and two of staff, one of whose emails waits.
  const at = (d: number, h: number, m: number) => new Date(2026, 11, d, h, m).toISOString();
  const told: Told[] = [
    {
      id: 51,
      staff: false,
      to: "dana@harborpine.example",
      subject: "Your subscription is cancelled: it ends Dec 31",
      status: "sent",
      at: at(5, 14, 13),
    },
    {
      id: 52,
      staff: true,
      to: "sam@billcycle.example",
      subject: "Harbor & Pine Dental cancelled their subscription",
      status: "sent",
      at: at(5, 14, 14),
    },
    {
      id: 53,
      staff: true,
      to: "alex@billcycle.example",
      subject: "Harbor & Pine Dental cancelled their subscription",
      status: "queued",
      at: at(5, 14, 13),
    },
  ];
  const entry = (when: string, action: string, details: Record<string, unknown>, who = "Dana Whitfield") => ({
    occurred_at: when,
    actor_kind:
      who === "BillCycle" ? ("system" as const) : who === "Sam Ortiz" ? ("staff" as const) : ("customer" as const),
    actor_name: who,
    action,
    details,
  });
  const cancelled = (more: Parameters<typeof subscription>[0] = {}) =>
    running({
      next_run_on: null,
      next: [],
      skip_to: null,
      cancelled: {
        at: at(5, 14, 12),
        by: "Dana Whitfield",
        reason: "Moving to a yearly plan.",
        ends_on: "2026-12-31",
      },
      owed: { number: "INV-2026-01", payable: 95000, due_on: "2026-12-16" },
      told,
      history: [
        entry(at(5, 14, 12), "subscriptions.cancelled", { ends_on: "2026-12-31", reason: "Moving to a yearly plan." }),
      ],
      ...more,
    });
  const viewAs: Staff = { ...sender, permissions: [...sender.permissions, "customers.view_as", "records.read"] };
  const record = () =>
    card("The cancellation")
      .findAll("dt")
      .map((dt) => [dt.text(), new DOMWrapper(dt.element.nextElementSibling!).text()]);

  it("says who cancelled it, when and why, the day it ends and what it leaves owed, with what staff can do first, as drawn", async () => {
    await open("/subscriptions/7", { [ONE]: cancelled() }, viewAs);
    expect(wrapper!.get("h1 .bc-badge").text()).toBe("Cancelled");
    expect(wrapper!.get("h1 .bc-badge").attributes("data-tone")).toBe("warn");
    expect(wrapper!.get(".bc-head .bc-sub").text()).toBe("Harbor & Pine Dental · $950.00 a month · ends Dec 31");
    // Its head offers only View as customer, as drawn; it changes no more until it is kept going.
    expect(actions()).toEqual(["View as customer"]);
    expect(wrapper!.get(".alert-warning").text()).toBe(
      "Cancelled by Dana Whitfield in the portal on December 5, 2026: “Moving to a yearly plan.” It runs to December 31, 2026, the end of the month already invoiced, then ends. No more invoices are made, and staff were emailed.",
    );
    expect(next().text()).toBe(
      "31It endsDecember 31, 2026In 3 weeks · no next run, and no invoice after itStill to pay$950.00INV-2026-01, due Dec 16December's invoice stays owed, and is paid as usual. Nothing is refunded for the days left in the month.",
    );
    expect(card("What happens next").find(".bc-acts").exists()).toBe(false);
    expect(card("Before it ends").get(".card-body").text()).toBe(
      "Keep it goingUndoes the cancellation when Dana asks you to, by phone or email. You note how the customer asked, and Activity logs who did it. The January invoice is then made on Jan 1, 2027, as before.Keep it goingEnd it nowEnds it today, not on Dec 31. INV-2026-01 stays owed, and nothing is refunded.End it now",
    );
    // The number is kept whole, as drawn, so that a narrow window does not break it at a hyphen.
    expect(card("Before it ends").get(".text-nowrap").text()).toBe("INV-2026-01");
    expect(record()).toEqual([
      ["Cancelled by", "Dana Whitfield The account owner"],
      ["When", "Dec 5, 2:12 PM"],
      ["From", "The portal"],
      ["Their reason", "“Moving to a yearly plan.”"],
      ["Emailed to them", "“Your subscription is cancelled: it ends Dec 31”"],
      ["Emailed to staff", "sam@billcycle.examplealex@billcycle.example"],
    ]);
    // Each email opens as it was sent.
    expect(
      card("The cancellation")
        .findAll("a")
        .map((a) => a.attributes("href")),
    ).toEqual(["/emails/51", "/emails/52", "/emails/53"]);
    expect(details()[5]).toEqual(["Ends", "Dec 31, 2026 Cancelled by the customer"]);
    expect(details()[6]).toEqual(["Sends itself", "No more invoices"]);
    expect(card("Details").find(".bc-acts").exists()).toBe(false);
    // Its history tells of the cancellation, in amber, and of the first email to staff, with its run.
    expect(history()).toEqual([
      [[], "Staff emailed: Harbor & Pine Dental cancelled their subscriptionDec 5, 2:14 PM"],
      [["warn"], "Dana Whitfield cancelled it in the portal: “Moving to a yearly plan.”Dec 5, 2:12 PM"],
      [[], "Ran: INV-2026-01, $950.00, emailed to payDec 1, 6:00 AM"],
    ]);
  });

  it("views the portal as the customer at it, for a role that may", async () => {
    await open(
      "/subscriptions/7",
      {
        [ONE]: cancelled(),
        "POST /admin/customers/harbor-pine-dental/views": () => json({ ends_at: "2026-12-08T18:00:00Z" }, 201),
      },
      viewAs,
    );
    expect(action("View as customer").find(".bi-eye").exists()).toBe(true);
    await action("View as customer").trigger("click");
    await flushPromises();
    expect(asked(fetchMock)).toContain("POST /admin/customers/harbor-pine-dental/views");
    expect(leaveFor).toHaveBeenCalledWith("/subscriptions/7");
  });

  it("keeps it going, once staff say how the customer asked, and says when it runs next", async () => {
    await open("/subscriptions/7", {
      [ONE]: cancelled(),
      "POST /admin/subscriptions/7/keep": running(),
    });
    const keep = card("Before it ends")
      .findAll("button")
      .find((b) => b.text() === "Keep it going")!;
    const asking = await opens(keep, "Keep it going?");
    expect(asking.get(".modal-body").text()).toBe(
      "It runs again as before: the January invoice is made on Jan 1, 2027. Do this only when the customer asks you to.How they askedKept with the entry in Activity.",
    );
    expect(asking.get("button[type=submit]").attributes("disabled")).toBeDefined();
    await asking.get("input").setValue("By phone, Dec 12");
    await sends("Keep it going?");
    expect(sent(fetchMock, "POST /admin/subscriptions/7/keep")).toEqual({ how: "By phone, Dec 12" });
    expect(toasts()).toEqual(["It runs again. The next invoice is on Jan 1, 2027."]);
    expect(wrapper!.find(".alert-warning").exists()).toBe(false);
    expect(actions()).toEqual(["Run now", "Pause", "Edit", "End"]);
  });

  it("says under the field why keeping it going is refused, and stays open", async () => {
    await open("/subscriptions/7", {
      [ONE]: cancelled(),
      "POST /admin/subscriptions/7/keep": () =>
        json(
          { error: "Say how the customer asked to keep it.", code: "validation_failed", details: { field: "how" } },
          422,
        ),
    });
    const keep = card("Before it ends")
      .findAll("button")
      .find((b) => b.text() === "Keep it going")!;
    const asking = await opens(keep, "Keep it going?");
    await asking.get("input").setValue("  x ");
    await asking.get("form").trigger("submit");
    await flushPromises();
    expect(sent(fetchMock, "POST /admin/subscriptions/7/keep")).toEqual({ how: "x" });
    expect(asking.get(".invalid-feedback").text()).toBe("Say how the customer asked to keep it.");
    // A blank answer sends nothing.
    await asking.get("input").setValue("   ");
    await asking.get("form").trigger("submit");
    await flushPromises();
    expect(asked(fetchMock).filter((a) => a === "POST /admin/subscriptions/7/keep")).toHaveLength(1);
  });

  it("says in the window why it cannot be kept going, and puts it away with its Cancel", async () => {
    await open("/subscriptions/7", {
      [ONE]: cancelled(),
      "POST /admin/subscriptions/7/keep": () => json({ error: "It is not cancelled.", code: "conflict" }, 409),
    });
    const keep = card("Before it ends")
      .findAll("button")
      .find((b) => b.text() === "Keep it going")!;
    const asking = await opens(keep, "Keep it going?");
    await asking.get("input").setValue("By phone, Dec 12");
    await asking.get("form").trigger("submit");
    await flushPromises();
    expect(asking.get(".alert-danger").text()).toBe("It is not cancelled.");
    expect(asking.find(".invalid-feedback").exists()).toBe(false);
    const hidden = once("hidden.bs.modal", "Keep it going?");
    await asking.get(".modal-footer [data-bs-dismiss=modal]").trigger("click");
    await hidden;
    expect(toasts()).toEqual([]);
    // Opened again, it asks afresh.
    const again = await opens(keep, "Keep it going?");
    expect((again.get("input").element as HTMLInputElement).value).toBe("");
    expect(again.find(".alert-danger").exists()).toBe(false);
  });

  it("ends it now, sooner than the day it runs to, in a window that asks only that", async () => {
    await open("/subscriptions/7", {
      [ONE]: cancelled(),
      "POST /admin/subscriptions/7/end": cancelled({ status: "ended" }),
    });
    const end = card("Before it ends")
      .findAll("button")
      .find((b) => b.text() === "End it now")!;
    const asking = await opens(end, "End it today?");
    expect(asking.find("input[type=radio]").exists()).toBe(false);
    expect(asking.get(".modal-body").text()).toBe(
      "It ends today, not on December 31, 2026, and makes no more invoices. Invoices already sent stay as they are, and anything owed is still owed.Email Dana Whitfield that it has ended",
    );
    expect(asking.get("button[type=submit]").text()).toBe("End it now");
    await sends("End it today?");
    expect(sent(fetchMock, "POST /admin/subscriptions/7/end")).toEqual({ when: "now", on: "", email: true });
    expect(toasts()).toEqual(["It has ended."]);
    // Ended, it is as any ended one: its cancellation is said in its history alone.
    expect(wrapper!.get("h1 .bc-badge").text()).toBe("Ended");
    expect(wrapper!.find(".alert-warning").exists()).toBe(false);
    expect(wrapper!.findAll(".card h2").map((h) => h.text())).not.toContain("The cancellation");
  });

  it("offers nothing to do to it, nor its emails to open, to a role that may not", async () => {
    await open("/subscriptions/7", { [ONE]: cancelled() }, viewer);
    expect(actions()).toEqual([]);
    expect(wrapper!.findAll(".card h2").map((h) => h.text())).not.toContain("Before it ends");
    expect(card("The cancellation").find("a").exists()).toBe(false);
    expect(record()[4]).toEqual(["Emailed to them", "“Your subscription is cancelled: it ends Dec 31”"]);
  });

  it("says when nothing is owed, how it was paid before, and when nobody was emailed or no reason given", async () => {
    const paid = issued(1, "2026-12-01", {
      standing: "paid",
      amount_paid: 95000,
      paid_on: "2026-12-02",
      paid_with: {
        method: "card",
        reference: "",
        card: "visa",
        bank: "",
        last4: "4242",
        credit: false,
        autopay: false,
        charged: 0,
        paid_at: new Date(2026, 11, 2, 10, 0).toISOString(),
      },
    });
    await open("/subscriptions/7", {
      [ONE]: cancelled({
        owed: null,
        told: [],
        invoices: [paid],
        cancelled: { at: at(5, 14, 12), by: "Sam Whitfield", reason: "", ends_on: "2026-12-31" },
        history: [entry(at(5, 14, 12), "subscriptions.cancelled", { ends_on: "2026-12-31" }, "Sam Whitfield")],
      }),
    });
    expect(wrapper!.get(".alert-warning").text()).toBe(
      "Cancelled by Sam Whitfield in the portal on December 5, 2026. It runs to December 31, 2026, the end of the month already invoiced, then ends. No more invoices are made.",
    );
    expect(next().text()).toBe(
      "31It endsDecember 31, 2026In 3 weeks · no next run, and no invoice after itEvery invoice it issued is paid. Nothing is refunded for the days left in the month.",
    );
    expect(card("Before it ends").get(".card-body").text()).toContain(
      "Ends it today, not on Dec 31. Nothing is refunded.",
    );
    // Somebody other than the contact is not called the account owner.
    expect(record()).toEqual([
      ["Cancelled by", "Sam Whitfield"],
      ["When", "Dec 5, 2:12 PM"],
      ["From", "The portal"],
      ["Their reason", "None given"],
      ["Emailed to them", "Nobody"],
      ["Emailed to staff", "Nobody"],
    ]);
    expect(history()[0]).toEqual([["warn"], "Sam Whitfield cancelled it in the portalDec 5, 2:12 PM"]);

    // Owed, it is paid as before, by the way the newest paid invoice was; and a quarter's runs to the end of a quarter.
    wrapper!.unmount();
    fetchMock.mockReset();
    await open("/subscriptions/7", {
      [ONE]: cancelled({
        every_count: 3,
        invoices: [issued(2, "2026-12-01"), paid],
        owed: { number: "INV-2026-02", payable: 95000, due_on: "2026-12-16" },
      }),
    });
    expect(next().text()).toContain(
      "December's invoice stays owed, and is paid as usual, with Visa ••4242 as before. Nothing is refunded for the days left in the quarter.",
    );
    // A reason that ends without a stop is given one.
    wrapper!.unmount();
    fetchMock.mockReset();
    await open("/subscriptions/7", {
      [ONE]: cancelled({
        cancelled: { at: at(5, 14, 12), by: "Dana Whitfield", reason: "Too dear", ends_on: "2026-12-31" },
        owed: { number: "INV-2026-09", payable: 95000, due_on: "2026-12-16" },
      }),
    });
    expect(wrapper!.get(".alert-warning").text()).toContain("on December 5, 2026: “Too dear”. It runs to");
    // An owed invoice its page does not list is named by its number.
    expect(next().text()).toContain("INV-2026-09 stays owed, and is paid as usual.");
  });

  it("tells in its history of a cancellation kept, a change asked for, and an end as cancelled", async () => {
    await open("/subscriptions/7", {
      [ONE]: running({
        status: "ended",
        next_run_on: null,
        next: [],
        skip_to: null,
        invoices: [],
        cancelled: { at: at(5, 14, 12), by: "Dana Whitfield", reason: "", ends_on: "2026-12-31" },
        history: [
          entry(at(8, 6, 0), "subscriptions.ended", { runs: 1, cancelled: true }, "BillCycle"),
          entry(at(7, 11, 0), "subscriptions.cancelled", { ends_on: "2026-12-31" }),
          entry(at(7, 10, 0), "subscriptions.kept", { next_run_on: "2027-01-01" }),
          entry(at(6, 10, 0), "subscriptions.kept", { next_run_on: "2027-01-01", how: "By phone" }, "Sam Ortiz"),
          entry(at(5, 10, 0), "subscriptions.change_asked", { what: "add", more: "", from: "" }),
          entry(at(4, 10, 0), "subscriptions.change_asked", { what: "nonsense" }),
        ],
      }),
    });
    // Ended, it is not cancelled: its badge and the page say it ended.
    expect(wrapper!.get("h1 .bc-badge").text()).toBe("Ended");
    expect(wrapper!.find(".alert-warning").exists()).toBe(false);
    expect(history()).toEqual([
      [[], "Ended, as cancelledToday, 6:00 AM"],
      [["warn"], "Dana Whitfield cancelled it in the portalYesterday, 11:00 AM"],
      [[], "Dana Whitfield kept it going in the portalYesterday, 10:00 AM"],
      [[], "Sam Ortiz kept it going, as the customer asked: By phoneDec 6, 10:00 AM"],
      [[], "Dana Whitfield asked for a change: Add seats or servicesDec 5, 10:00 AM"],
      [[], "Dana Whitfield asked for a change: Dec 4, 10:00 AM"],
    ]);
  });
});

describe("a subscription autopay charges", () => {
  const visa: Charges = { status: "on", method: visaKept, charge_on: "issued", fixed: false };
  const charging = (more: Parameters<typeof subscription>[0] = {}) =>
    subscription({ charge_itself: true, charges: visa, autopay: "on", ...more });

  it("says so in the head, the notice, what happens next and Details, with the method and the day", async () => {
    await open("/subscriptions/7", { [ONE]: charging() });
    expect(wrapper!.get(".bc-head .bc-sub").text()).toBe(
      "Harbor & Pine Dental · $950.00 a month · autopay, Visa ••4242",
    );
    expect(wrapper!.get(".alert-info").text()).toBe(
      "Starts January 1, 2027. Its first invoice is charged to Visa ••4242 on the issue date, the customer's choice.",
    );
    expect(next().get(".small").text()).toBe(
      "In 3 weeks · an invoice issued and charged to Visa ••4242 on the issue date, the customer's choice",
    );
    expect(details().at(-1)).toEqual(["Charges itself", "Yes, Visa ••4242, on the issue date, the customer's choice"]);
  });

  it("says a draft is charged once sent, on a day fixed, and why one does not charge itself", async () => {
    await open("/subscriptions/7", {
      [ONE]: charging({ send_itself: false, charges: { ...visa, method: bankKept, charge_on: "due", fixed: true } }),
    });
    expect(next().get(".small").text()).toBe(
      "In 3 weeks · an invoice made as a draft, for you to send, then charged to Ledyard Bank ••3307 on the due date, " +
        "as Settings › Autopay fixes it",
    );
    expect(details().at(-1)).toEqual([
      "Charges itself",
      "Yes, Ledyard Bank ••3307, on the due date, as Settings › Autopay fixes it",
    ]);
    // The notice over one yet to start says why its first invoice is emailed only while the customer's autopay is
    // off, as drawn.
    const emailed = "Starts January 1, 2027. Its first invoice is emailed to pay.";
    const cases: [string, Parameters<typeof subscription>[0], string, string][] = [
      [
        "autopay paused",
        { charge_itself: true, charges: { ...visa, status: "paused", method: null }, autopay: "paused" },
        "Yes, once autopay has another method; it is paused",
        emailed,
      ],
      ["turned off for it", { charge_itself: false, autopay: "on" }, "No; turned off for this subscription", emailed],
      [
        "autopay off",
        {},
        "No; autopay is off",
        "Starts January 1, 2027. Autopay is off, so the first invoice is emailed to pay.",
      ],
    ];
    for (const [name, more, said, notice] of cases) {
      wrapper!.unmount();
      await open("/subscriptions/7", { [ONE]: subscription(more) });
      expect(details().at(-1), name).toEqual(["Charges itself", said]);
      expect(wrapper!.get(".alert-info").text(), name).toBe(notice);
      expect(wrapper!.get(".bc-head .bc-sub").text(), name).toBe(
        "Harbor & Pine Dental · $950.00 a month · emailed to pay",
      );
      expect(next().get(".small").text(), name).toBe(
        "In 3 weeks · an invoice issued and emailed to billing@harborpine.example and 1 other to pay",
      );
    }
  });

  it("says in the End window that what it charges stays saved, as drawn, named as everywhere else", async () => {
    const again = "To bill again later, start a new subscription.";
    const cases: [string, Parameters<typeof subscription>[0], string][] = [
      ["a card", { charges: visa }, `Visa ••4242 stays saved for other invoices. ${again}`],
      [
        "a bank account",
        { charges: { ...visa, method: bankKept } },
        `Ledyard Bank ••3307 stays saved for other invoices. ${again}`,
      ],
      [
        "a PayPal account",
        { charges: { ...visa, method: palKept } },
        `PayPal stays saved for other invoices. ${again}`,
      ],
      // Paused, nothing is charged until the customer chooses another method, and so nothing is named.
      ["autopay paused", { charges: { ...visa, status: "paused", method: null }, autopay: "paused" }, again],
      ["emailed to pay", { charge_itself: false, charges: null }, again],
    ];
    for (const [name, more, note] of cases) {
      await open("/subscriptions/7", {
        [ONE]: running({ charge_itself: true, charges: visa, autopay: "on", ...more }),
      });
      const asking = await opens(action("End"), "End this subscription?");
      expect(asking.get("p.small").text(), name).toBe(note);
      wrapper!.unmount();
      wrapper = null;
    }
    // One its customer cancelled is ended today in a window that asks only that, and says neither.
    await open("/subscriptions/7", {
      [ONE]: running({
        charge_itself: true,
        charges: visa,
        autopay: "on",
        next_run_on: null,
        next: [],
        skip_to: null,
        cancelled: {
          at: new Date(2026, 11, 5, 14, 12).toISOString(),
          by: "Dana Whitfield",
          reason: "",
          ends_on: "2026-12-31",
        },
      }),
    });
    const end = card("Before it ends")
      .findAll("button")
      .find((b) => b.text() === "End it now")!;
    expect((await opens(end, "End it today?")).find("p.small").exists()).toBe(false);
  });
});

describe("a subscription autopay paused after its last try", () => {
  const at = (d: number, h: number) => new Date(2026, 11, d, h, 0).toISOString();
  const entry = (h: number, action: string, details: Record<string, unknown>, system = false): HistoryEntry => ({
    occurred_at: at(8, h),
    actor_kind: system ? "system" : "staff",
    actor_name: system ? "BillCycle" : "Sam Ortiz",
    action,
    details,
  });
  // Paused by autopay, with no day it runs again from, and no run to come until it resumes.
  const pausedForGood = (more: Parameters<typeof subscription>[0] = {}) =>
    running({ status: "paused", paused_until: null, paused_by: "BillCycle", next: [], skip_to: null, ...more });

  it("says over it that it has no day it ends and what starts it again, with Resume now, and no run till then", async () => {
    await open("/subscriptions/7", { [ONE]: pausedForGood() });
    const notice = wrapper!.get('[data-test="paused-notice"]');
    expect(notice.classes()).toEqual(expect.arrayContaining(["alert-warning", "bc-alert-acts"]));
    expect(notice.get(".flex-grow-1").text()).toBe(
      "Paused after autopay's last try was declined. BillCycle paused it, so no invoices are made, and it is left out of monthly recurring. It starts again on its own once Harbor & Pine Dental chooses another card or bank account for autopay.",
    );
    expect(notice.get(".bc-alert-act button").text()).toBe("Resume now");
    expect(next().text()).toBe(
      "No run until it resumesIt resumes once Harbor & Pine Dental chooses another card or bank account for autopay, or when you resume it.",
    );
    expect(actions()).toEqual(["Resume", "Edit", "End"]);
  });

  it("names a PayPal account among the ways the customer can choose, while they can save one", async () => {
    const AUTOPAY = "GET /admin/payments/autopay/harbor-pine-dental";
    await open("/subscriptions/7", {
      [ONE]: pausedForGood(),
      [AUTOPAY]: autopayOff({ status: "paused", kinds: ["card", "bank_account", "paypal"] }),
    });
    expect(wrapper!.get('[data-test="paused-notice"] .flex-grow-1').text()).toBe(
      "Paused after autopay's last try was declined. BillCycle paused it, so no invoices are made, and it is left out of monthly recurring. It starts again on its own once Harbor & Pine Dental chooses another card, bank account or PayPal account for autopay.",
    );
    expect(next().text()).toBe(
      "No run until it resumesIt resumes once Harbor & Pine Dental chooses another card, bank account or PayPal account for autopay, or when you resume it.",
    );
    expect(asked(fetchMock)).toContain(AUTOPAY);

    // Without PayPal to save, the card and the bank account alone, as when autopay cannot be read.
    wrapper!.unmount();
    await open("/subscriptions/7", {
      [ONE]: pausedForGood(),
      [AUTOPAY]: autopayOff({ status: "paused", kinds: ["card", "bank_account"] }),
    });
    expect(next().text()).toBe(
      "No run until it resumesIt resumes once Harbor & Pine Dental chooses another card or bank account for autopay, or when you resume it.",
    );

    // One paused by staff until a day asks nothing of autopay.
    wrapper!.unmount();
    fetchMock.mockClear();
    await open("/subscriptions/7", {
      [ONE]: running({ status: "paused", paused_until: "2026-12-15", paused_by: "Sam Ortiz" }),
    });
    expect(asked(fetchMock)).not.toContain(AUTOPAY);
  });

  it("keeps to the ways of the customer it shows when the one before's are read late", async () => {
    let before: (r: Response) => void = () => {};
    const other = { slug: "juniper-ridge-veterinary", name: "Juniper Ridge Veterinary" };
    const router = await open("/subscriptions/7", {
      [ONE]: pausedForGood(),
      "GET /admin/payments/autopay/harbor-pine-dental": () => new Promise<Response>((resolve) => (before = resolve)),
      "GET /admin/subscriptions/8": pausedForGood({ id: 8, customer: other }),
      "GET /admin/customers/juniper-ridge-veterinary": juniper,
      "GET /admin/payments/autopay/juniper-ridge-veterinary": autopayOff({ status: "paused", kinds: ["card"] }),
    });
    await router.push("/subscriptions/8");
    await flushPromises();
    before(json(autopayOff({ status: "paused", kinds: ["card", "bank_account", "paypal"] })));
    await flushPromises();
    expect(next().text()).toBe(
      "No run until it resumesIt resumes once Juniper Ridge Veterinary chooses another card or bank account for autopay, or when you resume it.",
    );
  });

  it("tells in its history the pause autopay made, autopay's tries at its invoices, and a run autopay paid", async () => {
    const autopaid = {
      method: "card",
      reference: "",
      card: "visa",
      bank: "",
      last4: "4242",
      credit: false,
      autopay: true,
      charged: 97_850,
      paid_at: new Date(2026, 11, 1, 6, 1).toISOString(),
    };
    await open("/subscriptions/7", {
      [ONE]: pausedForGood({
        invoices: [
          issued(412, "2026-12-01", { autopay: "kept_due" }),
          issued(368, "2026-11-01", {
            standing: "paid",
            amount_paid: 95_000,
            paid_on: "2026-11-01",
            autopay: "charged",
            paid_with: autopaid,
          }),
        ],
        history: [
          entry(11, "subscriptions.paused", { name: "Website care", autopay: "INV-2026-0412" }, true),
          // Giving up as it paused the subscription is the pause's news, and said once.
          entry(11, "payments.autopay_gave_up", { number: "INV-2026-0412", subscription: "Website care" }, true),
          entry(10, "payments.autopay_gave_up", { number: "INV-2026-0399" }, true),
          entry(9, "payments.autopay_declined", { number: "INV-2026-0412", attempt: 4, reason: "", charged: true }),
          entry(8, "payments.autopay_declined", {
            number: "INV-2026-0412",
            attempt: 3,
            reason: "Your card has insufficient funds.",
            charged: true,
          }),
          entry(7, "payments.autopay_declined", { number: "INV-2026-0412", attempt: 2, reason: "" }, true),
          entry(
            6,
            "payments.autopay_declined",
            { number: "INV-2026-0412", attempt: 1, reason: "Your card has insufficient funds." },
            true,
          ),
        ],
      }),
    });
    expect(history()).toEqual([
      [["warn"], "BillCycle paused it after autopay's last try at INV-2026-0412 was declinedToday, 11:00 AM"],
      [["danger"], "Autopay stopped after its last try at INV-2026-0399 was declinedToday, 10:00 AM"],
      [["danger"], "Try 4 declined. Tried now by Sam Ortiz.Today, 9:00 AM"],
      [["danger"], "Try 3 declined. Your card has insufficient funds. Tried now by Sam Ortiz.Today, 8:00 AM"],
      [["danger"], "Try 2 declinedToday, 7:00 AM"],
      [["danger"], "Try 1 declined. Your card has insufficient funds.Today, 6:00 AM"],
      [[], "Ran: INV-2026-0412, $950.00Dec 1, 6:00 AM"],
      [["ok"], "Ran: INV-2026-0368, charged $978.50Nov 1, 6:00 AM"],
    ]);
    // Who paused it, and who tried now, are in bold, as who did anything is.
    expect(
      card("History")
        .findAll(".bc-tl li b")
        .map((b) => b.text()),
    ).toEqual(["BillCycle", "Sam Ortiz", "Sam Ortiz"]);
  });
});

describe("a subscription autopay is failing for", () => {
  const TRIES = "GET /admin/payments/tries/INV-2026-0412";
  const TRY = "POST /admin/payments/tries/INV-2026-0412";
  const ASK = "POST /admin/payments/tries/INV-2026-0412/card-requests";
  const FAILING = "GET /admin/subscriptions/failing";
  // A member of Billing who charges saved cards and asks for new ones.
  const biller: Staff = { ...sender, permissions: [...sender.permissions, "payments.charge", "autopay.turn_on"] };
  const visa: Charges = { status: "on", method: visaKept, charge_on: "issued", fixed: false };
  const autopaid = {
    method: "card",
    reference: "",
    card: "visa",
    bank: "",
    last4: "4242",
    credit: false,
    autopay: true,
    charged: 97_850,
    paid_at: new Date(2026, 10, 1, 6, 1).toISOString(),
  };
  // The December invoice, which the bank declined on its day and again on the 4th, tried next on the 9th and last on
  // the 15th; November's autopay paid.
  const failing = (more: Parameters<typeof subscription>[0] = {}) =>
    running({
      charge_itself: true,
      charges: visa,
      autopay: "on",
      invoices: [
        issued(412, "2026-12-01", { autopay: "retrying", next_try: "2026-12-09" }),
        issued(368, "2026-11-01", {
          standing: "paid",
          amount_paid: 95_000,
          paid_on: "2026-11-01",
          autopay: "charged",
          paid_with: autopaid,
        }),
      ],
      retrying: { invoice: "INV-2026-0412", issued_on: "2026-12-01", tries: 2, next: "2026-12-09", then: "2026-12-15" },
      ...more,
    });
  const tries = retryingAutopay({
    invoice: "INV-2026-0412",
    on: "2026-12-01",
    tries: [declinedTry(1, 1), declinedTry(2, 4)],
  });
  const notice = () => wrapper!.get('[data-test="failing-notice"]');
  const triesCard = () => card("Tries for INV-2026-0412");

  it("says the contact was asked to update the PayPal account autopay could not charge, by its address", async () => {
    const pal = { method: "paypal" as const, card: "", last4: "", payer_email: "office@harborpine.example" };
    await open(
      "/subscriptions/7",
      { [ONE]: failing(), [TRIES]: { ...tries, tries: [declinedTry(1, 1, pal), declinedTry(2, 4, pal)] } },
      biller,
    );
    expect(notice().get(".flex-grow-1").text()).toBe(
      "The Dec 1 invoice was declined twice: Your card has insufficient funds. The next try is December 9, 2026, and Dana Whitlock has been asked to update PayPal (office@harborpine.example).",
    );
    expect(
      triesCard()
        .findAll("button")
        .map((b) => b.text()),
    ).toEqual(["Try now", "Ask to update PayPal"]);
  });

  it("is badged Retrying, says why over the page with Try now, and shows the tries before its invoices, as drawn", async () => {
    await open("/subscriptions/7", { [ONE]: failing(), [TRIES]: tries }, biller);
    expect(asked(fetchMock)).toContain(TRIES);
    expect(wrapper!.get("h1 .bc-badge").text()).toBe("Retrying");
    expect(wrapper!.get("h1 .bc-badge").attributes("data-tone")).toBe("warn");
    expect(notice().classes()).toEqual(expect.arrayContaining(["alert-danger", "bc-alert-acts"]));
    expect(notice().get(".flex-grow-1").text()).toBe(
      "The Dec 1 invoice was declined twice: Your card has insufficient funds. The next try is December 9, 2026, and Dana Whitlock has been asked to update the card.",
    );
    expect(notice().get(".bc-alert-act button").text()).toBe("Try now");
    // What happens next offers no Skip it while autopay retries, as drawn.
    expect(card("What happens next").find(".card-header .bc-acts").exists()).toBe(false);
    // What happens next, then the tries, then the invoices, as drawn.
    expect(wrapper!.findAll(".col-xl-8 > .card").map((c) => c.get(".card-header h2").text())).toEqual([
      "What happens next",
      "Tries for INV-2026-0412",
      "The invoices it issued",
    ]);
    expect(triesCard().get(".bc-sub").text()).toBe("Visa ••4242 · expires 08/28");
    expect(
      triesCard()
        .findAll(".bc-tl li")
        .map((li) => li.text()),
    ).toEqual([
      "Try 3 of 4, on its ownDec 9",
      "Try 2 of 4: declined. Your card has insufficient funds.Dec 4, 7:01 AM",
      "Try 1 of 4: declined. Your card has insufficient funds.Dec 1, 7:01 AM",
    ]);
    expect(triesCard().get("p.small").text()).toBe(
      "Then on Dec 15, the last try. After that the invoice stays due and autopay is paused until the card is updated.",
    );
    expect(
      triesCard()
        .findAll("button")
        .map((b) => b.text()),
    ).toEqual(["Try now", "Ask for a new card"]);
    // The invoice autopay is retrying says so in red, with the next try, and is badged Retrying; one autopay paid says
    // so under the day.
    const invoices = card("The invoices it issued");
    expect(invoices.findAll("tbody tr").map((tr) => tr.findAll("td").map((td) => td.text()))).toEqual([
      ["INV-2026-0412December 2026", "Dec 1", "$950.00", "Retrying, next Dec 9", "Retrying"],
      ["INV-2026-0368November 2026", "Nov 1", "$950.00", "Nov 1Autopay", "Paid"],
    ]);
    expect(invoices.get("tbody td:nth-child(4) .text-danger").text()).toBe("Retrying, next Dec 9");
    expect(invoices.get("tbody .bc-badge").attributes("data-tone")).toBe("warn");
  });

  it("tries again now, says what it made, and reads the page again, no longer failing", async () => {
    await open("/subscriptions/7", { [ONE]: failing(), [TRIES]: tries }, biller);
    const made: Charged = {
      reference: "try-0412",
      status: "succeeded",
      payment: chargedVisa({ number: "PAY-2026-0412" }),
    };
    const paid = failing({
      retrying: null,
      invoices: [
        issued(412, "2026-12-01", {
          standing: "paid",
          amount_paid: 95_000,
          paid_on: "2026-12-08",
          autopay: "charged",
          paid_with: autopaid,
        }),
      ],
    });
    answer(fetchMock, { [ONE]: paid, [HARBOR]: harbor, [TRY]: () => json(made, 201), [FAILING]: { count: 0 } });
    await notice().get("button").trigger("click");
    await flushPromises();
    expect(toasts()).toEqual(["PAY-2026-0412 charged: $2,407.42 to Visa ••4242."]);
    expect(asked(fetchMock).slice(-3)).toEqual(expect.arrayContaining([TRY, FAILING, ONE]));
    expect(wrapper!.find('[data-test="failing-notice"]').exists()).toBe(false);
    expect(wrapper!.findAll(".card-header h2").map((h) => h.text())).not.toContain("Tries for INV-2026-0412");
    expect(wrapper!.get("h1 .bc-badge").text()).toBe("Active");
  });

  it("tries again from the tries' own card, and says there why the bank declined it again", async () => {
    await open("/subscriptions/7", { [ONE]: failing(), [TRIES]: tries }, biller);
    answer(fetchMock, {
      [ONE]: failing(),
      [TRIES]: tries,
      [FAILING]: { count: 1 },
      [TRY]: () => json({ error: "Your card was declined.", code: "conflict" }, 409),
    });
    await triesCard().findAll("button")[0]!.trigger("click");
    await flushPromises();
    expect(asked(fetchMock)).toContain(TRY);
    expect(triesCard().get("[role=alert]").text()).toBe("Your card was declined.");
    expect(toasts()).toEqual([]);
  });

  it("keeps to the one its address names when what a try made of the one before is read late", async () => {
    let tried: (r: Response) => void = () => {};
    const router = await open("/subscriptions/7", { [ONE]: failing(), [TRIES]: tries }, biller);
    answer(fetchMock, {
      [ONE]: () => new Promise<Response>((resolve) => (tried = resolve)),
      [TRIES]: tries,
      [TRY]: () => json({ error: "Your card was declined.", code: "conflict" }, 409),
      [FAILING]: { count: 1 },
      [HARBOR]: harbor,
      "GET /admin/subscriptions/8": running({ id: 8, name: "Managed hosting" }),
    });
    await notice().get("button").trigger("click");
    await flushPromises();
    await router.push("/subscriptions/8");
    await flushPromises();
    tried(json(failing()));
    await flushPromises();
    expect(wrapper!.get("h1").text()).toBe("Managed hostingActive");
    expect(wrapper!.find('[data-test="failing-notice"]').exists()).toBe(false);
  });

  it("shows no tries of the one before when they are read late", async () => {
    let before: (r: Response) => void = () => {};
    const router = await open(
      "/subscriptions/7",
      {
        [ONE]: failing(),
        [TRIES]: () => new Promise<Response>((resolve) => (before = resolve)),
        "GET /admin/subscriptions/8": failing({
          id: 8,
          retrying: { invoice: "INV-2026-0413", issued_on: "2026-12-02", tries: 1, next: "2026-12-09", then: "" },
        }),
        "GET /admin/payments/tries/INV-2026-0413": retryingAutopay({ invoice: "INV-2026-0413" }),
      },
      biller,
    );
    await router.push("/subscriptions/8");
    await flushPromises();
    before(json(tries));
    await flushPromises();
    expect(wrapper!.findAll(".card-header h2").map((h) => h.text())).toContain("Tries for INV-2026-0413");
    expect(wrapper!.findAll(".card-header h2").map((h) => h.text())).not.toContain("Tries for INV-2026-0412");
  });

  it("names the customer where their contact has no name, asked and to be asked", async () => {
    await open(
      "/subscriptions/7",
      {
        [ONE]: failing({
          invoices: [issued(412, "2026-12-01", { autopay: "retrying", next_try: "" })],
        }),
        [TRIES]: { ...tries, contact: "" },
        [ASK]: () => new Response(null, { status: 204 }),
      },
      biller,
    );
    expect(notice().get(".flex-grow-1").text()).toContain(
      "and Harbor & Pine Dental has been asked to update the card.",
    );
    // With no day for its next try, the invoice says only that autopay is retrying it.
    expect(card("The invoices it issued").get("tbody td:nth-child(4)").text()).toBe("Retrying");
    await triesCard().findAll("button")[1]!.trigger("click");
    await flushPromises();
    expect(toasts()).toEqual(["Harbor & Pine Dental was emailed for a new card."]);
  });

  it("asks the customer for a new card from the tries, and says whom it emailed", async () => {
    await open(
      "/subscriptions/7",
      { [ONE]: failing(), [TRIES]: tries, [ASK]: () => new Response(null, { status: 204 }) },
      biller,
    );
    await triesCard().findAll("button")[1]!.trigger("click");
    await flushPromises();
    expect(asked(fetchMock)).toContain(ASK);
    expect(toasts()).toEqual(["Dana Whitlock was emailed for a new card."]);
    expect(asked(fetchMock).slice(-2)).toEqual([ONE, TRIES]);
  });

  it("says the next try without the bank's words while the tries cannot be read, and offers Try now to a role that may charge", async () => {
    await open("/subscriptions/7", {
      [ONE]: failing(),
      [TRIES]: () => json({ error: "Something went wrong.", code: "internal" }, 500),
    });
    expect(notice().get(".flex-grow-1").text()).toBe(
      "The Dec 1 invoice was declined twice: The next try is December 9, 2026.",
    );
    expect(notice().find("button").exists()).toBe(false);
    expect(notice().classes()).not.toContain("bc-alert-acts");
    expect(wrapper!.findAll(".card-header h2").map((h) => h.text())).not.toContain("Tries for INV-2026-0412");

    // With no try left by the days set now, it says so.
    wrapper!.unmount();
    await open("/subscriptions/7", {
      [ONE]: failing({
        retrying: { invoice: "INV-2026-0412", issued_on: "2026-12-01", tries: 4, next: "", then: "" },
      }),
      [TRIES]: retryingAutopay({ invoice: "INV-2026-0412", next: "", asked: false }),
    });
    expect(notice().get(".flex-grow-1").text()).toBe(
      "The Dec 1 invoice was declined 4 times: Your card has insufficient funds. There is no try left to make.",
    );
  });
});
