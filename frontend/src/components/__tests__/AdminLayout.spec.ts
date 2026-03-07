// SPDX-License-Identifier: Apache-2.0
import { flushPromises, mount, type VueWrapper } from "@vue/test-utils";
import { afterEach, beforeEach, describe, expect, it, vi } from "vitest";
import { createMemoryHistory, createRouter, type Router } from "vue-router";

import { json, sam } from "@/__tests__/staff";
import AdminLayout from "@/components/AdminLayout.vue";
import { useAdminSessionStore, type Staff } from "@/stores/adminSession";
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
});

const editor: Staff = { ...sam, permissions: ["customers.read", "customers.edit", "records.read", "settings.read"] };
const biller: Staff = { ...editor, role: "billing", permissions: [...editor.permissions, "documents.write"] };
const viewer: Staff = { ...sam, role: "viewer", permissions: ["customers.read", "records.read"] };
const staff: Staff = { ...sam, role: "staff", permissions: ["customers.read", "customers.edit"] };

const Page = { template: "<p>page</p>" };
async function open(at: string, me: Staff): Promise<Router> {
  useAdminSessionStore().me = me;
  const router = createRouter({
    history: createMemoryHistory(),
    routes: [
      { path: "/sign-in", name: "admin-sign-in", component: Page },
      {
        path: "/",
        component: AdminLayout,
        children: [
          { path: "", name: "admin-home", component: Page, meta: { title: "home.title" } },
          { path: "profile", name: "admin-profile", component: Page, meta: { title: "profile.title" } },
          { path: "emails", name: "admin-emails", component: Page, meta: { title: "emails.title" } },
          { path: "activity", name: "admin-activity", component: Page, meta: { title: "activity.title" } },
          { path: "settings", name: "admin-settings", component: Page, meta: { title: "settings.title" } },
          { path: "customers", name: "admin-customers", component: Page, meta: { title: "customers.title" } },
          { path: "products", name: "admin-products", component: Page, meta: { title: "products.title" } },
          { path: "products/:slug", name: "admin-product", component: Page, meta: { title: "products.title" } },
          { path: "invoices", name: "admin-invoices", component: Page, meta: { title: "invoices.title" } },
          { path: "invoices/new", name: "admin-invoice-new", component: Page, meta: { title: "invoices.newTitle" } },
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
  wrapper = mount({ template: "<RouterView />" }, { global: { plugins: [router] }, attachTo: document.body });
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

  it("has Invoice first in the New menu for the roles that write invoices, which I makes", async () => {
    const router = await open("/", biller);
    const button = wrapper!.find(".bc-top .btn-primary");
    const items = wrapper!.findAll(".bc-new-menu a.dropdown-item");
    expect(items.map((a) => a.text())).toEqual(["InvoiceI", "CustomerC"]);
    expect(items[0]!.attributes("href")).toBe("/invoices/new");
    expect(items[0]!.find(".bi-receipt").exists()).toBe(true);
    await button.trigger("click");
    await button.trigger("keydown", { key: "i" });
    await flushPromises();
    expect(router.currentRoute.value.name).toBe("admin-invoice-new");
  });

  it("has only Invoice in the New menu for a role that writes invoices but adds no customers", async () => {
    await open("/", { ...viewer, role: "billing", permissions: ["customers.read", "documents.write"] });
    expect(wrapper!.findAll(".bc-new-menu a.dropdown-item").map((a) => a.text())).toEqual(["InvoiceI"]);
  });

  it("has no New menu for a role that may make nothing, and the account pill moves over", async () => {
    await open("/", viewer);
    expect(wrapper!.find(".bc-new-menu").exists()).toBe(false);
    expect(wrapper!.find(".bc-acct").element.parentElement!.classList).toContain("ms-auto");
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
    expect(billing.slice(1, 3)).toEqual(["Customers", "Invoices"]);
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

  it("has Emails and Activity under Records for the roles that may see records, each marked on its page", async () => {
    const router = await open("/activity", viewer);
    const records = wrapper!.findAll(".bc-admin-rail nav .bc-rail-link").map((a) => a.text());
    expect(records.slice(-2)).toEqual(["Emails", "Activity"]);
    expect(link("Activity")!.attributes("href")).toBe("/activity");
    expect(link("Activity")!.attributes("aria-current")).toBe("page");
    expect(link("Activity")!.find(".bi-clock-history").exists()).toBe(true);
    expect(link("Emails")!.attributes("aria-current")).toBeUndefined();
    await router.push("/emails");
    await flushPromises();
    expect(link("Emails")!.attributes("aria-current")).toBe("page");
    expect(link("Activity")!.attributes("aria-current")).toBeUndefined();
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
});
