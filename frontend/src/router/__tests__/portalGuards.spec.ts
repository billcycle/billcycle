// SPDX-License-Identifier: Apache-2.0
import { describe, expect, it, vi } from "vitest";
import { createMemoryHistory, createRouter, type RouteLocationRaw } from "vue-router";

import { dana, jamie, nora } from "@/__tests__/portal";
import { portalGuard } from "@/router/portalGuards";
import { routes } from "@/router/routes";
import { usePortalSessionStore, type PortalSession } from "@/stores/portalSession";

// The site's router, as router/index.ts makes it, in memory, with somebody (or nobody) signed in to the portal.
async function visit(path: string, me: PortalSession | null | Error): Promise<string> {
  const session = usePortalSessionStore();
  if (me instanceof Error) {
    vi.spyOn(session, "whoami").mockRejectedValue(me);
  } else {
    vi.spyOn(session, "whoami").mockResolvedValue(me);
  }
  const router = createRouter({ history: createMemoryHistory(), routes });
  router.beforeEach(portalGuard);
  await router.push(path as RouteLocationRaw);
  return router.currentRoute.value.fullPath + " " + String(router.currentRoute.value.name);
}

describe("the portal's guard", () => {
  it.each([
    ["nobody, to the account", "/", null, "/sign-in portal-signin"],
    ["nobody, to the sign-in page", "/sign-in", null, "/sign-in portal-signin"],
    [
      "nobody, to the sign-in page after a link ran out",
      "/sign-in?link=expired",
      null,
      "/sign-in?link=expired portal-signin",
    ],
    ["somebody, to the account", "/", dana, "/ portal-home"],
    ["somebody, to the sign-in page", "/sign-in", dana, "/ portal-home"],
    [
      "somebody, to the sign-in page, with another site to go to",
      "/sign-in?next=//evil.example",
      dana,
      "/ portal-home",
    ],
    ["nobody, to Choose an account", "/accounts", null, "/sign-in?next=/accounts portal-signin"],
    ["somebody, to Choose an account", "/accounts", dana, "/accounts portal-accounts"],
    ["somebody, to a page their role opens", "/payments", jamie, "/payments portal-payments"],
    ["somebody, to a page their role does not open", "/payment-methods", jamie, "/payment-methods portal-no-access"],
    ["somebody, to such a page with a query", "/quotes?show=all", jamie, "/quotes?show=all portal-no-access"],
    [
      "somebody who approves quotes, to an invoice",
      "/invoices/INV-2026-0406",
      nora,
      "/invoices/INV-2026-0406 portal-invoice",
    ],
    ["somebody who approves quotes, to Payments", "/payments", nora, "/payments portal-no-access"],
    [
      "somebody who approves quotes, to a payment's page",
      "/paid/PAY-2026-0415",
      nora,
      "/paid/PAY-2026-0415 portal-no-access",
    ],
    ["anybody, to a link's page", "/sign-in/link", null, "/sign-in/link portal-signin-link"],
    [
      "anybody, to the page a view opens",
      "/sign-in/view?to=/invoices",
      null,
      "/sign-in/view?to=/invoices portal-signin-view",
    ],
    ["anybody, to an invoice's link", "/i/a-token", null, "/i/a-token invoice-link"],
    ["anybody, to an address that leads nowhere", "/nowhere", null, "/nowhere not-found"],
    ["anybody, when the server cannot be asked", "/", new TypeError("Failed to fetch"), "/ portal-home"],
  ])("sends %s where they can go", async (_, path, me, want) => {
    expect(await visit(path, me)).toBe(want);
  });

  it("brings somebody back to the page they asked for once they have signed in", async () => {
    const session = usePortalSessionStore();
    vi.spyOn(session, "whoami").mockResolvedValue(null);
    const router = createRouter({
      history: createMemoryHistory(),
      routes: [...routes, { path: "/invoices", name: "portal-invoices", component: {}, meta: { customer: true } }],
    });
    router.beforeEach(portalGuard);
    await router.push("/invoices?show=open");
    expect(router.currentRoute.value.query.next).toBe("/invoices?show=open");
    // Signed in, the sign-in page is opened again, as signing in with a password leaves it.
    vi.spyOn(session, "whoami").mockResolvedValue(dana);
    await router.push({ path: "/sign-in", query: router.currentRoute.value.query, force: true });
    expect(router.currentRoute.value.fullPath).toBe("/invoices?show=open");
  });
});
