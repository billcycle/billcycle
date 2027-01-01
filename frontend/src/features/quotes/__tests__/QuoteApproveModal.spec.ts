// SPDX-License-Identifier: Apache-2.0
import { DOMWrapper, flushPromises, mount, type VueWrapper } from "@vue/test-utils";
import { afterEach, beforeEach, describe, expect, it, vi } from "vitest";

import { answer, sent, type Answers } from "@/__tests__/answer";
import { json } from "@/__tests__/staff";
import { billed } from "@/features/invoices/__tests__/invoices";
import type { Joins, Quote } from "@/features/quotes/api";
import QuoteApproveModal from "@/features/quotes/components/QuoteApproveModal.vue";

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

const APPROVE = "POST /admin/quotes/QUO-2026-0090/approve";
const PROOFS = "POST /admin/quotes/QUO-2026-0090/proofs";
// The email the yes came in, as the server answers once it is uploaded.
const uploadedProof = { id: 31, name: "Re Your quote.eml", content_type: "message/rfc822", bytes: 10 };
// Harbor & Pine Dental's Managed IT, which the quote's monthly lines join.
const managed: Joins = {
  id: 4,
  name: "Managed IT & website care",
  status: "active",
  amount: 95_000,
  monthly: 95_000,
  charges: null,
  starts_on: "2026-06-01",
};
// The quote as drawn: a 25% deposit, and its monthly lines added to Managed IT.
const asked = sentQuote({
  one_time_as: "deposit",
  deposit_percent: 25,
  deposit: 228_474,
  monthly_as: "add",
  subscription: managed,
});
// The quote as the server answers once it is approved.
const approved = sentQuote({ status: "approved" });
const refused = (error: string, field?: string) => () =>
  json({ error, code: "validation", details: field ? { field } : {} }, 422);

// once is when the window next says it has opened or closed: Bootstrap takes a moment over each.
async function once(event: "shown.bs.modal" | "hidden.bs.modal"): Promise<void> {
  const el = document.body.querySelector(".modal")!;
  await new Promise<void>((resolve) => el.addEventListener(event, () => resolve(), { once: true }));
  await flushPromises();
}
const win = () => new DOMWrapper(document.body.querySelector<HTMLElement>(".modal")!);
// A field by the words of its label.
function field<T extends Element>(label: string) {
  const named = win()
    .findAll("label")
    .find((l) => l.text() === label)!;
  return win().get<T>(`[id="${named.attributes("for")}"]`);
}
const proofInput = () => win().get<HTMLInputElement>('input[type="file"]');
// choose picks file in the proof's input, as the browser's chooser does.
async function choose(file: File): Promise<void> {
  Object.defineProperty(proofInput().element, "files", { value: [file], configurable: true });
  await proofInput().trigger("change");
  await flushPromises();
}
const by = () => field<HTMLInputElement>("Approved by");
const how = () => field<HTMLSelectElement>("How");
const on = () => field<HTMLInputElement>("On");
const mark = () => win().get<HTMLButtonElement>('.modal-footer button[type="submit"]');
const feedback = () =>
  win()
    .findAll(".invalid-feedback")
    .map((f) => f.text());
const starts = () =>
  win()
    .findAll(".bc-row-line")
    .map((r) => r.text());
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

async function open(answers: Answers = { [APPROVE]: approved }, quote: Quote = asked) {
  answer(fetchMock, answers);
  wrapper = mount(QuoteApproveModal, { props: { open: false, quote }, attachTo: document.body });
  const shown = once("shown.bs.modal");
  await wrapper.setProps({ open: true });
  await shown;
  return wrapper;
}

describe("the approve for them window", () => {
  it("asks who said yes, how and when, and says what approving starts at once", async () => {
    await open();
    expect(win().get(".modal-title").text()).toBe("Approve for Harbor & Pine Dental");
    expect(notes()).toEqual([
      "For a yes given by phone, by email or on paper. The quote is marked approved, and what it starts goes ahead as if Dana had approved it online.",
      "The record says it was approved by staff, by whom and how, and Activity logs it.",
    ]);
    expect(
      win()
        .findAll("label")
        .map((l) => l.text()),
    ).toEqual(["Approved by", "How", "On"]);
    // The proof, which they may not have, is a box to drop it in, or to click.
    const proof = win().get(".bc-upload");
    expect(proof.classes()).toContain("py-2");
    expect(
      win()
        .get(`[id="${proofInput().attributes("aria-labelledby")}"]`)
        .text(),
    ).toBe("Proof (optional)");
    expect(proof.text()).toBe("Attach the email or the signed page");
    expect(proof.find(".bi-upload").exists()).toBe(true);
    expect(proofInput().attributes("accept")).toBe(
      "message/rfc822,application/pdf,image/png,image/jpeg,.eml,.pdf,.png,.jpg,.jpeg",
    );
    expect(by().element.value).toBe(billed.contact);
    expect(by().attributes("maxlength")).toBe("255");
    expect(
      how()
        .findAll("option")
        .map((o) => o.text()),
    ).toEqual(["By phone", "By email", "In person", "Signed on paper"]);
    expect(how().element.value).toBe("email");
    // They said yes on a day since it was last sent, and never on a day to come.
    expect(on().element.value).toBe("2026-12-08");
    expect(on().attributes("min")).toBe("2026-11-30");
    expect(on().attributes("max")).toBe("2026-12-08");
    expect(starts()).toEqual([
      "Deposit invoice, sent now$2,284.74",
      "Added to Managed IT & website care$390.00 a month",
    ]);
    expect(win().get(".bc-row-line .bc-money").text()).toBe("$2,284.74");
    expect(win().get(".modal-body > p:last-of-type").classes()).toContain("mt-2");
    expect(
      win()
        .findAll(".modal-footer button")
        .map((b) => b.text()),
    ).toEqual(["Cancel", "Mark approved"]);
  });

  it("records the yes as given, and says so once the window has closed", async () => {
    const w = await open();
    await by().setValue("  Dr. Ian Murray ");
    await how().setValue("phone");
    await on().setValue("2026-12-07");
    await submit();
    expect(sent(fetchMock, APPROVE)).toEqual({
      by: "Dr. Ian Murray",
      how: "phone",
      on: "2026-12-07",
      version: 1,
      proof: 0,
    });
    expect(w.emitted("approved")).toEqual([[approved]]);
  });

  it("uploads the proof chosen, names it in the box, and approves with it", async () => {
    let release: (r: Response) => void = () => {};
    const w = await open({
      [PROOFS]: () => new Promise<Response>((resolve) => (release = resolve)) as unknown as Response,
      [APPROVE]: approved,
    });
    await choose(new File(["From: Dana"], "Re Your quote.eml", { type: "message/rfc822" }));
    // While it uploads, the box says so, and the yes waits for it.
    expect(win().get(".bc-upload").text()).toBe("Uploading…");
    expect(mark().element.disabled).toBe(true);
    await win().get("form").trigger("submit");
    expect(sent(fetchMock, APPROVE)).toBeUndefined();
    release(json(uploadedProof, 201));
    await flushPromises();
    const [, init] = fetchMock.mock.calls.find(([input]) => String(input).endsWith("/proofs"))!;
    expect(((init!.body as FormData).get("file") as File).name).toBe("Re Your quote.eml");
    expect(win().get(".bc-upload").text()).toBe("Re Your quote.eml");
    expect(win().find(".bc-upload .bi-paperclip").exists()).toBe(true);
    expect(mark().element.disabled).toBe(false);
    await submit();
    expect(sent(fetchMock, APPROVE)).toEqual({
      by: billed.contact,
      how: "email",
      on: "2026-12-08",
      version: 1,
      proof: 31,
    });
    expect(w.emitted("approved")).toEqual([[approved]]);
  });

  it("says under the box why a file was refused, and opens the chooser from anywhere in it", async () => {
    const wrong = "A proof must be a PDF, a PNG or JPEG picture, or a saved email (.eml).";
    await open({ [PROOFS]: refused(wrong, "file"), [APPROVE]: approved });
    const click = vi.spyOn(proofInput().element, "click");
    await win().get('[data-test="proof"]').trigger("click");
    expect(click).toHaveBeenCalledTimes(1);
    expect(win().get('[data-test="proof"]').classes()).toContain("stretched-link");

    await choose(new File(["<html>"], "yes.html", { type: "text/html" }));
    expect(feedback()).toEqual([wrong]);
    expect(proofInput().attributes("aria-describedby")).toBe(win().get(".invalid-feedback").attributes("id"));
    expect(win().get(".bc-upload").text()).toBe("Attach the email or the signed page");
    await submit();
    expect(sent(fetchMock, APPROVE)).toMatchObject({ proof: 0 });
  });

  it("forgets the proof chosen when it opens again", async () => {
    const w = await open({ [PROOFS]: () => json(uploadedProof, 201) });
    await choose(new File(["From: Dana"], "Re Your quote.eml", { type: "message/rfc822" }));
    expect(win().get(".bc-upload").text()).toBe("Re Your quote.eml");
    const hidden = once("hidden.bs.modal");
    await win().get(".modal-footer button").trigger("click");
    await hidden;
    await w.setProps({ open: false });
    const shown = once("shown.bs.modal");
    await w.setProps({ open: true });
    await shown;
    expect(win().get(".bc-upload").text()).toBe("Attach the email or the signed page");
  });

  it("says what starts for an invoice of all of it, and for a subscription of their own", async () => {
    await open({}, sentQuote());
    expect(starts()).toEqual(["Invoice, sent now$9,138.95", "A subscription of its own$390.00 a month"]);
    wrapper!.unmount();
    document.body.innerHTML = "";

    // A subscription that has ended can take nothing more, so approving starts one of their own.
    await open({}, sentQuote({ monthly_as: "add", subscription: { ...managed, status: "ended" } }));
    expect(starts()).toEqual(["Invoice, sent now$9,138.95", "A subscription of its own$390.00 a month"]);
  });

  it("says what is billed with the subscription's first invoice, or the next of the one it joins", async () => {
    await open({}, sentQuote({ one_time_as: "subscription" }));
    expect(starts()).toEqual(["A subscription of its own$390.00 a month", "With its first invoice$9,138.95"]);
    wrapper!.unmount();
    document.body.innerHTML = "";

    await open({}, sentQuote({ one_time_as: "subscription", monthly_as: "add", subscription: managed }));
    expect(starts()).toEqual(["Added to Managed IT & website care$390.00 a month", "With its next invoice$9,138.95"]);
  });

  it("says nothing starts when nothing would, and asks for a name when the quote has no contact", async () => {
    await open(
      {},
      sentQuote({
        one_time_as: "later",
        monthly_total: 0,
        sent_as: { ...sentQuote().sent_as!, customer: { ...billed, contact: "" } },
      }),
    );
    expect(notes()[0]).toBe(
      "For a yes given by phone, by email or on paper. The quote is marked approved, and what it starts goes ahead as if they had approved it online.",
    );
    expect(win().find(".bc-row-line").exists()).toBe(false);
    expect(win().get(".modal-body > p:last-of-type").classes()).toContain("mt-3");
    expect(by().element.value).toBe("");
    expect(mark().element.disabled).toBe(true);
    await win().get("form").trigger("submit");
    expect(fetchMock).not.toHaveBeenCalled();
    await by().setValue("Dana Whitfield");
    expect(mark().element.disabled).toBe(false);
    await on().setValue("");
    expect(mark().element.disabled).toBe(true);
  });

  it("says under each field what was refused until it is changed, and anything else over the buttons", async () => {
    const answers: Answers = { [APPROVE]: refused("Say who approved it.", "by") };
    await open(answers);
    await submit(false);
    expect(by().classes()).toContain("is-invalid");
    expect(feedback()).toEqual(["Say who approved it."]);
    await by().setValue("Dana");
    expect(feedback()).toEqual([]);

    answers[APPROVE] = refused("Say how they approved it: by phone, by email, in person or on paper.", "how");
    await submit(false);
    expect(how().classes()).toContain("is-invalid");
    expect(feedback()).toEqual(["Say how they approved it: by phone, by email, in person or on paper."]);
    await how().setValue("paper");
    expect(feedback()).toEqual([]);

    answers[APPROVE] = refused("It was sent on November 30, 2026: they approved it that day or after.", "on");
    await submit(false);
    expect(on().classes()).toContain("is-invalid");
    expect(feedback()).toEqual(["It was sent on November 30, 2026: they approved it that day or after."]);
    await on().setValue("2026-12-01");
    expect(feedback()).toEqual([]);

    answers[APPROVE] = () =>
      json(
        {
          error: "QUO-2026-0090 was sent again since this page was opened: read it again before approving it.",
          code: "conflict",
        },
        409,
      );
    await submit(false);
    expect(feedback()).toEqual([]);
    expect(win().get(".alert-danger").text()).toBe(
      "QUO-2026-0090 was sent again since this page was opened: read it again before approving it.",
    );
  });

  it("approves once however often it is asked while approving", async () => {
    let release: (r: Response) => void = () => {};
    const w = await open({
      [APPROVE]: () => new Promise<Response>((resolve) => (release = resolve)) as unknown as Response,
    });
    await win().get("form").trigger("submit");
    expect(mark().element.disabled).toBe(true);
    await win().get("form").trigger("submit");
    expect(fetchMock).toHaveBeenCalledTimes(1);
    const hidden = once("hidden.bs.modal");
    release(json(approved));
    await flushPromises();
    await hidden;
    expect(w.emitted("approved")).toEqual([[approved]]);
  });

  it("starts afresh each time it opens, and says nothing of a window closed without approving", async () => {
    const w = await open({ [APPROVE]: refused("Say who approved it.", "by") });
    await by().setValue("Someone");
    await how().setValue("in_person");
    await on().setValue("2026-12-02");
    await submit(false);
    const hidden = once("hidden.bs.modal");
    await win().get(".modal-footer button").trigger("click");
    await hidden;
    expect(w.emitted("approved")).toBeUndefined();
    await w.setProps({ open: false });
    const shown = once("shown.bs.modal");
    await w.setProps({ open: true });
    await shown;
    expect(by().element.value).toBe(billed.contact);
    expect(how().element.value).toBe("email");
    expect(on().element.value).toBe("2026-12-08");
    expect(feedback()).toEqual([]);
  });

  // Cancel, Escape and a click beside the window still close it while the yes is being recorded, before the server has
  // answered. The quote is approved all the same, and the window tells of it when the answer comes, or the page would
  // offer to approve it again.
  it("tells of an approval made after the window was closed while it was being made", async () => {
    let give: (r: Response) => void = () => {};
    const waiting = new Promise<Response>((resolve) => (give = resolve));
    const w = await open({ [APPROVE]: () => waiting as unknown as Response });
    await win().get("form").trigger("submit");
    await flushPromises();
    const hidden = once("hidden.bs.modal");
    await win()
      .findAll(".modal-footer button")
      .find((b) => b.text() === "Cancel")!
      .trigger("click");
    await hidden;
    expect(w.emitted("approved")).toBeUndefined();

    give(json(approved));
    await flushPromises();
    expect(w.emitted("approved")).toEqual([[approved]]);
  });
});
