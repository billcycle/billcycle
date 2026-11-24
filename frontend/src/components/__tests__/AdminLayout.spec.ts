// SPDX-License-Identifier: Apache-2.0
import { flushPromises, mount, type VueWrapper } from "@vue/test-utils";
import { afterEach, beforeEach, describe, expect, it, vi } from "vitest";
import { defineComponent, type Component } from "vue";
import { createMemoryHistory, createRouter, type Router } from "vue-router";

import { json, sam } from "@/__tests__/staff";
import AdminLayout from "@/components/AdminLayout.vue";
import { useAdminSessionStore, type Staff } from "@/stores/adminSession";
import { useBusinessStore } from "@/stores/business";
import { useTitleStore } from "@/stores/title";

const fetchMock = vi.fn<typeof fetch>();
beforeEach(() => {
  vi.stubGlobal("fetch", fetchMock);
  fetchMock.mockImplementation(() => Promise.resolve(json({ name: "", email: "", phone: "", version: "" })));
});
let wrapper: VueWrapper | null = null;
afterEach(() => {
  wrapper?.unmount();
  wrapper = null;
  fetchMock.mockReset();
  vi.unstubAllGlobals();
  vi.restoreAllMocks();
});

const editor: Staff = { ...sam, permissions: ["customers.read", "customers.edit", "records.read", "settings.read"] };
const biller: Staff = { ...editor, role: "billing", permissions: [...editor.permissions, "documents.write"] };
const viewer: Staff = { ...sam, role: "viewer", permissions: ["customers.read", "records.read"] };
const staff: Staff = { ...sam, role: "staff", permissions: ["customers.read", "customers.edit"] };

const Page = { template: "<p>page</p>" };

// A search box that says whether it is open, and closes when its button is pressed, as the real one does on Escape.
const Search = defineComponent({
  props: { open: { type: Boolean, required: true } },
  emits: ["update:open"],
  template: `<button v-if="open" type="button" class="stub-search" @click="$emit('update:open', false)">close</button>`,
});

async function open(at: string, me: Staff, search?: Component): Promise<Router> {
  useAdminSessionStore().me = me;
  const router = createRouter({
    history: createMemoryHistory(),
    routes: [
      { path: "/sign-in", name: "admin-sign-in", component: Page },
      {
        path: "/",
        component: AdminLayout,
        props: search ? { search } : {},
        children: [
          { path: "", name: "admin-home", component: Page, meta: { title: "home.title" } },
          { path: "profile", name: "admin-profile", component: Page, meta: { title: "profile.title" } },
          { path: "reports/:report", name: "admin-reports", component: Page, meta: { title: "reports.title" } },
          { path: "emails", name: "admin-emails", component: Page, meta: { title: "emails.title" } },
          {
            path: "payment-events/:event?",
            name: "admin-payment-events",
            component: Page,
            meta: { title: "paymentEvents.title" },
          },
          { path: "activity", name: "admin-activity", component: Page, meta: { title: "activity.title" } },
          { path: "settings", name: "admin-settings", component: Page, meta: { title: "settings.title" } },
          { path: "customers", name: "admin-customers", component: Page, meta: { title: "customers.title" } },
          { path: "projects", name: "admin-projects", component: Page, meta: { title: "projects.title" } },
          { path: "projects/:id", name: "admin-project", component: Page, meta: { title: "projects.title" } },
          { path: "time", name: "admin-time", component: Page, meta: { title: "time.title" } },
          { path: "products", name: "admin-products", component: Page, meta: { title: "products.title" } },
          { path: "products/:slug", name: "admin-product", component: Page, meta: { title: "products.title" } },
          { path: "invoices", name: "admin-invoices", component: Page, meta: { title: "invoices.title" } },
          {
            path: "subscriptions",
            name: "admin-subscriptions",
            component: Page,
            meta: { title: "subscriptions.title" },
          },
          {
            path: "subscriptions/new",
            name: "admin-subscription-new",
            component: Page,
            meta: { title: "subscriptions.newTitle" },
          },
          {
            path: "subscriptions/:id",
            name: "admin-subscription",
            component: Page,
            meta: { title: "subscriptions.title" },
          },
          { path: "quotes", name: "admin-quotes", component: Page, meta: { title: "quotes.title" } },
          {
            path: "credit-notes",
            name: "admin-credit-notes",
            component: Page,
            meta: { title: "creditNotes.title" },
          },
          {
            path: "credit-notes/new",
            name: "admin-credit-note-new",
            component: Page,
            meta: { title: "creditNotes.new" },
          },
          {
            path: "credit-notes/:number",
            name: "admin-credit-note",
            component: Page,
            meta: { title: "creditNotes.title" },
          },
          { path: "payments", name: "admin-payments", component: Page, meta: { title: "payments.title" } },
          {
            path: "payments/new",
            name: "admin-payment-new",
            component: Page,
            meta: { title: "payments.new.title" },
          },
          { path: "payments/:number", name: "admin-payment", component: Page, meta: { title: "payments.title" } },
          { path: "invoices/new", name: "admin-invoice-new", component: Page, meta: { title: "invoices.newTitle" } },
          { path: "quotes/new", name: "admin-quote-new", component: Page, meta: { title: "quotes.new" } },
          {
            path: "invoices/drafts/:id",
            name: "admin-invoice-draft",
            component: Page,
            meta: { title: "invoices.draftTitle" },
          },
          {
            path: "customers/new",
            name: "admin-customer-new",
            component: Page,
            meta: { title: "customers.new", crumbs: [{ title: "customers.title", name: "admin-customers" }] },
          },
          {
            path: "customers/:slug",
            name: "admin-customer",
            component: Page,
            meta: { title: "customers.title", crumbs: [{ title: "customers.title", name: "admin-customers" }] },
          },
          {
            path: "customers/:slug/edit",
            name: "admin-customer-edit",
            component: Page,
            meta: { title: "customers.title", crumbs: [{ title: "customers.title", name: "admin-customers" }] },
          },
        ],
      },
    ],
  });
  await router.push(at);
  // The notices follow the page, as in App.vue: what Bootstrap puts on the page for an open panel goes after them.
  const App = { template: `<RouterView /><div class="bc-toasts"></div>` };
  wrapper = mount(App, { global: { plugins: [router] }, attachTo: document.body });
  await flushPromises();
  return router;
}

const crumbs = () => wrapper!.findAll(".bc-top .breadcrumb-item").map((li) => li.text());

describe("admin's bar", () => {
  it("ends with the page's title under its route's places", async () => {
    await open("/customers/new", editor);
    expect(crumbs()).toEqual(["Customers", "New customer"]);
    expect(wrapper!.find(".bc-top .breadcrumb-item a").attributes("href")).toBe("/customers");
    expect(wrapper!.find(".bc-top .breadcrumb-item.active").attributes("aria-current")).toBe("page");
  });

  it("puts the places a page names between its route's and its own", async () => {
    await open("/customers/harbor-pine-dental/edit", editor);
    const titles = useTitleStore();
    titles.setTrail([
      { words: "Harbor & Pine Dental", to: { name: "admin-customer", params: { slug: "harbor-pine-dental" } } },
    ]);
    titles.setCrumb("Edit");
    await flushPromises();
    expect(crumbs()).toEqual(["Customers", "Harbor & Pine Dental", "Edit"]);
    expect(wrapper!.findAll(".bc-top .breadcrumb-item a").map((a) => a.attributes("href"))).toEqual([
      "/customers",
      "/customers/harbor-pine-dental",
    ]);
  });

  it("has a New menu with what the person may make, which a key follows while it is open", async () => {
    const router = await open("/", editor);
    const button = wrapper!.find(".bc-top .btn-primary");
    expect(button.text()).toBe("New");
    expect(button.find(".bc-new-label").exists()).toBe(true);
    expect(button.attributes("aria-label")).toBe("New");
    expect(button.element.parentElement!.classList).toContain("ms-auto");
    const menu = wrapper!.find(".bc-new-menu");
    expect(menu.find(".dropdown-header").text()).toBe("Create");
    const item = menu.find("a.dropdown-item");
    expect(item.text()).toBe("CustomerC");
    expect(item.attributes("href")).toBe("/customers/new");
    expect(item.find(".bc-kbd").attributes("aria-hidden")).toBe("true");

    expect(menu.findAll("a.dropdown-item")).toHaveLength(1);

    // Closed, a key does nothing.
    await button.trigger("keydown", { key: "c" });
    await flushPromises();
    expect(router.currentRoute.value.name).toBe("admin-home");

    await button.trigger("click");
    expect(button.attributes("aria-expanded")).toBe("true");
    await button.trigger("keydown", { key: "c", ctrlKey: true });
    await button.trigger("keydown", { key: "x" });
    await flushPromises();
    expect(router.currentRoute.value.name).toBe("admin-home");
    await menu.trigger("keydown", { key: "C" });
    await flushPromises();
    expect(router.currentRoute.value.name).toBe("admin-customer-new");
    expect(button.attributes("aria-expanded")).toBe("false");
  });

  it("has Invoice and Quote first in the New menu for the roles that write invoices, which I and Q make", async () => {
    const router = await open("/", biller);
    const button = wrapper!.find(".bc-top .btn-primary");
    const items = wrapper!.findAll(".bc-new-menu a.dropdown-item");
    expect(items.map((a) => a.text())).toEqual(["InvoiceI", "QuoteQ", "CustomerC"]);
    expect(items[0]!.attributes("href")).toBe("/invoices/new");
    expect(items[0]!.find(".bi-receipt").exists()).toBe(true);
    expect(items[1]!.attributes("href")).toBe("/quotes/new");
    expect(items[1]!.find(".bi-file-earmark-text").exists()).toBe(true);
    await button.trigger("click");
    await button.trigger("keydown", { key: "i" });
    await flushPromises();
    expect(router.currentRoute.value.name).toBe("admin-invoice-new");
    await button.trigger("click");
    await button.trigger("keydown", { key: "q" });
    await flushPromises();
    expect(router.currentRoute.value.name).toBe("admin-quote-new");
  });

  it("has Subscription after Invoice in the New menu for the roles that send invoices, which S makes", async () => {
    const router = await open("/", { ...biller, permissions: [...biller.permissions, "invoices.send"] });
    const button = wrapper!.find(".bc-top .btn-primary");
    const items = wrapper!.findAll(".bc-new-menu a.dropdown-item");
    expect(items.map((a) => a.text())).toEqual(["InvoiceI", "QuoteQ", "SubscriptionS", "CustomerC"]);
    expect(items[2]!.attributes("href")).toBe("/subscriptions/new");
    expect(items[2]!.find(".bi-arrow-repeat").exists()).toBe(true);
    await button.trigger("click");
    await button.trigger("keydown", { key: "s" });
    await flushPromises();
    expect(router.currentRoute.value.name).toBe("admin-subscription-new");
  });

  it("has Payment under a rule in the New menu for the roles that record payments, which P makes", async () => {
    const router = await open("/", { ...biller, permissions: [...biller.permissions, "payments.record"] });
    const button = wrapper!.find(".bc-top .btn-primary");
    const menu = wrapper!.get(".bc-new-menu");
    const items = menu.findAll("a.dropdown-item");
    expect(items.map((a) => a.text())).toEqual(["InvoiceI", "QuoteQ", "CustomerC", "PaymentP"]);
    expect(items[3]!.attributes("href")).toBe("/payments/new");
    expect(items[3]!.find(".bi-cash-coin").exists()).toBe(true);
    // The rule sits between what is written and what is recorded, and only there.
    const lis = menu.findAll(":scope > li");
    expect(lis.map((li) => (li.find(".dropdown-divider").exists() ? "-" : li.text()))).toEqual([
      "Create",
      "InvoiceI",
      "QuoteQ",
      "CustomerC",
      "-",
      "PaymentP",
    ]);
    await button.trigger("click");
    await button.trigger("keydown", { key: "p" });
    await flushPromises();
    expect(router.currentRoute.value.name).toBe("admin-payment-new");
  });

  it("has Credit note under the rule, before Payment, for the roles that void invoices, which no key makes", async () => {
    const router = await open("/", {
      ...biller,
      permissions: [...biller.permissions, "invoices.void", "payments.record"],
    });
    const button = wrapper!.find(".bc-top .btn-primary");
    const menu = wrapper!.get(".bc-new-menu");
    const items = menu.findAll("a.dropdown-item");
    expect(items.map((a) => a.text())).toEqual(["InvoiceI", "QuoteQ", "CustomerC", "Credit note", "PaymentP"]);
    expect(items[3]!.attributes("href")).toBe("/credit-notes/new");
    expect(items[3]!.find(".bi-file-earmark-minus").exists()).toBe(true);
    expect(items[3]!.find(".bc-kbd").exists()).toBe(false);
    const lis = menu.findAll(":scope > li");
    expect(lis.map((li) => (li.find(".dropdown-divider").exists() ? "-" : li.text()))).toEqual([
      "Create",
      "InvoiceI",
      "QuoteQ",
      "CustomerC",
      "-",
      "Credit note",
      "PaymentP",
    ]);
    // Open, the menu follows the keys it shows, and a key it does not show makes nothing.
    await button.trigger("click");
    await button.trigger("keydown", { key: "n" });
    await flushPromises();
    expect(router.currentRoute.value.name).toBe("admin-home");
    await items[3]!.trigger("click");
    await flushPromises();
    expect(router.currentRoute.value.name).toBe("admin-credit-note-new");
  });

  it("has Time entry last under the rule for the roles that log time, which no key makes", async () => {
    const router = await open("/", {
      ...biller,
      permissions: [...biller.permissions, "invoices.void", "payments.record", "time.log"],
    });
    const button = wrapper!.find(".bc-top .btn-primary");
    const menu = wrapper!.get(".bc-new-menu");
    const items = menu.findAll("a.dropdown-item");
    expect(items.map((a) => a.text())).toEqual([
      "InvoiceI",
      "QuoteQ",
      "CustomerC",
      "Credit note",
      "PaymentP",
      "Time entry",
    ]);
    // It opens Time with its window open.
    expect(items[5]!.attributes("href")).toBe("/time?add=1");
    expect(items[5]!.find(".bi-stopwatch").exists()).toBe(true);
    expect(items[5]!.find(".bc-kbd").exists()).toBe(false);
    await button.trigger("click");
    await button.trigger("keydown", { key: "t" });
    await flushPromises();
    expect(router.currentRoute.value.name).toBe("admin-home");
    await items[5]!.trigger("click");
    await flushPromises();
    expect(router.currentRoute.value.fullPath).toBe("/time?add=1");
  });

  it("puts the rule over Time entry for Staff, who log time and record nothing", async () => {
    await open("/", { ...staff, permissions: [...staff.permissions, "documents.write", "time.log"] });
    const lis = wrapper!.get(".bc-new-menu").findAll(":scope > li");
    expect(lis.map((li) => (li.find(".dropdown-divider").exists() ? "-" : li.text()))).toEqual([
      "Create",
      "InvoiceI",
      "QuoteQ",
      "CustomerC",
      "-",
      "Time entry",
    ]);
  });

  it("puts the rule over Credit note when nothing recorded follows it", async () => {
    await open("/", { ...biller, permissions: [...biller.permissions, "invoices.void"] });
    const lis = wrapper!.get(".bc-new-menu").findAll(":scope > li");
    expect(lis.map((li) => (li.find(".dropdown-divider").exists() ? "-" : li.text()))).toEqual([
      "Create",
      "InvoiceI",
      "QuoteQ",
      "CustomerC",
      "-",
      "Credit note",
    ]);
  });

  it("has no rule over Payment when it is all the New menu has", async () => {
    await open("/", { ...viewer, role: "billing", permissions: ["customers.read", "payments.record"] });
    const menu = wrapper!.get(".bc-new-menu");
    expect(menu.findAll("a.dropdown-item").map((a) => a.text())).toEqual(["PaymentP"]);
    expect(menu.find(".dropdown-divider").exists()).toBe(false);
  });

  it("has only Invoice and Quote in the New menu for a role that writes invoices but adds no customers", async () => {
    await open("/", { ...viewer, role: "billing", permissions: ["customers.read", "documents.write"] });
    expect(wrapper!.findAll(".bc-new-menu a.dropdown-item").map((a) => a.text())).toEqual(["InvoiceI", "QuoteQ"]);
  });

  it("has no New menu for a role that may make nothing, and the account pill moves over", async () => {
    await open("/", viewer);
    expect(wrapper!.find(".bc-new-menu").exists()).toBe(false);
    expect(wrapper!.find(".bc-acct").element.parentElement!.classList).toContain("ms-auto");
  });

  it("has the search field for every role that may see customers, which opens the box, and New moves over", async () => {
    await open("/", editor, Search);
    const field = wrapper!.get(".bc-top .bc-search");
    expect(field.element.tagName).toBe("BUTTON");
    expect(field.text()).toBe("Search customers, invoices, quotes…Ctrl K");
    expect(field.attributes("aria-keyshortcuts")).toBe("Control+K");
    expect(field.get("kbd").attributes("aria-hidden")).toBe("true");
    const icon = wrapper!.get(".bc-top .bc-search-ic");
    expect(icon.attributes()).toMatchObject({ "aria-label": "Search", "aria-keyshortcuts": "Control+K" });
    expect(wrapper!.get(".bc-top .btn-primary").element.parentElement!.classList).not.toContain("ms-auto");
    expect(wrapper!.get(".bc-acct").element.parentElement!.classList).not.toContain("ms-auto");

    expect(document.querySelector(".stub-search")).toBeNull();
    await field.trigger("click");
    expect(document.querySelector(".stub-search")).not.toBeNull();
    await wrapper!.get(".stub-search").trigger("click");
    expect(document.querySelector(".stub-search")).toBeNull();
    await icon.trigger("click");
    expect(document.querySelector(".stub-search")).not.toBeNull();
  });

  it("keeps the account pill where it is beside the field for a role that may make nothing", async () => {
    await open("/", viewer, Search);
    expect(wrapper!.find(".bc-search").exists()).toBe(true);
    expect(wrapper!.get(".bc-acct").element.parentElement!.classList).not.toContain("ms-auto");
  });

  it("shows the keys as Apple's keyboards have them", async () => {
    vi.spyOn(navigator, "userAgent", "get").mockReturnValue("Mozilla/5.0 (Macintosh; Intel Mac OS X 15_2)");
    await open("/", viewer, Search);
    expect(wrapper!.get(".bc-search kbd").text()).toBe("⌘K");
    expect(wrapper!.get(".bc-search").attributes("aria-keyshortcuts")).toBe("Meta+K");
  });

  it("opens the box on ⌘K or Ctrl K from anywhere, and on / from anywhere but a field", async () => {
    await open("/", viewer, Search);
    const shown = () => document.querySelector(".stub-search") !== null;
    const close = async () => {
      await wrapper!.get(".stub-search").trigger("click");
      expect(shown()).toBe(false);
    };
    const press = async (init: KeyboardEventInit, target: EventTarget = document.body) => {
      const event = new KeyboardEvent("keydown", { bubbles: true, cancelable: true, ...init });
      target.dispatchEvent(event);
      await flushPromises();
      return event;
    };
    const typing = document.createElement("input");
    document.body.append(typing);

    expect((await press({ key: "k", ctrlKey: true })).defaultPrevented).toBe(true);
    expect(shown()).toBe(true);
    await close();
    await press({ key: "K", metaKey: true }, typing);
    expect(shown()).toBe(true);
    await close();
    await press({ key: "/" });
    expect(shown()).toBe(true);
    await close();
    // With a drawing focused, or nothing, the key is not an element of the page's own.
    await press({ key: "/" }, window);
    expect(shown()).toBe(true);
    await close();

    for (const [init, target] of [
      [{ key: "/" }, typing],
      [{ key: "k" }, document.body],
      [{ key: "k", ctrlKey: true, shiftKey: true }, document.body],
      [{ key: "k", ctrlKey: true, altKey: true }, document.body],
      [{ key: "/", ctrlKey: true }, document.body],
      [{ key: "k", ctrlKey: true, isComposing: true }, document.body],
    ] as [KeyboardEventInit, EventTarget][]) {
      expect((await press(init, target)).defaultPrevented, JSON.stringify(init)).toBe(false);
      expect(shown(), JSON.stringify(init)).toBe(false);
    }

    const editable = document.createElement("div");
    editable.contentEditable = "true";
    Object.defineProperty(editable, "isContentEditable", { value: true });
    document.body.append(editable);
    await press({ key: "/" }, editable);
    expect(shown()).toBe(false);

    const taken = new KeyboardEvent("keydown", { key: "k", ctrlKey: true, bubbles: true, cancelable: true });
    taken.preventDefault();
    document.body.dispatchEvent(taken);
    await flushPromises();
    expect(shown()).toBe(false);

    const other = document.createElement("div");
    other.className = "modal show";
    document.body.append(other);
    await press({ key: "k", ctrlKey: true });
    expect(shown()).toBe(false);
    other.remove();
    typing.remove();
    editable.remove();
  });

  it("has no field, and no keys, for a role that may see no customers, or with no box to open", async () => {
    await open("/", { ...sam, permissions: [] }, Search);
    expect(wrapper!.find(".bc-search").exists()).toBe(false);
    expect(wrapper!.find(".bc-search-ic").exists()).toBe(false);
    window.dispatchEvent(new KeyboardEvent("keydown", { key: "k", ctrlKey: true }));
    await flushPromises();
    expect(document.querySelector(".stub-search")).toBeNull();
    wrapper!.unmount();
    wrapper = null;
    await open("/", viewer);
    expect(wrapper!.find(".bc-search").exists()).toBe(false);
  });

  it("opens the portal from the account menu, after Your profile, in a tab of its own", async () => {
    await open("/", { ...sam, permissions: [] });
    const items = wrapper!.findAll(".bc-acct-menu .dropdown-item");
    expect(items.map((i) => i.find(".flex-grow-1").text())).toEqual(["Your profile", "Open the portal", "Sign out"]);
    const portal = items[1]!;
    expect(portal.attributes()).toMatchObject({ href: "/", target: "_blank", rel: "noopener" });
    expect(portal.find(".bi-box-arrow-up-right").exists()).toBe(true);
    expect(portal.find(".visually-hidden").text()).toBe("(opens in a new tab)");
  });

  it("opens the rail as a panel from its menu button, which a phone has in the rail's place", async () => {
    await open("/", editor);
    const panel = wrapper!.get(".offcanvas");
    expect(panel.classes("show")).toBe(false);
    const menu = wrapper!.get(".bc-menu-btn");
    expect(menu.attributes("aria-label")).toBe("Menu");
    await menu.trigger("click");
    expect(panel.classes("show") || panel.classes("showing")).toBe(true);
    expect(panel.findAll(".bc-rail-link").map((a) => a.text())).toContain("Customers");
  });
});

describe("the page in admin's frame", () => {
  it("is drawn anew for each thing its address names, and the frame stays as it is", async () => {
    const router = await open("/invoices/drafts/7", editor);
    const [page, rail] = [wrapper!.get("main#main p").element, wrapper!.get(".bc-rail").element];
    await router.push("/invoices/drafts/8");
    await flushPromises();
    expect(wrapper!.get("main#main p").element).not.toBe(page);
    expect(wrapper!.get(".bc-rail").element).toBe(rail);
  });
});

describe("leaving admin", () => {
  const signOut = () =>
    wrapper!
      .findAll(".bc-acct-menu .dropdown-item")
      .find((i) => i.text() === "Sign out")!
      .trigger("click");

  it.each([
    ["once signed out", () => Promise.resolve(new Response(null, { status: 204 }))],
    ["though the server could not be told", () => Promise.reject(new TypeError("Failed to fetch"))],
  ])("goes to the sign-in page %s, to start afresh there", async (_, reply) => {
    const router = await open("/customers", editor);
    fetchMock.mockImplementation(reply);
    await signOut();
    await flushPromises();
    const [path, init] = fetchMock.mock.calls.at(-1)!;
    expect([init!.method, path]).toEqual(["DELETE", "/api/v1/admin/sessions/current"]);
    expect(router.currentRoute.value.fullPath).toBe("/sign-in");
    expect(wrapper!.find(".bc-admin").exists()).toBe(false);
  });

  // On a phone, the page a link in the rail's panel opens is often the one that finds the session ended, with the panel
  // still closing, on a timer of Bootstrap's own.
  it.each([
    ["still closing", async (router: Router) => router.push("/customers")],
    ["still opening", () => Promise.resolve()],
    ["open", () => Promise.resolve(void vi.advanceTimersByTime(400))],
  ])("lets the sign-in page scroll though the rail's panel was %s", async (how, then) => {
    vi.useFakeTimers({ toFake: ["setTimeout", "clearTimeout"] });
    try {
      const router = await open("/", editor);
      await wrapper!.get(".bc-menu-btn").trigger("click");
      if (how === "still closing") {
        vi.advanceTimersByTime(400);
      }
      await then(router);
      expect(document.body.style.overflow).toBe("hidden");
      useAdminSessionStore().forget(true);
      await flushPromises();
      expect(router.currentRoute.value.name).toBe("admin-sign-in");
      expect(() => vi.advanceTimersByTime(400)).not.toThrow();
      expect(document.body.style.overflow).toBe("");
      expect(document.querySelectorAll(".offcanvas-backdrop")).toHaveLength(0);
    } finally {
      vi.useRealTimers();
    }
  });

  it("goes to the sign-in page when the server ended the session, to come back to this one", async () => {
    const router = await open("/customers", editor);
    useAdminSessionStore().forget(true);
    await flushPromises();
    expect(router.currentRoute.value.fullPath).toBe("/sign-in?next=/customers");
  });
});

// The rail beside the page; the same rail is the panel the menu button opens on a phone.
describe("admin's rail", () => {
  const link = (words: string) => wrapper!.findAll(".bc-admin-rail .bc-rail-link").find((a) => a.text() === words);

  it("has Customers under Billing for every role that may see customers, marked anywhere under it", async () => {
    const router = await open("/customers/harbor-pine-dental/edit", editor);
    expect(wrapper!.findAll(".bc-admin-rail .bc-rail-group").map((g) => g.text())).toEqual([
      "Billing",
      "Work",
      "Records",
    ]);
    expect(link("Customers")!.attributes("href")).toBe("/customers");
    expect(link("Customers")!.attributes("aria-current")).toBe("page");
    await router.push("/customers");
    await flushPromises();
    expect(link("Customers")!.attributes("aria-current")).toBe("page");
    await router.push("/");
    await flushPromises();
    expect(link("Customers")!.attributes("aria-current")).toBeUndefined();
  });

  it("has Invoices after Customers for every role that may see customers, marked with a draft open", async () => {
    const router = await open("/invoices/drafts/4", viewer);
    const billing = wrapper!.findAll(".bc-admin-rail .bc-rail-link").map((a) => a.text());
    expect(billing.slice(1, 7)).toEqual([
      "Customers",
      "Quotes",
      "Invoices",
      "Subscriptions",
      "Credit notes",
      "Payments",
    ]);
    expect(link("Invoices")!.attributes("href")).toBe("/invoices");
    expect(link("Invoices")!.find(".bi-receipt").exists()).toBe(true);
    expect(link("Invoices")!.attributes("aria-current")).toBe("page");
    await router.push("/invoices");
    await flushPromises();
    expect(link("Invoices")!.attributes("aria-current")).toBe("page");
    await router.push("/customers");
    await flushPromises();
    expect(link("Invoices")!.attributes("aria-current")).toBeUndefined();
  });

  it("has Quotes between Customers and Invoices for every role that may see customers, marked on its page", async () => {
    const router = await open("/quotes", viewer);
    expect(link("Quotes")!.attributes("href")).toBe("/quotes");
    expect(link("Quotes")!.find(".bi-file-earmark-text").exists()).toBe(true);
    expect(link("Quotes")!.attributes("aria-current")).toBe("page");
    await router.push("/customers");
    await flushPromises();
    expect(link("Quotes")!.attributes("aria-current")).toBeUndefined();
  });

  it("has Subscriptions after Invoices for every role that may see customers, marked with one open", async () => {
    const router = await open("/subscriptions/7", viewer);
    expect(link("Subscriptions")!.attributes("href")).toBe("/subscriptions");
    expect(link("Subscriptions")!.find(".bi-arrow-repeat").exists()).toBe(true);
    expect(link("Subscriptions")!.attributes("aria-current")).toBe("page");
    expect(link("Invoices")!.attributes("aria-current")).toBeUndefined();
    await router.push("/subscriptions/new");
    await flushPromises();
    expect(link("Subscriptions")!.attributes("aria-current")).toBe("page");
    await router.push("/invoices");
    await flushPromises();
    expect(link("Subscriptions")!.attributes("aria-current")).toBeUndefined();
  });

  it("has Payments after Subscriptions for every role that may see customers, marked with a payment open", async () => {
    const router = await open("/payments/PAY-2026-0001", viewer);
    expect(link("Payments")!.attributes("href")).toBe("/payments");
    expect(link("Payments")!.find(".bi-credit-card").exists()).toBe(true);
    expect(link("Payments")!.attributes("aria-current")).toBe("page");
    expect(link("Invoices")!.attributes("aria-current")).toBeUndefined();
    await router.push("/payments/new");
    await flushPromises();
    expect(link("Payments")!.attributes("aria-current")).toBe("page");
    await router.push("/invoices");
    await flushPromises();
    expect(link("Payments")!.attributes("aria-current")).toBeUndefined();
  });

  it("has Credit notes between Subscriptions and Payments for every role that may see customers, marked with one open", async () => {
    const router = await open("/credit-notes/CN-2026-0001", viewer);
    const links = wrapper!.findAll(".bc-admin-rail .bc-rail-link").map((a) => a.text());
    expect(links.slice(links.indexOf("Subscriptions"), links.indexOf("Payments") + 1)).toEqual([
      "Subscriptions",
      "Credit notes",
      "Payments",
    ]);
    expect(link("Credit notes")!.attributes("href")).toBe("/credit-notes");
    expect(link("Credit notes")!.find(".bi-file-earmark-minus").exists()).toBe(true);
    expect(link("Credit notes")!.attributes("aria-current")).toBe("page");
    await router.push("/credit-notes/new");
    await flushPromises();
    expect(link("Credit notes")!.attributes("aria-current")).toBe("page");
    await router.push("/payments");
    await flushPromises();
    expect(link("Credit notes")!.attributes("aria-current")).toBeUndefined();
  });

  it("has Projects first under Work for every role that may see customers, marked with a project open", async () => {
    const router = await open("/projects/4", viewer);
    const links = wrapper!.findAll(".bc-admin-rail .bc-rail-link").map((a) => a.text());
    expect(links.slice(links.indexOf("Payments"), links.indexOf("Products") + 1)).toEqual([
      "Payments",
      "Projects",
      "Products",
    ]);
    expect(link("Projects")!.attributes("href")).toBe("/projects");
    expect(link("Projects")!.find(".bi-kanban").exists()).toBe(true);
    expect(link("Projects")!.attributes("aria-current")).toBe("page");
    expect(link("Products")!.attributes("aria-current")).toBeUndefined();
    await router.push("/products");
    await flushPromises();
    expect(link("Projects")!.attributes("aria-current")).toBeUndefined();
  });

  it("has Time between Projects and Products for the roles that log time, marked anywhere on it", async () => {
    const router = await open("/time?day=2026-12-03", { ...staff, permissions: [...staff.permissions, "time.log"] });
    const links = wrapper!.findAll(".bc-admin-rail .bc-rail-link").map((a) => a.text());
    expect(links.slice(links.indexOf("Projects"), links.indexOf("Products") + 1)).toEqual([
      "Projects",
      "Time",
      "Products",
    ]);
    expect(link("Time")!.attributes("href")).toBe("/time");
    expect(link("Time")!.find(".bi-stopwatch").exists()).toBe(true);
    expect(link("Time")!.attributes("aria-current")).toBe("page");
    expect(link("Projects")!.attributes("aria-current")).toBeUndefined();
    await router.push("/projects");
    await flushPromises();
    expect(link("Time")!.attributes("aria-current")).toBeUndefined();
  });

  it("has no Time for a role that logs no time", async () => {
    await open("/projects", viewer);
    expect(link("Projects")).toBeDefined();
    expect(link("Time")).toBeUndefined();
  });

  it("has Products under Work for every role that may see customers, marked with a product open", async () => {
    const router = await open("/products/web-care", viewer);
    expect(link("Products")!.attributes("href")).toBe("/products");
    expect(link("Products")!.find(".bi-box-seam").exists()).toBe(true);
    expect(link("Products")!.attributes("aria-current")).toBe("page");
    expect(link("Customers")!.attributes("aria-current")).toBeUndefined();
    await router.push("/customers");
    await flushPromises();
    expect(link("Products")!.attributes("aria-current")).toBeUndefined();
  });

  it("has Reports, Emails, Payment events and Activity under Records for the roles that may see records, each marked on its page", async () => {
    const router = await open("/activity", viewer);
    const records = wrapper!.findAll(".bc-admin-rail nav .bc-rail-link").map((a) => a.text());
    expect(records.slice(-4)).toEqual(["Reports", "Emails", "Payment events", "Activity"]);
    expect(link("Reports")!.attributes("href")).toBe("/reports/revenue");
    expect(link("Reports")!.find(".bi-bar-chart-line").exists()).toBe(true);
    expect(link("Reports")!.attributes("aria-current")).toBeUndefined();
    expect(link("Activity")!.attributes("href")).toBe("/activity");
    expect(link("Activity")!.attributes("aria-current")).toBe("page");
    expect(link("Activity")!.find(".bi-clock-history").exists()).toBe(true);
    expect(link("Emails")!.attributes("aria-current")).toBeUndefined();
    expect(link("Payment events")!.attributes("href")).toBe("/payment-events");
    expect(link("Payment events")!.find(".bi-lightning-charge").exists()).toBe(true);
    await router.push("/emails");
    await flushPromises();
    expect(link("Emails")!.attributes("aria-current")).toBe("page");
    expect(link("Activity")!.attributes("aria-current")).toBeUndefined();
    // An event opened beside the list is still on Payment events.
    await router.push("/payment-events/evt_1QdXr2Ke8bT4Lw2e");
    await flushPromises();
    expect(link("Payment events")!.attributes("aria-current")).toBe("page");
    expect(link("Emails")!.attributes("aria-current")).toBeUndefined();
    // Every report is on Reports.
    await router.push("/reports/aging?currency=cad");
    await flushPromises();
    expect(link("Reports")!.attributes("aria-current")).toBe("page");
    expect(link("Payment events")!.attributes("aria-current")).toBeUndefined();
  });

  it("has Billing and Work without Records for Staff", async () => {
    await open("/", staff);
    expect(wrapper!.findAll(".bc-admin-rail .bc-rail-group").map((g) => g.text())).toEqual(["Billing", "Work"]);
    expect(link("Activity")).toBeUndefined();
  });

  it("counts beside Invoices how many are overdue, in red, asked for once for a role that may see them", async () => {
    const overdueAsked = () => fetchMock.mock.calls.filter(([u]) => String(u).endsWith("/admin/invoices/overdue"));
    fetchMock.mockImplementation((input) =>
      Promise.resolve(
        String(input).endsWith("/admin/invoices/overdue")
          ? json({ count: 2 })
          : json({ name: "", email: "", phone: "", version: "" }),
      ),
    );
    await open("/", viewer);
    expect(overdueAsked()).toHaveLength(1);
    // Both rails, the one down the side and the one a phone opens, say it.
    const counts = wrapper!.findAll('a.bc-rail-link[href="/invoices"]').map((a) => a.get(".bc-count"));
    expect(counts).toHaveLength(2);
    expect(document.body.querySelectorAll('a.bc-rail-link[href="/invoices"] .bc-count')).toHaveLength(2);
    const count = counts[0]!;
    expect(count.classes()).toContain("danger");
    expect(count.attributes("title")).toBe("2 overdue");
    expect(count.get('[aria-hidden="true"]').text()).toBe("2");
    expect(count.get(".visually-hidden").text()).toBe("2 overdue");
  });

  it("counts beside Subscriptions how many autopay is failing for, in the warning colour", async () => {
    fetchMock.mockImplementation((input) =>
      Promise.resolve(
        String(input).endsWith("/admin/subscriptions/failing")
          ? json({ count: 1 })
          : json({ name: "", email: "", phone: "", version: "" }),
      ),
    );
    await open("/", viewer);
    const count = wrapper!.get('a.bc-rail-link[href="/subscriptions"] .bc-count');
    expect(count.classes()).toContain("warn");
    expect(count.attributes("title")).toBe("Autopay failing for 1");
    expect(count.get('[aria-hidden="true"]').text()).toBe("1");
  });

  it("counts beside Quotes how many wait on customers, in the plain count's colour", async () => {
    fetchMock.mockImplementation((input) =>
      Promise.resolve(
        String(input).endsWith("/admin/quotes/waiting")
          ? json({ count: 3 })
          : json({ name: "", email: "", phone: "", version: "" }),
      ),
    );
    await open("/", viewer);
    const count = wrapper!.get('a.bc-rail-link[href="/quotes"] .bc-count');
    expect(count.classes()).toEqual(["bc-count"]);
    expect(count.attributes("title")).toBe("3 waiting");
    expect(count.get('[aria-hidden="true"]').text()).toBe("3");
    expect(count.get(".visually-hidden").text()).toBe("3 waiting");
  });

  it("counts nothing beside Invoices while none is overdue, and asks nothing for a role that may not see them", async () => {
    fetchMock.mockImplementation((input) =>
      Promise.resolve(
        String(input).endsWith("/admin/invoices/overdue")
          ? json({ count: 0 })
          : json({ name: "", email: "", phone: "", version: "" }),
      ),
    );
    await open("/", viewer);
    expect(wrapper!.find(".bc-count").exists()).toBe(false);
    wrapper!.unmount();
    fetchMock.mockClear();
    await open("/", { ...sam, permissions: [] });
    expect(fetchMock.mock.calls.some(([u]) => String(u).endsWith("/admin/invoices/overdue"))).toBe(false);
  });

  it("counts beside Emails the failures nobody has dealt with, asked for once for a role that reads the records", async () => {
    const failedAsked = () => fetchMock.mock.calls.filter(([u]) => String(u).endsWith("/admin/emails/failed"));
    fetchMock.mockImplementation((input) => {
      const url = String(input);
      return Promise.resolve(
        url.endsWith("/admin/emails/failed")
          ? json({ count: 3 })
          : url.endsWith("/admin/invoices/overdue")
            ? json({ count: 0 })
            : json({ name: "", email: "", phone: "", version: "" }),
      );
    });
    await open("/", viewer);
    expect(failedAsked()).toHaveLength(1);
    // Both rails say it, and the count beside Invoices stays away while nothing is overdue.
    const counts = wrapper!.findAll('a.bc-rail-link[href="/emails"]').map((a) => a.get(".bc-count"));
    expect(counts).toHaveLength(2);
    const count = counts[0]!;
    expect(count.classes()).toContain("danger");
    expect(count.attributes("title")).toBe("3 not delivered");
    expect(count.get('[aria-hidden="true"]').text()).toBe("3");
    expect(count.get(".visually-hidden").text()).toBe("3 not delivered");
    expect(wrapper!.find('a.bc-rail-link[href="/invoices"] .bc-count').exists()).toBe(false);

    // Staff read no records, so the count is not asked for, and Emails is not in their rail.
    wrapper!.unmount();
    fetchMock.mockClear();
    await open("/", staff);
    expect(failedAsked()).toHaveLength(0);
  });

  it("counts beside Payment events those that failed which nobody has dealt with, asked for once with the emails'", async () => {
    const failedAsked = () => fetchMock.mock.calls.filter(([u]) => String(u).endsWith("/admin/payment-events/failed"));
    fetchMock.mockImplementation((input) => {
      const url = String(input);
      return Promise.resolve(
        url.endsWith("/admin/payment-events/failed")
          ? json({ count: 1, latest: null })
          : url.endsWith("/failed") || url.endsWith("/overdue")
            ? json({ count: 0 })
            : json({ name: "", email: "", phone: "", version: "" }),
      );
    });
    await open("/", viewer);
    expect(failedAsked()).toHaveLength(1);
    const counts = wrapper!.findAll('a.bc-rail-link[href="/payment-events"]').map((a) => a.get(".bc-count"));
    expect(counts).toHaveLength(2);
    const count = counts[0]!;
    expect(count.classes()).toContain("danger");
    expect(count.attributes("title")).toBe("1 failed");
    expect(count.get('[aria-hidden="true"]').text()).toBe("1");
    expect(count.get(".visually-hidden").text()).toBe("1 failed");
    expect(wrapper!.find('a.bc-rail-link[href="/emails"] .bc-count').exists()).toBe(false);

    // Staff read no records, so the count is not asked for, and Payment events is not in their rail.
    wrapper!.unmount();
    fetchMock.mockClear();
    await open("/", staff);
    expect(failedAsked()).toHaveLength(0);
    expect(link("Payment events")).toBeUndefined();
  });

  it("marks Settings anywhere under it", async () => {
    const router = await open("/settings", editor);
    expect(link("Settings")!.attributes("aria-current")).toBe("page");
    await router.push("/");
    await flushPromises();
    expect(link("Settings")!.attributes("aria-current")).toBeUndefined();
  });

  it("says at its foot which BillCycle this is, and whose, once the server has said", async () => {
    const business = useBusinessStore();
    business.init("/admin/business");
    await open("/", editor);
    const foot = () => wrapper!.get(".bc-admin-rail .bc-rail-foot").find("p");
    // The server named neither, as one just set up may not.
    expect(foot().text()).toBe("BillCycle");
    fetchMock.mockImplementation(() =>
      Promise.resolve(json({ name: "Fjord Works", email: "", phone: "", version: "1.0.0" })),
    );
    await business.refresh();
    await flushPromises();
    expect(foot().text()).toBe("BillCycle 1.0.0 · Fjord Works");
    business.facts = null;
    await flushPromises();
    expect(foot().exists()).toBe(false);
  });

  it("has neither for somebody who may see no customers and no records", async () => {
    await open("/", { ...sam, permissions: [] });
    expect(wrapper!.findAll(".bc-admin-rail .bc-rail-group")).toHaveLength(0);
    expect(link("Customers")).toBeUndefined();
    expect(link("Invoices")).toBeUndefined();
  });

  it("opens the portal from its foot, under Settings, for everybody, in a tab of its own", async () => {
    await open("/", editor);
    const foot = wrapper!.findAll(".bc-admin-rail .bc-rail-foot .bc-rail-link");
    expect(foot.map((a) => a.find("span").text())).toEqual(["Settings", "Open the portal"]);
    expect(foot[1]!.attributes()).toMatchObject({ href: "/", target: "_blank", rel: "noopener" });
    expect(foot[1]!.find(".visually-hidden").text()).toBe("(opens in a new tab)");
    wrapper!.unmount();
    await open("/", { ...sam, permissions: [] });
    expect(wrapper!.findAll(".bc-admin-rail .bc-rail-foot .bc-rail-link").map((a) => a.find("span").text())).toEqual([
      "Open the portal",
    ]);
  });

  it("opens the portal at its own address, from both places, when admin has another", async () => {
    document.head.innerHTML = '<meta name="billcycle-site" content="https://billing.fjord.example" />';
    await open("/", { ...sam, permissions: [] });
    const links = wrapper!.findAll(".bc-admin-rail .bc-rail-foot a, .bc-acct-menu a[target]");
    expect(links.map((a) => a.attributes("href"))).toEqual([
      "https://billing.fjord.example/",
      "https://billing.fjord.example/",
    ]);
    document.head.innerHTML = "";
  });
});
