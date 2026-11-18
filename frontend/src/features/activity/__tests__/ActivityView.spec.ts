// SPDX-License-Identifier: Apache-2.0
import { flushPromises, mount, type VueWrapper } from "@vue/test-utils";
import { afterEach, beforeEach, describe, expect, it, vi } from "vitest";
import { createMemoryHistory, createRouter, type Router } from "vue-router";

import { held } from "@/__tests__/answer";
import { json, sam } from "@/__tests__/staff";
import BasePager from "@/components/BasePager.vue";
import ActivityView from "@/features/activity/ActivityView.vue";
import type { Choices, Entry, EntryPage } from "@/features/activity/api";
import { useAdminSessionStore, type Staff } from "@/stores/adminSession";
import { setBusinessZone } from "@/utils/dates";

import { at, byJuniper, bySystem, entry, harbor } from "./entries";

// The tests run at 5 PM on Dec 7 wherever they run, so that the days and times read the same in every time zone: today
// and yesterday, and Dec 2 before them. Bootstrap's panel opens and closes on the same clock, a few moments at a time.
const NOW = new Date(2026, 11, 7, 17, 0);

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
});

// The trail, newest first, as the server lists it: two entries today, one yesterday, and two on Dec 2.
const settingsChanged = entry(5, "settings.changed", {
  occurred_at: at(7, 16, 10),
  actor_name: "Alex Rivera",
  actor_username: "arivera",
  actor_role: "billing",
  details: {
    section: "general",
    changes: [
      { setting: "time_zone", before: "UTC", after: "America/New_York" },
      { setting: "date_format", before: "month_day_year", after: "day_month_year" },
    ],
  },
});
const signedIn = entry(4, "staff.signed_in", { details: { temporary: true } });
const locked = entry(3, "staff.locked", {
  ...bySystem,
  occurred_at: at(6, 16, 5),
  ip_address: "203.0.113.9",
  details: { name: "Lee Chen", until: at(6, 16, 20) },
});
const added = entry(2, "customers.added", {
  occurred_at: at(2, 9, 12),
  details: { name: harbor.name },
  customer: harbor,
});
const viewed = entry(1, "portal.signed_in", { ...byJuniper, occurred_at: at(2, 9, 0), ip_address: "" });
const trail = [settingsChanged, signedIn, locked, added, viewed];

const page = (items: Entry[], more: Partial<EntryPage> = {}): EntryPage => ({
  items,
  total: items.length,
  limit: 50,
  offset: 0,
  ...more,
});
const everyone: Choices = {
  people: [
    { username: "arivera", name: "Alex Rivera" },
    { username: "sortiz", name: "Sam Ortiz" },
  ],
  billcycle: true,
  customers: true,
  areas: ["sign_ins", "settings", "customers"],
};

// serve answers the page's calls as the server would: the list with list (or what list makes of the call's query), the
// filters' choices, and each entry by its id.
function serve(
  list: EntryPage | ((query: URLSearchParams) => EntryPage),
  choices: Choices = everyone,
  byId: Record<number, Entry> = {},
) {
  fetchMock.mockImplementation(async (input) => {
    const url = new URL(String(input), "http://billcycle.test");
    if (url.pathname === "/api/v1/admin/activity/choices") {
      return json(choices);
    }
    const id = /^\/api\/v1\/admin\/activity\/(\d+)$/.exec(url.pathname)?.[1];
    if (id === undefined) {
      return json(typeof list === "function" ? list(url.searchParams) : list);
    }
    const found = byId[Number(id)];
    return found ? json(found) : json({ error: "There is no such entry.", code: "not_found" }, 404);
  });
}

// lists are the queries the page has listed the trail with, in order.
const lists = () =>
  fetchMock.mock.calls
    .map(([input]) => new URL(String(input), "http://billcycle.test"))
    .filter((url) => url.pathname === "/api/v1/admin/activity")
    .map((url) => Object.fromEntries(url.searchParams));
// start is when the day began that was days before today, as the When filter asks for it: the last 30 days are today and
// the 29 before it.
const start = (days: number) => new Date(2026, 11, 7 - days).toISOString();

const reader: Staff = { ...sam, permissions: ["records.read", "customers.read", "settings.read"] };
const Blank = { template: "<p>page</p>" };

async function open(path = "/activity", me: Staff = reader) {
  useAdminSessionStore().me = me;
  router = createRouter({
    history: createMemoryHistory(),
    routes: [
      { path: "/activity", name: "admin-activity", component: ActivityView },
      { path: "/customers/:slug", name: "admin-customer", component: Blank },
      { path: "/settings/general", name: "admin-settings-general", component: Blank },
      { path: "/settings/mail", name: "admin-settings-mail", component: Blank },
      { path: "/settings/team", name: "admin-settings-team", component: Blank },
    ],
  });
  await router.push(path);
  wrapper = mount({ template: "<RouterView />" }, { global: { plugins: [router] } });
  await flushPromises();
  return wrapper;
}

// days are the list's day headings; entries the entries as they read: the time, who acted by their picture, the line,
// the line under it, and the chip.
const days = (w: VueWrapper) => w.findAll(".list-group-item.bg-body-tertiary").map((d) => d.text());
function entries(w: VueWrapper): string[][] {
  return w.findAll(".list-group-item-action").map((row) => {
    const sys = row.find(".bc-work-sys .bc-logo svg");
    const picture = sys.exists() ? "logo" : row.find(".bc-av, .bc-org").text();
    const lines = row.findAll(".flex-grow-1 > div");
    return [
      row.get(".bc-work-time").text(),
      picture,
      lines[0]!.text(),
      lines[1]?.text() ?? "",
      row.get(".badge").text(),
    ];
  });
}

const options = (w: VueWrapper, label: string) =>
  w
    .get(`select[aria-label="${label}"]`)
    .findAll("option")
    .map((o) => o.text());
const chosen = (w: VueWrapper, label: string) =>
  w.get<HTMLSelectElement>(`select[aria-label="${label}"]`).element.value;
const matched = (w: VueWrapper) => w.find("p.small.text-body-secondary.mb-2");
const clear = (w: VueWrapper) => w.findAll(".bc-filters a").find((a) => a.text() === "Clear");

// The panel is put at the end of the page, outside the view, as Bootstrap's are.
function panel(): HTMLElement {
  const found = document.querySelector<HTMLElement>(".bc-panel");
  if (!found) {
    throw new Error("no panel");
  }
  return found;
}
const panelTitle = () => panel().querySelector(".offcanvas-title")!.textContent!.trim();
// facts are the panel's list, as pairs of what is said and what it says, without the pictures beside a name.
const facts = () =>
  [...panel().querySelectorAll("dl > dt")].map((dt) => {
    const dd = dt.nextElementSibling!.cloneNode(true) as HTMLElement;
    dd.querySelectorAll(".bc-av, .bc-org, .bc-work-sys").forEach((picture) => picture.remove());
    return [dt.textContent!.trim(), dd.textContent!.replace(/\s+/g, " ").trim()];
  });
const change = () =>
  [...panel().querySelectorAll("table tr")].map((tr) =>
    [...tr.querySelectorAll("th, td")].map((cell) => cell.textContent!.trim()),
  );

describe("Activity", () => {
  it("lists the trail by day, newest first: who did what, and the area it is in", async () => {
    serve(page(trail));
    const w = await open();
    expect(lists()).toEqual([{ since: start(29), limit: "50", offset: "0" }]);
    expect(w.get("h1").text()).toBe("Activity");
    expect(w.get(".bc-head .bc-sub").text()).toBe("Who did what, staff and BillCycle itself, newest first");
    expect(w.get(".bc-head .bc-acts button").text()).toBe("Export CSV");
    expect(days(w)).toEqual(["Today", "Yesterday", "Wednesday, Dec 2"]);
    expect(entries(w)).toEqual([
      ["4:10 PM", "AR", "Alex Rivera changed the time zone and date format", "Settings › General", "Settings"],
      ["2:05 PM", "SO", "Sam Ortiz signed in", "With a temporary password", "Sign-ins"],
      ["4:05 PM", "logo", "BillCycle locked Lee Chen’s account", "Until 4:20 PM", "Sign-ins"],
      ["9:12 AM", "SO", "Sam Ortiz added Harbor & Pine Dental", "", "Customers"],
      ["9:00 AM", "JR", "Juniper Ridge Veterinary did portal.signed_in", "", "Other"],
    ]);
    // Who acted is in bold, and what they did is the link to what it is about, for the keyboard.
    const first = w.findAll(".list-group-item-action")[0]!;
    expect(first.get("b").text()).toBe("Alex Rivera");
    expect(first.get("a").attributes("href")).toBe("/activity?entry=5");
    expect(w.findAll(".list-group-item-action")[3]!.get("a").attributes("href")).toBe("/customers/harbor-pine-dental");
    expect(w.findAll(".list-group-item-action .badge")[0]!.element.parentElement!.classList).toContain("d-sm-inline");
    expect(matched(w).exists()).toBe(false);
    expect(clear(w)).toBeUndefined();
    expect(w.find(".pagination").exists()).toBe(false);
    expect(w.find(".alert").exists()).toBe(false);
  });

  it("offers only who has acted and the areas with entries, and When from the last 30 days", async () => {
    serve(page(trail));
    const w = await open();
    expect(options(w, "Who")).toEqual(["Anyone", "Alex Rivera", "Sam Ortiz", "BillCycle", "Customers"]);
    expect(options(w, "What")).toEqual(["Everything", "Sign-ins", "Settings", "Customers"]);
    expect(options(w, "When")).toEqual(["Last 7 days", "Last 30 days", "This year", "Any time"]);
    expect([chosen(w, "Who"), chosen(w, "What"), chosen(w, "When")]).toEqual(["", "", "last30"]);
    wrapper!.unmount();

    serve(page([signedIn]), {
      people: [{ username: "sortiz", name: "Sam Ortiz" }],
      billcycle: false,
      customers: false,
      areas: ["sign_ins"],
    });
    const only = await open();
    expect(options(only, "Who")).toEqual(["Anyone", "Sam Ortiz"]);
    expect(options(only, "What")).toEqual(["Everything", "Sign-ins"]);
    wrapper!.unmount();

    // Autopay is offered apart from the payments it makes, after the subscriptions it pays, as drawn.
    serve(page([signedIn]), {
      people: [],
      billcycle: true,
      customers: false,
      areas: ["payments", "subscriptions", "autopay"],
    });
    const money = await open();
    expect(options(money, "What")).toEqual(["Everything", "Payments", "Subscriptions", "Autopay"]);
  });

  it("filters by who in the page's address, says what it found, and clears", async () => {
    serve((query) => page(query.get("who") === "sortiz" ? [signedIn, added] : trail));
    const w = await open();
    await w.get('select[aria-label="Who"]').setValue("sortiz");
    await flushPromises();
    expect(router.currentRoute.value.fullPath).toBe("/activity?who=sortiz");
    expect(lists().at(-1)).toEqual({ who: "sortiz", since: start(29), limit: "50", offset: "0" });
    expect(matched(w).text()).toBe("2 entries by Sam Ortiz in the last 30 days");
    expect(entries(w).map((e) => e[2])).toEqual(["Sam Ortiz signed in", "Sam Ortiz added Harbor & Pine Dental"]);

    await clear(w)!.trigger("click");
    await flushPromises();
    expect(router.currentRoute.value.fullPath).toBe("/activity");
    expect(lists().at(-1)).toEqual({ since: start(29), limit: "50", offset: "0" });
    expect(matched(w).exists()).toBe(false);
    expect(chosen(w, "Who")).toBe("");
  });

  it("searches a moment after typing stops, and empties the search when the address does", async () => {
    serve(page([added]));
    const w = await open();
    const search = () => w.get<HTMLInputElement>('input[type="search"]');
    await search().setValue("har");
    vi.advanceTimersByTime(100);
    await search().setValue("  harbor ");
    vi.advanceTimersByTime(249);
    await flushPromises();
    expect(lists()).toHaveLength(1);
    vi.advanceTimersByTime(1);
    await flushPromises();
    expect(router.currentRoute.value.fullPath).toBe("/activity?q=harbor");
    expect(lists().at(-1)).toEqual({ q: "harbor", since: start(29), limit: "50", offset: "0" });
    expect(matched(w).text()).toBe("1 entry with “harbor” in the last 30 days");
    expect(search().element.value).toBe("  harbor ");

    await clear(w)!.trigger("click");
    await flushPromises();
    expect(search().element.value).toBe("");
    vi.advanceTimersByTime(250);
    await flushPromises();
    expect(router.currentRoute.value.fullPath).toBe("/activity");

    await router.push("/activity?q=lock");
    await flushPromises();
    expect(search().element.value).toBe("lock");
  });

  it("filters by area and by how far back, keeping the last 30 days out of the address", async () => {
    serve(page(trail));
    const w = await open();
    await w.get('select[aria-label="What"]').setValue("settings");
    await flushPromises();
    expect(router.currentRoute.value.fullPath).toBe("/activity?what=settings");
    expect(lists().at(-1)).toEqual({ area: "settings", since: start(29), limit: "50", offset: "0" });

    await w.get('select[aria-label="When"]').setValue("last7");
    await flushPromises();
    expect(router.currentRoute.value.query).toEqual({ what: "settings", when: "last7" });
    expect(lists().at(-1)).toEqual({ area: "settings", since: start(6), limit: "50", offset: "0" });
    await w.get('select[aria-label="When"]').setValue("thisYear");
    await flushPromises();
    expect(lists().at(-1)!.since).toBe(new Date(2026, 0, 1).toISOString());
    await w.get('select[aria-label="When"]').setValue("any");
    await flushPromises();
    expect(lists().at(-1)).toEqual({ area: "settings", limit: "50", offset: "0" });
    await w.get('select[aria-label="When"]').setValue("last30");
    await flushPromises();
    expect(router.currentRoute.value.fullPath).toBe("/activity?what=settings");
    expect(lists()).toHaveLength(6);
  });

  it("asks for whole days where the business is, and heads and times the list by them, once it knows its zone", async () => {
    // Half past four in the afternoon of the 8th in Auckland.
    vi.setSystemTime(new Date("2026-12-08T03:30:00Z"));
    const said = (id: number, occurred_at: string) => entry(id, "staff.signed_in", { occurred_at });
    serve(page([said(3, "2026-12-07T11:00:00Z"), said(2, "2026-12-07T10:59:00Z"), said(1, "2025-12-31T10:00:00Z")]));
    const w = await open();
    setBusinessZone("Pacific/Auckland");
    await flushPromises();
    expect(lists().at(-1)).toEqual({ since: "2026-11-08T11:00:00.000Z", limit: "50", offset: "0" });
    expect(days(w)).toEqual(["Today", "Yesterday", "Wednesday, Dec 31, 2025"]);
    expect(entries(w).map((e) => e[0])).toEqual(["12:00 AM", "11:59 PM", "11:00 PM"]);
    await w.get('select[aria-label="When"]').setValue("last7");
    await flushPromises();
    expect(lists().at(-1)!.since).toBe("2026-12-01T11:00:00.000Z");
    await w.get('select[aria-label="When"]').setValue("thisYear");
    await flushPromises();
    expect(lists().at(-1)!.since).toBe("2025-12-31T11:00:00.000Z");

    // Another zone whose days begin at another moment has the list read again; the same one told again does not.
    const read = lists().length;
    setBusinessZone("America/New_York");
    await flushPromises();
    expect(lists().slice(read)).toEqual([{ since: "2026-01-01T05:00:00.000Z", limit: "50", offset: "0" }]);
    expect(days(w)).toEqual(["Today", "Wednesday, Dec 31, 2025"]);
    setBusinessZone("America/New_York");
    await flushPromises();
    expect(lists()).toHaveLength(read + 1);
  });

  it("reads the list once where the business's days are the browser's", async () => {
    serve(page(trail));
    await open();
    setBusinessZone(Intl.DateTimeFormat().resolvedOptions().timeZone);
    await flushPromises();
    expect(lists()).toHaveLength(1);
  });

  it.each([
    ["/activity?who=%40customers&what=sign_ins&q=lock&when=any", "5 entries by customers in sign-ins with “lock”"],
    ["/activity?who=%40billcycle&what=settings&when=thisYear", "5 entries by BillCycle in settings this year"],
    ["/activity?customer=harbor-pine-dental&what=customers&when=any", "5 entries about Harbor & Pine Dental"],
    ["/activity?what=customers", "5 entries about customers in the last 30 days"],
    ["/activity?what=quotes&when=last7", "5 entries about quotes in the last 7 days"],
    ["/activity?what=autopay&when=last7", "5 entries about autopay in the last 7 days"],
    ["/activity?when=any", "5 entries"],
  ])("says what %s found", async (path, words) => {
    serve(page(trail));
    const w = await open(path);
    expect(matched(w).text()).toBe(words);
    expect(clear(w)!.attributes("href")).toBe("/activity");
  });

  it("names a customer it has no entry about by what the address says, and somebody nobody offers by theirs", async () => {
    serve(page([]));
    let w = await open("/activity?customer=gone-co&when=last7");
    expect(matched(w).text()).toBe("0 entries about gone-co in the last 7 days");
    expect(lists().at(-1)).toEqual({ customer: "gone-co", since: start(6), limit: "50", offset: "0" });
    wrapper!.unmount();

    w = await open("/activity?who=kpark&what=billing");
    expect(options(w, "Who").at(-1)).toBe("kpark");
    expect([chosen(w, "Who"), chosen(w, "What")]).toEqual(["kpark", "billing"]);
    expect(options(w, "What").at(-1)).toBe("billing");
    expect(matched(w).text()).toBe("0 entries by kpark in the last 30 days");
  });

  it("says when nothing has happened yet, or nothing matches the filters", async () => {
    serve(page([]), { people: [], billcycle: false, customers: false, areas: [] });
    let w = await open();
    expect(w.get(".bc-empty-title").text()).toBe("Nothing has happened yet");
    expect(w.find(".list-group").exists()).toBe(false);
    wrapper!.unmount();

    serve(page([]));
    w = await open("/activity?when=last7");
    expect(w.find(".bc-empty").exists()).toBe(false);
    expect(w.get(".card p").text()).toBe("Nothing here matches. Try other filters.");
  });

  it("pages through a long trail, and goes back to the first page when a filter changes", async () => {
    serve((query) =>
      page(
        Array.from({ length: 50 }, (_, i) => entry(i + 1, "staff.signed_in")),
        { total: 120, offset: Number(query.get("offset")) },
      ),
    );
    const w = await open();
    const shown = () => w.getComponent(BasePager).get("span").text();
    const next = () => w.get<HTMLButtonElement>('button[aria-label="Next page"]');
    const onPage = () => w.get('.pagination [aria-current="page"]').text();
    expect(shown()).toBe("50 of 120 entries");
    expect(onPage()).toBe("1");
    await next().trigger("click");
    await flushPromises();
    expect(lists().at(-1)!.offset).toBe("50");
    expect(shown()).toBe("50 of 120 entries");
    expect(onPage()).toBe("2");

    const asked = lists().length;
    await w.get('select[aria-label="When"]').setValue("any");
    await flushPromises();
    expect(lists()).toHaveLength(asked + 1);
    expect(lists().at(-1)).toEqual({ limit: "50", offset: "0" });
    expect(shown()).toBe("50 of 120 entries");
    expect(onPage()).toBe("1");
  });

  it("says when the trail could not be read", async () => {
    fetchMock.mockRejectedValue(new TypeError("Failed to fetch"));
    const w = await open();
    expect(w.get(".alert-danger").text()).toBe("Couldn't reach the server. Check your connection and try again.");
    expect(w.find(".card").exists()).toBe(false);
    expect(options(w, "Who")).toEqual(["Anyone"]);
  });

  it("opens a change beside the list, with each value before and after, and Back closes it", async () => {
    serve(page(trail));
    const w = await open();
    expect(panel().classList.contains("show")).toBe(false);
    await w.findAll(".list-group-item-action")[0]!.get(".bc-work-time").trigger("click");
    await flushPromises();
    vi.advanceTimersByTime(10);
    expect(router.currentRoute.value.fullPath).toBe("/activity?entry=5");
    expect(panel().classList.contains("show")).toBe(true);
    // The list's own copy is shown, so nothing more is asked.
    expect(fetchMock.mock.calls.some(([input]) => String(input).includes("/activity/5"))).toBe(false);
    expect(panelTitle()).toBe("Changed the time zone and date format");
    expect(facts()).toEqual([
      ["Who", "Alex Rivera · Billing"],
      ["When", "Monday, December 7, 2026, 4:10 PM"],
      ["Where", "Settings › General"],
      ["From", "198.51.100.17"],
    ]);
    expect(panel().querySelector("dd a")!.getAttribute("href")).toBe("/settings/general");
    expect(panel().querySelector("dd .bc-mono")!.textContent).toBe("198.51.100.17");
    expect(change()).toEqual([
      ["Setting", "Before", "After"],
      ["Time zone", "UTC", "Eastern"],
      ["Date format", "Dec 7, 2026", "7 Dec 2026"],
    ]);
    // What the Where row says is not said again under the change.
    expect(panel().querySelector("p.mt-3")).toBeNull();
    expect(panel().querySelector("p.mb-0:last-child")!.textContent!.trim()).toBe(
      "Entries cannot be edited or deleted, by anyone.",
    );

    router.back();
    await flushPromises();
    vi.advanceTimersByTime(10);
    expect(router.currentRoute.value.fullPath).toBe("/activity");
    expect(panel().classList.contains("show")).toBe(false);
  });

  it("opens what BillCycle did, saying what more it recorded, and leads an entry about a customer to their page", async () => {
    serve(page(trail));
    const w = await open();
    await w.findAll(".list-group-item-action")[2]!.trigger("click");
    await flushPromises();
    vi.advanceTimersByTime(10);
    expect(panelTitle()).toBe("Locked Lee Chen’s account");
    expect(facts()).toEqual([
      ["Who", "BillCycle"],
      ["When", "Sunday, December 6, 2026, 4:05 PM"],
      ["From", "203.0.113.9"],
    ]);
    expect(panel().querySelector("table")).toBeNull();
    expect(panel().querySelector("p.mt-3")!.textContent).toBe("Until 4:20 PM");

    router.back();
    await flushPromises();
    vi.advanceTimersByTime(10);
    await w.findAll(".list-group-item-action")[3]!.trigger("click");
    await flushPromises();
    expect(router.currentRoute.value.fullPath).toBe("/customers/harbor-pine-dental");
  });

  it("says under a change to the retry schedule what it did, as drawn", async () => {
    const retries = entry(9, "settings.changed", {
      occurred_at: at(1, 10, 30),
      details: { section: "autopay", changes: [{ setting: "retry_days", before: "3,7", after: "3,7,14" }] },
    });
    serve(page(trail), everyone, { 9: retries });
    await open("/activity?entry=9");
    vi.advanceTimersByTime(10);
    expect(panelTitle()).toBe("Changed the retry schedule");
    expect(change()).toEqual([
      ["Setting", "Before", "After"],
      ["Retry schedule", "3 and 7 days", "3, 7 and 14 days"],
    ]);
    expect(panel().querySelector("p.mt-3")!.textContent).toBe(
      "Autopay now tries 4 times in all. Tries already made stay as they were, and each invoice autopay is retrying " +
        "takes the days left of the new ones, counted from its first try.",
    );
  });

  it("keeps an entry the list has when one read before it was opened comes late", async () => {
    const late = held();
    serve(page(trail));
    const served = fetchMock.getMockImplementation()!;
    fetchMock.mockImplementation((input, init) =>
      String(input).endsWith("/admin/activity/9") ? Promise.resolve(late.answer()) : served(input, init),
    );
    await open("/activity?entry=9");
    await router.push("/activity?entry=5");
    await flushPromises();
    expect(panelTitle()).toBe("Changed the time zone and date format");
    await late.give(entry(9, "staff.signed_in"));
    expect(panelTitle()).toBe("Changed the time zone and date format");
  });

  it("reads an entry the list does not have, says when there is none, and leaves the address when closed", async () => {
    const roleChanged = entry(9, "staff.role_changed", {
      occurred_at: at(1, 10, 30),
      details: { name: "Kim Park", before: "viewer", after: "billing" },
    });
    serve(page(trail), everyone, { 9: roleChanged });
    await open("/activity?entry=9");
    vi.advanceTimersByTime(10);
    expect(fetchMock.mock.calls.some(([input]) => String(input).endsWith("/admin/activity/9"))).toBe(true);
    expect(panelTitle()).toBe("Changed Kim Park’s role from Viewer to Billing");
    expect(facts()).toEqual([
      ["Who", "Sam Ortiz · Admin"],
      ["When", "Tuesday, December 1, 2026, 10:30 AM"],
      ["Where", "Settings › Team"],
      ["From", "198.51.100.17"],
    ]);
    expect(change()).toEqual([
      ["What", "Before", "After"],
      ["Role", "Viewer", "Billing"],
    ]);

    await router.push("/activity?entry=99");
    await flushPromises();
    expect(panelTitle()).toBe("Entry");
    expect(panel().querySelector(".alert-danger")!.textContent).toBe("There is no such entry.");

    panel().querySelector<HTMLButtonElement>(".btn-close")!.click();
    vi.advanceTimersByTime(500);
    await flushPromises();
    expect(router.currentRoute.value.fullPath).toBe("/activity");
  });

  it("says that whoever did it signed in with the directory", async () => {
    const byDirectory = entry(9, "staff.signed_out_elsewhere", { details: { signed_out: 1, via: "directory" } });
    serve(page([byDirectory]), everyone, { 9: byDirectory });
    await open("/activity?entry=9");
    vi.advanceTimersByTime(10);
    expect(facts().find(([fact]) => fact === "From")).toEqual(["From", "198.51.100.17 · signed in with the directory"]);
    expect(panel().querySelector("dd .bc-mono")!.textContent).toBe("198.51.100.17");
  });

  it("shows a secret as replaced, and a person who has left without a role", async () => {
    const secret = entry(8, "settings.changed", {
      actor_username: "",
      actor_role: "",
      details: { section: "mail", changes: [{ setting: "smtp_password", secret: "typed" }] },
    });
    serve(page([secret]), everyone, { 8: secret });
    await open("/activity?entry=8");
    vi.advanceTimersByTime(10);
    expect(facts()[0]).toEqual(["Who", "Sam Ortiz"]);
    expect(change()).toEqual([
      ["Setting", "Before", "After"],
      ["Mail server’s password", "A new one, typed"],
    ]);
    expect(panel().querySelector("td[colspan='2']")).not.toBeNull();
  });

  it("names where an entry was done without a link for somebody who may not open it, and one made on the server", async () => {
    const fromServer = entry(7, "staff.temporary_password_set", {
      ...bySystem,
      ip_address: "",
      details: { name: "Lee Chen", signed_out: 1, via: "command_line" },
    });
    serve(page([settingsChanged, fromServer]), everyone, { 5: settingsChanged });
    await open("/activity?entry=5", { ...sam, permissions: ["records.read"] });
    vi.advanceTimersByTime(10);
    expect(facts()[2]).toEqual(["Where", "Settings › General"]);
    expect(panel().querySelector("dd a")).toBeNull();

    await router.push("/activity?entry=7");
    await flushPromises();
    expect(facts()).toEqual([
      ["Who", "BillCycle"],
      ["When", "Monday, December 7, 2026, 2:05 PM"],
      ["From", "On the server"],
    ]);
    expect(panel().querySelector(".bc-mono")).toBeNull();
    expect(panel().querySelector("p.mt-3")!.textContent).toBe("Signed out of one other place · On the server");
  });
});

describe("Activity's CSV", () => {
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
          return "blob:activity";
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
  afterEach(() => {
    vi.restoreAllMocks();
  });
  const lines = async () => (await saved!.text).split("\r\n");

  it("gives every entry the filters choose, in the page's words, read 500 at a time and each once", async () => {
    const many = Array.from({ length: 500 }, (_, i) => entry(1000 - i, "staff.signed_in"));
    serve((query) => {
      if (query.get("limit") !== "500") {
        return page(trail);
      }
      return query.get("offset") === "0"
        ? page(many, { total: 502, limit: 500 })
        : page([many[499]!, { ...settingsChanged, actor_name: "=HYPERLINK(1)" }], {
            total: 502,
            limit: 500,
            offset: 500,
          });
    });
    const w = await open("/activity?who=sortiz&when=thisYear");
    await w.get(".bc-head .bc-acts button").trigger("click");
    await flushPromises();
    const exports = lists().filter((q) => q.limit === "500");
    expect(exports).toEqual([
      { who: "sortiz", since: new Date(2026, 0, 1).toISOString(), limit: "500", offset: "0" },
      { who: "sortiz", since: new Date(2026, 0, 1).toISOString(), limit: "500", offset: "500" },
    ]);
    expect(saved!.name).toBe("activity-2026-12-07.csv");
    const got = await lines();
    expect(got[0]).toBe('\uFEFF"Day","Time","Who","What","Detail","Area","From"');
    expect(got[1]).toBe('"2026-12-07","14:05","Sam Ortiz","Signed in","","Sign-ins","198.51.100.17"');
    expect(got).toHaveLength(1 + 501 + 1);
    expect(got[501]).toBe(
      `"2026-12-07","16:10","'=HYPERLINK(1)","Changed the time zone and date format","Settings › General","Settings","198.51.100.17"`,
    );
    expect(got.at(-1)).toBe("");
    expect(w.find(".alert").exists()).toBe(false);
  });

  it("gives each entry's day and time where the business is, in a file named by the day it is there", async () => {
    vi.setSystemTime(new Date("2026-12-08T03:30:00Z"));
    setBusinessZone("Asia/Kolkata");
    serve(page([entry(1, "staff.signed_in", { occurred_at: "2026-12-07T20:05:00Z" })]));
    const w = await open();
    await w.get(".bc-head .bc-acts button").trigger("click");
    await flushPromises();
    expect(saved!.name).toBe("activity-2026-12-08.csv");
    expect((await lines())[1]).toBe('"2026-12-08","01:35","Sam Ortiz","Signed in","","Sign-ins","198.51.100.17"');
  });

  it("gives them in the zone that whoever saves the file chose to see times in", async () => {
    vi.setSystemTime(new Date("2026-12-08T03:30:00Z"));
    setBusinessZone("America/New_York");
    serve(page([entry(1, "staff.signed_in", { occurred_at: "2026-12-07T20:05:00Z" })]));
    const w = await open("/activity", { ...reader, time_zone: "Asia/Kolkata" });
    expect(days(w)).toEqual(["Today"]);
    await w.get(".bc-head .bc-acts button").trigger("click");
    await flushPromises();
    expect(saved!.name).toBe("activity-2026-12-08.csv");
    expect((await lines())[1]).toBe('"2026-12-08","01:35","Sam Ortiz","Signed in","","Sign-ins","198.51.100.17"');
  });

  it("gives just the heading for a trail the filters find nothing in", async () => {
    serve(page([]));
    const w = await open("/activity?when=last7");
    await w.get(".bc-head .bc-acts button").trigger("click");
    await flushPromises();
    expect(await lines()).toEqual(['\uFEFF"Day","Time","Who","What","Detail","Area","From"', ""]);
  });

  it("says when the trail could not be read for it", async () => {
    serve(page(trail));
    const w = await open();
    fetchMock.mockRejectedValue(new TypeError("Failed to fetch"));
    await w.get(".bc-head .bc-acts button").trigger("click");
    await flushPromises();
    expect(saved).toBeNull();
    expect(w.get(".alert-danger").text()).toBe("Couldn't reach the server. Check your connection and try again.");
    expect(w.get<HTMLButtonElement>(".bc-head .bc-acts button").element.disabled).toBe(false);
  });
});
