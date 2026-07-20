// SPDX-License-Identifier: Apache-2.0
import { flushPromises, mount, type VueWrapper } from "@vue/test-utils";
import { afterEach, beforeEach, describe, expect, it, vi } from "vitest";
import { createMemoryHistory, createRouter } from "vue-router";

import { answer, asked, sent } from "@/__tests__/answer";
import { jamie, jamiesAccounts } from "@/__tests__/portal";
import { json } from "@/__tests__/staff";
import PortalSwitcher from "@/components/PortalSwitcher.vue";
import { usePortalSessionStore, type PortalSession } from "@/stores/portalSession";
import { useToastsStore } from "@/stores/toasts";

const fetchMock = vi.fn<typeof fetch>();
beforeEach(() => vi.stubGlobal("fetch", fetchMock));
let wrapper: VueWrapper | null = null;
afterEach(() => {
  wrapper?.unmount();
  wrapper = null;
  fetchMock.mockReset();
  vi.unstubAllGlobals();
});

// bluebird is Jamie signed in to Bluebird Bakery's portal, as the server answers a switch to it.
const bluebird: PortalSession = {
  ...jamie,
  customer: { ...jamie.customer, slug: "bluebird-bakery", name: "Bluebird Bakery" },
};

const Page = { template: "<p>page</p>" };
async function open() {
  const session = usePortalSessionStore();
  session.me = jamie;
  session.known = true;
  const router = createRouter({
    history: createMemoryHistory(),
    routes: [
      { path: "/", name: "portal-home", component: Page },
      { path: "/invoices", name: "portal-invoices", component: Page },
    ],
  });
  await router.push("/invoices");
  wrapper = mount(PortalSwitcher, {
    props: { customer: jamie.customer },
    global: { plugins: [router] },
    attachTo: document.body,
  });
  await flushPromises();
  return { router, session };
}

const items = () => wrapper!.findAll(".dropdown-item");

describe("the switcher between a person's customers", () => {
  it("names the customer open, and lists each customer with where it stands and a check on the one open", async () => {
    answer(fetchMock, { "GET /portal/accounts": { items: jamiesAccounts } });
    await open();
    const toggle = wrapper!.get("button[data-bs-toggle='dropdown']");
    expect(toggle.text()).toBe("HPHarbor & Pine DentalSwitch account");
    expect(toggle.attributes("aria-haspopup")).toBe("menu");
    expect(items().map((i) => i.text())).toEqual([
      "BBBluebird Bakery$640.00, a bank payment clearing",
      "EOEmber & Oak BistroNothing to pay",
      "HPHarbor & Pine Dental$4,294.80 due · 1 overdue",
    ]);
    expect(items().map((i) => i.attributes("aria-current"))).toEqual([undefined, undefined, "true"]);
    expect(items().map((i) => i.find(".bi-check-lg").exists())).toEqual([false, false, true]);
  });

  it("asks again where each stands every time it opens, as paying one changes it", async () => {
    answer(fetchMock, { "GET /portal/accounts": { items: jamiesAccounts } });
    await open();
    wrapper!.get("button[data-bs-toggle='dropdown']").element.dispatchEvent(new Event("show.bs.dropdown"));
    await flushPromises();
    expect(asked(fetchMock)).toEqual(["GET /portal/accounts", "GET /portal/accounts"]);
  });

  it("keeps the list it has when it cannot be asked for again", async () => {
    answer(fetchMock, { "GET /portal/accounts": { items: jamiesAccounts } });
    const { session } = await open();
    answer(fetchMock, { "GET /portal/accounts": () => json({ error: "x", code: "internal" }, 500) });
    wrapper!.get("button[data-bs-toggle='dropdown']").element.dispatchEvent(new Event("show.bs.dropdown"));
    await flushPromises();
    expect(session.accounts).toEqual(jamiesAccounts);
    expect(items()).toHaveLength(3);
  });

  it("opens another customer chosen in this session, and goes to its overview", async () => {
    answer(fetchMock, {
      "GET /portal/accounts": { items: jamiesAccounts },
      "PUT /portal/session/customer": bluebird,
    });
    const { router, session } = await open();
    await items()[0]!.trigger("click");
    await flushPromises();
    expect(sent(fetchMock, "PUT /portal/session/customer")).toEqual({ slug: "bluebird-bakery" });
    expect(session.me?.customer.name).toBe("Bluebird Bakery");
    expect(router.currentRoute.value.name).toBe("portal-home");
  });

  it("goes to the overview of the one open, asking nothing more", async () => {
    answer(fetchMock, { "GET /portal/accounts": { items: jamiesAccounts } });
    const { router } = await open();
    await items()[2]!.trigger("click");
    await flushPromises();
    expect(asked(fetchMock)).toEqual(["GET /portal/accounts"]);
    expect(router.currentRoute.value.name).toBe("portal-home");
  });

  it("says what the server said when the other customer cannot be opened, and stays", async () => {
    answer(fetchMock, {
      "GET /portal/accounts": { items: jamiesAccounts },
      "PUT /portal/session/customer": () =>
        json({ error: "You don't sign in for that customer.", code: "not_found" }, 404),
    });
    const { router, session } = await open();
    await items()[1]!.trigger("click");
    await flushPromises();
    expect(useToastsStore().items.map((t) => t.message)).toEqual(["You don't sign in for that customer."]);
    expect(session.me?.customer.name).toBe("Harbor & Pine Dental");
    expect(router.currentRoute.value.name).toBe("portal-invoices");
  });
});
