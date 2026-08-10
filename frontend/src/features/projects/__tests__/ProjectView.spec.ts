// SPDX-License-Identifier: Apache-2.0
import { DOMWrapper, flushPromises, mount, type VueWrapper } from "@vue/test-utils";
import { afterEach, beforeEach, describe, expect, it, vi } from "vitest";
import { createMemoryHistory, createRouter, type Router } from "vue-router";

import { answer, sent, type Answers } from "@/__tests__/answer";
import { json, sam } from "@/__tests__/staff";
import type { Opened } from "@/features/projects/api";
import ProjectView from "@/features/projects/ProjectView.vue";
import { useAdminSessionStore, type Staff } from "@/stores/adminSession";
import { useTitleStore } from "@/stores/title";
import { useToastsStore } from "@/stores/toasts";

import { costCentre, poRequired } from "../../custom-fields/__tests__/fields";
import { choices, openedBackups, openedMove, openedPortal } from "./projects";

const fetchMock = vi.fn<typeof fetch>();
// Days are said as this year's, which leaves the year out, so the clock is held at a day in the year they are of.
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

const manager: Staff = { ...sam, permissions: ["customers.read", "projects.manage", "time.log"] };
const viewer: Staff = { ...sam, role: "viewer", permissions: ["customers.read"] };

const Blank = { template: "<p>page</p>" };
async function open(p: Opened, answers: Answers = {}, me: Staff = manager): Promise<Router> {
  useAdminSessionStore().me = me;
  answer(fetchMock, {
    [`GET /admin/projects/${p.id}`]: p,
    "GET /admin/projects/choices": choices(),
    "GET /admin/custom-fields": { items: [] },
    ...answers,
  });
  const router = createRouter({
    history: createMemoryHistory(),
    routes: [
      { path: "/projects/:id(\\d+)", name: "admin-project", component: ProjectView },
      { path: "/customers/:slug", name: "admin-customer", component: Blank },
      { path: "/time", name: "admin-time", component: Blank },
      { path: "/:pathMatch(.*)*", name: "admin-not-found", component: Blank },
    ],
  });
  await router.push(`/projects/${p.id}`);
  wrapper = mount({ template: "<RouterView />" }, { global: { plugins: [router] }, attachTo: document.body });
  await flushPromises();
  return router;
}

const text = (w: { text(): string }): string => w.text().replace(/\s+/g, " ").trim();
const tiles = () =>
  wrapper!.findAll(".bc-kpi").map((k) =>
    k
      .findAll(":scope > div")
      .map((d) => text(d))
      .join(" | "),
  );
const card = (test: string) => wrapper!.find(`[data-test=${test}]`);
const details = () =>
  card("details")
    .findAll("dt")
    .map(
      (dt) =>
        `${text(dt)}: ${text(dt.element.nextElementSibling ? new DOMWrapper(dt.element.nextElementSibling) : dt)}`,
    );
// tasks are the Tasks card's rows: a task with its mark, ticked or not, then its name and the hours on it, if any; or a
// row of hours on no task, or before this week, with no mark.
const tasks = () =>
  card("tasks")
    .findAll("li")
    .map((li) => {
      const mark = li.find(".bi-check-circle-fill").exists() ? "✓ " : li.find(".bi-circle").exists() ? "○ " : "";
      const hours = li.find(".bc-num");
      const name = text(li).slice(0, hours.exists() ? -text(hours).length : undefined);
      return `${mark}${name}${hours.exists() ? ` · ${text(hours)}` : ""}`;
    });
// tile is the figure whose label is the one given.
const tile = (label: string) => tiles().find((x) => x.startsWith(`${label} |`));
// time is the Time card's rows, each cell's words.
const time = () =>
  card("time")
    .findAll("tbody tr")
    .map((tr) => tr.findAll("td").map(text).join(" | "));
// side is the cards in the side column, in their order.
const side = () => wrapper!.findAll(".col-xl-4 > .card").map((c) => c.attributes("data-test"));
const win = () => new DOMWrapper(document.body.querySelector<HTMLElement>(".modal.show")!);
// next is when a window next finishes opening (shown.bs.modal) or closing (hidden.bs.modal), which Bootstrap takes a
// moment over and says on the window, whence it reaches the page. Ask for it before what opens or closes the window: a
// window told to close before it has finished opening stays open, so nothing is done in one until it has.
async function next(event: "shown.bs.modal" | "hidden.bs.modal"): Promise<void> {
  await new Promise<void>((resolve) => document.addEventListener(event, () => resolve(), { once: true }));
  await flushPromises();
}

describe("a project", () => {
  it("by the hour: says who it is for, how it is billed and who leads it, when it is due, and its tasks", async () => {
    await open(openedMove);
    expect(text(wrapper!.find("h1 > span"))).toBe("Office move, network and phones");
    expect(text(wrapper!.find("h1 .bc-badge"))).toBe("Active");
    expect(wrapper!.find("h1 .bc-badge").attributes("data-tone")).toBe("ok");
    expect(text(wrapper!.find(".bc-head .bc-sub"))).toBe("Kestrel Law · By the hour, $125.00 · led by Priya Nair");
    expect(wrapper!.find(".bc-head .bc-sub a").attributes("href")).toBe("/customers/kestrel-law");
    expect(wrapper!.findAll(".bc-head .bc-acts button").map(text)).toEqual(["Edit project"]);
    // Log time opens Time's Add time with the project chosen.
    const log = wrapper!.find(".bc-head .bc-acts a");
    expect(text(log)).toBe("Log time");
    expect(log.attributes("href")).toBe("/time?add=1&project=4");
    expect(log.classes()).toContain("btn-outline-secondary");
    expect(useTitleStore().own).toBe("Office move, network and phones");
    expect(useTitleStore().crumb).toBe("Office move, network and phones");
    expect(tiles()).toEqual(["Hours | 9.25 of 24 h | 39% of the budget", "Due | Feb 26, 2027 | in 3 months"]);
    expect(wrapper!.find(".bc-kpis").classes()).not.toContain("bc-work-kpis-3");
    expect(card("milestones").exists()).toBe(false);
    expect(card("budget").exists()).toBe(false);
    expect(wrapper!.find(".alert").exists()).toBe(false);
    // All the time logged on it, the latest first, none of it invoiced yet but what is not billable.
    expect(text(card("time").find("h2"))).toBe("Time");
    expect(text(card("time").find(".bc-sub"))).toBe("4 entries, 3 of them billable, at $125.00 an hour");
    expect(card("time").find(".bc-acts a").attributes("href")).toBe("/time?add=1&project=4");
    expect(card("time").findAll("thead th").map(text)).toEqual(["Date", "Who", "Task", "Hours", "Billing"]);
    expect(time()).toEqual([
      "Tue, Dec 8 | SOSam Ortiz | Move day: network and phonesVendor quotes for cabling | 1.25 | Unbilled",
      "Tue, Dec 1 | SOSam Ortiz | No taskCalls about the move | 1 | Not billable",
      "Wed, Nov 25 | PNPriya Nair | Move day: network and phonesMove-day plan | 4 | Unbilled",
      "Mon, Nov 23 | SOSam Ortiz | Survey new officeWalked the new office | 3 | Unbilled",
    ]);
    expect(card("time").find("tbody .bc-badge").attributes("data-tone")).toBe("warn");
    expect(card("time").findAll("tfoot td").map(text)).toEqual(["Total", "", "", "9.25", ""]);
    // The tasks, beside the time, with the hours on each and on none.
    expect(side()).toEqual(["tasks", "details"]);
    expect(text(card("tasks").find("h2"))).toBe("Tasks");
    expect(text(card("tasks").find(".bc-sub"))).toBe("1 of 2 done");
    expect(text(card("tasks").find(".bc-acts"))).toBe("Add");
    expect(tasks()).toEqual(["✓ Survey new office · 3 h", "○ Move day: network and phones · 5.25 h", "No task · 1 h"]);
    expect(details()).toEqual([
      "Customer: Kestrel Law",
      "Billing: By the hour, $125.00",
      "Budget: 24 h",
      "Lead: Priya Nair",
      "Due: Feb 26, 2027",
      "Started: Nov 23, 2026",
    ]);
  });

  it("at a fixed price: its price, what is still to invoice, and its milestones", async () => {
    await open(openedPortal);
    expect(text(wrapper!.find(".bc-head .bc-sub"))).toBe("Copper & Vine · Fixed price, $12,000.00 · led by Sam Ortiz");
    expect(tiles()).toEqual([
      "Price | $12,000.00",
      "Hours | 71 of 80 h | 89% of the budget",
      "Still to invoice | $12,000.00 | 3 milestones, next Dec 18",
      "Price per hour so far | $169.01 | $150.00 if it takes all 80 h",
    ]);
    expect(wrapper!.find(".bc-head .bc-acts a").classes()).toContain("btn-outline-secondary");
    expect(text(card("milestones").find("h2"))).toBe("Milestones");
    expect(text(card("milestones").find(".bc-sub"))).toBe(
      "A scheduled milestone becomes a draft invoice on its date. One that waits for an event is invoiced by hand.",
    );
    expect(
      card("milestones")
        .findAll("tbody tr")
        .map((tr) => tr.findAll("td").map(text).join(" | ")),
    ).toEqual([
      "Design | $3,000.00 | Dec 18 | Scheduled",
      "Build | $6,000.00 | Jan 15, 2027 | Scheduled",
      "Launch | $3,000.00 | When it launches | Pending",
    ]);
    expect(card("milestones").find("tbody .bc-badge[data-tone=accent]").exists()).toBe(true);
    expect(card("milestones").find("tbody .bc-badge[data-status=pending]").exists()).toBe(true);
    expect(card("milestones").findAll("tfoot td").map(text)).toEqual(["Total", "$12,000.00", "", ""]);
    // This week's time, in the price, against its milestones.
    expect(text(card("time").find("h2"))).toBe("Time this week");
    expect(text(card("time").find(".bc-sub"))).toBe(
      "7 h this week · 71 h in all. Tracked against the budget, not invoiced by the hour.",
    );
    expect(time()).toEqual([
      "Tue, Dec 8 | ARAlex Rivera | BuildMap layer | 4 | In the price",
      "Mon, Dec 7 | ARAlex Rivera | BuildRoute history | 3 | In the price",
    ]);
    expect(card("time").findAll("tfoot td").map(text)).toEqual(["Total", "", "", "7", ""]);
    // Its time is logged against its milestones, so it has no tasks to show; its budget is beside the details.
    expect(card("tasks").exists()).toBe(false);
    expect(side()).toEqual(["details", "budget"]);
    expect(card("budget").find(".progress").attributes("aria-valuenow")).toBe("89");
    expect(card("budget").find(".progress-bar").classes()).not.toContain("bg-warning");
    expect(card("budget").findAll(".small span").map(text)).toEqual(["71 h logged", "9 h left"]);
    expect(details()).toEqual([
      "Customer: Copper & Vine",
      "Billing: Fixed price, $12,000.00",
      "Budget: 80 h",
      "Lead: Sam Ortiz",
      "Due: Mar 31, 2027",
    ]);
  });

  it("at a fixed price with no milestone dated, or with tasks, says so", async () => {
    await open({
      ...openedPortal,
      due_on: "",
      milestones: [openedPortal.milestones[2]!],
      milestones_left: 1,
      tasks: [{ id: 9, name: "Content", done: false, done_at: null }],
    });
    expect(tile("Still to invoice")).toBe("Still to invoice | $12,000.00 | 1 milestone");
    expect(tasks()).toEqual(["○ Content"]);
    // Tasks it was not drawn with come after the cards it was.
    expect(side()).toEqual(["details", "budget", "tasks"]);
  });

  it("at a fixed price, counts a milestone whose day is gone but names the next from today on", async () => {
    await open({ ...openedPortal, today: "2026-12-19" });
    expect(tile("Still to invoice")).toBe("Still to invoice | $12,000.00 | 3 milestones, next Jan 15, 2027");
    wrapper!.unmount();
    await open({ ...openedPortal, today: "2027-01-16" });
    expect(tile("Still to invoice")).toBe("Still to invoice | $12,000.00 | 3 milestones");
  });

  it("internal: the business's own, never invoiced, with no due day and nobody leading it", async () => {
    await open(openedBackups);
    expect(text(wrapper!.find(".bc-head .bc-sub"))).toBe("Internal · not billed");
    expect(text(wrapper!.find(".alert-secondary"))).toBe(
      "An internal project. Its time is never invoiced, and the reports count it as not billable.",
    );
    // Log time is the page's own action.
    expect(wrapper!.find(".bc-head .bc-acts a").classes()).toContain("btn-primary");
    // The hours logged, this week's under them, whoever logged them, the latest first.
    expect(tiles()).toEqual(["Logged | 22 h | 2 h this week", "People | 2 | Alex Rivera, Priya Nair"]);
    expect(text(card("time").find("h2"))).toBe("Time this week");
    expect(text(card("time").find(".bc-sub"))).toBe("2 h this week · 20 h before it");
    expect(time()).toEqual([
      "Tue, Dec 8 | ARAlex Rivera | Test restoresRestore drill | 1.5 | Not billable",
      "Mon, Dec 7 | PNPriya Nair | No taskRotation check | 0.5 | Not billable",
    ]);
    // Each task's hours this week, those on none, then the hours before it.
    expect(side()).toEqual(["tasks", "details"]);
    expect(text(card("tasks").find(".bc-sub"))).toBe("Hours this week, by task");
    expect(tasks()).toEqual(["○ Test restores · 1.5 h", "No task · 0.5 h", "Before this week · 20 h"]);
    expect(details()).toEqual([
      "Customer: None, internal",
      "Billing: Not billed",
      "Budget: None",
      "Lead: Nobody",
      "Due: None",
    ]);
  });

  it("names who leads an internal project, and has no tasks yet", async () => {
    await open({ ...openedBackups, lead: { id: 3, name: "Priya Nair" }, tasks: [], due_on: "2026-12-10" });
    expect(text(wrapper!.find(".bc-head .bc-sub"))).toBe("Internal · not billed · led by Priya Nair");
    // Its figures are drawn three to a row, where the others' are four.
    expect(tile("Due")).toBe("Due | Dec 10 | in 2 days");
    expect(tiles()).toHaveLength(3);
    expect(wrapper!.find(".bc-kpis").classes()).toContain("bc-work-kpis-3");
    expect(card("tasks").find(".bc-sub").exists()).toBe(false);
    expect(text(card("tasks").find(".card-body"))).toBe("No tasks yet.");
  });

  it("lists under Details what it holds in the business's own fields on projects", async () => {
    const phase = { ...costCentre, id: 9, kind: "one_of" as const, name: "Phase", var: "phase", choices: ["Build"] };
    await open(
      { ...openedMove, fields: { cost_centre: "CC-104" } },
      { "GET /admin/custom-fields": { items: [poRequired, costCentre, phase] } },
    );
    expect(text(card("details").find(".bc-label"))).toBe("Custom fields");
    expect(details().slice(-2)).toEqual(["Cost centre: CC-104", "Phase: Not set"]);
    expect(text(card("custom-fields"))).not.toContain("PO required");
  });

  it("lists no custom fields while there are none on projects, and says why they could not be read", async () => {
    await open(openedMove, { "GET /admin/custom-fields": { items: [poRequired] } });
    expect(card("custom-fields").exists()).toBe(false);
    wrapper!.unmount();
    wrapper = null;
    await open(openedMove, {
      "GET /admin/custom-fields": () => json({ code: "forbidden", error: "Your role cannot see them." }, 403),
    });
    expect(text(wrapper!.find(".alert-danger"))).toBe("Your role cannot see them.");
  });

  it("changes nothing for a role that may not manage projects, and names nobody leading one nobody leads", async () => {
    await open({ ...openedMove, lead: null }, {}, viewer);
    expect(text(wrapper!.find(".bc-head .bc-sub"))).toBe("Kestrel Law · By the hour, $125.00");
    expect(wrapper!.find(".bc-head .bc-acts").exists()).toBe(false);
    expect(card("time").find(".bc-acts").exists()).toBe(false);
    expect(wrapper!.findAll("[data-test=tasks] button")).toHaveLength(0);
    expect(wrapper!.findAll("[data-test=details] button")).toHaveLength(0);
    expect(card("tasks").find("[role=img]").attributes("aria-label")).toBe("Done");
    expect(document.body.querySelector(".modal")).toBeNull();
  });

  it("ticks a task off, and says why it could not", async () => {
    await open(openedMove, {
      "PUT /admin/projects/4/tasks/12": { ...openedMove.tasks[1]!, done: true, done_at: "2026-12-08T12:00:00Z" },
    });
    const mark = card("tasks").findAll("li")[1]!.find("button");
    expect(mark.attributes("aria-pressed")).toBe("false");
    expect(mark.attributes("aria-label")).toBe("Move day: network and phones done");
    await mark.trigger("click");
    await flushPromises();
    expect(sent(fetchMock, "PUT /admin/projects/4/tasks/12")).toEqual({ done: true });
    expect(tasks().slice(0, 2)).toEqual(["✓ Survey new office · 3 h", "✓ Move day: network and phones · 5.25 h"]);
    expect(text(card("tasks").find(".bc-sub"))).toBe("2 of 2 done");
    answer(fetchMock, {
      "PUT /admin/projects/4/tasks/11": () =>
        json({ code: "not_found", error: "There is no task 11 on project 4." }, 404),
    });
    await card("tasks").findAll("li")[0]!.find("button").trigger("click");
    await flushPromises();
    expect(text(wrapper!.find(".alert-danger"))).toBe("There is no task 11 on project 4.");
    expect(tasks()[0]).toBe("✓ Survey new office · 3 h");
  });

  it("adds a task in its window, and renames and removes one in its own", async () => {
    await open(openedMove, {
      "POST /admin/projects/4/tasks": () => json({ id: 13, name: "Label the cables", done: false, done_at: null }, 201),
      "PUT /admin/projects/4/tasks/11": { ...openedMove.tasks[0]!, name: "Survey the new office" },
      "DELETE /admin/projects/4/tasks/13": () => new Response(null, { status: 204 }),
    });
    let opened = next("shown.bs.modal");
    await card("tasks").find(".bc-acts button").trigger("click");
    await opened;
    expect(text(win().find(".modal-title"))).toBe("Add a task");
    expect(win().findAll(".modal-footer button").map(text)).toEqual(["Cancel", "Add task"]);
    await win().find("input").setValue("Label the cables");
    let gone = next("hidden.bs.modal");
    await win().find("form").trigger("submit");
    await flushPromises();
    expect(sent(fetchMock, "POST /admin/projects/4/tasks")).toEqual({ name: "Label the cables" });
    expect(tasks()).toEqual([
      "✓ Survey new office · 3 h",
      "○ Move day: network and phones · 5.25 h",
      "○ Label the cables",
      "No task · 1 h",
    ]);
    await gone;

    opened = next("shown.bs.modal");
    await card("tasks").findAll("li")[0]!.findAll("button")[1]!.trigger("click");
    await opened;
    expect(text(win().find(".modal-title"))).toBe("Edit Survey new office");
    expect(win().findAll(".modal-footer button").map(text)).toEqual(["Remove", "Cancel", "Save task"]);
    expect((win().find("input").element as HTMLInputElement).value).toBe("Survey new office");
    await win().find("input").setValue("Survey the new office");
    gone = next("hidden.bs.modal");
    await win().find("form").trigger("submit");
    await flushPromises();
    expect(sent(fetchMock, "PUT /admin/projects/4/tasks/11")).toEqual({ name: "Survey the new office" });
    expect(tasks()[0]).toBe("✓ Survey the new office · 3 h");
    await gone;

    // Only a task with no time on it can be removed, so the one just added is.
    opened = next("shown.bs.modal");
    await card("tasks").findAll("li")[2]!.findAll("button")[1]!.trigger("click");
    await opened;
    await win()
      .findAll(".modal-footer button")
      .find((b) => b.text() === "Remove")!
      .trigger("click");
    await flushPromises();
    expect(tasks()).toEqual([
      "✓ Survey the new office · 3 h",
      "○ Move day: network and phones · 5.25 h",
      "No task · 1 h",
    ]);
    expect(useToastsStore().items.map((x) => x.message)).toEqual([
      "Added Label the cables.",
      "Saved Survey the new office.",
      "Removed Label the cables.",
    ]);
  });

  it("says why a task was refused in its window", async () => {
    await open(openedMove, {
      "POST /admin/projects/4/tasks": () =>
        json({ code: "validation_failed", error: "A task needs a name.", details: { field: "name" } }, 422),
      "DELETE /admin/projects/4/tasks/11": () =>
        json({ code: "not_found", error: "There is no task 11 on project 4." }, 404),
    });
    const opened = next("shown.bs.modal");
    await card("tasks").find(".bc-acts button").trigger("click");
    await opened;
    await win().find("form").trigger("submit");
    await flushPromises();
    expect(text(win().find(".invalid-feedback"))).toBe("A task needs a name.");
    answer(fetchMock, {
      "POST /admin/projects/4/tasks": () => json({ code: "internal_error", error: "internal error" }, 500),
    });
    await win().find("form").trigger("submit");
    await flushPromises();
    expect(win().find(".alert-danger").exists()).toBe(true);
  });

  it("is changed and marked done in its window, from Edit project and Details' Edit", async () => {
    const done: Opened = { ...openedMove, status: "done", done_at: "2026-12-08T12:00:00Z" };
    await open(openedMove, { "PUT /admin/projects/4": done });
    let opened = next("shown.bs.modal");
    await card("details").find("button").trigger("click");
    await opened;
    expect(text(win().find(".modal-title"))).toBe("Edit Office move, network and phones");
    const gone = next("hidden.bs.modal");
    await win()
      .findAll(".modal-footer button")
      .find((b) => b.text() === "Mark as done")!
      .trigger("click");
    await flushPromises();
    expect(sent(fetchMock, "PUT /admin/projects/4")).toMatchObject({ done: true });
    expect(text(wrapper!.find("h1 .bc-badge"))).toBe("Done");
    expect(wrapper!.find("h1 .bc-badge").attributes("data-tone")).toBeUndefined();
    // A project done takes no new time.
    expect(wrapper!.find(".bc-head .bc-acts a").exists()).toBe(false);
    expect(card("time").find(".bc-acts").exists()).toBe(false);
    await gone;

    answer(fetchMock, {
      "GET /admin/projects/choices": choices(),
      "GET /admin/custom-fields": { items: [] },
      "PUT /admin/projects/4": { ...done, name: "Office move" },
    });
    opened = next("shown.bs.modal");
    await wrapper!.find(".bc-head .bc-acts button").trigger("click");
    await opened;
    await win().find("form").trigger("submit");
    await flushPromises();
    expect(text(wrapper!.find("h1 > span"))).toBe("Office move");
    expect(useToastsStore().items.map((x) => x.message)).toEqual([
      "Office move, network and phones is done.",
      "Saved Office move.",
    ]);
  });

  it("says a project reopened is under way again", async () => {
    const done: Opened = { ...openedMove, status: "done" };
    await open(done, { "PUT /admin/projects/4": openedMove });
    const opened = next("shown.bs.modal");
    await wrapper!.find(".bc-head .bc-acts button").trigger("click");
    await opened;
    await win()
      .findAll(".modal-footer button")
      .find((b) => b.text() === "Reopen")!
      .trigger("click");
    await flushPromises();
    expect(useToastsStore().items.map((x) => x.message)).toEqual([
      "Office move, network and phones is under way again.",
    ]);
  });

  it("leads Log time to Time, with the project chosen", async () => {
    const router = await open(openedMove);
    await card("time").find(".bc-acts a").trigger("click");
    await flushPromises();
    expect(router.currentRoute.value.fullPath).toBe("/time?add=1&project=4");
  });

  it("says how much of a project by the hour's time is billable, and when none is logged", async () => {
    const [first, second] = openedMove.entries;
    await open({ ...openedMove, entries: [first!, { ...second!, billable: true }] });
    expect(text(card("time").find(".bc-sub"))).toBe("2 entries, all billable, at $125.00 an hour");
    wrapper!.unmount();
    await open({ ...openedMove, entries: [first!] });
    expect(text(card("time").find(".bc-sub"))).toBe("1 entry, billable, at $125.00 an hour");
    wrapper!.unmount();
    await open({ ...openedMove, entries: [{ ...first!, billable: false }, second!] });
    expect(text(card("time").find(".bc-sub"))).toBe("2 entries, none billable");
    expect(time().map((row) => row.split(" | ").at(-1))).toEqual(["Not billable", "Not billable"]);
    wrapper!.unmount();
    // With none, and no budget, the hours alone, and no hours beside the tasks.
    await open({ ...openedMove, entries: [], logged_minutes: 0, budget_minutes: null });
    expect(tiles()[0]).toBe("Hours | 0 h | No budget");
    expect(card("time").find(".bc-sub").exists()).toBe(false);
    expect(card("time").find("table").exists()).toBe(false);
    expect(text(card("time").find(".card-body"))).toBe("No time logged yet.");
    expect(tasks()).toEqual(["✓ Survey new office", "○ Move day: network and phones"]);
  });

  it("at a fixed price, says when the budget is passed, and when nothing is logged this week or at all", async () => {
    await open({ ...openedPortal, logged_minutes: 92 * 60, entries: [] });
    expect(tile("Hours")).toBe("Hours | 92 of 80 h | 115% of the budget");
    expect(card("budget").find(".progress").attributes("aria-valuenow")).toBe("100");
    expect(card("budget").find(".progress-bar").classes()).toContain("bg-warning");
    expect(card("budget").findAll(".small span").map(text)).toEqual(["92 h logged", "12 h over"]);
    expect(text(card("time").find(".bc-sub"))).toBe(
      "0 h this week · 92 h in all. Tracked against the budget, not invoiced by the hour.",
    );
    expect(text(card("time").find(".card-body"))).toBe("No time logged this week.");
    wrapper!.unmount();
    // With no budget, no Budget card, and no price an hour it would come to; with nothing logged, none so far.
    await open({ ...openedPortal, budget_minutes: null, logged_minutes: 0, entries: [] });
    expect(tile("Hours")).toBe("Hours | 0 h | No budget");
    expect(tile("Price per hour so far")).toBe("Price per hour so far | —");
    expect(card("budget").exists()).toBe(false);
    expect(side()).toEqual(["details"]);
  });

  it("has Log time for a role that logs time but does not manage projects, and no other action", async () => {
    await open(openedBackups, {}, { ...sam, role: "staff", permissions: ["customers.read", "time.log"] });
    expect(wrapper!.findAll(".bc-head .bc-acts > *").map(text)).toEqual(["Log time"]);
    expect(card("time").find(".bc-acts a").exists()).toBe(true);
    expect(card("tasks").find(".bc-acts").exists()).toBe(false);
  });

  it("is the not-found page for a project nobody has, and says why one could not be read", async () => {
    const router = await open(openedMove, {
      "GET /admin/projects/4": () => json({ code: "not_found", error: "There is no project 4." }, 404),
    });
    expect(router.currentRoute.value.name).toBe("admin-not-found");
    expect(router.currentRoute.value.fullPath).toBe("/projects/4");
    wrapper!.unmount();
    wrapper = null;
    await open(openedMove, {
      "GET /admin/projects/4": () => json({ code: "internal_error", error: "internal error" }, 500),
    });
    expect(wrapper!.find(".alert-danger").exists()).toBe(true);
    expect(wrapper!.find("[data-test=details]").exists()).toBe(false);
  });
});
