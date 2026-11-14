// SPDX-License-Identifier: Apache-2.0
import { flushPromises, mount, type VueWrapper } from "@vue/test-utils";
import { afterEach, beforeEach, describe, expect, it, vi } from "vitest";
import { createMemoryHistory, createRouter, type Router } from "vue-router";

import { held } from "@/__tests__/answer";
import { notices } from "@/__tests__/notices";
import { json, sam } from "@/__tests__/staff";
import BasePager from "@/components/BasePager.vue";
import type { EventPage, EventRecord, Failed, PaymentEvent, Source } from "@/features/payment-events/api";
import PaymentEventsView from "@/features/payment-events/PaymentEventsView.vue";
import { useAdminSessionStore, type Staff } from "@/stores/adminSession";
import { useFailedEventsStore } from "@/stores/failedEvents";
import { useToastsStore } from "@/stores/toasts";
import { setBusinessZone } from "@/utils/dates";

import {
  at,
  clearing,
  declined,
  detail,
  disputed,
  disputedRecord,
  event,
  ignored,
  NOW,
  refunded,
  STILL_CLEARING,
  succeeded,
} from "./events";

// Bootstrap's panel opens and closes on the tests' clock, a few moments at a time.

const fetchMock = vi.fn<typeof fetch>();
let wrapper: VueWrapper | null = null;
let router: Router;
beforeEach(() => {
  vi.stubGlobal("fetch", fetchMock);
  vi.useFakeTimers({ toFake: ["setTimeout", "clearTimeout", "Date"] });
  vi.setSystemTime(NOW);
});
afterEach(() => {
  wrapper?.unmount();
  wrapper = null;
  // What Bootstrap started is let finish, as it would be on a page, so that nothing it put on the page is left over.
  vi.runOnlyPendingTimers();
  vi.useRealTimers();
  fetchMock.mockReset();
  vi.unstubAllGlobals();
  vi.restoreAllMocks();
});

// replayedRecord is the dispute once Sam has replayed it, its payment having cleared.
const replayedRecord = detail(
  { ...disputed, status: "processed", attempts: 4, replayed_at: at(7, 16, 58), replayable: false },
  {
    processed_at: at(7, 16, 58),
    replayed_by: "Sam Ortiz",
    tries: [
      ...disputedRecord.tries,
      { tried_at: at(7, 16, 58), outcome: "processed", problem: "", tried_by: "Sam Ortiz" },
    ],
    payload: disputedRecord.payload,
    dashboard_url: disputedRecord.dashboard_url,
  },
);
const records: Record<string, EventRecord> = {
  [succeeded.event]: detail(succeeded),
  [disputed.event]: disputedRecord,
};

const STRIPE: Source = {
  provider: "stripe",
  webhook_url: "https://billing.fjordworks.example/api/v1/webhooks/stripe",
  events: 12,
  first_event_at: new Date(2026, 10, 15, 9, 0).toISOString(),
  last_event_at: at(7, 9, 11),
};
const counted = { all: 6, failed: 1, ignored: 1 };
const page = (items: PaymentEvent[], more: Partial<EventPage> = {}): EventPage => ({
  items,
  total: items.length,
  limit: 50,
  offset: 0,
  counts: counted,
  sources: [STRIPE],
  ...more,
});
const everything = page([succeeded, declined, clearing, disputed, ignored, refunded]);
const oneFailed: Failed = { count: 1, latest: disputed };

// serve answers the page's calls as the server would: the list with list (or what list makes of the call's query),
// the events that failed with failed, and each event by its ID from byId. What the page changes is answered by act.
function serve(
  list: EventPage | ((query: URLSearchParams) => EventPage),
  byId: Record<string, EventRecord> = records,
  failed: Failed = oneFailed,
  act?: (method: string, path: string) => Response | Promise<Response>,
) {
  fetchMock.mockImplementation(async (input, init) => {
    const url = new URL(String(input), "http://billcycle.test");
    const method = init?.method ?? "GET";
    if (method !== "GET" && act) {
      return act(method, url.pathname);
    }
    if (url.pathname === "/api/v1/admin/payment-events/failed") {
      return json(failed);
    }
    const id = /^\/api\/v1\/admin\/payment-events\/([^/]+)$/.exec(url.pathname)?.[1];
    if (id === undefined) {
      return json(typeof list === "function" ? list(url.searchParams) : list);
    }
    const found = byId[decodeURIComponent(id)];
    return found ? json(found) : json({ error: `There is no payment event ${id}.`, code: "not_found" }, 404);
  });
}

// lists are the queries the page has listed events with, in order.
const lists = () =>
  fetchMock.mock.calls
    .map(([input]) => new URL(String(input), "http://billcycle.test"))
    .filter((url) => url.pathname === "/api/v1/admin/payment-events")
    .map((url) => Object.fromEntries(url.searchParams));
// asked are the calls the page made to path, by their method.
const asked = (method: string, path: string) =>
  fetchMock.mock.calls.filter(
    ([input, init]) => (init?.method ?? "GET") === method && new URL(String(input), "http://x").pathname === path,
  ).length;

const admin: Staff = { ...sam, permissions: [...sam.permissions, "records.read", "records.resend"] };
// A Viewer reads the records, and may not deal with them, nor read the settings.
const viewer: Staff = { ...sam, role: "viewer", permissions: ["customers.read", "records.read"] };
const Blank = { template: "<p>page</p>" };

async function open(path = "/payment-events", me: Staff = admin) {
  useAdminSessionStore().me = me;
  router = createRouter({
    history: createMemoryHistory(),
    routes: [
      { path: "/payment-events/:event?", name: "admin-payment-events", component: PaymentEventsView },
      { path: "/payments/:number", name: "admin-payment", component: Blank },
      { path: "/invoices/:number", name: "admin-invoice", component: Blank },
      { path: "/customers/:slug", name: "admin-customer", component: Blank },
      { path: "/settings/payments", name: "admin-settings-payments", component: Blank },
    ],
  });
  await router.push(path);
  wrapper = mount(PaymentEventsView, { global: { plugins: [router] } });
  await flushPromises();
  return wrapper;
}

// tabs are the tabs as they read: each one's words, its count, where it goes, and whether it is the one shown.
function tabs(w: VueWrapper) {
  return w.findAll(".bc-tabs .nav-link").map((tab) => {
    const badge = tab.find(".badge");
    return {
      label: tab.element.firstChild?.textContent?.trim(),
      count: badge.exists() ? badge.text() : null,
      href: tab.attributes("href"),
      current: tab.attributes("aria-current") === "page",
    };
  });
}

// rows are the table's rows as they read: when, from, the event's name and its line, what it is about, its status,
// and what the status adds. A row of one cell says why there are none.
function rows(w: VueWrapper): string[][] {
  return w.findAll("tbody tr").map((tr) => {
    const cells = tr.findAll("td");
    if (cells.length === 1) {
      return [cells[0]!.text()];
    }
    const [when, from, named, about, status] = cells;
    const button = status!.find("button");
    const sub = status!.find(".bc-cell-sub");
    return [
      when!.text(),
      from!.text(),
      named!.get("a").text(),
      named!.get(".bc-cell-sub").text(),
      about!.text(),
      status!.get(".bc-badge").text(),
      button.exists() ? button.text() : sub.exists() ? sub.text() : "",
    ];
  });
}

// warned is what the warning of a failed event says, beside its Open.
const warned = (w: VueWrapper) => w.get(".alert-danger .flex-grow-1").text().replace(/\s+/g, " ");

const options = (w: VueWrapper, label: string) =>
  w
    .get(`select[aria-label="${label}"]`)
    .findAll("option")
    .map((o) => o.text());

// The panel is put at the end of the page, outside the view, as Bootstrap's are.
function panel(): HTMLElement {
  const found = document.querySelector<HTMLElement>(".bc-panel");
  if (!found) {
    throw new Error("no panel");
  }
  return found;
}
const panelTitle = () => panel().querySelector(".offcanvas-title")!;
// facts are the panel's facts, as pairs of what is said and what it says.
const facts = () =>
  [...panel().querySelectorAll("dl > dt")].map((dt) => [
    dt.textContent!.trim(),
    dt.nextElementSibling!.textContent!.replace(/\s+/g, " ").trim(),
  ]);
// happened is what happened to the event as it reads, newest first: what, and when.
const happened = () =>
  [...panel().querySelectorAll(".bc-tl > li")].map((li) => {
    const when = li.querySelector(".when")!.textContent!.trim();
    return [li.textContent!.replace(when, "").replace(/\s+/g, " ").trim(), when, li.className];
  });
const panelButtons = () => [...panel().querySelectorAll(".offcanvas-body > .d-flex > :is(a, button)")];

describe("Payment events", () => {
  it("lists every event of the last 30 days, the latest first, with each tab's count", async () => {
    serve(everything);
    const w = await open();
    expect(lists()).toEqual([{ when: "last-30-days", limit: "50", offset: "0" }]);
    expect(w.get("h1").text()).toBe("Payment events");
    expect(w.get(".bc-head .bc-sub").text()).toBe(
      "What Stripe and PayPal told BillCycle, and what BillCycle did with it",
    );
    expect(tabs(w)).toEqual([
      { label: "All", count: "6", href: "/payment-events", current: true },
      { label: "Failed", count: "1", href: "/payment-events?status=failed", current: false },
      { label: "Ignored", count: "1", href: "/payment-events?status=ignored", current: false },
    ]);
    expect(options(w, "Provider")).toEqual(["All providers", "Stripe", "PayPal"]);
    expect(options(w, "When")).toEqual(["Last 30 days", "Last 7 days", "This year"]);
    expect(rows(w)).toEqual([
      [
        "Today, 9:11 AM",
        "Stripe",
        "payment_intent.succeeded",
        "A payment went through · Stripe · Today, 9:11 AM",
        "Kestrel Law · Visa ••4242",
        "Processed",
        "",
      ],
      [
        "Today, 7:01 AM",
        "Stripe",
        "payment_intent.payment_failed",
        "A payment was declined · Stripe · Today, 7:01 AM",
        "Atlas Fabrication · Mastercard ••5100",
        "Processed",
        "",
      ],
      [
        "Yesterday, 4:39 PM",
        "Stripe",
        "payment_intent.processing",
        "A bank payment started clearing · Stripe · Yesterday, 4:39 PM",
        "Bluebird Bakery · STRIPE TEST BANK ••6789",
        "Processed",
        "",
      ],
      [
        "Dec 3, 1:02 PM",
        "Stripe",
        "charge.dispute.created",
        "A customer disputed a payment · Stripe · Dec 3, 1:02 PM",
        "Driftwood Marine Supply · $220.00",
        "Failed",
        "Replay",
      ],
      [
        "Dec 2, 10:10 PM",
        "Stripe",
        "customer.updated",
        "Customer details changed at Stripe · not used by BillCycle · Stripe · Dec 2, 10:10 PM",
        "Hilltop Animal Hospital",
        "Ignored",
        "",
      ],
      [
        "Dec 1, 12:44 PM",
        "Stripe",
        "charge.refunded",
        "A refund went through · Stripe · Dec 1, 12:44 PM",
        "Willow Creek Vineyard · $210.00",
        "Processed",
        "",
      ],
    ]);
    // An event's name breaks after each dot and underscore, so that it wraps in its column.
    expect(w.findAll("tbody tr")[0]!.findAll("td")[2]!.findAll("wbr")).toHaveLength(3);
    // What the page counted is the rail's count too.
    expect(useFailedEventsStore().count).toBe(1);
  });

  it("says where Stripe sends its events, how each is checked, and how they have come, with Copy", async () => {
    const writeText = vi.fn<(text: string) => Promise<void>>().mockResolvedValue();
    vi.stubGlobal("navigator", { ...navigator, clipboard: { writeText } });
    serve(everything);
    const w = await open();
    const card = w.get(".card");
    expect(card.get("h2").text()).toBe("Where the providers send events");
    expect(card.get('.bc-acts a[href="/settings/payments"]').text()).toBe("Payments settings");
    expect(card.get(".col-lg-7 .small").text()).toBe("Stripe sends events to");
    expect(card.find(".col-lg-7 .small .bi-stripe").exists()).toBe(true);
    expect(card.get(".bc-code span").text()).toBe("https://billing.fjordworks.example/api/v1/webhooks/stripe");
    expect(card.findAll(".col-lg-5 li").map((li) => li.text())).toEqual([
      "Each event is checked against your Stripe signing secret",
      "Last event today, 9:11 AM · 12 events since Nov 15",
    ]);
    const copy = card.get(".bc-code button");
    expect(copy.attributes("aria-label")).toBe("Copy Stripe's address");
    await copy.trigger("click");
    await flushPromises();
    expect(writeText).toHaveBeenCalledWith("https://billing.fjordworks.example/api/v1/webhooks/stripe");
    expect(copy.find(".bi-check-lg").exists()).toBe(true);
    vi.advanceTimersByTime(2000);
    await flushPromises();
    expect(copy.find(".bi-copy").exists()).toBe(true);
  });

  it("says how each provider's events come in the one card, each with a Copy of its own", async () => {
    const writeText = vi.fn<(text: string) => Promise<void>>().mockResolvedValue();
    vi.stubGlobal("navigator", { ...navigator, clipboard: { writeText } });
    const paypal: Source = {
      provider: "paypal",
      webhook_url: "https://billing.fjordworks.example/api/v1/webhooks/paypal",
      events: 0,
      first_event_at: null,
      last_event_at: null,
    };
    serve(page([succeeded], { sources: [STRIPE, paypal] }));
    const w = await open();
    const card = w.get(".card");
    const items = card.findAll(".list-group-item");
    expect(items.map((li) => [li.get(".col-lg-7 .small").text(), li.get(".bc-code span").text()])).toEqual([
      ["Stripe sends events to", "https://billing.fjordworks.example/api/v1/webhooks/stripe"],
      ["PayPal sends events to", "https://billing.fjordworks.example/api/v1/webhooks/paypal"],
    ]);
    expect(items[1]!.find(".col-lg-7 .small .bi-paypal").exists()).toBe(true);
    expect(items[1]!.findAll(".col-lg-5 li").map((li) => li.text())).toEqual([
      "Each event's signature is checked with PayPal",
      "Last event none yet",
    ]);
    expect(options(w, "Provider")).toEqual(["All providers", "Stripe", "PayPal"]);
    // Copying one address marks its own Copy alone, for two seconds from when it was copied.
    const marked = () => items.map((li) => li.find(".bc-code .bi-check-lg").exists());
    await items[1]!.get(".bc-code button").trigger("click");
    await flushPromises();
    expect(writeText).toHaveBeenCalledWith("https://billing.fjordworks.example/api/v1/webhooks/paypal");
    expect(marked()).toEqual([false, true]);
    vi.advanceTimersByTime(1000);
    await items[0]!.get(".bc-code button").trigger("click");
    await flushPromises();
    expect(marked()).toEqual([true, false]);
    // PayPal's two seconds end first, and leave Stripe's Copy marked.
    vi.advanceTimersByTime(1000);
    await flushPromises();
    expect(marked()).toEqual([true, false]);
    vi.advanceTimersByTime(1000);
    await flushPromises();
    expect(items.map((li) => li.find(".bc-code .bi-copy").exists())).toEqual([true, true]);
  });

  it("copies nothing when the browser will not, and keeps its Copy as it was", async () => {
    const writeText = vi.fn<(text: string) => Promise<void>>().mockRejectedValue(new Error("not allowed"));
    vi.stubGlobal("navigator", { ...navigator, clipboard: { writeText } });
    serve(everything);
    const w = await open();
    const copy = w.get(".bc-code button");
    await copy.trigger("click");
    await flushPromises();
    expect(copy.find(".bi-copy").exists()).toBe(true);
  });

  it("says the stand-ins hand their events over directly, and that none has come yet, on a development server", async () => {
    serve(
      page([], {
        counts: { all: 0, failed: 0, ignored: 0 },
        sources: [
          { provider: "dev", webhook_url: "", events: 0, first_event_at: null, last_event_at: null },
          { provider: "dev_paypal", webhook_url: "", events: 0, first_event_at: null, last_event_at: null },
        ],
      }),
      records,
      { count: 0, latest: null },
    );
    const w = await open("/payment-events", viewer);
    const card = w.get(".card");
    // A Viewer may not read the settings, so the card does not lead there.
    expect(card.find(".bc-acts").exists()).toBe(false);
    const items = card.findAll(".list-group-item");
    // The two are named apart, as they show side by side.
    expect(items.map((li) => li.get(".col-lg-7 .small").text())).toEqual(["Stripe stand-in", "PayPal stand-in"]);
    expect(items.every((li) => li.find(".col-lg-7 .small .bi-tools").exists())).toBe(true);
    expect(card.find(".bc-code").exists()).toBe(false);
    expect(items[0]!.get(".col-lg-7").text()).toContain(
      "The stand-in hands its events to this server directly: there is no address to give it.",
    );
    expect(items.map((li) => li.findAll(".col-lg-5 li").map((l) => l.text()))).toEqual([
      ["Each event is checked against the Stripe stand-in's own signature", "Last event none yet"],
      ["Each event is checked against the PayPal stand-in's own signature", "Last event none yet"],
    ]);
    expect(options(w, "Provider")).toEqual(["All providers", "Stripe", "PayPal", "Stripe stand-in", "PayPal stand-in"]);
    expect(w.get(".card + .bc-filters + .card .bc-empty-title").text()).toBe("No payment events yet");
    expect(w.get(".bc-empty p").text()).toBe(
      "What Stripe and PayPal tell BillCycle about payments, refunds and disputes is listed here as it arrives.",
    );
    // Nothing failed, so nothing is warned of, nor read.
    expect(w.find(".alert").exists()).toBe(false);
    expect(asked("GET", "/api/v1/admin/payment-events/failed")).toBe(0);
  });

  it("names a provider it does not know as it is, unchecked, and has no card on a server that takes no payments", async () => {
    serve(
      page([event("evt_9", { provider: "acme" })], {
        sources: [
          {
            provider: "acme",
            webhook_url: "",
            events: 1,
            first_event_at: at(7, 9, 11),
            last_event_at: at(7, 9, 11),
          },
        ],
      }),
    );
    const w = await open();
    expect(w.get(".card .col-lg-7 .small").text()).toBe("acme");
    expect(w.find(".card .col-lg-7 .small .bi-plug").exists()).toBe(true);
    expect(w.findAll(".card .col-lg-5 li").map((li) => li.text())).toEqual([
      "Last event today, 9:11 AM · 1 event since Dec 7",
    ]);
    expect(rows(w)[0]![1]).toBe("acme");
    expect(options(w, "Provider")).toEqual(["All providers", "Stripe", "PayPal", "acme"]);

    wrapper!.unmount();
    serve(page([succeeded], { sources: [] }));
    const none = await open();
    expect(none.find(".card h2").exists()).toBe(false);
  });

  it("warns of the latest event that failed, with what waits on it, and how many more, and opens it", async () => {
    serve(everything);
    const w = await open();
    const alert = w.get(".alert-danger");
    expect(warned(w)).toBe(
      "An event failed to process. charge.dispute.created from Stripe for Driftwood Marine Supply · $220.00. Until " +
        "it is processed, the dispute does not show on the payment.",
    );
    expect(alert.get(".bc-mono").text()).toBe("charge.dispute.created");
    expect(alert.get("a").text()).toBe("Open");
    expect(alert.get("a").attributes("href")).toBe("/payment-events/evt_1QdXr2Ke8bT4Lw2e");

    // With more waiting, it says how many; about nobody, it names the provider alone; of a kind nothing waits on,
    // it says nothing of it.
    wrapper!.unmount();
    serve(page([succeeded], { counts: { all: 6, failed: 3, ignored: 0 } }), records, {
      count: 3,
      latest: event("evt_8", { kind: "", status: "failed", customer: null, amount: 0, card_brand: "", last4: "" }),
    });
    const more = await open();
    expect(warned(more)).toBe(
      "An event failed to process. payment_intent.succeeded from Stripe. 2 more wait on Failed.",
    );

    // A saved method removed at its provider waits to be taken off the list.
    wrapper!.unmount();
    serve(page([succeeded], { counts: { all: 6, failed: 1, ignored: 0 } }), records, {
      count: 1,
      latest: event("WH-9", {
        provider: "paypal",
        type: "VAULT.PAYMENT-TOKEN.DELETED",
        kind: "method_removed",
        status: "failed",
        payment: null,
        amount: 0,
        card_brand: "",
        last4: "",
        payer_email: "office@kestrel.example",
      }),
    });
    const removed = await open();
    expect(warned(removed)).toBe(
      "An event failed to process. VAULT.PAYMENT-TOKEN.DELETED from PayPal for Kestrel Law · PayPal · " +
        "office@kestrel.example. Until it is processed, the removed method is still listed as saved.",
    );

    // A charge changed waits to bring the payment's fee.
    wrapper!.unmount();
    serve(page([succeeded], { counts: { all: 6, failed: 1, ignored: 0 } }), records, {
      count: 1,
      latest: event("evt_9", { type: "charge.updated", kind: "charge_changed", status: "failed" }),
    });
    const changed = await open();
    expect(warned(changed)).toBe(
      "An event failed to process. charge.updated from Stripe for Kestrel Law · Visa ••4242. Until it is " +
        "processed, the payment may not show the fee the provider kept.",
    );

    // A dispute decided waits to show how it ended.
    wrapper!.unmount();
    serve(page([succeeded], { counts: { all: 6, failed: 1, ignored: 0 } }), records, {
      count: 1,
      latest: event("evt_10", { type: "charge.dispute.closed", kind: "dispute_closed", status: "failed" }),
    });
    const decided = await open();
    expect(warned(decided)).toBe(
      "An event failed to process. charge.dispute.closed from Stripe for Kestrel Law · $220.00. Until it is " +
        "processed, the payment does not show how its dispute ended.",
    );

    // Not on Failed, which lists them.
    wrapper!.unmount();
    serve(page([disputed]));
    const failedTab = await open("/payment-events?status=failed");
    expect(failedTab.find(".alert-danger").exists()).toBe(false);
    expect(failedTab.find(".card h2").exists()).toBe(false);
  });

  it("lists a tab's events, and says when nothing failed", async () => {
    serve((query) =>
      query.get("status") === "failed"
        ? page([disputed], { total: 1 })
        : query.get("status") === "ignored"
          ? page([ignored])
          : everything,
    );
    const w = await open();
    await w.findAll(".bc-tabs .nav-link")[1]!.trigger("click");
    await flushPromises();
    expect(router.currentRoute.value.fullPath).toBe("/payment-events?status=failed");
    // Failed holds every event waiting for staff, however long it has waited, so it has no period.
    expect(lists().at(-1)).toEqual({ status: "failed", limit: "50", offset: "0" });
    expect(w.find('select[aria-label="When"]').exists()).toBe(false);
    expect(tabs(w)[1]!.current).toBe(true);
    expect(rows(w).map((r) => r[2])).toEqual(["charge.dispute.created"]);
    await w.findAll(".bc-tabs .nav-link")[2]!.trigger("click");
    await flushPromises();
    expect(rows(w).map((r) => r[2])).toEqual(["customer.updated"]);
    expect(lists().at(-1)).toEqual({ status: "ignored", when: "last-30-days", limit: "50", offset: "0" });
    expect(w.find('select[aria-label="When"]').exists()).toBe(true);

    wrapper!.unmount();
    serve(page([], { counts: { all: 6, failed: 0, ignored: 1 } }), records, { count: 0, latest: null });
    const none = await open("/payment-events?status=failed");
    expect(tabs(none)[1]!.count).toBeNull();
    expect(none.get(".bc-filters + .card .bc-empty-title").text()).toBe("Nothing failed");
    expect(none.get(".bc-empty p").text()).toBe("Every event BillCycle uses was processed, or was dealt with.");
  });

  it("finds events by words a moment after typing stops, by provider and by period, from the first page", async () => {
    serve((query) => page(query.get("q") === "nothing" ? [] : [succeeded], { total: 120 }));
    const w = await open();
    expect(w.findComponent(BasePager).exists()).toBe(true);
    w.findComponent(BasePager).vm.$emit("update:offset", 50);
    await flushPromises();
    expect(lists().at(-1)).toEqual({ when: "last-30-days", limit: "50", offset: "50" });

    await w.get('input[type="search"]').setValue("  driftwood ");
    vi.advanceTimersByTime(249);
    await flushPromises();
    expect(lists()).toHaveLength(2);
    vi.advanceTimersByTime(1);
    await flushPromises();
    expect(lists().at(-1)).toEqual({ when: "last-30-days", q: "driftwood", limit: "50", offset: "0" });

    await w.get('select[aria-label="Provider"]').setValue("stripe");
    await flushPromises();
    expect(lists().at(-1)).toEqual({
      provider: "stripe",
      when: "last-30-days",
      q: "driftwood",
      limit: "50",
      offset: "0",
    });
    await w.get('select[aria-label="When"]').setValue("this-year");
    await flushPromises();
    expect(lists().at(-1)).toEqual({ provider: "stripe", when: "this-year", q: "driftwood", limit: "50", offset: "0" });

    await w.get('input[type="search"]').setValue("nothing");
    vi.advanceTimersByTime(250);
    await flushPromises();
    expect(rows(w)).toEqual([["No events match."]]);
  });

  it("starts from the words the address gives, as Home's line for more disputes sends them", async () => {
    serve(() => page([disputed]));
    const w = await open("/payment-events?q=%20dispute%20");
    expect((w.get('input[type="search"]').element as HTMLInputElement).value).toBe("dispute");
    expect(lists()).toEqual([{ when: "last-30-days", q: "dispute", limit: "50", offset: "0" }]);
  });

  it("says when the events could not be read", async () => {
    fetchMock.mockResolvedValue(json({ error: 'There is no tab "waiting".', code: "validation_failed" }, 422));
    const w = await open("/payment-events?status=waiting");
    expect(w.get(".alert-danger").text()).toBe('There is no tab "waiting".');
  });
});

describe("A payment event's panel", () => {
  it("opens from its row, and from the address, with why it failed, its facts and what happened", async () => {
    serve(everything);
    const w = await open();
    expect(panel().classList.contains("show")).toBe(false);
    await w.findAll("tbody tr")[3]!.get("td").trigger("click");
    await flushPromises();
    vi.advanceTimersByTime(10);
    expect(router.currentRoute.value.fullPath).toBe("/payment-events/evt_1QdXr2Ke8bT4Lw2e");
    expect(panel().classList.contains("show")).toBe(true);
    expect(panelTitle().querySelector(".bc-mono")!.textContent).toBe("charge.dispute.created");
    expect(panelTitle().querySelector(".bc-badge")!.textContent).toBe("Failed");
    expect(panelButtons().map((b) => b.textContent!.trim())).toEqual(["Replay", "Mark as handled", "Open in Stripe"]);
    const stripe = panelButtons()[2] as HTMLAnchorElement;
    expect(stripe.href).toBe("https://dashboard.stripe.com/events/evt_1QdXr2Ke8bT4Lw2e");
    expect(stripe.target).toBe("_blank");
    expect(panel().querySelector(".alert-danger")!.textContent!.trim()).toBe(STILL_CLEARING);
    expect(facts()).toEqual([
      ["What", "A customer disputed a payment"],
      ["From", "Stripe"],
      ["Payment", "PAY-2026-0050 · $220.00"],
      ["Customer", "Driftwood Marine Supply"],
      ["Received", "Dec 3, 1:02 PM"],
      ["Tries", "3, the last on Dec 3 at 1:32 PM"],
      ["Event", "evt_1QdXr2Ke8bT4Lw2e"],
    ]);
    expect(happened()).toEqual([
      [`Third try failed: ${STILL_CLEARING} No more tries until it is replayed.`, "Dec 3, 1:32 PM", "danger"],
      ["Second try failed, the same way.", "Dec 3, 1:07 PM", "warn"],
      ["Received from Stripe, signature checked. First try failed.", "Dec 3, 1:02 PM", "warn"],
    ]);
    expect(panel().querySelector("h3:last-of-type")!.textContent).toBe("As Stripe sent it");
    expect(panel().querySelector("pre")!.textContent).toBe(JSON.stringify(JSON.parse(disputedRecord.payload), null, 2));

    // The event's name is the row's link, for the keyboard, and keeps the list's tab.
    await router.push("/payment-events?status=failed");
    await flushPromises();
    await w.findAll("tbody tr")[0]!.get("a").trigger("click");
    await flushPromises();
    expect(router.currentRoute.value.fullPath).toBe("/payment-events/evt_3QdYa1Ke8bT4Lw2e?status=failed");
    expect(panelTitle().querySelector(".bc-badge")!.textContent).toBe("Processed");
    // A processed event offers nothing to do, and has no page in Stripe's dashboard here.
    expect(panelButtons()).toHaveLength(0);
    expect(happened()).toEqual([
      ["Received from Stripe, signature checked. First try processed it.", "Today, 9:11 AM", "ok"],
    ]);

    // Closed by its own button, it leaves the address, and the list stays on its tab.
    panel().querySelector<HTMLButtonElement>(".btn-close")!.click();
    vi.advanceTimersByTime(10);
    await flushPromises();
    expect(router.currentRoute.value.fullPath).toBe("/payment-events?status=failed");
    expect(panel().classList.contains("show")).toBe(false);
  });

  it("says when an event cannot be read", async () => {
    serve(everything);
    await open("/payment-events/evt_none");
    expect(panelTitle().textContent!.trim()).toBe("Payment event");
    expect(panel().querySelector(".alert-danger")!.textContent).toBe("There is no payment event evt_none.");
  });

  it("times the last try by the day where the business is, wherever the browser is", async () => {
    // Half past ten at night on the 7th in New York, and nine in the morning of the 8th in Kolkata.
    vi.setSystemTime(new Date("2026-12-08T03:30:00Z"));
    const received_at = "2026-12-07T14:11:00Z";
    const tried = detail({ ...succeeded, received_at });
    serve(page([tried]), { [tried.event]: tried });
    setBusinessZone("America/New_York");
    const w = await open(`/payment-events/${tried.event}`);
    expect(facts().find(([what]) => what === "Tries")).toEqual(["Tries", "1, at 9:11 AM"]);
    expect(rows(w)[0]![0]).toBe("Today, 9:11 AM");
    setBusinessZone("Asia/Kolkata");
    await flushPromises();
    expect(facts().find(([what]) => what === "Tries")).toEqual(["Tries", "1, on Dec 7 at 7:41 PM"]);
    expect(rows(w)[0]![0]).toBe("Yesterday, 7:41 PM");
  });

  it("replays an event once what made it fail is put right, and says the dispute is now on its payment", async () => {
    serve(everything, records, oneFailed, (method, path) =>
      method === "POST" && path === "/api/v1/admin/payment-events/evt_1QdXr2Ke8bT4Lw2e/replays"
        ? json(replayedRecord)
        : json({ error: "no", code: "not_found" }, 404),
    );
    await open("/payment-events/evt_1QdXr2Ke8bT4Lw2e");
    vi.advanceTimersByTime(10);
    const before = lists().length;
    (panelButtons()[0] as HTMLButtonElement).click();
    await flushPromises();
    expect(asked("POST", "/api/v1/admin/payment-events/evt_1QdXr2Ke8bT4Lw2e/replays")).toBe(1);
    expect(useToastsStore().items.map((t) => [t.kind, t.message, t.detail])).toEqual([
      ["success", "Replayed.", "The dispute is now on PAY-2026-0050, and Driftwood Marine Supply's payment shows it."],
    ]);
    expect(panelTitle().querySelector(".bc-badge")!.textContent).toBe("Processed");
    expect(panelButtons().map((b) => b.textContent!.trim())).toEqual(["Open in Stripe"]);
    expect(panel().querySelector(".alert-danger")).toBeNull();
    expect(facts().slice(5)).toEqual([
      ["Tries", "4, the last at 4:58 PM"],
      ["Replayed", "Sam Ortiz, today, 4:58 PM"],
      ["Event", "evt_1QdXr2Ke8bT4Lw2e"],
    ]);
    expect(happened()[0]).toEqual(["Sam Ortiz replayed it, and it was processed.", "Today, 4:58 PM", "ok"]);
    expect(lists().length).toBe(before + 1);
  });

  it("says why a replay failed again, and what the server refused, over the event read again", async () => {
    const again = detail(
      { ...disputed, attempts: 4, replayed_at: at(7, 16, 58) },
      {
        last_error: STILL_CLEARING,
        processed_at: null,
        replayed_by: "Sam Ortiz",
        tries: [
          ...disputedRecord.tries,
          { tried_at: at(7, 16, 58), outcome: "failed", problem: STILL_CLEARING, tried_by: "Sam Ortiz" },
        ],
      },
    );
    let answer = json(again);
    serve(everything, records, oneFailed, () => answer);
    await open("/payment-events/evt_1QdXr2Ke8bT4Lw2e");
    vi.advanceTimersByTime(10);
    (panelButtons()[0] as HTMLButtonElement).click();
    await flushPromises();
    const toasts = useToastsStore();
    expect(toasts.items.map((t) => [t.kind, t.message, t.detail])).toEqual([
      ["danger", "It failed again.", STILL_CLEARING],
    ]);
    expect(happened()[0]).toEqual([
      `Sam Ortiz replayed it, and it failed: ${STILL_CLEARING} No more tries until it is replayed.`,
      "Today, 4:58 PM",
      "danger",
    ]);

    answer = json({ error: "Lee Chen dealt with this event already.", code: "conflict" }, 409);
    (panelButtons()[0] as HTMLButtonElement).click();
    await flushPromises();
    expect(panel().querySelector(".offcanvas-body > .alert-danger")!.textContent).toBe(
      "Lee Chen dealt with this event already.",
    );
    expect(asked("GET", "/api/v1/admin/payment-events/evt_1QdXr2Ke8bT4Lw2e")).toBe(2);
  });

  it("marks an event handled, which says who and when, and says what the server refused", async () => {
    const handled = detail(
      { ...disputed, handled: true, replayable: false },
      { ...disputedRecord, handled: true, replayable: false, handled_at: at(7, 16, 59), handled_by: "Sam Ortiz" },
    );
    let answer = json(handled);
    serve(everything, records, oneFailed, (method, path) =>
      method === "PUT" && path === "/api/v1/admin/payment-events/evt_1QdXr2Ke8bT4Lw2e/handled"
        ? answer
        : json({ error: "no", code: "not_found" }, 404),
    );
    await open("/payment-events/evt_1QdXr2Ke8bT4Lw2e");
    vi.advanceTimersByTime(10);
    (panelButtons()[1] as HTMLButtonElement).click();
    await flushPromises();
    expect(useToastsStore().items.map((t) => [t.kind, t.message])).toEqual([["success", "Marked as handled."]]);
    expect(panelButtons().map((b) => b.textContent!.trim())).toEqual(["Open in Stripe"]);
    expect(facts().at(-2)).toEqual(["Handled", "Sam Ortiz, today, 4:59 PM"]);
    expect(happened()[0]).toEqual(["Sam Ortiz marked it handled.", "Today, 4:59 PM", ""]);
    // Dealt with, it has no more tries to wait for.
    expect(happened()[1]![0]).toBe(`Third try failed: ${STILL_CLEARING}`);

    wrapper!.unmount();
    answer = json({ error: "Lee Chen dealt with this event already.", code: "conflict" }, 409);
    await open("/payment-events/evt_1QdXr2Ke8bT4Lw2e");
    vi.advanceTimersByTime(10);
    (panelButtons()[1] as HTMLButtonElement).click();
    await flushPromises();
    expect(panel().querySelector(".offcanvas-body > .alert-danger")!.textContent).toBe(
      "Lee Chen dealt with this event already.",
    );
  });

  it("keeps what came of an event out of the panel of another opened since, and names it", async () => {
    const handled = detail(
      { ...disputed, handled: true, replayable: false },
      { ...disputedRecord, handled: true, replayable: false, handled_at: at(7, 16, 59), handled_by: "Sam Ortiz" },
    );
    let act = held();
    serve(everything, records, oneFailed, () => act.answer());
    // press presses a button of the dispute's panel, and opens the payment's before the server has answered.
    async function press(button: number): Promise<void> {
      await router.push("/payment-events/evt_1QdXr2Ke8bT4Lw2e");
      await flushPromises();
      (panelButtons()[button] as HTMLButtonElement).click();
      await flushPromises();
      await router.push("/payment-events/evt_3QdYa1Ke8bT4Lw2e");
      await flushPromises();
    }
    await open();
    await press(1);
    await act.give(handled);
    expect(facts().at(-1)).toEqual(["Event", "evt_3QdYa1Ke8bT4Lw2e"]);
    expect(notices()).toEqual(["charge.dispute.created Marked as handled."]);

    act = held();
    await press(1);
    await act.give(json({ error: "Lee Chen dealt with this event already.", code: "conflict" }, 409));
    expect(panel().querySelector(".offcanvas-body > .alert-danger")).toBeNull();
    expect(notices().at(-1)).toBe("charge.dispute.created Lee Chen dealt with this event already.");

    act = held();
    await press(0);
    await act.give({ ...replayedRecord, kind: "card_changed", payment: null });
    expect(facts().at(-1)).toEqual(["Event", "evt_3QdYa1Ke8bT4Lw2e"]);
    expect(notices().at(-1)).toBe("charge.dispute.created Replayed. It was processed.");
  });

  it("offers neither Replay nor Mark as handled to a role that may not deal with the records", async () => {
    serve(everything);
    const w = await open("/payment-events/evt_1QdXr2Ke8bT4Lw2e", viewer);
    vi.advanceTimersByTime(10);
    expect(panelButtons().map((b) => b.textContent!.trim())).toEqual(["Open in Stripe"]);
    expect(w.findAll("tbody button")).toHaveLength(0);
    expect(rows(w)[3]![6]).toBe("");
  });
});

describe("Replaying from the list", () => {
  // replayRow replays the dispute from its row, the server answering with answer.
  async function replayRow(answer: EventRecord | Response) {
    serve(everything, records, oneFailed, () => (answer instanceof Response ? answer : json(answer)));
    const w = await open();
    await w.get("tbody button").trigger("click");
    await flushPromises();
    return w;
  }
  const said = () => useToastsStore().items.map((t) => [t.kind, t.message, t.detail]);

  it("says what is now on the payment, by the event's kind", async () => {
    const processed = { ...replayedRecord };
    const cases: [EventRecord, string][] = [
      [{ ...processed, kind: "refunded" }, "The refund is now on PAY-2026-0050."],
      [{ ...processed, kind: "payment" }, "PAY-2026-0050 is up to date."],
      [{ ...processed, kind: "card_changed", payment: null }, "It was processed."],
      [{ ...processed, kind: "disputed", customer: null }, "PAY-2026-0050 is up to date."],
      [{ ...processed, status: "ignored" }, "BillCycle does not use it, so it is ignored."],
      [{ ...processed, status: "pending" }, "It is being tried."],
    ];
    for (const [answer, detailWords] of cases) {
      useToastsStore().items = [];
      await replayRow(answer);
      expect(said()).toEqual([["success", "Replayed.", detailWords]]);
      wrapper!.unmount();
      wrapper = null;
    }
  });

  it("says what the server refused as a toast, and reads the list again", async () => {
    const w = await replayRow(json({ error: "Lee Chen dealt with this event already.", code: "conflict" }, 409));
    expect(said()).toEqual([["danger", "Lee Chen dealt with this event already.", undefined]]);
    expect(lists()).toHaveLength(2);
    expect(w.get<HTMLButtonElement>("tbody button").element.disabled).toBe(false);
  });

  it("replays one event at a time", async () => {
    let finish: (r: Response) => void = () => {};
    serve(everything, records, oneFailed, () => new Promise<Response>((resolve) => (finish = resolve)));
    const w = await open();
    await w.get("tbody button").trigger("click");
    expect(w.get<HTMLButtonElement>("tbody button").element.disabled).toBe(true);
    await w.get("tbody button").trigger("click");
    expect(asked("POST", "/api/v1/admin/payment-events/evt_1QdXr2Ke8bT4Lw2e/replays")).toBe(1);
    finish(json(replayedRecord));
    await flushPromises();
  });
});

describe("The log", () => {
  // The file the page gave, by its name and what it says, a line at a time, read as its bytes are: a Blob's text()
  // takes the byte order mark away.
  let saved: { name: string; text: Promise<string> } | null = null;
  beforeEach(() => {
    saved = null;
    let blob: Blob | null = null;
    vi.stubGlobal(
      "URL",
      Object.assign(URL, {
        createObjectURL: (b: Blob) => {
          blob = b;
          return "blob:payment-events";
        },
        revokeObjectURL: vi.fn(),
      }),
    );
    vi.spyOn(HTMLAnchorElement.prototype, "click").mockImplementation(function (this: HTMLAnchorElement) {
      saved = {
        name: this.download,
        text: blob!.arrayBuffer().then((bytes) => new TextDecoder("utf-8", { ignoreBOM: true }).decode(bytes)),
      };
    });
  });
  const lines = async () => (await saved!.text).split("\r\n");

  it("gives every event the filters choose, in the page's words, read 500 at a time and each once", async () => {
    const many = Array.from({ length: 500 }, (_, i) => event(`evt_${1000 - i}`));
    serve((query) => {
      if (query.get("limit") !== "500") {
        return everything;
      }
      return query.get("offset") === "0"
        ? page(many, { total: 502, limit: 500 })
        : page([many[499]!, disputed], { total: 502, limit: 500, offset: 500 });
    });
    const w = await open("/payment-events?status=failed");
    await w.get(".bc-head .bc-acts button").trigger("click");
    await flushPromises();
    expect(lists().filter((q) => q.limit === "500")).toEqual([
      { status: "failed", limit: "500", offset: "0" },
      { status: "failed", limit: "500", offset: "500" },
    ]);
    expect(saved!.name).toBe("payment-events-2026-12-07.csv");
    const got = await lines();
    expect(got[0]).toBe('﻿"Day","Time","Provider","Event","Type","What","About","Status"');
    expect(got[1]).toBe(
      '"2026-12-07","09:11","Stripe","evt_1000","payment_intent.succeeded","A payment went through","Kestrel Law · Visa ••4242","Processed"',
    );
    expect(got).toHaveLength(1 + 501 + 1);
    expect(got[501]).toBe(
      '"2026-12-03","13:02","Stripe","evt_1QdXr2Ke8bT4Lw2e","charge.dispute.created","A customer disputed a payment","Driftwood Marine Supply · $220.00","Failed"',
    );
    expect(got.at(-1)).toBe("");
  });

  it("gives each event's day and time where the business is, in a file named by the day it is there", async () => {
    vi.setSystemTime(new Date("2026-12-08T03:30:00Z"));
    setBusinessZone("America/New_York");
    serve(page([event("evt_1", { received_at: "2026-12-08T02:05:00Z" })]));
    const w = await open();
    await w.get(".bc-head .bc-acts button").trigger("click");
    await flushPromises();
    expect(saved!.name).toBe("payment-events-2026-12-07.csv");
    expect((await lines())[1]).toMatch(/^"2026-12-07","21:05","Stripe","evt_1",/);
  });

  it("says when the events could not be read for it", async () => {
    serve(everything);
    const w = await open();
    fetchMock.mockRejectedValue(new TypeError("Failed to fetch"));
    await w.get(".bc-head .bc-acts button").trigger("click");
    await flushPromises();
    expect(saved).toBeNull();
    expect(w.get(".alert-danger").text()).toBe("Couldn't reach the server. Check your connection and try again.");
  });
});
