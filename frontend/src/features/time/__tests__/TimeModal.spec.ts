// SPDX-License-Identifier: Apache-2.0
import { DOMWrapper, flushPromises, mount, type VueWrapper } from "@vue/test-utils";
import { afterEach, beforeEach, describe, expect, it, vi } from "vitest";

import { answer, asked, held, sent, type Answers } from "@/__tests__/answer";
import { json, sam } from "@/__tests__/staff";
import type { Listed } from "@/features/time/api";
import TimeModal from "@/features/time/components/TimeModal.vue";
import { useAdminSessionStore, type Staff } from "@/stores/adminSession";

import { DAYS, choices, fleet, listed, running } from "./time";

const fetchMock = vi.fn<typeof fetch>();
beforeEach(() => vi.stubGlobal("fetch", fetchMock));
let wrapper: VueWrapper | null = null;
afterEach(() => {
  wrapper?.unmount();
  wrapper = null;
  fetchMock.mockReset();
  vi.unstubAllGlobals();
});

const admin: Staff = { ...sam, permissions: ["customers.read", "time.log", "time.edit_others"] };
const staff: Staff = { ...sam, role: "staff", permissions: ["customers.read", "time.log"] };

// once is when the window next says it has opened or closed: Bootstrap takes a moment over each. Ask for it before
// what opens or closes the window.
async function once(el: Element, event: "shown.bs.modal" | "hidden.bs.modal"): Promise<void> {
  await new Promise<void>((resolve) => el.addEventListener(event, () => resolve(), { once: true }));
  await flushPromises();
}
const win = () => new DOMWrapper(document.body.querySelector<HTMLElement>(".modal")!);
const labels = () =>
  win()
    .findAll("label")
    .map((l) => l.text().replace(/\s+/g, " ").trim());
function field(label: string): DOMWrapper<HTMLInputElement> {
  const found = win()
    .findAll("label")
    .find((l) => l.text().replace(/\s+/g, " ").trim() === label || l.text().trim().startsWith(`${label} (`));
  if (!found) {
    throw new Error(`no field ${label}`);
  }
  return win().find<HTMLInputElement>(`#${CSS.escape(found.attributes("for")!)}`);
}
const chosen = (label: string): string => {
  const select = field(label).element as unknown as HTMLSelectElement;
  return select.options[select.selectedIndex]?.text ?? "";
};
const options = (label: string): string[] =>
  field(label)
    .findAll("option")
    .map((o) => o.text().trim());
// under is what is said under a field: its refusal, else its help.
const under = (label: string): string =>
  field(label)
    .element.closest("[class*=col]")!
    .querySelector(".invalid-feedback, .form-text")
    ?.textContent?.replace(/\s+/g, " ")
    .trim() ?? "";
const footer = () =>
  win()
    .findAll(".modal-footer button")
    .map((b) => b.text().trim());
const button = (label: string) =>
  win()
    .findAll(".modal-footer button")
    .find((b) => b.text().trim() === label)!;

interface Props {
  mode: "add" | "edit" | "timer";
  entry?: Listed | null;
  project?: number | null;
  day?: string;
}

async function open(props: Props = { mode: "add" }, answers: Answers = {}, me: Staff = admin) {
  useAdminSessionStore().me = me;
  answer(fetchMock, { "GET /admin/time/choices": choices(), ...answers });
  wrapper = mount(TimeModal, { props: { open: false, ...props }, attachTo: document.body });
  const shown = once(win().element, "shown.bs.modal");
  await wrapper.setProps({ open: true });
  await shown;
  return wrapper;
}

async function submit(): Promise<void> {
  await win().get("form").trigger("submit");
  await flushPromises();
}

describe("Add time", () => {
  it("asks who, the day, the project and its task, the hours, a note and whether it is billable, as drawn", async () => {
    await open({ mode: "add", project: 4 });
    expect(win().get(".modal-title").text()).toBe("Add time");
    expect(asked(fetchMock)).toEqual(["GET /admin/time/choices"]);
    expect(labels()).toEqual(["Who", "Date", "Project", "Task", "Hours", "Note (optional)", "Billable"]);
    expect(options("Who")).toEqual(["Lee Chen", "Priya Nair", "Sam Ortiz"]);
    expect(chosen("Who")).toBe("Sam Ortiz");
    expect(field("Who").attributes("disabled")).toBeUndefined();
    expect(under("Who")).toBe("Admins and Billing can add time for anyone.");
    expect(field("Date").element.value).toBe(DAYS[6]);
    expect(field("Date").attributes("max")).toBe(DAYS[6]);
    expect(options("Project")).toEqual([
      "No project",
      "Fleet dashboard, version 2 · Copperline Logistics",
      "Moving billing to BillCycle · internal",
      "Office move, network and phones · Kestrel Law",
      "Patient portal integration · Harbor & Pine Dental",
    ]);
    expect(chosen("Project")).toBe("Office move, network and phones · Kestrel Law");
    // The first task not done.
    expect(options("Task")).toEqual(["Survey new office", "Cabling plan and order"]);
    expect(chosen("Task")).toBe("Cabling plan and order");
    expect(under("Hours")).toBe("Or a start and end, such as 1:00–2:30");
    expect(win().get(".input-group-text").text()).toBe("h");
    expect(field("Billable").element.checked).toBe(true);
    expect(field("Billable").attributes("disabled")).toBeUndefined();
    expect(under("Billable")).toBe("Invoiced at $125.00 an hour, the project's rate.");
    expect(footer()).toEqual(["Cancel", "Add another", "Add time"]);
    expect(document.activeElement).toBe(field("Hours").element);
  });

  it("says what billable is for each kind of project, and lists a fixed price's milestones as its tasks", async () => {
    await open();
    expect(chosen("Project")).toBe("No project");
    expect(labels()).not.toContain("Task");
    expect(field("Billable").element.checked).toBe(false);
    expect(field("Billable").attributes("disabled")).toBeDefined();
    expect(under("Billable")).toBe("Time on no project is not billable.");

    await field("Project").setValue(String(fleet.id));
    expect(options("Milestone")).toEqual(["Design", "Build"]);
    expect(chosen("Milestone")).toBe("Design");
    expect(field("Billable").element.checked).toBe(true);
    expect(field("Billable").attributes("disabled")).toBeDefined();
    expect(under("Billable")).toBe("In the price: a fixed price's time counts against its budget.");

    await field("Project").setValue("2");
    expect(options("Task")).toEqual(["Templates and branding"]);
    expect(field("Billable").element.checked).toBe(false);
    expect(under("Billable")).toBe("An internal project's time is never billable.");

    // A project with no tasks asks for none; by the hour, billable may be switched off.
    await field("Project").setValue("1");
    expect(labels()).not.toContain("Task");
    await field("Billable").setValue(false);
    await field("Hours").setValue("2");
    answer(fetchMock, { "POST /admin/time": () => json(listed({ minutes: 120 }), 201) });
    await submit();
    expect(sent(fetchMock, "POST /admin/time")).toEqual({
      staff: sam.id,
      worked_on: DAYS[6],
      project: 1,
      task: null,
      milestone: null,
      minutes: 120,
      note: "",
      billable: false,
    });
  });

  it("logs a fixed price's time against its milestone, for somebody else, on another day", async () => {
    await open({ mode: "add", day: DAYS[2] });
    expect(field("Date").element.value).toBe(DAYS[2]);
    await field("Who").setValue("5");
    await field("Project").setValue(String(fleet.id));
    await field("Milestone").setValue("32");
    await field("Hours").setValue("1,5");
    await field("Note (optional)").setValue("Wireframes");
    answer(fetchMock, { "POST /admin/time": () => json(listed({ staff_id: 5, minutes: 90 }), 201) });
    await submit();
    expect(sent(fetchMock, "POST /admin/time")).toEqual({
      staff: 5,
      worked_on: DAYS[2],
      project: fleet.id,
      task: null,
      milestone: 32,
      minutes: 90,
      note: "Wireframes",
      billable: true,
    });
    expect(wrapper!.emitted("saved")).toEqual([[listed({ staff_id: 5, minutes: 90 }), "Priya Nair", false]]);
  });

  it("starts on today for a day to come", async () => {
    await open({ mode: "add", day: "2026-12-09" });
    expect(field("Date").element.value).toBe(DAYS[6]);
  });

  it("lets staff log only their own time, sending nobody else", async () => {
    await open({ mode: "add" }, {}, staff);
    expect(field("Who").attributes("disabled")).toBeDefined();
    await field("Hours").setValue("0.25");
    answer(fetchMock, { "POST /admin/time": () => json(listed({ staff_id: sam.id, minutes: 15 }), 201) });
    await submit();
    expect(sent(fetchMock, "POST /admin/time")).toMatchObject({ staff: null, minutes: 15 });
    expect(wrapper!.emitted("saved")![0]![1]).toBe("Sam Ortiz");
  });

  it("keeps the window open for another, with the same person, day and project", async () => {
    await open({ mode: "add", project: 4 });
    await field("Hours").setValue("1");
    await field("Note (optional)").setValue("Cable run");
    answer(fetchMock, { "POST /admin/time": () => json(listed({ minutes: 60 }), 201) });
    await button("Add another").trigger("click");
    await flushPromises();
    expect(wrapper!.emitted("saved")![0]![2]).toBe(true);
    expect(field("Hours").element.value).toBe("");
    expect(field("Note (optional)").element.value).toBe("");
    expect(chosen("Project")).toBe("Office move, network and phones · Kestrel Law");
    expect(document.activeElement).toBe(field("Hours").element);
  });

  it("keeps what is typed of the next while one is being kept", async () => {
    await open({ mode: "add", project: 4 });
    await field("Hours").setValue("1");
    await field("Note (optional)").setValue("Cable run");
    const saving = held();
    answer(fetchMock, { "POST /admin/time": saving.answer });
    await button("Add another").trigger("click");
    await field("Note (optional)").setValue("Patch panel");
    await saving.give(json(listed({ minutes: 60 }), 201));
    expect(field("Hours").element.value).toBe("");
    expect(field("Note (optional)").element.value).toBe("Patch panel");
  });

  it("refuses hours it cannot read, sending nothing", async () => {
    await open();
    await field("Hours").setValue("about two");
    await submit();
    expect(asked(fetchMock)).toEqual(["GET /admin/time/choices"]);
    expect(field("Hours").classes()).toContain("is-invalid");
    expect(under("Hours")).toBe("Type the hours, such as 1.5 or 1:30, or a start and end, such as 1:00–2:30.");
  });

  it("says what the server refused, beside its field or over the form", async () => {
    await open(
      { mode: "add" },
      {
        "POST /admin/time": () =>
          json({ code: "validation_failed", error: "Time is at least a minute.", details: { field: "minutes" } }, 422),
      },
    );
    // No hours at all is the server's to refuse.
    await submit();
    expect(sent(fetchMock, "POST /admin/time")).toMatchObject({ minutes: 0 });
    expect(under("Hours")).toBe("Time is at least a minute.");
    answer(fetchMock, {
      "POST /admin/time": () =>
        json({ code: "validation_failed", error: "That task is done.", details: { field: "task" } }, 422),
    });
    await field("Project").setValue("4");
    await field("Hours").setValue("1");
    await submit();
    expect(field("Task").classes()).toContain("is-invalid");
    expect(under("Task")).toBe("That task is done.");
    answer(fetchMock, {
      "POST /admin/time": () =>
        json({ code: "validation_failed", error: "No milestone.", details: { field: "milestone" } }, 422),
    });
    await field("Project").setValue(String(fleet.id));
    await submit();
    expect(under("Milestone")).toBe("No milestone.");
    answer(fetchMock, { "POST /admin/time": () => json({ code: "forbidden", error: "Not yours." }, 403) });
    await submit();
    expect(win().get(".alert-danger").text()).toBe("Not yours.");
    for (const [what, label] of [
      ["staff", "Who"],
      ["worked_on", "Date"],
      ["project", "Project"],
      ["note", "Note (optional)"],
    ]) {
      answer(fetchMock, {
        "POST /admin/time": () =>
          json({ code: "validation_failed", error: `Not ${what}.`, details: { field: what } }, 422),
      });
      await submit();
      expect(under(label!)).toBe(`Not ${what}.`);
      expect(win().find(".alert-danger").exists()).toBe(false);
    }
  });

  it("says when what it offers cannot be read, and keeps what it read for the next time", async () => {
    await open(
      { mode: "add" },
      { "GET /admin/time/choices": () => json({ code: "internal", error: "Try again." }, 500) },
    );
    expect(win().get(".alert-danger").text()).toBe("Try again.");
    expect(win().find("select").exists()).toBe(false);
    expect(button("Add time").attributes("disabled")).toBeDefined();
    // Sent all the same, by Enter, it sends nothing.
    await submit();
    expect(asked(fetchMock)).toEqual(["GET /admin/time/choices"]);
    const hidden = once(win().element, "hidden.bs.modal");
    await wrapper!.setProps({ open: false });
    await hidden;
    expect(wrapper!.emitted("closed")).toHaveLength(1);
    answer(fetchMock, { "GET /admin/time/choices": choices() });
    const shown = once(win().element, "shown.bs.modal");
    await wrapper!.setProps({ open: true });
    await shown;
    expect(win().find(".alert-danger").exists()).toBe(false);
    expect(options("Who")).toHaveLength(3);
    // Closed and opened again at once, it opens again once it has closed, and asks for nothing again.
    const again = once(win().element, "shown.bs.modal");
    await wrapper!.setProps({ open: false });
    await flushPromises();
    await wrapper!.setProps({ open: true });
    await again;
    expect(asked(fetchMock)).toEqual(["GET /admin/time/choices", "GET /admin/time/choices"]);
  });
});

describe("Edit time", () => {
  it("shows the time as it was logged, and saves every field of it", async () => {
    await open({ mode: "edit", entry: listed() });
    expect(win().get(".modal-title").text()).toBe("Edit time");
    expect(chosen("Who")).toBe("Lee Chen");
    expect(field("Date").element.value).toBe(DAYS[3]);
    expect(chosen("Project")).toBe("Office move, network and phones · Kestrel Law");
    expect(chosen("Task")).toBe("Cabling plan and order");
    expect(field("Hours").element.value).toBe("1.5");
    expect(field("Note (optional)").element.value).toBe("Patch panel labels");
    expect(footer()).toEqual(["Cancel", "Save"]);
    await field("Hours").setValue("1:45");
    answer(fetchMock, { "PUT /admin/time/70": () => json(listed({ minutes: 105 })) });
    await submit();
    expect(sent(fetchMock, "PUT /admin/time/70")).toEqual({
      staff: 2,
      worked_on: DAYS[3],
      project: 4,
      task: 41,
      milestone: null,
      minutes: 105,
      note: "Patch panel labels",
      billable: true,
    });
    expect(wrapper!.emitted("saved")).toEqual([[listed({ minutes: 105 }), "Lee Chen", false]]);
  });

  it("keeps time on a project marked done since, with its task, and names somebody no longer offered", async () => {
    const done = { ...fleet, id: 8, name: "Brand refresh", status: "done" as const };
    await open({
      mode: "edit",
      entry: listed({
        staff_id: 9,
        person: { id: 9, name: "Jo Park" },
        project_id: 8,
        task_id: null,
        milestone_id: 81,
        project: done,
        task: null,
        milestone: { id: 81, name: "Launch" },
      }),
    });
    expect(chosen("Who")).toBe("Jo Park");
    expect(chosen("Project")).toBe("Brand refresh · Copperline Logistics");
    expect(options("Milestone")).toEqual(["Launch"]);
    expect(chosen("Milestone")).toBe("Launch");
  });

  it("keeps time on a project by the hour marked done since, with its task", async () => {
    const done = { ...fleet, id: 8, name: "Old move", billing: "hourly" as const, status: "done" as const };
    await open({
      mode: "edit",
      entry: listed({ project_id: 8, task_id: 88, project: done, task: { id: 88, name: "Pack" } }),
    });
    expect(options("Task")).toEqual(["Pack"]);
    // Opened again for the same time with no task, it offers none.
    await wrapper!.setProps({ entry: listed({ project_id: 8, task_id: null, project: done, task: null }) });
    const hidden = once(win().element, "hidden.bs.modal");
    await wrapper!.setProps({ open: false });
    await hidden;
    const shown = once(win().element, "shown.bs.modal");
    await wrapper!.setProps({ open: true });
    await shown;
    expect(labels()).not.toContain("Task");
  });
});

describe("Start timer", () => {
  it("asks only what the timer is on, its note and whether it is billable, and starts it", async () => {
    await open({ mode: "timer", project: 4 });
    expect(win().get(".modal-title").text()).toBe("Start timer");
    expect(labels()).toEqual(["Project", "Task", "Note (optional)", "Billable"]);
    expect(footer()).toEqual(["Cancel", "Start timer"]);
    expect(document.activeElement).toBe(field("Project").element);
    await field("Project").setValue(String(fleet.id));
    await field("Note (optional)").setValue("Kickoff");
    answer(fetchMock, { "POST /admin/timers": () => json(running({ id: 12 }), 201) });
    await submit();
    expect(sent(fetchMock, "POST /admin/timers")).toEqual({
      project: fleet.id,
      task: null,
      milestone: 31,
      note: "Kickoff",
      billable: true,
    });
    expect(wrapper!.emitted("started")).toEqual([[running({ id: 12 })]]);
  });

  it("starts one on a task", async () => {
    await open({ mode: "timer" });
    await field("Project").setValue("4");
    answer(fetchMock, { "POST /admin/timers": () => json(running({ id: 12 }), 201) });
    await submit();
    expect(sent(fetchMock, "POST /admin/timers")).toMatchObject({ project: 4, task: 41, milestone: null });
  });

  it("says why a timer could not start", async () => {
    await open(
      { mode: "timer" },
      {
        "POST /admin/timers": () => json({ code: "conflict", error: "Your timer is already running." }, 409),
      },
    );
    await submit();
    expect(win().get(".alert-danger").text()).toBe("Your timer is already running.");
    expect(wrapper!.emitted("started")).toBeUndefined();
  });
});
