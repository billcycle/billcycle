// SPDX-License-Identifier: Apache-2.0
import { flushPromises, mount } from "@vue/test-utils";
import { afterEach, beforeEach, describe, expect, it, vi } from "vitest";

import { json, lee, sam } from "@/__tests__/staff";
import type { Member } from "@/features/team/api";
import TeamMember from "@/features/team/components/TeamMember.vue";
import { useAdminSessionStore, type Staff } from "@/stores/adminSession";
import { useToastsStore } from "@/stores/toasts";

const fetchMock = vi.fn<typeof fetch>();
beforeEach(() => vi.stubGlobal("fetch", fetchMock));
afterEach(() => {
  fetchMock.mockReset();
  vi.unstubAllGlobals();
});

// Lee on the team, as Team lists them: turned on, with an address, signed in with a password of their own.
const member = (more: Partial<Member> = {}): Member => ({
  id: lee.id,
  username: lee.username,
  name: lee.name,
  email: lee.email,
  role: "staff",
  disabled: false,
  locked_until: null,
  temporary: null,
  last_sign_in_at: "2026-12-06T15:00:00Z",
  created_at: "2026-11-02T14:00:00Z",
  ...more,
});

function open(m: Member, me: Staff = sam) {
  useAdminSessionStore().me = me;
  return mount(TeamMember, { props: { member: m } });
}
// An Admin of the team who may not reset passwords, as a role made so might be.
const teamOnly: Staff = { ...sam, permissions: ["settings.read", "settings.team"] };
const actions = (w: ReturnType<typeof open>) =>
  w
    .get('[role="group"]')
    .findAll("button")
    .map((b) => b.text());

describe("a person on Team", () => {
  it("emails a reset link, and says where it went", async () => {
    const w = open(member());
    expect(actions(w)).toEqual(["Reset password", "Set a temporary password", "Turn off"]);
    fetchMock.mockResolvedValueOnce(
      json({ member: member({ role: "billing" }), sent_to: "lee@harborpine.example", minutes: 15 }, 201),
    );
    await w.get('[role="group"] button').trigger("click");
    await flushPromises();
    const [path, init] = fetchMock.mock.calls[0]!;
    expect([String(path), init!.method]).toEqual(["/api/v1/admin/team/2/password-resets", "POST"]);
    expect(useToastsStore().items.map((toast) => [toast.kind, toast.message])).toEqual([
      ["success", "A reset link is on its way to lee@harborpine.example. It works once, within 15 minutes."],
    ]);
    expect(w.emitted("changed")).toEqual([[member({ role: "billing" })]]);
  });

  it("says what the server refused", async () => {
    const w = open(member());
    fetchMock.mockResolvedValueOnce(
      json({ error: "Lee Chen is turned off. Turn them on first.", code: "conflict" }, 409),
    );
    await w.get('[role="group"] button').trigger("click");
    await flushPromises();
    expect(useToastsStore().items.map((toast) => [toast.kind, toast.message])).toEqual([
      ["danger", "Lee Chen is turned off. Turn them on first."],
    ]);
    expect(w.emitted("changed")).toBeUndefined();
  });

  it.each([
    ["turned off", member({ disabled: true }), sam],
    ["with no address", member({ email: "" }), sam],
    ["for somebody who may not reset passwords", member(), teamOnly],
  ])("offers no reset link to somebody %s", (_, m, me) => {
    expect(actions(open(m, me))).not.toContain("Reset password");
  });
});
