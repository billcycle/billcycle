// SPDX-License-Identifier: Apache-2.0
import { flushPromises, mount, type VueWrapper } from "@vue/test-utils";
import { afterEach, describe, expect, it } from "vitest";
import { defineComponent, ref } from "vue";
import { createMemoryHistory, createRouter, useRoute, type Router } from "vue-router";

import { notices } from "@/__tests__/notices";
import { jamie } from "@/__tests__/portal";
import PageView from "@/components/PageView.vue";
import { usePageToasts } from "@/composables/usePageToasts";
import { usePortalSessionStore } from "@/stores/portalSession";
import { useToastsStore } from "@/stores/toasts";

type PageToasts = ReturnType<typeof usePageToasts>;
// The notices of each page and of the window in it, by the address each was made for.
let pages: Record<string, PageToasts> = {};
let windows: Record<string, PageToasts> = {};
// What the pages have read of what their address names, which each names itself by.
const read = ref<Record<string, string>>({});

const PageWindow = defineComponent({
  setup() {
    windows[useRoute().path] = usePageToasts();
  },
  template: "<p>Void this invoice?</p>",
});
const InvoicePage = defineComponent({
  components: { PageWindow },
  setup() {
    const { path } = useRoute();
    pages[path] = usePageToasts(() => read.value[path]);
  },
  template: "<div><PageWindow /></div>",
});
const SettingsPage = defineComponent({
  components: { PageWindow },
  setup() {
    pages[useRoute().path] = usePageToasts();
  },
  template: "<div><PageWindow /></div>",
});

const INVOICE = "/invoices/INV-2026-0412";
const NEXT = "/invoices/INV-2026-0406";
const BRANDING = "/settings/branding";
let wrapper: VueWrapper | null = null;
async function open(address: string): Promise<Router> {
  pages = {};
  windows = {};
  read.value = { [INVOICE]: "INV-2026-0412", [NEXT]: "INV-2026-0406" };
  const router = createRouter({
    history: createMemoryHistory(),
    routes: [
      { path: "/invoices/:number", component: InvoicePage, meta: { title: "invoices.title" } },
      { path: "/settings/branding", component: SettingsPage, meta: { title: "settings.branding" } },
      { path: "/", component: { template: "<p>Home</p>" } },
    ],
  });
  await router.push(address);
  wrapper = mount(PageView, { global: { plugins: [router] } });
  await flushPromises();
  return router;
}
afterEach(() => {
  wrapper?.unmount();
  wrapper = null;
});

// The notices on show: what each leads with, in bold where there is more, and what follows it.
const said = (): (string | undefined)[][] => useToastsStore().items.map((n) => [n.kind, n.message, n.detail]);

describe("the notices of a page", () => {
  it("say what they are given while the person is on the page", async () => {
    await open(INVOICE);
    pages[INVOICE]!.success("A new link is ready to copy.");
    pages[INVOICE]!.success("Password changed.", "You were signed out on your phone.", "key");
    pages[INVOICE]!.error("The server could not be reached.");
    windows[INVOICE]!.success("Draft saved.");
    expect(said()).toEqual([
      ["success", "A new link is ready to copy.", undefined],
      ["success", "Password changed.", "You were signed out on your phone."],
      ["danger", "The server could not be reached.", undefined],
      ["success", "Draft saved.", undefined],
    ]);
    expect(useToastsStore().items[1]!.icon).toBe("key");
    expect(pages[INVOICE]!.gone()).toBe(false);
  });

  it("lead with what the page was of once the person has gone on to another of its kind", async () => {
    const router = await open(INVOICE);
    await router.push(NEXT);
    await flushPromises();
    pages[INVOICE]!.success("A new link is ready to copy.");
    pages[INVOICE]!.success("Password changed.", "You were signed out on your phone.", "key");
    pages[INVOICE]!.error("The server could not be reached.");
    expect(said()).toEqual([
      ["success", "INV-2026-0412", "A new link is ready to copy."],
      ["success", "INV-2026-0412", "Password changed. You were signed out on your phone."],
      ["danger", "INV-2026-0412", "The server could not be reached."],
    ]);
    expect(useToastsStore().items[1]!.icon).toBe("key");
    expect([pages[INVOICE]!.gone(), pages[NEXT]!.gone()]).toEqual([true, false]);
  });

  it("say it no second time where their own words name it", async () => {
    const router = await open(INVOICE);
    await router.push("/");
    await flushPromises();
    pages[INVOICE]!.success("INV-2026-0412 is void.");
    pages[INVOICE]!.success("Voided.", "Nobody is asked to pay INV-2026-0412.");
    expect(said()).toEqual([
      ["success", "INV-2026-0412 is void.", undefined],
      ["success", "Voided.", "Nobody is asked to pay INV-2026-0412."],
    ]);
  });

  it("name it from a window or any other part of the page as from the page itself", async () => {
    const router = await open(INVOICE);
    await router.push("/");
    await flushPromises();
    windows[INVOICE]!.error("The invoice has been paid since.");
    expect(said()).toEqual([["danger", "INV-2026-0412", "The invoice has been paid since."]]);
  });

  it("lead with the page's title where it has read nothing, or is of nothing its address names", async () => {
    const router = await open(INVOICE);
    read.value = {};
    await router.push(BRANDING);
    await flushPromises();
    pages[INVOICE]!.error("The server could not be reached.");
    await router.push("/");
    await flushPromises();
    pages[BRANDING]!.success("Saved.");
    windows[BRANDING]!.success("Saved.");
    expect(said()).toEqual([
      ["danger", "Invoices", "The server could not be reached."],
      ["success", "Branding", "Saved."],
      ["success", "Branding", "Saved."],
    ]);
  });

  it("lead with the customer they are of once the person has opened another's account in the portal", async () => {
    const portal = usePortalSessionStore();
    portal.me = jamie;
    const router = await open(BRANDING);
    await router.push("/");
    await flushPromises();
    pages[BRANDING]!.success("Autopay is off.");
    portal.me = { ...jamie, customer: { ...jamie.customer, slug: "kestrel-law", name: "Kestrel Law" } };
    pages[BRANDING]!.success("Autopay is off.");
    portal.me = null;
    pages[BRANDING]!.success("Autopay is off.");
    expect(notices()).toEqual([
      "Branding Autopay is off.",
      "Harbor & Pine Dental Autopay is off.",
      "Branding Autopay is off.",
    ]);
  });

  it("say what they are given where nothing says what the page is", async () => {
    let toasts!: PageToasts;
    const bare = mount(
      defineComponent({
        setup() {
          toasts = usePageToasts();
        },
        template: "<p>A page</p>",
      }),
    );
    bare.unmount();
    toasts.success("Saved.");
    expect(said()).toEqual([["success", "Saved.", undefined]]);
  });
});
