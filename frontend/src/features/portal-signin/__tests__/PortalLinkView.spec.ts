// SPDX-License-Identifier: Apache-2.0
import { flushPromises, mount } from "@vue/test-utils";
import { afterEach, beforeEach, describe, expect, it, vi } from "vitest";
import { createMemoryHistory, createRouter } from "vue-router";

import { answer, asked, sent } from "@/__tests__/answer";
import { dana, jamie } from "@/__tests__/portal";
import { json } from "@/__tests__/staff";
import PortalLinkView from "@/features/portal-signin/PortalLinkView.vue";
import { usePortalSessionStore } from "@/stores/portalSession";

const fetchMock = vi.fn<typeof fetch>();
beforeEach(() => vi.stubGlobal("fetch", fetchMock));
afterEach(() => {
  fetchMock.mockReset();
  vi.unstubAllGlobals();
});

const Blank = { template: "<p>page</p>" };

async function open(path: string) {
  const router = createRouter({
    history: createMemoryHistory(),
    routes: [
      { path: "/", name: "portal-home", component: Blank },
      { path: "/sign-in", name: "portal-signin", component: Blank },
      { path: "/sign-in/link", name: "portal-signin-link", component: PortalLinkView },
      { path: "/accounts", name: "portal-accounts", component: Blank },
      { path: "/subscriptions/:id", name: "portal-subscription", component: Blank },
    ],
  });
  await router.push(path);
  const wrapper = mount(PortalLinkView, { global: { plugins: [router] } });
  await flushPromises();
  return { wrapper, router };
}

describe("the page a sign-in link opens", () => {
  it("signs in with the token after the #, and leaves for the account in place of itself", async () => {
    answer(fetchMock, { "POST /portal/sessions": () => json(dana, 201) });
    const { router } = await open("/sign-in/link#a-token-from-the-link");
    expect(sent(fetchMock, "POST /portal/sessions")).toEqual({ token: "a-token-from-the-link" });
    expect(router.currentRoute.value.name).toBe("portal-home");
    expect(usePortalSessionStore().me?.person.name).toBe("Dana Whitlock");
  });

  it("leaves for the page a link opens, such as the subscription a link to turn autopay on was sent from", async () => {
    answer(fetchMock, { "POST /portal/sessions": () => json({ ...dana, opens: "/subscriptions/7" }, 201) });
    const { router } = await open("/sign-in/link#an-autopay-link");
    expect(router.currentRoute.value.fullPath).toBe("/subscriptions/7");
    // What the answer says of the link is not kept with who is signed in.
    expect(usePortalSessionStore().me).toEqual(dana);
  });

  it("leaves for Choose an account when somebody who signs in for several asked for the link", async () => {
    answer(fetchMock, { "POST /portal/sessions": () => json({ ...jamie, opens: "", choose: true }, 201) });
    const { router } = await open("/sign-in/link#a-token-asked-for");
    expect(router.currentRoute.value.name).toBe("portal-accounts");
    expect(usePortalSessionStore().me).toEqual(jamie);
  });

  it("leaves for the overview when what a link opens is no path of the portal's own", async () => {
    for (const opens of ["", "//elsewhere.example/subscriptions/7", "https://elsewhere.example/"]) {
      fetchMock.mockReset();
      answer(fetchMock, { "POST /portal/sessions": () => json({ ...dana, opens }, 201) });
      const { router, wrapper } = await open("/sign-in/link#a-token");
      expect(router.currentRoute.value.name).toBe("portal-home");
      wrapper.unmount();
    }
  });

  it("leaves a link that ran out for the sign-in page, with the address it went to in the history entry", async () => {
    answer(fetchMock, {
      "POST /portal/sessions": () =>
        json({ error: "x", code: "sign_in_link_expired", details: { email: "office@harborpine.example" } }, 410),
    });
    const { router } = await open("/sign-in/link#a-used-token");
    expect(router.currentRoute.value.fullPath).toBe("/sign-in?link=expired");
    expect(router.options.history.state.email).toBe("office@harborpine.example");
    expect(router.options.history.state.invited).toBeUndefined();
  });

  it("says, for the sign-in page, that a link that ran out was the invitation", async () => {
    answer(fetchMock, {
      "POST /portal/sessions": () =>
        json(
          {
            error: "x",
            code: "sign_in_link_expired",
            details: { email: "office@harborpine.example", invited: true },
          },
          410,
        ),
    });
    const { router } = await open("/sign-in/link#an-old-invitation");
    expect(router.currentRoute.value.fullPath).toBe("/sign-in?link=expired");
    expect(router.options.history.state.email).toBe("office@harborpine.example");
    expect(router.options.history.state.invited).toBe(true);
  });

  it("leaves a link that never was for the sign-in page, with no address", async () => {
    answer(fetchMock, { "POST /portal/sessions": () => json({ error: "x", code: "sign_in_link_expired" }, 410) });
    const { router } = await open("/sign-in/link#never-a-token");
    expect(router.currentRoute.value.fullPath).toBe("/sign-in?link=expired");
    expect(router.options.history.state.email).toBeUndefined();
  });

  it("leaves an address with no token for the sign-in page, asking nothing", async () => {
    const { router } = await open("/sign-in/link");
    expect(router.currentRoute.value.fullPath).toBe("/sign-in?link=expired");
    expect(asked(fetchMock)).toEqual([]);
  });

  it("says what the server said of anything else, with the way back to sign in", async () => {
    answer(fetchMock, {
      "POST /portal/sessions": () =>
        json({ error: "Too many wrong passwords or links have come from your network.", code: "rate_limited" }, 429),
    });
    const { wrapper, router } = await open("/sign-in/link#a-token-from-the-link");
    expect(router.currentRoute.value.name).toBe("portal-signin-link");
    expect(wrapper.get("h1").text()).toBe("This sign-in link could not be used");
    expect(wrapper.text()).toContain("Too many wrong passwords or links have come from your network.");
    expect(wrapper.get("a.btn").attributes("href")).toBe("/sign-in");
  });

  it("says it is signing in while it does", async () => {
    fetchMock.mockReturnValue(new Promise(() => undefined));
    const { wrapper } = await open("/sign-in/link#a-token-from-the-link");
    expect(wrapper.get('[role="status"]').text()).toBe("Signing you in…");
  });
});
