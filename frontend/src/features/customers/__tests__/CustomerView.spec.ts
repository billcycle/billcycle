// SPDX-License-Identifier: Apache-2.0
import { flushPromises, mount, type VueWrapper } from "@vue/test-utils";
import { afterEach, beforeEach, describe, expect, it, vi } from "vitest";
import { createMemoryHistory, createRouter, type Router } from "vue-router";

import { answer, asked, type Answers } from "@/__tests__/answer";
import { json, sam } from "@/__tests__/staff";
import CustomerView from "@/features/customers/CustomerView.vue";
import { useAdminSessionStore, type Staff } from "@/stores/adminSession";
import { useTitleStore } from "@/stores/title";
import { useToastsStore } from "@/stores/toasts";

import { entry, harbor, notes } from "./customers";

const fetchMock = vi.fn<typeof fetch>();
beforeEach(() => vi.stubGlobal("fetch", fetchMock));
let wrapper: VueWrapper | null = null;
afterEach(() => {
  wrapper?.unmount();
  wrapper = null;
  fetchMock.mockReset();
  vi.unstubAllGlobals();
});

// The roles, by what they may do with customers.
const admin: Staff = { ...sam, permissions: ["customers.read", "customers.edit", "records.read"] };
const staff: Staff = { ...sam, role: "staff", permissions: ["customers.read", "customers.edit"] };
const viewer: Staff = { ...sam, role: "viewer", permissions: ["customers.read", "records.read"] };

const HARBOR = "/admin/customers/harbor-pine-dental";
const six = [6, 5, 4, 3, 2, 1].map((id) =>
  entry(id, id === 1 ? "customers.added" : "customers.note_added", { details: { note: `Note ${id}` } }),
);
const answers = (more: Answers = {}): Answers => ({
  [`GET ${HARBOR}`]: harbor,
  [`GET ${HARBOR}/activity?limit=20`]: { items: six },
  [`GET ${HARBOR}/notes`]: { items: notes },
  ...more,
});

const Blank = { template: "<p>page</p>" };
async function open(at: string, me: Staff = admin, more: Answers = {}): Promise<Router> {
  useAdminSessionStore().me = me;
  answer(fetchMock, answers(more));
  const router = createRouter({
    history: createMemoryHistory(),
    routes: [
      { path: "/customers", name: "admin-customers", component: Blank },
      { path: "/customers/:slug", name: "admin-customer", component: CustomerView },
      { path: "/customers/:slug/notes", name: "admin-customer-notes", component: CustomerView },
      { path: "/customers/:slug/edit", name: "admin-customer-edit", component: Blank },
      { path: "/activity", name: "admin-activity", component: Blank },
      { path: "/:pathMatch(.*)*", name: "admin-not-found", component: { template: "<p>Page not found</p>" } },
    ],
  });
  await router.push(at);
  wrapper = mount({ template: "<RouterView />" }, { global: { plugins: [router] } });
  await flushPromises();
  return router;
}

describe("a customer's page", () => {
  it("says who they are, with the latest of what happened beside their details", async () => {
    await open("/customers/harbor-pine-dental");
    expect(wrapper!.find("h1").text()).toBe("HPHarbor & Pine Dental");
    expect(wrapper!.find("h1 .bc-org").exists()).toBe(true);
    expect(wrapper!.find(".bc-sub").text()).toBe(
      "Dana Whitfield · billing@harborpine.example · Portland, ME · customer since Dec 2026",
    );
    expect(useTitleStore().own).toBe("Harbor & Pine Dental");
    expect(wrapper!.find(".bc-head .bc-acts a").attributes("href")).toBe("/customers/harbor-pine-dental/edit");
    const tabs = wrapper!.findAll(".bc-tabs a");
    expect(tabs.map((a) => a.text())).toEqual(["Overview", "Notes"]);
    expect(tabs[0]!.attributes("aria-current")).toBe("page");
    expect(tabs[1]!.attributes("href")).toBe("/customers/harbor-pine-dental/notes");
    expect(wrapper!.findAll(".bc-tl li")).toHaveLength(4);
    expect(wrapper!.find(".col-xl-8 .bc-acts a").attributes("href")).toBe("/customers/harbor-pine-dental/notes");
    expect(wrapper!.find(".col-xl-4 h2").text()).toBe("Details");
    expect(wrapper!.find(".alert").exists()).toBe(false);
  });

  it("shows Staff the details alone, wide, without asking what happened", async () => {
    await open("/customers/harbor-pine-dental", staff);
    expect(asked(fetchMock)).toEqual([`GET ${HARBOR}`]);
    expect(wrapper!.find(".bc-tl").exists()).toBe(false);
    expect(wrapper!.find(".col-xl-8 h2").text()).toBe("Details");
  });

  it("has the notes beside everything that happened on its Notes tab, and says a new note there", async () => {
    await open("/customers/harbor-pine-dental/notes");
    expect(wrapper!.findAll(".bc-tabs a")[1]!.attributes("aria-current")).toBe("page");
    expect(wrapper!.find(".col-xl-6 h2").text()).toBe("Notes");
    expect(wrapper!.findAll(".bc-tl li")).toHaveLength(6);
    // The whole trail about them is on the Activity page, from the first entry.
    const all = wrapper!.findAll(".col-xl-6")[1]!.get(".bc-acts a");
    expect(all.text()).toBe("All activity");
    expect(all.attributes("href")).toBe("/activity?customer=harbor-pine-dental&when=any");
    answer(
      fetchMock,
      answers({
        [`POST ${HARBOR}/notes`]: () => json(notes[0], 201),
        [`GET ${HARBOR}/activity?limit=20`]: {
          items: [entry(7, "customers.note_added", { details: { note: "Pays by check." } }), ...six],
        },
      }),
    );
    await wrapper!.find("textarea").setValue("Pays by check.");
    await wrapper!.find("form").trigger("submit");
    await flushPromises();
    expect(wrapper!.findAll(".bc-tl li")).toHaveLength(7);
  });

  it("has a Notes tab without the activity for Staff, wider, and asks nothing more when a note is written", async () => {
    await open("/customers/harbor-pine-dental/notes", staff, { [`POST ${HARBOR}/notes`]: () => json(notes[0], 201) });
    expect(wrapper!.find(".col-xl-8 h2").text()).toBe("Notes");
    await wrapper!.find("textarea").setValue("Pays by check.");
    await wrapper!.find("form").trigger("submit");
    await flushPromises();
    expect(asked(fetchMock).filter((a) => a.includes("activity"))).toEqual([]);
  });

  it("says a customer is archived, and brings them back", async () => {
    const archived = { ...harbor, archived_at: "2026-12-07T16:00:00Z" };
    await open("/customers/harbor-pine-dental", admin, {
      [`GET ${HARBOR}`]: archived,
      [`DELETE ${HARBOR}/archive`]: harbor,
    });
    const alert = wrapper!.find(".alert-warning");
    expect(alert.text()).toContain("Archived on Dec 7.");
    expect(alert.text()).toContain("Harbor & Pine Dental is off the lists, with everything kept.");
    expect(alert.classes()).toContain("bc-alert-acts");
    await alert.find("button").trigger("click");
    await flushPromises();
    expect(asked(fetchMock)).toContain(`DELETE ${HARBOR}/archive`);
    expect(wrapper!.find(".alert-warning").exists()).toBe(false);
    expect(useToastsStore().items.map((t) => t.message)).toEqual(["Harbor & Pine Dental is back on the lists."]);
    expect(asked(fetchMock).filter((a) => a.includes("activity"))).toHaveLength(2);
  });

  it("says when bringing them back failed, and brings Staff's back without asking what happened", async () => {
    const archived = { ...harbor, archived_at: "2026-12-07T16:00:00Z" };
    await open("/customers/harbor-pine-dental", staff, {
      [`GET ${HARBOR}`]: archived,
      [`DELETE ${HARBOR}/archive`]: () => json({ error: "You may not do that.", code: "forbidden" }, 403),
    });
    await wrapper!.find(".alert-warning button").trigger("click");
    await flushPromises();
    expect(wrapper!.find(".alert-warning .text-danger").text()).toBe("You may not do that.");
    answer(fetchMock, answers({ [`GET ${HARBOR}`]: archived, [`DELETE ${HARBOR}/archive`]: harbor }));
    await wrapper!.find(".alert-warning button").trigger("click");
    await flushPromises();
    expect(asked(fetchMock).filter((a) => a.includes("activity"))).toEqual([]);
  });

  it("shows a viewer the customer without Edit or Bring back", async () => {
    await open("/customers/harbor-pine-dental", viewer, {
      [`GET ${HARBOR}`]: { ...harbor, archived_at: "2026-12-07T16:00:00Z" },
    });
    expect(wrapper!.find(".bc-head .bc-acts").exists()).toBe(false);
    expect(wrapper!.find(".alert-warning button").exists()).toBe(false);
    expect(wrapper!.find(".alert-warning").classes()).not.toContain("bc-alert-acts");
  });

  it("is the not-found page, at the address asked for, for a customer nobody has", async () => {
    const router = await open("/customers/nobody?from=search#notes", admin, {
      "GET /admin/customers/nobody": () => json({ error: "There is no customer nobody.", code: "not_found" }, 404),
      "GET /admin/customers/nobody/activity?limit=20": () =>
        json({ error: "There is no customer nobody.", code: "not_found" }, 404),
    });
    expect(router.currentRoute.value.name).toBe("admin-not-found");
    expect(router.currentRoute.value.fullPath).toBe("/customers/nobody?from=search#notes");
    expect(wrapper!.text()).toBe("Page not found");
  });

  it("says when the customer could not be read, and when what happened could not", async () => {
    await open("/customers/harbor-pine-dental", admin, {
      [`GET ${HARBOR}/activity?limit=20`]: () =>
        json({ error: "The database is not answering.", code: "internal_error" }, 500),
    });
    expect(wrapper!.find(".col-xl-8 .alert-danger").text()).toBe("The database is not answering.");
    wrapper!.unmount();
    await open("/customers/harbor-pine-dental", admin, {
      [`GET ${HARBOR}`]: () => json({ error: "The database is not answering.", code: "internal_error" }, 500),
    });
    expect(wrapper!.find(".alert-danger").text()).toBe("The database is not answering.");
    expect(wrapper!.find("h1").exists()).toBe(false);
  });

  it("says when nothing has happened yet, on either tab", async () => {
    const router = await open("/customers/harbor-pine-dental", admin, {
      [`GET ${HARBOR}/activity?limit=20`]: { items: [] },
    });
    expect(wrapper!.find(".col-xl-8").text()).toContain("Nothing has happened yet.");
    await router.push("/customers/harbor-pine-dental/notes");
    await flushPromises();
    expect(wrapper!.find(".col-xl-6 + .col-xl-6").text()).toContain("Nothing has happened yet.");
  });

  it("says when what happened could not be read on the Notes tab", async () => {
    await open("/customers/harbor-pine-dental/notes", admin, {
      [`GET ${HARBOR}/activity?limit=20`]: () =>
        json({ error: "The database is not answering.", code: "internal_error" }, 500),
    });
    expect(wrapper!.find(".col-xl-6 + .col-xl-6 .alert-danger").text()).toBe("The database is not answering.");
  });

  it("reads another customer when the address names them, without reading again for a tab", async () => {
    const router = await open("/customers/harbor-pine-dental", admin, {
      "GET /admin/customers/juniper-ridge-veterinary": {
        ...harbor,
        slug: "juniper-ridge-veterinary",
        name: "Juniper Ridge Veterinary",
      },
      "GET /admin/customers/juniper-ridge-veterinary/activity?limit=20": { items: [] },
    });
    await router.push("/customers/harbor-pine-dental/notes");
    await flushPromises();
    expect(asked(fetchMock).filter((a) => a === `GET ${HARBOR}`)).toHaveLength(1);
    await router.push("/customers/juniper-ridge-veterinary");
    await flushPromises();
    expect(wrapper!.find("h1").text()).toBe("JRJuniper Ridge Veterinary");
  });
});
