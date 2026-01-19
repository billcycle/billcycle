// SPDX-License-Identifier: Apache-2.0
import { flushPromises, mount, type VueWrapper } from "@vue/test-utils";
import { afterEach, beforeEach, describe, expect, it, vi } from "vitest";
import { createMemoryHistory, createRouter, type Router } from "vue-router";

import { sam } from "@/__tests__/staff";
import { useAdminSessionStore, type Role, type Staff } from "@/stores/adminSession";
import NoAccessView from "@/views/NoAccessView.vue";

const fetchMock = vi.fn<typeof fetch>();
let wrapper: VueWrapper | null = null;
beforeEach(() => {
  vi.stubGlobal("fetch", fetchMock);
});
afterEach(() => {
  wrapper?.unmount();
  wrapper = null;
  fetchMock.mockReset();
  vi.unstubAllGlobals();
});

// pat is Staff, whose role opens neither records nor settings.
const pat: Staff = {
  ...sam,
  id: 4,
  username: "pmoss",
  name: "Pat Moss",
  role: "staff",
  permissions: ["customers.read"],
};
const Blank = { template: "<p>page</p>" };

// open shows the page at the address of Settings › Team, as the guard does for a role that does not open it.
async function open(me: Staff = pat): Promise<{ w: VueWrapper; router: Router }> {
  useAdminSessionStore().me = me;
  const router = createRouter({
    history: createMemoryHistory(),
    routes: [
      { path: "/", name: "admin-home", component: Blank },
      { path: "/sign-in", name: "admin-sign-in", component: Blank },
      { path: "/:pathMatch(.*)*", name: "admin-no-access", component: NoAccessView },
    ],
  });
  await router.push("/settings/team");
  wrapper = mount(NoAccessView, { global: { plugins: [router] } });
  await flushPromises();
  return { w: wrapper, router };
}

describe("admin's page for a role that does not open the page", () => {
  it("says who is signed in, what their role allows, and who can change it", async () => {
    const { w } = await open();
    expect(w.get("h1").text()).toBe("You can't open this page");
    const said = w.findAll("p").map((p) => p.text());
    expect(said).toEqual([
      "You're signed in as Pat Moss. Staff can see customers, write quotes and log time, but not see records or settings.",
      "An Admin can change your role.",
    ]);
    expect(w.get("p b").text()).toBe("Pat Moss");
    expect(w.get("a.btn-primary").text()).toBe("Go to the home page");
    expect(w.get("a.btn-primary").attributes("href")).toBe("/");
  });

  it.each<[Role, string]>([
    ["viewer", "Viewers can look at customers, records and settings, but not change anything."],
    [
      "billing",
      "Billing can bill customers and take payments, but not change the team, sending mail, the payment providers or the server.",
    ],
    ["admin", "Admins can open every page."],
  ])("says what a role of %s allows", async (role, words) => {
    const { w } = await open({ ...pat, role });
    expect(w.get("p").text()).toBe(`You're signed in as Pat Moss. ${words}`);
  });

  it("signs out and goes to sign-in", async () => {
    fetchMock.mockResolvedValueOnce(new Response(null, { status: 204 }));
    const { w, router } = await open();
    await w.get("button.btn-outline-secondary").trigger("click");
    await flushPromises();
    expect(fetchMock.mock.calls[0]?.[0]).toBe("/api/v1/admin/sessions/current");
    expect(fetchMock.mock.calls[0]?.[1]?.method).toBe("DELETE");
    expect(useAdminSessionStore().me).toBeNull();
    expect(router.currentRoute.value.name).toBe("admin-sign-in");
  });

  it("forgets the session and goes to sign-in even when the server cannot be told", async () => {
    fetchMock.mockRejectedValueOnce(new TypeError("Failed to fetch"));
    const { w, router } = await open();
    await w.get("button.btn-outline-secondary").trigger("click");
    await flushPromises();
    expect(useAdminSessionStore().me).toBeNull();
    expect(router.currentRoute.value.name).toBe("admin-sign-in");
  });
});
