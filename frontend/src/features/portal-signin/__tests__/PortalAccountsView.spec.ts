// SPDX-License-Identifier: Apache-2.0
import { flushPromises, mount } from "@vue/test-utils";
import { afterEach, beforeEach, describe, expect, it, vi } from "vitest";
import { createMemoryHistory, createRouter } from "vue-router";

import { answer, asked, sent } from "@/__tests__/answer";
import { jamie, jamiesAccounts } from "@/__tests__/portal";
import { json } from "@/__tests__/staff";
import PortalAccountsView from "@/features/portal-signin/PortalAccountsView.vue";
import { firstStart, useBusinessStore } from "@/stores/business";
import { usePortalSessionStore, type PortalSession } from "@/stores/portalSession";

const fetchMock = vi.fn<typeof fetch>();
beforeEach(() => vi.stubGlobal("fetch", fetchMock));
afterEach(() => {
  fetchMock.mockReset();
  vi.unstubAllGlobals();
});

const Blank = { template: "<p>page</p>" };
const business = {
  name: "Fjord Works",
  email: "billing@fjord.example",
  phone: "(802) 555-0142",
  version: "1.0.0",
  site: "billing.fjord.example",
  time_zone: "",
  brand: null,
  portal: firstStart,
  notice: "",
  can_pay: false,
};

// bluebird is Jamie signed in to Bluebird Bakery's portal, as the server answers a switch to it.
const bluebird: PortalSession = {
  ...jamie,
  customer: { ...jamie.customer, slug: "bluebird-bakery", name: "Bluebird Bakery" },
};

// open opens Choose an account at path for who is signed in, the business named name.
async function open(path = "/accounts", me: PortalSession = jamie, name = "Fjord Works") {
  const router = createRouter({
    history: createMemoryHistory(),
    routes: [
      { path: "/", name: "portal-home", component: Blank },
      { path: "/sign-in", name: "portal-signin", component: Blank },
      { path: "/accounts", name: "portal-accounts", component: PortalAccountsView },
      { path: "/:rest(.*)*", component: Blank },
    ],
  });
  await router.push(path);
  const session = usePortalSessionStore();
  session.me = me;
  session.known = true;
  useBusinessStore().facts = { ...business, name };
  const wrapper = mount(PortalAccountsView, { global: { plugins: [router] } });
  await flushPromises();
  return { wrapper, router, session };
}

const rows = (w: ReturnType<typeof mount>) => w.findAll(".list-group-item").map((r) => r.text());

describe("choosing an account", () => {
  it("says who is signed in, with their firm, and lists the customers they pay for, each with where it stands", async () => {
    answer(fetchMock, { "GET /portal/accounts": { items: jamiesAccounts } });
    const { wrapper } = await open();
    expect(wrapper.get("h1").text()).toBe("Choose an account");
    expect(wrapper.get("p.text-body-secondary").text()).toBe(
      "Signed in as Jamie Cole, Cole Bookkeeping. You pay for these customers of Fjord Works. Switch between them at " +
        "any time from the account card.",
    );
    expect(wrapper.get("p.text-body-secondary b").text()).toBe("Jamie Cole");
    expect(rows(wrapper)).toEqual([
      "BBBluebird Bakery$640.00, a bank payment clearing",
      "EOEmber & Oak BistroNothing to pay",
      "HPHarbor & Pine Dental$4,294.80 due · 1 overdue",
    ]);
    expect(wrapper.text()).toContain("Each customer added you on its own, and sees only its own account.");
    expect(wrapper.text()).toContain("Not you? Sign out");
  });

  it("says what is owed in each currency, as nothing is converted", async () => {
    const both = {
      ...jamiesAccounts[1]!,
      owed: [
        { currency: "USD", total: 12000 },
        { currency: "EUR", total: 8000 },
      ],
    };
    answer(fetchMock, { "GET /portal/accounts": { items: [both] } });
    const { wrapper } = await open();
    expect(rows(wrapper)).toEqual(["EOEmber & Oak Bistro$120.00 and €80.00 due"]);
  });

  it("says they sign in for the customers when a role does not pay, and names the person by address alone", async () => {
    const asQuotes = jamiesAccounts.map((a, i) => (i === 0 ? { ...a, role: "quotes" as const } : a));
    const cases = [
      { name: "Fjord Works", items: asQuotes, lead: "You sign in for these customers of Fjord Works." },
      { name: "", items: asQuotes, lead: "You sign in for these customers." },
      { name: "", items: jamiesAccounts, lead: "You pay for these customers." },
    ];
    for (const c of cases) {
      fetchMock.mockReset();
      answer(fetchMock, { "GET /portal/accounts": { items: c.items } });
      const nameless = { ...jamie, person: { ...jamie.person, name: "", first_name: "", firm: "" } };
      const { wrapper } = await open("/accounts", nameless, c.name);
      expect(wrapper.get("p.text-body-secondary").text()).toBe(
        `Signed in as jamie.cole@bookkeeping.example. ${c.lead} Switch between them at any time from the account card.`,
      );
      wrapper.unmount();
    }
  });

  it("names no business while the server has not said which this is", async () => {
    answer(fetchMock, { "GET /portal/accounts": { items: jamiesAccounts } });
    const { wrapper } = await open();
    useBusinessStore().facts = null;
    await flushPromises();
    expect(wrapper.get("p.text-body-secondary").text()).toBe(
      "Signed in as Jamie Cole, Cole Bookkeeping. You pay for these customers. Switch between them at any time from " +
        "the account card.",
    );
  });

  it("opens the customer chosen, and goes on to where signing in was going", async () => {
    answer(fetchMock, {
      "GET /portal/accounts": { items: jamiesAccounts },
      "PUT /portal/session/customer": bluebird,
    });
    const { wrapper, router, session } = await open("/accounts?next=/invoices");
    await wrapper.findAll(".list-group-item")[0]!.trigger("click");
    await flushPromises();
    expect(sent(fetchMock, "PUT /portal/session/customer")).toEqual({ slug: "bluebird-bakery" });
    expect(session.me?.customer.name).toBe("Bluebird Bakery");
    expect(session.accounts?.find((a) => a.open)?.slug).toBe("bluebird-bakery");
    expect(router.currentRoute.value.fullPath).toBe("/invoices");
  });

  it("goes straight on with the customer already open, asking nothing more", async () => {
    answer(fetchMock, { "GET /portal/accounts": { items: jamiesAccounts } });
    const { wrapper, router } = await open();
    await wrapper.findAll(".list-group-item")[2]!.trigger("click");
    await flushPromises();
    expect(asked(fetchMock)).toEqual(["GET /portal/accounts"]);
    expect(router.currentRoute.value.name).toBe("portal-home");
  });

  it("says what the server said when the list could not be had, or the customer not opened", async () => {
    answer(fetchMock, {
      "GET /portal/accounts": () => json({ error: "The server is busy.", code: "internal" }, 500),
    });
    const failed = await open();
    expect(failed.wrapper.get(".alert-danger").text()).toBe("The server is busy.");
    expect(failed.wrapper.findAll(".list-group-item")).toHaveLength(0);
    failed.wrapper.unmount();

    fetchMock.mockReset();
    answer(fetchMock, {
      "GET /portal/accounts": { items: jamiesAccounts },
      "PUT /portal/session/customer": () =>
        json({ error: "You don't sign in for that customer.", code: "not_found" }, 404),
    });
    const { wrapper, router } = await open();
    await wrapper.findAll(".list-group-item")[0]!.trigger("click");
    await flushPromises();
    expect(wrapper.get(".alert-danger").text()).toBe("You don't sign in for that customer.");
    expect(router.currentRoute.value.name).toBe("portal-accounts");
  });

  it("keeps the list's room until the server has said", async () => {
    answer(fetchMock, { "GET /portal/accounts": () => new Promise<Response>(() => undefined) });
    const { wrapper } = await open();
    expect(wrapper.find(".placeholder-glow").exists()).toBe(true);
  });

  it("signs out for somebody who is not who it says, even when the server cannot be told", async () => {
    for (const status of [204, 500]) {
      fetchMock.mockReset();
      answer(fetchMock, {
        "GET /portal/accounts": { items: jamiesAccounts },
        "DELETE /portal/sessions/current": () =>
          status === 204 ? new Response(null, { status }) : json({ error: "x", code: "internal" }, status),
      });
      const { wrapper, router, session } = await open();
      await wrapper
        .findAll("button")
        .find((b) => b.text() === "Sign out")!
        .trigger("click");
      await flushPromises();
      expect(asked(fetchMock)).toContain("DELETE /portal/sessions/current");
      expect(session.me).toBeNull();
      expect(router.currentRoute.value.name).toBe("portal-signin");
      wrapper.unmount();
    }
  });
});
