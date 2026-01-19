// SPDX-License-Identifier: Apache-2.0
import { describe, expect, it, vi } from "vitest";
import { createMemoryHistory, createRouter, type RouteLocationRaw } from "vue-router";

import { lee, sam } from "@/__tests__/staff";
import { adminGuard } from "@/router/adminGuards";
import { adminRoutes } from "@/router/adminRoutes";
import { useAdminSessionStore, type Staff } from "@/stores/adminSession";

// Admin's router, as router/admin.ts makes it, in memory, with somebody (or nobody) signed in.
async function visit(path: string, me: Staff | null): Promise<string> {
  const session = useAdminSessionStore();
  vi.spyOn(session, "whoami").mockResolvedValue(me);
  const router = createRouter({ history: createMemoryHistory(), routes: adminRoutes });
  router.beforeEach(adminGuard);
  await router.push(path as RouteLocationRaw);
  return router.currentRoute.value.fullPath + " " + String(router.currentRoute.value.name);
}

// Who is signed in, for the session store to say what they may do.
function signedIn(me: Staff | null): Staff | null {
  const session = useAdminSessionStore();
  session.me = me;
  return me;
}

describe("admin's guard", () => {
  const viewer: Staff = { ...sam, id: 3, role: "viewer", permissions: ["customers.read", "settings.read"] };
  const staff: Staff = { ...sam, id: 4, role: "staff", permissions: ["customers.read"] };

  it.each([
    ["nobody, to a page", "/profile", null, "/sign-in?next=/profile admin-sign-in"],
    ["nobody, to the sign-in page", "/sign-in", null, "/sign-in admin-sign-in"],
    ["nobody, to choosing a password", "/password", null, "/sign-in admin-sign-in"],
    ["somebody, to a page", "/profile", sam, "/profile admin-profile"],
    ["somebody, to admin's front page", "/", sam, "/ admin-home"],
    [
      "somebody, to the sign-in page, with where to go",
      "/sign-in?next=/settings/roles",
      sam,
      "/settings/roles admin-settings-roles",
    ],
    ["somebody, to the sign-in page, with another site to go to", "/sign-in?next=//evil.example", sam, "/ admin-home"],
    ["somebody, to choosing a password they have", "/password", sam, "/ admin-home"],
    ["a temporary password, to a page", "/settings/team", lee, "/password admin-password"],
    ["a temporary password, to the sign-in page", "/sign-in", lee, "/password admin-password"],
    ["a temporary password, to choosing one", "/password", lee, "/password admin-password"],
    ["a Viewer, to settings", "/settings", viewer, "/settings/general admin-settings-general"],
    ["Staff, to settings, which their role does not open", "/settings/team", staff, "/settings/team admin-no-access"],
    [
      "Staff, to a page their role does not open, as asked",
      "/emails?q=reset#top",
      staff,
      "/emails?q=reset#top admin-no-access",
    ],
    ["anybody, to an address that leads nowhere", "/nowhere", null, "/nowhere admin-not-found"],
  ])("sends %s where they can go", async (_, path, me, want) => {
    expect(await visit(path, signedIn(me))).toBe(want);
  });

  it("shows the page when the server cannot be asked, which says so itself", async () => {
    const session = useAdminSessionStore();
    vi.spyOn(session, "whoami").mockRejectedValue(new TypeError("Failed to fetch"));
    const router = createRouter({ history: createMemoryHistory(), routes: adminRoutes });
    router.beforeEach(adminGuard);
    await router.push("/profile");
    expect(router.currentRoute.value.name).toBe("admin-profile");
  });
});
