// SPDX-License-Identifier: Apache-2.0
import { DOMWrapper, flushPromises, mount, type VueWrapper } from "@vue/test-utils";
import { afterEach, beforeEach, describe, expect, it, vi } from "vitest";
import { createMemoryHistory, createRouter, type Router } from "vue-router";

import { answer, asked, sent, type Answers } from "@/__tests__/answer";
import { json, lee as leeStaff, sam } from "@/__tests__/staff";
import TimeView from "@/features/time/TimeView.vue";
import { useAdminSessionStore, type Staff } from "@/stores/adminSession";
import { useTitleStore } from "@/stores/title";
import { useToastsStore } from "@/stores/toasts";

import { DAYS, LAST, choices, day, lee, listed, nothing, office, ready, running, week } from "./time";

const fetchMock = vi.fn<typeof fetch>();
// The page is looked at on the Sunday of the week, at 9:12:16 in the morning, Priya's timer having run since 7:30.
beforeEach(() => {
  vi.stubGlobal("fetch", fetchMock);
  vi.setSystemTime(new Date(2026, 11, 6, 9, 12, 16));
});
let wrapper: VueWrapper | null = null;
afterEach(() => {
  wrapper?.unmount();
  wrapper = null;
  fetchMock.mockReset();
  vi.unstubAllGlobals();
  vi.useRealTimers();
});

// An Admin changes anybody's time; Lee, staff, their own.
const admin: Staff = { ...sam, permissions: ["customers.read", "time.log", "time.edit_others"] };
const staff: Staff = { ...leeStaff, must_choose_password: false, permissions: ["customers.read", "time.log"] };

const Blank = { template: "<p>page</p>" };
const makeRouter = (): Router =>
  createRouter({
    history: createMemoryHistory(),
    routes: [
      { path: "/time", name: "admin-time", component: TimeView },
      { path: "/projects", name: "admin-projects", component: Blank },
      { path: "/projects/:id(\\d+)", name: "admin-project", component: Blank },
      { path: "/invoices/drafts/:id(\\d+)", name: "admin-invoice-draft", component: Blank },
    ],
  });

async function open(at = "/time", answers: Answers = {}, me: Staff = admin): Promise<Router> {
  useAdminSessionStore().me = me;
  answer(fetchMock, {
    "GET /admin/time": week(),
    "GET /admin/time/choices": choices(),
    ...answers,
  });
  const router = makeRouter();
  await router.push(at);
  wrapper = mount({ template: "<RouterView />" }, { global: { plugins: [router] }, attachTo: document.body });
  await flushPromises();
  return router;
}

const text = (w: { text(): string }): string => w.text().replace(/\s+/g, " ").trim();
const head = () => wrapper!.get(".bc-head");
const named = (words: string) =>
  wrapper!.findAll("button, a").find((b) => text(b) === words || b.attributes("aria-label") === words)!;
const toasts = () => useToastsStore().items.map((x) => x.message);
const win = () => new DOMWrapper(document.body.querySelector<HTMLElement>(".modal")!);
const winButton = (words: string) =>
  win()
    .findAll(".modal-footer button")
    .find((b) => text(b) === words)!;
// once is when the window next finishes opening or closing, which Bootstrap takes a moment over and says on the window,
// whence it reaches the page. Ask for it before what opens or closes the window.
async function once(event: "shown.bs.modal" | "hidden.bs.modal"): Promise<void> {
  await new Promise<void>((resolve) => document.addEventListener(event, () => resolve(), { once: true }));
  await flushPromises();
}

// grid is the week as it reads across: the heads, each person's line, and each row's cells, then the totals.
function grid(): string[] {
  const lines: string[] = [];
  let row: string[] = [];
  for (const cell of wrapper!.findAll(".bc-week > div")) {
    if (cell.classes("bc-work-span")) {
      lines.push(text(cell));
      continue;
    }
    row.push(text(cell));
    if (row.length === 9) {
      lines.push(row.join(" | "));
      row = [];
    }
  }
  return lines;
}

describe("Time", () => {
  it("shows the team's week as drawn: the timers running, the week, its hours by project and what is ready", async () => {
    await open();
    expect(asked(fetchMock)).toEqual(["GET /admin/time"]);
    expect(wrapper!.find("h1").text()).toBe("Time");
    expect(head().get(".bc-sub").text()).toBe("Week of Nov 30 – Dec 6, 2026");
    expect(useTitleStore().crumb).toBe("Time");
    expect(useTitleStore().own).toBe("");
    // The arrows go back as far as there is time, and no further on than this week.
    expect(named("Last week").attributes("disabled")).toBeUndefined();
    expect(named("Next week").attributes("disabled")).toBeDefined();
    expect(named("Add time").attributes("href")).toBe("/time?add=1");
    expect(named("Start timer").attributes("disabled")).toBeUndefined();

    const timer = wrapper!.get("[data-test=running]");
    expect(text(timer.get("h2"))).toBe("Running now");
    expect(text(timer.get(".bc-sub"))).toBe(
      "Its time joins the week when it is stopped. Admins and Billing can stop anyone's timer; staff stop their own.",
    );
    expect(text(timer.get(".fw-semibold"))).toBe("Patient portal integration › Patient sign-in and forms");
    expect(timer.get(".fw-semibold a").attributes("href")).toBe("/projects/1");
    expect(text(timer.get(".small"))).toBe("Priya Nair · Insurance card upload · started 7:30 AM · billable");
    expect(timer.get(".bc-av").classes()).toContain("lg");
    expect(timer.get(".bc-timer").text()).toBe("1:42:16");
    expect(timer.get(".bc-timer").attributes("aria-label")).toBe("Running for 1:42:16");
    expect(text(timer.get("button"))).toBe("Stop");

    const theWeek = wrapper!.get("[data-test=week]");
    expect(text(theWeek.get("h2"))).toBe("The week");
    expect(text(theWeek.get(".bc-sub"))).toBe("24.75 h logged · 16.25 h billable (66%)");
    expect(theWeek.findAll(".bc-acts button").map((b) => [text(b), b.attributes("aria-pressed")])).toEqual([
      ["Week", "true"],
      ["Day", "false"],
    ]);
    expect(grid()).toEqual([
      "Project and task | Mon 30 | Tue 1 | Wed 2 | Thu 3 | Fri 4 | Sat 5 | Sun 6 | Total",
      "PNPriya Nair18.5 h · 14 h billable",
      "Patient portal integrationPatient sign-in and forms | 3 | 2.5 | 4 | 1.5 | 3 | · | 1:42 | 14",
      "Moving billing to BillCycleTemplates and branding · not billable | 1 | 1.5 | · | 2 | · | · | · | 4.5",
      "SOSam Ortiz6.25 h · 2.25 h billable",
      "Office move, network and phonesCabling plan and order | · | 1.25 | · | 1 | · | · | · | 2.25",
      "No projectCustomer calls and billing questions · not billable | 1 | 0.5 | 1 | 0.5 | 1 | · | · | 4",
      "Total | 5 | 5.75 | 5 | 5 | 4 | · | · | 24.75",
    ]);
    // Today's column is marked, and the timer runs in today's cell of its row.
    expect(wrapper!.findAll(".bc-week > .today")).toHaveLength(6);
    expect(wrapper!.get(".bc-week .today .bi-stopwatch").element.parentElement!.getAttribute("title")).toBe(
      "Timer running",
    );

    const bars = wrapper!.get("[data-test=by-project]");
    expect(text(bars.get("h2"))).toBe("This week by project");
    expect(bars.findAll(".bc-bar-row").map(text)).toEqual([
      "Patient portal integration14 h",
      "Moving billing to BillCycle4.5 h",
      "No project4 h",
      "Office move, network and phones2.25 h",
    ]);
    expect(bars.findAll(".bc-bar-fill").map((f) => f.attributes("style"))).toEqual([
      "width: 100%; --c: var(--bc-accent);",
      "width: 32.1%; --c: var(--bc-accent-track);",
      "width: 28.6%; --c: var(--bc-accent-track);",
      "width: 16.1%; --c: var(--bc-accent);",
    ]);
    expect(bars.findAll(".bc-legend span").map(text)).toEqual(["Billable", "Not billable"]);

    const ready = wrapper!.get("[data-test=ready]");
    expect(ready.findAll("li").map(text)).toEqual([
      "KLOffice move, network and phonesKestrel Law · 9.25 h not invoiced$1,156.25Open",
      "CLFleet dashboard, version 2Copperline Logistics · Design milestone, Dec 15$3,000.00Open",
    ]);
    // A role that may not invoice time opens the project; a milestone opens its project.
    expect(ready.findAll("li a.btn").map((a) => a.attributes("href"))).toEqual(["/projects/4", "/projects/3"]);
    expect(ready.get(".bc-acts a").attributes("href")).toBe("/projects");
  });

  it("leads from what is ready to invoicing it: the project's Invoice unbilled time, or the draft it is on", async () => {
    const invoicer: Staff = { ...admin, permissions: [...admin.permissions, "time.invoice", "documents.write"] };
    await open(
      "/time",
      {
        "GET /admin/time": week({
          ready: [ready[0]!, { project: office, minutes: 120, draft: 77, milestone: null, amount: 25000 }, ready[1]!],
        }),
      },
      invoicer,
    );
    const rows = wrapper!.get("[data-test=ready]").findAll("li");
    expect(rows.map(text)).toEqual([
      "KLOffice move, network and phonesKestrel Law · 9.25 h not invoiced$1,156.25Invoice",
      "KLOffice move, network and phonesKestrel Law · 2 h on a draft$250.00Open draft",
      "CLFleet dashboard, version 2Copperline Logistics · Design milestone, Dec 15$3,000.00Open",
    ]);
    expect(rows.map((li) => li.get("a.btn").attributes("href"))).toEqual([
      "/projects/4?invoice=1",
      "/invoices/drafts/77",
      "/projects/3",
    ]);
  });

  it("moves through the weeks, back as far as there is time, and back to this one", async () => {
    const router = await open("/time", { "GET /admin/time?week=2026-11-23": week({ start: "2026-11-23" }) });
    await named("Last week").trigger("click");
    await flushPromises();
    expect(router.currentRoute.value.fullPath).toBe("/time?week=2026-11-23");
    expect(asked(fetchMock).at(-1)).toBe("GET /admin/time?week=2026-11-23");
    expect(named("Next week").attributes("disabled")).toBeUndefined();
    // A week that is not this one says its bars are that week's.
    expect(text(wrapper!.get("[data-test=by-project] h2"))).toBe("That week by project");
    await named("Next week").trigger("click");
    await flushPromises();
    expect(router.currentRoute.value.fullPath).toBe("/time");
    await router.push("/time?week=2026-11-23");
    await flushPromises();
    await named("This week").trigger("click");
    await flushPromises();
    expect(router.currentRoute.value.fullPath).toBe("/time");
    // The first week anybody logged time in goes back no further.
    answer(fetchMock, { "GET /admin/time": week({ first: DAYS[0]! }) });
    await router.push("/time?week=2026-11-30");
    await flushPromises();
    expect(named("Last week").attributes("disabled")).toBeDefined();
  });

  it("says when nothing is logged, with the ways to log some, as drawn while nothing is ready to invoice", async () => {
    await open("/time", { "GET /admin/time": nothing() });
    expect(head().get(".bc-sub").text()).toBe("Week of Nov 30 – Dec 6 · nothing logged yet");
    const card = wrapper!.get("[data-test=nothing-logged]");
    expect(text(card.get("h2"))).toBe("The week");
    expect(text(card.get(".bc-empty-title"))).toBe("Nothing logged this week");
    expect(text(card.get(".bc-empty p"))).toBe(
      "Start a timer, or add time by hand. Time logged on a project can be invoiced from the project.",
    );
    expect(card.findAll(".bc-empty button, .bc-empty a").map(text)).toEqual(["Start timer", "Add time"]);
    expect(card.get(".bc-empty a").attributes("href")).toBe("/time?add=1");
    for (const gone of ["running", "week", "by-project", "ready"]) {
      expect(wrapper!.find(`[data-test=${gone}]`).exists()).toBe(false);
    }
  });

  // Not drawn: what is ready to invoice is not the week's, so a week with nothing logged, as on a Monday morning, keeps
  // it under its card, in the column it has beside the hours by project.
  it("keeps what is ready to invoice under a week with nothing logged, in its column, leading to invoicing it", async () => {
    const invoicer: Staff = { ...admin, permissions: [...admin.permissions, "time.invoice"] };
    await open("/time", { "GET /admin/time": nothing({ ready }) }, invoicer);
    expect(head().get(".bc-sub").text()).toBe("Week of Nov 30 – Dec 6 · nothing logged yet");
    expect(wrapper!.findAll("[data-test]").map((w) => w.attributes("data-test"))).toEqual(["nothing-logged", "ready"]);
    expect(text(wrapper!.get("[data-test=nothing-logged] .bc-empty-title"))).toBe("Nothing logged this week");
    const card = wrapper!.get("[data-test=ready]");
    const column = card.element.parentElement!;
    expect(column.className).toBe("col-xl-5");
    expect(column.parentElement!.className).toBe("row g-4 mt-0");
    expect(card.findAll("li").map(text)).toEqual([
      "KLOffice move, network and phonesKestrel Law · 9.25 h not invoiced$1,156.25Invoice",
      "CLFleet dashboard, version 2Copperline Logistics · Design milestone, Dec 15$3,000.00Open",
    ]);
    expect(card.findAll("li a.btn").map((a) => a.attributes("href"))).toEqual(["/projects/4?invoice=1", "/projects/3"]);
  });

  it("says a week gone by had nothing logged, with the timers running now over it", async () => {
    await open("/time?week=2026-11-23", {
      "GET /admin/time?week=2026-11-23": nothing({ start: "2026-11-23", end: "2026-11-29", running: [running()] }),
    });
    expect(head().get(".bc-sub").text()).toBe("Week of Nov 23 – Nov 29, 2026");
    expect(text(wrapper!.get("[data-test=nothing-logged] .bc-empty-title"))).toBe("Nothing logged that week");
    expect(wrapper!.get("[data-test=nothing-logged]").classes()).toContain("mt-4");
    expect(wrapper!.find("[data-test=running]").exists()).toBe(true);
  });

  it("says what went wrong reading the week", async () => {
    await open("/time", { "GET /admin/time": () => json({ code: "internal", error: "Try again." }, 500) });
    expect(wrapper!.get(".alert-danger").text()).toBe("Try again.");
    expect(wrapper!.find("[data-test=week]").exists()).toBe(false);
  });

  it("moves the clock on each second while a timer runs, and stops it when none does", async () => {
    vi.useFakeTimers({ now: new Date(2026, 11, 6, 9, 12, 16), toFake: ["Date", "setInterval", "clearInterval"] });
    await open("/time", {
      "DELETE /admin/timers/9": () => json(listed({ minutes: 102, staff_id: 5 })),
    });
    expect(wrapper!.get(".bc-timer").text()).toBe("1:42:16");
    vi.advanceTimersByTime(2000);
    await flushPromises();
    expect(wrapper!.get(".bc-timer").text()).toBe("1:42:18");
    const cell = () => text(wrapper!.get(".bc-week [title='Timer running']"));
    expect(cell()).toBe("1:42");
    vi.advanceTimersByTime(42000);
    await flushPromises();
    expect(cell()).toBe("1:43");
    // Stopped, the week is read again without it, and the clock no longer moves.
    answer(fetchMock, { "GET /admin/time": week({ running: [] }) });
    await wrapper!.get("[data-test=running] button").trigger("click");
    await flushPromises();
    expect(wrapper!.find("[data-test=running]").exists()).toBe(false);
    expect(vi.getTimerCount()).toBe(0);
  });

  it("stops a timer, saying what it logged, and says why one could not be", async () => {
    await open("/time", { "DELETE /admin/timers/9": () => json(listed({ minutes: 45, staff_id: 5 })) });
    await wrapper!.get("[data-test=running] button").trigger("click");
    await flushPromises();
    expect(toasts()).toEqual(["Logged 0.75 h from Priya Nair’s timer."]);
    expect(asked(fetchMock).filter((a) => a === "GET /admin/time")).toHaveLength(2);
    answer(fetchMock, {
      "GET /admin/time": week(),
      "DELETE /admin/timers/9": () => json({ code: "not_found", error: "That timer has stopped." }, 404),
    });
    await wrapper!.get("[data-test=running] button").trigger("click");
    await flushPromises();
    expect(toasts().at(-1)).toBe("That timer has stopped.");
    expect(wrapper!.get("[data-test=running] button").attributes("disabled")).toBeUndefined();
  });

  it("lets staff stop their own timer and nobody else's, and start none while theirs runs", async () => {
    await open(
      "/time",
      { "GET /admin/time": week({ running: [running(), running({ id: 10, staff_id: lee.id, person: lee })] }) },
      staff,
    );
    expect(wrapper!.findAll("[data-test=running] button").map(text)).toEqual(["Stop"]);
    expect(named("Start timer").attributes("disabled")).toBeDefined();
    expect(named("Start timer").attributes("title")).toBe("Your timer is running: stop it to start another.");
  });

  it("shows a day of the week, with Edit and Remove on the time its viewer may change", async () => {
    const router = await open(
      "/time?day=2026-12-03",
      {
        "GET /admin/time?week=2026-12-03": week(),
        "GET /admin/time/days/2026-12-03": day(),
        "GET /admin/time/days/2026-12-04": day({ day: "2026-12-04", entries: [], minutes: 0, billable: 0 }),
      },
      staff,
    );
    expect(asked(fetchMock)).toEqual(["GET /admin/time?week=2026-12-03", "GET /admin/time/days/2026-12-03"]);
    expect(wrapper!.find("[data-test=week]").exists()).toBe(false);
    const card = wrapper!.get("[data-test=day]");
    expect(text(card.get("h2"))).toBe("Thursday, December 3");
    expect(text(card.get(".bc-sub"))).toBe("2 h logged · 1.5 h billable");
    expect(card.findAll(".bc-acts button").map((b) => [text(b), b.attributes("aria-pressed")])).toEqual([
      ["Week", "false"],
      ["Day", "true"],
    ]);
    expect(card.findAll("[aria-label=Day] button").map(text)).toEqual([
      "Mon 30",
      "Tue 1",
      "Wed 2",
      "Thu 3",
      "Fri 4",
      "Sat 5",
      "Sun 6",
    ]);
    expect(card.get("[aria-label=Day] .active").text()).toBe("Thu 3");
    expect(card.findAll("thead th").map(text)).toEqual(["Who", "Project and task", "Hours", "Edit"]);
    expect(card.findAll("tbody tr").map(text)).toEqual([
      "LCLee ChenOffice move, network and phonesLee Chen · Cabling plan and order1.5EditRemove",
      "SOSam OrtizNo projectSam Ortiz · Customer calls and billing questions · not billable0.5",
    ]);
    expect(card.findAll("tfoot td").map(text)).toEqual(["Total", "Total", "2", ""]);
    expect(card.get("tfoot td:nth-child(2) span").classes()).toContain("d-md-none");
    expect(card.get("tbody a").attributes("href")).toBe("/projects/4");
    expect(card.get("tbody button").attributes("aria-label")).toBe("Edit Lee Chen’s 1.5 h");

    // Another day of the week is a button away, and a day with nothing logged says so.
    await card.findAll("[aria-label=Day] button")[4]!.trigger("click");
    await flushPromises();
    expect(router.currentRoute.value.fullPath).toBe("/time?day=2026-12-04");
    expect(text(wrapper!.get("[data-test=day] .card-body.small"))).toBe("Nothing logged on this day.");
    // Week goes back to the week the day is in.
    await named("Week").trigger("click");
    await flushPromises();
    expect(router.currentRoute.value.fullPath).toBe("/time");
  });

  it("opens Day on today in this week and on the first day of another, and keeps to Day through the weeks", async () => {
    const router = await open("/time", {
      "GET /admin/time?week=2026-11-23": week({ start: "2026-11-23" }),
      "GET /admin/time/days/2026-12-06": day({ day: "2026-12-06" }),
      "GET /admin/time?week=2026-12-06": week(),
      "GET /admin/time/days/2026-11-29": day({ day: "2026-11-29" }),
      "GET /admin/time?week=2026-11-29": week({ start: LAST[0], end: LAST[6], days: LAST }),
    });
    await named("Day").trigger("click");
    await flushPromises();
    expect(router.currentRoute.value.fullPath).toBe("/time?day=2026-12-06");
    // Last week shows the same day of that week.
    await named("Last week").trigger("click");
    await flushPromises();
    expect(router.currentRoute.value.fullPath).toBe("/time?day=2026-11-29");
    await router.push("/time?week=2026-11-23");
    await flushPromises();
    await named("Day").trigger("click");
    await flushPromises();
    expect(router.currentRoute.value.fullPath).toBe("/time?day=2026-11-23");
  });

  it("keeps the Day view off days to come, and on today when a week on would pass it", async () => {
    const thursday = { today: DAYS[3]! };
    const router = await open("/time?day=2026-11-27", {
      "GET /admin/time?week=2026-11-27": week({ ...thursday, start: LAST[0], end: LAST[6], days: LAST }),
      "GET /admin/time/days/2026-11-27": day({ ...thursday, day: "2026-11-27" }),
      "GET /admin/time?week=2026-12-03": week(thursday),
      "GET /admin/time/days/2026-12-03": day(thursday),
    });
    // The fifth day of the week a week on is after today, Thursday: Day shows today.
    await named("Next week").trigger("click");
    await flushPromises();
    expect(router.currentRoute.value.fullPath).toBe("/time?day=2026-12-03");
    expect(
      wrapper!.findAll("[data-test=day] [aria-label=Day] button").map((b) => b.attributes("disabled") !== undefined),
    ).toEqual([false, false, false, false, true, true, true]);
  });

  it("removes time, saying so, and says why it could not", async () => {
    await open(
      "/time?day=2026-12-03",
      {
        "GET /admin/time?week=2026-12-03": week(),
        "GET /admin/time/days/2026-12-03": day(),
        "DELETE /admin/time/70": () => new Response(null, { status: 204 }),
      },
      staff,
    );
    await named("Remove Lee Chen’s 1.5 h").trigger("click");
    await flushPromises();
    expect(toasts()).toEqual(["Removed Lee Chen’s 1.5 h."]);
    expect(asked(fetchMock).filter((a) => a.startsWith("GET /admin/time/days/"))).toHaveLength(2);
    answer(fetchMock, {
      "GET /admin/time?week=2026-12-03": week(),
      "GET /admin/time/days/2026-12-03": day(),
      "DELETE /admin/time/70": () => json({ code: "forbidden", error: "That time is not yours." }, 403),
    });
    await named("Remove Lee Chen’s 1.5 h").trigger("click");
    await flushPromises();
    expect(toasts().at(-1)).toBe("That time is not yours.");
  });

  it("says what went wrong reading the day", async () => {
    await open("/time?day=2026-12-03", {
      "GET /admin/time?week=2026-12-03": week(),
      "GET /admin/time/days/2026-12-03": () => json({ code: "internal", error: "Try again." }, 500),
    });
    expect(wrapper!.get(".alert-danger").text()).toBe("Try again.");
  });
});

describe("Time's window", () => {
  it("opens Add time at its own address, with the project it names, and goes back to the week when closed", async () => {
    const opened = once("shown.bs.modal");
    const router = await open("/time?add=1&project=4");
    await opened;
    expect(win().get(".modal-title").text()).toBe("Add time");
    expect(useTitleStore().own).toBe("Add time");
    expect((win().findAll("select")[1]!.element as HTMLSelectElement).value).toBe("4");
    const hidden = once("hidden.bs.modal");
    await winButton("Cancel").trigger("click");
    await hidden;
    expect(router.currentRoute.value.fullPath).toBe("/time");
    expect(useTitleStore().own).toBe("");
  });

  it("closes Add time when the address leaves it", async () => {
    const opened = once("shown.bs.modal");
    const router = await open("/time?add=1");
    await opened;
    const hidden = once("hidden.bs.modal");
    await router.push("/time");
    await hidden;
    expect(document.body.querySelector(".modal.show")).toBeNull();
  });

  it("logs time, saying whose, and keeps the window open for another", async () => {
    const opened = once("shown.bs.modal");
    await open("/time?add=1", {
      "POST /admin/time": () => json(listed({ id: 80, staff_id: sam.id, minutes: 90 }), 201),
    });
    await opened;
    await win().get("input.text-end").setValue("1:00–2:30");
    await winButton("Add another").trigger("click");
    await flushPromises();
    expect(toasts()).toEqual(["Logged 1.5 h."]);
    expect(sent(fetchMock, "POST /admin/time")).toEqual({
      staff: sam.id,
      worked_on: DAYS[6],
      project: null,
      task: null,
      milestone: null,
      minutes: 90,
      note: "",
      billable: false,
    });
    expect(document.body.querySelector(".modal.show")).not.toBeNull();
    // Somebody else's time names them, and Add time closes the window.
    answer(fetchMock, {
      "GET /admin/time": week(),
      "POST /admin/time": () => json(listed({ id: 81, minutes: 90 }), 201),
    });
    await win().get("select").setValue(String(lee.id));
    await win().get("input.text-end").setValue("1.5");
    const hidden = once("hidden.bs.modal");
    await win().get("form").trigger("submit");
    await hidden;
    expect(toasts().at(-1)).toBe("Logged 1.5 h for Lee Chen.");
  });

  it("changes time from the Day view, saying so", async () => {
    await open(
      "/time?day=2026-12-03",
      {
        "GET /admin/time?week=2026-12-03": week(),
        "GET /admin/time/days/2026-12-03": day(),
        "PUT /admin/time/70": () => json(listed({ minutes: 120 })),
      },
      staff,
    );
    const opened = once("shown.bs.modal");
    await named("Edit Lee Chen’s 1.5 h").trigger("click");
    await opened;
    expect(win().get(".modal-title").text()).toBe("Edit time");
    expect((win().get("input.text-end").element as HTMLInputElement).value).toBe("1.5");
    await win().get("input.text-end").setValue("2");
    const hidden = once("hidden.bs.modal");
    await win().get("form").trigger("submit");
    await hidden;
    expect(toasts()).toEqual(["Saved Lee Chen’s 2 h."]);
    expect(sent(fetchMock, "PUT /admin/time/70")).toMatchObject({ staff: null, minutes: 120, task: 41 });
  });

  it("starts a timer, saying so", async () => {
    await open("/time", {
      "GET /admin/time": week({ running: [] }),
      "POST /admin/timers": () => json(running({ id: 12, staff_id: sam.id }), 201),
    });
    const opened = once("shown.bs.modal");
    await named("Start timer").trigger("click");
    await opened;
    expect(win().get(".modal-title").text()).toBe("Start timer");
    // A timer is its starter's, and runs from now.
    expect(win().findAll("label").map(text)).toEqual(["Project", "Note (optional)", "Billable"]);
    const hidden = once("hidden.bs.modal");
    await win().get("form").trigger("submit");
    await hidden;
    expect(toasts()).toEqual(["Your timer is running."]);
    expect(sent(fetchMock, "POST /admin/timers")).toEqual({
      project: null,
      task: null,
      milestone: null,
      note: "",
      billable: false,
    });
    // Closing a window not at an address of its own leaves the address alone.
    expect(asked(fetchMock).filter((a) => a === "GET /admin/time")).toHaveLength(2);
  });
});
