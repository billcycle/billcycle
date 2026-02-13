// SPDX-License-Identifier: Apache-2.0
import { DOMWrapper, flushPromises, mount, type VueWrapper } from "@vue/test-utils";
import { afterEach, describe, expect, it, vi } from "vitest";

import { ApiError } from "@/api/http";
import type { Email, Outgoing, Sent } from "@/features/invoices/api";
import SendModal from "@/features/invoices/components/SendModal.vue";

import { sentInvoice } from "./invoices";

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
};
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

interface Opening {
  load?: () => Promise<Email>;
  send?: (o: Outgoing) => Promise<Sent>;
  again?: boolean;
}
async function open({
  load = () => Promise.resolve(email),
  send = () => Promise.resolve(sentInvoice()),
  again,
}: Opening = {}) {
  const loads = vi.fn(load);
  const sends = vi.fn(send);
  wrapper = mount(SendModal, {
    props: { open: false, customer: "Harbor & Pine Dental", load: loads, send: sends, ...(again ? { again } : {}) },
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
    ).toEqual(["To", "Subject", "Message"]);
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
      number: "INV-2026-0004",
    });
    // Not until the window has gone.
    expect(w.emitted("sent")).toBeUndefined();
    await hidden;
    expect(w.emitted("sent")).toEqual([[done]]);
    expect(w.emitted("update:open")).toEqual([[false]]);
  });

  it("says, sending again, that each address gets a link of its own, and sends no number, as it has one", async () => {
    const { sends } = await open({ again: true });
    expect(win().get(".alert-info").text()).toBe(
      "Each address gets a link of its own. The email’s View invoice button opens this invoice only.",
    );
    await submit();
    expect(sends.mock.calls[0]![0]).not.toHaveProperty("number");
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
});
