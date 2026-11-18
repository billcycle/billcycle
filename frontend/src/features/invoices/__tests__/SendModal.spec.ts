// SPDX-License-Identifier: Apache-2.0
import { DOMWrapper, flushPromises, mount, type VueWrapper } from "@vue/test-utils";
import { afterEach, beforeEach, describe, expect, it, vi } from "vitest";

import { ApiError } from "@/api/http";
import type { Draft, Email, Later, Outgoing, Sent } from "@/features/invoices/api";
import SendModal from "@/features/invoices/components/SendModal.vue";
import { setBusinessZone, setChosenZone } from "@/utils/dates";

import { draft, schedule, sentInvoice } from "./invoices";

let wrapper: VueWrapper | null = null;
afterEach(() => {
  wrapper?.unmount();
  wrapper = null;
});

// The email the customer's template writes for the draft, which sending numbers INV-2026-0004.
const email: Email = {
  to: ["billing@harborpine.example", "dana@harborpine.example"],
  subject: "New invoice: Website care, December",
  message: "Hi Dana,\n\nHere is invoice INV-2026-0004, for Website care, December.",
  number: "INV-2026-0004",
  attach_pdf: true,
  paying: [],
  credit: 0,
};
// Read is an email being read, for the test to end.
interface Read {
  resolve: (e: Email) => void;
  reject: (e: Error) => void;
}
const refused = (message: string, field?: string) =>
  new ApiError(422, message, "validation", field === undefined ? {} : { field });

// once is when the window next says it has opened or closed: Bootstrap takes a moment over each.
async function once(el: Element, event: "shown.bs.modal" | "hidden.bs.modal"): Promise<void> {
  await new Promise<void>((resolve) => el.addEventListener(event, () => resolve(), { once: true }));
  await flushPromises();
}
const win = () => new DOMWrapper(document.body.querySelector<HTMLElement>(".modal")!);
const chips = () =>
  win()
    .findAll(".bc-admin-to .badge .text-truncate")
    .map((s) => s.text());
const subject = () => win().get<HTMLInputElement>("input.form-control");
const message = () => win().get<HTMLTextAreaElement>("textarea");
const sendButton = () => win().get<HTMLButtonElement>('.modal-footer button[type="submit"]');
const feedback = () =>
  win()
    .findAll(".invalid-feedback")
    .map((f) => f.text());

// What the editor gives the window to send a draft later, as Opening's later changes it: a business in New York, on
// Tuesday, December 8, with the draft due on December 22 and not scheduled yet, scheduled as the server answers.
interface LaterGiven {
  today: string;
  timeZone: string;
  dueOn: string;
  sendsAt: string;
  schedule: (l: Later) => Promise<Draft>;
}
interface Opening {
  load?: () => Promise<Email>;
  send?: (o: Outgoing) => Promise<Sent>;
  again?: boolean;
  later?: Partial<LaterGiven>;
}
async function open({
  load = () => Promise.resolve(email),
  send = () => Promise.resolve(sentInvoice()),
  again,
  later,
}: Opening = {}) {
  const loads = vi.fn(load);
  const sends = vi.fn(send);
  const schedules = vi.fn(later?.schedule ?? (() => Promise.resolve({ ...draft, schedule: schedule() })));
  const given: LaterGiven | undefined = later && {
    today: "2026-12-08",
    timeZone: "America/New_York",
    dueOn: "2026-12-22",
    sendsAt: "",
    ...later,
    schedule: schedules,
  };
  wrapper = mount(SendModal, {
    props: {
      open: false,
      customer: "Harbor & Pine Dental",
      load: loads,
      send: sends,
      ...(again ? { again } : {}),
      ...(given ? { later: given } : {}),
    },
    attachTo: document.body,
  });
  const shown = once(win().element, "shown.bs.modal");
  await wrapper.setProps({ open: true });
  await shown;
  return { w: wrapper, loads, sends, schedules };
}
async function submit(closes = true): Promise<void> {
  const hidden = closes ? once(win().element, "hidden.bs.modal") : null;
  await win().get("form").trigger("submit");
  await flushPromises();
  await hidden;
}

describe("the send window", () => {
  it("is the email as the customer's template writes it, with what sending does", async () => {
    const { loads } = await open();
    expect(loads).toHaveBeenCalledTimes(1);
    expect(win().get(".modal-title").text()).toBe("Send the invoice to Harbor & Pine Dental");
    expect(win().get(".modal-dialog").classes()).toContain("modal-lg");
    expect(
      win()
        .findAll("label")
        .map((l) => l.text()),
    ).toEqual(["To", "Subject", "Message", "Attach the PDF"]);
    expect(chips()).toEqual(["billing@harborpine.example", "dana@harborpine.example"]);
    expect(win().get(".form-text").text()).toBe(
      "Every address Harbor & Pine Dental’s invoices go to. Take one off for this invoice, or add another.",
    );
    expect(subject().element.value).toBe("New invoice: Website care, December");
    expect(message().element.value).toBe("Hi Dana,\n\nHere is invoice INV-2026-0004, for Website care, December.");
    expect(win().get(".alert-info").text()).toBe(
      "Sending gives it the number INV-2026-0004. The email’s View invoice button opens this invoice only.",
    );
    expect(
      win()
        .findAll(".modal-footer button")
        .map((b) => b.text()),
    ).toEqual(["Cancel", "Send invoice"]);
    expect(sendButton().element.disabled).toBe(false);
  });

  it("says whether the email carries the PDF, starting as Settings says, and sends it as the switch is left", async () => {
    const { sends } = await open();
    const attach = win().get<HTMLInputElement>('input[role="switch"]');
    expect(attach.element.checked).toBe(true);
    expect(
      win()
        .get(`label[for="${attach.attributes("id")}"]`)
        .text(),
    ).toBe("Attach the PDF");
    await attach.setValue(false);
    await submit();
    expect(sends).toHaveBeenCalledWith(expect.objectContaining({ attach_pdf: false }));
    wrapper?.unmount();

    await open({ load: () => Promise.resolve({ ...email, attach_pdf: false }) });
    expect(win().get<HTMLInputElement>('input[role="switch"]').element.checked).toBe(false);
  });

  it("sends the email as it was changed, and says it was sent once the window has closed", async () => {
    const done = sentInvoice();
    const { w, sends } = await open({ send: () => Promise.resolve(done) });
    await win().get('button[aria-label="Take off billing@harborpine.example"]').trigger("click");
    await subject().setValue("Invoice INV-2026-0004 from Fjord Works");
    await message().setValue("Hi Dana,\n\nThe December invoice.");
    const hidden = once(win().element, "hidden.bs.modal");
    await win().get("form").trigger("submit");
    await flushPromises();
    expect(sends).toHaveBeenCalledWith({
      to: ["dana@harborpine.example"],
      subject: "Invoice INV-2026-0004 from Fjord Works",
      message: "Hi Dana,\n\nThe December invoice.",
      attach_pdf: true,
      number: "INV-2026-0004",
    });
    // Not until the window has gone.
    expect(w.emitted("sent")).toBeUndefined();
    await hidden;
    expect(w.emitted("sent")).toEqual([[done]]);
    expect(w.emitted("update:open")).toEqual([[false]]);
  });

  it("tells of an invoice sent after the window was closed while it was being sent", async () => {
    let went: (s: Sent) => void = () => {};
    const done = sentInvoice();
    const { w } = await open({ send: () => new Promise<Sent>((resolve) => (went = resolve)) });
    await win().get("form").trigger("submit");
    await flushPromises();
    const hidden = once(win().element, "hidden.bs.modal");
    await win().get('[data-bs-dismiss="modal"]').trigger("click");
    await hidden;
    expect(w.emitted("sent")).toBeUndefined();
    went(done);
    await flushPromises();
    expect(w.emitted("sent")).toEqual([[done]]);
  });

  it("says, sending again, that each address gets a link of its own, and sends no number, as it has one", async () => {
    const { sends } = await open({ again: true });
    expect(win().get(".alert-info").text()).toBe(
      "Each address gets a link of its own. The email’s View invoice button opens this invoice only.",
    );
    await submit();
    expect(sends.mock.calls[0]![0]).not.toHaveProperty("number");
  });

  it.each([
    [
      "a draft",
      false,
      "Sending gives it the number INV-2026-0004. The email’s View and pay invoice button opens this invoice only, " +
        "to pay by card or bank account.",
    ],
    [
      "an invoice sent again",
      true,
      "Each address gets a link of its own. The email’s View and pay invoice button opens this invoice only, " +
        "to pay by card or bank account.",
    ],
  ])("says, for %s, that the email's button pays it while it can be paid online", async (_, again, said) => {
    await open({ load: () => Promise.resolve({ ...email, paying: ["card", "bank_account"] }), again });
    expect(win().get(".alert-info").text()).toBe(said);
  });

  it("writes in the number sending gives now where the email named the one taken while it was open, and says so", async () => {
    const taken = new ApiError(
      409,
      "The next invoice number is INV-2026-0007 now, not INV-2026-0004: check what the email says, then send it again.",
      "number_changed",
      { number: "INV-2026-0007", was: "INV-2026-0004" },
    );
    const done = sentInvoice({ number: "INV-2026-0007" });
    const answers = [() => Promise.reject(taken), () => Promise.resolve(done)];
    const { w, sends } = await open({ send: () => answers.shift()!() });
    await subject().setValue("INV-2026-0004: Website care, December");
    await message().setValue(
      "Hi Dana,\n\nHere is invoice INV-2026-0004 (INV-2026-0004 in full).\n\nNot INV-2026-00041, XINV-2026-0004 or INV-2026-0004b.",
    );
    await submit(false);

    expect(sends).toHaveBeenLastCalledWith(expect.objectContaining({ number: "INV-2026-0004" }));
    // A number named as part of a longer one, or of a word, is not the invoice's.
    expect(subject().element.value).toBe("INV-2026-0007: Website care, December");
    expect(message().element.value).toBe(
      "Hi Dana,\n\nHere is invoice INV-2026-0007 (INV-2026-0007 in full).\n\nNot INV-2026-00041, XINV-2026-0004 or INV-2026-0004b.",
    );
    expect(win().get(".alert-info").text()).toBe(
      "Sending gives it the number INV-2026-0007. The email’s View invoice button opens this invoice only.",
    );
    expect(win().get(".alert-warning").text()).toBe(
      "While this window was open, the next number moved on to INV-2026-0007. Where the email said INV-2026-0004, it now says INV-2026-0007: check it, then send.",
    );
    expect(win().get(".alert-warning").attributes("role")).toBe("alert");
    expect(win().find(".alert-danger").exists()).toBe(false);
    expect(w.emitted("sent")).toBeUndefined();
    // The email the page gave it is left as it was: the number written in is the window's own.
    expect(email.number).toBe("INV-2026-0004");

    await submit();
    expect(sends).toHaveBeenLastCalledWith({
      to: ["billing@harborpine.example", "dana@harborpine.example"],
      subject: "INV-2026-0007: Website care, December",
      message:
        "Hi Dana,\n\nHere is invoice INV-2026-0007 (INV-2026-0007 in full).\n\nNot INV-2026-00041, XINV-2026-0004 or INV-2026-0004b.",
      attach_pdf: true,
      number: "INV-2026-0007",
    });
    expect(w.emitted("sent")).toEqual([[done]]);
  });

  it("says as the server words it a moved number it cannot write in", async () => {
    const moved = (details: Record<string, unknown>) =>
      new ApiError(409, "The next invoice number is not the one written for.", "number_changed", details);
    let refusal = moved({ was: "INV-2026-0004" });
    await open({ send: () => Promise.reject(refusal) });
    await submit(false);
    expect(win().get(".alert-danger").text()).toBe("The next invoice number is not the one written for.");
    expect(win().find(".alert-warning").exists()).toBe(false);

    // Sending again sends no number, so names none to write over.
    wrapper!.unmount();
    refusal = moved({ number: "INV-2026-0007" });
    wrapper = null;
    await open({ again: true, send: () => Promise.reject(refusal) });
    await submit(false);
    expect(win().get(".alert-danger").text()).toBe("The next invoice number is not the one written for.");
    expect(message().element.value).toBe("Hi Dana,\n\nHere is invoice INV-2026-0004, for Website care, December.");
  });

  it("says under each field what the server refused in it until it is changed, and anything else under them all", async () => {
    let refusal = refused("Give it a subject.", "subject");
    const { w, sends } = await open({ send: () => Promise.reject(refusal) });
    await submit(false);
    expect(feedback()).toEqual(["Give it a subject."]);
    expect(subject().classes()).toContain("is-invalid");
    await subject().setValue("Your invoice");
    expect(feedback()).toEqual([]);

    refusal = refused("“dana@” is not an email address.", "to");
    await submit(false);
    expect(feedback()).toEqual(["“dana@” is not an email address."]);
    expect(win().get(".bc-admin-to").classes()).toContain("is-invalid");
    await win().get('button[aria-label="Take off dana@harborpine.example"]').trigger("click");
    expect(feedback()).toEqual([]);

    refusal = refused("Write a message.", "message");
    await submit(false);
    expect(feedback()).toEqual(["Write a message."]);
    await message().setValue("Hello.");
    expect(feedback()).toEqual([]);

    // A refusal of no field, and one of a field the window does not have, are said under the fields.
    refusal = refused("Only a draft can be sent.");
    await submit(false);
    expect(win().get(".alert-danger").text()).toBe("Only a draft can be sent.");
    refusal = refused("Choose a customer first.", "customer");
    await submit(false);
    expect(win().get(".alert-danger").text()).toBe("Choose a customer first.");
    expect(feedback()).toEqual([]);

    expect(sends).toHaveBeenCalledTimes(5);
    expect(w.emitted("sent")).toBeUndefined();
    expect(win().element.classList.contains("show")).toBe(true);
  });

  it("says when the server could not be reached", async () => {
    await open({ send: () => Promise.reject(new TypeError("Failed to fetch")) });
    await submit(false);
    expect(win().get(".alert-danger").text()).toBe("Couldn't reach the server. Check your connection and try again.");
  });

  it("sends once however often it is asked while sending", async () => {
    let release: (s: Sent) => void = () => {};
    const { sends } = await open({ send: () => new Promise<Sent>((resolve) => (release = resolve)) });
    await win().get("form").trigger("submit");
    expect(sendButton().element.disabled).toBe(true);
    await win().get("form").trigger("submit");
    expect(sends).toHaveBeenCalledTimes(1);
    const hidden = once(win().element, "hidden.bs.modal");
    release(sentInvoice());
    await flushPromises();
    await hidden;
  });

  it("says when the email could not be read, and sends nothing", async () => {
    const { sends } = await open({ load: () => Promise.reject(refused("There is no draft 4.")) });
    expect(win().get(".modal-body .alert-danger").text()).toBe("There is no draft 4.");
    expect(win().find("textarea").exists()).toBe(false);
    expect(sendButton().element.disabled).toBe(true);
    await win().get("form").trigger("submit");
    await flushPromises();
    expect(sends).not.toHaveBeenCalled();
  });

  it("starts again from the template each time it opens, and says nothing of a window closed unsent", async () => {
    const { w, loads } = await open();
    await subject().setValue("Changed");
    const hidden = once(win().element, "hidden.bs.modal");
    await win().get(".modal-footer button").trigger("click");
    await hidden;
    expect(w.emitted("sent")).toBeUndefined();
    // The window said it closed; the page that keeps it opens it again.
    await w.setProps({ open: false });
    const shown = once(win().element, "shown.bs.modal");
    await w.setProps({ open: true });
    await shown;
    expect(loads).toHaveBeenCalledTimes(2);
    expect(subject().element.value).toBe("New invoice: Website care, December");
  });

  it("leaves an email that comes after the window has closed where it is", async () => {
    let release: (e: Email) => void = () => {};
    const { w } = await open({ load: () => new Promise<Email>((resolve) => (release = resolve)) });
    expect(sendButton().element.disabled).toBe(true);
    const hidden = once(win().element, "hidden.bs.modal");
    await w.setProps({ open: false });
    await hidden;
    release(email);
    await flushPromises();
    expect(win().find("textarea").exists()).toBe(false);
  });

  it.each([
    ["comes", (read: Read) => read.resolve({ ...email, subject: "As it was" })],
    ["cannot be read", (read: Read) => read.reject(refused("Too late."))],
  ])("leaves what is typed once opened again when the email of the opening before %s", async (_, end) => {
    const reads: Read[] = [];
    const { w } = await open({ load: () => new Promise((resolve, reject) => reads.push({ resolve, reject })) });
    const hidden = once(win().element, "hidden.bs.modal");
    await w.setProps({ open: false });
    await hidden;
    const shown = once(win().element, "shown.bs.modal");
    await w.setProps({ open: true });
    await shown;
    reads[1]!.resolve(email);
    await flushPromises();
    await subject().setValue("Changed");
    end(reads[0]!);
    await flushPromises();
    expect(subject().element.value).toBe("Changed");
    expect(win().text()).not.toContain("Too late.");
  });
});

describe("sending later", () => {
  // Days are said as this year's, which leaves the year out, so the clock is held at a day in the year they are of.
  beforeEach(() => vi.setSystemTime(new Date(2026, 11, 8, 12, 0)));
  afterEach(() => vi.useRealTimers());

  const footer = () =>
    win()
      .findAll(".modal-footer > button, .modal-footer > .dropdown > button")
      .map((b) => b.text());
  const items = () => win().findAll(".modal-footer .dropdown-item");
  // The menu, each time in it after what it is: "Tomorrow morning · Wed, Dec 9, 8:00 AM".
  const menu = () =>
    items().map((i) =>
      i.findAll("span").length > 0
        ? i
            .findAll("span")
            .map((s) => s.text())
            .join(" · ")
        : i.text(),
    );
  const item = (words: string) => items().find((i) => i.text().startsWith(words))!;
  const day = () => win().get<HTMLInputElement>('input[type="date"]');
  const time = () => win().get<HTMLInputElement>('input[type="time"]');
  // reopen is the window opened again, given other things.
  async function reopen(opening: Opening) {
    wrapper!.unmount();
    wrapper = null;
    return open(opening);
  }

  it("offers tomorrow morning and Monday morning, at eight where the business is, or a day and a time", async () => {
    await open({ later: {} });
    expect(footer()).toEqual(["Cancel", "Send later", "Send invoice"]);
    const toggle = win().get('.modal-footer [data-bs-toggle="dropdown"]');
    expect(toggle.classes()).toContain("btn-outline-secondary");
    expect(toggle.find(".bi-chevron-down").exists()).toBe(true);
    expect(menu()).toEqual([
      "Tomorrow morning · Wed, Dec 9, 8:00 AM",
      "Monday morning · Mon, Dec 14, 8:00 AM",
      "Choose a day and time…",
    ]);
    expect(win().findAll(".dropdown-divider")).toHaveLength(1);
  });

  it("writes its times in the zone somebody chose to see them in, and chooses them where the business is", async () => {
    setBusinessZone("America/New_York");
    setChosenZone("America/Chicago");
    const { schedules } = await open({ later: { sendsAt: "2026-12-11T09:30" } });
    expect(menu()).toEqual([
      "Tomorrow morning · Wed, Dec 9, 7:00 AM",
      "Monday morning · Mon, Dec 14, 7:00 AM",
      "Choose a day and time…",
    ]);
    expect(win().get(".alert-info").text()).toContain("Scheduled to be sent Fri, Dec 11, 8:30 AM.");
    // The fields are the business's day and time, which the line under them says.
    await item("Choose a day and time").trigger("click");
    await flushPromises();
    expect([day().element.value, time().element.value]).toEqual(["2026-12-11", "09:30"]);
    expect(win().get("fieldset .form-text").text()).toBe("Eastern time, where the business is.");
    await submit();
    expect(schedules).toHaveBeenCalledWith(expect.objectContaining({ at: "2026-12-11T09:30" }));
  });

  it("schedules the email as it was changed from the menu, and says so once the window has closed", async () => {
    const done = { ...draft, schedule: schedule() };
    const { w, sends, schedules } = await open({ later: { schedule: () => Promise.resolve(done) } });
    await subject().setValue("Invoice INV-2026-0004 from Fjord Works");
    const hidden = once(win().element, "hidden.bs.modal");
    await item("Tomorrow morning").trigger("click");
    await flushPromises();
    expect(schedules).toHaveBeenCalledWith({
      to: email.to,
      subject: "Invoice INV-2026-0004 from Fjord Works",
      message: email.message,
      attach_pdf: true,
      number: "INV-2026-0004",
      at: "2026-12-09T08:00",
    });
    expect(sends).not.toHaveBeenCalled();
    // Not until the window has gone.
    expect(w.emitted("scheduled")).toBeUndefined();
    await hidden;
    expect(w.emitted("scheduled")).toEqual([[done]]);
    expect(w.emitted("sent")).toBeUndefined();
  });

  it("offers Monday morning as tomorrow's on a Sunday, and as next week's on a Monday", async () => {
    await open({ later: { today: "2026-12-13" } });
    expect(menu()).toEqual(["Tomorrow morning · Mon, Dec 14, 8:00 AM", "Choose a day and time…"]);
    await reopen({ later: { today: "2026-12-14" } });
    expect(menu()).toEqual([
      "Tomorrow morning · Tue, Dec 15, 8:00 AM",
      "Monday morning · Mon, Dec 21, 8:00 AM",
      "Choose a day and time…",
    ]);
  });

  it("offers no time after the invoice falls due, and no Send later once it is due, or for an invoice sent", async () => {
    await open({ later: { dueOn: "2026-12-09" } });
    expect(menu()).toEqual(["Tomorrow morning · Wed, Dec 9, 8:00 AM", "Choose a day and time…"]);
    await reopen({ later: { dueOn: "2026-12-08" } });
    expect(menu()).toEqual(["Choose a day and time…"]);
    expect(win().find(".dropdown-divider").exists()).toBe(false);
    await reopen({ later: { dueOn: "2026-12-07" } });
    expect(footer()).toEqual(["Cancel", "Send invoice"]);
    await reopen({ again: true, later: {} });
    expect(footer()).toEqual(["Cancel", "Send invoice"]);
  });

  it("chooses a day and a time where the business is, and schedules the email for then", async () => {
    const { schedules, sends } = await open({ later: {} });
    await item("Choose a day and time").trigger("click");
    await flushPromises();
    expect(
      win()
        .findAll("label")
        .map((l) => l.text()),
    ).toEqual(["To", "Subject", "Message", "Attach the PDF", "Day", "Time"]);
    expect(day().element.value).toBe("2026-12-09");
    expect(day().attributes("min")).toBe("2026-12-08");
    expect(day().attributes("max")).toBe("2026-12-22");
    expect(time().element.value).toBe("08:00");
    expect(document.activeElement).toBe(day().element);
    const help = win().get(`[id="${day().attributes("aria-describedby")}"]`);
    expect(help.text()).toBe("Eastern time, where the business is.");
    expect(time().attributes("aria-describedby")).toBe(help.attributes("id"));
    expect(win().get(".alert-info").text()).toBe(
      "It takes the next number when it goes: INV-2026-0004, unless another invoice is sent first. The email names the number it takes.",
    );
    expect(footer()).toEqual(["Cancel", "Schedule"]);
    expect(win().find('.modal-footer button[type="submit"] .bi-clock').exists()).toBe(true);

    await day().setValue("2026-12-10");
    await time().setValue("14:30");
    await submit();
    expect(schedules).toHaveBeenCalledWith(
      expect.objectContaining({ at: "2026-12-10T14:30", number: "INV-2026-0004" }),
    );
    expect(sends).not.toHaveBeenCalled();
  });

  it("names a time zone with no everyday name by its own name", async () => {
    await open({ later: { timeZone: "Europe/Dublin" } });
    await item("Choose a day and time").trigger("click");
    await flushPromises();
    expect(win().get("fieldset .form-text").text()).toBe("In the Europe/Dublin time zone, where the business is.");
  });

  it("puts a time from the menu that the server refuses in the fields, with why, until the time is changed", async () => {
    const after =
      "That is after the invoice is due, on Wednesday, December 23: choose an earlier day, or give it longer to pay.";
    const { w } = await open({ later: { schedule: () => Promise.reject(refused(after, "at")) } });
    await item("Monday morning").trigger("click");
    await flushPromises();
    expect(day().element.value).toBe("2026-12-14");
    expect(time().element.value).toBe("08:00");
    expect(feedback()).toEqual([after]);
    expect(day().classes()).toContain("is-invalid");
    expect(time().classes()).toContain("is-invalid");
    expect(w.emitted("scheduled")).toBeUndefined();
    expect(win().element.classList.contains("show")).toBe(true);
    await time().setValue("07:00");
    expect(feedback()).toEqual([]);
  });

  it("says what the server refused of the email under its field, and anything else under the fields", async () => {
    let refusal = refused("Give it a subject.", "subject");
    await open({ later: { schedule: () => Promise.reject(refusal) } });
    await item("Tomorrow morning").trigger("click");
    await flushPromises();
    expect(feedback()).toEqual(["Give it a subject."]);
    expect(win().find("fieldset").exists()).toBe(false);
    refusal = refused("Add a line to the invoice before sending it.", "lines");
    await item("Tomorrow morning").trigger("click");
    await flushPromises();
    expect(win().get(".alert-danger").text()).toBe("Add a line to the invoice before sending it.");
    expect(feedback()).toEqual([]);
  });

  it("sends it now instead, putting the fields away and what was said of their time", async () => {
    const { schedules, sends } = await open({
      later: { schedule: () => Promise.reject(refused("That time has passed: choose a later one.", "at")) },
    });
    await item("Choose a day and time").trigger("click");
    await submit(false);
    expect(feedback()).toEqual(["That time has passed: choose a later one."]);
    await win().get("fieldset .btn-link").trigger("click");
    expect(win().find("fieldset").exists()).toBe(false);
    expect(feedback()).toEqual([]);
    expect(win().find(".alert-danger").exists()).toBe(false);
    expect(footer()).toEqual(["Cancel", "Send later", "Send invoice"]);
    await submit();
    expect(schedules).toHaveBeenCalledTimes(1);
    expect(sends).toHaveBeenCalledTimes(1);
  });

  it("keeps a refusal of something else when it sends it now instead", async () => {
    await open({ later: { schedule: () => Promise.reject(refused("Give it a subject.", "subject")) } });
    await item("Choose a day and time").trigger("click");
    await submit(false);
    await win().get("fieldset .btn-link").trigger("click");
    expect(feedback()).toEqual(["Give it a subject."]);
  });

  it("says when a draft scheduled already goes, and chooses from that time", async () => {
    await open({ later: { sendsAt: "2026-12-11T09:30" } });
    expect(win().get(".alert-info").text()).toBe(
      "Scheduled to be sent Fri, Dec 11, 9:30 AM. Sending it now gives it the number INV-2026-0004 and calls off the send; Send later chooses another time.",
    );
    await item("Choose a day and time").trigger("click");
    await flushPromises();
    expect(day().element.value).toBe("2026-12-11");
    expect(time().element.value).toBe("09:30");
  });

  it("chooses from this morning for an invoice due today", async () => {
    await open({ later: { dueOn: "2026-12-08" } });
    await item("Choose a day and time").trigger("click");
    await flushPromises();
    expect(day().element.value).toBe("2026-12-08");
    expect(time().element.value).toBe("08:00");
  });

  it("schedules once however often it is asked while scheduling", async () => {
    let release: (d: Draft) => void = () => {};
    const { schedules } = await open({
      later: { schedule: () => new Promise<Draft>((resolve) => (release = resolve)) },
    });
    await item("Tomorrow morning").trigger("click");
    expect(win().get<HTMLButtonElement>('[data-bs-toggle="dropdown"]').element.disabled).toBe(true);
    expect(sendButton().element.disabled).toBe(true);
    await item("Monday morning").trigger("click");
    expect(schedules).toHaveBeenCalledTimes(1);
    const hidden = once(win().element, "hidden.bs.modal");
    release({ ...draft, schedule: schedule() });
    await flushPromises();
    await hidden;
  });

  it("tells of a draft scheduled after the window was closed while it was being scheduled", async () => {
    let release: (d: Draft) => void = () => {};
    const waits = { ...draft, schedule: schedule() };
    const { w } = await open({ later: { schedule: () => new Promise<Draft>((resolve) => (release = resolve)) } });
    await item("Tomorrow morning").trigger("click");
    await flushPromises();
    const hidden = once(win().element, "hidden.bs.modal");
    await win().get('[data-bs-dismiss="modal"]').trigger("click");
    await hidden;
    expect(w.emitted("scheduled")).toBeUndefined();
    release(waits);
    await flushPromises();
    expect(w.emitted("scheduled")).toEqual([[waits]]);
  });

  it("schedules nothing before the email has come", async () => {
    let release: (e: Email) => void = () => {};
    const { schedules } = await open({ load: () => new Promise<Email>((resolve) => (release = resolve)), later: {} });
    const toggle = () => win().get<HTMLButtonElement>('[data-bs-toggle="dropdown"]');
    expect(toggle().element.disabled).toBe(true);
    await item("Tomorrow morning").trigger("click");
    await flushPromises();
    expect(schedules).not.toHaveBeenCalled();
    release(email);
    await flushPromises();
    expect(toggle().element.disabled).toBe(false);
  });

  it("starts again without the day and time each time it opens", async () => {
    const { w } = await open({ later: {} });
    await item("Choose a day and time").trigger("click");
    await flushPromises();
    const hidden = once(win().element, "hidden.bs.modal");
    await win().get(".modal-footer button").trigger("click");
    await hidden;
    expect(w.emitted("scheduled")).toBeUndefined();
    await w.setProps({ open: false });
    const shown = once(win().element, "shown.bs.modal");
    await w.setProps({ open: true });
    await shown;
    expect(win().find("fieldset").exists()).toBe(false);
    expect(footer()).toEqual(["Cancel", "Send later", "Send invoice"]);
  });
});
