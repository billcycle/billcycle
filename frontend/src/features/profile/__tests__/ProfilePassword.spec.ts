// SPDX-License-Identifier: Apache-2.0
import { flushPromises, mount, type VueWrapper } from "@vue/test-utils";
import { afterEach, describe, expect, it } from "vitest";
import { createMemoryHistory, createRouter } from "vue-router";

import { lee, sam } from "@/__tests__/staff";
import ProfilePassword from "@/features/profile/components/ProfilePassword.vue";
import { FIRST_RULES, useAdminSessionStore, type Rules, type Staff } from "@/stores/adminSession";

let wrapper: VueWrapper | null = null;
afterEach(() => {
  wrapper?.unmount();
  wrapper = null;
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
