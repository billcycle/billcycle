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
  source: "local",
  directory_group: null,
  disabled: false,
  locked_until: null,
  temporary: null,
  two_step: false,
  last_sign_in_at: "2026-12-06T15:00:00Z",
  created_at: "2026-11-02T14:00:00Z",
  ...more,
});

function open(m: Member, me: Staff = sam, twoStep = false) {
  useAdminSessionStore().me = me;
  return mount(TeamMember, { props: { member: m, twoStep } });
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

  it("shows a directory account's role as its group gave it, with nothing to do but unlock", () => {
    const accounting = "CN=Accounting,OU=Groups,DC=example,DC=com";
    const how = (w: ReturnType<typeof open>) => w.get(".small.text-body-secondary:not(.text-truncate)").text();
    const role = (w: ReturnType<typeof open>) =>
      w
        .get(".bc-set-role")
        .findAll(":scope > div")
        .map((d) => d.text());
    let w = open(member({ source: "directory", role: "billing", directory_group: accounting }));
    expect(how(w)).toMatch(/^Directory · last signed in /);
    expect(w.find(".bi-diagram-3").exists()).toBe(true);
    expect(actions(w)).toEqual([]);
    expect(w.find("select").exists()).toBe(false);
    expect(role(w)).toEqual(["Billing", "from the directory group Accounting"]);
    w.unmount();

    w = open(member({ source: "directory", role: "", directory_group: null, locked_until: "2999-01-01T00:00:00Z" }));
    expect(actions(w)).toEqual(["Unlock"]);
    expect(w.get(".bc-set-role .badge").classes()).toContain("bg-warning-subtle");
    expect(role(w)).toEqual(["No group", "in none of the groups that give a role"]);
  });

  // While two-step sign-in is on, the row says whether they have set it up, and an Admin may reset it for somebody who
  // has, local or directory alike: the team asks whether to first.
  it("says whether two-step sign-in is set up, and offers to reset it while it is on", async () => {
    const two = (w: ReturnType<typeof open>) => w.find(".bc-set-two");
    // The column's words as they read: its label on a phone, and the chip, each followed by a space that does not
    // break.
    const said = (w: ReturnType<typeof open>) => two(w).text().replace(/\s+/g, " ");
    let w = open(member({ two_step: true }));
    expect(two(w).exists()).toBe(false);
    expect(actions(w)).not.toContain("Reset two-step");
    w.unmount();

    w = open(member({ two_step: true }), sam, true);
    expect(said(w)).toBe("Two-step Set up");
    expect(two(w).get(".badge").classes()).toContain("bg-success-subtle");
    expect(two(w).find(".bi-shield-check").exists()).toBe(true);
    expect(actions(w)).toEqual(["Reset password", "Set a temporary password", "Reset two-step", "Turn off"]);
    await w.findAll('[role="group"] button')[2]!.trigger("click");
    expect(w.emitted("resetTwoStep")).toEqual([[member({ two_step: true })]]);
    expect(fetchMock).not.toHaveBeenCalled();
    w.unmount();

    w = open(member({ source: "directory", role: "billing", two_step: true }), sam, true);
    expect(actions(w)).toEqual(["Reset two-step"]);
    w.unmount();

    w = open(member(), sam, true);
    expect(said(w)).toBe("Two-step Not yet");
    expect(two(w).get(".badge").classes()).toContain("bg-secondary-subtle");
    expect(actions(w)).not.toContain("Reset two-step");
    w.unmount();

    // Only somebody who may reset passwords resets two-step sign-in.
    expect(actions(open(member({ two_step: true }), teamOnly, true))).not.toContain("Reset two-step");
  });
});
