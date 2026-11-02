// SPDX-License-Identifier: Apache-2.0
import { flushPromises, mount, type VueWrapper } from "@vue/test-utils";
import { afterEach, beforeEach, describe, expect, it, vi } from "vitest";
import { createMemoryHistory, createRouter } from "vue-router";

import { answer, asked, sent } from "@/__tests__/answer";
import { json, lee, sam } from "@/__tests__/staff";
import type { Session } from "@/features/profile/api";
import ProfilePassword from "@/features/profile/components/ProfilePassword.vue";
import { FIRST_RULES, useAdminSessionStore, type Rules, type Staff } from "@/stores/adminSession";
import { useToastsStore } from "@/stores/toasts";

const fetchMock = vi.fn<typeof fetch>();
beforeEach(() => vi.stubGlobal("fetch", fetchMock));
let wrapper: VueWrapper | null = null;
afterEach(() => {
  wrapper?.unmount();
  wrapper = null;
  fetchMock.mockReset();
  vi.unstubAllGlobals();
});

// open is the password card of me, with staff signing in by rules.
async function open(me: Staff, rules: Rules = { ...FIRST_RULES }) {
  const session = useAdminSessionStore();
  session.me = me;
  session.rules = rules;
  const Blank = { template: "<p>page</p>" };
  const router = createRouter({
    history: createMemoryHistory(),
    routes: [
      { path: "/profile", name: "admin-profile", component: Blank },
      { path: "/settings/signin", name: "admin-settings-signin", component: Blank },
    ],
  });
  await router.push("/profile");
  wrapper = mount(ProfilePassword, { props: { me }, global: { plugins: [router] } });
  await flushPromises();
  return wrapper;
}

const help = (w: VueWrapper) => w.get('input[autocomplete="new-password"]').element.getAttribute("aria-describedby");

describe("your password", () => {
  it("says the rules a new one is held to, as Staff sign-in sets them, and leads there", async () => {
    const w = await open(sam);
    const line = w.get(`#${help(w)}`);
    expect(line.text()).toBe(
      "At least 12 characters. Common and leaked passwords are refused; Staff sign-in sets the rules.",
    );
    expect(line.get("a").attributes("href")).toBe("/settings/signin");
    w.unmount();

    const longer = await open(sam, { ...FIRST_RULES, password_length: 20, refuse_common: false });
    expect(longer.get(`#${help(longer)}`).text()).toBe("At least 20 characters; Staff sign-in sets the rules.");
  });

  it("names the page without a link for a role that cannot open it", async () => {
    const w = await open({ ...lee, must_choose_password: false });
    const line = w.get(`#${help(w)}`);
    expect(line.text()).toBe(
      "At least 12 characters. Common and leaked passwords are refused; Staff sign-in sets the rules.",
    );
    expect(line.find("a").exists()).toBe(false);
  });
});

describe("changing your password", () => {
  const PUT = "PUT /admin/profile/password";
  const session = (id: number, device: Session["device"]): Session => ({
    id,
    created_at: "2026-12-05T14:00:00Z",
    last_seen_at: "2026-12-07T14:00:00Z",
    ip_address: "203.0.113.9",
    device,
    current: false,
  });
  const field = (w: VueWrapper, label: string) =>
    w.get<HTMLInputElement>(
      `[id="${w
        .findAll("label")
        .find((l) => l.text() === label)!
        .attributes("for")}"]`,
    );
  // said is what is said under a field, nothing when it is not marked.
  const said = (w: VueWrapper, label: string) => {
    const under = field(w, label).element.parentElement!.querySelector(".invalid-feedback");
    return field(w, label).classes().includes("is-invalid") ? under!.textContent : null;
  };
  async function type(w: VueWrapper, current: string, next: string, again = next): Promise<void> {
    await field(w, "Current password").setValue(current);
    await field(w, "New password").setValue(next);
    await field(w, "Type it again").setValue(again);
  }
  async function change(w: VueWrapper): Promise<void> {
    await w.get("form").trigger("submit");
    await flushPromises();
  }

  it.each<[string, Session[], string | undefined]>([
    ["nowhere else", [], undefined],
    ["on a phone", [session(8, "phone")], "You were signed out on your phone."],
    ["on two others", [session(8, "phone"), session(9, "computer")], "You were signed out on 2 other devices."],
  ])("changes it, and says where else it signed out: %s", async (_where, ended, detail) => {
    answer(fetchMock, { [PUT]: { signed_out: ended } });
    const w = await open(sam);
    expect(w.get(".bc-sub").text()).toBe("Changed Nov 2");
    await type(w, "harbor-lantern-41", "quiet-ledger-maple-77");
    await change(w);
    expect(sent(fetchMock, PUT)).toEqual({
      current_password: "harbor-lantern-41",
      new_password: "quiet-ledger-maple-77",
    });
    expect(useToastsStore().items.map((toast) => [toast.kind, toast.message, toast.detail])).toEqual([
      ["success", "Password changed.", detail],
    ]);
    expect(w.emitted("changed")).toEqual([[ended]]);
    // Nothing of either password is left in the form.
    expect(w.findAll<HTMLInputElement>('input[type="password"]').map((i) => i.element.value)).toEqual(["", "", ""]);
    expect(w.get(".bc-sub").text()).toBe("Changed just now");
  });

  it("says nothing of when it was changed for an account that has none it chose", async () => {
    const w = await open({ ...lee, must_choose_password: false });
    expect(w.find(".bc-sub").exists()).toBe(false);
  });

  it("sends nothing while the two copies do not match, and says so until they do", async () => {
    answer(fetchMock, { [PUT]: { signed_out: [] } });
    const w = await open(sam);
    await type(w, "harbor-lantern-41", "quiet-ledger-maple-77", "quiet-ledger-maple-7");
    expect(said(w, "Type it again")).toBe("The two copies do not match.");
    await change(w);
    expect(asked(fetchMock)).toEqual([]);
    expect(said(w, "Type it again")).toBe("The two copies do not match.");
    await field(w, "Type it again").setValue("quiet-ledger-maple-77");
    expect(said(w, "Type it again")).toBeNull();
    await change(w);
    expect(asked(fetchMock)).toEqual([PUT]);
  });

  it.each([
    ["Current password", "current_password", "That is not your password."],
    ["New password", "new_password", "A password needs at least 12 characters."],
  ])("says under %s what the server refused of it, and keeps what was typed", async (label, name, error) => {
    answer(fetchMock, { [PUT]: () => json({ error, code: "validation_failed", details: { field: name } }, 422) });
    const w = await open(sam);
    await type(w, "harbor-lantern-14", "maple-77");
    await change(w);
    expect(said(w, label)).toBe(error);
    expect(w.findAll(".is-invalid")).toHaveLength(1);
    expect(w.find('[role="alert"]').exists()).toBe(false);
    expect(field(w, "New password").element.value).toBe("maple-77");
    expect(useToastsStore().items).toEqual([]);
    expect(w.get(".bc-sub").text()).toBe("Changed Nov 2");
    expect(w.get<HTMLButtonElement>('button[type="submit"]').element.disabled).toBe(false);
  });

  it("says over the button what else kept it from being changed", async () => {
    const error = "This account is locked for now: 10 wrong passwords were typed in a row.";
    answer(fetchMock, { [PUT]: () => json({ error, code: "account_locked" }, 423) });
    const w = await open(sam);
    await type(w, "harbor-lantern-14", "quiet-ledger-maple-77");
    await change(w);
    expect(w.get('[role="alert"]').text()).toBe(error);
    expect(w.findAll(".is-invalid")).toHaveLength(0);
  });
});
