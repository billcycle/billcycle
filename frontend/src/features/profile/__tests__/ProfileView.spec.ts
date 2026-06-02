// SPDX-License-Identifier: Apache-2.0
import { flushPromises, mount } from "@vue/test-utils";
import { afterEach, beforeEach, describe, expect, it, vi } from "vitest";

import { answer } from "@/__tests__/answer";
import { lee, sam } from "@/__tests__/staff";
import ProfileView from "@/features/profile/ProfileView.vue";
import { useAdminSessionStore, type Staff } from "@/stores/adminSession";

const fetchMock = vi.fn<typeof fetch>();
beforeEach(() => vi.stubGlobal("fetch", fetchMock));
afterEach(() => {
  fetchMock.mockReset();
  vi.unstubAllGlobals();
});

// open shows the profile of me, with nobody signed in anywhere else.
async function open(me: Staff) {
  useAdminSessionStore().me = me;
  answer(fetchMock, {
    "GET /admin/profile/sessions": { items: [] },
    "GET /admin/profile/notices": { quotes: true, autopay: true },
  });
  const w = mount(ProfileView, { global: { stubs: { RouterLink: true } } });
  await flushPromises();
  return w;
}

describe("Your profile", () => {
  it("shows Emails to you to the Admins and Billing that are emailed", async () => {
    for (const me of [sam, { ...lee, role: "billing" as const, must_choose_password: false }]) {
      const w = await open(me);
      expect(w.findAll(".card-header h2").map((h) => h.text())).toContain("Emails to you");
      w.unmount();
    }
  });

  it("leaves Emails to you out for staff and viewers, who are emailed none of them", async () => {
    for (const role of ["staff", "viewer"] as const) {
      const w = await open({ ...lee, role, must_choose_password: false });
      expect(w.findAll(".card-header h2").map((h) => h.text())).not.toContain("Emails to you");
      expect(fetchMock.mock.calls.map(([u]) => String(u))).not.toContain("/api/v1/admin/profile/notices");
      w.unmount();
    }
  });
});
