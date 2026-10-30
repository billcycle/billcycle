// SPDX-License-Identifier: Apache-2.0
import { DOMWrapper, flushPromises, mount, type VueWrapper } from "@vue/test-utils";
import { afterEach, beforeEach, describe, expect, it, vi } from "vitest";

import { answer, sent, type Answers } from "@/__tests__/answer";
import { json } from "@/__tests__/staff";
import VoidNoteModal from "@/features/credit-notes/components/VoidNoteModal.vue";

import { creditNote } from "./creditNotes";

const fetchMock = vi.fn<typeof fetch>();
beforeEach(() => vi.stubGlobal("fetch", fetchMock));
let wrapper: VueWrapper | null = null;
afterEach(() => {
  wrapper?.unmount();
  wrapper = null;
  fetchMock.mockReset();
  vi.unstubAllGlobals();
});

const VOID = "PUT /admin/credit-notes/CN-2026-0007/void";
const voided = creditNote({
  status: "void",
  unused: 0,
  taken_back: 15_000,
  voided_on: "2026-12-08",
  voided_at: "2026-12-08T17:00:00Z",
  voided_by: "Sam Ortiz",
});
const refused = (error: string, field?: string) => () =>
  json({ error, code: "validation", details: field ? { field } : {} }, 422);

// once is when the window next says it has opened or closed: Bootstrap takes a moment over each.
async function once(el: Element, event: "shown.bs.modal" | "hidden.bs.modal"): Promise<void> {
  await new Promise<void>((resolve) => el.addEventListener(event, () => resolve(), { once: true }));
  await flushPromises();
}
const win = () => new DOMWrapper(document.body.querySelector<HTMLElement>(".modal")!);
const confirm = () => win().get<HTMLInputElement>("input");
const voidButton = () => win().get<HTMLButtonElement>(".modal-footer .btn-danger");
const feedback = () =>
  win()
    .findAll(".invalid-feedback")
    .map((f) => f.text());
async function submit(): Promise<void> {
  await win().get("form").trigger("submit");
  await flushPromises();
}

async function open(answers: Answers = { [VOID]: voided }) {
  answer(fetchMock, answers);
  wrapper = mount(VoidNoteModal, {
    props: { open: false, number: "CN-2026-0007", left: "$150.00" },
    attachTo: document.body,
  });
  const shown = once(win().element, "shown.bs.modal");
  await wrapper.setProps({ open: true });
  await shown;
  return wrapper;
}

describe("the credit note's void window", () => {
  it("says what voiding takes back, and waits for the number to be typed", async () => {
    await open();
    expect(win().get(".modal-title").text()).toBe("Void CN-2026-0007?");
    expect(win().get(".modal-body p").text()).toBe(
      "The $150.00 left stops being account credit, and what invoices took of it stays with them. The number stays " +
        "used, so the year’s numbers keep no gaps. This cannot be undone: to give credit again, issue a new credit note.",
    );
    expect(win().get("label").text()).toBe("Type CN-2026-0007 to confirm");
    expect(win().get("label b").text()).toBe("CN-2026-0007");
    expect(confirm().attributes("placeholder")).toBe("CN-2026-0007");
    expect(
      win()
        .findAll(".modal-footer button")
        .map((b) => b.text()),
    ).toEqual(["Cancel", "Void credit note"]);
    expect(voidButton().element.disabled).toBe(true);
    await confirm().setValue("CN-2026-000");
    expect(voidButton().element.disabled).toBe(true);
    // Enter in the field sends nothing until the number is typed.
    await submit();
    expect(fetchMock).not.toHaveBeenCalled();
    await confirm().setValue(" CN-2026-0007 ");
    expect(voidButton().element.disabled).toBe(false);
  });

  it("voids the credit note, and says so once the window has closed", async () => {
    const w = await open();
    await confirm().setValue("CN-2026-0007");
    const hidden = once(win().element, "hidden.bs.modal");
    await submit();
    expect(sent(fetchMock, VOID)).toEqual({ confirm: "CN-2026-0007" });
    expect(w.emitted("voided")).toBeUndefined();
    await hidden;
    expect(w.emitted("voided")).toEqual([[voided]]);
  });

  it("tells of a credit note voided after the window was closed while it was being voided", async () => {
    let release: (r: Response) => void = () => {};
    const w = await open({
      [VOID]: () => new Promise<Response>((resolve) => (release = resolve)) as unknown as Response,
    });
    await confirm().setValue("CN-2026-0007");
    await submit();
    const hidden = once(win().element, "hidden.bs.modal");
    await win().get('[data-bs-dismiss="modal"]').trigger("click");
    await hidden;
    expect(w.emitted("voided")).toBeUndefined();
    release(json(voided));
    await flushPromises();
    expect(w.emitted("voided")).toEqual([[voided]]);
  });

  it("says under the field what the server refused in it until it is changed, and anything else under it", async () => {
    const w = await open({ [VOID]: refused("Type CN-2026-0007 to confirm.", "confirm") });
    await confirm().setValue("CN-2026-0007");
    await submit();
    expect(feedback()).toEqual(["Type CN-2026-0007 to confirm."]);
    expect(confirm().classes()).toContain("is-invalid");
    await confirm().setValue("CN-2026-0007 ");
    expect(feedback()).toEqual([]);

    answer(fetchMock, {
      [VOID]: () => json({ error: "Nothing is left of CN-2026-0007 to void.", code: "conflict" }, 409),
    });
    await submit();
    expect(win().get(".alert-danger").text()).toBe("Nothing is left of CN-2026-0007 to void.");
    expect(feedback()).toEqual([]);
    // Changing the field leaves a refusal that is not about it standing.
    await confirm().setValue("CN-2026-0007");
    expect(win().get(".alert-danger").text()).toBe("Nothing is left of CN-2026-0007 to void.");
    expect(w.emitted("voided")).toBeUndefined();
  });

  it("voids once however often it is asked while voiding", async () => {
    let release: (r: Response) => void = () => {};
    await open({ [VOID]: () => new Promise<Response>((resolve) => (release = resolve)) as unknown as Response });
    await confirm().setValue("CN-2026-0007");
    await win().get("form").trigger("submit");
    expect(voidButton().element.disabled).toBe(true);
    await win().get("form").trigger("submit");
    expect(fetchMock).toHaveBeenCalledTimes(1);
    const hidden = once(win().element, "hidden.bs.modal");
    release(json(voided));
    await flushPromises();
    await hidden;
  });

  it("starts empty each time it opens, and says nothing of a window closed without voiding", async () => {
    const w = await open();
    await confirm().setValue("CN-2026-0007");
    const hidden = once(win().element, "hidden.bs.modal");
    await win().get(".modal-footer button").trigger("click");
    await hidden;
    expect(w.emitted("voided")).toBeUndefined();
    await w.setProps({ open: false });
    const shown = once(win().element, "shown.bs.modal");
    await w.setProps({ open: true });
    await shown;
    expect(confirm().element.value).toBe("");
    expect(voidButton().element.disabled).toBe(true);
  });
});
