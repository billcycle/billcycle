// SPDX-License-Identifier: Apache-2.0
import { flushPromises, mount, type VueWrapper } from "@vue/test-utils";
import { afterEach, beforeEach, describe, expect, it, vi } from "vitest";
import { createMemoryHistory, createRouter } from "vue-router";

import { json, sam } from "@/__tests__/staff";
import type { SetUp } from "@/features/two-step/api";
import TwoStepSetUpView from "@/features/two-step/TwoStepSetUpView.vue";
import { useAdminSessionStore, type Staff, type TwoStep } from "@/stores/adminSession";
import { useToastsStore } from "@/stores/toasts";

const fetchMock = vi.fn<typeof fetch>();
let wrapper: VueWrapper | null = null;
beforeEach(() => vi.stubGlobal("fetch", fetchMock));
afterEach(() => {
  wrapper?.unmount();
  wrapper = null;
  fetchMock.mockReset();
  vi.unstubAllGlobals();
  vi.useRealTimers();
  Reflect.deleteProperty(navigator, "clipboard");
});

const two = (more: Partial<TwoStep> = {}): TwoStep => ({
  on: true,
  since: "2026-11-20T15:05:00Z",
  by: "Alex Rivera",
  set_up: false,
  backup_codes_left: 0,
  needs: "set_up",
  ...more,
});
const waiting: Staff = { ...sam, two_step: two() };

// A set-up as the server begins one: the key in groups of four, its QR code, and ten backup codes.
const begun: SetUp = {
  key: "KZXW 6YTB OI2D EMRV GA4T",
  qr_code: '<svg xmlns="http://www.w3.org/2000/svg" viewBox="0 0 29 29"><path d="M4 4h7v1h-7z"/></svg>',
  backup_codes: [
    "7kq2-m9xd",
    "p4tn-8hwe",
    "c3vz-6rja",
    "x8mf-2ygk",
    "h5bw-n7qs",
    "e9dr-4ktv",
    "u2jc-p6fm",
    "w7ns-3xah",
    "r6gy-9cbe",
    "m4fk-t8pz",
  ],
  set_up: "sealed-set-up",
};

const Blank = { template: "<p>page</p>" };

async function open(me: Staff = waiting) {
  const session = useAdminSessionStore();
  session.me = me;
  session.known = true;
  const router = createRouter({
    history: createMemoryHistory(),
    routes: [
      { path: "/two-step", name: "admin-two-step", component: TwoStepSetUpView },
      { path: "/sign-in", name: "admin-sign-in", component: Blank },
      { path: "/", name: "admin-home", component: Blank },
    ],
  });
  await router.push("/two-step");
  wrapper = mount(TwoStepSetUpView, { global: { plugins: [router] }, attachTo: document.body });
  await flushPromises();
  return { wrapper, router };
}

// words is text as it reads, however the template spaced it.
const words = (text: string) => text.replace(/\s+/g, " ");

const sent = (call: number) => {
  const [path, init] = fetchMock.mock.calls[call]!;
  return [String(path), init!.method, init!.body ? JSON.parse(String(init!.body)) : undefined];
};

describe("setting two-step sign-in up at sign-in", () => {
  it("begins with a new key, and shows the three steps", async () => {
    fetchMock.mockResolvedValueOnce(json(begun, 201));
    const { wrapper } = await open();
    expect(sent(0)).toEqual(["/api/v1/admin/two-step/setups", "POST", undefined]);
    expect(wrapper.get("h1").text()).toBe("Set up two-step sign-in");
    expect(wrapper.get("h1 + p").text()).toBe(
      "Alex Rivera turned on two-step sign-in for all staff. Set it up to go on: from now on, each sign-in asks for a code from an authenticator app on your phone, after your password.",
    );
    expect(wrapper.get(".bg-body-tertiary.rounded-3 .min-w-0").text()).toBe("Sam Ortiz · sortiz · Admin");
    expect(wrapper.findAll("h3").map((h) => h.text())).toEqual([
      "Scan this with the authenticator app on your phone",
      "Type the code the app shows",
      "Keep your backup codes",
    ]);
    const qr = wrapper.get(".bc-work-qr img");
    expect(qr.attributes("alt")).toBe("QR code for your authenticator app");
    expect(decodeURIComponent(qr.attributes("src")!)).toBe(`data:image/svg+xml;charset=utf-8,${begun.qr_code}`);
    expect(wrapper.get('[data-test="two-step-key"]').text()).toBe("KZXW 6YTB OI2D EMRV GA4T");
    expect(wrapper.findAll(".bc-work-codes li").map((li) => li.text())).toEqual(begun.backup_codes);
    expect(wrapper.text()).toContain(
      "Each works once, in place of a code, if your phone is lost. They are shown only now.",
    );
    const code = wrapper.get(".bc-work-code");
    expect([code.attributes("placeholder"), code.attributes("aria-label"), code.attributes("inputmode")]).toEqual([
      "123 456",
      "The 6-digit code",
      "numeric",
    ]);
    expect(wrapper.get('button[type="submit"]').text()).toBe("Finish");
  });

  it("finishes with the code the app shows, says so, and goes on to admin", async () => {
    fetchMock.mockResolvedValueOnce(json(begun, 201));
    const { wrapper, router } = await open();
    fetchMock.mockResolvedValueOnce(
      json({ staff: { ...sam, two_step: two({ set_up: true, backup_codes_left: 10, needs: "" }) } }),
    );
    await wrapper.get(".bc-work-code").setValue(" 482 913 ");
    await wrapper.get("form").trigger("submit");
    await flushPromises();
    expect(sent(1)).toEqual(["/api/v1/admin/two-step", "PUT", { set_up: "sealed-set-up", code: "482 913" }]);
    expect(router.currentRoute.value.name).toBe("admin-home");
    expect(useAdminSessionStore().me?.two_step.needs).toBe("");
    expect(useToastsStore().items.map((toast) => [toast.kind, toast.message])).toEqual([
      ["success", "Two-step sign-in is set up."],
    ]);
  });

  it("copies the key without its spaces, and says so for a moment", async () => {
    vi.useFakeTimers({ toFake: ["setTimeout"] });
    const writeText = vi.fn().mockResolvedValue(undefined);
    Object.defineProperty(navigator, "clipboard", { value: { writeText }, configurable: true });
    fetchMock.mockResolvedValueOnce(json(begun, 201));
    const { wrapper } = await open();
    const copy = wrapper.get('button[aria-label="Copy the key"]');
    const icon = () => copy.get(".bi").classes()[1];
    expect(icon()).toBe("bi-copy");
    await copy.trigger("click");
    await flushPromises();
    expect(writeText).toHaveBeenCalledWith("KZXW6YTBOI2DEMRVGA4T");
    expect(icon()).toBe("bi-check-lg");
    vi.advanceTimersByTime(2000);
    await flushPromises();
    expect(icon()).toBe("bi-copy");

    // A browser that says no leaves the key to select.
    writeText.mockRejectedValueOnce(new Error("denied"));
    await copy.trigger("click");
    await flushPromises();
    expect(icon()).toBe("bi-copy");
  });

  it("sends the code once, however often Finish is asked for while it is checked", async () => {
    fetchMock.mockResolvedValueOnce(json(begun, 201));
    const { wrapper, router } = await open();
    let done: (r: Response) => void = () => {};
    fetchMock.mockReturnValueOnce(new Promise<Response>((resolve) => (done = resolve)));
    // Typed in the wide digits a Japanese keyboard gives.
    await wrapper.get(".bc-work-code").setValue("４８２９１３");
    await wrapper.get("form").trigger("submit");
    await wrapper.get("form").trigger("submit");
    expect(fetchMock).toHaveBeenCalledTimes(2);
    expect(sent(1)).toEqual(["/api/v1/admin/two-step", "PUT", { set_up: "sealed-set-up", code: "482913" }]);
    done(json({ staff: { ...sam, two_step: two({ set_up: true, backup_codes_left: 10, needs: "" }) } }));
    await flushPromises();
    expect(router.currentRoute.value.name).toBe("admin-home");
  });

  it("says under the field a code that is not the app's, and stays", async () => {
    fetchMock.mockResolvedValueOnce(json(begun, 201));
    const { wrapper, router } = await open();
    fetchMock.mockResolvedValueOnce(
      json(
        {
          error: "That is not the code the app shows for this key.",
          code: "validation",
          details: { field: "code" },
        },
        422,
      ),
    );
    await wrapper.get(".bc-work-code").setValue("123 456");
    await wrapper.get("form").trigger("submit");
    await flushPromises();
    expect(wrapper.get(".invalid-feedback").text()).toBe("That is not the code the app shows for this key.");
    expect(wrapper.get(".bc-work-code").classes()).toContain("is-invalid");
    expect(router.currentRoute.value.name).toBe("admin-two-step");
  });

  it("begins again for a set-up that has ended", async () => {
    fetchMock.mockResolvedValueOnce(json(begun, 201));
    const { wrapper } = await open();
    fetchMock.mockResolvedValueOnce(
      json(
        {
          error: "That set-up has ended. Start again for a new key.",
          code: "conflict",
          details: { field: "set_up" },
        },
        409,
      ),
    );
    await wrapper.get(".bc-work-code").setValue("482913");
    await wrapper.get("form").trigger("submit");
    await flushPromises();
    expect(words(wrapper.get('[role="alert"]').text())).toBe(
      "That set-up has ended. Start again for a new key. Start again",
    );
    expect(wrapper.find(".bc-work-qr").exists()).toBe(false);
    expect(wrapper.find('button[type="submit"]').exists()).toBe(false);

    fetchMock.mockResolvedValueOnce(json({ ...begun, key: "ABCD EFGH IJKL MNOP QRST", set_up: "another" }, 201));
    await wrapper.get('[role="alert"] button').trigger("click");
    await flushPromises();
    expect(wrapper.find('[role="alert"]').exists()).toBe(false);
    expect(wrapper.get('[data-test="two-step-key"]').text()).toBe("ABCD EFGH IJKL MNOP QRST");
  });

  it("says what kept it from beginning, and begins again when asked", async () => {
    fetchMock.mockResolvedValueOnce(
      json(
        { error: "Two-step sign-in is off. An Admin turns it on in Settings › Staff sign-in.", code: "conflict" },
        409,
      ),
    );
    const { wrapper } = await open({ ...sam, two_step: two({ by: "", since: null }) });
    expect(wrapper.get("h1 + p").text()).toBe(
      "Two-step sign-in is on for all staff. Set it up to go on: from now on, each sign-in asks for a code from an authenticator app on your phone, after your password.",
    );
    expect(words(wrapper.get('[role="alert"]').text())).toBe(
      "Two-step sign-in is off. An Admin turns it on in Settings › Staff sign-in. Start again",
    );
    fetchMock.mockResolvedValueOnce(json(begun, 201));
    await wrapper.get('[role="alert"] button').trigger("click");
    await flushPromises();
    expect(wrapper.findAll(".bc-work-codes li")).toHaveLength(10);
  });

  it("asks for the password again before it begins, when it was not typed lately", async () => {
    fetchMock.mockResolvedValueOnce(json({ error: "Type your password again.", code: "recent_sign_in_required" }, 403));
    const { wrapper } = await open();
    expect(useAdminSessionStore().confirming).toBe(true);
    fetchMock.mockResolvedValueOnce(json(begun, 201));
    useAdminSessionStore().answered(true);
    await flushPromises();
    expect(sent(1)).toEqual(["/api/v1/admin/two-step/setups", "POST", undefined]);
    expect(wrapper.findAll(".bc-work-codes li")).toHaveLength(10);
  });

  it.each<[string, () => Response]>([
    ["", () => new Response(null, { status: 204 })],
    [", though the server could not be told", () => json({ error: "internal error", code: "internal_error" }, 500)],
  ])("signs out for somebody who is not who the session says%s", async (_what, answer) => {
    fetchMock.mockResolvedValueOnce(json(begun, 201));
    const { wrapper, router } = await open();
    fetchMock.mockResolvedValueOnce(answer());
    const out = wrapper.findAll("button").find((b) => b.text() === "Sign out")!;
    await out.trigger("click");
    await flushPromises();
    expect(sent(1)).toEqual(["/api/v1/admin/sessions/current", "DELETE", undefined]);
    expect(router.currentRoute.value.name).toBe("admin-sign-in");
  });
});
