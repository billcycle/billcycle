// SPDX-License-Identifier: Apache-2.0
import { DOMWrapper, flushPromises, mount, type VueWrapper } from "@vue/test-utils";
import { afterEach, beforeEach, describe, expect, it, vi } from "vitest";

import { answer, asked, sent, type Answers } from "@/__tests__/answer";
import { json } from "@/__tests__/staff";
import { button, control, footer, once, submit, win } from "@/features/custom-fields/__tests__/fields";
import type { PortalPerson } from "@/features/portal-people/api";
import PortalPersonModal from "@/features/portal-people/components/PortalPersonModal.vue";
import { firstStart, useBusinessStore } from "@/stores/business";
import { useToastsStore } from "@/stores/toasts";

import { frontDesk, jamie, nora } from "./people";

const fetchMock = vi.fn<typeof fetch>();
beforeEach(() => {
  vi.stubGlobal("fetch", fetchMock);
});
let wrapper: VueWrapper | null = null;
afterEach(() => {
  wrapper?.unmount();
  wrapper = null;
  fetchMock.mockReset();
  vi.unstubAllGlobals();
});

const toasts = () => useToastsStore().items.map((t) => [t.kind, t.message]);

// open shows the window for person, or to add one, over the page, for the business named name.
async function open(person: PortalPerson | null, answers: Answers = {}, name = "Fjord Works"): Promise<VueWrapper> {
  useBusinessStore().facts = {
    name,
    email: "billing@fjord.example",
    phone: "",
    version: "1.0.0",
    site: "billing.fjord.example",
    time_zone: "",
    brand: null,
    portal: firstStart,
    notice: "",
    can_pay: false,
  };
  answer(fetchMock, answers);
  wrapper = mount(PortalPersonModal, { props: { open: false, person }, attachTo: document.body });
  const shown = once(win().element, "shown.bs.modal");
  await wrapper.setProps({ open: true });
  await shown;
  return wrapper;
}
const radios = () =>
  win()
    .findAll<HTMLInputElement>("input[type=radio]")
    .map((r) => {
      const label = win().get(`label[for="${CSS.escape(r.attributes("id")!)}"]`);
      return [label.get(".fw-semibold").text(), label.get(".small").text(), r.element.checked];
    });
// role is the radio of the role named, by the name over what it allows.
function role(name: string): DOMWrapper<HTMLInputElement> {
  const label = win()
    .findAll("label")
    .find((l) => l.find(".fw-semibold").exists() && l.get(".fw-semibold").text() === name)!;
  return win().find<HTMLInputElement>(`#${CSS.escape(label.attributes("for")!)}`);
}
const checks = () =>
  win()
    .findAll<HTMLInputElement>("input[type=checkbox]")
    .map((c) => [
      win()
        .get(`label[for="${CSS.escape(c.attributes("id")!)}"]`)
        .text(),
      c.element.checked,
    ]);
const help = (label: string) => {
  const described = control(label).attributes("aria-describedby");
  return described
    ? win()
        .get(`#${CSS.escape(described)}`)
        .text()
    : "";
};

describe("Add someone", () => {
  it("adds somebody who pays the invoices, inviting them, as drawn", async () => {
    const w = await open(null, { "POST /portal/people": () => json(jamie, 201) });
    expect(win().get(".modal-title").text()).toBe("Add someone");
    expect(document.activeElement).toBe(control("Name").element);
    expect(control("Name").attributes("placeholder")).toBe("Full name");
    expect(control("Email").attributes("placeholder")).toBe("name@company.example");
    expect(control("Email").attributes("type")).toBe("email");
    expect([control("Name").element.disabled, control("Email").element.disabled]).toEqual([false, false]);
    expect(win().findAll(".col-sm-6")).toHaveLength(2);
    expect(
      win()
        .findAll("legend")
        .map((l) => l.text()),
    ).toEqual(["What they can do", "What they get by email"]);
    expect(radios()).toEqual([
      ["Pays invoices", "Sees and pays invoices, and sees payments and receipts.", true],
      ["Approves quotes", "Sees invoices and quotes, and approves or declines quotes.", false],
      [
        "Account owner",
        "Everything: pays, approves quotes, and manages payment methods, autopay, details and people.",
        false,
      ],
      ["Email only", "Gets copies by email, and cannot sign in.", false],
    ]);
    // Quotes are off to start with, as drawn, each check beside the next.
    expect(checks()).toEqual([
      ["Invoices", true],
      ["Receipts", true],
      ["Quotes", false],
      ["Reminders", true],
    ]);
    expect(win().findAll(".form-check-inline")).toHaveLength(4);
    expect(win().get("p.small").text()).toBe(
      "They get an email to sign in, with no password to set up. If they already sign in for another customer of " +
        "Fjord Works, as a bookkeeper might, your account is added to that sign-in. Fjord Works is told too.",
    );
    expect(footer()).toEqual(["Cancel", "Send invitation"]);
    expect(win().get(".modal-footer .btn-primary").text()).toBe("Send invitation");

    await control("Name").setValue(" Jamie Cole ");
    await control("Email").setValue("jamie.cole@bookkeeping.example ");
    await submit();
    expect(sent(fetchMock, "POST /portal/people")).toEqual({
      name: "Jamie Cole",
      email: "jamie.cole@bookkeeping.example",
      role: "pays",
      invoices: true,
      receipts: true,
      quotes: false,
      reminders: true,
    });
    expect(toasts()).toEqual([
      ["success", "Added Jamie Cole. An invitation to sign in is on its way to jamie.cole@bookkeeping.example."],
    ]);
    expect(w.emitted("saved")).toEqual([[jamie]]);
    expect(w.emitted("update:open")).toEqual([[false]]);
  });

  it("says what adding somebody does before the business has a name, or while the server has not said it", async () => {
    await open(null, {}, "");
    const nameless =
      "They get an email to sign in, with no password to set up. If they already sign in for another customer, as a " +
      "bookkeeper might, your account is added to that sign-in. Staff are told too.";
    expect(win().get("p.small").text()).toBe(nameless);
    useBusinessStore().facts = null;
    await flushPromises();
    expect(win().get("p.small").text()).toBe(nameless);
  });

  it("adds nobody when Cancel closes it, and tells the page that it closed", async () => {
    const w = await open(null);
    await control("Email").setValue("jamie.cole@bookkeeping.example");
    const hidden = once(win().element, "hidden.bs.modal");
    await button("Cancel").trigger("click");
    await hidden;
    expect(w.emitted("update:open")).toEqual([[false]]);
    expect(w.emitted("saved")).toBeUndefined();
    expect(asked(fetchMock)).toEqual([]);
  });

  it("adds somebody who gets copies alone without an invitation, and opens afresh", async () => {
    const w = await open(null, { "POST /portal/people": () => json(frontDesk, 201) });
    await control("Name").setValue("Front desk");
    await control("Email").setValue("frontdesk@harborpine.example");
    await role("Email only").setValue(true);
    await control("Receipts").setValue(false);
    await control("Reminders").setValue(false);
    expect(win().find("p.small").exists()).toBe(false);
    expect(footer()).toEqual(["Cancel", "Add"]);
    await submit();
    expect(sent(fetchMock, "POST /portal/people")).toMatchObject({
      role: "email",
      invoices: true,
      receipts: false,
      quotes: false,
      reminders: false,
    });
    expect(toasts()).toEqual([["success", "Added Front desk."]]);

    await w.setProps({ open: false });
    const shown = once(win().element, "shown.bs.modal");
    await w.setProps({ open: true });
    await shown;
    expect(control("Name").element.value).toBe("");
    expect(radios()[0]![2]).toBe(true);
  });

  it("marks the field the server refuses, with why, and says anything else over the buttons", async () => {
    await open(null, {
      "POST /portal/people": () =>
        json(
          {
            error: "Jamie Cole is one of your people already.",
            code: "validation_failed",
            details: { field: "email" },
          },
          422,
        ),
    });
    await control("Email").setValue("jamie.cole@bookkeeping.example");
    await submit(false);
    expect(control("Email").classes()).toContain("is-invalid");
    expect(win().get(".invalid-feedback").text()).toBe("Jamie Cole is one of your people already.");
    expect(win().find(".alert").exists()).toBe(false);

    // Their name and what they can do say their own.
    for (const [refused, why, marked] of [
      ["name", "That is too long: 255 characters at most.", () => control("Name")],
      ["role", "Choose what they can do.", () => role("Pays invoices")],
    ] as const) {
      answer(fetchMock, {
        "POST /portal/people": () => json({ error: why, code: "validation_failed", details: { field: refused } }, 422),
      });
      await submit(false);
      expect(
        win()
          .findAll(".invalid-feedback")
          .map((f) => f.text()),
      ).toEqual([why]);
      expect(marked().classes()).toContain("is-invalid");
      expect(win().find(".alert").exists()).toBe(false);
    }

    answer(fetchMock, {
      "POST /portal/people": () =>
        json(
          {
            error:
              "10 people have been added to your account in the last hour. Wait a while before adding anyone else.",
            code: "rate_limited",
          },
          429,
        ),
    });
    await submit(false);
    expect(control("Email").classes()).not.toContain("is-invalid");
    expect(win().get(".alert-danger").text()).toBe(
      "10 people have been added to your account in the last hour. Wait a while before adding anyone else.",
    );
    expect(toasts()).toEqual([]);
  });
});

describe("Edit", () => {
  it("changes somebody, their address as it was added", async () => {
    const w = await open(nora, { "PUT /portal/people/2": { ...nora, name: "Dr. Nora Fields-Hart", role: "owner" } });
    expect(win().get(".modal-title").text()).toBe("Edit Dr. Nora Fields");
    expect(control("Name").element.value).toBe("Dr. Nora Fields");
    expect(control("Name").element.disabled).toBe(false);
    expect(control("Email").element.value).toBe("nora@harborpine.example");
    expect(control("Email").element.disabled).toBe(true);
    expect(help("Email")).toBe("An address stays as it was added. Add someone else for a new one.");
    expect(radios().map((r) => r[2])).toEqual([false, true, false, false]);
    expect(checks()).toEqual([
      ["Invoices", false],
      ["Receipts", false],
      ["Quotes", true],
      ["Reminders", false],
    ]);
    expect(win().find("p.small").exists()).toBe(false);
    expect(footer()).toEqual(["Remove", "Cancel", "Save"]);
    expect(button("Remove").classes()).toEqual(expect.arrayContaining(["btn-outline-danger", "me-auto"]));

    await control("Name").setValue("Dr. Nora Fields-Hart");
    await role("Account owner").setValue(true);
    await control("Invoices").setValue(true);
    await submit();
    expect(sent(fetchMock, "PUT /portal/people/2")).toEqual({
      name: "Dr. Nora Fields-Hart",
      email: "nora@harborpine.example",
      role: "owner",
      invoices: true,
      receipts: false,
      quotes: true,
      reminders: false,
    });
    expect(toasts()).toEqual([["success", "Saved Dr. Nora Fields-Hart."]]);
    expect(w.emitted("saved")).toHaveLength(1);
  });

  it("keeps the name of somebody who belongs to other customers too, saying why", async () => {
    await open(jamie);
    expect(control("Name").element.disabled).toBe(true);
    expect(document.activeElement).toBe(role("Pays invoices").element);
    expect(help("Name")).toBe(
      "Jamie Cole belongs to other customers of Fjord Works too, so keeps the name they have there.",
    );
    wrapper!.unmount();
    wrapper = null;
    await open(jamie, {}, "");
    expect(help("Name")).toBe("Jamie Cole belongs to other customers too, so keeps the name they have there.");
  });

  it("removes somebody, which closes the window, and says why it could not", async () => {
    const w = await open(frontDesk, {
      "DELETE /portal/people/4": () =>
        json({ error: "Front desk is your account's contact, so stays as they are.", code: "conflict" }, 409),
    });
    await button("Remove").trigger("click");
    await flushPromises();
    expect(win().get(".alert-danger").text()).toBe("Front desk is your account's contact, so stays as they are.");
    expect(w.emitted("removed")).toBeUndefined();

    answer(fetchMock, { "DELETE /portal/people/4": () => new Response(null, { status: 204 }) });
    const hidden = once(win().element, "hidden.bs.modal");
    await button("Remove").trigger("click");
    await hidden;
    expect(asked(fetchMock)).toEqual(["DELETE /portal/people/4", "DELETE /portal/people/4"]);
    expect(toasts()).toEqual([["success", "Front desk is no longer one of your people."]]);
    expect(w.emitted("removed")).toEqual([[frontDesk]]);
  });
});
