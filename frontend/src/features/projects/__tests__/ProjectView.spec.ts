// SPDX-License-Identifier: Apache-2.0
import { DOMWrapper, flushPromises, mount, type VueWrapper } from "@vue/test-utils";
import { afterEach, beforeEach, describe, expect, it, vi } from "vitest";
import { createMemoryHistory, createRouter, type Router } from "vue-router";

import { answer, asked, sent, type Answers } from "@/__tests__/answer";
import { json, sam } from "@/__tests__/staff";
import type { Opened } from "@/features/projects/api";
import ProjectView from "@/features/projects/ProjectView.vue";
import { useAdminSessionStore, type Staff } from "@/stores/adminSession";
import { useTitleStore } from "@/stores/title";
import { useToastsStore } from "@/stores/toasts";

import { costCentre, poRequired } from "../../custom-fields/__tests__/fields";
import { choices, openedBackups, openedMove, openedPortal, unbilledMove } from "./projects";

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
async function open(p: Opened, answers: Answers = {}, me: Staff = manager, at = `/projects/${p.id}`): Promise<Router> {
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
      { path: "/invoices/drafts/:id(\\d+)", name: "admin-invoice-draft", component: Blank },
      { path: "/invoices/:number", name: "admin-invoice", component: Blank },
      { path: "/:pathMatch(.*)*", name: "admin-not-found", component: Blank },
    ],
  });
  await router.push(at);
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
    expect(tiles()).toEqual([
      "Hours | 9.25 of 24 h | 39% of the budget",
      "Not invoiced yet | $1,031.25 | 8.25 h at $125.00",
      "Invoiced | $0.00 | Nothing sent yet",
      "Due | Feb 26, 2027 | in 3 months",
    ]);
    expect(wrapper!.find(".bc-kpi.warn .lbl").text()).toBe("Not invoiced yet");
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
    // The tasks, beside the time, with the hours on each and on none; and nothing invoiced yet.
    expect(side()).toEqual(["tasks", "invoices", "details"]);
    expect(text(card("invoices").find(".card-body"))).toBe("Nothing invoiced yet. Invoice the time to make a draft.");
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
      "Price | $12,000.00 | $0.00 invoiced (0%)",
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
      "Design | $3,000.00 | Dec 18 | Scheduled | ",
      "Build | $6,000.00 | Jan 15, 2027 | Scheduled | ",
      "Launch | $3,000.00 | When it launches | Pending | ",
    ]);
    expect(card("milestones").find("tbody .bc-badge[data-tone=accent]").exists()).toBe(true);
    expect(card("milestones").find("tbody .bc-badge[data-status=pending]").exists()).toBe(true);
    expect(card("milestones").findAll("tfoot td").map(text)).toEqual(["Total", "$12,000.00", "", "", ""]);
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

  it("at a fixed price of nothing, as one with no milestone yet, says none of it is invoiced", async () => {
    await open({ ...openedPortal, price: 0, to_invoice: 0, milestones: [], milestones_left: 0 });
    expect(tile("Price")).toBe("Price | $0.00 | $0.00 invoiced (0%)");
    expect(tile("Still to invoice")).toBe("Still to invoice | $0.00 | 0 milestones");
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

  it("keeps one mark at a time, however quickly the next is pressed", async () => {
    let kept: (r: Response) => void = () => {};
    await open(openedMove, {
      "PUT /admin/projects/4/tasks/12": () => new Promise<Response>((resolve) => (kept = resolve)),
    });
    const marks = card("tasks").findAll("li button[aria-pressed]");
    void marks[1]!.trigger("click");
    await marks[0]!.trigger("click");
    expect(asked(fetchMock).filter((a) => a.startsWith("PUT"))).toEqual(["PUT /admin/projects/4/tasks/12"]);
    expect(marks[1]!.attributes("disabled")).toBeDefined();
    kept(json({ ...openedMove.tasks[1]!, done: true, done_at: "2026-12-08T12:00:00Z" }));
    await flushPromises();
    expect(text(card("tasks").find(".bc-sub"))).toBe("2 of 2 done");
  });

  it("changes nothing when its window, or a task's, is closed by its own button", async () => {
    await open(openedMove);
    const close = async (from: () => DOMWrapper<Element>): Promise<void> => {
      const opened = next("shown.bs.modal");
      await from().trigger("click");
      await opened;
      const gone = next("hidden.bs.modal");
      await win().find(".modal-footer [data-bs-dismiss=modal]").trigger("click");
      await gone;
      expect(document.body.querySelector(".modal.show")).toBeNull();
    };
    const edit = () => wrapper!.find(".bc-head .bc-acts button");
    await close(edit);
    await close(() => card("tasks").find(".bc-acts button"));
    // It opens again after, which it would not were the page to think it open still.
    await close(edit);
    expect(asked(fetchMock).filter((a) => !a.startsWith("GET"))).toEqual([]);
    expect(useToastsStore().items).toEqual([]);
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

  // A window is of the project it was opened on, and none names the one it would be of next.
  it.each<[string, () => DOMWrapper<Element>]>([
    ["Edit project", () => wrapper!.find(".bc-head .bc-acts button")],
    ["Add a task", () => card("tasks").find(".bc-acts button")],
  ])("puts %s away as the address goes to another project", async (_what, from) => {
    const router = await open(openedMove, { [`GET /admin/projects/${openedBackups.id}`]: openedBackups });
    const opened = next("shown.bs.modal");
    await from().trigger("click");
    await opened;
    await router.push(`/projects/${openedBackups.id}`);
    await flushPromises();
    await new Promise((resolve) => setTimeout(resolve, 50));
    expect(wrapper!.get("h1 > span").text()).toBe(openedBackups.name);
    expect(document.body.querySelector(".modal.show")).toBeNull();
    expect(document.body.classList).not.toContain("modal-open");
  });

  // What was refused of the project left is not said of the one here now.
  it.each<[string, Opened, string, () => DOMWrapper<Element>]>([
    [
      "a task's mark",
      openedMove,
      "PUT /admin/projects/4/tasks/12",
      () => card("tasks").findAll("li button[aria-pressed]")[1]!,
    ],
    [
      "a milestone's invoice",
      openedPortal,
      "POST /admin/projects/2/milestones/21/invoices",
      () => card("milestones").find("tbody button"),
    ],
  ])("says nothing of %s refused once the address goes to another project", async (_what, of, key, from) => {
    let refused: (r: Response) => void = () => {};
    const router = await open(
      of,
      {
        [`GET /admin/projects/${openedBackups.id}`]: openedBackups,
        [key]: () => new Promise<Response>((resolve) => (refused = resolve)),
      },
      { ...manager, permissions: [...manager.permissions, "time.invoice"] },
    );
    await from().trigger("click");
    await router.push(`/projects/${openedBackups.id}`);
    await flushPromises();
    refused(json({ code: "conflict", error: "It is refused." }, 409));
    await flushPromises();
    expect(wrapper!.get("h1 > span").text()).toBe(openedBackups.name);
    expect(wrapper!.find(".alert-danger").exists()).toBe(false);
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

  // What comes of a project whose address has been left is about a page that is not there any more.
  it.each<[string, () => Response]>([
    ["found", () => json(openedMove)],
    ["not found", () => json({ code: "not_found", error: "There is no project 4." }, 404)],
    ["refused", () => json({ code: "internal_error", error: "internal error" }, 500)],
  ])("keeps to the one its address names when the one before it is %s late", async (_what, late) => {
    let before: (r: Response) => void = () => {};
    const router = await open(openedMove, {
      "GET /admin/projects/4": () => new Promise<Response>((resolve) => (before = resolve)),
      [`GET /admin/projects/${openedBackups.id}`]: openedBackups,
    });
    await router.push(`/projects/${openedBackups.id}`);
    await flushPromises();
    before(late());
    await flushPromises();
    expect(router.currentRoute.value.fullPath).toBe(`/projects/${openedBackups.id}`);
    expect(wrapper!.get("h1 > span").text()).toBe(openedBackups.name);
    expect(wrapper!.find(".alert-danger").exists()).toBe(false);
  });
});

describe("invoicing a project", () => {
  const invoicer: Staff = { ...manager, permissions: [...manager.permissions, "time.invoice"] };
  // The window's rows, each cell's words, and how the first line reads.
  const rows = () =>
    win()
      .findAll("tbody tr")
      .map((tr) => tr.findAll("td").map(text).join(" | "));
  const reads = () => text(win().find("[data-test=reads]"));
  const make = () => win().find("button[type=submit]");

  it("by the hour, puts the time chosen on a new draft, and opens it", async () => {
    const router = await open(
      openedMove,
      { "GET /admin/projects/4/unbilled": unbilledMove(), "POST /admin/projects/4/invoices": { id: 77 } },
      invoicer,
    );
    const button = wrapper!.findAll(".bc-head .bc-acts button").at(-1)!;
    expect(text(button)).toBe("Invoice unbilled time");
    expect(button.classes()).toContain("btn-primary");
    const shown = next("shown.bs.modal");
    await button.trigger("click");
    await shown;
    expect(router.currentRoute.value.query.invoice).toBe("1");
    expect(text(win().find(".modal-title"))).toBe("Invoice unbilled time");
    expect(text(win().find("p"))).toBe(
      "Choose the time to put on a new draft invoice for Kestrel Law. Nothing is sent until you send the draft.",
    );
    expect(rows()).toEqual([
      " | Dec 8 | Sam Ortiz | Move day: network and phonesVendor quotes for cabling | 1.25 | $156.25",
      " | Dec 2 | Sam Ortiz | No taskCalled the landlord | 0.42 | $52.13",
      " | Nov 25 | Priya Nair | Move day: network and phonesMove-day plan | 4 | $500.00",
      " | Nov 23 | Sam Ortiz | Survey new officeWalked the new office | 3 | $375.00",
    ]);
    expect(win().findAll("tfoot td").map(text)).toEqual(["", "Total", "", "", "8.67", "$1,083.38"]);
    expect(win().find("tbody input").attributes("aria-label")).toBe("Choose Tue, Dec 8");
    // One line for all of it, as the server writes it, over the days it was worked.
    expect(reads()).toBe(
      "Web development8.667 × $125.00 = $1,083.38Office move, network and phones, Nov 23–Dec 8 (time from the project)",
    );
    expect(text(make())).toBe("Make a draft for $1,083.38");
    // A line for each task, in the tasks' order, the time on no task last.
    await win().find("input[value=task]").setValue();
    expect(reads()).toBe(
      "Survey new office3 × $125.00 = $375.00Office move, network and phones (time from the project)and 2 more lines",
    );
    // A line for each entry, the oldest first; and what is not chosen is left off.
    await win().find("input[value=entry]").setValue();
    await win().findAll("tbody input").at(-1)!.setValue(false);
    expect(win().find("thead input").element).toHaveProperty("indeterminate", true);
    expect(reads()).toBe("Move day: network and phones4 × $125.00 = $500.00Nov 25 · Priya Nairand 2 more lines");
    expect(text(make())).toBe("Make a draft for $708.38");
    await make().trigger("submit");
    await flushPromises();
    expect(sent(fetchMock, "POST /admin/projects/4/invoices")).toEqual({ entries: [101, 105, 103], lines: "entry" });
    expect(router.currentRoute.value.fullPath).toBe("/invoices/drafts/77");
    expect(useToastsStore().items.at(-1)?.message).toBe("Made a draft of the time. Nothing is sent until you send it.");
  });

  it("opens Invoice unbilled time from the address, chooses all or none, and says what is refused", async () => {
    await open(
      openedMove,
      {
        "GET /admin/projects/4/unbilled": {
          ...unbilledMove(),
          overdue: { amount: 97500, count: 2, number: "INV-2026-0358", days: 1 },
        },
        "POST /admin/projects/4/invoices": () =>
          json({ code: "conflict", error: "Some of that time is invoiced already." }, 409),
      },
      invoicer,
      "/projects/4?invoice=1",
    );
    await vi.waitFor(() => expect(document.body.querySelector(".modal.show tbody tr")).not.toBeNull());
    expect(text(win().find("[data-test=overdue]"))).toBe(
      "Kestrel Law has $975.00 overdue on 2 invoices, the oldest INV-2026-0358, 1 day late. Worth settling before more time is invoiced.",
    );
    expect(win().find("[data-test=overdue] a").exists()).toBe(false);
    await win().find("thead input").setValue(false);
    expect(reads()).toBe("Choose the time to invoice.");
    expect(make().attributes("disabled")).toBeDefined();
    await win().find("thead input").setValue(true);
    await make().trigger("submit");
    await flushPromises();
    expect(text(win().find(".alert-danger"))).toBe("Some of that time is invoiced already.");
  });

  it("takes Invoice unbilled time's part of the address away as it is closed, and leaves the rest", async () => {
    const opened = next("shown.bs.modal");
    const router = await open(
      openedMove,
      { "GET /admin/projects/4/unbilled": unbilledMove() },
      invoicer,
      "/projects/4?invoice=1&from=time",
    );
    await opened;
    const gone = next("hidden.bs.modal");
    await win().find(".modal-footer [data-bs-dismiss=modal]").trigger("click");
    await gone;
    expect(router.currentRoute.value.fullPath).toBe("/projects/4?from=time");
    expect(asked(fetchMock).filter((a) => a.startsWith("POST"))).toEqual([]);
  });

  it("says the time on a draft, opens the draft, and lists the invoices billing it", async () => {
    const drafted: Opened = {
      ...openedMove,
      drafted_minutes: 435,
      invoiced_minutes: 60,
      entries: openedMove.entries.map((e) => ({ ...e, billed: e.id === 104 ? "paid" : e.billable ? "draft" : "" })),
      invoices: [
        {
          id: 77,
          number: null,
          status: "draft",
          issued_on: "2026-12-05",
          due_on: "2026-12-20",
          total: 81250,
          billed: 81250,
          minutes: 315,
        },
        {
          id: 70,
          number: "INV-2026-0350",
          status: "due",
          issued_on: "2026-11-01",
          due_on: "2026-11-16",
          total: 7500,
          billed: 7500,
          minutes: 60,
        },
      ],
      time: {
        free_minutes: 0,
        free_amount: 0,
        drafted_minutes: 315,
        drafted_amount: 81250,
        invoiced_minutes: 180,
        invoiced_amount: 37500,
      },
    };
    await open(drafted, {}, invoicer);
    expect(tiles()).toEqual([
      "Hours | 9.25 of 24 h | 39% of the budget",
      "On a draft invoice | $812.50 | 5.25 h at $125.00",
      "Invoiced | $375.00 | 3 h on 1 invoice",
      "Due | Feb 26, 2027 | in 3 months",
    ]);
    expect(wrapper!.find("a.bc-kpi-link").attributes("href")).toBe("/invoices/drafts/77");
    expect(text(wrapper!.find(".alert-info .flex-grow-1"))).toBe(
      "5.25 h are on a draft invoice for $812.50, made Dec 5. Sending it marks the time invoiced.",
    );
    expect(text(wrapper!.find(".alert-info a"))).toBe("Open the draft");
    expect(wrapper!.find(".alert-info a").attributes("href")).toBe("/invoices/drafts/77");
    // Nothing left to invoice, so there is no Invoice unbilled time.
    expect(wrapper!.findAll(".bc-head .bc-acts button").map(text)).toEqual(["Edit project"]);
    expect(time().map((r) => r.split(" | ").at(-1))).toEqual(["On a draft", "Not billable", "On a draft", "Paid"]);
    expect(
      card("invoices")
        .findAll("li")
        .map((li) => li.findAll(".fw-semibold, .small, .bc-money, .bc-badge").map(text).join(" | ")),
    ).toEqual([
      "Draft invoice | No number yet · made Dec 5 · 5.25 h | $812.50 | Draft",
      "INV-2026-0350 | Issued Nov 1 · 1 h | $75.00 | Overdue",
    ]);
    expect(
      card("invoices")
        .findAll("a")
        .map((a) => a.attributes("href")),
    ).toEqual(["/invoices/drafts/77", "/invoices/INV-2026-0350"]);
  });

  it("says what is billed and what is paid once all of its time is invoiced", async () => {
    const sentInvoice = {
      id: 70,
      number: "INV-2026-0350",
      status: "due" as const,
      issued_on: "2026-12-01",
      due_on: "2026-12-16",
      total: 53125,
      billed: 53125,
      minutes: 255,
    };
    await open(
      {
        ...openedMove,
        entries: openedMove.entries.map((e) => ({ ...e, billed: e.id === 104 ? "paid" : e.billable ? "due" : "" })),
        invoices: [
          sentInvoice,
          {
            ...sentInvoice,
            id: 69,
            number: "INV-2026-0349",
            status: "paid",
            total: 50000,
            billed: 50000,
            minutes: 240,
          },
        ],
        overdue: { amount: 97500, count: 1, number: "INV-2026-0358", days: 1 },
        time: {
          free_minutes: 0,
          free_amount: 0,
          drafted_minutes: 0,
          drafted_amount: 0,
          invoiced_minutes: 495,
          invoiced_amount: 103125,
        },
      },
      {},
      invoicer,
    );
    expect(tile("Not invoiced yet")).toBe("Not invoiced yet | $0.00 | 0 h at $125.00");
    expect(tile("Invoiced")).toBe("Invoiced | $1,031.25 | 8.25 h on 2 invoices");
    // Nothing waits, so nothing is amber and there is nothing to invoice.
    expect(wrapper!.find(".bc-kpi.warn").exists()).toBe(false);
    expect(wrapper!.findAll(".bc-head .bc-acts button").map(text)).toEqual(["Edit project"]);
    expect(time().map((r) => r.split(" | ").at(-1))).toEqual(["Billed", "Not billable", "Billed", "Paid"]);
    expect(card("invoices").findAll(".bc-badge").map(text)).toEqual(["Due", "Paid"]);
    expect(text(wrapper!.find("[data-test=overdue] .flex-grow-1"))).toBe(
      "Kestrel Law has $975.00 overdue on INV-2026-0358, 1 day late. Worth settling before more time is invoiced.",
    );
  });

  it("says when all of the time is on several drafts, and what is invoiced or due", async () => {
    const all: Opened = {
      ...openedMove,
      logged_minutes: 495,
      invoices: [
        {
          id: 78,
          number: null,
          status: "draft",
          issued_on: "2026-12-06",
          due_on: "",
          total: 60000,
          billed: 60000,
          minutes: 240,
        },
        {
          id: 77,
          number: null,
          status: "draft",
          issued_on: "2026-12-05",
          due_on: "",
          total: 43125,
          billed: 43125,
          minutes: 255,
        },
        {
          id: 71,
          number: "INV-2026-0351",
          status: "due",
          issued_on: "2026-12-01",
          due_on: "2026-12-31",
          total: 300000,
          billed: 0,
          minutes: 0,
        },
      ],
      time: {
        free_minutes: 0,
        free_amount: 0,
        drafted_minutes: 495,
        drafted_amount: 103125,
        invoiced_minutes: 0,
        invoiced_amount: 0,
      },
    };
    await open(all, {}, invoicer);
    expect(text(wrapper!.find(".alert-info .flex-grow-1"))).toBe(
      "All 8.25 h are on draft invoices for $1,031.25 in all, 2 drafts. Sending them marks the time invoiced.",
    );
    expect(wrapper!.find(".alert-info a").attributes("href")).toBe("/invoices/drafts/78");
    expect(card("invoices").findAll(".bc-badge").map(text)).toEqual(["Draft", "Draft", "Due"]);
    expect(card("invoices").findAll("li .small").map(text)).toEqual([
      "No number yet · made Dec 6 · 4 h",
      "No number yet · made Dec 5 · 4.25 h",
      "Issued Dec 1",
    ]);
  });

  it("warns of what the customer owes past due, with the invoice longest overdue", async () => {
    await open({ ...openedPortal, overdue: { amount: 240000, count: 1, number: "INV-2026-0371", days: 21 } });
    expect(text(wrapper!.find("[data-test=overdue] .flex-grow-1"))).toBe(
      "Copper & Vine has $2,400.00 overdue on INV-2026-0371, 21 days late. Worth settling before the next milestone is invoiced.",
    );
    expect(wrapper!.find("[data-test=overdue] a").attributes("href")).toBe("/invoices/INV-2026-0371");
  });

  it("at a fixed price, drafts a milestone's invoice, the next or the one chosen, and opens it", async () => {
    const partly: Opened = {
      ...openedPortal,
      to_invoice: 900000,
      milestones_left: 2,
      milestones: [
        { ...openedPortal.milestones[0]!, status: "invoiced" },
        { ...openedPortal.milestones[1]!, status: "drafted" },
        { ...openedPortal.milestones[2]!, status: "pending" },
        { id: 24, name: "Support", amount: 100000, due_on: "2026-11-30", waits_for: "", status: "paid" },
      ],
    };
    const router = await open(
      partly,
      {
        "POST /admin/projects/2/milestones/23/invoices": { id: 81 },
        "POST /admin/projects/2/milestones/22/invoices": () =>
          json({ code: "conflict", error: "Build is on an invoice already." }, 409),
      },
      invoicer,
    );
    expect(tile("Price")).toBe("Price | $12,000.00 | $3,000.00 invoiced (25%)");
    expect(
      card("milestones")
        .findAll("tbody tr")
        .map((tr) => tr.findAll("td").map(text).join(" | ")),
    ).toEqual([
      "Design | $3,000.00 | — | Billed | ",
      "Build | $6,000.00 | Jan 15, 2027 | On a draft | ",
      "Launch | $3,000.00 | When it launches | Pending | Invoice now",
      "Support | $1,000.00 | — | Paid | ",
    ]);
    const head = wrapper!.findAll(".bc-head .bc-acts button").at(-1)!;
    expect(text(head)).toBe("Invoice a milestone");
    await head.trigger("click");
    await flushPromises();
    expect(
      fetchMock.mock.calls.some(([u, i]) => i?.method === "POST" && String(u).endsWith("/milestones/23/invoices")),
    ).toBe(true);
    expect(router.currentRoute.value.fullPath).toBe("/invoices/drafts/81");
    expect(useToastsStore().items.at(-1)?.message).toBe("Made a draft for Launch. Nothing is sent until you send it.");
  });

  it("has Invoice a milestone alone for a role that invoices time but neither logs it nor manages projects", async () => {
    const biller: Staff = { ...viewer, permissions: ["customers.read", "time.invoice"] };
    await open(openedPortal, {}, biller);
    expect(wrapper!.findAll(".bc-head .bc-acts > *").map(text)).toEqual(["Invoice a milestone"]);
    wrapper!.unmount();
    wrapper = null;
    // The business's own is never invoiced.
    await open(openedBackups, {}, biller);
    expect(wrapper!.find(".bc-head .bc-acts").exists()).toBe(false);
  });

  it("drafts one milestone at a time, however quickly the next is pressed", async () => {
    let made: (r: Response) => void = () => {};
    const router = await open(
      openedPortal,
      {
        "POST /admin/projects/2/milestones/21/invoices": () => new Promise<Response>((resolve) => (made = resolve)),
        "POST /admin/projects/2/milestones/22/invoices": { id: 82 },
      },
      invoicer,
    );
    const buttons = card("milestones").findAll("tbody button");
    void buttons[0]!.trigger("click");
    await buttons[1]!.trigger("click");
    expect(asked(fetchMock).filter((a) => a.startsWith("POST"))).toEqual([
      "POST /admin/projects/2/milestones/21/invoices",
    ]);
    expect(card("milestones").findAll("tbody button:disabled")).toHaveLength(3);
    made(json({ id: 81 }));
    await flushPromises();
    expect(router.currentRoute.value.fullPath).toBe("/invoices/drafts/81");
  });

  it("says a draft was made after the address went to another project, and stays there", async () => {
    let made: (r: Response) => void = () => {};
    const router = await open(
      openedPortal,
      {
        [`GET /admin/projects/${openedBackups.id}`]: openedBackups,
        "POST /admin/projects/2/milestones/21/invoices": () => new Promise<Response>((resolve) => (made = resolve)),
      },
      invoicer,
    );
    await card("milestones").find("tbody button").trigger("click");
    await router.push(`/projects/${openedBackups.id}`);
    await flushPromises();
    made(json({ id: 81 }));
    await flushPromises();
    expect(router.currentRoute.value.fullPath).toBe(`/projects/${openedBackups.id}`);
    expect(useToastsStore().items.at(-1)?.message).toBe("Made a draft for Design. Nothing is sent until you send it.");
  });

  it("says why a milestone's invoice was refused", async () => {
    await open(
      { ...openedPortal },
      {
        "POST /admin/projects/2/milestones/21/invoices": () =>
          json({ code: "conflict", error: "Design is on an invoice already." }, 409),
      },
      invoicer,
    );
    await card("milestones").find("tbody button").trigger("click");
    await flushPromises();
    expect(text(wrapper!.find(".alert-danger"))).toBe("Design is on an invoice already.");
  });
});
