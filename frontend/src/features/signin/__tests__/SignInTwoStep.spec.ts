// SPDX-License-Identifier: Apache-2.0
import { flushPromises, mount } from "@vue/test-utils";
import { afterEach, beforeEach, describe, expect, it, vi } from "vitest";
import { createMemoryHistory, createRouter } from "vue-router";

import { json, lee, sam } from "@/__tests__/staff";
import SignInView from "@/features/signin/SignInView.vue";
import { useAdminSessionStore, type Staff, type TwoStep } from "@/stores/adminSession";
import { useToastsStore } from "@/stores/toasts";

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

// Two-step sign-in as it stands for Sam, set up: on since Nov 20, when Sam turned it on, with ten backup codes.
const two = (more: Partial<TwoStep> = {}): TwoStep => ({
  on: true,
  since: new Date(2026, 10, 20, 10, 5).toISOString(),
  by: "Sam Ortiz",
  set_up: true,
  backup_codes_left: 10,
  needs: "",
  ...more,
});
// Sam, at the code, and in.
const waiting: Staff = { ...sam, two_step: two({ needs: "code" }) };
const signedIn: Staff = { ...sam, two_step: two() };

const Blank = { template: "<p>page</p>" };

// attach puts the page in the document, for a test of where the focus goes.
async function open(path = "/sign-in", attach = false) {
  const router = createRouter({
    history: createMemoryHistory(),
    routes: [
      { path: "/sign-in", name: "admin-sign-in", component: SignInView },
      { path: "/password", name: "admin-password", component: Blank },
      { path: "/two-step", name: "admin-two-step", component: Blank },
      { path: "/forgot", name: "admin-forgot", component: Blank },
      { path: "/:rest(.*)*", component: Blank },
    ],
  });
  await router.push(path);
  const wrapper = mount(SignInView, { global: { plugins: [router] }, attachTo: attach ? document.body : undefined });
  return { wrapper, router };
}

// The password typed right, for Sam, who has a code to type next.
async function atTheCode(next = "", attach = false) {
  fetchMock.mockResolvedValueOnce(json({ staff: waiting }, 201));
  const { wrapper, router } = await open(`/sign-in${next ? `?next=${next}` : ""}`, attach);
  await wrapper.get('input[autocomplete="username"]').setValue("sortiz");
  await wrapper.get('input[type="password"]').setValue("harbor-lantern-26-fig");
  await wrapper.get("form").trigger("submit");
  await flushPromises();
  return { wrapper, router };
}

async function type(wrapper: Awaited<ReturnType<typeof open>>["wrapper"], code: string): Promise<void> {
  await wrapper.get("input").setValue(code);
  await wrapper.get("form").trigger("submit");
  await flushPromises();
}

// words is text as it reads, however the template spaced it.
const words = (text: string) => text.replace(/\s+/g, " ");

const sent = (call: number) => {
  const [path, init] = fetchMock.mock.calls[call]!;
  return [String(path), init!.method, init!.body ? JSON.parse(String(init!.body)) : undefined];
};

describe("the code at staff sign-in", () => {
  it("asks for the code after the password, as drawn", async () => {
    const { wrapper, router } = await atTheCode("/settings/team");
    expect(router.currentRoute.value.fullPath).toBe("/sign-in?next=/settings/team");
    expect(wrapper.get("h1").text()).toBe("Staff sign-in");
    expect(wrapper.get(".bg-body-tertiary.rounded-3 .bc-av").text()).toBe("SO");
    expect(wrapper.get(".bg-body-tertiary.rounded-3 .min-w-0").text()).toBe("Sam Ortiz · sortiz");
    expect(wrapper.get("h2").text()).toBe("Type your code");
    expect(wrapper.get("h2 + p").text()).toBe(
      "The 6-digit code from your authenticator app. It changes every 30 seconds.",
    );
    const input = wrapper.get("input");
    expect([
      input.attributes("inputmode"),
      input.attributes("autocomplete"),
      input.attributes("maxlength"),
      input.attributes("aria-label"),
    ]).toEqual(["numeric", "one-time-code", "7", "6-digit code"]);
    expect(input.classes()).toEqual(
      expect.arrayContaining(["form-control-lg", "bc-num", "fw-semibold", "text-center"]),
    );
    expect(wrapper.find('input[type="password"]').exists()).toBe(false);
    expect(wrapper.get('button[type="submit"]').text()).toBe("Verify");
    expect(wrapper.findAll(".justify-content-between > *").map((e) => words(e.text()))).toEqual([
      "Use a backup code",
      "Not you? Start again",
    ]);
    expect(wrapper.get("p.d-flex").text()).toBe(
      "Two-step sign-in has been on for all staff since Nov 20. Lost your phone? A backup code works once, or an Admin can reset your two-step sign-in.",
    );
    expect(wrapper.find("p.d-flex .bi-shield-lock").exists()).toBe(true);
  });

  it("takes the code with its space, or in the wide digits of a Japanese keyboard, and goes where the link asked", async () => {
    const { wrapper, router } = await atTheCode("/settings/team");
    fetchMock.mockResolvedValueOnce(json({ staff: signedIn }, 201));
    await type(wrapper, " ４８２\u3000９１３ ");
    expect(sent(1)).toEqual(["/api/v1/admin/sessions/current/codes", "POST", { code: "482 913" }]);
    expect(router.currentRoute.value.fullPath).toBe("/settings/team");
    expect(useAdminSessionStore().me?.two_step.needs).toBe("");
    expect(useToastsStore().items).toEqual([]);
  });

  it("goes on to the next step after the code: a password in place of a temporary one", async () => {
    const { wrapper, router } = await atTheCode();
    fetchMock.mockResolvedValueOnce(json({ staff: { ...lee, two_step: two() } }, 201));
    await type(wrapper, "482913");
    expect(router.currentRoute.value.name).toBe("admin-password");
  });

  it("goes to setting two-step sign-in up, for somebody who has not", async () => {
    fetchMock.mockResolvedValueOnce(
      json({ staff: { ...sam, two_step: two({ set_up: false, needs: "set_up" }) } }, 201),
    );
    const { wrapper, router } = await open("/sign-in?next=/settings/team");
    await wrapper.get('input[autocomplete="username"]').setValue("sortiz");
    await wrapper.get('input[type="password"]').setValue("harbor-lantern-26-fig");
    await wrapper.get("form").trigger("submit");
    await flushPromises();
    expect(router.currentRoute.value.name).toBe("admin-two-step");
  });

  it("takes a backup code in place of the code, and says how many are left", async () => {
    for (const [left, says] of [
      [3, "3 are left, each works once."],
      [1, "One is left, and works once."],
      [0, "That was your last one: make new ones on your profile."],
    ] as const) {
      const { wrapper, router } = await atTheCode("/customers", true);
      await wrapper.get(".justify-content-between button").trigger("click");
      expect(wrapper.get("h2").text()).toBe("Type a backup code");
      expect(wrapper.get("h2 + p").text()).toBe(
        "One of the backup codes you kept when you set up two-step sign-in. Each works once.",
      );
      const input = wrapper.get("input");
      expect([input.attributes("aria-label"), input.attributes("autocomplete")]).toEqual(["Backup code", "off"]);
      expect(document.activeElement).toBe(input.element);
      fetchMock.mockResolvedValueOnce(
        json({ staff: { ...signedIn, two_step: two({ backup_codes_left: left }) } }, 201),
      );
      await type(wrapper, "7KQ2 M9XD");
      expect(sent(fetchMock.mock.calls.length - 1)).toEqual([
        "/api/v1/admin/sessions/current/backup-codes",
        "POST",
        { code: "7KQ2 M9XD" },
      ]);
      expect(router.currentRoute.value.fullPath).toBe("/customers");
      expect(useToastsStore().items.map((toast) => [toast.kind, toast.message, toast.detail])).toEqual([
        ["success", "Signed in with a backup code.", says],
      ]);
      useToastsStore().items = [];
      wrapper.unmount();
    }
  });

  it("goes back from a backup code to the code from the app", async () => {
    const { wrapper } = await atTheCode();
    const swap = () => wrapper.get(".justify-content-between button");
    await swap().trigger("click");
    await wrapper.get("input").setValue("7kq2");
    expect(swap().text()).toBe("Use the code from your app");
    await swap().trigger("click");
    expect(wrapper.get("h2").text()).toBe("Type your code");
    expect((wrapper.get("input").element as HTMLInputElement).value).toBe("");
  });

  it("says a wrong code, with the lock wrong tries put on the account, and empties the field", async () => {
    const { wrapper } = await atTheCode();
    fetchMock.mockResolvedValueOnce(
      json({ error: "x", code: "two_step_code_wrong", details: { tries: 5, minutes: 15 } }, 401),
    );
    await type(wrapper, "123 456");
    expect(wrapper.get('[role="alert"]').text()).toBe(
      "That code is not right. Check your authenticator app and try again.",
    );
    const help = wrapper.get(".form-text");
    expect(help.text()).toBe("After 5 wrong tries in a row, the account is locked for 15 minutes.");
    const input = wrapper.get("input");
    expect(input.attributes("aria-describedby")).toBe(help.attributes("id"));
    expect(input.classes()).toContain("is-invalid");
    expect((input.element as HTMLInputElement).value).toBe("");
    // A wrong code ends no session: the page is still at the code.
    expect(useAdminSessionStore().me).toEqual(waiting);

    // A backup code's wrong tries count alike, and an answer that does not say the lock says nothing of it.
    await wrapper.get(".justify-content-between button").trigger("click");
    fetchMock.mockResolvedValueOnce(
      json({ error: "x", code: "two_step_code_wrong", details: { tries: 5, minutes: 15 } }, 401),
    );
    await type(wrapper, "7kq2-m9xd");
    expect(wrapper.get('[role="alert"]').text()).toBe(
      "That is not one of your backup codes. Or it has been used. Check it and try again.",
    );
    expect(wrapper.get(".form-text").text()).toBe(
      "After 5 wrong tries in a row, the account is locked for 15 minutes.",
    );
    expect(wrapper.get("input").attributes("aria-describedby")).toBe(wrapper.get(".form-text").attributes("id"));
    fetchMock.mockResolvedValueOnce(json({ error: "x", code: "two_step_code_wrong" }, 401));
    await type(wrapper, "7kq2-m9xd");
    expect(wrapper.find(".form-text").exists()).toBe(false);
    expect(wrapper.get("input").attributes("aria-describedby")).toBeUndefined();
  });

  it("says until when an account is locked, takes nothing until then, and opens again after", async () => {
    vi.useFakeTimers({ toFake: ["setTimeout", "clearTimeout", "Date"] });
    vi.setSystemTime(new Date(2026, 11, 7, 9, 52));
    const { wrapper } = await atTheCode();
    const until = new Date(2026, 11, 7, 10, 7).toISOString();
    fetchMock.mockResolvedValueOnce(json({ error: "x", code: "account_locked", details: { until, tries: 5 } }, 423));
    await type(wrapper, "123456");
    expect(wrapper.get('[role="alert"]').text()).toBe(
      "This account is locked for now. It was locked after 5 wrong tries in a row. It unlocks by itself at 10:07 AM, or an Admin can unlock it now in Settings › Team.",
    );
    expect(wrapper.get('button[type="submit"]').attributes("disabled")).toBeDefined();
    expect(wrapper.get("input").attributes("disabled")).toBeDefined();
    // The other kind of code is locked out alike.
    await wrapper.get(".justify-content-between button").trigger("click");
    expect(wrapper.get("input").attributes("disabled")).toBeDefined();
    vi.advanceTimersByTime(15 * 60 * 1000);
    await flushPromises();
    expect(wrapper.find('[role="alert"]').exists()).toBe(false);
    expect(wrapper.get("input").attributes("disabled")).toBeUndefined();
  });

  it("says under the field what cannot be a code, and above it anything else", async () => {
    const { wrapper } = await atTheCode();
    fetchMock.mockResolvedValueOnce(
      json(
        { error: "Type the 6 digits your authenticator app shows.", code: "validation", details: { field: "code" } },
        422,
      ),
    );
    await type(wrapper, "48291");
    expect(wrapper.get(".invalid-feedback").text()).toBe("Type the 6 digits your authenticator app shows.");
    expect(wrapper.get("input").attributes("aria-describedby")).toBe(wrapper.get(".invalid-feedback").attributes("id"));
    expect(wrapper.find('[role="alert"]').exists()).toBe(false);

    fetchMock.mockResolvedValueOnce(
      json({ error: "Too many wrong passwords have come from your network.", code: "rate_limited" }, 429),
    );
    await type(wrapper, "482913");
    expect(wrapper.get('[role="alert"]').text()).toBe("Too many wrong passwords have come from your network.");
    expect(wrapper.find(".invalid-feedback").exists()).toBe(false);

    await wrapper.get(".justify-content-between button").trigger("click");
    const unlike = "A backup code is eight letters and digits, such as 7kq2-m9xd.";
    fetchMock.mockResolvedValueOnce(json({ error: unlike, code: "validation", details: { field: "code" } }, 422));
    await type(wrapper, "7kq2");
    expect(wrapper.get(".invalid-feedback").text()).toBe(unlike);
    expect(wrapper.get("input").attributes("aria-describedby")).toBe(wrapper.get(".invalid-feedback").attributes("id"));
  });

  it.each<[string, () => Response]>([
    ["", () => new Response(null, { status: 204 })],
    [" though the server could not be told", () => json({ error: "internal error", code: "internal_error" }, 500)],
  ])("signs out for somebody who is not who the password said, and begins afresh%s", async (_what, out) => {
    const { wrapper } = await atTheCode();
    fetchMock.mockResolvedValueOnce(out());
    await wrapper.get(".justify-content-between span button").trigger("click");
    await flushPromises();
    expect(sent(1)).toEqual(["/api/v1/admin/sessions/current", "DELETE", undefined]);
    expect(wrapper.get("h1").text()).toBe("Staff sign-in");
    expect((wrapper.get('input[autocomplete="username"]').element as HTMLInputElement).value).toBe("");
    expect((wrapper.get('input[type="password"]').element as HTMLInputElement).value).toBe("");
  });

  it("asks a session that comes back before its code for the code, and says it is on without a day", async () => {
    const session = useAdminSessionStore();
    session.me = { ...sam, two_step: two({ needs: "code", since: null, by: "" }) };
    session.known = true;
    const { wrapper } = await open();
    expect(wrapper.get("h2").text()).toBe("Type your code");
    expect(wrapper.get("p.d-flex").text()).toBe(
      "Two-step sign-in is on for all staff. Lost your phone? A backup code works once, or an Admin can reset your two-step sign-in.",
    );
  });
});
