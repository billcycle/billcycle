// SPDX-License-Identifier: Apache-2.0
import { DOMWrapper, flushPromises, mount, type VueWrapper } from "@vue/test-utils";
import { afterEach, beforeEach, describe, expect, it, vi } from "vitest";
import { createMemoryHistory, createRouter, type Router } from "vue-router";

import { answer, asked, sent, type Answers } from "@/__tests__/answer";
import { json, sam } from "@/__tests__/staff";
import { harbor } from "@/features/customers/__tests__/customers";
import { bankKept, visaKept } from "@/features/payments/__tests__/payments";
import type { Charges, HistoryEntry } from "@/features/subscriptions/api";
import SubscriptionView from "@/features/subscriptions/SubscriptionView.vue";
import { useAdminSessionStore, type Staff } from "@/stores/adminSession";
import { useTitleStore } from "@/stores/title";
import { useToastsStore } from "@/stores/toasts";

import { issued, MADE, subscription } from "./subscriptions";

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

    expect(wrapper!.get(".alert-info").text()).toBe("Starts January 1, 2027. Its first invoice is emailed to pay.");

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
          { on: "2026-12-15", due_on: "2026-12-30" },
          { on: "2027-03-15", due_on: "2027-03-30" },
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
    await open("/subscriptions/7", { [ONE]: subscription({ status: "paused" }) });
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
    await open("/subscriptions/7", { [ONE]: subscription({ next: [{ on: "2027-01-01", due_on: "2027-01-16" }] }) });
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
            paid_with: { method: "check", reference: "3134", card: "", bank: "", last4: "", credit: false },
          }),
          issued(368, "2026-11-01", { standing: "overdue" }),
          issued(323, "2026-10-01", { amount_paid: 50_000 }),
          issued(284, "2026-09-01", {
            standing: "paid",
            amount_paid: 95_000,
            paid_on: "2026-09-02",
            paid_with: { method: "card", reference: "", card: "visa", bank: "", last4: "4242", credit: false },
          }),
          issued(246, "2026-08-01", {
            standing: "paid",
            amount_paid: 95_000,
            paid_on: "2026-08-05",
            paid_with: { method: "check", reference: "", card: "", bank: "", last4: "", credit: true },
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

    // Its history tells of its two newest runs, green once the invoice is paid, among what staff did, the latest
    // first: the card lists the rest.
    expect(history()).toEqual([
      [["ok"], "Ran: INV-2026-0407, $950.00Dec 1, 6:00 AM"],
      [[], "Ran: INV-2026-0368, $950.00Nov 1, 6:00 AM"],
      [[], "Sam Ortiz started it, $950.00 a monthMay 20, 9:30 AM"],
    ]);

    // A row opens its invoice; a click on its link is the link's own.
    await card7.findAll("tbody tr")[1]!.find("td:nth-child(3)").trigger("click");
    await flushPromises();
    expect(router.currentRoute.value.fullPath).toBe("/invoices/INV-2026-0368");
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
        { on: "2027-02-01", due_on: "2027-02-16" },
        { on: "2027-03-01", due_on: "2027-03-16" },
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

  it("pauses one until a day, says so over the page, and resumes it", async () => {
    const pausedPage = running({
      status: "paused",
      paused_until: "2027-02-15",
      paused_by: "Sam Ortiz",
      skip_to: null,
      next: [
        { on: "2027-03-01", due_on: "2027-03-16" },
        { on: "2027-04-01", due_on: "2027-04-16" },
        { on: "2027-05-01", due_on: "2027-05-16" },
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
    const cases: [string, Parameters<typeof subscription>[0], string][] = [
      [
        "autopay paused",
        { charge_itself: true, charges: { ...visa, status: "paused", method: null }, autopay: "paused" },
        "Yes, once autopay has another method; it is paused",
      ],
      ["turned off for it", { charge_itself: false, autopay: "on" }, "No; turned off for this subscription"],
      ["autopay off", {}, "No; autopay is off"],
    ];
    for (const [name, more, said] of cases) {
      wrapper!.unmount();
      await open("/subscriptions/7", { [ONE]: subscription(more) });
      expect(details().at(-1), name).toEqual(["Charges itself", said]);
      expect(wrapper!.get(".bc-head .bc-sub").text(), name).toBe(
        "Harbor & Pine Dental · $950.00 a month · emailed to pay",
      );
      expect(next().get(".small").text(), name).toBe(
        "In 3 weeks · an invoice issued and emailed to billing@harborpine.example and 1 other to pay",
      );
    }
  });
});
