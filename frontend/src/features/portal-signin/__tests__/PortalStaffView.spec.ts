// SPDX-License-Identifier: Apache-2.0
import { flushPromises, mount } from "@vue/test-utils";
import { afterEach, beforeEach, describe, expect, it, vi } from "vitest";
import { createMemoryHistory, createRouter } from "vue-router";

import { answer, asked, sent, type Answers } from "@/__tests__/answer";
import { json } from "@/__tests__/staff";
import PortalStaffView from "@/features/portal-signin/PortalStaffView.vue";

const fetchMock = vi.fn<typeof fetch>();
beforeEach(() => vi.stubGlobal("fetch", fetchMock));
afterEach(() => {
  fetchMock.mockReset();
  vi.unstubAllGlobals();
});

const OPEN = "POST /portal/views";
const opened: Answers = { [OPEN]: () => new Response(null, { status: 204 }) };
const Blank = { template: "<p>page</p>" };

// open is the page as admin sends the browser to it, after a page of its own.
async function open(path: string, answers: Answers = opened) {
  answer(fetchMock, answers);
  const router = createRouter({
    history: createMemoryHistory(),
    routes: [
      { path: "/sign-in/view", name: "portal-signin-view", component: PortalStaffView },
      { path: "/:pathMatch(.*)*", component: Blank },
    ],
  });
  await router.push("/before");
  await router.push(path);
  const wrapper = mount(PortalStaffView, { global: { plugins: [router] } });
  return { wrapper, router };
}

describe("the page View as customer opens from admin at an address of its own", () => {
  it("opens the view with its ticket, then the page it was started for in place of itself", async () => {
    const { wrapper, router } = await open("/sign-in/view?to=/invoices/FJORD-2026-0001#a-ticket");
    expect(wrapper.get("[role=status]").text()).toBe("Opening the portal…");
    await flushPromises();
    expect(sent(fetchMock, OPEN)).toEqual({ ticket: "a-ticket" });
    expect(router.currentRoute.value.fullPath).toBe("/invoices/FJORD-2026-0001");
    router.back();
    await flushPromises();
    expect(router.currentRoute.value.fullPath).toBe("/before");
  });

  it.each([
    ["no page", "/sign-in/view#a-ticket"],
    ["another site", "/sign-in/view?to=//elsewhere.example/#a-ticket"],
    ["a whole address", "/sign-in/view?to=https://elsewhere.example/#a-ticket"],
  ])("opens the overview for %s", async (_, path) => {
    const { router } = await open(path);
    await flushPromises();
    expect(router.currentRoute.value.fullPath).toBe("/");
  });

  it("says why a view cannot be opened, and stays", async () => {
    const said = "A view opens once, within a minute of being started. Go back to admin and start it again.";
    const { wrapper, router } = await open("/sign-in/view?to=/invoices", {
      [OPEN]: () => json({ error: said, code: "view_expired" }, 410),
    });
    await flushPromises();
    expect(asked(fetchMock)).toEqual([OPEN]);
    expect(sent(fetchMock, OPEN)).toEqual({ ticket: "" });
    expect(wrapper.get("h1").text()).toBe("The portal could not be opened");
    expect(wrapper.text()).toContain(said);
    expect(wrapper.find("[role=status]").exists()).toBe(false);
    expect(router.currentRoute.value.name).toBe("portal-signin-view");
  });
});
