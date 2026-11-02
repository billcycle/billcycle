// SPDX-License-Identifier: Apache-2.0
import { DOMWrapper, flushPromises, mount, type VueWrapper } from "@vue/test-utils";
import { afterEach, beforeEach, describe, expect, it, vi } from "vitest";

import { answer, sent, type Answers } from "@/__tests__/answer";
import { json } from "@/__tests__/staff";
import type { Quote } from "@/features/quotes/api";
import QuoteStartModal from "@/features/quotes/components/QuoteStartModal.vue";

import { sentQuote } from "./quotes";

const fetchMock = vi.fn<typeof fetch>();
beforeEach(() => vi.stubGlobal("fetch", fetchMock));
let wrapper: VueWrapper | null = null;
afterEach(() => {
  wrapper?.unmount();
  wrapper = null;
  fetchMock.mockReset();
  vi.unstubAllGlobals();
  document.body.innerHTML = "";
});

const MOVE = "POST /admin/quotes/QUO-2026-0090/start";
// The quote approved, which made Website care, to start on Jan 1 with the setup billed with its first invoice, and
// the runs after it that its start can move to.
function approved(once = "2027-01-01"): Quote {
  return sentQuote({
    status: "approved",
    one_time_as: "subscription",
    subscription: {
      id: 9,
      name: "Website care",
      status: "scheduled",
      amount: 7_900,
      monthly: 7_900,
      charges: null,
      starts_on: "2027-01-01",
    },
    started: {
      made: true,
      invoices: [],
      invites: [],
      waiting: null,
      billed_from: { monthly: "2027-01-01", once },
      moves: ["2027-02-01", "2027-03-01", "2027-04-01"],
    },
  });
}
// The quote as the server answers once its start has moved.
const moved = sentQuote({ status: "approved" });
const refused = (error: string, field?: string) => () =>
  json({ error, code: field ? "validation_failed" : "conflict", details: field ? { field } : {} }, field ? 422 : 409);

// once is when the window next says it has opened or closed: Bootstrap takes a moment over each.
async function once(event: "shown.bs.modal" | "hidden.bs.modal"): Promise<void> {
  const el = document.body.querySelector(".modal")!;
  await new Promise<void>((resolve) => el.addEventListener(event, () => resolve(), { once: true }));
  await flushPromises();
}
const win = () => new DOMWrapper(document.body.querySelector<HTMLElement>(".modal")!);
const run = () => win().get<HTMLSelectElement>("select");
const notes = () =>
  win()
    .findAll(".modal-body > p")
    .map((p) => p.text());
async function submit(closes = true): Promise<void> {
  const hidden = closes ? once("hidden.bs.modal") : null;
  await win().get("form").trigger("submit");
  await flushPromises();
  await hidden;
}

async function open(answers: Answers = { [MOVE]: moved }, quote: Quote = approved()) {
  answer(fetchMock, answers);
  wrapper = mount(QuoteStartModal, { props: { open: false, quote }, attachTo: document.body });
  const shown = once("shown.bs.modal");
  await wrapper.setProps({ open: true });
  await shown;
  return wrapper;
}

describe("the move the start window", () => {
  it("offers the later runs, the next chosen, and says what moves with the start", async () => {
    await open();
    expect(win().get(".modal-title").text()).toBe("Move the start of QUO-2026-0090");
    expect(notes()).toEqual([
      "Website care bills what QUO-2026-0090 started from its run on January 1, 2027. When the new work starts later, choose the run it starts with.",
      "What it bills once moves with it, to that run's invoice.",
      "Nobody is emailed, and Activity logs it.",
    ]);
    expect(win().get("label").text()).toBe("Start with the run on");
    expect(win().get("label").attributes("for")).toBe(run().attributes("id"));
    expect(
      run()
        .findAll("option")
        .map((o) => o.text()),
    ).toEqual(["Feb 1, 2027", "Mar 1, 2027", "Apr 1, 2027"]);
    expect(run().element.value).toBe("2027-02-01");
    expect(
      win()
        .findAll(".modal-footer button")
        .map((b) => b.text()),
    ).toEqual(["Cancel", "Move the start"]);
  });

  it("says nothing of a part billed once when there is none", async () => {
    await open({}, approved(""));
    expect(notes()).toEqual([
      "Website care bills what QUO-2026-0090 started from its run on January 1, 2027. When the new work starts later, choose the run it starts with.",
      "Nobody is emailed, and Activity logs it.",
    ]);
    expect(win().get(".modal-body > p:last-of-type").classes()).toContain("mt-2");
  });

  it("moves it to the run chosen, and says so once the window has closed", async () => {
    const w = await open();
    await run().setValue("2027-03-01");
    await submit();
    expect(sent(fetchMock, MOVE)).toEqual({ on: "2027-03-01" });
    expect(w.emitted("moved")).toEqual([[moved]]);
  });

  it("moves nothing when it is closed by its own button, and starts afresh when it is opened again", async () => {
    const w = await open();
    await run().setValue("2027-03-01");
    const hidden = once("hidden.bs.modal");
    await win().get(".modal-footer [data-bs-dismiss=modal]").trigger("click");
    await hidden;
    expect(w.emitted("update:open")).toEqual([[false]]);
    expect(w.emitted("moved")).toBeUndefined();
    expect(fetchMock).not.toHaveBeenCalled();
    await w.setProps({ open: false });
    const shown = once("shown.bs.modal");
    await w.setProps({ open: true });
    await shown;
    expect(run().element.value).toBe("2027-02-01");
  });

  it("says it moved when it is closed before the answer comes", async () => {
    let reply: (r: Response) => void = () => {};
    fetchMock.mockImplementation(() => new Promise<Response>((resolve) => (reply = resolve)));
    wrapper = mount(QuoteStartModal, { props: { open: false, quote: approved() }, attachTo: document.body });
    const shown = once("shown.bs.modal");
    await wrapper.setProps({ open: true });
    await shown;
    await win().get("form").trigger("submit");
    // A second press while it is moving does nothing.
    await win().get("form").trigger("submit");
    expect(fetchMock).toHaveBeenCalledTimes(1);
    const hidden = once("hidden.bs.modal");
    await wrapper.setProps({ open: false });
    await hidden;
    expect(wrapper.emitted("moved")).toBeUndefined();
    reply(json(moved));
    await flushPromises();
    expect(wrapper.emitted("moved")).toEqual([[moved]]);
  });

  it("says under the choice what was refused until another is chosen, and anything else over the buttons", async () => {
    const answers: Answers = {
      [MOVE]: refused("February 1, 2027 is not one of the runs of Website care it can start on.", "on"),
    };
    await open(answers);
    await submit(false);
    expect(run().classes()).toContain("is-invalid");
    expect(win().get(".invalid-feedback").text()).toBe(
      "February 1, 2027 is not one of the runs of Website care it can start on.",
    );
    await run().setValue("2027-03-01");
    expect(win().find(".invalid-feedback").exists()).toBe(false);

    answers[MOVE] = refused("The start of what QUO-2026-0090 started on Website care can no longer move.");
    await submit(false);
    expect(win().get(".alert-danger").text()).toBe(
      "The start of what QUO-2026-0090 started on Website care can no longer move.",
    );
    expect(run().classes()).not.toContain("is-invalid");
  });
});
