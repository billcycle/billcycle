// SPDX-License-Identifier: Apache-2.0
import { flushPromises, mount, type VueWrapper } from "@vue/test-utils";
import { afterEach, beforeEach, describe, expect, it, vi } from "vitest";
import { createMemoryHistory, createRouter } from "vue-router";

import { answer, asked, type Answers } from "@/__tests__/answer";
import { settingsRoutes } from "@/__tests__/settings";
import { spoken } from "@/__tests__/spoken";
import { json, sam } from "@/__tests__/staff";
import RolesView from "@/features/team/RolesView.vue";
import { useAdminSessionStore } from "@/stores/adminSession";

import { accounting, admin, granted, jordan, member } from "./team";

const fetchMock = vi.fn<typeof fetch>();
let wrapper: VueWrapper | null = null;
beforeEach(() => vi.stubGlobal("fetch", fetchMock));
afterEach(() => {
  wrapper?.unmount();
  wrapper = null;
  fetchMock.mockReset();
  vi.unstubAllGlobals();
});

async function open(answers: Answers = {}): Promise<VueWrapper> {
  useAdminSessionStore().me = sam;
  answer(fetchMock, {
    "GET /admin/settings": { health: {} },
    "GET /admin/roles": granted(),
    "GET /admin/team": { items: [admin, jordan, member()] },
    ...answers,
  });
  const router = createRouter({ history: createMemoryHistory(), routes: settingsRoutes() });
  await router.push("/settings/roles");
  wrapper = mount(RolesView, { global: { plugins: [router] } });
  await flushPromises();
  return wrapper;
}

// roles are the four roles as they are listed: what each is called, and who and which groups are said to have it.
const roles = (w: VueWrapper): string[][] =>
  w
    .findAll(".list-group-item")
    .map((li) => [li.get(".fw-semibold").text(), ...li.findAll(".mt-2 > span").map((s) => spoken(s.element))]);

// table is what each may do, as it is read out: an area's name on a row of its own, then a line for each thing with
// what it is for each role.
const table = (w: VueWrapper): string[][] =>
  w.findAll("tbody tr").map((tr) => tr.findAll("th, td").map((c) => spoken(c.element)));

describe("Settings › Roles", () => {
  it("lists the four roles, and who holds each", async () => {
    const w = await open();
    expect(asked(fetchMock).sort()).toEqual(["GET /admin/roles", "GET /admin/settings", "GET /admin/team"]);
    expect(roles(w)).toEqual([
      ["Admin", "Sam Ortiz"],
      ["Billing", "Jordan Okafor"],
      ["Staff", "Lee Chen"],
      ["Viewer", "No one"],
    ]);
    expect(w.get(".list-group-item .small").text()).toBe("Everything, the team and every setting included.");
    expect(w.get(".bc-head a.btn").attributes("href")).toBe("/settings/team");
  });

  it("says what each may do, by area, and settings read-only for a role that changes none of them", async () => {
    const w = await open();
    expect(w.findAll("thead th").map((th) => th.text())).toEqual(["What", "Admin", "Billing", "Staff", "Viewer"]);
    expect(table(w)).toEqual([
      ["Customers"],
      ["See customers, quotes, invoices and payments", "Yes", "Yes", "Yes", "Yes"],
      ["Add and change customers", "Yes", "Yes", "Yes", "No"],
      ["Money"],
      ["Record payments", "Yes", "Yes", "No", "No"],
      ["Settings"],
      ["See settings", "Yes", "Read only", "No", "Read only"],
      ["Team, roles, staff sign-in and two-step", "Yes", "No", "No", "No"],
    ]);
  });

  it("shows each directory group beside the role it gives, while the directory is on", async () => {
    const groups = [
      { dn: accounting, role: "billing" as const },
      { dn: "CN=Bookkeepers,OU=Groups,DC=example,DC=com", role: "billing" as const },
      { dn: "CN=Everyone,OU=Groups,DC=example,DC=com", role: "viewer" as const },
    ];
    let w = await open({ "GET /admin/roles": granted({ on: true, groups }) });
    expect(roles(w)).toEqual([
      ["Admin", "Sam Ortiz"],
      ["Billing", "Jordan Okafor", "Group: Accounting", "Group: Bookkeepers"],
      ["Staff", "Lee Chen"],
      ["Viewer", "No one", "Group: Everyone"],
    ]);
    w.unmount();

    // The groups stay mapped while the directory is off, and give nobody a role.
    w = await open({ "GET /admin/roles": granted({ on: false, groups }) });
    expect(roles(w)[1]).toEqual(["Billing", "Jordan Okafor"]);
  });

  it("says which of the two could not be read, and shows the other", async () => {
    let w = await open({
      "GET /admin/roles": () => json({ error: "The roles are not answering.", code: "unavailable" }, 503),
    });
    expect(w.get('[role="alert"]').text()).toBe("The roles are not answering.");
    expect(w.find("table").exists()).toBe(false);
    expect(roles(w)[0]).toEqual(["Admin", "Sam Ortiz"]);
    w.unmount();

    w = await open({
      "GET /admin/team": () => json({ error: "The team is not answering.", code: "unavailable" }, 503),
    });
    expect(w.get('[role="alert"]').text()).toBe("The team is not answering.");
    // Nobody is said to hold a role, or to hold none, while who does is not known.
    expect(roles(w)).toEqual([["Admin"], ["Billing"], ["Staff"], ["Viewer"]]);
    expect(table(w)).toHaveLength(8);
  });
});
