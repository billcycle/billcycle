// SPDX-License-Identifier: Apache-2.0
import { flushPromises } from "@vue/test-utils";
import { afterEach, beforeEach, describe, expect, it, vi } from "vitest";

import { answer, asked } from "@/__tests__/answer";
import { northeast } from "@/__tests__/brand";
import { app } from "@/content/app";

// The two pages, each started as its script starts it: on a page of its own, with one element to draw in, at an address
// the browser is at. A script runs once for a page, so each test loads it afresh.
const fetchMock = vi.fn<typeof fetch>();
beforeEach(() => {
  vi.resetModules();
  document.head.innerHTML = '<link rel="icon" href="/favicon.ico" />';
  document.body.innerHTML = '<div id="app"></div>';
  vi.stubGlobal("fetch", fetchMock);
  vi.stubGlobal("scrollTo", vi.fn());
});
afterEach(() => {
  document.head.innerHTML = "";
  document.body.innerHTML = "";
  document.documentElement.lang = "";
  window.history.replaceState(null, "", "/");
  sessionStorage.clear();
  localStorage.clear();
  fetchMock.mockReset();
  vi.unstubAllGlobals();
  vi.restoreAllMocks();
  vi.doUnmock("@/views/NotFoundView.vue");
});

const facts = { name: "Northeast Web Co.", email: "billing@northeastweb.example", phone: "", version: "1.0.0" };
const page = () => document.getElementById("app")!;
const heading = () => page().querySelector("h1")?.textContent;

describe("the site's page", () => {
  it("draws the page at its address in the business's look, once it has asked for it", async () => {
    answer(fetchMock, { "GET /business": { ...facts, brand: northeast } });
    window.history.replaceState(null, "", "/no/such/page");
    await import("@/main");
    await vi.waitFor(() => expect(heading()).toBe("Page not found"));
    expect(document.title).toBe("Page not found · BillCycle");
    expect(page().querySelector("a")!.textContent).toBe("Skip to the content");

    await flushPromises();
    expect(asked(fetchMock)).toEqual(["GET /business"]);
    expect(document.getElementById("bc-brand")!.textContent).toContain("--bc-brand:#197F64");
    expect(document.querySelector('link[rel="icon"]')!.getAttribute("href")).toBe(northeast.icon);
  });

  it("keeps BillCycle's look for a business whose look the server could not say", async () => {
    answer(fetchMock, { "GET /business": { ...facts, brand: null } });
    window.history.replaceState(null, "", "/no/such/page");
    await import("@/main");
    await vi.waitFor(() => expect(page().textContent).toContain(facts.name));
    expect(document.getElementById("bc-brand")).toBeNull();
    expect(document.querySelector('link[rel="icon"]')!.getAttribute("href")).toBe("/favicon.ico");
  });
});

describe("admin's page", () => {
  it("draws admin's page at its address, and asks admin's own API, not the site's", async () => {
    answer(fetchMock, { "GET /admin/business": { ...facts, brand: northeast } });
    window.history.replaceState(null, "", "/admin/no/such/page");
    await import("@/admin");
    await vi.waitFor(() => expect(heading()).toBe("Page not found"));
    expect(document.title).toBe("Page not found · BillCycle");
    expect(page().querySelector<HTMLAnchorElement>("a.btn-primary")!.pathname).toBe("/admin/");

    // Admin keeps BillCycle's look, whatever the business's.
    await flushPromises();
    expect(asked(fetchMock)).toEqual(["GET /admin/business"]);
    expect(document.getElementById("bc-brand")).toBeNull();
  });
});

// The server writes the language into the page. The site's foot offers others, and this browser keeps the one chosen.
describe("the language a page is drawn in, from the first", () => {
  it.each([
    ["the one the server wrote", "the site's page", "/no/such/page", () => import("@/main"), "", "de-AT"],
    ["the one chosen in this browser", "the site's page", "/no/such/page", () => import("@/main"), "es", "es"],
    ["the one the server wrote", "admin's page", "/admin/no/such/page", () => import("@/admin"), "es", "de-AT"],
  ])("is %s on %s", async (_, __, path, start, chosen, locale) => {
    answer(fetchMock, { "GET /business": { ...facts, brand: null }, "GET /admin/business": { ...facts, brand: null } });
    document.documentElement.lang = "de-AT";
    localStorage.setItem(app.languageKey, chosen);
    window.history.replaceState(null, "", path);
    await start();
    const drawn: (string | undefined)[] = [];
    await vi.waitFor(() => {
      drawn.push(heading());
      expect(heading()).toBeDefined();
    });
    const { i18n } = await import("@/i18n");
    expect(drawn.at(-1)).toBe(i18n.global.t("notFound.title"));
    expect(drawn).not.toContain("Page not found");
    expect([i18n.global.locale.value, document.documentElement.lang]).toEqual([locale, locale]);
  });
});

// A server upgraded since the page was sent has the page's code no longer, and a tab that has just reloaded for that
// does not again: the rest of the page is drawn, to say so.
describe.each([
  ["the site's page", "/no/such/page", () => import("@/main")],
  ["admin's page", "/admin/no/such/page", () => import("@/admin")],
])("%s", (_, path, start) => {
  it("says that something went wrong when the page at its address cannot be fetched", async () => {
    answer(fetchMock, { "GET /business": { ...facts, brand: null }, "GET /admin/business": { ...facts, brand: null } });
    vi.spyOn(console, "error").mockImplementation(() => undefined);
    vi.spyOn(console, "warn").mockImplementation(() => undefined);
    sessionStorage.setItem("billcycle-reloaded-for-a-new-build", String(Date.now()));
    vi.doMock("@/views/NotFoundView.vue", () => {
      const payload = new TypeError("Failed to fetch dynamically imported module");
      window.dispatchEvent(Object.assign(new Event("vite:preloadError", { cancelable: true }), { payload }));
      throw payload;
    });
    window.history.replaceState(null, "", path);
    await start();
    await vi.waitFor(() =>
      expect(page().textContent).toContain("Something went wrong on this page. Reloading the page may help."),
    );
    expect(heading()).toBeUndefined();
    expect(page().querySelector("a")!.textContent).toBe("Skip to the content");
  });
});
