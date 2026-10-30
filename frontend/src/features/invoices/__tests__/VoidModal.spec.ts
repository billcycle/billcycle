// SPDX-License-Identifier: Apache-2.0
import { DOMWrapper, flushPromises, mount, type VueWrapper } from "@vue/test-utils";
import { afterEach, beforeEach, describe, expect, it, vi } from "vitest";

import { answer, sent, type Answers } from "@/__tests__/answer";
import { json } from "@/__tests__/staff";
import VoidModal from "@/features/invoices/components/VoidModal.vue";

import { sentInvoice } from "./invoices";

const fetchMock = vi.fn<typeof fetch>();
beforeEach(() => vi.stubGlobal("fetch", fetchMock));
let wrapper: VueWrapper | null = null;
afterEach(() => {
  wrapper?.unmount();
  wrapper = null;
  fetchMock.mockReset();
  vi.unstubAllGlobals();
});

const VOID = "PUT /admin/invoices/INV-2026-0004/void";
const voided = sentInvoice({
  status: "void",
  balance: 0,
  voided_at: "2026-12-08T17:00:00Z",
  voided_by: "Sam Ortiz",
  void_reason: "Billed to the wrong customer.",
});
const refused = (error: string, field?: string) => () =>
  json({ error, code: "validation", details: field ? { field } : {} }, 422);

// once is when the window next says it has opened or closed: Bootstrap takes a moment over each.
async function once(el: Element, event: "shown.bs.modal" | "hidden.bs.modal"): Promise<void> {
  await new Promise<void>((resolve) => el.addEventListener(event, () => resolve(), { once: true }));
  await flushPromises();
}
const win = () => new DOMWrapper(document.body.querySelector<HTMLElement>(".modal")!);
const why = () => win().get<HTMLTextAreaElement>("textarea");
const confirm = () => win().get<HTMLInputElement>("input");
const voidButton = () => win().get<HTMLButtonElement>(".modal-footer .btn-danger");
const feedback = () =>
  win()
    .findAll(".invalid-feedback")
    .map((f) => f.text());
async function submit(closes = true): Promise<void> {
  const hidden = closes ? once(win().element, "hidden.bs.modal") : null;
  await win().get("form").trigger("submit");
  await flushPromises();
  await hidden;
}

async function open(answers: Answers = { [VOID]: voided }) {
  answer(fetchMock, answers);
  wrapper = mount(VoidModal, { props: { open: false, number: "INV-2026-0004" }, attachTo: document.body });
  const shown = once(win().element, "shown.bs.modal");
  await wrapper.setProps({ open: true });
  await shown;
  return wrapper;
}

describe("the void window", () => {
  it("says what voiding does, asks why, and waits for the number to be typed", async () => {
    await open();
    expect(win().get(".modal-title").text()).toBe("Void INV-2026-0004?");
    expect(win().get(".modal-body p").text()).toBe(
      "The invoice stops being owed and the customer’s link shows it as void. The number stays used, so the year’s " +
        "numbers keep no gaps. This cannot be undone: to bill again, make a new invoice.",
    );
    expect(
      win()
        .findAll("label")
        .map((l) => l.text()),
    ).toEqual(["Why", "Type INV-2026-0004 to confirm"]);
    expect(win().get("label b").text()).toBe("INV-2026-0004");
    expect(why().attributes("placeholder")).toBe("Billed to the wrong customer");
    expect(confirm().attributes("placeholder")).toBe("INV-2026-0004");
    expect(
      win()
        .findAll(".modal-footer button")
        .map((b) => b.text()),
    ).toEqual(["Cancel", "Void invoice"]);
    expect(voidButton().element.disabled).toBe(true);
    await confirm().setValue("INV-2026-000");
    expect(voidButton().element.disabled).toBe(true);
    // Enter in a field sends nothing until the number is typed.
    await win().get("form").trigger("submit");
    await flushPromises();
    expect(fetchMock).not.toHaveBeenCalled();
    await confirm().setValue(" INV-2026-0004 ");
    expect(voidButton().element.disabled).toBe(false);
  });

  it("voids the invoice, with why, and says so once the window has closed", async () => {
    const w = await open();
    await why().setValue("Billed to the wrong customer.");
    await confirm().setValue("INV-2026-0004");
    const hidden = once(win().element, "hidden.bs.modal");
    await win().get("form").trigger("submit");
    await flushPromises();
    expect(sent(fetchMock, VOID)).toEqual({ reason: "Billed to the wrong customer.", confirm: "INV-2026-0004" });
    expect(w.emitted("voided")).toBeUndefined();
    await hidden;
    expect(w.emitted("voided")).toEqual([[voided]]);
  });

  it("says under each field what the server refused in it until it is changed, and anything else under them", async () => {
    const w = await open({ [VOID]: refused("Say why it is being voided.", "reason") });
    await confirm().setValue("INV-2026-0004");
    await submit(false);
    expect(feedback()).toEqual(["Say why it is being voided."]);
    expect(why().classes()).toContain("is-invalid");
    await why().setValue("Sent twice.");
    expect(feedback()).toEqual([]);

    answer(fetchMock, { [VOID]: refused("Type the invoice’s number to confirm.", "confirm") });
    await submit(false);
    expect(feedback()).toEqual(["Type the invoice’s number to confirm."]);
    expect(confirm().classes()).toContain("is-invalid");
    await confirm().setValue("INV-2026-0004 ");
    expect(feedback()).toEqual([]);

    answer(fetchMock, {
      [VOID]: () => json({ error: "INV-2026-0004 is void already.", code: "conflict" }, 409),
    });
    await submit(false);
    expect(win().get(".alert-danger").text()).toBe("INV-2026-0004 is void already.");
    expect(feedback()).toEqual([]);
    expect(w.emitted("voided")).toBeUndefined();
  });

  it("voids once however often it is asked while voiding", async () => {
    let release: (r: Response) => void = () => {};
    await open({ [VOID]: () => new Promise<Response>((resolve) => (release = resolve)) as unknown as Response });
    await confirm().setValue("INV-2026-0004");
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
    await why().setValue("Sent twice.");
    await confirm().setValue("INV-2026-0004");
    const hidden = once(win().element, "hidden.bs.modal");
    await win().get(".modal-footer button").trigger("click");
    await hidden;
    expect(w.emitted("voided")).toBeUndefined();
    await w.setProps({ open: false });
    const shown = once(win().element, "shown.bs.modal");
    await w.setProps({ open: true });
    await shown;
    expect(why().element.value).toBe("");
    expect(confirm().element.value).toBe("");
    expect(voidButton().element.disabled).toBe(true);
  });

  it("tells of an invoice voided after the window was closed while it was being voided", async () => {
    let release: (r: Response) => void = () => {};
    const w = await open({
      [VOID]: () => new Promise<Response>((resolve) => (release = resolve)) as unknown as Response,
    });
    await why().setValue("Sent twice.");
    await confirm().setValue("INV-2026-0004");
    await submit(false);
    const hidden = once(win().element, "hidden.bs.modal");
    await win().get('[data-bs-dismiss="modal"]').trigger("click");
    await hidden;
    expect(w.emitted("voided")).toBeUndefined();
    release(json(voided));
    await flushPromises();
    expect(w.emitted("voided")).toEqual([[voided]]);
  });
});
