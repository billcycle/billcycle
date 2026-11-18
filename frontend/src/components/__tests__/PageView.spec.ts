// SPDX-License-Identifier: Apache-2.0
import { flushPromises, mount, type VueWrapper } from "@vue/test-utils";
import { afterEach, beforeEach, describe, expect, it } from "vitest";
import { defineComponent, ref } from "vue";
import { createMemoryHistory, createRouter, useRoute, type Router } from "vue-router";

import BaseModal from "@/components/BaseModal.vue";
import PageView from "@/components/PageView.vue";
import { usePageRouter } from "@/composables/usePageRouter";

// The pages that were made, each by the address it was made for, and how many frames were made round them.
let made: string[] = [];
let frames = 0;
// A page with what stays on one: what is typed there, and a window left open.
const Page = defineComponent({
  components: { BaseModal },
  setup() {
    made.push(useRoute().path);
    return { asking: ref(false), router: usePageRouter() };
  },
  template: `
    <input aria-label="Note" />
    <button type="button" class="ask" @click="asking = true">Void</button>
    <BaseModal v-model:open="asking" title="Void this invoice?">Nothing is owed on it afterwards.</BaseModal>`,
});
const Frame = defineComponent({
  components: { PageView },
  setup() {
    frames++;
  },
  template: `<header>BillCycle</header><PageView />`,
});

let wrapper: VueWrapper | null = null;
beforeEach(() => {
  made = [];
  frames = 0;
});
afterEach(() => {
  wrapper?.unmount();
  wrapper = null;
  document.body.innerHTML = "";
});

async function open(at: string): Promise<Router> {
  const router = createRouter({
    history: createMemoryHistory(),
    routes: [
      {
        path: "/",
        component: Frame,
        children: [
          { path: "invoices/new", component: Page },
          { path: "invoices/:number", component: Page },
          { path: "customers/:slug", component: Page },
          { path: "customers/:slug/quotes", component: Page },
          { path: "products", component: Page },
          { path: "products/:slug", component: Page, meta: { stays: true } },
        ],
      },
      { path: "/emails/coming-up/reminders/:number/:day", component: Page },
    ],
  });
  await router.push(at);
  wrapper = mount(PageView, { global: { plugins: [router] }, attachTo: document.body });
  await flushPromises();
  return router;
}
const note = () => wrapper!.get<HTMLInputElement>("input");

describe("the page at the address", () => {
  it.each([
    ["another invoice", "/invoices/INV-2026-0412", "/invoices/INV-2026-0406"],
    ["a new one, from another", "/invoices/INV-2026-0412", "/invoices/new"],
    ["another customer, on the same tab", "/customers/harbor-pine-dental/quotes", "/customers/lake-sunapee/quotes"],
    [
      "the same reminder on another day",
      "/emails/coming-up/reminders/INV-2026-0412/2026-12-28",
      "/emails/coming-up/reminders/INV-2026-0412/2027-01-04",
    ],
  ])("is made anew for %s, with nothing on it of the last", async (_, first, next) => {
    const router = await open(first);
    await note().setValue("Call Dana first");
    await router.push(next);
    await flushPromises();
    expect(made).toEqual([first, next]);
    expect(note().element.value).toBe("");
    router.back();
    await flushPromises();
    expect(made).toEqual([first, next, first]);
  });

  it.each([
    ["the tabs of one customer", "/customers/harbor-pine-dental", "/customers/harbor-pine-dental/quotes"],
    ["what follows a ?", "/invoices/INV-2026-0412", "/invoices/INV-2026-0412?apply=credit"],
    ["what follows a #", "/invoices/INV-2026-0412", "/invoices/INV-2026-0412#emails"],
    ["what is open beside its list, as its route says", "/products/hosting", "/products/backups"],
    ["its list, once nothing is open beside it", "/products/hosting", "/products"],
  ])("stays as it is through %s", async (_, first, next) => {
    const router = await open(first);
    await note().setValue("Call Dana first");
    await router.push(next);
    await flushPromises();
    expect(made).toEqual([first]);
    expect(note().element.value).toBe("Call Dana first");
  });

  it("takes a window left open with it, and its hold on the page, as the browser's Back goes to another", async () => {
    const router = await open("/invoices/INV-2026-0412");
    await router.push("/invoices/INV-2026-0406");
    await flushPromises();
    const shown = new Promise((resolve) => document.body.addEventListener("shown.bs.modal", resolve, { once: true }));
    await wrapper!.get(".ask").trigger("click");
    await shown;
    expect(document.body.classList.contains("modal-open")).toBe(true);
    router.back();
    await flushPromises();
    expect(document.body.querySelectorAll(".modal")).toHaveLength(1);
    expect(document.body.querySelector(".modal.show, .modal-backdrop")).toBeNull();
    expect(document.body.classList.contains("modal-open")).toBe(false);
  });

  it("stays as it is as it takes the address of what it was writing, and is made anew for any other", async () => {
    const router = await open("/invoices/new");
    await note().setValue("Call Dana first");
    await wrapper!.getComponent(Page).vm.router.become("/invoices/INV-2026-0412");
    await flushPromises();
    expect(router.currentRoute.value.path).toBe("/invoices/INV-2026-0412");
    expect(made).toEqual(["/invoices/new"]);
    expect(note().element.value).toBe("Call Dana first");
    await router.push("/invoices/INV-2026-0406");
    router.back();
    await flushPromises();
    expect(made).toEqual(["/invoices/new", "/invoices/INV-2026-0406", "/invoices/INV-2026-0412"]);
  });

  it("is made anew at an address it was to take, once the person has gone elsewhere first", async () => {
    const router = await open("/invoices/new");
    const taken = wrapper!.getComponent(Page).vm.router.become("/invoices/INV-2026-0412");
    await router.push("/invoices/INV-2026-0406");
    await taken;
    await router.push("/invoices/INV-2026-0412");
    await flushPromises();
    expect(made).toEqual(["/invoices/new", "/invoices/INV-2026-0406", "/invoices/INV-2026-0412"]);
  });

  it("is made anew once it is of another customer, though its address is the same", async () => {
    const at = "/emails/coming-up/reminders/INV-2026-0412/2026-12-28";
    await open(at);
    await note().setValue("Call Dana first");
    await wrapper!.setProps({ of: "lake-sunapee" });
    expect(made).toEqual([at, at]);
    expect(note().element.value).toBe("");
  });

  it("leaves the frame round a page as it is for as long as the page is in it", async () => {
    const router = await open("/invoices/INV-2026-0412");
    await router.push("/invoices/INV-2026-0406");
    await router.push("/products/hosting");
    await flushPromises();
    expect(frames).toBe(1);
    await router.push("/emails/coming-up/reminders/INV-2026-0412/2026-12-28");
    router.back();
    await flushPromises();
    expect(frames).toBe(2);
  });
});
