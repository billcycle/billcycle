// SPDX-License-Identifier: Apache-2.0
import { flushPromises, mount } from "@vue/test-utils";
import { afterEach, beforeEach, describe, expect, it, vi } from "vitest";
import { createMemoryHistory, createRouter } from "vue-router";

import { answer, asked, held, sent } from "@/__tests__/answer";
import { notices } from "@/__tests__/notices";
import { json, sam } from "@/__tests__/staff";
import type { Member } from "@/features/team/api";
import TeamMember from "@/features/team/components/TeamMember.vue";
import { useAdminSessionStore, type Staff } from "@/stores/adminSession";
import { useToastsStore } from "@/stores/toasts";

import { admin, jordan, member } from "./team";

const fetchMock = vi.fn<typeof fetch>();
beforeEach(() => vi.stubGlobal("fetch", fetchMock));
afterEach(() => {
  fetchMock.mockReset();
  vi.unstubAllGlobals();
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

  // how is how they stand, after whether their account is local.
  const how = (m: Member): string => open(m).get(".text-nowrap").text();
  it("says whether they have a temporary password to use, or need another, or never signed in", () => {
    const { temporary } = jordan;
    const later = { ...temporary!, expires_at: "2999-01-01T00:00:00Z" };
    expect(how(member({ temporary: later }))).toBe("has a temporary password to sign in with");
    // One set on the server may have no end.
    expect(how(member({ temporary: { ...later, expires_at: null } }))).toBe("has a temporary password to sign in with");
    expect(how(member({ temporary: { ...later, used_at: "2026-12-07T15:30:00Z" } }))).toBe(
      "needs a new temporary password",
    );
    expect(how(member({ temporary: { ...later, expires_at: "2026-12-06T15:00:00Z" } }))).toBe(
      "needs a new temporary password",
    );
    expect(how(member({ last_sign_in_at: null }))).toBe("not signed in yet");
  });

  it("changes a role, and puts it back when the server refuses", async () => {
    const w = open(member());
    const role = w.get("select");
    expect(role.attributes("aria-label")).toBe("Role for Lee Chen");
    fetchMock.mockResolvedValueOnce(json(member({ role: "billing" })));
    await role.setValue("billing");
    // One change at a time: the select waits for the answer.
    expect(role.element.disabled).toBe(true);
    await flushPromises();
    expect(sent(fetchMock, "PATCH /admin/team/2")).toEqual({ role: "billing" });
    expect(w.emitted("changed")).toEqual([[member({ role: "billing" })]]);
    expect(role.element.disabled).toBe(false);

    await w.setProps({ member: member({ role: "billing" }) });
    expect(role.element.value).toBe("billing");
    fetchMock.mockResolvedValueOnce(json({ error: "The last Admin stays an Admin.", code: "conflict" }, 409));
    await role.setValue("viewer");
    await flushPromises();
    expect(role.element.value).toBe("billing");
    expect(useToastsStore().items.map((toast) => [toast.kind, toast.message])).toEqual([
      ["danger", "The last Admin stays an Admin."],
    ]);
    expect(w.emitted("changed")).toHaveLength(1);
  });

  it("says whose reset link could not be sent once Team has been left", async () => {
    const late = held();
    answer(fetchMock, { "POST /admin/team/2/password-resets": late.answer });
    const w = open(member());
    await w.get('[role="group"] button').trigger("click");
    w.unmount();
    await late.give(json({ error: "internal error", code: "internal_error" }, 500));
    expect(notices()).toEqual(["Lee Chen Something went wrong on the server. Try again in a moment."]);
  });

  it("offers Admin to those who may make one, and keeps an Admin's own role in the list", () => {
    const offered = (m: Member, me: Staff) =>
      open(m, me)
        .findAll<HTMLOptionElement>("option")
        .filter((o) => !o.element.disabled)
        .map((o) => o.text());
    expect(offered(member(), sam)).toEqual(["Admin", "Billing", "Staff", "Viewer"]);
    expect(offered(member(), teamOnly)).toEqual(["Billing", "Staff", "Viewer"]);
    expect(offered(member({ role: "admin" }), teamOnly)).toEqual(["Admin", "Billing", "Staff", "Viewer"]);
  });

  it("turns somebody off, and on again", async () => {
    const w = open(member());
    fetchMock.mockResolvedValueOnce(json(member({ disabled: true })));
    await w.findAll('[role="group"] button').at(-1)!.trigger("click");
    await flushPromises();
    expect(sent(fetchMock, "PATCH /admin/team/2")).toEqual({ disabled: true });
    expect(w.emitted("changed")).toEqual([[member({ disabled: true })]]);
    expect(w.find(".bc-chips").exists()).toBe(false);

    await w.setProps({ member: member({ disabled: true }) });
    expect(w.get(".bc-chips").text()).toBe("Turned off");
    expect(actions(w)).toEqual(["Set a temporary password", "Turn on"]);
    fetchMock.mockResolvedValueOnce(json(member()));
    await w.findAll('[role="group"] button').at(-1)!.trigger("click");
    await flushPromises();
    expect(sent(fetchMock, "PATCH /admin/team/2")).toEqual({ disabled: false });
    expect(w.emitted("changed")!.at(-1)).toEqual([member()]);
  });

  it("unlocks somebody locked out, until then said with the time", async () => {
    // Tomorrow, as the page's clock has it: the time alone is said, as a lock is minutes long.
    const until = new Date(Date.now() + 86_400_000);
    until.setHours(16, 5, 0, 0);
    const w = open(member({ locked_until: until.toISOString() }));
    expect(w.get(".bc-chips").text()).toBe("Locked until 4:05 PM");
    fetchMock.mockResolvedValueOnce(json(member()));
    await w
      .findAll('[role="group"] button')
      .find((b) => b.text() === "Unlock")!
      .trigger("click");
    await flushPromises();
    expect(asked(fetchMock)).toEqual(["DELETE /admin/team/2/lock"]);
    expect(w.emitted("changed")).toEqual([[member()]]);

    // A lock that has run out is one no longer, whatever the list still says.
    await w.setProps({ member: member({ locked_until: "2026-12-06T15:00:00Z" }) });
    expect(w.find(".bc-chips").exists()).toBe(false);
    expect(actions(w)).not.toContain("Unlock");
  });

  it("sets a temporary password, and hands it on to be shown", async () => {
    const w = open(member());
    const given = { member: member({ temporary: jordan.temporary }), temporary_password: "amber-field", signed_out: 1 };
    fetchMock.mockResolvedValueOnce(json(given, 201));
    await w.findAll('[role="group"] button')[1]!.trigger("click");
    await flushPromises();
    expect(asked(fetchMock)).toEqual(["POST /admin/team/2/temporary-password"]);
    expect(w.emitted("given")).toEqual([[given]]);
  });

  it("offers whoever is signed in their profile, and nothing to change of their own", async () => {
    const router = createRouter({
      history: createMemoryHistory(),
      routes: [{ path: "/profile", name: "admin-profile", component: { template: "<p>page</p>" } }],
    });
    useAdminSessionStore().me = sam;
    const w = mount(TeamMember, { props: { member: admin, twoStep: false }, global: { plugins: [router] } });
    expect(w.get(".fw-semibold").text()).toMatch(/^Sam Ortiz\s+\(you\)$/);
    expect(actions(w as ReturnType<typeof open>)).toEqual([]);
    const profile = w.get('[role="group"] a');
    expect([profile.text(), profile.attributes("href")]).toEqual(["Your profile", "/profile"]);
    expect(w.get("select").element.disabled).toBe(true);
  });
});
