// SPDX-License-Identifier: Apache-2.0
import { DOMWrapper, flushPromises, mount, type VueWrapper } from "@vue/test-utils";
import { afterEach, describe, expect, it, vi } from "vitest";

import { sam } from "@/__tests__/staff";
import { ApiError } from "@/api/http";
import type { Quote, QuoteEmail, Sending } from "@/features/quotes/api";
import QuoteSendModal from "@/features/quotes/components/QuoteSendModal.vue";
import { useAdminSessionStore, type Staff } from "@/stores/adminSession";
import { firstStart, useBusinessStore } from "@/stores/business";

import { sentQuote } from "./quotes";

let wrapper: VueWrapper | null = null;
afterEach(() => {
  wrapper?.unmount();
  wrapper = null;
});

// The email Northwind Cycles' template writes for the drawing's quote, which Extend and resend would give a last day
// of January 7.
const email: QuoteEmail = {
  to: ["shop@northwindcycles.example"],
  subject: "Quote QUO-2026-0093 from Fjord Works: Online store, wholesale portal",
  message: "Hi Ava,\n\nHere is the quote for the wholesale portal.",
  attach_pdf: true,
  valid_until: "2027-01-07",
};
// The roles, by what they may do with it: Billing sends invoices too, as approving a quote does; Staff send quotes
// alone.
const billing: Staff = { ...sam, role: "billing", permissions: ["customers.read", "quotes.send", "invoices.send"] };
const staff: Staff = { ...sam, role: "staff", permissions: ["customers.read", "quotes.send"] };
// Read is an email being read, for the test to end.
interface Read {
  resolve: (e: QuoteEmail) => void;
  reject: (e: Error) => void;
}
const refused = (message: string, field?: string) =>
  new ApiError(422, message, "validation", field === undefined ? {} : { field });

async function once(el: Element, event: "shown.bs.modal" | "hidden.bs.modal"): Promise<void> {
  await new Promise<void>((resolve) => el.addEventListener(event, () => resolve(), { once: true }));
  await flushPromises();
}
const win = () => new DOMWrapper(document.body.querySelector<HTMLElement>(".modal")!);
const chips = () =>
  win()
    .findAll(".bc-admin-to .badge .text-truncate")
    .map((s) => s.text());
const labelled = (label: string) => {
  const l = win()
    .findAll("label")
    .find((x) => x.text() === label)!;
  return win().get<HTMLInputElement>(`[id="${l.attributes("for")}"]`);
};
const sendButton = () => win().get<HTMLButtonElement>('.modal-footer button[type="submit"]');
const feedback = () =>
  win()
    .findAll(".invalid-feedback")
    .map((f) => f.text());

interface Opening {
  load?: () => Promise<QuoteEmail>;
  send?: (s: Sending) => Promise<Quote>;
  extend?: boolean;
  who?: string;
  me?: Staff;
}
async function open({
  load = () => Promise.resolve(email),
  send = () => Promise.resolve(sentQuote()),
  extend,
  who = "Ava",
  me = billing,
}: Opening = {}) {
  useAdminSessionStore().me = me;
  const loads = vi.fn(load);
  const sends = vi.fn(send);
  wrapper = mount(QuoteSendModal, {
    props: { open: false, number: "QUO-2026-0093", who, load: loads, send: sends, today: "2026-12-08", extend },
    attachTo: document.body,
  });
  const shown = once(win().element, "shown.bs.modal");
  await wrapper.setProps({ open: true });
  await shown;
  return { w: wrapper, loads, sends };
}
async function submit(closes = true): Promise<void> {
  const hidden = closes ? once(win().element, "hidden.bs.modal") : null;
  await win().get("form").trigger("submit");
  await flushPromises();
  await hidden;
}

describe("the quote's send window", () => {
  it("is the email as drawn, as the customer's template writes it", async () => {
    const { loads } = await open();
    expect(loads).toHaveBeenCalledTimes(1);
    expect(win().get(".modal-title").text()).toBe("Send QUO-2026-0093");
    expect(win().get(".modal-dialog").classes()).toContain("modal-lg");
    expect(
      win()
        .findAll("label")
        .map((l) => l.text()),
    ).toEqual(["To", "Subject", "Message", "Attach the PDF"]);
    expect(chips()).toEqual(["shop@northwindcycles.example"]);
    expect(labelled("Subject").element.value).toBe(email.subject);
    expect(labelled("Message").element.value).toBe(email.message);
    expect(labelled("Attach the PDF").element.checked).toBe(true);
    expect(win().get('[role="note"]').text()).toBe(
      "The email’s Review quote button opens this quote only. Ava can approve it there with a typed name, or decline it with a reason.",
    );
    expect(
      win()
        .findAll(".modal-footer button")
        .map((b) => b.text()),
    ).toEqual(["Cancel", "Send quote"]);
  });

  it.each([
    [
      "names the contact who answers it from the link",
      "Ava",
      true,
      "The email’s Review quote button opens this quote only. Ava can approve it there with a typed name, or decline it with a reason.",
    ],
    [
      "says they for a customer with no contact",
      "",
      true,
      "The email’s Review quote button opens this quote only. They can approve it there with a typed name, or decline it with a reason.",
    ],
    [
      "says no more than what the button opens while links may not answer, which then needs a sign-in",
      "Ava",
      false,
      "The email’s Review quote button opens this quote only.",
    ],
  ])("%s", async (_, who, fromLink, want) => {
    useBusinessStore().facts = {
      name: "Fjord Works",
      email: "",
      phone: "",
      version: "",
      site: "",
      time_zone: "",
      brand: null,
      portal: { ...firstStart, approve_from_link: fromLink },
      notice: "",
      can_pay: false,
    };
    await open({ who });
    expect(win().get('[role="note"]').text()).toBe(want);
  });

  it("says to a role that may not send invoices that it is only read by those who do not approve quotes", async () => {
    await open({ me: staff });
    expect(win().get('[role="note"]').text()).toBe(
      "The email’s Review quote button opens this quote only. Ava can approve it there with a typed name, or decline it with a reason. Sent to anyone who does not approve quotes for the customer, it opens the quote to read.",
    );
  });

  it("sends the email as changed, and says it was sent once it has closed", async () => {
    const { w, sends } = await open();
    await labelled("To").setValue("ava@northwindcycles.example");
    await labelled("To").trigger("keydown", { key: "Enter" });
    expect(chips()).toEqual(["shop@northwindcycles.example", "ava@northwindcycles.example"]);
    await labelled("Subject").setValue("Your quote");
    await labelled("Message").setValue("Hi Ava,\n\nAs we said.");
    await labelled("Attach the PDF").setValue(false);
    await submit();
    expect(sends).toHaveBeenCalledWith({
      to: ["shop@northwindcycles.example", "ava@northwindcycles.example"],
      subject: "Your quote",
      message: "Hi Ava,\n\nAs we said.",
      attach_pdf: false,
    });
    expect(w.emitted("sent")).toEqual([[sentQuote()]]);
    expect(w.emitted("update:open")).toEqual([[false]]);
  });

  it("tells of a quote sent after the window was closed while it was being sent", async () => {
    let went: (q: Quote) => void = () => {};
    const { w } = await open({ send: () => new Promise<Quote>((resolve) => (went = resolve)) });
    await submit(false);
    const hidden = once(win().element, "hidden.bs.modal");
    await win().get('[data-bs-dismiss="modal"]').trigger("click");
    await hidden;
    expect(w.emitted("sent")).toBeUndefined();
    went(sentQuote());
    await flushPromises();
    expect(w.emitted("sent")).toEqual([[sentQuote()]]);
  });

  it("sends nothing when it is closed by its own button", async () => {
    const { w, sends } = await open();
    const hidden = once(win().element, "hidden.bs.modal");
    await win().get(".modal-footer [data-bs-dismiss=modal]").trigger("click");
    await hidden;
    expect(w.emitted("update:open")).toEqual([[false]]);
    expect(w.emitted("sent")).toBeUndefined();
    expect(sends).not.toHaveBeenCalled();
  });

  it("extends with a last day first, which starts as the one Settings gives", async () => {
    const { sends } = await open({ extend: true });
    expect(win().get(".modal-title").text()).toBe("Extend and resend QUO-2026-0093");
    expect(
      win()
        .findAll("label")
        .map((l) => l.text()),
    ).toEqual(["Valid until", "To", "Subject", "Message", "Attach the PDF"]);
    const valid = labelled("Valid until");
    expect(valid.element.value).toBe("2027-01-07");
    expect(valid.attributes("min")).toBe("2026-12-08");
    await valid.setValue("2027-01-14");
    await submit();
    expect(sends.mock.calls[0]![0].valid_until).toBe("2027-01-14");
  });

  it("says a refusal under the field it names until it is changed, and the rest under the fields", async () => {
    const answers = [
      refused("Add someone to send it to.", "to"),
      refused("Give it a subject.", "subject"),
      refused("Write a message.", "message"),
      refused("A quote is sent valid until today or later.", "valid_until"),
      refused("Add a line to the quote before sending it.", "lines"),
    ];
    await open({ extend: true, send: () => Promise.reject(answers.shift()!) });
    await submit(false);
    expect(feedback()).toEqual(["Add someone to send it to."]);
    await submit(false);
    expect(feedback()).toEqual(["Give it a subject."]);
    await labelled("Subject").setValue("Changed");
    expect(feedback()).toEqual([]);
    await submit(false);
    expect(feedback()).toEqual(["Write a message."]);
    await submit(false);
    expect(feedback()).toEqual(["A quote is sent valid until today or later."]);
    await labelled("Valid until").setValue("2027-02-01");
    expect(feedback()).toEqual([]);
    await submit(false);
    expect(win().get(".alert-danger").text()).toBe("Add a line to the quote before sending it.");
    expect(sendButton().element.disabled).toBe(false);
  });

  it("says a refused last day under the fields when it has none, and what went wrong reading the email", async () => {
    await open({ send: () => Promise.reject(refused("QUO-2026-0093 ran out.", "valid_until")) });
    await submit(false);
    expect(feedback()).toEqual([]);
    expect(win().get(".alert-danger").text()).toBe("QUO-2026-0093 ran out.");
    wrapper!.unmount();
    wrapper = null;

    await open({ load: () => Promise.reject(new ApiError(500, "Something went wrong.", "internal", {})) });
    expect(win().get(".alert-danger").text()).toBe("Something went wrong.");
    expect(win().find("input").exists()).toBe(false);
    expect(sendButton().element.disabled).toBe(true);
    await submit(false);
  });

  it("sends nothing twice while sending, and leaves a closed window's late email alone", async () => {
    let release: (q: Quote) => void = () => {};
    const { sends } = await open({ send: () => new Promise<Quote>((resolve) => (release = resolve)) });
    void win().get("form").trigger("submit");
    await flushPromises();
    await win().get("form").trigger("submit");
    expect(sends).toHaveBeenCalledTimes(1);
    expect(sendButton().element.disabled).toBe(true);
    const hidden = once(win().element, "hidden.bs.modal");
    release(sentQuote());
    await flushPromises();
    await hidden;
    wrapper!.unmount();
    wrapper = null;

    let late: (e: QuoteEmail) => void = () => {};
    const { w } = await open({ load: () => new Promise<QuoteEmail>((resolve) => (late = resolve)) });
    const hidden2 = once(win().element, "hidden.bs.modal");
    await w.setProps({ open: false });
    await hidden2;
    late(email);
    await flushPromises();
    expect(chips()).toEqual([]);
    expect(w.emitted("sent")).toBeUndefined();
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
    await labelled("Subject").setValue("Changed");
    end(reads[0]!);
    await flushPromises();
    expect(labelled("Subject").element.value).toBe("Changed");
    expect(win().text()).not.toContain("Too late.");
  });
});
