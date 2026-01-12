// SPDX-License-Identifier: Apache-2.0
import { flushPromises, mount } from "@vue/test-utils";
import { afterEach, beforeEach, describe, expect, it, vi } from "vitest";
import { createMemoryHistory, createRouter } from "vue-router";

import { json, lee, sam } from "@/__tests__/staff";
import SignInView from "@/features/signin/SignInView.vue";

const fetchMock = vi.fn<typeof fetch>();
beforeEach(() => vi.stubGlobal("fetch", fetchMock));
afterEach(() => {
  fetchMock.mockReset();
  vi.unstubAllGlobals();
  vi.useRealTimers();
});

const Blank = { template: "<p>page</p>" };

async function signInAs(username: string, password: string, next = "") {
  const router = createRouter({
    history: createMemoryHistory(),
    routes: [
      { path: "/sign-in", name: "admin-sign-in", component: SignInView },
      { path: "/password", name: "admin-password", component: Blank },
      { path: "/:rest(.*)*", component: Blank },
    ],
  });
  await router.push(`/sign-in${next ? `?next=${next}` : ""}`);
  const wrapper = mount(SignInView, { global: { plugins: [router] } });
  await wrapper.get('input[autocomplete="username"]').setValue(username);
  await wrapper.get('input[type="password"]').setValue(password);
  await wrapper.get("form").trigger("submit");
  await flushPromises();
  return { wrapper, router };
}

describe("staff sign-in", () => {
  it("goes to the page the link asked for", async () => {
    fetchMock.mockResolvedValue(json({ staff: sam }, 201));
    const { router } = await signInAs("SOrtiz ", "harbor-lantern-26-fig", "/settings/team");
    expect(router.currentRoute.value.fullPath).toBe("/settings/team");
    expect(JSON.parse(fetchMock.mock.calls[0]![1]!.body as string).username).toBe("SOrtiz");
  });

  it("goes to choosing a password, for a temporary one", async () => {
    fetchMock.mockResolvedValue(json({ staff: lee }, 201));
    const { router } = await signInAs("lchen", "maple-orbit-73-lantern", "/settings/team");
    expect(router.currentRoute.value.name).toBe("admin-password");
  });

  it("says a wrong username or password in one message, and empties the password", async () => {
    fetchMock.mockResolvedValue(json({ error: "x", code: "invalid_credentials" }, 401));
    const { wrapper } = await signInAs("sortiz", "wrong-but-long-enough");
    expect(wrapper.get('[role="alert"]').text()).toBe(
      "That username and password do not match. Check both and try again.",
    );
    expect(wrapper.text()).toContain("Five wrong tries in a row lock the account for 15 minutes.");
    expect((wrapper.get('input[type="password"]').element as HTMLInputElement).value).toBe("");
  });

  it("says until when an account is locked, takes nothing until then, and opens again after", async () => {
    vi.useFakeTimers({ toFake: ["setTimeout", "clearTimeout", "Date"] });
    vi.setSystemTime(new Date(2026, 11, 7, 9, 52));
    const until = new Date(2026, 11, 7, 10, 7).toISOString();
    fetchMock.mockResolvedValue(json({ error: "x", code: "account_locked", details: { until } }, 423));
    const { wrapper } = await signInAs("lchen", "wrong-but-long-enough");
    expect(wrapper.get('[role="alert"]').text()).toContain("It unlocks by itself at 10:07 AM");
    expect(wrapper.get('button[type="submit"]').attributes("disabled")).toBeDefined();
    expect(wrapper.get('input[autocomplete="username"]').attributes("disabled")).toBeDefined();
    vi.advanceTimersByTime(15 * 60 * 1000);
    await flushPromises();
    expect(wrapper.find('[role="alert"]').exists()).toBe(false);
  });

  it("says who set a temporary password that has expired, and who can set a new one", async () => {
    fetchMock.mockResolvedValue(
      json(
        {
          error: "x",
          code: "temporary_password_expired",
          details: {
            set_by: "Sam Ortiz",
            set_at: new Date(2026, 11, 2, 9, 0).toISOString(),
            email: "lee@harborpine.example",
          },
        },
        401,
      ),
    );
    const { wrapper } = await signInAs("lchen", "maple-orbit-73-lantern");
    expect(wrapper.get("h1").text()).toBe("This temporary password has expired");
    expect(wrapper.text()).toContain("Sam Ortiz set it for lee@harborpine.example on Dec 2.");
    expect(wrapper.text()).toContain("Ask Sam Ortiz, or another Admin, to set a new one in Settings › Team.");
    await wrapper.get("button").trigger("click");
    expect(wrapper.get("h1").text()).toBe("Staff sign-in");
  });

  it("names nobody for a temporary password set on the server", async () => {
    fetchMock.mockResolvedValue(
      json(
        {
          error: "x",
          code: "temporary_password_expired",
          details: { set_by: "", set_at: new Date(2026, 11, 2, 9, 0).toISOString(), email: "lee@harborpine.example" },
        },
        401,
      ),
    );
    const { wrapper } = await signInAs("lchen", "maple-orbit-73-lantern");
    expect(wrapper.text()).toContain("It was set for lee@harborpine.example on Dec 2.");
    expect(wrapper.text()).toContain("Ask an Admin to set a new one in Settings › Team.");
  });
});
