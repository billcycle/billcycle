// SPDX-License-Identifier: Apache-2.0
import { DOMWrapper, flushPromises, mount, type VueWrapper } from "@vue/test-utils";
import { afterEach, beforeEach, describe, expect, it, vi } from "vitest";

import { answer, asked, held, sent as body, type Answers } from "@/__tests__/answer";
import { json } from "@/__tests__/staff";
import type { SentStatement, StatementEmail } from "@/features/customers/api";
import SendStatementModal from "@/features/customers/components/SendStatementModal.vue";

const OFFERED = "GET /admin/customers/harbor-pine-dental/statement/outgoing";
const SEND = "POST /admin/customers/harbor-pine-dental/statements";

// The email the customer's template writes for their statement, on Tuesday, December 8.
const email: StatementEmail = {
  to: ["billing@harborpine.example"],
  subject: "Your statement, December 8, 2026",
  message: "Hi Dana,\n\nHere is your statement of account.",
  from: "2026-11-01",
  today: "2026-12-08",
};
const gone: SentStatement = { id: 7, to: ["billing@harborpine.example"], from: "2026-11-01", until: "2026-12-08" };
const refused = (error: string, field?: string) => () =>
  json({ error, code: "validation_failed", details: field === undefined ? {} : { field } }, 422);

const fetchMock = vi.fn<typeof fetch>();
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

// once is when the window next says it has opened or closed: Bootstrap takes a moment over each.
async function once(event: "shown.bs.modal" | "hidden.bs.modal"): Promise<void> {
  await new Promise<void>((resolve) => win().element.addEventListener(event, () => resolve(), { once: true }));
  await flushPromises();
}
const win = () => new DOMWrapper(document.body.querySelector<HTMLElement>(".modal")!);
const field = (label: string) => {
  const found = win()
    .findAll("label")
    .find((l) => l.text() === label)!;
  return win().get<HTMLInputElement>(`[id="${found.attributes("for")}"]`);
};
const pdf = () => win().get(".modal-body a").attributes("href");
const feedback = () =>
  win()
    .findAll(".invalid-feedback")
    .map((f) => f.text());
const sendButton = () => win().get<HTMLButtonElement>('.modal-footer button[type="submit"]');

async function show(): Promise<void> {
  const shown = once("shown.bs.modal");
  await wrapper!.setProps({ open: true });
  await shown;
}
async function open(more: Answers = {}): Promise<VueWrapper> {
  answer(fetchMock, { [OFFERED]: email, [SEND]: gone, ...more });
  wrapper = mount(SendStatementModal, {
    props: { open: false, slug: "harbor-pine-dental", customer: "Harbor & Pine Dental" },
    attachTo: document.body,
  });
  await show();
  return wrapper;
}
async function submit(closes = true): Promise<void> {
  const hidden = closes ? once("hidden.bs.modal") : null;
  await win().get("form").trigger("submit");
  await flushPromises();
  await hidden;
}

describe("the window a statement is sent from", () => {
  it("is the email as the customer's template writes it, from the start of last month, with its PDF to look at", async () => {
    await open();
    expect(win().get(".modal-title").text()).toBe("Send a statement to Harbor & Pine Dental");
    expect(
      win()
        .findAll("label")
        .map((l) => l.text()),
    ).toEqual(["To", "Subject", "Message", "Starts on"]);
    expect(
      win()
        .findAll(".bc-admin-to .badge .text-truncate")
        .map((s) => s.text()),
    ).toEqual(["billing@harborpine.example"]);
    expect(field("Subject").element.value).toBe("Your statement, December 8, 2026");
    expect(field("Message").element.value).toBe("Hi Dana,\n\nHere is your statement of account.");
    expect(field("Starts on").element.value).toBe("2026-11-01");
    expect(field("Starts on").attributes("max")).toBe("2026-12-08");
    expect(
      win()
        .findAll(".form-text")
        .map((h) => h.text()),
    ).toEqual([
      "Every address Harbor & Pine Dental’s invoices go to. Take one off for this statement, or add another.",
      "It runs to today, Dec 8.",
    ]);
    expect(win().get(".modal-body a").text()).toBe("See the PDF");
    expect(win().get(".modal-body a").attributes("target")).toBe("_blank");
    expect(pdf()).toBe("/api/v1/admin/customers/harbor-pine-dental/statement?from=2026-11-01");
    expect(win().get(".alert-info").text()).toBe(
      "The PDF is attached: every invoice and payment in that period, and what is still open. Emails keeps it as it was sent.",
    );
    expect(
      win()
        .findAll(".modal-footer button")
        .map((b) => b.text()),
    ).toEqual(["Cancel", "Send statement"]);
  });

  it("sends it as it was changed, once however often it is asked, and says so once the window has closed", async () => {
    const answered = held();
    const w = await open({ [SEND]: answered.answer });
    await field("Subject").setValue("Where your account stands");
    await field("Message").setValue("Hello Dana.");
    await field("Starts on").setValue("2026-10-01");
    expect(pdf()).toBe("/api/v1/admin/customers/harbor-pine-dental/statement?from=2026-10-01");
    await submit(false);
    expect(sendButton().element.disabled).toBe(true);
    await submit(false);
    const hidden = once("hidden.bs.modal");
    await answered.give(gone);
    expect(w.emitted("sent")).toBeUndefined();
    await hidden;
    expect(w.emitted("sent")).toEqual([[gone]]);
    expect(asked(fetchMock).filter((a) => a === SEND)).toHaveLength(1);
    expect(body(fetchMock, SEND)).toEqual({
      to: ["billing@harborpine.example"],
      subject: "Where your account stands",
      message: "Hello Dana.",
      from: "2026-10-01",
    });
  });

  it("opens the statement from the start of last month while no day is chosen", async () => {
    await open();
    await field("Starts on").setValue("");
    expect(pdf()).toBe("/api/v1/admin/customers/harbor-pine-dental/statement");
  });

  it("says under each field what the server refused in it until it is changed, and anything else under them all", async () => {
    const more: Answers = {};
    const w = await open(more);
    for (const [label, name, value, says] of [
      ["Subject", "subject", "Yours", "Give the email a subject."],
      ["Message", "message", "Hello.", "Write what the email says."],
      ["Starts on", "from", "2026-10-02", "A statement cannot start after today."],
    ] as const) {
      answer(fetchMock, { [SEND]: refused(says, name) });
      await submit(false);
      expect(feedback()).toEqual([says]);
      expect(field(label).classes()).toContain("is-invalid");
      await field(label).setValue(value);
      expect(feedback()).toEqual([]);
      expect(field(label).classes()).not.toContain("is-invalid");
    }
    answer(fetchMock, { [SEND]: refused("Add who the statement goes to.", "to") });
    await submit(false);
    expect(feedback()).toEqual(["Add who the statement goes to."]);
    await win().get(".bc-admin-to .badge button").trigger("click");
    expect(feedback()).toEqual([]);
    for (const field of [undefined, "customer"]) {
      answer(fetchMock, { [SEND]: refused("The mail is not set up.", field) });
      await submit(false);
      expect(feedback()).toEqual([]);
      expect(win().get(".alert-danger").text()).toBe("The mail is not set up.");
    }
    expect(w.emitted("sent")).toBeUndefined();
  });

  it("says why the email could not be read, and sends nothing", async () => {
    await open({ [OFFERED]: () => json({ error: "The database did not answer.", code: "unavailable" }, 503) });
    expect(win().get(".alert-danger").text()).toBe("The database did not answer.");
    expect(sendButton().element.disabled).toBe(true);
    await submit(false);
    expect(asked(fetchMock)).toEqual([OFFERED]);
  });

  it.each([
    ["is read", () => email],
    ["cannot be read", () => json({ error: "Too late.", code: "unavailable" }, 503)],
  ])("starts again each time it opens, whatever an opening before it hears once its email %s", async (_, late) => {
    const first = held();
    const w = await open({ [OFFERED]: first.answer });
    const hidden = once("hidden.bs.modal");
    await w.setProps({ open: false });
    await hidden;
    answer(fetchMock, { [OFFERED]: { ...email, subject: "Your statement, today" } });
    await show();
    await first.give(late());
    expect(field("Subject").element.value).toBe("Your statement, today");
    expect(win().text()).not.toContain("Too late.");
  });

  it("tells of a statement sent after the window was closed while it was being sent", async () => {
    const answered = held();
    const w = await open({ [SEND]: answered.answer });
    await submit(false);
    const hidden = once("hidden.bs.modal");
    await w.setProps({ open: false });
    await hidden;
    expect(w.emitted("sent")).toBeUndefined();
    await answered.give(gone);
    expect(w.emitted("sent")).toEqual([[gone]]);
  });
});
