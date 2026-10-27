// SPDX-License-Identifier: Apache-2.0
import { flushPromises, mount, type VueWrapper } from "@vue/test-utils";
import { afterEach, beforeEach, describe, expect, it, vi } from "vitest";
import { createMemoryHistory, createRouter, type Router } from "vue-router";

import { answer, asked, sent, type Answers } from "@/__tests__/answer";
import { json, lee } from "@/__tests__/staff";
import FirstPasswordView from "@/features/signin/FirstPasswordView.vue";
import { FIRST_RULES, useAdminSessionStore, type Rules, type Staff } from "@/stores/adminSession";

const fetchMock = vi.fn<typeof fetch>();
let wrapper: VueWrapper | null = null;
beforeEach(() => vi.stubGlobal("fetch", fetchMock));
afterEach(() => {
  wrapper?.unmount();
  wrapper = null;
  fetchMock.mockReset();
  vi.unstubAllGlobals();
  vi.useRealTimers();
});

let router: Router;
// open is the page Lee sees, signed in with the temporary password Sam Ortiz set, with staff signing in by rules.
async function open(rules: Rules = { ...FIRST_RULES }, me: Staff = lee) {
  const session = useAdminSessionStore();
  session.me = me;
  session.rules = rules;
  const Blank = { template: "<p>page</p>" };
  router = createRouter({
    history: createMemoryHistory(),
    routes: [
      { path: "/password", name: "admin-password", component: FirstPasswordView },
      { path: "/", name: "admin-home", component: Blank },
      { path: "/sign-in", name: "admin-sign-in", component: Blank },
    ],
  });
  await router.push("/password");
  wrapper = mount(FirstPasswordView, { global: { plugins: [router] } });
  await flushPromises();
  return wrapper;
}

const rules = (w: VueWrapper) =>
  w
    .get("main")
    .findAll("ul li")
    .map((li) => li.text());

describe("choosing a first password", () => {
  it("lists the rules Staff sign-in sets, as the session says them", async () => {
    const w = await open({ ...FIRST_RULES });
    expect(w.get("h1").text()).toBe("Choose your password");
    expect(rules(w)).toEqual(["At least 12 characters", "Not your temporary password", "Not a common password"]);
    w.unmount();

    // Longer, and with common passwords allowed, which is then no rule to list.
    const longer = await open({ ...FIRST_RULES, password_length: 24, refuse_common: false });
    expect(rules(longer)).toEqual(["At least 24 characters", "Not your temporary password"]);
    await longer.get('input[autocomplete="new-password"]').setValue("quiet-ledger-maple-77");
    expect(rules(longer)[0]).toBe("At least 24 characters: 21 so far");
  });

  it("marks the new password while it is too short, and not before anything is typed or once it is long enough", async () => {
    fetchMock.mockResolvedValue(new Response(JSON.stringify({ is_common: false, is_temporary: false })));
    const w = await open({ ...FIRST_RULES });
    const field = () => w.get('input[autocomplete="new-password"]');
    const marked = () => field().classes().includes("is-invalid");
    expect(marked()).toBe(false);
    for (const [typed, want] of [
      ["harbor26", true],
      ["quiet-ledger-maple-77", false],
      ["", false],
    ] as const) {
      await field().setValue(typed);
      expect(marked(), typed).toBe(want);
    }
    // The meter and the rule say why, as the drawing has them beside the marked field.
    await field().setValue("harbor26");
    expect(w.get(".progress-bar").classes()).toContain("bg-danger");
    expect(rules(w)[0]).toBe("At least 12 characters: 8 so far");
  });

  const CHECK = "POST /admin/first-password/checks";
  const CHOOSE = "PUT /admin/first-password";
  const OUT = "DELETE /admin/sessions/current";
  const save = (w: VueWrapper) => w.get<HTMLButtonElement>('button[type="submit"]');
  const copies = (w: VueWrapper) => w.findAll<HTMLInputElement>('input[autocomplete="new-password"]');
  // typed is the page with the new password typed, and typed again as again, and the server asked of it once the
  // typing has paused.
  async function typed(answers: Answers, again = "quiet-ledger-maple-77"): Promise<VueWrapper> {
    vi.useFakeTimers({ toFake: ["setTimeout", "clearTimeout"] });
    answer(fetchMock, { [CHECK]: { is_temporary: false, is_common: false }, ...answers });
    const w = await open();
    await copies(w)[0]!.setValue("quiet-ledger-maple-77");
    await copies(w)[1]!.setValue(again);
    vi.advanceTimersByTime(300);
    await flushPromises();
    return w;
  }

  it("saves a password that meets the rules, typed twice, and goes on to admin", async () => {
    const chosen: Staff = { ...lee, must_choose_password: false, password_changed_at: "2026-12-07T15:00:00Z" };
    const w = await typed({ [CHOOSE]: { staff: chosen } });
    expect(sent(fetchMock, CHECK)).toEqual({ password: "quiet-ledger-maple-77" });
    expect([save(w).text(), save(w).element.disabled]).toEqual(["Save and go on", false]);
    await w.get("form").trigger("submit");
    await flushPromises();
    expect(sent(fetchMock, CHOOSE)).toEqual({ password: "quiet-ledger-maple-77" });
    expect(useAdminSessionStore().me).toEqual(chosen);
    expect(router.currentRoute.value.name).toBe("admin-home");
  });

  it("waits while the two copies do not match, and says so under the second until they do", async () => {
    const w = await typed({}, "quiet-ledger-maple-7");
    const said = () => w.find(".invalid-feedback");
    expect(said().text()).toBe("The two copies do not match.");
    expect(copies(w)[1]!.attributes("aria-describedby")).toBe(said().attributes("id"));
    expect(save(w).element.disabled).toBe(true);
    await copies(w)[1]!.setValue("quiet-ledger-maple-77");
    expect(said().exists()).toBe(false);
    expect(copies(w)[1]!.attributes("aria-describedby")).toBeUndefined();
    expect(save(w).element.disabled).toBe(false);
  });

  it("says under the new password what the server refused of it, and stays", async () => {
    const error = "That is your temporary password. Choose another.";
    const w = await typed({ [CHOOSE]: () => json({ error, code: "validation_failed" }, 422) });
    await w.get("form").trigger("submit");
    await flushPromises();
    const said = w.get(".invalid-feedback");
    expect(said.text()).toBe(error);
    expect(copies(w)[0]!.classes()).toContain("is-invalid");
    expect(copies(w)[0]!.attributes("aria-describedby")).toBe(said.attributes("id"));
    expect(router.currentRoute.value.name).toBe("admin-password");
    expect(save(w).element.disabled).toBe(false);
  });

  it("names nobody for a temporary password set on the server", async () => {
    const w = await open(undefined, { ...lee, temporary_set_by: undefined });
    expect(w.get("h1 + p").text()).toBe(
      "You signed in with a temporary password. Choose your own to go on. The temporary one stops working when you do.",
    );
  });

  // The server not told, as with no connection, is no reason to keep somebody on the page: the session is forgotten
  // here either way.
  it.each<[string, () => Response]>([
    ["", () => new Response(null, { status: 204 })],
    [", though the server could not be told", () => json({ error: "internal error", code: "internal_error" }, 500)],
  ])("signs out for somebody who is not who the session says%s", async (_what, out) => {
    answer(fetchMock, { [OUT]: out });
    const w = await open();
    await w
      .findAll("button")
      .find((b) => b.text() === "Sign out")!
      .trigger("click");
    await flushPromises();
    expect(asked(fetchMock)).toEqual([OUT]);
    expect(useAdminSessionStore().me).toBeNull();
    expect(router.currentRoute.value.name).toBe("admin-sign-in");
  });
});
