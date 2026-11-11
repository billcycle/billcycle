// SPDX-License-Identifier: Apache-2.0
import { flushPromises, mount, type VueWrapper } from "@vue/test-utils";
import { afterEach, beforeEach, describe, expect, it, vi } from "vitest";
import { defineComponent } from "vue";
import { createMemoryHistory, createRouter, useRoute, type Router } from "vue-router";

import { ApiError } from "@/api/http";
import PageView from "@/components/PageView.vue";
import { usePageRouter } from "@/composables/usePageRouter";
import { leaveFor, replaceWith } from "@/utils/leave";

// Leaving the app is a new page, which a test cannot make: it is watched instead.
vi.mock("@/utils/leave", () => ({ leaveFor: vi.fn(), replaceWith: vi.fn() }));

type PageRouter = ReturnType<typeof usePageRouter>;
// Each page's router, by the address the page was made for.
let routers: Record<string, PageRouter> = {};
const Page = defineComponent({
  setup() {
    routers[useRoute().path] = usePageRouter();
  },
  template: "<p>An invoice</p>",
});

let wrapper: VueWrapper | null = null;
beforeEach(() => {
  routers = {};
});
afterEach(() => {
  wrapper?.unmount();
  wrapper = null;
  vi.mocked(leaveFor).mockClear();
  vi.mocked(replaceWith).mockClear();
});

const FIRST = "/invoices/INV-2026-0412";
const NEXT = "/invoices/INV-2026-0406";
// open opens the first invoice's page, and gives the router and the page's own.
async function open(address = FIRST, notFound = "not-found"): Promise<{ router: Router; page: PageRouter }> {
  const router = createRouter({
    history: createMemoryHistory(),
    routes: [
      { path: "/invoices/:number", component: Page },
      { path: "/:pathMatch(.*)*", name: notFound, component: { template: "<p>Page not found</p>" } },
    ],
  });
  await router.push(address);
  wrapper = mount(PageView, { global: { plugins: [router] } });
  await flushPromises();
  return { router, page: routers[FIRST]! };
}
const at = (router: Router): string => router.currentRoute.value.fullPath;

// What a page may do once something has been answered, each with whether it was done.
const moves: [string, (page: PageRouter) => Promise<boolean>, (router: Router) => boolean][] = [
  ["push", (page) => page.push("/invoices/INV-2026-0413"), (router) => at(router) === "/invoices/INV-2026-0413"],
  ["replace", (page) => page.replace("/invoices/INV-2026-0413"), (router) => at(router) === "/invoices/INV-2026-0413"],
  ["become", (page) => page.become("/invoices/INV-2026-0413"), (router) => at(router) === "/invoices/INV-2026-0413"],
  ["notFound", (page) => page.notFound(), () => wrapper!.text() === "Page not found"],
  ["leaveFor", (page) => page.leaveFor("/admin/"), () => vi.mocked(leaveFor).mock.calls.length > 0],
  ["replaceWith", (page) => page.replaceWith("/r/kq3v9d.pdf"), () => vi.mocked(replaceWith).mock.calls.length > 0],
];

describe.each(moves)("a page's router, asked to %s", (_, move, moved) => {
  it("does while the person is on the page, and says so", async () => {
    const { router, page } = await open();
    expect(await move(page)).toBe(true);
    await flushPromises();
    expect(moved(router)).toBe(true);
  });

  it("does not once they have gone on to another, nor once they have come back since", async () => {
    const { router, page } = await open();
    await router.push(NEXT);
    await flushPromises();
    expect([await move(page), moved(router), at(router)]).toEqual([false, false, NEXT]);
    router.back();
    await flushPromises();
    expect([await move(page), moved(router), at(router)]).toEqual([false, false, FIRST]);
  });
});

describe("a read that may find nothing", () => {
  const nobody = () => Promise.reject(new ApiError(404, "there is no such invoice", "not_found"));

  it("is what was read", async () => {
    const { router, page } = await open();
    expect(await page.orNotFound(Promise.resolve({ number: "INV-2026-0412" }))).toEqual({ number: "INV-2026-0412" });
    expect(at(router)).toBe(FIRST);
  });

  it.each(["not-found", "admin-not-found"])(
    "is the page called %s when nobody has what was asked for, at the address asked for",
    async (name) => {
      const { router, page } = await open(`${FIRST}?apply=credit#history`, name);
      expect(await page.orNotFound(nobody())).toBeNull();
      expect(router.currentRoute.value.name).toBe(name);
      expect(at(router)).toBe(`${FIRST}?apply=credit#history`);
    },
  );

  it("throws whatever else went wrong, for the page to say", async () => {
    const { router, page } = await open();
    const down = new ApiError(500, "something went wrong", "internal_error");
    await expect(page.orNotFound(Promise.reject(down))).rejects.toBe(down);
    expect(at(router)).toBe(FIRST);
  });

  it("finds nothing for nobody once its page has been left", async () => {
    const { router, page } = await open();
    await router.push(NEXT);
    await flushPromises();
    expect(await page.orNotFound(nobody())).toBeNull();
    await flushPromises();
    expect([wrapper!.text(), at(router)]).toEqual(["An invoice", NEXT]);
  });
});
