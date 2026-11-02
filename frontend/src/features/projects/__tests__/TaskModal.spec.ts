// SPDX-License-Identifier: Apache-2.0
import { DOMWrapper, flushPromises, mount, type VueWrapper } from "@vue/test-utils";
import { afterEach, beforeEach, describe, expect, it, vi } from "vitest";

import { answer, asked, type Answers } from "@/__tests__/answer";
import { json } from "@/__tests__/staff";
import type { Task } from "@/features/projects/api";
import TaskModal from "@/features/projects/components/TaskModal.vue";

import { openedMove } from "./projects";

const fetchMock = vi.fn<typeof fetch>();
beforeEach(() => vi.stubGlobal("fetch", fetchMock));
let wrapper: VueWrapper | null = null;
afterEach(() => {
  wrapper?.unmount();
  wrapper = null;
  fetchMock.mockReset();
  vi.unstubAllGlobals();
});

const [survey] = openedMove.tasks;
const win = () => new DOMWrapper(document.body.querySelector<HTMLElement>(".modal")!);
const remove = () => win().get(".btn-outline-danger");

async function open(task: Task | null, answers: Answers = {}): Promise<VueWrapper> {
  answer(fetchMock, answers);
  wrapper = mount(TaskModal, { props: { open: false, projectId: 4, task }, attachTo: document.body });
  const shown = new Promise<void>((resolve) =>
    win().element.addEventListener("shown.bs.modal", () => resolve(), { once: true }),
  );
  await wrapper.setProps({ open: true });
  await shown;
  return wrapper;
}

describe("a task's window", () => {
  it("puts the pointer in the name, and says nothing was done when it is closed", async () => {
    const w = await open(null);
    expect(document.activeElement).toBe(win().get("input").element);
    expect(win().find(".btn-outline-danger").exists()).toBe(false);
    const gone = new Promise<void>((resolve) =>
      win().element.addEventListener("hidden.bs.modal", () => resolve(), { once: true }),
    );
    await win().get(".modal-footer [data-bs-dismiss=modal]").trigger("click");
    await gone;
    expect(w.emitted("update:open")).toEqual([[false]]);
    expect(w.emitted("saved")).toBeUndefined();
    expect(asked(fetchMock)).toEqual([]);
  });

  it("adds a task once, however often it is sent before the answer comes", async () => {
    let answered: (r: Response) => void = () => {};
    const w = await open(null, {
      "POST /admin/projects/4/tasks": () => new Promise<Response>((resolve) => (answered = resolve)),
    });
    await win().get("input").setValue("Label the cables");
    void win().get("form").trigger("submit");
    await win().get("form").trigger("submit");
    expect(asked(fetchMock)).toEqual(["POST /admin/projects/4/tasks"]);
    const added = { id: 13, name: "Label the cables", done: false, done_at: null };
    answered(json(added, 201));
    await flushPromises();
    expect(w.emitted("saved")).toEqual([[added, true]]);
  });

  it("removes a task once, and keeps it, saying why, where it is refused", async () => {
    let answered: (r: Response) => void = () => {};
    const w = await open(survey!, {
      "DELETE /admin/projects/4/tasks/11": () => new Promise<Response>((resolve) => (answered = resolve)),
    });
    void remove().trigger("click");
    await remove().trigger("click");
    expect(asked(fetchMock)).toEqual(["DELETE /admin/projects/4/tasks/11"]);
    answered(json({ code: "conflict", error: "Survey new office has time on it." }, 409));
    await flushPromises();
    expect(win().get(".alert-danger").text()).toBe("Survey new office has time on it.");
    expect(w.emitted("removed")).toBeUndefined();
    expect(remove().attributes("disabled")).toBeUndefined();
    // The refusal goes as it is tried again.
    void remove().trigger("click");
    await flushPromises();
    expect(win().find(".alert-danger").exists()).toBe(false);
    answered(new Response(null, { status: 204 }));
    await flushPromises();
    expect(w.emitted("removed")).toEqual([[survey]]);
  });
});
