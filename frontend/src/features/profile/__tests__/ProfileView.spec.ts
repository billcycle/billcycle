// SPDX-License-Identifier: Apache-2.0
import { flushPromises, mount } from "@vue/test-utils";
import { afterEach, beforeEach, describe, expect, it, vi } from "vitest";

import { answer } from "@/__tests__/answer";
import { lee, sam } from "@/__tests__/staff";
import ProfileView from "@/features/profile/ProfileView.vue";
import { FIRST_RULES, useAdminSessionStore, type Staff } from "@/stores/adminSession";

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
  it("says what the directory keeps of a directory account, and changes none of it here", async () => {
    const w = await open({
      ...sam,
      role: "billing",
      source: "directory",
      directory_group: "CN=Accounting,OU=Groups,DC=example,DC=com",
    });
    expect(w.get("h1 + p, .bc-sub").text()).toBe("Signed in with the directory");
    expect(w.findAll(".bc-chips .badge").map((c) => c.text())).toEqual(["Billing", "Directory account"]);
    expect(w.text()).toContain(
      "Your role comes from the directory group Accounting, checked each time you sign in, so it cannot be changed in BillCycle.",
    );
    const field = (label: string) =>
      w.get<HTMLInputElement>(
        `#${w
          .findAll("label")
          .find((l) => l.text() === label)!
          .attributes("for")}`,
      );
    expect([field("Name").element.readOnly, field("Email").element.readOnly]).toEqual([true, true]);
    expect(w.findAll(".form-text").map((h) => h.text())).toEqual([
      "From the directory",
      "Your directory username, which you sign in with",
      "From the directory",
    ]);
    expect(w.text()).toContain(
      "Name and email are set in the directory. A change there shows here at your next sign-in.",
    );
    await field("Name").setValue("Someone Else");
    expect(w.get<HTMLButtonElement>("form.card button[type=submit]").element.disabled).toBe(true);
    expect(w.get(".alert-info[role=note]").text()).toBe(
      "Your password is managed by the directory. BillCycle checks it with the directory and never keeps it. Change it where you change your computer sign-in, or ask whoever looks after the directory.",
    );
    expect(w.find('input[type="password"]').exists()).toBe(false);
  });

  it("shows Emails to you to the Admins and Billing that are emailed", async () => {
    for (const me of [sam, { ...lee, role: "billing" as const, must_choose_password: false }]) {
      const w = await open(me);
      expect(w.findAll(".card-header h2").map((h) => h.text())).toContain("Emails to you");
      w.unmount();
    }
  });

  it("says how long a session lasts, as Settings › Staff sign-in has it", async () => {
    const sub = (w: Awaited<ReturnType<typeof open>>) =>
      w
        .findAll(".card-header")
        .find((h) => h.get("h2").text() === "Where you are signed in")!
        .get(".bc-sub")
        .text();
    let w = await open(sam);
    expect(sub(w)).toBe("A session ends after an hour unused, and after 12 hours at most.");
    w.unmount();
    useAdminSessionStore().rules = { ...FIRST_RULES, idle_minutes: 30, session_minutes: 8 * 60 };
    w = await open(sam);
    expect(sub(w)).toBe("A session ends after 30 minutes unused, and after 8 hours at most.");
    w.unmount();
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
