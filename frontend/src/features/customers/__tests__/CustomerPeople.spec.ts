// SPDX-License-Identifier: Apache-2.0
import { DOMWrapper, flushPromises, mount, type VueWrapper } from "@vue/test-utils";
import { afterEach, beforeEach, describe, expect, it, vi } from "vitest";

import { answer, asked, sent, type Answers } from "@/__tests__/answer";
import { json, sam } from "@/__tests__/staff";
import { onePage } from "@/__tests__/onPage";
import { button, control, footer, once, submit, win } from "@/features/custom-fields/__tests__/fields";
import type { Customer, MemberRole, Person } from "@/features/customers/api";
import CustomerPeople from "@/features/customers/components/CustomerPeople.vue";
import PersonModal from "@/features/customers/components/PersonModal.vue";
import { useAdminSessionStore, type Staff } from "@/stores/adminSession";
import { useToastsStore } from "@/stores/toasts";
import { leaveFor } from "@/utils/leave";

import { danaPerson, frontDesk, harbor, harborPeople, jamiePerson, noraPerson } from "./customers";

vi.mock("@/utils/leave", () => ({ leaveFor: vi.fn() }));

// Sam gives a customer's people their sign-ins, as Admins and Billing do; pat, who is Staff, does not.
const biller: Staff = { ...sam, permissions: ["customers.read", "customers.edit", "customers.sign_ins"] };
const pat: Staff = { ...sam, role: "staff", permissions: ["customers.read", "customers.edit"] };

const fetchMock = vi.fn<typeof fetch>();
beforeEach(() => {
  vi.stubGlobal("fetch", fetchMock);
  vi.setSystemTime(new Date(2026, 11, 8, 12, 0));
  useAdminSessionStore().me = biller;
});
let wrapper: VueWrapper | null = null;
afterEach(() => {
  wrapper?.unmount();
  wrapper = null;
  fetchMock.mockReset();
  vi.unstubAllGlobals();
  vi.useRealTimers();
  vi.mocked(leaveFor).mockClear();
});

const HARBOR = "/admin/customers/harbor-pine-dental";
const toasts = () => useToastsStore().items.map((t) => [t.kind, t.message]);

interface Shown {
  customer?: Customer;
  people?: Person[];
  canEdit?: boolean;
  canViewAs?: boolean;
}
function show(o: Shown = {}, answers: Answers = {}): VueWrapper {
  answer(fetchMock, answers);
  wrapper = mount(CustomerPeople, {
    props: {
      customer: o.customer ?? harbor,
      people: o.people ?? harborPeople(),
      canEdit: o.canEdit ?? true,
      canViewAs: o.canViewAs ?? true,
    },
    global: { plugins: [onePage()] },
    attachTo: document.body,
  });
  return wrapper;
}

// rows are the table's people, each as its cells say them: the initials, the name, the line under it, what they can
// do, what they get by email, their last visit, and the row's button.
const rows = (w: VueWrapper) =>
  w.findAll("tbody tr").map((tr) => {
    const td = tr.findAll("td");
    const act = td[4]!.find("button");
    return [
      td[0]!.get(".bc-av").text(),
      td[0]!.get(".fw-semibold").text(),
      td[0]!.find(".bc-cell-sub").exists() ? td[0]!.get(".bc-cell-sub").text() : "",
      td[1]!.text(),
      td[2]!.text(),
      td[3]!.text(),
      act.exists() ? act.text() : "",
    ];
  });

describe("the People tab", () => {
  it("lists the customer's people as drawn, the contact first, with what each can do, gets and when they came", () => {
    const w = show();
    expect(w.get(".card-header h2").text()).toBe("People");
    expect(w.get(".card-header .bc-sub").text()).toBe(
      "Who signs in to the portal for Harbor & Pine Dental, and what each gets. The portal's People page keeps the same list.",
    );
    const add = w.get(".card-header .bc-acts button");
    expect(add.text()).toBe("Add a person");
    expect(add.find(".bi-person-plus").exists()).toBe(true);
    expect(w.findAll("thead th").map((th) => [th.text(), th.classes().join(" ")])).toEqual([
      ["Person", ""],
      ["Can", "d-none d-md-table-cell"],
      ["Gets by email", "d-none d-lg-table-cell"],
      ["Last visit", "d-none d-md-table-cell"],
      ["Edit", ""],
    ]);
    expect(rows(w)).toEqual([
      [
        "DW",
        "Dana Whitfield",
        "billing@harborpine.example · Office manager",
        "Account owner",
        "Invoices, receipts, quotes and reminders",
        "Dec 6",
        "Send a sign-in link",
      ],
      [
        "NF",
        "Dr. Nora Fields",
        "nora@harborpine.example · Practice owner",
        "Approves quotes",
        "Quotes",
        "Dec 1",
        "Edit Dr. Nora Fields",
      ],
      [
        "JC",
        "Jamie Cole",
        "jamie.cole@bookkeeping.example · Outside bookkeeper, Cole Bookkeeping",
        "Pays invoices",
        "Invoices, receipts and reminders",
        "Nov 2",
        "Edit Jamie Cole",
      ],
      [
        "FD",
        "Front desk",
        "frontdesk@harborpine.example",
        "Email only",
        "Invoices",
        "Can't sign in",
        "Edit Front desk",
      ],
    ]);
    // An account owner's role is in the accent colour, the rest are not; on a phone it is under the name.
    const chips = w.findAll("tbody td:nth-child(2) .badge");
    expect(chips.map((c) => c.classes().includes("bg-primary-subtle"))).toEqual([true, false, false, false]);
    expect(w.findAll("tbody td:first-child .d-md-none .badge").map((c) => c.text())).toEqual([
      "Account owner",
      "Approves quotes",
      "Pays invoices",
      "Email only",
    ]);
    // The contact's button is its icon alone on a phone.
    const phone = w.findAll("tbody tr")[0]!.get(".d-md-none button");
    expect([phone.text(), phone.attributes("aria-label"), phone.attributes("title")]).toEqual([
      "",
      "Send a sign-in link",
      "Send a sign-in link",
    ]);
    // Somebody who signs in for other customers with the same sign-in has them under the rest.
    expect(w.findAll('[data-test="also"]').map((a) => a.text())).toEqual([
      "Also pays for Bluebird Bakery and Ember & Oak Bistro, with the same sign-in · What Jamie sees",
    ]);
    expect(w.find('[data-test="also"] .bi-arrow-left-right').exists()).toBe(true);
  });

  it("names somebody known by their address alone by it, says Not yet of one who has not come, and Nothing", () => {
    const quiet: Person = {
      ...noraPerson,
      id: 9,
      name: "",
      email: "ap@harborpine.example",
      title: "",
      quotes: false,
      visited_at: null,
      also: [{ slug: "bluebird-bakery", name: "Bluebird Bakery", role: "quotes" }],
    };
    const w = show({ people: [danaPerson, quiet] });
    expect(rows(w)[1]).toEqual([
      "A",
      "ap@harborpine.example",
      "",
      "Approves quotes",
      "Nothing",
      "Not yet",
      "Edit ap@harborpine.example",
    ]);
    // Somebody who pays at none of the others signs in for them.
    expect(w.get('[data-test="also"]').text()).toBe(
      "Also signs in for Bluebird Bakery, with the same sign-in · What ap@harborpine.example sees",
    );
  });

  it("views the portal as somebody through What Jamie sees, for a role that may, while the customer's is open", async () => {
    const w = show({}, { [`POST ${HARBOR}/views`]: { ends_at: "2026-12-08T13:00:00Z" } });
    await w.get('[data-test="also"] button').trigger("click");
    await flushPromises();
    expect(sent(fetchMock, `POST ${HARBOR}/views`)).toEqual({ person: 3 });
    expect(leaveFor).toHaveBeenCalledWith("/");

    for (const o of [{ canViewAs: false }, { customer: { ...harbor, archived_at: "2026-12-01T10:00:00Z" } }]) {
      wrapper!.unmount();
      const other = show(o);
      expect(other.get('[data-test="also"]').text()).toBe(
        "Also pays for Bluebird Bakery and Ember & Oak Bistro, with the same sign-in",
      );
      expect(other.find('[data-test="also"] button').exists()).toBe(false);
    }
  });

  it("has the list alone for a role that may not change customers, or for an archived customer", () => {
    for (const o of [{ canEdit: false }, { customer: { ...harbor, archived_at: "2026-12-01T10:00:00Z" } }]) {
      wrapper?.unmount();
      const w = show(o);
      expect(w.find(".card-header .bc-acts").exists()).toBe(false);
      expect(w.findAll("tbody td:last-child button")).toHaveLength(0);
      expect(rows(w)).toHaveLength(4);
    }
  });

  it("sends the contact a sign-in link from their row, and says so, or why it could not", async () => {
    const LINK = `POST ${HARBOR}/people/1/sign-in-links`;
    const w = show({}, { [LINK]: () => new Response(null, { status: 204 }) });
    await w.findAll("tbody tr")[0]!.get(".d-none.d-md-inline button").trigger("click");
    await flushPromises();
    expect(asked(fetchMock)).toEqual([LINK]);
    expect(toasts()).toEqual([
      ["success", "A sign-in link is on its way to billing@harborpine.example. It works once, within 15 minutes."],
    ]);
    expect(w.emitted("changed")).toHaveLength(1);

    answer(fetchMock, {
      [LINK]: () => json({ error: "Harbor & Pine Dental is archived.", code: "conflict" }, 409),
    });
    await w.findAll("tbody tr")[0]!.get(".d-md-none button").trigger("click");
    await flushPromises();
    expect(toasts().at(-1)).toEqual(["danger", "Harbor & Pine Dental is archived."]);
    expect(w.emitted("changed")).toHaveLength(1);
  });

  it("opens Add a person from the head, and Edit from a row, and says what changed", async () => {
    const w = show(
      {},
      {
        [`PUT ${HARBOR}/people/2`]: { ...noraPerson, title: "Owner" },
      },
    );
    let shown = once(win().element, "shown.bs.modal");
    await w.get(".card-header .bc-acts button").trigger("click");
    await shown;
    expect(win().get(".modal-title").text()).toBe("Add a person");
    const hidden = once(win().element, "hidden.bs.modal");
    await button("Cancel").trigger("click");
    await hidden;

    shown = once(win().element, "shown.bs.modal");
    await w.findAll("tbody tr")[1]!.get("td:last-child button").trigger("click");
    await shown;
    expect(win().get(".modal-title").text()).toBe("Edit Dr. Nora Fields");
    await control("Title (optional)").setValue("Owner");
    await submit();
    expect(sent(fetchMock, `PUT ${HARBOR}/people/2`)).toMatchObject({ title: "Owner", role: "quotes" });
    expect(w.emitted("changed")).toHaveLength(1);
  });
});

// open shows the window for person, or to add one, over the page.
async function open(person: Person | null, answers: Answers = {}): Promise<VueWrapper> {
  answer(fetchMock, answers);
  wrapper = mount(PersonModal, {
    props: { open: false, slug: "harbor-pine-dental", customer: "Harbor & Pine Dental", person },
    attachTo: document.body,
  });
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
const field = (w: DOMWrapper<Element>) => w.text();
// greyed are the roles that cannot be chosen, by their names, and why is what is said of them under the roles, behind a
// lock: each greyed out names it for a screen reader.
const greyed = () =>
  win()
    .findAll<HTMLInputElement>("input[type=radio]")
    .map((r, i) => (r.element.disabled ? radios()[i]![0] : ""))
    .filter(Boolean);
const why = () => {
  const said = win().find("p.small:has(.bi-lock)");
  const names = win()
    .findAll("input[type=radio]:disabled")
    .map((r) => r.attributes("aria-describedby"));
  expect(names.every((id) => id === said.attributes("id"))).toBe(true);
  expect(win().findAll("input[type=radio]:enabled[aria-describedby]")).toHaveLength(0);
  return said.exists() ? said.text() : "";
};

describe("Add a person", () => {
  it("adds somebody who pays the invoices, inviting them, as drawn", async () => {
    const w = await open(null, { [`POST ${HARBOR}/people`]: () => json(jamiePerson, 201) });
    expect(win().get(".modal-title").text()).toBe("Add a person");
    expect(document.activeElement).toBe(control("Name").element);
    expect(control("Name").attributes("placeholder")).toBe("Full name");
    expect(control("Email").attributes("placeholder")).toBe("name@company.example");
    expect(control("Email").element.disabled).toBe(false);
    expect(win().findAll("legend").map(field)).toEqual(["What they can do", "What they get by email"]);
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
    // Quotes are off to start with, as drawn.
    expect(checks()).toEqual([
      ["Invoices", true],
      ["Receipts", true],
      ["Quotes", false],
      ["Reminders", true],
    ]);
    expect(win().get("p.small").text()).toBe(
      "They get an email to sign in, with no password to set up. If they already sign in for another customer, as a bookkeeper might, Harbor & Pine Dental is added to that sign-in.",
    );
    expect(footer()).toEqual(["Cancel", "Send invitation"]);

    await control("Name").setValue(" Jamie Cole ");
    await control("Email").setValue("jamie.cole@bookkeeping.example ");
    await control("Title (optional)").setValue("Outside bookkeeper");
    await control("Firm (optional)").setValue("Cole Bookkeeping");
    await submit();
    expect(sent(fetchMock, `POST ${HARBOR}/people`)).toEqual({
      name: "Jamie Cole",
      email: "jamie.cole@bookkeeping.example",
      title: "Outside bookkeeper",
      firm: "Cole Bookkeeping",
      role: "pays",
      invoices: true,
      receipts: true,
      quotes: false,
      reminders: true,
    });
    expect(toasts()).toEqual([
      ["success", "Added Jamie Cole. An invitation to sign in is on its way to jamie.cole@bookkeeping.example."],
    ]);
    expect(w.emitted("saved")).toEqual([[jamiePerson]]);
    expect(w.emitted("update:open")).toEqual([[false]]);
  });

  it("adds somebody who gets copies alone without an invitation, and opens afresh", async () => {
    const w = await open(null, { [`POST ${HARBOR}/people`]: () => json(frontDesk, 201) });
    await control("Name").setValue("Front desk");
    await control("Email").setValue("frontdesk@harborpine.example");
    await role("Email only").setValue(true);
    await control("Receipts").setValue(false);
    await control("Reminders").setValue(false);
    expect(win().find("p.small").exists()).toBe(false);
    expect(footer()).toEqual(["Cancel", "Add"]);
    await submit();
    expect(sent(fetchMock, `POST ${HARBOR}/people`)).toMatchObject({
      role: "email",
      invoices: true,
      receipts: false,
      reminders: false,
    });
    expect(toasts()).toEqual([["success", "Added Front desk."]]);

    await w.setProps({ open: false });
    const shown = once(win().element, "shown.bs.modal");
    await w.setProps({ open: true });
    await shown;
    expect((control("Name").element as HTMLInputElement).value).toBe("");
    expect(radios()[0]![2]).toBe(true);
  });

  it("adds only somebody who gets copies for a role that gives no sign-ins, saying whose it is to give one", async () => {
    useAdminSessionStore().me = pat;
    await open(null, { [`POST ${HARBOR}/people`]: () => json(frontDesk, 201) });
    expect(greyed()).toEqual(["Pays invoices", "Approves quotes", "Account owner"]);
    expect(radios().map((r) => r[2])).toEqual([false, false, false, true]);
    expect(why()).toBe("Only Admins and Billing can give somebody a sign-in to the portal.");
    expect(win().findAll("p.small")).toHaveLength(1);
    expect(footer()).toEqual(["Cancel", "Add"]);
    await control("Email").setValue("frontdesk@harborpine.example");
    await submit();
    expect(sent(fetchMock, `POST ${HARBOR}/people`)).toMatchObject({ role: "email", invoices: true });
    expect(toasts()).toEqual([["success", "Added Front desk."]]);
  });

  it("says nothing of whose it is to a role that gives them", async () => {
    await open(null);
    expect([greyed(), why()]).toEqual([[], ""]);
  });

  it("marks the field the server refuses, with why, and says anything else over the buttons", async () => {
    await open(null, {
      [`POST ${HARBOR}/people`]: () =>
        json(
          {
            error: "Jamie Cole is one of Harbor & Pine Dental's people already.",
            code: "invalid",
            details: { field: "email" },
          },
          422,
        ),
    });
    await control("Email").setValue("jamie.cole@bookkeeping.example");
    await submit(false);
    expect(control("Email").classes()).toContain("is-invalid");
    expect(win().get(".invalid-feedback").text()).toBe("Jamie Cole is one of Harbor & Pine Dental's people already.");
    expect(win().find(".alert").exists()).toBe(false);

    answer(fetchMock, {
      [`POST ${HARBOR}/people`]: () =>
        json({ error: "Harbor & Pine Dental is archived, so their people stay as they are.", code: "conflict" }, 409),
    });
    await submit(false);
    expect(control("Email").classes()).not.toContain("is-invalid");
    expect(win().get(".alert-danger").text()).toBe(
      "Harbor & Pine Dental is archived, so their people stay as they are.",
    );
    expect(toasts()).toEqual([]);
  });
});

describe("Edit", () => {
  it("changes somebody, their address as it was added, and sends them a sign-in link, the window staying open", async () => {
    const LINK = `POST ${HARBOR}/people/3/sign-in-links`;
    const w = await open(jamiePerson, {
      [LINK]: () => new Response(null, { status: 204 }),
      [`PUT ${HARBOR}/people/3`]: { ...jamiePerson, role: "quotes" },
    });
    expect(win().get(".modal-title").text()).toBe("Edit Jamie Cole");
    expect((control("Name").element as HTMLInputElement).value).toBe("Jamie Cole");
    const email = control("Email");
    expect([(email.element as HTMLInputElement).value, (email.element as HTMLInputElement).disabled]).toEqual([
      "jamie.cole@bookkeeping.example",
      true,
    ]);
    expect(
      win()
        .get(`#${CSS.escape(email.attributes("aria-describedby")!)}`)
        .text(),
    ).toBe("An address stays as it was added. Add another person for a new one.");
    expect((control("Title (optional)").element as HTMLInputElement).value).toBe("Outside bookkeeper");
    expect((control("Firm (optional)").element as HTMLInputElement).value).toBe("Cole Bookkeeping");
    expect(radios().map((r) => r[2])).toEqual([true, false, false, false]);
    expect(checks().map((c) => c[1])).toEqual([true, true, false, true]);
    expect(win().find("p.small").exists()).toBe(false);
    expect(footer()).toEqual(["Remove", "Send a sign-in link", "Cancel", "Save"]);

    await button("Send a sign-in link").trigger("click");
    await flushPromises();
    expect(asked(fetchMock)).toEqual([LINK]);
    expect(toasts()).toEqual([
      ["success", "A sign-in link is on its way to jamie.cole@bookkeeping.example. It works once, within 15 minutes."],
    ]);
    expect(w.emitted("update:open")).toBeUndefined();
    expect(win().classes()).toContain("show");

    await role("Approves quotes").setValue(true);
    await submit();
    expect(sent(fetchMock, `PUT ${HARBOR}/people/3`)).toEqual({
      name: "Jamie Cole",
      email: "jamie.cole@bookkeeping.example",
      title: "Outside bookkeeper",
      firm: "Cole Bookkeeping",
      role: "quotes",
      invoices: true,
      receipts: true,
      quotes: false,
      reminders: true,
    });
    expect(toasts().at(-1)).toEqual(["success", "Saved Jamie Cole."]);
    expect(w.emitted("saved")).toEqual([[{ ...jamiePerson, role: "quotes" }]]);
  });

  it.each<[MemberRole, string[]]>([
    ["owner", []],
    ["pays", ["Approves quotes", "Account owner"]],
    ["quotes", ["Pays invoices", "Account owner"]],
    ["email", ["Pays invoices", "Approves quotes", "Account owner"]],
  ])("greys out what would let somebody who is %s do more, for a role that gives no sign-ins", async (now, more) => {
    useAdminSessionStore().me = pat;
    const jamie: Person = { ...jamiePerson, role: now };
    await open(jamie, { [`PUT ${HARBOR}/people/3`]: { ...jamie, title: "Bookkeeper" } });
    expect(greyed()).toEqual(more);
    expect(why()).toBe(
      more.length > 0 ? "Only Admins and Billing can let Jamie Cole do more in the portal than now." : "",
    );
    // The rest of what is there about them is theirs to change, the role they have kept.
    await control("Title (optional)").setValue("Bookkeeper");
    await submit();
    expect(sent(fetchMock, `PUT ${HARBOR}/people/3`)).toMatchObject({ role: now, title: "Bookkeeper" });
  });

  it("removes somebody, which closes the window, and offers no sign-in link to one who cannot sign in", async () => {
    const w = await open(frontDesk, { [`DELETE ${HARBOR}/people/4`]: () => new Response(null, { status: 204 }) });
    expect(footer()).toEqual(["Remove", "Cancel", "Save"]);
    const hidden = once(win().element, "hidden.bs.modal");
    await button("Remove").trigger("click");
    await flushPromises();
    await hidden;
    expect(asked(fetchMock)).toEqual([`DELETE ${HARBOR}/people/4`]);
    expect(toasts()).toEqual([["success", "Took Front desk off Harbor & Pine Dental’s people."]]);
    expect(w.emitted("removed")).toHaveLength(1);
  });
});
