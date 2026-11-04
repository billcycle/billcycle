// SPDX-License-Identifier: Apache-2.0
import { flushPromises, mount } from "@vue/test-utils";
import { afterEach, beforeEach, describe, expect, it, vi } from "vitest";
import { createMemoryHistory, createRouter } from "vue-router";

import { answer, asked, sent, type Answers } from "@/__tests__/answer";
import { dana, jamie } from "@/__tests__/portal";
import { json } from "@/__tests__/staff";
import type { LinkCheck } from "@/features/portal-signin/api";
import { noteAsked } from "@/features/portal-signin/asked";
import PortalLinkView from "@/features/portal-signin/PortalLinkView.vue";
import { usePortalSessionStore, type PortalSession } from "@/stores/portalSession";

const fetchMock = vi.fn<typeof fetch>();
beforeEach(() => vi.stubGlobal("fetch", fetchMock));
afterEach(() => {
  fetchMock.mockReset();
  vi.unstubAllGlobals();
  localStorage.clear();
});

const Blank = { template: "<p>page</p>" };

async function open(path = "/sign-in/link#a-token") {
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

const CHECK = "POST /portal/sign-in-links/checks";
const WHO = "GET /portal/session";
const SIGN_IN = "POST /portal/sessions";

// danas is whom a link Dana asked for on the sign-in page is for.
const danas: LinkCheck = {
  name: "Dana Whitlock",
  email: "office@harborpine.example",
  customer: "Harbor & Pine Dental",
  choose: false,
  asked: true,
  signed_in: false,
};

// answers are the server's, of a link for whom, opened where me is signed in, or nobody when there is no me.
function answers(whom: LinkCheck, me: PortalSession | null = null, more: Answers = {}): Answers {
  return {
    [CHECK]: whom,
    [WHO]: () => (me ? json(me) : json({ error: "Sign in to go on.", code: "unauthorized" }, 401)),
    [SIGN_IN]: () => json(dana, 201),
    ...more,
  };
}

const refusal = (status: number, code: string, details = {}) =>
  json({ error: "What the server said.", code, details }, status);
const words = (w: { text: () => string }) => w.text().replace(/\s+/g, " ").trim();
const buttons = (w: Awaited<ReturnType<typeof open>>["wrapper"]) => w.findAll(".card button").map((b) => b.text());

describe("the page a sign-in link opens", () => {
  it("signs in at once with a link asked for here, as nobody else is signed in, once for each it was asked for", async () => {
    answer(fetchMock, answers(danas));
    noteAsked("Office@HarborPine.example", 15);
    const { router, wrapper } = await open("/sign-in/link#a-token-from-the-link");
    expect(sent(fetchMock, CHECK)).toEqual({ token: "a-token-from-the-link" });
    expect(sent(fetchMock, SIGN_IN)).toEqual({ token: "a-token-from-the-link" });
    expect(router.currentRoute.value.name).toBe("portal-home");
    expect(usePortalSessionStore().me?.person.name).toBe("Dana Whitlock");
    wrapper.unmount();

    usePortalSessionStore().forget(false);
    fetchMock.mockClear();
    const again = await open();
    expect(again.router.currentRoute.value.name).toBe("portal-signin-link");
    expect(asked(fetchMock)).not.toContain(SIGN_IN);
  });

  it("signs in at once where its own person is signed in already", async () => {
    answer(fetchMock, answers({ ...danas, asked: false, signed_in: true }, dana));
    const { router } = await open();
    expect(sent(fetchMock, SIGN_IN)).toEqual({ token: "a-token" });
    expect(router.currentRoute.value.name).toBe("portal-home");
  });

  it.each<{ when: string; whom?: Partial<LinkCheck>; me?: PortalSession; note?: () => void }>([
    { when: "it was not asked for here" },
    { when: "another address was asked for here", note: () => noteAsked("second@kestrel.example", 15) },
    { when: "it was asked for here too long ago", note: () => noteAsked("office@harborpine.example", 0) },
    {
      when: "it is an invitation, though a link was asked for here",
      whom: { asked: false },
      note: () => noteAsked("office@harborpine.example", 15),
    },
    {
      when: "it was asked for here, and somebody else has signed in",
      me: jamie,
      note: () => noteAsked("office@harborpine.example", 15),
    },
    {
      when: "it was asked for here, and staff view the portal as its person",
      me: { ...dana, viewing: { back: "/admin/customers/harbor-pine-dental", ends_at: "2026-12-06T18:00:00Z" } },
      note: () => noteAsked("office@harborpine.example", 15),
    },
  ])("signs nobody in until Sign in is pressed when $when", async ({ whom, me, note }) => {
    answer(fetchMock, answers({ ...danas, ...whom }, me));
    note?.();
    const { wrapper, router } = await open();
    expect(asked(fetchMock)).not.toContain(SIGN_IN);
    expect(wrapper.get("h1").text()).toBe("Sign in as Dana Whitlock");
    expect(words(wrapper.get(".card-body > p"))).toBe(
      "This link was sent to office@harborpine.example and opens Harbor & Pine Dental.",
    );
    await wrapper.get("button.btn-primary").trigger("click");
    await flushPromises();
    expect(sent(fetchMock, SIGN_IN)).toEqual({ token: "a-token" });
    expect(router.currentRoute.value.name).toBe("portal-home");
    expect(usePortalSessionStore().me?.viewing).toBeNull();
  });

  it("says how to leave it when nobody is signed in", async () => {
    answer(fetchMock, answers(danas));
    const { wrapper } = await open();
    expect(wrapper.find('[role="alert"]').exists()).toBe(false);
    expect(wrapper.get("p.small").text()).toBe(
      "Not you? Close this page: nobody is signed in until you press Sign in.",
    );
    expect(wrapper.findAll("p b").map((b) => b.text())).toEqual(["office@harborpine.example", "Harbor & Pine Dental"]);
    expect(buttons(wrapper)).toEqual(["Sign in"]);
  });

  it("says who else is signed in, that signing in here ends that, and offers to stay, which uses nothing up", async () => {
    answer(fetchMock, answers({ ...danas, name: "Jamie Cole", email: "second@kestrel.example" }, jamie));
    const { wrapper, router } = await open();
    expect(wrapper.get("h1").text()).toBe("Sign in as Jamie Cole");
    expect(words(wrapper.get('[role="alert"]'))).toBe(
      "You are signed in as Jamie Cole, jamie.cole@bookkeeping.example. Signing in with this link ends that on this device.",
    );
    expect(wrapper.find("p.small").exists()).toBe(false);
    expect(buttons(wrapper)).toEqual(["Sign in", "Stay as Jamie Cole"]);
    await wrapper.get("button.btn-link").trigger("click");
    await flushPromises();
    expect(router.currentRoute.value.name).toBe("portal-home");
    expect(asked(fetchMock)).not.toContain(SIGN_IN);
    expect(usePortalSessionStore().me).toEqual(jamie);
  });

  it("says so of staff viewing the portal, and names whoever has no name by their address", async () => {
    const viewed: PortalSession = {
      ...dana,
      person: { name: "", first_name: "", email: "ap@copperline.example", firm: "" },
      viewing: { back: "/admin/customers/copperline-logistics", ends_at: "2026-12-06T18:00:00Z" },
    };
    answer(fetchMock, answers({ ...danas, name: "" }, viewed));
    const { wrapper } = await open();
    expect(wrapper.get("h1").text()).toBe("Sign in");
    expect(words(wrapper.get('[role="alert"]'))).toBe(
      "You are viewing the portal as ap@copperline.example. Signing in with this link ends that on this device.",
    );
    expect(buttons(wrapper)).toEqual(["Sign in", "Stay as ap@copperline.example"]);
  });

  it("says that somebody who signs in for several customers chooses one next, and leaves for Choose an account", async () => {
    const jamies = { ...danas, name: "Jamie Cole", email: "jamie.cole@bookkeeping.example", choose: true };
    answer(fetchMock, answers(jamies, null, { [SIGN_IN]: () => json({ ...jamie, opens: "", choose: true }, 201) }));
    const { wrapper, router } = await open();
    expect(words(wrapper.get(".card-body > p"))).toBe(
      "This link was sent to jamie.cole@bookkeeping.example. You choose which customer to open next.",
    );
    await wrapper.get("button.btn-primary").trigger("click");
    await flushPromises();
    expect(router.currentRoute.value.name).toBe("portal-accounts");
    expect(usePortalSessionStore().me).toEqual(jamie);
  });

  // here is a link its person opens where they are signed in, which signs in at once.
  const here = { ...danas, signed_in: true };

  it("leaves for the page a link opens, such as the subscription a link to turn autopay on was sent from", async () => {
    answer(fetchMock, answers(here, dana, { [SIGN_IN]: () => json({ ...dana, opens: "/subscriptions/7" }, 201) }));
    const { router } = await open("/sign-in/link#an-autopay-link");
    expect(router.currentRoute.value.fullPath).toBe("/subscriptions/7");
    // What the answer says of the link is not kept with who is signed in.
    expect(usePortalSessionStore().me).toEqual(dana);
  });

  it("leaves for the overview when what a link opens is no path of the portal's own", async () => {
    for (const opens of ["", "//elsewhere.example/subscriptions/7", "https://elsewhere.example/"]) {
      answer(fetchMock, answers(here, dana, { [SIGN_IN]: () => json({ ...dana, opens }, 201) }));
      const { router, wrapper } = await open();
      expect(router.currentRoute.value.name).toBe("portal-home");
      wrapper.unmount();
    }
  });

  it("leaves a link that ran out for the sign-in page, with the address it went to in the history entry", async () => {
    answer(
      fetchMock,
      answers(danas, null, {
        [CHECK]: () => refusal(410, "sign_in_link_expired", { email: "office@harborpine.example" }),
      }),
    );
    const { router } = await open("/sign-in/link#a-used-token");
    expect(router.currentRoute.value.fullPath).toBe("/sign-in?link=expired");
    expect(router.options.history.state.email).toBe("office@harborpine.example");
    expect(router.options.history.state.invited).toBeUndefined();
    expect(asked(fetchMock)).not.toContain(SIGN_IN);
  });

  it("does the same with one that ran out while the page waited, and says, for the sign-in page, that it was the invitation", async () => {
    answer(
      fetchMock,
      answers({ ...danas, asked: false }, null, {
        [SIGN_IN]: () => refusal(410, "sign_in_link_expired", { email: "office@harborpine.example", invited: true }),
      }),
    );
    const { wrapper, router } = await open("/sign-in/link#an-old-invitation");
    await wrapper.get("button.btn-primary").trigger("click");
    await flushPromises();
    expect(router.currentRoute.value.fullPath).toBe("/sign-in?link=expired");
    expect(router.options.history.state.email).toBe("office@harborpine.example");
    expect(router.options.history.state.invited).toBe(true);
  });

  it("leaves a link that never was for the sign-in page, with no address", async () => {
    answer(fetchMock, answers(danas, null, { [CHECK]: () => refusal(410, "sign_in_link_expired") }));
    const { router } = await open("/sign-in/link#never-a-token");
    expect(router.currentRoute.value.fullPath).toBe("/sign-in?link=expired");
    expect(router.options.history.state.email).toBeUndefined();
  });

  it("leaves an address with no token for the sign-in page, asking nothing", async () => {
    const { router } = await open("/sign-in/link");
    expect(router.currentRoute.value.fullPath).toBe("/sign-in?link=expired");
    expect(asked(fetchMock)).toEqual([]);
  });

  it.each([
    { of: "whom the link is for", at: CHECK },
    { of: "who is signed in", at: WHO },
    { of: "signing in", at: SIGN_IN },
  ])("says what the server said of anything else, asked of $of, with the way back to sign in", async ({ at }) => {
    answer(fetchMock, answers(here, dana, { [at]: () => refusal(503, "unavailable") }));
    const { wrapper, router } = await open();
    expect(router.currentRoute.value.name).toBe("portal-signin-link");
    expect(wrapper.get("h1").text()).toBe("This sign-in link could not be used");
    expect(wrapper.text()).toContain("What the server said.");
    expect(wrapper.get("a.btn").attributes("href")).toBe("/sign-in");
  });

  it("says it is opening the link while it asks whom it is for, and signing in while it does", async () => {
    fetchMock.mockReturnValue(new Promise(() => undefined));
    const waiting = await open();
    expect(waiting.wrapper.get('[role="status"]').text()).toBe("Opening your link…");
    waiting.wrapper.unmount();

    usePortalSessionStore().forget(false);
    answer(fetchMock, answers(danas));
    const { wrapper } = await open();
    fetchMock.mockReturnValue(new Promise(() => undefined));
    await wrapper.get("button.btn-primary").trigger("click");
    expect(wrapper.get('[role="status"]').text()).toBe("Signing you in…");
    expect(buttons(wrapper)).toEqual([]);
  });
});
