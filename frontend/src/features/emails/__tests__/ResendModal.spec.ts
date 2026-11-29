// SPDX-License-Identifier: Apache-2.0
import { DOMWrapper, flushPromises, mount, type VueWrapper } from "@vue/test-utils";
import { afterEach, beforeEach, describe, expect, it, vi } from "vitest";

import { answer, asked, held, sent, type Answers } from "@/__tests__/answer";
import { json } from "@/__tests__/staff";
import type { EmailRecord } from "@/features/emails/api";
import ResendModal from "@/features/emails/components/ResendModal.vue";

const fetchMock = vi.fn<typeof fetch>();
beforeEach(() => vi.stubGlobal("fetch", fetchMock));
let wrapper: VueWrapper | null = null;
afterEach(() => {
  wrapper?.unmount();
  wrapper = null;
  fetchMock.mockReset();
  vi.unstubAllGlobals();
});

// Harbor & Pine Dental's invoice, which their mailbox refused, sent to the address their invoices go to.
const bounced: EmailRecord = {
  id: 8,
  template: "invoice",
  language: "en",
  to_name: "Dana Fields",
  to_address: "dana@harborpine.example",
  staff_id: null,
  subject: "New invoice: Website redesign",
  status: "failed",
  attempts: 1,
  next_attempt_at: null,
  expires_at: null,
  last_error: "mail.harborpine.example refused the address: 552 5.2.2 Mailbox full",
  sent_at: null,
  bounced_at: null,
  created_at: "2026-12-07T14:24:00Z",
  customer: { slug: "harbor-pine-dental", name: "Harbor & Pine Dental" },
  handled: false,
  resendable: true,
  message_id: "",
  tries: [],
  invoice: { number: "INV-2026-0042", status: "due" },
  credit_note: null,
  quote: null,
  from_name: "Fjord Works",
  from_address: "billing@fjord.example",
  handled_at: null,
  handled_by: "",
  resent_as: null,
  kept: true,
  billing: true,
};
const RESEND = "POST /admin/emails/8/resend";
const resent: EmailRecord = {
  ...bounced,
  handled: true,
  resendable: false,
  handled_at: "2026-12-07T22:00:00Z",
  handled_by: "Sam Ortiz",
  resent_as: 9,
};
const refused = (error: string, code: string, status: number, field?: string) => () =>
  json({ error, code, details: field ? { field } : {} }, status);

// once is when the window next says it has opened or closed: Bootstrap takes a moment over each.
async function once(el: Element, event: "shown.bs.modal" | "hidden.bs.modal"): Promise<void> {
  await new Promise<void>((resolve) => el.addEventListener(event, () => resolve(), { once: true }));
  await flushPromises();
}
const win = () => new DOMWrapper(document.body.querySelector<HTMLElement>(".modal")!);
const to = () => win().get<HTMLInputElement>('input[type="email"]');
const billing = () => win().find<HTMLInputElement>('input[type="checkbox"]');
const send = () => win().get<HTMLButtonElement>(".modal-footer .btn-primary");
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

async function open(record: EmailRecord = bounced, answers: Answers = { [RESEND]: resent }) {
  answer(fetchMock, answers);
  wrapper = mount(ResendModal, { props: { open: false, record }, attachTo: document.body });
  const shown = once(win().element, "shown.bs.modal");
  await wrapper.setProps({ open: true });
  await shown;
  return wrapper;
}

describe("the resend window", () => {
  it("says where the email failed, and starts from that address, ready to be typed over", async () => {
    const select = vi.spyOn(HTMLInputElement.prototype, "select");
    await open();
    expect(win().get(".modal-title").text()).toBe("Resend the invoice");
    expect(win().get(".modal-body p").text()).toBe(
      "The email to dana@harborpine.example failed. Send it there again, or to another address.",
    );
    expect(win().get("label").text()).toBe("Send to *");
    expect(to().element.value).toBe("dana@harborpine.example");
    // An email field has no selection to read, so what it was asked is what is checked.
    expect(document.activeElement).toBe(to().element);
    expect(select.mock.contexts).toEqual([to().element]);
    select.mockRestore();
    expect(
      win()
        .findAll(".modal-footer button")
        .map((b) => b.text()),
    ).toEqual(["Cancel", "Resend invoice"]);
    expect(send().element.disabled).toBe(false);
  });

  it("offers to make another address the billing email, in place of the one that failed", async () => {
    await open();
    expect(win().get(".form-check-label").text()).toBe("Make it the billing email for Harbor & Pine Dental");
    expect(win().get(".form-check .form-text").text()).toBe(
      "Invoices go there from now on, in place of dana@harborpine.example.",
    );
    // An address cannot take its own place.
    expect(billing().element.disabled).toBe(true);
    await to().setValue("accounts@harborpine.example");
    expect(billing().element.disabled).toBe(false);
    await billing().setValue(true);
    // Typed back, whatever its case, the box is let go.
    await to().setValue(" DANA@harborpine.example ");
    expect(billing().element.disabled).toBe(true);
    expect(billing().element.checked).toBe(false);
  });

  it("sends the invoice to the address typed, making it the billing email, and says so once the window has closed", async () => {
    const w = await open();
    await to().setValue(" accounts@harborpine.example ");
    await billing().setValue(true);
    const hidden = once(win().element, "hidden.bs.modal");
    await win().get("form").trigger("submit");
    await flushPromises();
    expect(sent(fetchMock, RESEND)).toEqual({ to: "accounts@harborpine.example", billing: true });
    expect(w.emitted("resent")).toBeUndefined();
    await hidden;
    expect(w.emitted("resent")).toEqual([[resent, "accounts@harborpine.example"]]);
  });

  it("sends it to the same address again, leaving where invoices go as it is", async () => {
    const w = await open();
    await submit();
    expect(sent(fetchMock, RESEND)).toEqual({ to: "dana@harborpine.example", billing: false });
    expect(w.emitted("resent")).toEqual([[resent, "dana@harborpine.example"]]);
  });

  it("does not offer the billing email for an address invoices do not go to, nor for an email to nobody's", async () => {
    await open({ ...bounced, billing: false });
    expect(billing().exists()).toBe(false);
    expect(win().get(".modal-body > div").classes()).toContain("mb-0");
    wrapper!.unmount();

    await open({ ...bounced, customer: null });
    expect(billing().exists()).toBe(false);
  });

  it("waits for an address", async () => {
    await open();
    await to().setValue("  ");
    expect(send().element.disabled).toBe(true);
    await submit(false);
    expect(asked(fetchMock)).toEqual([]);
  });

  it("says under the address what the server refused in it until it is changed, and anything else under the fields", async () => {
    const w = await open(bounced, {
      [RESEND]: refused("Type an email address, such as name@example.com.", "validation_failed", 422, "to"),
    });
    await to().setValue("accounts@harborpine");
    await submit(false);
    expect(feedback()).toEqual(["Type an email address, such as name@example.com."]);
    expect(to().classes()).toContain("is-invalid");
    await to().setValue("accounts@harborpine.example");
    expect(feedback()).toEqual([]);

    answer(fetchMock, { [RESEND]: refused("Sam Ortiz dealt with this email already.", "conflict", 409) });
    await submit(false);
    expect(win().get(".alert-danger").text()).toBe("Sam Ortiz dealt with this email already.");
    expect(feedback()).toEqual([]);
    expect(w.emitted("resent")).toBeUndefined();
  });

  it("starts again from the address that failed each time it opens", async () => {
    const w = await open(bounced, {
      [RESEND]: refused("Type an email address, such as name@example.com.", "validation_failed", 422, "to"),
    });
    await to().setValue("accounts@harborpine");
    await submit(false);
    const hidden = once(win().element, "hidden.bs.modal");
    await win().get(".modal-footer .btn-outline-secondary").trigger("click");
    await hidden;
    expect(w.emitted("resent")).toBeUndefined();

    await w.setProps({ open: false });
    const shown = once(win().element, "shown.bs.modal");
    await w.setProps({ open: true });
    await shown;
    expect(to().element.value).toBe("dana@harborpine.example");
    expect(feedback()).toEqual([]);
  });

  it("sends once however often it is asked while sending", async () => {
    let release: (r: Response) => void = () => {};
    await open(bounced, {
      [RESEND]: () => new Promise<Response>((resolve) => (release = resolve)) as unknown as Response,
    });
    await win().get("form").trigger("submit");
    expect(send().element.disabled).toBe(true);
    await win().get("form").trigger("submit");
    expect(fetchMock).toHaveBeenCalledTimes(1);
    const hidden = once(win().element, "hidden.bs.modal");
    release(json(resent));
    await flushPromises();
    await hidden;
  });

  it("tells of an email sent again after the window was closed while it was being sent", async () => {
    let release: (r: Response) => void = () => {};
    const w = await open(bounced, {
      [RESEND]: () => new Promise<Response>((resolve) => (release = resolve)) as unknown as Response,
    });
    await submit(false);
    const hidden = once(win().element, "hidden.bs.modal");
    await win().get('[data-bs-dismiss="modal"]').trigger("click");
    await hidden;
    expect(w.emitted("resent")).toBeUndefined();
    release(json(resent));
    await flushPromises();
    expect(w.emitted("resent")).toEqual([[resent, "dana@harborpine.example"]]);
  });

  it("says the address it was sent to, whatever is typed while it is being sent", async () => {
    const sending = held();
    const w = await open(bounced, { [RESEND]: sending.answer });
    await submit(false);
    await win().get("input").setValue("office@harborpine.example");
    const hidden = once(win().element, "hidden.bs.modal");
    await sending.give(json(resent));
    await hidden;
    expect(w.emitted("resent")).toEqual([[resent, "dana@harborpine.example"]]);
  });
});
