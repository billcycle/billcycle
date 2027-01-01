// SPDX-License-Identifier: Apache-2.0
import { flushPromises, mount, type VueWrapper } from "@vue/test-utils";
import { afterEach, beforeEach, describe, expect, it, vi } from "vitest";
import { createMemoryHistory, createRouter, type Router } from "vue-router";

import { answer, asked } from "@/__tests__/answer";
import { northeast } from "@/__tests__/brand";
import { dana, jamie, jamiesAccounts, nora, owing, viewed } from "@/__tests__/portal";
import { json } from "@/__tests__/staff";
import PortalAccountCard from "@/components/PortalAccountCard.vue";
import PortalLayout from "@/components/PortalLayout.vue";
import { useBusinessStore } from "@/stores/business";
import { usePortalAccountStore } from "@/stores/portalAccount";
import { usePortalQuotesStore } from "@/stores/portalQuotes";
import { usePortalSessionStore, type PortalSession } from "@/stores/portalSession";
import { leaveFor } from "@/utils/leave";

// Leaving the portal for admin is a new page, which a test cannot make: it is watched instead.
vi.mock("@/utils/leave", () => ({ leaveFor: vi.fn() }));

const fetchMock = vi.fn<typeof fetch>();
const business = { name: "Fjord Works", email: "billing@fjord.example", phone: "(802) 555-0142", version: "1.0.0" };
beforeEach(() => {
  vi.stubGlobal("fetch", fetchMock);
  vi.setSystemTime(new Date(2026, 11, 6, 9, 2));
  answer(fetchMock, {
    "GET /portal/overview": owing,
    "GET /portal/quotes/waiting": { count: 1 },
    "GET /business": business,
    "DELETE /portal/sessions/current": () => new Response(null, { status: 204 }),
  });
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

const Page = { template: "<p>page</p>" };
async function open(at: string, me: PortalSession | null = dana): Promise<Router> {
  const session = usePortalSessionStore();
  session.me = me;
  session.known = true;
  useBusinessStore().init("/business", true);
  const router = createRouter({
    history: createMemoryHistory(),
    routes: [
      { path: "/sign-in", name: "portal-signin", component: Page },
      {
        path: "/",
        component: PortalLayout,
        children: [
          { path: "", name: "portal-home", component: Page },
          { path: "invoices", name: "portal-invoices", component: Page },
          { path: "invoices/:number", name: "portal-invoice", component: Page },
          { path: "quotes", name: "portal-quotes", component: Page },
          { path: "quotes/:number", name: "portal-quote", component: Page },
          { path: "subscriptions", name: "portal-subscriptions", component: Page },
          { path: "subscriptions/:id", name: "portal-subscription", component: Page },
          { path: "payments", name: "portal-payments", component: Page },
          { path: "payment-methods", name: "portal-methods", component: Page },
          { path: "account", name: "portal-account", component: Page },
          { path: "people", name: "portal-people", component: Page },
          { path: "signing-in", name: "portal-security", component: Page },
          { path: "emails", name: "portal-emails", component: Page },
        ],
      },
    ],
  });
  await router.push(at);
  wrapper = mount({ template: "<RouterView />" }, { global: { plugins: [router] }, attachTo: document.body });
  await flushPromises();
  return router;
}

describe("the portal's frame", () => {
  it("says whose billing this is, who is signed in, and how to reach the business", async () => {
    await open("/");
    const w = wrapper!;
    expect(w.get(".bc-pbar").text()).toContain("Billing for Harbor & Pine Dental");
    expect(w.get(".bc-pbar a.bc-logo").attributes("aria-label")).toBe("Billing home");
    expect(w.get(".bc-acct .bc-av").text()).toBe("DW");
    expect(w.get(".bc-acct b").text()).toBe("Dana Whitlock");
    expect(w.get(".bc-acct-menu .dropdown-header").text()).toBe("Dana Whitlock Harbor & Pine Dental");
    expect(w.get(".bc-pfoot").text()).toContain("Fjord Works · billing@fjord.example · (802) 555-0142");
    expect(w.get('.bc-pfoot [role="group"]').attributes("aria-label")).toBe("Colour");
    expect(w.get("main#main").text()).toBe("page");
    // BillCycle's logo, until the business has its own, and so nothing to say it is powered by.
    expect(w.find(".bc-pbar a.bc-logo .bc-own-logo").exists()).toBe(false);
    expect(w.findAll(".bc-pfoot .bc-logo")).toHaveLength(0);
    // No notice is in force, and there is no band.
    expect(w.find(".bc-notice").exists()).toBe(false);
  });

  it("shows the notice in force under the bar, across the window", async () => {
    answer(fetchMock, {
      "GET /portal/overview": owing,
      "GET /portal/quotes/waiting": { count: 1 },
      "GET /business": { ...business, notice: "Our office is closed December 24 to January 1." },
    });
    await open("/");
    const band = wrapper!.get(".bc-pbar + .bc-notice");
    expect(band.attributes("role")).toBe("status");
    expect(band.text()).toBe("Our office is closed December 24 to January 1.");
    expect(band.get(".bc-wrap > .bi").classes()).toContain("bi-megaphone");
  });

  it("wears the business's own logo, keeping whose billing this is, and says it is powered by BillCycle", async () => {
    answer(fetchMock, {
      "GET /portal/overview": owing,
      "GET /portal/quotes/waiting": { count: 1 },
      "GET /business": { ...business, brand: northeast },
    });
    await open("/");
    const w = wrapper!;
    expect(w.get(".bc-pbar a.bc-logo .bc-own-logo img").attributes("src")).toBe(northeast.logo);
    expect(w.get(".bc-pbar").text()).toContain("Billing for Harbor & Pine Dental");
    expect(w.get(".bc-pfoot").text()).toContain("Fjord Works · billing@fjord.example · (802) 555-0142");
    expect(w.get(".bc-pfoot .bc-wrap > a:last-child > .bc-logo").attributes("title")).toBe("Powered by BillCycle");
  });

  it("asks once where the customer stands, for the account card", async () => {
    await open("/");
    expect(asked(fetchMock).filter((a) => a === "GET /portal/overview")).toHaveLength(1);
    expect(wrapper!.getComponent(PortalAccountCard).props()).toMatchObject({
      customer: dana.customer,
      overview: owing,
    });
  });

  it("marks the place the page is in, an invoice's page being in Invoices", async () => {
    const router = await open("/");
    const [overview, invoices] = wrapper!.findAll('nav[aria-label="Your account"] a');
    expect(overview!.text()).toBe("Overview");
    expect(overview!.attributes("aria-current")).toBe("page");
    expect(invoices!.attributes("aria-current")).toBeUndefined();
    await router.push("/invoices");
    expect(overview!.attributes("aria-current")).toBeUndefined();
    expect(invoices!.attributes("aria-current")).toBe("page");
    await router.push("/invoices/INV-2026-0406");
    expect(invoices!.attributes("aria-current")).toBe("page");
  });

  it("has Quotes after Invoices, counting the quotes waiting, the place a quote's page is in", async () => {
    const router = await open("/");
    const quotes = wrapper!.findAll('nav[aria-label="Your account"] a')[2]!;
    expect(asked(fetchMock).filter((a) => a === "GET /portal/quotes/waiting")).toHaveLength(1);
    expect(quotes.attributes("href")).toBe("/quotes");
    expect(quotes.find(".bi-file-earmark-text").exists()).toBe(true);
    expect(quotes.get(".badge [aria-hidden]").text()).toBe("1");
    expect(quotes.get(".badge .visually-hidden").text()).toBe("1 waiting");
    expect(quotes.attributes("aria-current")).toBeUndefined();
    await router.push("/quotes");
    expect(quotes.attributes("aria-current")).toBe("page");
    await router.push("/quotes/QUO-2026-0090");
    expect(quotes.attributes("aria-current")).toBe("page");
    usePortalQuotesStore().count = 0;
    await flushPromises();
    expect(quotes.find(".badge").exists()).toBe(false);
  });

  it("has Subscriptions after Quotes, the place a subscription's page is in", async () => {
    const router = await open("/");
    const subscriptions = wrapper!.findAll('nav[aria-label="Your account"] a')[3]!;
    expect(subscriptions.text()).toBe("Subscriptions");
    expect(subscriptions.attributes("href")).toBe("/subscriptions");
    expect(subscriptions.find(".bi-arrow-repeat").exists()).toBe(true);
    expect(subscriptions.attributes("aria-current")).toBeUndefined();
    await router.push("/subscriptions");
    expect(subscriptions.attributes("aria-current")).toBe("page");
    await router.push("/subscriptions/7");
    expect(subscriptions.attributes("aria-current")).toBe("page");
    await router.push("/invoices");
    expect(subscriptions.attributes("aria-current")).toBeUndefined();
  });

  it("has Payments after Subscriptions, which marks itself while open", async () => {
    const router = await open("/");
    const payments = wrapper!.findAll('nav[aria-label="Your account"] a')[4]!;
    expect(payments.text()).toBe("Payments");
    expect(payments.attributes("href")).toBe("/payments");
    expect(payments.find(".bi-clock-history").exists()).toBe(true);
    expect(payments.attributes("aria-current")).toBeUndefined();
    await router.push("/payments");
    expect(payments.attributes("aria-current")).toBe("page");
  });

  it("has the account's own places under a rule, Payment methods first, and in the account menu before Sign out", async () => {
    const router = await open("/");
    const nav = wrapper!.get('nav[aria-label="Your account"]');
    expect(nav.findAll("a, hr").map((e) => (e.element.tagName === "HR" ? "—" : e.text()))).toEqual([
      "Overview",
      "Invoices22 to pay",
      "Quotes11 waiting",
      "Subscriptions",
      "Payments",
      "—",
      "Payment methods",
      "Company details",
      "People",
      "Signing in",
      "Emails",
    ]);
    const [methods, account, people, security, emails] = nav.findAll("a").slice(5);
    expect(methods!.attributes("href")).toBe("/payment-methods");
    expect(methods!.find(".bi-credit-card").exists()).toBe(true);
    expect(account!.attributes("href")).toBe("/account");
    expect(account!.find(".bi-building").exists()).toBe(true);
    expect(people!.attributes("href")).toBe("/people");
    expect(people!.find(".bi-people").exists()).toBe(true);
    expect(security!.attributes("href")).toBe("/signing-in");
    expect(security!.find(".bi-shield-lock").exists()).toBe(true);
    expect(emails!.attributes("href")).toBe("/emails");
    expect(emails!.find(".bi-envelope").exists()).toBe(true);
    const menu = wrapper!.get(".bc-acct-menu");
    expect(menu.findAll("li").map((li) => (li.find("hr").exists() ? "—" : li.text()))).toEqual([
      "Dana Whitlock Harbor & Pine Dental",
      "—",
      "Payment methods",
      "Company details",
      "People",
      "Signing in",
      "Emails",
      "—",
      "Sign out",
    ]);
    expect(menu.findAll("a.dropdown-item").map((a) => [a.attributes("href"), a.get(".bi").classes().at(-1)])).toEqual([
      ["/payment-methods", "bi-credit-card"],
      ["/account", "bi-building"],
      ["/people", "bi-people"],
      ["/signing-in", "bi-shield-lock"],
      ["/emails", "bi-envelope"],
    ]);
    await router.push("/payment-methods");
    expect(methods!.attributes("aria-current")).toBe("page");
    await router.push("/account");
    expect(account!.attributes("aria-current")).toBe("page");
    await router.push("/signing-in");
    expect(security!.attributes("aria-current")).toBe("page");
    await router.push("/emails");
    expect(emails!.attributes("aria-current")).toBe("page");
  });

  it("has the places a person's role opens, as the drawing's bookkeeper has them, and asks only what it sees", async () => {
    const places = () =>
      wrapper!
        .get('nav[aria-label="Your account"]')
        .findAll("a, hr")
        .map((e) => (e.element.tagName === "HR" ? "—" : e.text()));
    const menu = () =>
      wrapper!
        .get(".bc-acct-menu")
        .findAll("li")
        .map((li) => (li.find("hr").exists() ? "—" : li.text()));
    await open("/", { ...jamie, accounts: 1 });
    expect(places()).toEqual([
      "Overview",
      "Invoices22 to pay",
      "Subscriptions",
      "Payments",
      "—",
      "Signing in",
      "Emails",
    ]);
    expect(menu()).toEqual(["Jamie Cole Harbor & Pine Dental", "—", "Signing in", "Emails", "—", "Sign out"]);
    expect(wrapper!.getComponent(PortalAccountCard).props("manage")).toBe(false);
    expect(asked(fetchMock)).not.toContain("GET /portal/quotes/waiting");
    wrapper!.unmount();

    fetchMock.mockClear();
    await open("/", nora);
    expect(places()).toEqual(["Overview", "Invoices22 to pay", "Quotes11 waiting", "—", "Signing in", "Emails"]);
    expect(menu()).toEqual(["Dr. Nora Fields Harbor & Pine Dental", "—", "Signing in", "Emails", "—", "Sign out"]);
    expect(asked(fetchMock)).not.toContain("GET /portal/pay");
    expect(asked(fetchMock)).not.toContain("GET /portal/autopay");
  });

  it("counts the invoices to pay beside Invoices, while there are any", async () => {
    await open("/");
    const invoices = wrapper!.findAll('nav[aria-label="Your account"] a')[1]!;
    expect(invoices.attributes("href")).toBe("/invoices");
    expect(invoices.get(".badge [aria-hidden]").text()).toBe("2");
    expect(invoices.get(".badge .visually-hidden").text()).toBe("2 to pay");
    usePortalAccountStore().overview = { ...owing, open: [] };
    await flushPromises();
    expect(invoices.find(".badge").exists()).toBe(false);
  });

  it("names the contact by their address when the customer names none", async () => {
    await open("/", { ...dana, person: { name: "", first_name: "", email: "office@harborpine.example", firm: "" } });
    expect(wrapper!.get(".bc-acct b").text()).toBe("office@harborpine.example");
  });

  it("draws the page anew for each thing its address names, and stays as it is itself", async () => {
    const router = await open("/invoices/INV-2026-0412");
    const [page, card] = [wrapper!.get("main#main p").element, wrapper!.get(".bc-acard").element];
    await router.push("/invoices/INV-2026-0406");
    await flushPromises();
    expect(wrapper!.get("main#main p").element).not.toBe(page);
    expect(wrapper!.get(".bc-acard").element).toBe(card);
  });

  it("draws nothing for nobody signed in", async () => {
    await open("/", null);
    expect(wrapper!.find(".bc-portal").exists()).toBe(false);
  });

  it("signs out, forgets the account and leaves for the sign-in page, starting afresh", async () => {
    const router = await open("/invoices");
    await wrapper!.get(".bc-acct-menu button.dropdown-item").trigger("click");
    await flushPromises();
    expect(asked(fetchMock)).toContain("DELETE /portal/sessions/current");
    expect(router.currentRoute.value.fullPath).toBe("/sign-in");
    expect(usePortalAccountStore().overview).toBeNull();
    expect(usePortalQuotesStore().count).toBe(0);
  });

  it("signs out even when the server cannot be told", async () => {
    answer(fetchMock, {
      "GET /portal/overview": owing,
      "GET /business": business,
      "DELETE /portal/sessions/current": () => json({ error: "internal error", code: "internal_error" }, 500),
    });
    const router = await open("/");
    await wrapper!.get(".bc-acct-menu button.dropdown-item").trigger("click");
    await flushPromises();
    expect(router.currentRoute.value.name).toBe("portal-signin");
  });

  it("comes back to the page after signing in again, when the server ended the session", async () => {
    const router = await open("/invoices");
    usePortalSessionStore().forget(true);
    await flushPromises();
    expect(router.currentRoute.value.fullPath).toBe("/sign-in?next=/invoices");

    const home = await open("/");
    usePortalSessionStore().forget(true);
    await flushPromises();
    expect(home.currentRoute.value.fullPath).toBe("/sign-in");
  });
});

// Somebody who signs in for several customers with one sign-in, as a bookkeeper does.
describe("the portal's frame for somebody who signs in for several customers", () => {
  const several = {
    "GET /portal/overview": owing,
    "GET /portal/quotes/waiting": { count: 1 },
    "GET /business": business,
    "GET /portal/accounts": { items: jamiesAccounts },
    "PUT /portal/session/customer": {
      ...jamie,
      customer: { ...jamie.customer, slug: "bluebird-bakery", name: "Bluebird Bakery" },
    },
  };

  it("puts the switcher at the head of the account card, for them alone and not for staff viewing", async () => {
    answer(fetchMock, several);
    await open("/", jamie);
    expect(wrapper!.get(".bc-acard .dropdown > button").text()).toBe("HPHarbor & Pine DentalSwitch account");
    expect(wrapper!.get(".bc-acard").text()).not.toContain("Account since");
    for (const me of [dana, { ...jamie, viewing: viewed.viewing }]) {
      wrapper!.unmount();
      await open("/", me);
      expect(wrapper!.find(".bc-acard .dropdown").exists()).toBe(false);
      expect(wrapper!.get(".bc-acard").text()).toContain("Account since Apr 2023");
    }
  });

  it("asks afresh for everything it shows once another customer is open, and draws the page anew", async () => {
    answer(fetchMock, several);
    await open("/invoices", jamie);
    const page = wrapper!.get("main#main p").element;
    await usePortalSessionStore().switchTo("bluebird-bakery");
    await flushPromises();
    expect(asked(fetchMock).filter((a) => a === "GET /portal/overview")).toHaveLength(2);
    expect(asked(fetchMock).filter((a) => a === "GET /portal/pay")).toHaveLength(2);
    expect(wrapper!.get(".bc-pbar").text()).toContain("Billing for Bluebird Bakery");
    expect(wrapper!.get("main#main p").element).not.toBe(page);
  });
});

// Staff viewing the portal as the contact sees it, from admin's View as customer.
describe("the portal viewed by staff", () => {
  it("says so in the amber strip over the bar, and the contact's own frame goes on below it", async () => {
    await open("/", viewed);
    const strip = wrapper!.get(".bc-imp");
    expect(strip.attributes("role")).toBe("status");
    expect(strip.element.nextElementSibling!.classList).toContain("bc-pbar");
    expect(strip.find(".bi-eye").exists()).toBe(true);
    expect(strip.get("b").text()).toBe("Viewing as Harbor & Pine Dental.");
    expect(strip.text()).toContain(
      "You see what Dana Whitlock sees. Paying, approving and changing details are off while you look, and the visit is logged.",
    );
    expect(strip.get("button").text()).toBe("Stop viewing");
    expect(wrapper!.get(".bc-acct b").text()).toBe("Dana Whitlock");
  });

  it("is not there for the contact signed in", async () => {
    await open("/");
    expect(wrapper!.find(".bc-imp").exists()).toBe(false);
  });

  it("stops viewing and goes back to the customer in admin, whether or not the server could be told", async () => {
    await open("/invoices", viewed);
    const stop = wrapper!.get(".bc-imp button");
    await stop.trigger("click");
    expect(stop.attributes("disabled")).toBeDefined();
    await flushPromises();
    expect(asked(fetchMock)).toContain("DELETE /portal/sessions/current");
    expect(leaveFor).toHaveBeenCalledWith("/admin/customers/harbor-pine-dental");
    // The page is on its way to admin: it does not go to the portal's sign-in on the way.
    expect(usePortalSessionStore().me).toEqual(viewed);

    wrapper!.unmount();
    vi.mocked(leaveFor).mockClear();
    answer(fetchMock, {
      "GET /portal/overview": owing,
      "GET /business": business,
      "DELETE /portal/sessions/current": () => json({ error: "internal error", code: "internal_error" }, 500),
    });
    await open("/", viewed);
    await wrapper!.get(".bc-imp button").trigger("click");
    await flushPromises();
    expect(leaveFor).toHaveBeenCalledWith("/admin/customers/harbor-pine-dental");
  });

  it("stops viewing from Sign out too", async () => {
    const router = await open("/account", viewed);
    await wrapper!.get(".bc-acct-menu button.dropdown-item").trigger("click");
    await flushPromises();
    expect(asked(fetchMock)).toContain("DELETE /portal/sessions/current");
    expect(leaveFor).toHaveBeenCalledWith("/admin/customers/harbor-pine-dental");
    expect(router.currentRoute.value.name).toBe("portal-account");
  });

  it("goes back to admin when the server ends the view, rather than to the portal's sign-in", async () => {
    const router = await open("/invoices", viewed);
    usePortalSessionStore().forget(true);
    await flushPromises();
    expect(leaveFor).toHaveBeenCalledWith("/admin/customers/harbor-pine-dental");
    expect(router.currentRoute.value.fullPath).toBe("/invoices");
    expect(usePortalAccountStore().overview).toBeNull();
  });
});
