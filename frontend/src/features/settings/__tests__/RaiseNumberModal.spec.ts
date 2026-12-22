// SPDX-License-Identifier: Apache-2.0
import { DOMWrapper, flushPromises, mount, type VueWrapper } from "@vue/test-utils";
import { afterEach, beforeEach, describe, expect, it, vi } from "vitest";

import { answer, asked, sent, type Answers } from "@/__tests__/answer";
import { json } from "@/__tests__/staff";
import type { Count } from "@/features/settings/api";
import RaiseNumberModal from "@/features/settings/components/RaiseNumberModal.vue";

const fetchMock = vi.fn<typeof fetch>();
beforeEach(() => vi.stubGlobal("fetch", fetchMock));
let wrapper: VueWrapper | null = null;
afterEach(() => {
  wrapper?.unmount();
  wrapper = null;
  fetchMock.mockReset();
  vi.unstubAllGlobals();
});

const RAISE = "PUT /admin/counters/invoice";
const count: Count = {
  kind: "invoice",
  year: 2026,
  next: 436,
  issued: 435,
  skipped: 0,
  raised_at: null,
  raised_by: "",
};
const raised: Count = { ...count, next: 500, skipped: 64, raised_at: "2026-12-08T15:00:00Z", raised_by: "Sam Ortiz" };

// once is when the window next says it has opened or closed: Bootstrap takes a moment over each.
async function once(el: Element, event: "shown.bs.modal" | "hidden.bs.modal"): Promise<void> {
  await new Promise<void>((resolve) => el.addEventListener(event, () => resolve(), { once: true }));
  await flushPromises();
}
const win = () => new DOMWrapper(document.body.querySelector<HTMLElement>(".modal")!);
const field = () => win().get<HTMLInputElement>("input");
const help = () => win().get(".form-text").text();
const refusal = () => win().find(".invalid-feedback");
const sides = () =>
  win()
    .findAll(".input-group-text")
    .map((s) => s.text());
const footer = () =>
  win()
    .findAll(".modal-footer button")
    .map((b) => b.text());
async function submit(closes = true): Promise<void> {
  const hidden = closes ? once(win().element, "hidden.bs.modal") : null;
  await win().get("form").trigger("submit");
  await flushPromises();
  await hidden;
}

async function open(answers: Answers = { [RAISE]: raised }, form = "INV-{year}-{number}", digits = 4) {
  answer(fetchMock, answers);
  wrapper = mount(RaiseNumberModal, { props: { open: false, count, form, digits }, attachTo: document.body });
  const shown = once(win().element, "shown.bs.modal");
  await wrapper.setProps({ open: true });
  await shown;
  return wrapper;
}

describe("Raising the next invoice number", () => {
  it("says the next number, which numbers the one typed skips, and raises to it", async () => {
    const w = await open();
    expect(win().get(".modal-title").text()).toBe("Raise the next invoice number");
    expect(win().get("p").text()).toBe(
      "The next invoice will be INV-2026-0436. A number can go up, never down, so none is used twice.",
    );
    expect(win().get("p b").classes()).toContain("font-monospace");
    expect(sides()).toEqual(["INV-2026-"]);
    expect(field().attributes("placeholder")).toBe("0436");
    expect(document.activeElement).toBe(field().element);
    expect(help()).toBe("The numbers between are skipped, and Activity records that they were skipped on purpose.");
    expect(footer()).toEqual(["Cancel", "Raise it"]);

    await field().setValue("0500");
    expect(help()).toBe("0436 to 0499 are skipped, and Activity records that they were skipped on purpose.");
    expect(footer()).toEqual(["Cancel", "Raise to 0500"]);
    await field().setValue("437");
    expect(help()).toBe("0436 is skipped, and Activity records that it was skipped on purpose.");
    expect(footer()[1]).toBe("Raise to 0437");
    // A number no higher than the next is the server's to refuse, which says where the count stands.
    await field().setValue("400");
    expect(help()).toBe("The numbers between are skipped, and Activity records that they were skipped on purpose.");
    expect(footer()[1]).toBe("Raise it");

    // A keyboard for Japanese types wide digits, which are digits all the same.
    await field().setValue(" ５00 ");
    await submit();
    expect(sent(fetchMock, RAISE)).toEqual({ next: 500 });
    expect(w.emitted("raised")).toEqual([[raised]]);
  });

  it("asks for digits before anything is sent", async () => {
    const w = await open();
    await submit(false);
    expect(refusal().text()).toBe("Type the number the next invoice takes, in digits.");
    expect(field().classes()).toContain("is-invalid");
    await field().setValue("5,000");
    await submit(false);
    expect(refusal().text()).toBe("Type the number the next invoice takes, in digits.");
    expect(fetchMock).not.toHaveBeenCalled();
    expect(w.emitted("raised")).toBeUndefined();
  });

  it("says under the field what the server refused in it, and anything else above the form", async () => {
    const said = "The next invoice is already INV-2026-0440: a number can go up, never down.";
    const w = await open({
      [RAISE]: () => json({ error: said, code: "validation_failed", details: { field: "next" } }, 422),
    });
    await field().setValue("438");
    await submit(false);
    expect(refusal().text()).toBe(said);
    expect(win().find(".alert-danger").exists()).toBe(false);

    answer(fetchMock, { [RAISE]: () => json({ error: "The database is not answering.", code: "unavailable" }, 503) });
    await submit(false);
    expect(win().get(".alert-danger").text()).toBe("The database is not answering.");
    expect(refusal().exists()).toBe(false);
    expect(w.emitted("raised")).toBeUndefined();
  });

  it("raises once however often it is asked, and nothing when it is closed by its own button", async () => {
    let raisedNow: (r: Response) => void = () => undefined;
    const w = await open({ [RAISE]: () => new Promise<Response>((resolve) => (raisedNow = resolve)) });
    await field().setValue("500");
    await win().get("form").trigger("submit");
    expect(win().get(".modal-footer .btn-primary").attributes("disabled")).toBeDefined();
    await win().get("form").trigger("submit");
    expect(asked(fetchMock)).toEqual([RAISE]);
    const hidden = once(win().element, "hidden.bs.modal");
    raisedNow(json(raised));
    await hidden;
    expect(w.emitted("raised")).toEqual([[raised]]);
    expect(w.emitted("update:open")).toEqual([[false]]);

    await w.setProps({ open: false });
    const shown = once(win().element, "shown.bs.modal");
    await w.setProps({ open: true });
    await shown;
    const closed = once(win().element, "hidden.bs.modal");
    await win().get("[data-bs-dismiss=modal]").trigger("click");
    await closed;
    expect(w.emitted("update:open")).toEqual([[false], [false]]);
    expect(w.emitted("raised")).toHaveLength(1);
    expect(asked(fetchMock)).toEqual([RAISE]);
  });

  it("writes what the form says either side of the place", async () => {
    await open(undefined, "{number}-{year}", 3);
    expect(sides()).toEqual(["-2026"]);
    expect(win().get("p b").text()).toBe("436-2026");
    expect(field().attributes("placeholder")).toBe("436");
  });

  it("starts empty each time it opens", async () => {
    const w = await open();
    await field().setValue("abc");
    await submit(false);
    const hidden = once(win().element, "hidden.bs.modal");
    await w.setProps({ open: false });
    await hidden;
    const shown = once(win().element, "shown.bs.modal");
    await w.setProps({ open: true });
    await shown;
    expect(field().element.value).toBe("");
    expect(refusal().exists()).toBe(false);
    expect(w.emitted("raised")).toBeUndefined();
  });

  it("tells of a number raised after the window was closed while it was being raised", async () => {
    let release: (r: Response) => void = () => {};
    const w = await open({
      [RAISE]: () => new Promise<Response>((resolve) => (release = resolve)) as unknown as Response,
    });
    await field().setValue("500");
    await submit(false);
    const hidden = once(win().element, "hidden.bs.modal");
    await win().get('[data-bs-dismiss="modal"]').trigger("click");
    await hidden;
    expect(w.emitted("raised")).toBeUndefined();
    release(json(raised));
    await flushPromises();
    expect(w.emitted("raised")).toEqual([[raised]]);
  });
});
