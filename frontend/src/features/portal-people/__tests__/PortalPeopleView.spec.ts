// SPDX-License-Identifier: Apache-2.0
import { flushPromises, mount, type VueWrapper } from "@vue/test-utils";
import { afterEach, beforeEach, describe, expect, it, vi } from "vitest";
import { createMemoryHistory, createRouter } from "vue-router";

import { answer, asked, sent, type Answers } from "@/__tests__/answer";
import { dana as danaSignedIn, viewed } from "@/__tests__/portal";
import { json } from "@/__tests__/staff";
import { button, control, once, submit, win } from "@/features/custom-fields/__tests__/fields";
import type { PortalPerson } from "@/features/portal-people/api";
import PortalPeopleView from "@/features/portal-people/PortalPeopleView.vue";
import { firstStart, useBusinessStore } from "@/stores/business";
import { usePortalSessionStore } from "@/stores/portalSession";
import { useToastsStore } from "@/stores/toasts";

import { harborPeople, jamie, nora } from "./people";

// The page says when each person last signed in as a person does, on a clock the tests keep: today is the drawing's,
// December 6, 2026, at 10:20 AM.
const fetchMock = vi.fn<typeof fetch>();
beforeEach(() => {
  vi.stubGlobal("fetch", fetchMock);
  vi.useFakeTimers({ toFake: ["Date"] });
  vi.setSystemTime(new Date(2026, 11, 6, 10, 20));
});
let wrapper: VueWrapper | null = null;
afterEach(() => {
  wrapper?.unmount();
  wrapper = null;
  vi.useRealTimers();
  fetchMock.mockReset();
  vi.unstubAllGlobals();
});

const toasts = () => useToastsStore().items.map((t) => [t.kind, t.message]);

// open shows People to Dana, the server answering as answers say and the people read as people are.
async function open(people: PortalPerson[] = harborPeople(), answers: Answers = {}, name = "Fjord Works") {
  usePortalSessionStore().me = structuredClone(danaSignedIn);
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
  answer(fetchMock, { "GET /portal/people": { items: people }, ...answers });
  const router = createRouter({
    history: createMemoryHistory(),
    routes: [{ path: "/people", name: "portal-people", component: PortalPeopleView }],
  });
  await router.push("/people");
  wrapper = mount(PortalPeopleView, { global: { plugins: [router] }, attachTo: document.body });
  await flushPromises();
  return wrapper;
}

// rows are the list's people, each as its cells say them: the initials, the name and what follows it, the lines under
// it, what they can do, what they get by email, when they last signed in, and the row's button as it shows.
const rows = (w: VueWrapper) =>
  w.findAll("tbody tr").map((tr) => {
    const td = tr.findAll("td");
    const act = td[4]!.find("button");
    return [
      td[0]!.get(".bc-av").text(),
      td[0]!.get(".fw-semibold").text(),
      td[0]!
        .findAll(".bc-cell-sub")
        .map((s) => s.text())
        .join(" / "),
      td[1]!.text(),
      td[2]!.text(),
      td[3]!.text(),
      act.exists() ? act.element.firstChild!.textContent!.trim() : "",
    ];
  });

describe("People", () => {
  it("lists who signs in for the company as drawn, with what each can do, gets and when they last signed in", async () => {
    const w = await open();
    expect(asked(fetchMock)).toEqual(["GET /portal/people"]);
    expect(w.get("h1").text()).toBe("People");
    expect(w.get(".bc-head .bc-sub").text()).toBe("Who can sign in for your company, and what each gets by email.");
    expect(w.findAll(".card-header h2").map((h) => h.text())).toEqual([
      "4 people at Harbor & Pine Dental",
      "What each can do",
    ]);
    const add = w.get(".card-header .bc-acts button");
    expect(add.text()).toBe("Add someone");
    expect(add.classes()).toEqual(expect.arrayContaining(["btn", "btn-primary", "btn-sm"]));
    expect(add.find(".bi-person-plus").exists()).toBe(true);
    expect(w.findAll("thead th").map((th) => [th.text(), th.classes().join(" ")])).toEqual([
      ["Person", ""],
      ["Can", "d-none d-md-table-cell"],
      ["Gets by email", "d-none d-lg-table-cell"],
      ["Last signed in", "d-none d-md-table-cell"],
      ["Edit", ""],
    ]);
    expect(w.get("table").classes()).toEqual(["table", "table-hover", "align-middle", "mb-0"]);
    expect(rows(w)).toEqual([
      [
        "DW",
        "Dana Whitlock",
        "office@harborpine.example",
        "Account owner",
        "Invoices, receipts, quotes and reminders",
        "Today, 9:02 AM",
        "",
      ],
      ["NF", "Dr. Nora Fields", "nora@harborpine.example", "Approves quotes", "Quotes", "Dec 1, 7:40 PM", "Edit"],
      [
        "JC",
        "Jamie Cole",
        "jamie.cole@bookkeeping.example / Cole Bookkeeping · one sign-in for every customer that adds them",
        "Pays invoices",
        "Invoices, receipts and reminders",
        "Nov 2, 2:15 PM",
        "Edit",
      ],
      ["FD", "Front desk", "frontdesk@harborpine.example", "Email only", "Invoices", "Can't sign in", "Edit"],
    ]);
    // The person signed in is said to be, and has no Edit, as drawn.
    const you = w.findAll("tbody tr")[0]!;
    expect(you.get("td .min-w-0").text()).toContain("Dana Whitlock (you)");
    expect(you.get(".text-body-secondary").text()).toBe("(you)");
    // What each can do is under the name on a phone, in the accent colour for an account owner.
    expect(you.get(".d-md-none .badge").classes()).toContain("bg-primary-subtle");
    expect(w.findAll("tbody tr")[1]!.get(".d-md-none .badge").classes()).toContain("bg-secondary-subtle");
    expect(w.findAll("tbody tr")[1]!.get("td:nth-child(2) .badge").text()).toBe("Approves quotes");
    // The Edit of each, as a screen reader hears it.
    expect(w.findAll("tbody tr")[2]!.get("button").text()).toBe("Edit Jamie Cole");
  });

  it("is there to read, with no Add someone and no Edit, while people are turned off, and says whom to write to", async () => {
    const w = await open();
    useBusinessStore().facts = { ...useBusinessStore().facts!, portal: { ...firstStart, people: false } };
    await flushPromises();
    expect(w.findAll("tbody tr").length).toBeGreaterThan(1);
    expect(w.findAll("button")).toHaveLength(0);
    expect(w.get('[data-test="turned-off"]').text()).toBe(
      "To add or remove someone, or change what they get, write to billing@fjord.example: Fjord Works does it for you.",
    );
  });

  it("says of somebody who signs in for other customers too what the customer sees, and what they see here", async () => {
    const w = await open();
    const foot = w.get(".card-footer");
    expect(foot.findAll("p")).toHaveLength(1);
    expect(foot.get("p i").classes()).toEqual(["bi", "bi-people", "flex-none", "mt-1"]);
    expect(foot.text()).toBe(
      "Jamie Cole pays for other customers of Fjord Works too, and switches between them with the same sign-in. " +
        "Harbor & Pine Dental sees only its own account, and Jamie sees here only what Pays invoices allows.",
    );
  });

  it("says of one who does anything else at another customer that they sign in for it, and of each such person", async () => {
    const people = [
      ...harborPeople().slice(0, 2),
      { ...nora, id: 5, name: "Dr. Ana Ruiz", email: "ana@harborpine.example", elsewhere: "signs_in" as const },
      { ...jamie, firm: "" },
    ];
    const w = await open(people, {}, "");
    expect(w.findAll(".card-footer p").map((p) => p.text())).toEqual([
      "Dr. Ana Ruiz signs in for other customers too, and switches between them with the same sign-in. " +
        "Harbor & Pine Dental sees only its own account, and Ana sees here only what Approves quotes allows.",
      "Jamie Cole pays for other customers too, and switches between them with the same sign-in. " +
        "Harbor & Pine Dental sees only its own account, and Jamie sees here only what Pays invoices allows.",
    ]);
    expect(rows(w)[2]![2]).toBe("ana@harborpine.example / One sign-in for every customer that adds them");
  });

  it("names no business in the foot while the server has not said which this is", async () => {
    const w = await open();
    useBusinessStore().facts = null;
    await flushPromises();
    expect(w.get(".card-footer").text()).toContain("Jamie Cole pays for other customers too, and switches");
  });

  it("leaves the foot out when nobody but the person signed in signs in for other customers", async () => {
    const people = harborPeople().map((p) => ({ ...p, elsewhere: p.you ? ("pays" as const) : ("" as const) }));
    const w = await open(people);
    expect(w.find(".card-footer").exists()).toBe(false);
    expect(rows(w)[0]![2]).toBe("office@harborpine.example / One sign-in for every customer that adds them");
  });

  it("names somebody known only by their address by it, says Not yet of one who has not come, and Nothing", async () => {
    const w = await open([
      harborPeople()[0]!,
      { ...nora, name: "", email: "ap@harborpine.example", visited_at: null, quotes: false },
    ]);
    expect(w.get(".card-header h2").text()).toBe("2 people at Harbor & Pine Dental");
    expect(rows(w)[1]).toEqual(["A", "ap@harborpine.example", "", "Approves quotes", "Nothing", "Not yet", "Edit"]);
  });

  it("counts one person in the singular", async () => {
    const w = await open([harborPeople()[0]!]);
    expect(w.get(".card-header h2").text()).toBe("1 person at Harbor & Pine Dental");
  });

  it("gives the contact no Edit, as the business's form for the customer names them", async () => {
    const people = harborPeople();
    people[0]!.contact = false;
    people[1]!.contact = true;
    const w = await open(people);
    expect(rows(w).map((r) => r[6])).toEqual(["", "", "Edit", "Edit"]);
  });

  it("says what each role can do", async () => {
    const w = await open();
    const card = w.findAll(".card")[1]!;
    expect(card.findAll("dt").map((d) => d.text())).toEqual([
      "Account owner",
      "Pays invoices",
      "Approves quotes",
      "Email only",
    ]);
    expect(card.findAll("dd").map((d) => d.text())).toEqual([
      "Everything: pays, approves quotes, and manages payment methods, autopay, details and people.",
      "Sees and pays invoices, and sees payments and receipts.",
      "Sees invoices and quotes, and approves or declines quotes.",
      "Gets copies by email, and cannot sign in.",
    ]);
    expect(card.get("dl").classes()).toEqual(["bc-dl"]);
  });

  it("adds somebody through Add someone, and lists the people again", async () => {
    const added = { ...jamie, id: 7, name: "Sam Patel", email: "sam@harborpine.example", elsewhere: "" as const };
    const w = await open(harborPeople(), { "POST /portal/people": () => json(added, 201) });
    const shown = once(win().element, "shown.bs.modal");
    await w.get(".card-header .bc-acts button").trigger("click");
    await shown;
    expect(win().get(".modal-title").text()).toBe("Add someone");
    answer(fetchMock, {
      "GET /portal/people": { items: [...harborPeople(), added] },
      "POST /portal/people": () => json(added, 201),
    });
    await control("Name").setValue("Sam Patel");
    await control("Email").setValue("sam@harborpine.example");
    await submit();
    await flushPromises();
    expect(sent(fetchMock, "POST /portal/people")).toEqual({
      name: "Sam Patel",
      email: "sam@harborpine.example",
      role: "pays",
      invoices: true,
      receipts: true,
      quotes: false,
      reminders: true,
    });
    expect(asked(fetchMock).filter((a) => a === "GET /portal/people")).toHaveLength(2);
    expect(w.get(".card-header h2").text()).toBe("5 people at Harbor & Pine Dental");
    expect(toasts()).toEqual([
      ["success", "Added Sam Patel. An invitation to sign in is on its way to sam@harborpine.example."],
    ]);
  });

  it("opens Edit from a row, and removes the person, listing the people again", async () => {
    const w = await open(harborPeople(), { "DELETE /portal/people/4": () => new Response(null, { status: 204 }) });
    const shown = once(win().element, "shown.bs.modal");
    await w.findAll("tbody tr")[3]!.get("td:last-child button").trigger("click");
    await shown;
    expect(win().get(".modal-title").text()).toBe("Edit Front desk");
    answer(fetchMock, {
      "GET /portal/people": { items: harborPeople().slice(0, 3) },
      "DELETE /portal/people/4": () => new Response(null, { status: 204 }),
    });
    const hidden = once(win().element, "hidden.bs.modal");
    await button("Remove").trigger("click");
    await hidden;
    await flushPromises();
    expect(asked(fetchMock)).toContain("DELETE /portal/people/4");
    expect(rows(w).map((r) => r[1])).toEqual(["Dana Whitlock", "Dr. Nora Fields", "Jamie Cole"]);
    expect(toasts()).toEqual([["success", "Front desk is no longer one of your people."]]);
  });

  it("says when the people cannot be read, and reads them again on asking", async () => {
    const w = await open(harborPeople(), {
      "GET /portal/people": () => json({ error: "internal error", code: "internal_error" }, 500),
    });
    expect(w.get(".alert-danger").text()).toContain("Something went wrong on the server. Try again in a moment.");
    expect(w.find(".card").exists()).toBe(false);
    answer(fetchMock, { "GET /portal/people": { items: harborPeople() } });
    await w.get(".alert-danger button").trigger("click");
    await flushPromises();
    expect(w.find(".alert-danger").exists()).toBe(false);
    expect(rows(w)).toHaveLength(4);
  });

  it("keeps Add someone and Edit off for staff viewing the portal as the owner sees it", async () => {
    const w = await open();
    expect(w.get(".card-header .bc-acts button").attributes("disabled")).toBeUndefined();
    usePortalSessionStore().me = viewed;
    await flushPromises();
    expect(w.get(".card-header .bc-acts button").attributes("disabled")).toBeDefined();
    expect(w.findAll("tbody button").every((b) => b.attributes("disabled") !== undefined)).toBe(true);
  });
});
