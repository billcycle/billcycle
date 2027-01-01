// SPDX-License-Identifier: Apache-2.0
import { flushPromises, mount, type VueWrapper } from "@vue/test-utils";
import { afterEach, beforeEach, describe, expect, it, vi } from "vitest";
import { createMemoryHistory, createRouter } from "vue-router";

import {
  clearingPayment,
  copperlineFee,
  disputedPayment,
  failingCharge,
  figures,
  firstDay,
  lostDispute,
  normalDay,
  notSent,
  wildflower,
} from "@/__tests__/home";
import { json, sam } from "@/__tests__/staff";
import { bySystem, entry } from "@/features/activity/__tests__/entries";
import type { Email, EmailPage } from "@/features/emails/api";
import type { Attention, Home, Setup } from "@/features/home/api";
import HomeView from "@/features/home/HomeView.vue";
import { disputed, event } from "@/features/payment-events/__tests__/events";
import type { EventPage, PaymentEvent } from "@/features/payment-events/api";
import { useAdminSessionStore, type Permission, type Staff } from "@/stores/adminSession";
import { useFailedEmailsStore } from "@/stores/failedEmails";
import { useFailedEventsStore } from "@/stores/failedEvents";

const fetchMock = vi.fn<typeof fetch>();
let wrapper: VueWrapper | null = null;
beforeEach(() => {
  vi.stubGlobal("fetch", fetchMock);
  // The chart measures itself as it is drawn; here it is never laid out, and draws nothing.
  vi.stubGlobal(
    "ResizeObserver",
    class {
      observe(): void {}
      disconnect(): void {}
    },
  );
});
afterEach(() => {
  wrapper?.unmount();
  wrapper = null;
  fetchMock.mockReset();
  vi.unstubAllGlobals();
});

// home is the first start, nothing set but the first Admin, with what is given set over it.
function home(setup: Partial<Setup> = {}, business: Partial<Home> = {}): Home {
  return {
    business_name: "",
    currency: "USD",
    time_zone: "UTC",
    ...business,
    setup: {
      business: false,
      payments: false,
      cards: false,
      provider: "stripe",
      live: false,
      keys: false,
      paypal: false,
      paypal_live: false,
      mail: false,
      from: "",
      tested: false,
      team: 1,
      customers: 0,
      ...setup,
    },
    ...firstDay(),
  };
}
// Harbor & Pine Dental's business, as Settings › General names it.
const harborPine = { business_name: "Harbor & Pine Dental", time_zone: "America/New_York" };

// An Admin may take every step; Billing may name the business, and nothing else on the list.
const admin: Staff = {
  ...sam,
  permissions: [...sam.permissions, "settings.billing", "settings.providers", "settings.server"],
};
const billing: Staff = {
  ...sam,
  name: "Lee Chen",
  role: "billing",
  permissions: ["settings.read", "settings.billing", "settings.payments"],
};
const Blank = { template: "<p>page</p>" };

// open opens the home page as me, the server giving it answer, and giving the cards that ask for themselves what others
// gives for the address they ask (the failed emails, the latest activity).
async function open(answer: Home | Response, me: Staff = admin, others: Record<string, () => Response> = {}) {
  useAdminSessionStore().me = me;
  fetchMock.mockImplementation(async (input) => {
    const url = String(input);
    if (url === "/api/v1/admin/home") {
      return answer instanceof Response ? answer : json(answer);
    }
    const give = Object.entries(others).find(([path]) => url.startsWith(path))?.[1];
    if (!give) {
      throw new Error(`nothing answers ${url}`);
    }
    return give();
  });
  const router = createRouter({
    history: createMemoryHistory(),
    routes: [
      { path: "/", name: "admin-home", component: HomeView },
      { path: "/settings/general", name: "admin-settings-general", component: Blank },
      { path: "/settings/payments", name: "admin-settings-payments", component: Blank },
      { path: "/settings/mail", name: "admin-settings-mail", component: Blank },
      { path: "/settings/team", name: "admin-settings-team", component: Blank },
      { path: "/settings/data/import", name: "admin-settings-data-import", component: Blank },
      { path: "/invoices/new", name: "admin-invoice-new", component: Blank },
      { path: "/invoices", name: "admin-invoices", component: Blank },
      { path: "/invoices/drafts/:id", name: "admin-invoice-draft", component: Blank },
      { path: "/invoices/:number", name: "admin-invoice", component: Blank },
      { path: "/payments", name: "admin-payments", component: Blank },
      { path: "/payments/new", name: "admin-payment-new", component: Blank },
      { path: "/payments/:number", name: "admin-payment", component: Blank },
      { path: "/emails", name: "admin-emails", component: Blank },
      { path: "/payment-events/:event?", name: "admin-payment-events", component: Blank },
      { path: "/activity", name: "admin-activity", component: Blank },
      { path: "/subscriptions", name: "admin-subscriptions", component: Blank },
      { path: "/subscriptions/:id", name: "admin-subscription", component: Blank },
      { path: "/reports/:report", name: "admin-reports", component: Blank },
    ],
  });
  await router.push("/");
  wrapper = mount(HomeView, { global: { plugins: [router] } });
  await flushPromises();
  return wrapper;
}

// steps are the setup list's, each as it reads: its name, what it says, and Done or its button.
const steps = (w: VueWrapper) =>
  w
    .findAll(".list-group-item")
    .map((li) => li.findAll(".fw-semibold, .small, .btn").map((part) => part.text()))
    .map((parts) => parts.join(" | "));
const sub = (w: VueWrapper) => w.find(".bc-head .bc-sub");

describe("admin's home, on the first day", () => {
  it("lists every step left at the first start, each with the button that takes it there", async () => {
    const w = await open(home());
    expect(fetchMock.mock.calls[0]?.[0]).toBe("/api/v1/admin/home");
    expect(w.get("h1").text()).toBe("Welcome to BillCycle");
    expect(sub(w).text()).toBe("Set up in a few minutes");
    expect(w.get(".card h2").text()).toBe("Set up BillCycle");
    expect(steps(w)).toEqual([
      "Your business | Its name, contact details, time zone and currency | Fill in",
      "Take payments online | Connect Stripe for cards and US bank accounts, or PayPal | Connect",
      "Sending mail | Your mail server, and the address email is from | Set up",
      "Bring your customers | Import them from another system, or add the first by hand | Import",
      "Add your team | Each with a temporary password, or from the directory | Add",
    ]);
    expect(w.findAll(".list-group-item .btn").map((b) => b.attributes("href"))).toEqual([
      "/settings/general",
      "/settings/payments",
      "/settings/mail",
      "/settings/data/import",
      "/settings/team",
    ]);
    // Each button is described by its step's name, as "Add" alone says little.
    for (const button of w.findAll(".list-group-item .btn")) {
      const named = w.find(`[id="${button.attributes("aria-describedby")}"]`);
      expect(named.exists() && named.text()).toBeTruthy();
    }
    expect(w.get('[role="progressbar"]').attributes("aria-valuenow")).toBe("0");
    expect(w.text()).toContain("0 of 5 done");
  });

  it("says what each step done was set to", async () => {
    const w = await open(
      home(
        {
          business: true,
          payments: true,
          cards: true,
          live: true,
          keys: true,
          mail: true,
          from: "billing@harborpine.example",
          tested: true,
          team: 1,
        },
        harborPine,
      ),
    );
    expect(sub(w).text()).toBe("Harbor & Pine Dental · set up in a few minutes");
    expect(steps(w)).toEqual([
      "Your business | Harbor & Pine Dental · US dollars · Eastern time | Done",
      "Take payments online | Stripe connected, live mode · PayPal can be added too | Done",
      "Sending mail | From billing@harborpine.example, test sent | Done",
      "Bring your customers | Import them from another system, or add the first by hand | Import",
      "Add your team | Each with a temporary password, or from the directory | Add",
    ]);
    expect(w.get('[role="progressbar"]').attributes("aria-valuenow")).toBe("60");
    expect(w.text()).toContain("3 of 5 done");
  });

  it("names a zone with no everyday name by its own name, mail not tested by its address alone, and the team", async () => {
    const w = await open(
      home(
        { business: true, payments: true, mail: true, from: "accounts@harborpine.example", team: 3, customers: 40 },
        { business_name: "Harbor & Pine Dental", currency: "EUR", time_zone: "Europe/Dublin" },
      ),
    );
    // Every step done: the list is gone, and with it the few minutes.
    expect(w.find(".list-group").exists()).toBe(false);
    expect(sub(w).text()).toBe("Harbor & Pine Dental");

    wrapper?.unmount();
    const left = await open(
      home(
        {
          payments: true,
          cards: true,
          provider: "dev",
          paypal: true,
          mail: true,
          from: "accounts@harborpine.example",
          team: 3,
          customers: 1,
        },
        { business_name: "", currency: "EUR", time_zone: "Europe/Dublin" },
      ),
    );
    expect(steps(left)).toEqual([
      "Your business | Its name, contact details, time zone and currency | Fill in",
      "Take payments online | The development stand-ins take them for Stripe and PayPal, and move no money | Done",
      "Sending mail | From accounts@harborpine.example | Done",
      "Bring your customers | 1 customer | Done",
      "Add your team | 3 people can sign in | Done",
    ]);
  });

  it("says when Stripe's keys are saved and wait for its payment events", async () => {
    const w = await open(home({ business: true, keys: true }, harborPine));
    expect(steps(w)[1]).toBe(
      "Take payments online | Stripe’s keys are saved: add its payment events to finish | Finish",
    );
    expect(w.text()).toContain("1 of 5 done");
  });

  it.each([
    [
      "both connected",
      { cards: true, live: true, paypal: true, paypal_live: true },
      "Stripe connected, live mode · PayPal connected, live mode",
    ],
    ["PayPal alone, in its sandbox", { paypal: true }, "PayPal connected, sandbox mode · Stripe can be added too"],
    [
      "PayPal, while Stripe's keys wait for its payment events",
      { paypal: true, paypal_live: true, keys: true },
      "PayPal connected, live mode · Stripe’s keys are saved: add its payment events to finish",
    ],
  ] as [string, Partial<Setup>, string][])(
    "names each provider taking payments, the one connected first: %s",
    async (_, setup, said) => {
      const w = await open(home({ business: true, payments: true, ...setup }, harborPine));
      expect(steps(w)[1]).toBe(`Take payments online | ${said} | Done`);
      expect(w.text()).toContain("2 of 5 done");
    },
  );

  it("leaves the list out for somebody who may not take every step", async () => {
    const w = await open(home({}, harborPine), billing);
    expect(w.find(".list-group").exists()).toBe(false);
    expect(sub(w).text()).toBe("Harbor & Pine Dental");
    expect(w.findAll(".bc-kpi")).toHaveLength(4);
  });

  it("shows the four figures at nothing, in the business's currency", async () => {
    const tiles = async (h: Home) =>
      (await open(h)).findAll(".bc-kpi").map((k) => [k.get(".lbl").text(), k.get(".val").text(), k.get(".sub").text()]);
    expect(await tiles(home())).toEqual([
      ["Outstanding", "$0.00", "No invoices yet"],
      ["Overdue", "$0.00", "Nothing overdue"],
      ["Collected, last 30 days", "$0.00", "No payments yet"],
      ["Monthly recurring", "$0.00", "No subscriptions yet"],
    ]);
    wrapper?.unmount();
    expect((await tiles(home({}, { currency: "EUR" })))[0]).toEqual(["Outstanding", "€0.00", "No invoices yet"]);
  });

  it("says how each card fills, with no way on to a page not built", async () => {
    // Billing writes no invoices here and may not import, so the Billed card offers neither.
    const w = await open(home(), billing);
    const cards = w
      .findAll(".card")
      .filter((c) => c.find(".bc-empty").exists())
      .map((c) => [c.get("h2").text(), c.get(".bc-empty-title").text(), c.get(".bc-empty p").text()]);
    expect(cards).toEqual([
      [
        "Billed and collected",
        "No invoices yet",
        "Invoices you send, and the ones subscriptions send for you, show here with what they bring in.",
      ],
      ["Needs attention", "Nothing needs you", "Failed charges, overdue invoices and bounced emails land here."],
    ]);
    expect(w.findAll(".bc-empty .btn")).toHaveLength(0);
  });

  it("offers a New invoice in the Billed card to a role that writes invoices", async () => {
    const w = await open(home(), { ...billing, permissions: [...billing.permissions, "documents.write"] });
    const make = w.findAll(".bc-empty .btn");
    expect(make.map((b) => [b.text(), b.attributes("href")])).toEqual([["New invoice", "/invoices/new"]]);
    expect(make[0]!.element.closest(".card")!.querySelector("h2")!.textContent).toBe("Billed and collected");
  });

  it.each<[string, Permission[], string[]]>([
    [
      "an Admin who writes invoices",
      [...admin.permissions, "documents.write"],
      ["New invoice", "Import from another system"],
    ],
    ["an Admin who does not", admin.permissions, ["Import from another system"]],
  ])("offers the import from another system in the Billed card to %s", async (_, permissions, buttons) => {
    const w = await open(home(), { ...admin, permissions });
    const offered = w.findAll(".bc-empty .btn");
    expect(offered.map((b) => b.text())).toEqual(buttons);
    expect(offered.at(-1)!.attributes("href")).toBe("/settings/data/import");
    expect(offered.at(-1)!.classes()).toContain("btn-outline-secondary");
  });

  it("says why when the page cannot be read", async () => {
    const w = await open(json({ error: "The database did not answer.", code: "unavailable" }, 503));
    expect(w.get(".alert-danger").text()).toBe("The database did not answer.");
    expect(w.find(".bc-kpis").exists()).toBe(false);
  });
});

// failure is an email to Kestrel Law that failed, which nobody has dealt with.
function failure(id: number, more: Partial<Email> = {}): Email {
  return {
    id,
    template: "invoice",
    language: "en",
    to_name: "Maya Brooks",
    to_address: "ap@kestrel.invalid",
    staff_id: null,
    subject: "Invoice INV-2026-0042 from Harbor & Pine Dental",
    status: "failed",
    attempts: 1,
    next_attempt_at: null,
    expires_at: null,
    last_error: "550 5.1.1 No such user",
    sent_at: null,
    bounced_at: null,
    created_at: "2026-12-09T14:00:00Z",
    customer: { slug: "kestrel-law", name: "Kestrel Law" },
    handled: false,
    resendable: true,
    ...more,
  };
}
const failures = (items: Email[], failed = items.length): (() => Response) => {
  const page: EmailPage = {
    items,
    total: failed,
    limit: 5,
    offset: 0,
    counts: { all: 9, queued: 0, failed },
    held: false,
  };
  return () => json(page);
};
// waiting is Payment events' Failed tab as Home asks for it: five of those that ran out of tries, and how many there are.
const waiting = (items: PaymentEvent[], failed = items.length): (() => Response) => {
  const page: EventPage = {
    items,
    total: failed,
    limit: 5,
    offset: 0,
    counts: { all: 40, failed, ignored: 2 },
    sources: [],
  };
  return () => json(page);
};
const latest = (): Response =>
  json({
    items: [
      entry(3, "staff.signed_in"),
      entry(2, "invoices.voided", { details: { number: "INV-2026-0040", reason: "Billed twice." } }),
      entry(1, "invoices.reminded", { ...bySystem, details: { number: "INV-2026-0042", step: "after", days: 45 } }),
    ],
    total: 3,
    limit: 6,
    offset: 0,
  });

// Whoever reads the records, Sam here, sees the emails and Activity; Billing writes invoices and reads no records.
const reader: Staff = { ...admin, permissions: [...admin.permissions, "records.read", "documents.write"] };
const writer: Staff = { ...billing, permissions: [...billing.permissions, "documents.write"] };
const asked = {
  "/api/v1/admin/emails": failures([failure(12)]),
  "/api/v1/admin/payment-events": waiting([disputed]),
  "/api/v1/admin/activity": latest,
};

// tiles are the figures as they read: what each counts, the figure, the lines under it, and where it leads.
const tiles = (w: VueWrapper) =>
  w.findAll(".bc-kpis > *").map((tile) => ({
    label: tile.get(".lbl").text(),
    value: tile.get(".val").text(),
    lines: tile.findAll(".sub").map((line) => line.text()),
    to: tile.attributes("href") ?? null,
    danger: tile.get(".bc-kpi").classes("danger"),
    icon: tile.find(".lbl i").attributes("class") ?? "",
  }));
// attention is Needs attention's rows as they read: what, the line on it, and the button with where it leads.
const attention = (w: VueWrapper) =>
  w
    .get(".col-xl-7, .col-12")
    .findAll(".list-group-item")
    .map((row) => [
      row.get(".fw-semibold").text(),
      row.find(".small").exists() ? row.get(".small").text() : "",
      `${row.get(".btn").text()} ${row.get(".btn").attributes("href")}`,
    ]);
// card is the card headed title.
const card = (w: VueWrapper, title: string) =>
  w.findAll(".card").find((c) => c.find("h2").exists() && c.get("h2").text().startsWith(title))!;

describe("admin's home, on a normal day", () => {
  it("greets whoever is signed in by their first name, dated where the business is, with New invoice for a writer", async () => {
    const w = await open(normalDay(), writer);
    expect(w.get("h1").text()).toBe("Hello, Lee");
    expect(sub(w).text()).toBe("Wednesday, December 9, 2026");
    const make = w.get(".bc-head .bc-acts .btn");
    expect([make.text(), make.attributes("href")]).toEqual(["New invoice", "/invoices/new"]);

    wrapper?.unmount();
    const nameless = await open(normalDay(), { ...admin, name: "" });
    expect(nameless.get("h1").text()).toBe("Hello, sortiz");
    expect(nameless.find(".bc-head .bc-acts").exists()).toBe(false);
  });

  it("offers Record payment before New invoice, each to a role that may", async () => {
    const buttons = (w: VueWrapper) =>
      w.findAll(".bc-head .bc-acts .btn").map((b) => [b.text(), b.attributes("href"), b.classes("btn-primary")]);
    const both = await open(normalDay(), { ...writer, permissions: [...writer.permissions, "payments.record"] });
    expect(buttons(both)).toEqual([
      ["Record payment", "/payments/new", false],
      ["New invoice", "/invoices/new", true],
    ]);
    expect(both.find(".bc-head .bc-acts .btn .bi-cash-coin").exists()).toBe(true);

    wrapper?.unmount();
    const recorder = await open(normalDay(), { ...billing, permissions: [...billing.permissions, "payments.record"] });
    expect(buttons(recorder)).toEqual([["Record payment", "/payments/new", false]]);
  });

  it("adds up what is outstanding, overdue, collected and recurring, each opening its list", async () => {
    const w = await open(normalDay(), writer);
    expect(tiles(w)).toEqual([
      {
        label: "Outstanding",
        value: "$12,862.50",
        lines: ["3 open invoices"],
        to: "/invoices",
        danger: false,
        icon: "bi bi-receipt",
      },
      {
        label: "Overdue",
        value: "$6,112.50",
        lines: ["2 invoices, oldest 45 days"],
        to: "/invoices?status=overdue",
        danger: true,
        icon: "bi bi-exclamation-octagon",
      },
      {
        label: "Collected, last 30 days",
        value: "$4,500.00",
        lines: ["2 payments"],
        to: "/payments",
        danger: false,
        icon: "bi bi-cash-coin",
      },
      {
        label: "Monthly recurring",
        value: "$19,982.00",
        lines: ["37 active · 19 on autopay (51%)"],
        to: "/subscriptions",
        danger: false,
        icon: "bi bi-arrow-repeat",
      },
    ]);
  });

  it("counts what recurs in other currencies apart, and says when no subscription is active", async () => {
    const recurring = {
      monthly: 9500,
      active: 3,
      autopay: 0,
      others: [
        { currency: "CAD", amount: 0 },
        { currency: "EUR", amount: 20000 },
      ],
    };
    const w = await open(normalDay({ figures: figures({ recurring }) }), writer);
    expect(tiles(w)[3]!.lines).toEqual(["3 active · 0 on autopay (0%)", "+ €200.00"]);

    wrapper?.unmount();
    const none = await open(
      normalDay({ figures: figures({ recurring: { monthly: 0, active: 0, autopay: 0, others: [] } }) }),
      writer,
    );
    expect([tiles(none)[3]!.value, tiles(none)[3]!.lines, tiles(none)[3]!.to]).toEqual([
      "$0.00",
      ["No subscriptions active"],
      "/subscriptions",
    ]);
  });

  it("counts other currencies apart, and says nothing is overdue only when nothing is", async () => {
    const others = [
      { currency: "CAD", outstanding: 120000, overdue: 50000, billed: 120000, collected: 20000 },
      { currency: "EUR", outstanding: 30000, overdue: 0, billed: 30000, collected: 0 },
    ];
    const w = await open(
      normalDay({ figures: figures({ overdue: { total: 0, count: 0 }, oldest_days: 0, others }) }),
      writer,
    );
    const [outstanding, overdue, collected] = tiles(w);
    expect(outstanding!.lines).toEqual(["3 open invoices", "+ CA$1,200.00", "+ €300.00"]);
    expect([overdue!.value, overdue!.lines, overdue!.danger]).toEqual(["$0.00", ["+ CA$500.00"], false]);
    expect(collected!.lines).toEqual(["2 payments", "+ CA$200.00"]);
    expect(card(w, "Billed and collected").get(".bc-sub").text()).toBe(
      "2026, by month · December so far · In US dollars",
    );
    expect(card(w, "Outstanding by age").get(".bc-sub").text()).toBe("$12,862.50 in 3 invoices · In US dollars");

    wrapper?.unmount();
    const clear = await open(
      normalDay({
        figures: figures({ overdue: { total: 0, count: 0 }, oldest_days: 0, collected: { total: 0, count: 0 } }),
      }),
    );
    expect(tiles(clear)[1]!.lines).toEqual(["Nothing overdue"]);
    expect([tiles(clear)[2]!.value, tiles(clear)[2]!.lines]).toEqual(["$0.00", ["No payments"]]);
  });

  it("charts what each month of the year billed and collected, and what is owed by age", async () => {
    const w = await open(normalDay(), writer);
    const billed = card(w, "Billed and collected");
    expect(billed.get(".bc-sub").text()).toBe("2026, by month · December so far");
    expect(billed.findAll(".bc-legend span").map((s) => [s.text(), s.get("i").attributes("style")])).toEqual([
      ["Billed", "--c: var(--bc-accent-track);"],
      ["Collected", "--c: var(--bc-accent);"],
    ]);
    expect(billed.get(".bc-chart").attributes("aria-label")).toBe("Billed and collected by month, 2026");

    const aging = card(w, "Outstanding by age");
    expect(aging.get(".bc-sub").text()).toBe("$12,862.50 in 3 invoices");
    expect(
      aging.findAll(".bc-row-line").map((line) => line.findAll(":scope > span").map((part) => part.text())),
    ).toEqual([
      ["Not yet due", "$6,750.00 · 1"],
      ["1–30 days", "$1,712.50 · 1"],
      ["31–60 days", "$4,400.00 · 1"],
      ["61–90 days", "$0.00 · 0"],
      ["Over 90 days", "$0.00 · 0"],
    ]);
    // Only the parts with something in them are in the bar, each as wide as its share.
    expect(aging.findAll(".bc-stackbar > span").map((part) => part.attributes("title"))).toEqual([
      "Not yet due: $6,750.00",
      "1–30 days: $1,712.50",
      "31–60 days: $4,400.00",
    ]);
    expect(aging.get(".bc-stackbar > span").attributes("style")).toContain("flex: 675000 1 0");
    // Billing reads no reports, so neither card leads to them.
    expect(billed.find(".bc-acts").exists()).toBe(false);
    expect(aging.find(".bc-acts").exists()).toBe(false);
  });

  it("leads from the chart to Revenue and from the ages to Aging, for a role that reads the reports", async () => {
    const w = await open(normalDay(), reader, asked);
    const button = (title: string) => card(w, title).get(".card-header .bc-acts a");
    expect(button("Billed and collected").text()).toBe("Reports");
    expect(button("Billed and collected").attributes("href")).toBe("/reports/revenue");
    expect(button("Billed and collected").classes()).toEqual(["btn", "btn-outline-secondary", "btn-sm"]);
    expect(button("Outstanding by age").text()).toBe("Aging report");
    expect(button("Outstanding by age").attributes("href")).toBe("/reports/aging");
  });

  it("lists what needs somebody, each with its one button, and the latest activity, for a reader", async () => {
    const w = await open(normalDay(), reader, asked);
    expect(card(w, "Needs attention").get(".badge").text()).toBe("4");
    expect(attention(w)).toEqual([
      [
        "Kestrel Law is 45 days overdue",
        "INV-2026-0042 · $4,400.00 · 3 reminders sent",
        "Open /invoices/INV-2026-0042",
      ],
      [
        "Wren Bakery's invoice was not sent as scheduled",
        "Wren Bakery is archived, so nothing is sent to them.",
        "Open /invoices/drafts/7",
      ],
      // A reader may open the event, and not replay it.
      [
        "A payment event failed to process",
        "Stripe · charge.dispute.created · Driftwood Marine Supply · $220.00",
        "Open /payment-events/evt_1QdXr2Ke8bT4Lw2e",
      ],
      [
        "Invoice could not be delivered",
        "Kestrel Law · ap@kestrel.invalid · 550 5.1.1 No such user",
        "Fix /emails?status=failed&email=12",
      ],
    ]);
    expect(fetchMock.mock.calls.map((c) => String(c[0]))).toContain("/api/v1/admin/emails?status=failed&limit=5");
    expect(fetchMock.mock.calls.map((c) => String(c[0]))).toContain(
      "/api/v1/admin/payment-events?status=failed&limit=5",
    );
    // What the emails and the events counted is the rail's count too.
    expect(useFailedEmailsStore().count).toBe(1);
    expect(useFailedEventsStore().count).toBe(1);
    const icon = card(w, "Needs attention").findAll(".list-group-item > i")[2]!;
    expect(icon.classes()).toEqual(["bi", "bi-lightning-charge", "flex-none", "mt-1", "text-danger"]);

    const activity = card(w, "Activity");
    expect(activity.element.parentElement!.className).toBe("col-xl-5 d-grid gap-4");
    expect(activity.get(".bc-acts .btn").attributes("href")).toBe("/activity");
    expect(activity.findAll(".bc-tl > li").map((li) => li.classes())).toEqual([["accent"], ["danger"], ["warn"]]);
    expect(activity.get(".bc-tl > li b").text()).toBe("Sam Ortiz");
  });

  it("offers Replay on a payment event that failed to whoever may replay it", async () => {
    const resender: Staff = { ...reader, permissions: [...reader.permissions, "records.resend"] };
    const w = await open(normalDay(), resender, asked);
    expect(attention(w)[2]).toEqual([
      "A payment event failed to process",
      "Stripe · charge.dispute.created · Driftwood Marine Supply · $220.00",
      "Replay /payment-events/evt_1QdXr2Ke8bT4Lw2e",
    ]);
  });

  it("lists five of each kind and a row for the rest, counting them all", async () => {
    const drafts = Array.from({ length: 6 }, (_, i) => ({ ...notSent, invoice_id: 20 + i }));
    const w = await open(
      normalDay({
        attention: { ...normalDay().attention, more_overdue: 2, not_sent: drafts },
      }),
      reader,
      {
        ...asked,
        "/api/v1/admin/emails": failures(
          [1, 2, 3, 4, 5].map((id) => failure(id)),
          7,
        ),
        "/api/v1/admin/payment-events": waiting(
          [1, 2, 3, 4, 5].map((n) => event(`evt_${n}`, { status: "failed", replayable: true })),
          6,
        ),
      },
    );
    expect(card(w, "Needs attention").get(".badge").text()).toBe(String(1 + 2 + 6 + 6 + 7));
    const rests = attention(w).filter(([, , button]) => button!.startsWith("See all"));
    expect(rests).toEqual([
      ["2 more invoices far overdue", "", "See all /invoices?status=overdue"],
      ["1 more not sent as scheduled", "", "See all /invoices?status=draft"],
      ["1 more payment event failed", "", "See all /payment-events?status=failed"],
      ["2 more emails not delivered", "", "See all /emails?status=failed"],
    ]);
    expect(attention(w)).toHaveLength(1 + 1 + 5 + 1 + 5 + 1 + 5 + 1);
  });

  it("lists a late fee just added after the invoices far overdue, as drawn, and leads the rest to the overdue", async () => {
    const lately = { ...copperlineFee, number: "INV-2026-0359", added_on: "2026-12-08", days: 1 };
    const w = await open(
      normalDay({
        attention: { ...normalDay().attention, late_fees: [copperlineFee, lately], more_late_fees: 2 },
      }),
      writer,
    );
    expect(card(w, "Needs attention").get(".badge").text()).toBe(String(1 + 2 + 2 + 1));
    expect(attention(w).slice(1, 4)).toEqual([
      [
        "Late fee added for Copperline Logistics",
        "INV-2026-0358 · $25.00 on Nov 28 · 22 days overdue",
        "Open /invoices/INV-2026-0358",
      ],
      [
        "Late fee added for Copperline Logistics",
        "INV-2026-0359 · $25.00 on Dec 8 · 1 day overdue",
        "Open /invoices/INV-2026-0359",
      ],
      ["2 more late fees added", "", "See all /invoices?status=overdue"],
    ]);
    const icon = card(w, "Needs attention").findAll(".list-group-item > i")[1]!;
    expect(icon.classes()).toEqual(["bi", "bi-hourglass-split", "flex-none", "mt-1", "text-warning"]);
  });

  describe("with payments disputed", () => {
    // Days are said as this year's, and the latest dispute as today's, so the clock is held at the normal day.
    beforeEach(() => vi.setSystemTime(new Date(2026, 11, 9, 12, 0)));
    afterEach(() => vi.useRealTimers());
    // Admins and Billing are told, who may give money back.
    const answering: Staff = { ...reader, permissions: [...reader.permissions, "payments.refund"] };
    const earlier: Attention["disputed"][number] = {
      ...disputedPayment,
      number: "PAY-2026-0391",
      customer: { slug: "wren-bakery", name: "Wren Bakery" },
      amount: 48000,
      disputed_at: "2026-12-03T18:02:00Z",
    };
    const day = (more: Partial<Attention> = {}) =>
      normalDay({ attention: { ...normalDay().attention, disputed: [disputedPayment, earlier], ...more } });

    it("lists them first, the latest first, each opening its payment, to a role that may give money back", async () => {
      const w = await open(day(), answering, asked);
      expect(card(w, "Needs attention").get(".badge").text()).toBe("6");
      expect(attention(w).slice(0, 3)).toEqual([
        [
          "Driftwood Marine Supply disputed a payment",
          "PAY-2026-0397 · $226.60 · disputed today",
          "Open /payments/PAY-2026-0397",
        ],
        ["Wren Bakery disputed a payment", "PAY-2026-0391 · $480.00 · disputed Dec 3", "Open /payments/PAY-2026-0391"],
        [
          "Kestrel Law is 45 days overdue",
          "INV-2026-0042 · $4,400.00 · 3 reminders sent",
          "Open /invoices/INV-2026-0042",
        ],
      ]);
      const icon = card(w, "Needs attention").findAll(".list-group-item > i")[0]!;
      expect(icon.classes()).toEqual(["bi", "bi-shield-exclamation", "flex-none", "mt-1", "text-danger"]);
    });

    it("says how many more there are, leading to their events, and counts them", async () => {
      const w = await open(day({ more_disputed: 3 }), answering, asked);
      expect(card(w, "Needs attention").get(".badge").text()).toBe(String(2 + 3 + 1 + 1 + 1 + 1));
      expect(attention(w)[2]).toEqual(["3 more payments disputed", "", "See all /payment-events?q=dispute"]);
    });

    it("leaves them out, uncounted, for a role that may not give money back", async () => {
      const w = await open(
        day({ more_disputed: 3, lost_disputes: [lostDispute], more_lost_disputes: 2 }),
        reader,
        asked,
      );
      expect(card(w, "Needs attention").get(".badge").text()).toBe("4");
      expect(attention(w).map(([what]) => what)).toEqual([
        "Kestrel Law is 45 days overdue",
        "Wren Bakery's invoice was not sent as scheduled",
        "A payment event failed to process",
        "Invoice could not be delivered",
      ]);
    });

    it("lists those whose disputes were lost after them, each opening its payment, and counts the rest", async () => {
      const w = await open(
        day({ disputed: [disputedPayment], lost_disputes: [lostDispute], more_lost_disputes: 2 }),
        answering,
        asked,
      );
      expect(card(w, "Needs attention").get(".badge").text()).toBe(String(1 + 1 + 2 + 1 + 1 + 1 + 1));
      expect(attention(w).slice(0, 4)).toEqual([
        [
          "Driftwood Marine Supply disputed a payment",
          "PAY-2026-0397 · $226.60 · disputed today",
          "Open /payments/PAY-2026-0397",
        ],
        [
          "A disputed payment went back to Wren Bakery",
          "PAY-2026-0391 · $480.00 · lost Dec 9",
          "Open /payments/PAY-2026-0391",
        ],
        ["2 more disputes lost", "", "See all /payment-events?q=dispute"],
        [
          "Kestrel Law is 45 days overdue",
          "INV-2026-0042 · $4,400.00 · 3 reminders sent",
          "Open /invoices/INV-2026-0042",
        ],
      ]);
      const icon = card(w, "Needs attention").findAll(".list-group-item > i")[1]!;
      expect(icon.classes()).toEqual(["bi", "bi-shield-exclamation", "flex-none", "mt-1", "text-danger"]);
    });

    // A lost dispute reversed, its money back on the payment, and one reversed after its invoice was paid again, left
    // to record by hand; one lost for more than was left of its payment, all that was left recorded lost, and one lost
    // in euros against a payment in dollars.
    const notes: Attention["dispute_notes"] = [
      {
        kind: "reversed",
        number: "PAY-2026-0391",
        customer: { slug: "wren-bakery", name: "Wren Bakery" },
        currency: "USD",
        amount: 48000,
        provider: "stripe",
        at: "2026-12-09T09:15:00Z",
      },
      {
        kind: "reversed_by_hand",
        number: "PAY-2026-0388",
        customer: { slug: "kestrel-law", name: "Kestrel Law" },
        currency: "USD",
        amount: 25000,
        provider: "stripe",
        at: "2026-12-08T16:40:00Z",
      },
      {
        kind: "over",
        number: "PAY-2026-0380",
        customer: { slug: "osprey-outfitters", name: "Osprey Outfitters" },
        currency: "USD",
        amount: 140772,
        provider: "stripe",
        at: "2026-12-05T11:00:00Z",
      },
      {
        kind: "currency",
        number: "PAY-2026-0377",
        customer: { slug: "bluebird-bakery", name: "Bluebird Bakery" },
        currency: "EUR",
        amount: 215000,
        provider: "stripe",
        at: "2026-12-04T10:00:00Z",
      },
    ];

    it("lists what the ends of disputes told after the disputes lost, each opening its payment", async () => {
      const w = await open(day({ disputed: [], dispute_notes: notes, more_dispute_notes: 2 }), answering, asked);
      expect(card(w, "Needs attention").get(".badge").text()).toBe(String(4 + 2 + 1 + 1 + 1 + 1));
      expect(attention(w).slice(0, 6)).toEqual([
        [
          "A dispute lost to Wren Bakery was reversed",
          "PAY-2026-0391 · $480.00 back · today",
          "Open /payments/PAY-2026-0391",
        ],
        [
          "A dispute lost to Kestrel Law was reversed",
          "PAY-2026-0388 · $250.00 back, to record by hand · yesterday",
          "Open /payments/PAY-2026-0388",
        ],
        [
          "A dispute lost to Osprey Outfitters was for more than was left",
          "PAY-2026-0380 · $1,407.72 recorded lost, all that was left · Stripe usually gives back what was refunded " +
            "before: check the dispute there · Dec 5",
          "Open /payments/PAY-2026-0380",
        ],
        [
          "A dispute lost to Bluebird Bakery was in another currency",
          "PAY-2026-0377 · €2,150.00, nothing taken off it · Dec 4",
          "Open /payments/PAY-2026-0377",
        ],
        ["2 more disputes to look into", "", "See all /payment-events?q=dispute"],
        [
          "Kestrel Law is 45 days overdue",
          "INV-2026-0042 · $4,400.00 · 3 reminders sent",
          "Open /invoices/INV-2026-0042",
        ],
      ]);
      const tones = card(w, "Needs attention")
        .findAll(".list-group-item > i")
        .slice(0, 4)
        .map((i) => i.classes().filter((c) => c.startsWith("bi-") || c.startsWith("text-")));
      expect(tones).toEqual([
        ["bi-shield-check", "text-success"],
        ["bi-shield-exclamation", "text-warning"],
        ["bi-shield-exclamation", "text-danger"],
        ["bi-shield-exclamation", "text-danger"],
      ]);
    });

    it("leaves what disputes told out, uncounted, for a role that may not give money back", async () => {
      const w = await open(day({ disputed: [], dispute_notes: notes, more_dispute_notes: 2 }), reader, asked);
      expect(card(w, "Needs attention").get(".badge").text()).toBe("4");
    });
  });

  describe("with autopay failing", () => {
    // Days are said as this year's, so the clock is held at the normal day.
    beforeEach(() => vi.setSystemTime(new Date(2026, 11, 9, 12, 0)));
    afterEach(() => vi.useRealTimers());
    // Autopay tries Osprey Outfitters' invoice again with no day left to try it on, as the retry days were cut since;
    // and it gave up on two invoices after their last tries, Wren Bakery's marked uncollectible, and Bluebird Bakery's
    // kept due, with autopay paused for them.
    const failing: Attention["autopay"] = [
      failingCharge,
      {
        ...failingCharge,
        number: "INV-2026-0440",
        customer: { slug: "osprey-outfitters", name: "Osprey Outfitters" },
        amount: 40000,
        tries: 3,
        next: "",
      },
      {
        ...failingCharge,
        number: "INV-2026-0388",
        customer: { slug: "wren-bakery", name: "Wren Bakery" },
        amount: 12500,
        state: "uncollectible",
        tries: 4,
        next: "",
      },
      {
        ...failingCharge,
        number: "INV-2026-0391",
        customer: { slug: "bluebird-bakery", name: "Bluebird Bakery" },
        amount: 95000,
        state: "kept_due",
        tries: 1,
        next: "",
        paused: true,
      },
    ];
    const day = (more: Partial<Attention> = {}) =>
      normalDay({ attention: { ...normalDay().attention, autopay: failing, ...more } });

    it("lists them first of all, as the drawing words them, each opening its invoice", async () => {
      const w = await open(day(), reader, asked);
      expect(card(w, "Needs attention").get(".badge").text()).toBe("8");
      expect(attention(w).slice(0, 5)).toEqual([
        [
          "Autopay failed for Atlas Fabrication",
          "INV-2026-0434 · $1,250.00 · declined twice, next try Dec 9",
          "Open /invoices/INV-2026-0434",
        ],
        [
          "Autopay failed for Osprey Outfitters",
          "INV-2026-0440 · $400.00 · declined 3 times",
          "Open /invoices/INV-2026-0440",
        ],
        [
          "Autopay's last try failed for Wren Bakery",
          "INV-2026-0388 · $125.00 · declined 4 times, marked uncollectible",
          "Open /invoices/INV-2026-0388",
        ],
        [
          "Autopay's last try failed for Bluebird Bakery",
          "INV-2026-0391 · $950.00 · declined once · autopay paused",
          "Open /invoices/INV-2026-0391",
        ],
        [
          "Kestrel Law is 45 days overdue",
          "INV-2026-0042 · $4,400.00 · 3 reminders sent",
          "Open /invoices/INV-2026-0042",
        ],
      ]);
      const icons = card(w, "Needs attention").findAll(".list-group-item > i");
      expect(icons[0]!.classes()).toEqual(["bi", "bi-credit-card", "flex-none", "mt-1", "text-danger"]);
      expect(icons[3]!.classes()).toEqual(["bi", "bi-credit-card", "flex-none", "mt-1", "text-danger"]);
    });

    it("says how many more there are, leading to Payments' Failed tab, and counts them", async () => {
      const w = await open(day({ more_autopay: 2 }), writer);
      expect(card(w, "Needs attention").get(".badge").text()).toBe(String(4 + 2 + 1 + 1));
      expect(attention(w)[4]).toEqual(["2 more failed charges", "", "See all /payments?show=failed"]);
    });
  });

  describe("with bank payments clearing", () => {
    // Days are said as this year's, so the clock is held at the normal day.
    beforeEach(() => vi.setSystemTime(new Date(2026, 11, 9, 12, 0)));
    afterEach(() => vi.useRealTimers());
    const later: Attention["clearing"][number] = {
      ...clearingPayment,
      number: "PAY-2026-0415",
      customer: { slug: "osprey-outfitters", name: "Osprey Outfitters" },
      amount: 120000,
      bank: "",
      last4: "",
      started_on: "2026-12-08",
    };
    const day = (more: Partial<Attention> = {}) =>
      normalDay({ attention: { ...normalDay().attention, clearing: [clearingPayment, later], ...more } });

    it("lists them after the sends not made, as the drawing words them, each leading to the payments clearing", async () => {
      const w = await open(day(), reader, asked);
      expect(card(w, "Needs attention").get(".badge").text()).toBe("6");
      expect(attention(w).slice(1, 5)).toEqual([
        [
          "Wren Bakery's invoice was not sent as scheduled",
          "Wren Bakery is archived, so nothing is sent to them.",
          "Open /invoices/drafts/7",
        ],
        [
          "Bank payment clearing for Bluebird Bakery",
          "$650.00 from Ledyard Bank ••3307, started Dec 4",
          "See /payments?show=pending",
        ],
        // A bank the provider did not name is a bank account.
        [
          "Bank payment clearing for Osprey Outfitters",
          "$1,200.00 from a bank account, started Dec 8",
          "See /payments?show=pending",
        ],
        [
          "A payment event failed to process",
          "Stripe · charge.dispute.created · Driftwood Marine Supply · $220.00",
          "Open /payment-events/evt_1QdXr2Ke8bT4Lw2e",
        ],
      ]);
      const icon = card(w, "Needs attention").findAll(".list-group-item > i")[2]!;
      expect(icon.classes()).toEqual(["bi", "bi-bank", "flex-none", "mt-1", "text-primary"]);
    });

    it("says how many more there are, leading to the payments clearing, and counts them", async () => {
      const w = await open(day({ more_clearing: 4 }), reader, asked);
      expect(card(w, "Needs attention").get(".badge").text()).toBe(String(1 + 1 + 2 + 4 + 1 + 1));
      expect(attention(w)[4]).toEqual(["4 more bank payments clearing", "", "See all /payments?show=pending"]);
    });
  });

  describe("with subscriptions cancelled", () => {
    // Days are said as this year's, so the clock is held at the normal day.
    beforeEach(() => vi.setSystemTime(new Date(2026, 11, 9, 12, 0)));
    afterEach(() => vi.useRealTimers());
    // Juniper's ends next year, quarterly, with every invoice paid.
    const juniper: Attention["cancelled"][number] = {
      subscription: {
        id: 9,
        name: "Quarterly retainer",
        currency: "EUR",
        amount: 60000,
        every_count: 3,
        every_unit: "months",
        on_day: 8,
      },
      customer: { slug: "juniper-studio", name: "Juniper Studio" },
      ends_on: "2027-02-07",
      owed: null,
    };
    const day = (more: Partial<Attention> = {}) =>
      normalDay({ attention: { ...normalDay().attention, cancelled: [wildflower, juniper], ...more } });

    it("lists them after the sends not made, as the drawing words them, each opening its subscription", async () => {
      const w = await open(day(), reader, asked);
      expect(card(w, "Needs attention").get(".badge").text()).toBe("6");
      expect(attention(w).slice(1, 5)).toEqual([
        [
          "Wren Bakery's invoice was not sent as scheduled",
          "Wren Bakery is archived, so nothing is sent to them.",
          "Open /invoices/drafts/7",
        ],
        [
          "Wildflower Florist cancelled their subscription",
          "Online store hosting · $125.00 a month · it ends Dec 31 · December's invoice still to pay",
          "Open /subscriptions/4",
        ],
        [
          "Juniper Studio cancelled their subscription",
          "Quarterly retainer · €600.00 a quarter · it ends Feb 7, 2027",
          "Open /subscriptions/9",
        ],
        [
          "A payment event failed to process",
          "Stripe · charge.dispute.created · Driftwood Marine Supply · $220.00",
          "Open /payment-events/evt_1QdXr2Ke8bT4Lw2e",
        ],
      ]);
      const icon = card(w, "Needs attention").findAll(".list-group-item > i")[2]!;
      expect(icon.classes()).toEqual(["bi", "bi-calendar-x", "flex-none", "mt-1", "text-warning"]);
    });

    it("says how many more there are, leading to the cancelled subscriptions, and counts them", async () => {
      const w = await open(day({ more_cancelled: 1 }), writer);
      expect(card(w, "Needs attention").get(".badge").text()).toBe(String(1 + 1 + 2 + 1));
      expect(attention(w)[4]).toEqual(["1 more subscription cancelled", "", "See all /subscriptions?status=cancelled"]);
    });
  });

  describe("with subscriptions to run", () => {
    // Days are said as this year's, so the clock is held at the normal day.
    beforeEach(() => vi.setSystemTime(new Date(2026, 11, 9, 12, 0)));
    afterEach(() => vi.useRealTimers());
    const runs: Home["runs"] = [
      { on: "2026-12-15", count: 2, amounts: [{ currency: "USD", amount: 17000 }], charged: 1 },
      {
        on: "2027-01-01",
        count: 31,
        amounts: [
          { currency: "USD", amount: 1650000 },
          { currency: "EUR", amount: 9500 },
        ],
        charged: 0,
      },
    ];
    // lines are Next runs' rows as they read: the day of the month in its tile, the day, and the line under it.
    const lines = (w: VueWrapper) =>
      card(w, "Next runs")
        .findAll(".list-group-item")
        .map((row) => [row.get(".bc-org").text(), row.get(".fw-semibold").text(), row.get(".small").text()]);

    it("lists the next days they run on above the latest activity, each with its invoices and how they are paid", async () => {
      const w = await open(normalDay({ runs }), reader, asked);
      const next = card(w, "Next runs");
      expect(next.get(".bc-sub").text()).toBe("The invoices subscriptions issue and charge on their own");
      expect(next.get(".bc-acts .btn").attributes("href")).toBe("/subscriptions");
      expect(lines(w)).toEqual([
        ["15", "Dec 15", "2 invoices · $170.00 · 1 charged automatically"],
        ["1", "Jan 1, 2027", "31 invoices · $16,500.00 + €95.00 · sent to pay"],
      ]);
      const beside = next.element.parentElement!;
      expect(beside.className).toBe("col-xl-5 d-grid gap-4");
      expect([...beside.querySelectorAll(":scope > .card h2")].map((h) => h.textContent)).toEqual([
        "Next runs",
        "Activity",
      ]);
    });

    it("keeps them beside Needs attention for a role without Activity, and leaves the card out with none", async () => {
      const w = await open(normalDay({ runs }), writer);
      expect(card(w, "Needs attention").element.parentElement!.className).toBe("col-xl-7");
      expect(card(w, "Next runs").element.parentElement!.className).toBe("col-xl-5 d-grid gap-4");
      expect(w.findAll(".card h2").map((h) => h.text())).not.toContain("Activity");

      wrapper?.unmount();
      const none = await open(normalDay(), reader, asked);
      expect(none.findAll(".card h2").map((h) => h.text())).not.toContain("Next runs");
    });
  });

  it("says what was looked at when nothing needs anybody", async () => {
    const quiet = normalDay({ attention: firstDay().attention });
    const w = await open(quiet, reader, {
      ...asked,
      "/api/v1/admin/emails": failures([]),
      "/api/v1/admin/payment-events": waiting([]),
    });
    const empty = card(w, "Needs attention");
    expect(empty.find(".badge").exists()).toBe(false);
    expect([empty.get(".bc-empty-title").text(), empty.get(".bc-empty p").text()]).toEqual([
      "Nothing needs you today",
      "No failed charges, nothing far overdue, every email delivered, and no payment event waiting.",
    ]);

    // Somebody who does not read the emails is not told they all went, and Needs attention takes the row, as there is
    // no Activity for them.
    wrapper?.unmount();
    fetchMock.mockClear();
    const writes = await open(quiet, writer);
    expect(card(writes, "Needs attention").get(".bc-empty p").text()).toBe(
      "No failed charges, and nothing is far overdue.",
    );
    expect(card(writes, "Needs attention").element.parentElement!.className).toBe("col-12");
    expect(writes.findAll(".card h2").map((h) => h.text())).not.toContain("Activity");
    expect(fetchMock.mock.calls.map((c) => String(c[0]))).toEqual(["/api/v1/admin/home"]);

    // Nor is anybody whose emails, or whose events, could not be read.
    for (const [path, other] of [
      ["/api/v1/admin/emails", "/api/v1/admin/payment-events"],
      ["/api/v1/admin/payment-events", "/api/v1/admin/emails"],
    ] as const) {
      wrapper?.unmount();
      const unread = await open(quiet, reader, {
        ...asked,
        [other]: other.endsWith("emails") ? failures([]) : waiting([]),
        [path]: () => json({ error: "The database did not answer.", code: "unavailable" }, 503),
      });
      expect(card(unread, "Needs attention").get(".bc-empty p").text()).toBe(
        "No failed charges, and nothing is far overdue.",
      );
    }

    // While a subscription is to run, it says, as drawn, that BillCycle runs the next invoices by itself.
    const running = normalDay({
      attention: firstDay().attention,
      runs: [{ on: "2026-12-15", count: 2, amounts: [{ currency: "USD", amount: 189000 }], charged: 1 }],
    });
    for (const [who, want] of [
      [
        reader,
        "No failed charges, nothing far overdue, every email delivered, and no payment event waiting. BillCycle runs the next invoices on its own.",
      ],
      [writer, "No failed charges, and nothing is far overdue. BillCycle runs the next invoices on its own."],
    ] as const) {
      wrapper?.unmount();
      const runs = await open(running, who, {
        ...asked,
        "/api/v1/admin/emails": failures([]),
        "/api/v1/admin/payment-events": waiting([]),
      });
      expect(card(runs, "Needs attention").get(".bc-empty p").text()).toBe(want);
    }
  });

  it("says when the activity cannot be read, or there is none", async () => {
    const w = await open(normalDay(), reader, {
      ...asked,
      "/api/v1/admin/activity": () => json({ error: "The database did not answer.", code: "unavailable" }, 503),
    });
    expect(card(w, "Activity").get(".text-danger").text()).toBe("The database did not answer.");

    wrapper?.unmount();
    const none = await open(normalDay(), reader, {
      ...asked,
      "/api/v1/admin/activity": () => json({ items: [], total: 0, limit: 6, offset: 0 }),
    });
    expect(card(none, "Activity").text()).toContain("Nothing has happened yet.");
  });

  it("keeps the setup list while a step is left", async () => {
    const w = await open(
      normalDay({
        setup: {
          business: true,
          payments: true,
          cards: true,
          provider: "stripe",
          live: false,
          keys: false,
          paypal: false,
          paypal_live: false,
          mail: false,
          from: "",
          tested: false,
          team: 1,
          customers: 0,
        },
      }),
    );
    expect(w.get(".card h2").text()).toBe("Set up BillCycle");
    expect(sub(w).text()).toBe("Wednesday, December 9, 2026");
  });
});
