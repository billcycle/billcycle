// SPDX-License-Identifier: Apache-2.0
import { flushPromises, mount, type VueWrapper } from "@vue/test-utils";
import { afterEach, beforeEach, describe, expect, it, vi } from "vitest";
import { createMemoryHistory, createRouter } from "vue-router";

import { lee } from "@/__tests__/staff";
import FirstPasswordView from "@/features/signin/FirstPasswordView.vue";
import { FIRST_RULES, useAdminSessionStore, type Rules } from "@/stores/adminSession";

const fetchMock = vi.fn<typeof fetch>();
let wrapper: VueWrapper | null = null;
beforeEach(() => vi.stubGlobal("fetch", fetchMock));
afterEach(() => {
  wrapper?.unmount();
  wrapper = null;
  fetchMock.mockReset();
  vi.unstubAllGlobals();
});

// open is the page Lee sees, signed in with the temporary password Sam Ortiz set, with staff signing in by rules.
async function open(rules: Rules) {
  const session = useAdminSessionStore();
  session.me = lee;
  session.rules = rules;
  const Blank = { template: "<p>page</p>" };
  const router = createRouter({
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
});
