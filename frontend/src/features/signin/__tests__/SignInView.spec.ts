// SPDX-License-Identifier: Apache-2.0
import { flushPromises, mount } from "@vue/test-utils";
import { afterEach, beforeEach, describe, expect, it, vi } from "vitest";
import { createMemoryHistory, createRouter } from "vue-router";

import { json, lee, sam } from "@/__tests__/staff";
import CustomersSignIn from "@/features/signin/components/CustomersSignIn.vue";
import SignInView from "@/features/signin/SignInView.vue";

const fetchMock = vi.fn<typeof fetch>();
// Days are said as this year's, which leaves the year out, so the clock is held at a day in the year they are of.
beforeEach(() => {
  vi.stubGlobal("fetch", fetchMock);
  vi.setSystemTime(new Date(2026, 11, 8, 12, 0));
});
afterEach(() => {
  fetchMock.mockReset();
  vi.unstubAllGlobals();
  vi.useRealTimers();
});

const Blank = { template: "<p>page</p>" };

async function open(path = "/sign-in") {
  const router = createRouter({
    history: createMemoryHistory(),
    routes: [
      { path: "/sign-in", name: "admin-sign-in", component: SignInView },
      { path: "/password", name: "admin-password", component: Blank },
      { path: "/forgot", name: "admin-forgot", component: Blank },
      { path: "/:rest(.*)*", component: Blank },
    ],
  });
  await router.push(path);
  return { wrapper: mount(SignInView, { global: { plugins: [router] } }), router };
}

async function signInAs(username: string, password: string, next = "") {
  const { wrapper, router } = await open(`/sign-in${next ? `?next=${next}` : ""}`);
  await wrapper.get('input[autocomplete="username"]').setValue(username);
  await wrapper.get('input[type="password"]').setValue(password);
  await wrapper.get("form").trigger("submit");
  await flushPromises();
  return { wrapper, router };
}

describe("staff sign-in", () => {
  it("says under the card where customers sign in", async () => {
    const { wrapper } = await open();
    expect(wrapper.findComponent(CustomersSignIn).exists()).toBe(true);
    expect(wrapper.find(".card").findComponent(CustomersSignIn).exists()).toBe(false);
  });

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
    fetchMock.mockResolvedValue(
      json({ error: "x", code: "invalid_credentials", details: { tries: 5, minutes: 15 } }, 401),
    );
    const { wrapper } = await signInAs("sortiz", "wrong-but-long-enough");
    expect(wrapper.get('[role="alert"]').text()).toBe(
      "That username and password do not match. Check both and try again.",
    );
    const help = wrapper.get(".form-text");
    expect(help.text()).toBe("After 5 wrong tries in a row, the account is locked for 15 minutes.");
    expect(wrapper.get('input[type="password"]').attributes("aria-describedby")).toBe(help.attributes("id"));
    expect((wrapper.get('input[type="password"]').element as HTMLInputElement).value).toBe("");
  });

  it("says the lock as Staff sign-in sets it, and nothing of one the server did not say", async () => {
    // Whole hours are said in hours, and one of them as a sentence says it.
    for (const [minutes, length] of [
      [1440, "24 hours"],
      [60, "an hour"],
    ] as const) {
      fetchMock.mockResolvedValue(
        json({ error: "x", code: "invalid_credentials", details: { tries: 3, minutes } }, 401),
      );
      const { wrapper } = await signInAs("sortiz", "wrong-but-long-enough");
      expect(wrapper.get(".form-text").text()).toBe(
        `After 3 wrong tries in a row, the account is locked for ${length}.`,
      );
      wrapper.unmount();
    }

    fetchMock.mockResolvedValue(json({ error: "x", code: "invalid_credentials" }, 401));
    const unsaid = (await signInAs("sortiz", "wrong-but-long-enough")).wrapper;
    expect(unsaid.find(".form-text").exists()).toBe(false);
    expect(unsaid.get('input[type="password"]').attributes("aria-describedby")).toBeUndefined();
  });

  it("says over the form what else kept somebody out, and keeps what was typed for another try", async () => {
    fetchMock.mockResolvedValueOnce(
      json({ error: "Too many wrong passwords have come from your network.", code: "rate_limited" }, 429),
    );
    const { wrapper, router } = await signInAs("sortiz", "harbor-lantern-26-fig");
    expect(wrapper.get('[role="alert"]').text()).toBe("Too many wrong passwords have come from your network.");
    const password = wrapper.get<HTMLInputElement>('input[type="password"]');
    expect([password.element.value, password.classes().includes("is-invalid")]).toEqual([
      "harbor-lantern-26-fig",
      false,
    ]);
    fetchMock.mockResolvedValueOnce(json({ staff: sam }, 201));
    await wrapper.get("form").trigger("submit");
    await flushPromises();
    expect(router.currentRoute.value.path).toBe("/");
  });

  it("says until when an account is locked, takes nothing until then, and opens again after", async () => {
    vi.useFakeTimers({ toFake: ["setTimeout", "clearTimeout", "Date"] });
    vi.setSystemTime(new Date(2026, 11, 7, 9, 52));
    const until = new Date(2026, 11, 7, 10, 7).toISOString();
    fetchMock.mockResolvedValue(json({ error: "x", code: "account_locked", details: { until, tries: 3 } }, 423));
    const { wrapper } = await signInAs("lchen", "wrong-but-long-enough");
    expect(wrapper.get('[role="alert"]').text()).toBe(
      "This account is locked for now. It was locked after 3 wrong passwords in a row. It unlocks by itself at 10:07 AM, or an Admin can unlock it now in Settings › Team.",
    );
    expect(wrapper.get('button[type="submit"]').attributes("disabled")).toBeDefined();
    expect(wrapper.get('input[autocomplete="username"]').attributes("disabled")).toBeDefined();
    vi.advanceTimersByTime(15 * 60 * 1000);
    await flushPromises();
    expect(wrapper.find('[role="alert"]').exists()).toBe(false);
  });

  it("says who set a temporary password that has expired, for how long it worked, and who can set a new one", async () => {
    fetchMock.mockResolvedValue(
      json(
        {
          error: "x",
          code: "temporary_password_expired",
          details: {
            set_by: "Sam Ortiz",
            set_at: new Date(2026, 11, 2, 9, 0).toISOString(),
            email: "lee@harborpine.example",
            minutes: 48 * 60,
          },
        },
        401,
      ),
    );
    const { wrapper } = await signInAs("lchen", "maple-orbit-73-lantern");
    expect(wrapper.get("h1").text()).toBe("This temporary password has expired");
    expect(wrapper.text()).toContain(
      "Sam Ortiz set it for lee@harborpine.example on Dec 2. A temporary password works once, within 48 hours.",
    );
    expect(wrapper.text()).toContain(
      "Ask Sam Ortiz, or another Admin, to set a new one in Settings › Team. Or have a reset link emailed to you, to choose your own.",
    );
    expect(
      wrapper
        .get(".card")
        .findAll("button")
        .map((b) => b.text()),
    ).toEqual(["Email me a reset link", "Back to sign-in"]);
    await wrapper.get(".card").findAll("button")[1]!.trigger("click");
    expect(wrapper.get("h1").text()).toBe("Staff sign-in");
  });

  it("emails a reset link in place of an expired temporary password, and says where it went", async () => {
    fetchMock.mockResolvedValueOnce(
      json(
        {
          error: "x",
          code: "temporary_password_expired",
          details: { set_by: "Sam Ortiz", set_at: "2026-12-02T14:00:00Z", email: "lee@harborpine.example" },
        },
        401,
      ),
    );
    const { wrapper } = await signInAs(" lchen", "maple-orbit-73-lantern");
    fetchMock.mockResolvedValueOnce(json({ minutes: 15 }));
    await wrapper.get("button.btn-primary").trigger("click");
    await flushPromises();
    const [path, init] = fetchMock.mock.calls[1]!;
    expect([String(path), init!.method, JSON.parse(String(init!.body))]).toEqual([
      "/api/v1/admin/password-resets",
      "POST",
      { username: "lchen" },
    ]);
    expect(wrapper.get('[role="status"]').text()).toBe(
      "A reset link is on its way to lee@harborpine.example. It works once, within 15 minutes.",
    );
    expect(wrapper.get("button.btn-primary").text()).toBe("Send it again");

    fetchMock.mockResolvedValueOnce(
      json({ error: "Too many reset links were asked for. Try again later.", code: "rate_limited" }, 429),
    );
    await wrapper.get("button.btn-primary").trigger("click");
    await flushPromises();
    expect(wrapper.get('[role="alert"]').text()).toBe("Too many reset links were asked for. Try again later.");
  });

  it("offers no reset link to an account with no address to send it to", async () => {
    fetchMock.mockResolvedValue(
      json(
        {
          error: "x",
          code: "temporary_password_expired",
          details: { set_by: "Sam Ortiz", set_at: "2026-12-02T14:00:00Z", email: "" },
        },
        401,
      ),
    );
    const { wrapper } = await signInAs("lchen", "maple-orbit-73-lantern");
    expect(wrapper.text()).not.toContain("reset link");
    expect(
      wrapper
        .get(".card")
        .findAll("button")
        .map((b) => b.text()),
    ).toEqual(["Back to sign-in"]);
  });

  it("fills in the username after a new password, and takes the one typed to Forgot your password?", async () => {
    const { wrapper } = await open("/sign-in?username=lchen");
    const username = wrapper.get<HTMLInputElement>('input[autocomplete="username"]');
    expect(username.element.value).toBe("lchen");
    const forgot = () => wrapper.get('a[href^="/forgot"]');
    expect([forgot().text(), forgot().attributes("href")]).toEqual(["Forgot your password?", "/forgot?username=lchen"]);
    await username.setValue("  ");
    expect(forgot().attributes("href")).toBe("/forgot");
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
    // An answer that does not say how long one works has it as BillCycle starts.
    expect(wrapper.text()).toContain(
      "It was set for lee@harborpine.example on Dec 2. A temporary password works once, within 24 hours.",
    );
    expect(wrapper.text()).toContain("Ask an Admin to set a new one in Settings › Team.");
  });
});
