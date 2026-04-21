// SPDX-License-Identifier: Apache-2.0
import { flushPromises, mount, type VueWrapper } from "@vue/test-utils";
import { afterEach, beforeEach, describe, expect, it, vi } from "vitest";
import { createMemoryHistory, createRouter, type Router } from "vue-router";

import { answer, asked, type Answers } from "@/__tests__/answer";
import { json, sam } from "@/__tests__/staff";
import { harbor } from "@/features/customers/__tests__/customers";
import SubscriptionView from "@/features/subscriptions/SubscriptionView.vue";
import { useAdminSessionStore, type Staff } from "@/stores/adminSession";
import { useTitleStore } from "@/stores/title";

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
  wrapper = mount({ template: "<RouterView />" }, { global: { plugins: [router] } });
  await flushPromises();
  return router;
}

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

  it("offers no Edit to a role that may not send invoices", async () => {
    await open("/subscriptions/7", {}, viewer);
    expect(wrapper!.find(".bc-head .bc-acts a").exists()).toBe(false);
    expect(card("Details").find(".card-header .bc-acts").exists()).toBe(false);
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
