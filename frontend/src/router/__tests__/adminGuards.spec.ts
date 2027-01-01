// SPDX-License-Identifier: Apache-2.0
import { describe, expect, it, vi } from "vitest";
import { createMemoryHistory, createRouter, type RouteLocationRaw } from "vue-router";

import { lee, sam } from "@/__tests__/staff";
import { adminGuard } from "@/router/adminGuards";
import { adminRoutes } from "@/router/adminRoutes";
import { useAdminSessionStore, type Staff } from "@/stores/adminSession";

// Admin's router, as router/admin.ts makes it, in memory, with somebody (or nobody) signed in, on a BillCycle set up
// or, empty, one with no account yet.
async function visit(path: string, me: Staff | null, empty = false): Promise<string> {
  const session = useAdminSessionStore();
  vi.spyOn(session, "whoami").mockResolvedValue(me);
  vi.spyOn(session, "needsSetup").mockResolvedValue(empty);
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
  const reader: Staff = { ...viewer, permissions: [...viewer.permissions, "records.read"] };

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
    [
      "a reader of the records, to Reports, which opens on Revenue",
      "/reports",
      reader,
      "/reports/revenue admin-reports",
    ],
    [
      "a reader of the records, to a report, with what it is of",
      "/reports/tax?period=last-year",
      reader,
      "/reports/tax?period=last-year admin-reports",
    ],
    ["a reader of the records, to a report there is not", "/reports/profit", reader, "/reports/profit admin-not-found"],
    ["Staff, to Reports, which their role does not open", "/reports/aging", staff, "/reports/aging admin-no-access"],
  ])("sends %s where they can go", async (_, path, me, want) => {
    expect(await visit(path, signedIn(me))).toBe(want);
  });

  // Each step of signing in still to take opens alone: the code, on the sign-in page, which then goes where it was asked;
  // a password of their own; and setting two-step sign-in up. Once taken, the step's page goes on.
  const twoStep = { on: true, since: null, by: "", set_up: true, backup_codes_left: 10, needs: "" } as const;
  const atCode: Staff = { ...sam, two_step: { ...twoStep, needs: "code" } };
  const temporaryAtCode: Staff = { ...lee, two_step: { ...twoStep, needs: "code" } };
  const toSetUp: Staff = { ...sam, two_step: { ...twoStep, set_up: false, backup_codes_left: 0, needs: "set_up" } };
  const temporaryToSetUp: Staff = { ...lee, two_step: toSetUp.two_step };
  const done: Staff = { ...sam, two_step: twoStep };
  it.each([
    ["the code, to a page", "/settings/team", atCode, "/sign-in?next=/settings/team admin-sign-in"],
    ["the code, to the sign-in page", "/sign-in?next=/customers", atCode, "/sign-in?next=/customers admin-sign-in"],
    ["the code, to choosing a password", "/password", temporaryAtCode, "/sign-in admin-sign-in"],
    ["the code, to setting two-step up", "/two-step", atCode, "/sign-in admin-sign-in"],
    ["a temporary password, to setting two-step up first", "/two-step", temporaryToSetUp, "/password admin-password"],
    [
      "a temporary password still to set two-step up, to a page",
      "/customers",
      temporaryToSetUp,
      "/password admin-password",
    ],
    ["setting two-step up, to a page", "/customers", toSetUp, "/two-step admin-two-step"],
    ["setting two-step up, to the sign-in page", "/sign-in?next=/customers", toSetUp, "/two-step admin-two-step"],
    ["setting two-step up, to choosing a password they have", "/password", toSetUp, "/two-step admin-two-step"],
    ["setting two-step up, to setting it up", "/two-step", toSetUp, "/two-step admin-two-step"],
    ["nobody, to setting two-step up", "/two-step", null, "/sign-in admin-sign-in"],
    ["somebody who has set it up, to setting it up", "/two-step", done, "/ admin-home"],
    ["somebody who has set it up, to a page", "/profile", done, "/profile admin-profile"],
  ])("sends %s where they can go", async (_, path, me, want) => {
    expect(await visit(path, signedIn(me))).toBe(want);
  });

  // A BillCycle with no account has only setup to offer, and once it has one, setup is gone.
  it.each([
    ["a page", "/profile", "/setup admin-setup"],
    ["the sign-in page", "/sign-in", "/setup admin-setup"],
    ["admin's front page", "/", "/setup admin-setup"],
    ["setup", "/setup", "/setup admin-setup"],
  ])("sends anybody on a new install to setup, from %s", async (_, path, want) => {
    expect(await visit(path, signedIn(null), true)).toBe(want);
  });

  it.each([
    ["nobody", null, "/sign-in admin-sign-in"],
    ["somebody", sam, "/ admin-home"],
  ])("sends %s to setup once BillCycle is set up where signing in goes", async (_, me, want) => {
    expect(await visit("/setup", signedIn(me))).toBe(want);
  });

  it("shows the page when the server cannot be asked, which says so itself", async () => {
    const session = useAdminSessionStore();
    vi.spyOn(session, "whoami").mockRejectedValue(new TypeError("Failed to fetch"));
    vi.spyOn(session, "needsSetup").mockRejectedValue(new TypeError("Failed to fetch"));
    const router = createRouter({ history: createMemoryHistory(), routes: adminRoutes });
    router.beforeEach(adminGuard);
    await router.push("/profile");
    expect(router.currentRoute.value.name).toBe("admin-profile");
  });
});
