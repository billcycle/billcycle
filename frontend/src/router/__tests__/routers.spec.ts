// SPDX-License-Identifier: Apache-2.0
import { afterEach, beforeEach, describe, expect, it, vi } from "vitest";

import { answer } from "@/__tests__/answer";
import { json } from "@/__tests__/staff";

// The two routers as their pages start them, on the browser's own address, with nobody signed in. Each is made when its
// file is loaded, so each test loads it afresh.
const fetchMock = vi.fn<typeof fetch>();
beforeEach(() => {
  vi.resetModules();
  vi.stubGlobal("fetch", fetchMock);
  // jsdom draws nothing, so it cannot scroll a page to its top as it opens.
  vi.stubGlobal("scrollTo", vi.fn());
  const nobody = () => json({ error: "sign in first", code: "unauthorized" }, 401);
  answer(fetchMock, {
    "GET /admin/session": nobody,
    "GET /admin/setup": { required: false, closed: false, open_until: null, database: null },
    "GET /portal/session": nobody,
  });
});
afterEach(() => {
  document.head.innerHTML = "";
  window.history.replaceState(null, "", "/");
  fetchMock.mockReset();
  vi.unstubAllGlobals();
});

describe("the site's router", () => {
  it("opens the site at its own address, and asks who is there before the portal's pages", async () => {
    const { default: router } = await import("@/router");
    expect(router.resolve({ name: "portal-invoice", params: { number: "INV-2026-0406" } }).href).toBe(
      "/invoices/INV-2026-0406",
    );
    await router.push("/invoices");
    expect(router.currentRoute.value.fullPath).toBe("/sign-in?next=/invoices");
    expect(window.location.pathname).toBe("/sign-in");
  });
});

describe("admin's router", () => {
  it("opens admin under /admin/, and asks who is there before its pages", async () => {
    const { default: router } = await import("@/router/admin");
    expect(router.resolve({ name: "admin-invoices" }).href).toBe("/admin/invoices");
    await router.push("/customers");
    expect(router.currentRoute.value.fullPath).toBe("/sign-in?next=/customers");
    expect(window.location.pathname).toBe("/admin/sign-in");
  });

  it("opens admin where the server wrote that it is served", async () => {
    document.head.innerHTML = '<meta name="billcycle-admin-base" content="/office/" />';
    const { adminBase, default: router } = await import("@/router/admin");
    expect(adminBase()).toBe("/office/");
    expect(router.resolve({ name: "admin-invoices" }).href).toBe("/office/invoices");
  });
});
