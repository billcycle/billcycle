// SPDX-License-Identifier: Apache-2.0
import { DOMWrapper, flushPromises, mount, type VueWrapper } from "@vue/test-utils";
import { afterEach, beforeEach, describe, expect, it, vi } from "vitest";

import { answer, asked, type Answers } from "@/__tests__/answer";
import { json } from "@/__tests__/staff";
import type { TimeChosen, Unbilled } from "@/features/projects/api";
import InvoiceTimeModal from "@/features/projects/components/InvoiceTimeModal.vue";

import { unbilledMove } from "./projects";

const fetchMock = vi.fn<typeof fetch>();
const send = vi.fn<(project: number, chosen: TimeChosen) => Promise<void>>();
// Days are said as this year's, which leaves the year out, so the clock is held at a day in the year they are of.
beforeEach(() => {
  vi.stubGlobal("fetch", fetchMock);
  vi.setSystemTime(new Date(2026, 11, 8, 12, 0));
  send.mockResolvedValue(undefined);
});
let wrapper: VueWrapper | null = null;
afterEach(() => {
  wrapper?.unmount();
  wrapper = null;
  fetchMock.mockReset();
  send.mockReset();
  vi.unstubAllGlobals();
  vi.useRealTimers();
});

// cabling is another project of the same customer with time to invoice: an hour, on no task.
const cabling: Unbilled = {
  ...unbilledMove(),
  project: { ...unbilledMove().project, id: 8, name: "Cabling" },
  line: "Cabling",
  tasks: [],
  entries: [{ ...unbilledMove().entries[1]!, id: 201, minutes: 60, note: "Drew the runs", amount: 12500 }],
};
const both = [
  { id: 4, name: "Office move, network and phones" },
  { id: 8, name: "Cabling" },
];

const win = () => new DOMWrapper(document.body.querySelector<HTMLElement>(".modal")!);
const text = (w: { text(): string }): string => w.text().replace(/\s+/g, " ").trim();
const rows = () => win().findAll("tbody tr");
const boxes = () => win().findAll<HTMLInputElement>("tbody input");
const make = () => win().find("button[type=submit]");
const reads = () => text(win().find("[data-test=reads]"));

// open opens the window as the invoice editor's Time from a project does, or, with no projects to choose among, as a
// project's page does.
async function open(props: { projects?: typeof both; adding?: boolean } = {}, answers: Answers = {}) {
  answer(fetchMock, {
    "GET /admin/projects/4/unbilled": unbilledMove(),
    "GET /admin/projects/8/unbilled": cabling,
    ...answers,
  });
  wrapper = mount(InvoiceTimeModal, { props: { open: false, project: 4, send, ...props }, attachTo: document.body });
  const shown = new Promise<void>((resolve) =>
    win().element.addEventListener("shown.bs.modal", () => resolve(), { once: true }),
  );
  await wrapper.setProps({ open: true });
  await shown;
  await flushPromises();
  return wrapper;
}

describe("Invoice unbilled time", () => {
  it("in the invoice editor, says the time goes on that draft, and offers the customer's projects", async () => {
    await open({ projects: both, adding: true });
    expect(text(win().find("p"))).toBe(
      "Choose the time to put on this draft for Kestrel Law. Nothing is sent until you send the draft.",
    );
    expect(text(make())).toBe("Add $1,083.38 to the draft");
    const project = win().find("select");
    expect(
      win()
        .find(`label[for="${project.attributes("id")}"]`)
        .text(),
    ).toBe("Project");
    expect(project.findAll("option").map((o) => o.text())).toEqual(["Office move, network and phones", "Cabling"]);
    expect(project.element.value).toBe("4");
    // Another chosen offers its time, all of it chosen, and is the one the draft is told of.
    await project.setValue("8");
    await flushPromises();
    expect(rows().map(text)).toEqual(["Dec 2Sam OrtizNo taskDrew the runs1$125.00"]);
    expect(reads()).toBe("Cabling1 × $125.00 = $125.00Cabling, Dec 2 (time from the project)");
    await win().find("form").trigger("submit");
    await flushPromises();
    expect(send).toHaveBeenCalledExactlyOnceWith(8, { entries: [201], lines: "all" });
  });

  it("asks for no project where there is one", async () => {
    await open({ projects: both.slice(0, 1), adding: true });
    expect(win().find("select").exists()).toBe(false);
    expect(asked(fetchMock)).toEqual(["GET /admin/projects/4/unbilled"]);
  });

  // The time of the project chosen before is for nobody to invoice once another is chosen.
  it.each<[string, () => Response]>([
    ["read", () => json(unbilledMove())],
    ["refused", () => json({ code: "internal_error", error: "internal error" }, 500)],
  ])("keeps to the project chosen when the time of the one before it is %s late", async (_what, late) => {
    let before: (r: Response) => void = () => {};
    await open(
      { projects: both, adding: true },
      { "GET /admin/projects/4/unbilled": () => new Promise<Response>((resolve) => (before = resolve)) },
    );
    await win().find("select").setValue("8");
    await flushPromises();
    before(late());
    await flushPromises();
    expect(rows()).toHaveLength(1);
    expect(win().find(".alert-danger").exists()).toBe(false);
  });

  it("says why the time could not be read, with nothing to invoice until it is", async () => {
    await open(
      { projects: both, adding: true },
      { "GET /admin/projects/4/unbilled": () => json({ code: "conflict", error: "The project is done." }, 409) },
    );
    expect(text(win().find(".alert-danger"))).toBe("The project is done.");
    expect(win().find("table").exists()).toBe(false);
    expect(make().attributes("disabled")).toBeDefined();
    // Another project's time is read afresh, and what was said of the first goes.
    await win().find("select").setValue("8");
    await flushPromises();
    expect(win().find(".alert-danger").exists()).toBe(false);
    expect(rows()).toHaveLength(1);
  });

  it("says when all of the time is on an invoice already", async () => {
    await open({}, { "GET /admin/projects/4/unbilled": { ...unbilledMove(), tasks: [], entries: [] } });
    expect(win().find("table").exists()).toBe(false);
    expect(text(win().find(".modal-body .border"))).toBe("All of the time is on an invoice already.");
    expect(make().attributes("disabled")).toBeDefined();
  });

  it("takes an entry off and puts it back, and says what the line comes to each time", async () => {
    await open();
    await boxes()[3]!.setValue(false);
    expect(text(make())).toBe("Make a draft for $708.38");
    expect(win().find<HTMLInputElement>("thead input").element.checked).toBe(false);
    await boxes()[3]!.setValue(true);
    expect(text(make())).toBe("Make a draft for $1,083.38");
    expect(win().find<HTMLInputElement>("thead input").element.checked).toBe(true);
  });

  it("makes no draft of nothing, nor two of one press", async () => {
    let made: () => void = () => {};
    send.mockReturnValue(new Promise<void>((resolve) => (made = resolve)));
    await open();
    await win().find("thead input").setValue(false);
    // Enter in the window sends its form, whatever its button says.
    await win().find("form").trigger("submit");
    expect(send).not.toHaveBeenCalled();
    await win().find("thead input").setValue(true);
    void win().find("form").trigger("submit");
    await win().find("form").trigger("submit");
    expect(send).toHaveBeenCalledTimes(1);
    expect(make().attributes("disabled")).toBeDefined();
    made();
    await flushPromises();
    expect(make().attributes("disabled")).toBeUndefined();
  });

  it("closed by its own button, says so to the page", async () => {
    const w = await open();
    const gone = new Promise<void>((resolve) =>
      win().element.addEventListener("hidden.bs.modal", () => resolve(), { once: true }),
    );
    await win().find(".modal-footer [data-bs-dismiss=modal]").trigger("click");
    await gone;
    expect(w.emitted("update:open")).toEqual([[false]]);
    expect(send).not.toHaveBeenCalled();
  });
});
