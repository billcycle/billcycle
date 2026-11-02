// SPDX-License-Identifier: Apache-2.0
import { flushPromises, mount, type VueWrapper } from "@vue/test-utils";
import { afterEach, beforeEach, describe, expect, it, vi } from "vitest";
import { createMemoryHistory, createRouter, type Router } from "vue-router";

import { answer, asked, type Answers } from "@/__tests__/answer";
import { json, sam } from "@/__tests__/staff";
import { bankKept, palKept, visaKept } from "@/features/payments/__tests__/payments";
import type { Charges } from "@/features/subscriptions/api";
import SubscriptionsView from "@/features/subscriptions/SubscriptionsView.vue";
import { useAdminSessionStore, type Staff } from "@/stores/adminSession";

import { issued, listed, subscription, subscriptionList } from "./subscriptions";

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

// The roles, by what they may do with subscriptions: a sender makes them, and a viewer reads them.
const sender: Staff = { ...sam, role: "billing", permissions: ["customers.read", "documents.write", "invoices.send"] };
const viewer: Staff = { ...sam, role: "viewer", permissions: ["customers.read"] };

const LIST = "/admin/subscriptions?limit=50&offset=0";
// Five subscriptions, the next to run first: two active, one in euros, which autopay charges to a card and a bank
// account; one scheduled; one paused, while autopay waits for another method; and one ended.
const charged: Charges = { status: "on", method: visaKept, charge_on: "issued", fixed: false };
const kestrel = listed(8, {
  charges: charged,
  status: "active",
  customer: { slug: "kestrel-law", name: "Kestrel Law" },
  name: "Managed hosting",
  every_count: 3,
  on_day: 15,
  next_run_on: "2026-12-15",
  amount: 120_000,
  monthly: 40_000,
});
const alpine = listed(9, {
  status: "active",
  customer: { slug: "alpine-hosting", name: "Alpine Hosting GmbH" },
  name: "Backups",
  currency: "EUR",
  every_count: 2,
  every_unit: "weeks",
  on_day: 0,
  next_run_on: "2026-12-22",
  amount: 12_000,
  monthly: 26_000,
  charges: { ...charged, method: bankKept },
});
const harbor = listed(7);
const juniper = listed(10, {
  status: "paused",
  customer: { slug: "juniper-ridge-veterinary", name: "Juniper Ridge Veterinary" },
  name: "Monthly retainer",
  on_day: 5,
  next_run_on: "2027-02-05",
  amount: 30_000,
  monthly: 30_000,
});
const ended = listed(11, {
  status: "ended",
  name: "Old retainer",
  every_unit: "years",
  next_run_on: null,
  ends_on: "2026-11-30",
});
const five = subscriptionList([kestrel, alpine, harbor, juniper, ended], {
  figures: {
    currency: "USD",
    monthly: 40_000,
    active: 2,
    others: [{ currency: "EUR", amount: 26_000 }],
    autopay_count: 2,
    autopay_monthly: 40_000,
    autopay_others: [{ currency: "EUR", amount: 26_000 }],
    next: { on: "2026-12-15", count: 1, amounts: [{ currency: "USD", amount: 120_000 }] },
    cancelled: 0,
    cancelled_ends: null,
    failing: 0,
    soonest: null,
  },
});

const Blank = { template: "<p>page</p>" };
async function open(at = "/subscriptions", me: Staff = sender, answers: Answers = {}): Promise<Router> {
  useAdminSessionStore().me = me;
  answer(fetchMock, { "GET /admin/subscriptions": five, ...answers });
  const router = createRouter({
    history: createMemoryHistory(),
    routes: [
      { path: "/subscriptions", name: "admin-subscriptions", component: SubscriptionsView },
      { path: "/subscriptions/new", name: "admin-subscription-new", component: Blank },
      { path: "/subscriptions/:id", name: "admin-subscription", component: Blank },
      { path: "/activity", name: "admin-activity", component: Blank },
      { path: "/invoices/:number", name: "admin-invoice", component: Blank },
      { path: "/settings/data/import", name: "admin-settings-data-import", component: Blank },
    ],
  });
  await router.push(at);
  wrapper = mount({ template: "<RouterView />" }, { global: { plugins: [router] } });
  await flushPromises();
  return router;
}

const tabs = () => wrapper!.findAll(".bc-tabs a");
// The filters' two lists: whether autopay charges them, then the order, as drawn.
const sort = () => wrapper!.findAll<HTMLSelectElement>(".bc-filters select")[1]!;
const find = () => wrapper!.get<HTMLInputElement>(".bc-filters input");
const tiles = () =>
  wrapper!
    .findAll(".bc-kpi")
    .map((k) => [k.get(".lbl").text(), k.get(".val").text(), ...k.findAll(".sub").map((s) => s.text())]);
const rows = () => wrapper!.findAll("tbody tr").map((tr) => tr.findAll("td").map((td) => td.text()));
// The foot of the list: how many a search matched, or the pager of a list too long for one page.
const foot = () => wrapper!.find(".card > .border-top");

describe("Subscriptions", () => {
  it("lists every subscription, the next to run first, under monthly recurring and the next run, as drawn", async () => {
    await open();
    expect(asked(fetchMock)).toEqual([`GET ${LIST}`]);
    expect(wrapper!.get("h1").text()).toBe("Subscriptions");
    expect(wrapper!.get(".bc-sub").text()).toBe("$400.00 + €260.00 a month from 2 active · 2 charged by autopay");
    const make = wrapper!.get(".bc-head .bc-acts a");
    expect([make.text(), make.attributes("href")]).toEqual(["New subscription", "/subscriptions/new"]);
    expect(make.find(".bi-plus-lg").exists()).toBe(true);

    expect(tabs().map((a) => a.text())).toEqual([
      "All 5",
      "Active 2",
      "Scheduled 1",
      "Paused 1",
      "Cancelled 0",
      "Ended 1",
      "Failing 0",
    ]);
    expect(tabs()[0]!.attributes("aria-current")).toBe("page");
    expect(tabs().map((a) => a.attributes("href"))).toEqual([
      "/subscriptions",
      "/subscriptions?status=active",
      "/subscriptions?status=scheduled",
      "/subscriptions?status=paused",
      "/subscriptions?status=cancelled",
      "/subscriptions?status=ended",
      "/subscriptions?failing=1",
    ]);
    // Monthly recurring in the business's currency, with the euros apart under it, what autopay collects of it, and the
    // next day any runs.
    expect(tiles()).toEqual([
      ["Monthly recurring", "$400.00", "2 active", "+ €260.00"],
      ["Collected by autopay", "$400.00", "100% of the money · 2 of the 2", "+ €260.00"],
      ["Next run", "Dec 15", "1 invoice · $1,200.00"],
      ["Failing", "0", "None failing"],
    ]);
    expect(wrapper!.findAll(".bc-kpi .lbl i").map((i) => i.classes())).toEqual([
      ["bi", "bi-arrow-repeat"],
      ["bi", "bi-credit-card"],
      ["bi", "bi-calendar-event"],
      ["bi", "bi-exclamation-triangle"],
    ]);
    expect(find().attributes("placeholder")).toBe("Find a customer or a service");
    expect(
      sort()
        .findAll("option")
        .map((o) => o.text()),
    ).toEqual(["Next run first", "Largest first", "Customer A to Z"]);
    expect(sort().element.value).toBe("next");

    expect(wrapper!.findAll("thead th").map((th) => th.text())).toEqual([
      "Customer",
      "Bills",
      "Amount",
      "Next run",
      "Autopay",
      "Status",
    ]);
    expect(rows()).toEqual([
      [
        "KLKestrel LawManaged hosting · next Dec 15",
        "Managed hostingEvery quarter, on the 15th",
        "$1,200.00a quarter",
        "Dec 15in 7 days",
        "Visa ••4242",
        "Active",
      ],
      [
        "AHAlpine Hosting GmbHBackups · next Dec 22",
        "BackupsEvery 2 weeks",
        "€120.00every 2 weeks",
        "Dec 22in 2 weeks",
        "Ledyard Bank ••3307",
        "Active",
      ],
      [
        "HPHarbor & Pine DentalWebsite care · next Jan 1, 2027",
        "Website careEvery month, on the 1st",
        "$950.00a month",
        "Jan 1, 2027in 3 weeks",
        "Emailed to pay",
        "Scheduled",
      ],
      [
        "JRJuniper Ridge VeterinaryMonthly retainer · next Feb 5, 2027",
        "Monthly retainerEvery month, on the 5th",
        "$300.00a month",
        "Feb 5, 2027when it resumes",
        "Emailed to pay",
        "Paused",
      ],
      [
        "HPHarbor & Pine DentalOld retainer",
        "Old retainerEvery year, on the 1st",
        "$950.00a year",
        "—",
        "Emailed to pay",
        "Ended",
      ],
    ]);
    // Green while it runs, blue until its first run, amber while paused, and muted once ended.
    expect(wrapper!.findAll("tbody .bc-badge").map((b) => b.attributes("data-tone"))).toEqual([
      "ok",
      "ok",
      "accent",
      "warn",
      undefined,
    ]);
    expect(wrapper!.get("tbody tr td a").attributes("href")).toBe("/subscriptions/8");
    // No search, so in place of a line saying how many it matched, how many it shows of how many, as drawn.
    expect(foot().text()).toMatch(/^\d+ of \d+ subscriptions?$/);
  });

  it("lists those their customers cancelled on the Cancelled tab, under a notice of the one in place of the figures, as drawn", async () => {
    const at = new Date(2026, 11, 5, 14, 12).toISOString();
    const wildflower = listed(12, {
      status: "active",
      customer: { slug: "wildflower-florist", name: "Wildflower Florist" },
      name: "Online store hosting",
      next_run_on: null,
      amount: 24_000,
      monthly: 24_000,
      cancelled: { at, by: "Dana Whitlock", reason: "Moving to a yearly plan.", ends_on: "2026-12-31" },
    });
    const one = subscriptionList([wildflower], {
      figures: { ...five.figures, cancelled: 1, cancelled_ends: "2026-12-31" },
    });
    // Its page has the December invoice it leaves owed, which the notice names by its month.
    const page = subscription({
      id: 12,
      status: "active",
      owed: { number: "INV-2026-0398", payable: 24_000, due_on: "2026-12-16" },
      invoices: [issued(398, "2026-12-01", { total: 24_000 })],
    });
    await open("/subscriptions?status=cancelled", sender, {
      "GET /admin/subscriptions": one,
      "GET /admin/subscriptions/12": page,
    });
    expect(asked(fetchMock)).toEqual([
      "GET /admin/subscriptions?status=cancelled&limit=50&offset=0",
      "GET /admin/subscriptions/12",
    ]);
    expect(tabs()[4]!.attributes("aria-current")).toBe("page");
    const notice = wrapper!.get(".alert-warning");
    expect(notice.text()).toBe(
      "Wildflower Florist cancelled their subscription in the portal on Dec 5. It runs to December 31, 2026, the end of the month already invoiced, then ends: no more invoices. December's invoice, INV-2026-0398, $240.00, is still to pay.Open",
    );
    expect(notice.get("a").attributes("href")).toBe("/subscriptions/12");
    // Its number is kept whole, as drawn, so that a narrow window does not break it at a hyphen.
    expect(notice.get(".text-nowrap").text()).toBe("INV-2026-0398");
    expect(wrapper!.find(".bc-kpi").exists()).toBe(false);
    // Its row says it runs no more, the day it ends, and who cancelled it when.
    expect(rows()).toEqual([
      [
        "WFWildflower FloristOnline store hosting · ends Dec 31",
        "Online store hostingEvery month, on the 1st",
        "$240.00a month",
        "No more runsIt ends Dec 31",
        "Emailed to pay",
        "CancelledBy the customer, Dec 5",
      ],
    ]);
    expect(wrapper!.get("tbody .bc-badge").attributes("data-tone")).toBe("warn");
    // No more runs is muted, as the drawing writes what is not there.
    expect(wrapper!.get("tbody td:nth-child(4) > span").classes()).toContain("text-body-secondary");
  });

  it("names the invoice the one cancelled leaves owed by its number when its page does not list it, and leaves it out when its page cannot be read", async () => {
    const at = new Date(2026, 11, 5, 14, 12).toISOString();
    const wildflower = listed(12, {
      status: "active",
      customer: { slug: "wildflower-florist", name: "Wildflower Florist" },
      name: "Online store hosting",
      next_run_on: null,
      amount: 24_000,
      cancelled: { at, by: "Dana Whitlock", reason: "", ends_on: "2026-12-31" },
    });
    const one = subscriptionList([wildflower], {
      figures: { ...five.figures, cancelled: 1, cancelled_ends: "2026-12-31" },
    });
    await open("/subscriptions?status=cancelled", sender, {
      "GET /admin/subscriptions": one,
      "GET /admin/subscriptions/12": subscription({
        id: 12,
        owed: { number: "INV-2026-0398", payable: 24_000, due_on: "2026-12-16" },
      }),
    });
    expect(wrapper!.get(".alert-warning").text()).toContain(
      "then ends: no more invoices. INV-2026-0398, $240.00, is still to pay.",
    );
    wrapper!.unmount();
    fetchMock.mockReset();
    await open("/subscriptions?status=cancelled", sender, {
      "GET /admin/subscriptions": one,
      "GET /admin/subscriptions/12": () => json({ error: "internal error", code: "internal_error" }, 500),
    });
    expect(wrapper!.get(".alert-warning").text()).toBe(
      "Wildflower Florist cancelled their subscription in the portal on Dec 5. It runs to December 31, 2026, the end of the month already invoiced, then ends: no more invoices. Open",
    );
  });

  it("says how many are cancelled and the first day one ends, and counts them in monthly recurring until they end", async () => {
    const figures = { ...five.figures, cancelled: 2, cancelled_ends: "2026-12-31" };
    const at = new Date(2026, 11, 5, 14, 12).toISOString();
    const two = [12, 13].map((id) =>
      listed(id, {
        status: "active",
        next_run_on: null,
        cancelled: { at, by: "Dana Whitlock", reason: "", ends_on: id === 12 ? "2026-12-31" : "2027-01-14" },
      }),
    );
    await open("/subscriptions?status=cancelled", sender, {
      "GET /admin/subscriptions": subscriptionList(two, { figures }),
    });
    // Of more than one, the notice reads no page and has nothing to open.
    expect(asked(fetchMock)).toEqual(["GET /admin/subscriptions?status=cancelled&limit=50&offset=0"]);
    const notice = wrapper!.get(".alert-warning");
    expect(notice.text()).toBe(
      "2 subscriptions are cancelled. Their customers cancelled them in the portal. Each runs to the end of the period already invoiced, then ends, the first on December 31, 2026.",
    );
    expect(notice.find("a").exists()).toBe(false);
    wrapper!.unmount();
    fetchMock.mockReset();
    await open("/subscriptions", sender, { "GET /admin/subscriptions": subscriptionList(two, { figures }) });
    expect(wrapper!.find(".alert-warning").exists()).toBe(false);
    expect(tiles()[0]).toEqual(["Monthly recurring", "$400.00", "2 active · 2 cancelled, ending Dec 31", "+ €260.00"]);
  });

  it("keeps the Cancelled tab's notice to that tab, whenever the one cancelled is read", async () => {
    let one: (r: Response) => void = () => {};
    const at = new Date(2026, 11, 5, 14, 12).toISOString();
    const cancelled = { at, by: "Dana Whitlock", reason: "", ends_on: "2026-12-31" };
    const lone = listed(12, { status: "active", next_run_on: null, cancelled });
    const figures = { ...five.figures, cancelled: 1, cancelled_ends: "2026-12-31" };
    const router = await open("/subscriptions?status=cancelled", sender, {
      "GET /admin/subscriptions": subscriptionList([lone], { figures }),
      "GET /admin/subscriptions/12": () => new Promise<Response>((resolve) => (one = resolve)),
    });
    expect(wrapper!.get(".alert-warning").text()).toContain("Harbor & Pine Dental");
    await router.push("/subscriptions");
    await flushPromises();
    one(json(subscription({ id: 12, cancelled, owed: { number: "INV-1", payable: 100, due_on: "2026-12-16" } })));
    await flushPromises();
    expect(wrapper!.find(".alert-warning").exists()).toBe(false);
    expect(tiles()[0]![0]).toBe("Monthly recurring");
    // Back on it, what the one leaves owed is read again.
    await router.push("/subscriptions?status=cancelled");
    await flushPromises();
    expect(asked(fetchMock).at(-1)).toBe("GET /admin/subscriptions/12");
    expect(wrapper!.get(".alert-warning").text()).not.toContain("INV-1");
  });

  it("has no New subscription for a role that may not send invoices", async () => {
    await open("/subscriptions", viewer);
    expect(wrapper!.find(".bc-head .bc-acts a").exists()).toBe(false);
    expect(rows()).toHaveLength(5);
  });

  it("opens a subscription from anywhere on its row", async () => {
    const router = await open();
    await wrapper!.findAll("tbody tr")[2]!.findAll("td")[3]!.trigger("click");
    await flushPromises();
    expect(router.currentRoute.value.fullPath).toBe("/subscriptions/7");
  });

  it("opens one once from the customer's name in its row, which is a link of its own", async () => {
    const router = await open();
    const push = vi.spyOn(router, "push");
    await wrapper!.findAll("tbody tr")[2]!.get("a").trigger("click");
    await flushPromises();
    expect(router.currentRoute.value.fullPath).toBe("/subscriptions/7");
    expect(push).toHaveBeenCalledTimes(1);
  });

  it("lists a tab's own, keeping the search, and sorts as chosen, the next to run first unless one is", async () => {
    const router = await open("/subscriptions?status=active&q=hosting", sender, {
      "GET /admin/subscriptions": subscriptionList([kestrel, alpine], {
        counts: { all: 3, active: 2, scheduled: 1, paused: 0, ended: 0, cancelled: 0, failing: 0 },
      }),
    });
    expect(asked(fetchMock)).toEqual(["GET /admin/subscriptions?status=active&q=hosting&limit=50&offset=0"]);
    expect(tabs()[1]!.attributes("aria-current")).toBe("page");
    expect(tabs()[0]!.attributes("aria-current")).toBeUndefined();
    expect(tabs()[0]!.attributes("href")).toBe("/subscriptions?q=hosting");
    expect(tabs()[3]!.attributes("href")).toBe("/subscriptions?q=hosting&status=paused");
    expect(find().element.value).toBe("hosting");
    expect(foot().text()).toBe("2 subscriptions with “hosting”");

    await sort().setValue("largest");
    await flushPromises();
    expect(router.currentRoute.value.query).toEqual({ status: "active", q: "hosting", sort: "largest" });
    expect(asked(fetchMock).at(-1)).toBe(
      "GET /admin/subscriptions?status=active&q=hosting&sort=largest&limit=50&offset=0",
    );
    expect(sort().element.value).toBe("largest");
    await sort().setValue("next");
    await flushPromises();
    expect(router.currentRoute.value.query).toEqual({ status: "active", q: "hosting" });
    // A status or an order it does not know is every one, the next to run first.
    await router.push("/subscriptions?status=retired&sort=oldest");
    await flushPromises();
    expect(asked(fetchMock).at(-1)).toBe(`GET ${LIST}`);
    expect(tabs()[0]!.attributes("aria-current")).toBe("page");
    expect(sort().element.value).toBe("next");
  });

  it("puts the words typed in the address a moment after typing stops, and back in the box from the address", async () => {
    const router = await open();
    vi.useFakeTimers();
    await find().setValue(" care ");
    await vi.advanceTimersByTimeAsync(249);
    expect(router.currentRoute.value.query.q).toBeUndefined();
    await vi.advanceTimersByTimeAsync(1);
    await flushPromises();
    expect(router.currentRoute.value.query).toEqual({ q: "care" });
    expect(asked(fetchMock).at(-1)).toBe("GET /admin/subscriptions?q=care&limit=50&offset=0");
    // The box keeps what was typed, spaces and all, rather than the words the address took from it.
    expect(find().element.value).toBe(" care ");
    await find().setValue("");
    await vi.advanceTimersByTimeAsync(250);
    await flushPromises();
    expect(router.currentRoute.value.query).toEqual({});
    await router.push("/subscriptions?q=backups");
    await flushPromises();
    expect(find().element.value).toBe("backups");
  });

  it("says what a subscription is while there is none, with a way to make one for a role that may", async () => {
    const none = subscriptionList([]);
    await open("/subscriptions", sender, { "GET /admin/subscriptions": none });
    expect(wrapper!.find(".bc-tabs").exists()).toBe(false);
    expect(wrapper!.find(".bc-kpi").exists()).toBe(false);
    expect(wrapper!.find(".bc-sub").exists()).toBe(false);
    expect(wrapper!.find(".bc-head .bc-acts").exists()).toBe(false);
    expect(wrapper!.get(".bc-empty-title").text()).toBe("No subscriptions yet");
    expect(wrapper!.get(".bc-empty p").text()).toBe(
      "A subscription issues an invoice on a schedule, and charges the customer's saved card, bank account or PayPal account when autopay is on for them.",
    );
    expect(wrapper!.findAll(".bc-empty a").map((a) => [a.text(), a.attributes("href")])).toEqual([
      ["New subscription", "/subscriptions/new"],
    ]);
    wrapper!.unmount();
    await open("/subscriptions", viewer, { "GET /admin/subscriptions": none });
    expect(wrapper!.get(".bc-empty-title").text()).toBe("No subscriptions yet");
    expect(wrapper!.find(".bc-empty a").exists()).toBe(false);
  });

  it("offers an Admin the import from another system beside New subscription while there is none", async () => {
    await open(
      "/subscriptions",
      { ...sender, role: "admin", permissions: [...sender.permissions, "settings.server"] },
      {
        "GET /admin/subscriptions": subscriptionList([]),
      },
    );
    expect(wrapper!.findAll(".bc-empty a").map((a) => [a.text(), a.attributes("href")])).toEqual([
      ["New subscription", "/subscriptions/new"],
      ["Import from another system", "/settings/data/import"],
    ]);
    expect(wrapper!.get("a[href='/settings/data/import']").classes()).toContain("btn-outline-secondary");
  });

  it("offers the import alone to a role that may import and may not send invoices", async () => {
    await open(
      "/subscriptions",
      { ...viewer, permissions: [...viewer.permissions, "settings.server"] },
      { "GET /admin/subscriptions": subscriptionList([]) },
    );
    expect(wrapper!.findAll(".bc-empty a").map((a) => a.text())).toEqual(["Import from another system"]);
  });

  it("says nothing matched a search, and that none is to come while nothing runs next", async () => {
    await open("/subscriptions?q=nothing", sender, {
      "GET /admin/subscriptions": subscriptionList([], {
        counts: { all: 0, active: 0, scheduled: 0, paused: 0, ended: 0, cancelled: 0, failing: 0 },
        figures: {
          currency: "USD",
          monthly: 0,
          active: 0,
          others: [],
          autopay_count: 0,
          autopay_monthly: 0,
          autopay_others: [],
          next: null,
          cancelled: 0,
          cancelled_ends: null,
          failing: 0,
          soonest: null,
        },
      }),
    });
    // A search that matched nothing is not a business without subscriptions.
    expect(wrapper!.find(".bc-empty").exists()).toBe(false);
    expect(wrapper!.get("tbody").text()).toBe("No subscriptions match.");
    expect(tiles()).toEqual([
      ["Monthly recurring", "$0.00", "0 active"],
      ["Collected by autopay", "$0.00", "0% of the money · 0 of the 0"],
      ["Next run", "—", "None to come"],
      ["Failing", "0", "None failing"],
    ]);
    expect(foot().text()).toBe("0 subscriptions with “nothing”");
  });

  it("pages through a long list, and starts a new tab at its first page, read once", async () => {
    const router = await open("/subscriptions", sender, {
      "GET /admin/subscriptions": subscriptionList([kestrel], { total: 120 }),
    });
    // The pager says which of them are shown.
    expect(foot().get("span").text()).toBe("50 of 120 subscriptions");
    await wrapper!.get('button[aria-label="Next page"]').trigger("click");
    await flushPromises();
    expect(asked(fetchMock).at(-1)).toBe("GET /admin/subscriptions?limit=50&offset=50");
    const before = asked(fetchMock).length;
    await router.push("/subscriptions?status=paused");
    await flushPromises();
    expect(asked(fetchMock).slice(before)).toEqual(["GET /admin/subscriptions?status=paused&limit=50&offset=0"]);
  });

  it("says when the list could not be read", async () => {
    await open("/subscriptions", sender, {
      "GET /admin/subscriptions": () => json({ error: "internal error", code: "internal_error" }, 500),
    });
    expect(wrapper!.get(".alert-danger").text()).toBe("Something went wrong on the server. Try again in a moment.");
    expect(wrapper!.find(".bc-sub").exists()).toBe(false);
    expect(tabs().map((a) => a.text())).toEqual([
      "All",
      "Active",
      "Scheduled",
      "Paused",
      "Cancelled",
      "Ended",
      "Failing",
    ]);
    expect(wrapper!.find(".bc-kpi").exists()).toBe(false);
    expect(wrapper!.find("table").exists()).toBe(false);
  });
});

describe("Subscriptions by autopay", () => {
  const autopay = () => wrapper!.findAll<HTMLSelectElement>(".bc-filters select")[0]!;
  const chips = () => wrapper!.findAll("tbody [data-test=autopay]").map((td) => td.find(".badge"));

  it("chips the method autopay charges, or Paused while it waits, and says when none is charged", async () => {
    await open("/subscriptions", sender, {
      "GET /admin/subscriptions": subscriptionList([
        kestrel,
        listed(9, { charges: { ...charged, method: bankKept } }),
        listed(10, { charges: { ...charged, status: "paused", method: null } }),
        listed(11),
        listed(12, { charges: { ...charged, method: palKept } }),
      ]),
    });
    expect(chips().map((c) => (c.exists() ? [c.text(), c.classes("text-success-emphasis")] : null))).toEqual([
      ["Visa ••4242", true],
      ["Ledyard Bank ••3307", true],
      ["Paused", false],
      null,
      ["PayPal", true],
    ]);
    expect(chips()[0]!.find(".bi-credit-card").exists()).toBe(true);
    expect(chips()[1]!.find(".bi-bank").exists()).toBe(true);
    expect(chips()[2]!.classes()).toContain("text-warning-emphasis");
    expect(chips()[2]!.find(".bi-pause-circle").exists()).toBe(true);
    // A PayPal account is marked with PayPal's mark, as drawn.
    expect(chips()[4]!.find(".bi-paypal").exists()).toBe(true);
  });

  it("lists those autopay charges, or those emailed to pay, as Autopay is chosen, in the address", async () => {
    const router = await open("/subscriptions?autopay=charged");
    expect(asked(fetchMock)).toEqual(["GET /admin/subscriptions?autopay=charged&limit=50&offset=0"]);
    expect(
      autopay()
        .findAll("option")
        .map((o) => o.text()),
    ).toEqual(["Charged or emailed", "Charged by autopay", "Emailed to pay"]);
    expect(autopay().attributes("aria-label")).toBe("Autopay");
    expect(autopay().element.value).toBe("charged");
    await autopay().setValue("emailed");
    await flushPromises();
    expect(router.currentRoute.value.query.autopay).toBe("emailed");
    expect(asked(fetchMock).at(-1)).toBe("GET /admin/subscriptions?autopay=emailed&limit=50&offset=0");
    // The tabs keep it.
    expect(tabs()[1]!.attributes("href")).toBe("/subscriptions?autopay=emailed&status=active");
    await autopay().setValue("");
    await flushPromises();
    expect(router.currentRoute.value.query.autopay).toBeUndefined();
    expect(asked(fetchMock).at(-1)).toBe(`GET ${LIST}`);
    // One it does not know lists both.
    await router.push("/subscriptions?autopay=sometimes");
    await flushPromises();
    expect(autopay().element.value).toBe("");
  });
});

describe("Subscriptions autopay is failing for", () => {
  const charging: Charges = { status: "on", method: visaKept, charge_on: "issued", fixed: false };
  const atlas = listed(21, {
    status: "active",
    customer: { slug: "atlas-fitness", name: "Atlas Fitness" },
    name: "Managed IT",
    charges: charging,
    retrying: { invoice: "INV-2026-0412", issued_on: "2026-12-01", tries: 2, next: "2026-12-15", then: "2026-12-22" },
  });
  const failing = subscriptionList([atlas], {
    counts: { all: 1, active: 1, scheduled: 0, paused: 0, ended: 0, cancelled: 0, failing: 1 },
  });
  failing.figures.failing = 1;
  failing.figures.soonest = { customer: "Atlas Fitness", ...atlas.retrying! };
  const tries = {
    invoice: "INV-2026-0412",
    customer: { slug: "atlas-fitness", name: "Atlas Fitness" },
    state: "retrying",
    on: "2026-12-01",
    next: "2026-12-15",
    of: 4,
    tries: [1, 2].map((n) => ({
      attempt: n,
      at: `2026-12-0${n === 1 ? 1 : 4}T12:01:00Z`,
      status: "failed",
      amount: 128_780,
      fee: 3_780,
      currency: "USD",
      method: "card",
      card: "visa",
      bank: "",
      last4: "4242",
      code: "insufficient_funds",
      reason: "Your card has insufficient funds.",
      by: "",
      payment: "",
    })),
    contact: "Ana Lopez",
    asked: true,
    after_last: "keep_due",
  };

  it("counts them on the Failing figure and tab, and lists them there as retrying under a notice of the next", async () => {
    await open("/subscriptions", sender, { "GET /admin/subscriptions": failing });
    expect(tiles().at(-1)).toEqual(["Failing", "1", "Atlas Fitness · next try Dec 15"]);
    expect(wrapper!.find(".bc-kpi.danger").exists()).toBe(true);
    expect(rows()[0]!.at(-1)).toBe("RetryingNext try Dec 15");
    expect(wrapper!.get('[data-test="autopay"] .badge').classes()).toContain("bg-danger-subtle");

    await open("/subscriptions?failing=1", sender, {
      "GET /admin/subscriptions": failing,
      "GET /admin/payments/tries/INV-2026-0412": tries,
    });
    expect(asked(fetchMock).slice(-2)).toEqual([
      "GET /admin/subscriptions?failing=1&limit=50&offset=0",
      "GET /admin/payments/tries/INV-2026-0412",
    ]);
    expect(tabs().at(-1)!.attributes("aria-current")).toBe("page");
    expect(wrapper!.find(".bc-kpi").exists()).toBe(false);
    const notice = wrapper!.get('[data-test="failing-notice"]');
    expect(notice.text()).toContain(
      "Atlas Fitness's Dec 1 invoice was declined twice: Your card has insufficient funds. BillCycle tries again on",
    );
    expect(notice.text()).toContain("then on Dec 22; Ana Lopez has been asked to update the card.");
    expect(notice.get("a").attributes("href")).toBe("/subscriptions/21");
  });

  it("names the customer where their contact has no name, and leads to the invoice while its subscription is on another page", async () => {
    const router = await open("/subscriptions?failing=1", sender, {
      "GET /admin/subscriptions": subscriptionList([kestrel], {
        counts: failing.counts,
        figures: failing.figures,
        total: 51,
      }),
      "GET /admin/payments/tries/INV-2026-0412": { ...tries, contact: "" },
    });
    const notice = wrapper!.get('[data-test="failing-notice"]');
    expect(notice.text()).toContain("then on Dec 22; Atlas Fitness has been asked to update the card.");
    expect(notice.get("a").attributes("href")).toBe("/invoices/INV-2026-0412");
    // Another tab has the figures in the notice's place.
    await router.push("/subscriptions");
    await flushPromises();
    expect(wrapper!.find('[data-test="failing-notice"]').exists()).toBe(false);
    expect(tiles().at(-1)![0]).toBe("Failing");
  });

  it("opens Activity on the subscriptions with Run log, for a role that may read it", async () => {
    await open("/subscriptions", { ...sender, permissions: [...sender.permissions, "records.read"] });
    const log = wrapper!.get('[data-test="run-log"]');
    expect([log.text(), log.attributes("href")]).toEqual(["Run log", "/activity?what=subscriptions"]);
    expect(log.find(".bi-clock-history").exists()).toBe(true);
    await open("/subscriptions", sender);
    expect(wrapper!.find('[data-test="run-log"]').exists()).toBe(false);
  });
});
