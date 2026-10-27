// SPDX-License-Identifier: Apache-2.0
import { flushPromises, mount, type VueWrapper } from "@vue/test-utils";
import { afterEach, beforeEach, describe, expect, it, vi } from "vitest";
import { createMemoryHistory, createRouter, type Router } from "vue-router";

import { json } from "@/__tests__/staff";
import ResetView from "@/features/signin/ResetView.vue";

// The server is asked of a password once typing pauses, on a clock the tests keep.
const fetchMock = vi.fn<typeof fetch>();
let wrapper: VueWrapper | null = null;
beforeEach(() => {
  vi.stubGlobal("fetch", fetchMock);
  vi.useFakeTimers({ toFake: ["setTimeout", "clearTimeout"] });
});
afterEach(() => {
  wrapper?.unmount();
  wrapper = null;
  vi.useRealTimers();
  fetchMock.mockReset();
  vi.unstubAllGlobals();
});

const TOKEN = "f3Kq9vXbL2mT8wYcR5nJ1hD7sA4gE6uZ0pQiOkWlNxV";
const link = (more: Record<string, unknown> = {}) => ({
  name: "Lee Chen",
  username: "lchen",
  role: "staff",
  expires_at: new Date(2026, 11, 7, 17, 10).toISOString(),
  password_length: 12,
  refuse_common: true,
  is_common: false,
  ...more,
});
const expired = () =>
  json(
    {
      error:
        "This link no longer works. A reset link works once, within 15 minutes, and not after the password has changed.",
      code: "reset_link_expired",
    },
    410,
  );

const Blank = { template: "<p>page</p>" };
let router: Router;
async function open(path = `/reset#${TOKEN}`) {
  router = createRouter({
    history: createMemoryHistory(),
    routes: [
      { path: "/reset", name: "admin-reset", component: ResetView },
      { path: "/forgot", name: "admin-forgot", component: Blank },
      { path: "/sign-in", name: "admin-sign-in", component: Blank },
    ],
  });
  await router.push(path);
  wrapper = mount(ResetView, { global: { plugins: [router] } });
  await flushPromises();
  return wrapper;
}

const asked = () =>
  fetchMock.mock.calls.map(([path, init]) => [
    String(path).replace("/api/v1/admin/password-resets", ""),
    JSON.parse(String(init!.body)),
  ]);
const rules = (w: VueWrapper) =>
  w
    .get("main")
    .findAll("ul li")
    .map((li) => [li.text(), li.classes().find((c) => c.startsWith("text-"))]);
const card = (w: VueWrapper) => w.get(".card");

async function type(w: VueWrapper, password: string) {
  await w.get('input[autocomplete="new-password"]').setValue(password);
  vi.advanceTimersByTime(300);
  await flushPromises();
}

describe("choosing a new password with a reset link", () => {
  it("says whose password the link chooses, ticks the rules off, and saves it", async () => {
    fetchMock.mockResolvedValueOnce(json(link()));
    const w = await open();
    expect(asked()).toEqual([["/checks", { token: TOKEN, password: "" }]]);
    expect(w.get("h1").text()).toBe("Choose a new password");
    expect(w.get(".bg-body-tertiary .min-w-0").text()).toBe("Lee Chen · lchen · Staff");
    expect(w.get<HTMLInputElement>('input[autocomplete="username"]').element.value).toBe("lchen");
    expect(card(w).text()).toContain("This link works until 5:10 PM.");
    expect(rules(w)).toEqual([
      ["At least 12 characters", "text-body-secondary"],
      ["Not a common password", "text-body-secondary"],
    ]);

    // A common password is refused as it is typed, and Save waits.
    fetchMock.mockResolvedValueOnce(json(link({ is_common: true })));
    await type(w, "qwertyuiop12");
    expect(asked()[1]).toEqual(["/checks", { token: TOKEN, password: "qwertyuiop12" }]);
    expect(rules(w)[1]).toEqual(["Not a common password", "text-danger"]);

    fetchMock.mockResolvedValueOnce(json(link()));
    await type(w, "quiet-ledger-maple-77");
    await w.findAll('input[autocomplete="new-password"]')[1]!.setValue("quiet-ledger-maple-77");
    expect(rules(w).map((r) => r[1])).toEqual(["text-success", "text-success"]);
    const save = w.get<HTMLButtonElement>('button[type="submit"]');
    expect([save.text(), save.element.disabled]).toEqual(["Save my new password", false]);

    fetchMock.mockResolvedValueOnce(json({ username: "lchen" }));
    await w.get("form").trigger("submit");
    await flushPromises();
    expect(asked()[3]).toEqual(["/confirmations", { token: TOKEN, password: "quiet-ledger-maple-77" }]);
    expect(w.get("h1").text()).toBe("Your new password is saved");
    expect(card(w).text()).toContain("You are signed out everywhere you were signed in.");
    const signIn = w.get("a.btn-primary");
    expect([signIn.text(), signIn.attributes("href")]).toEqual(["Sign in", "/sign-in?username=lchen"]);
  });

  it("holds the password to the rules the link says, as Staff sign-in sets them", async () => {
    fetchMock.mockResolvedValueOnce(json(link({ password_length: 24, refuse_common: false })));
    const w = await open();
    expect(rules(w)).toEqual([["At least 24 characters", "text-body-secondary"]]);

    fetchMock.mockResolvedValueOnce(json(link({ password_length: 24, refuse_common: false })));
    await type(w, "quiet-ledger-maple-77");
    expect(rules(w)).toEqual([["At least 24 characters: 21 so far", "text-danger"]]);
    fetchMock.mockResolvedValueOnce(json(link({ password_length: 24, refuse_common: false })));
    await type(w, "quiet-ledger-maple-77-oak");
    expect(rules(w)).toEqual([["At least 24 characters", "text-success"]]);
  });

  it("says when a link no longer works, and offers a new one", async () => {
    fetchMock.mockResolvedValueOnce(expired());
    const w = await open();
    expect(w.get("h1").text()).toBe("This link no longer works");
    expect(card(w).text()).toContain("A reset link works once, and not after the password has changed.");
    expect(
      card(w)
        .findAll("a")
        .map((a) => [a.text(), a.attributes("href")]),
    ).toEqual([
      ["Email me a new link", "/forgot"],
      ["Back to sign-in", "/sign-in"],
    ]);
  });

  it("says a link with nothing after its # no longer works, without asking", async () => {
    const w = await open("/reset");
    expect(fetchMock).not.toHaveBeenCalled();
    expect(w.get("h1").text()).toBe("This link no longer works");
  });

  it("reads a newer link put over the one open, which the browser does not load again", async () => {
    fetchMock.mockResolvedValueOnce(expired());
    const w = await open();
    expect(w.get("h1").text()).toBe("This link no longer works");

    const NEWER = "Zp4mW8qT1xR6vB3nK9cL2hY7sJ5dF0gA8uE3iO6tPwQ";
    fetchMock.mockResolvedValueOnce(json(link()));
    await router.push(`/reset#${NEWER}`);
    await flushPromises();
    expect(asked()[1]).toEqual(["/checks", { token: NEWER, password: "" }]);
    expect(w.get("h1").text()).toBe("Choose a new password");

    // What was typed for the link before is not kept, and an answer about it that comes late is dropped.
    fetchMock.mockResolvedValueOnce(json(link()));
    await type(w, "quiet-ledger-maple-77");
    let answer!: (r: Response) => void;
    fetchMock.mockReturnValueOnce(new Promise((resolve) => (answer = resolve)));
    await router.push(`/reset#${TOKEN}`);
    await flushPromises();
    expect(w.find("form").exists()).toBe(false);
    fetchMock.mockResolvedValueOnce(json(link({ name: "Sam Ortiz", username: "sortiz" })));
    await router.push(`/reset#${NEWER}`);
    await flushPromises();
    answer(expired());
    await flushPromises();
    expect(w.get(".bg-body-tertiary .min-w-0").text()).toBe("Sam Ortiz · sortiz · Staff");
    expect(w.get<HTMLInputElement>('input[autocomplete="new-password"]').element.value).toBe("");
  });

  it("drops what an earlier link says of itself once a newer one has taken its place", async () => {
    let answer!: (r: Response) => void;
    fetchMock.mockReturnValueOnce(new Promise((resolve) => (answer = resolve)));
    const w = await open();
    fetchMock.mockResolvedValueOnce(json(link({ name: "Sam Ortiz", username: "sortiz" })));
    await router.push("/reset#Zp4mW8qT1xR6vB3nK9cL2hY7sJ5dF0gA8uE3iO6tPwQ");
    await flushPromises();
    answer(json(link()));
    await flushPromises();
    expect(w.get(".bg-body-tertiary .min-w-0").text()).toBe("Sam Ortiz · sortiz · Staff");
  });

  it("waits while the two copies do not match, and says so under the second until they do", async () => {
    fetchMock.mockImplementation(() => Promise.resolve(json(link())));
    const w = await open();
    await type(w, "quiet-ledger-maple-77");
    const again = w.findAll<HTMLInputElement>('input[autocomplete="new-password"]')[1]!;
    const save = w.get<HTMLButtonElement>('button[type="submit"]').element;
    await again.setValue("quiet-ledger-maple-7");
    expect(w.get(".invalid-feedback").text()).toBe("The two copies do not match.");
    expect(again.attributes("aria-describedby")).toBe(w.get(".invalid-feedback").attributes("id"));
    expect(save.disabled).toBe(true);
    await again.setValue("quiet-ledger-maple-77");
    expect(w.find(".invalid-feedback").exists()).toBe(false);
    expect(save.disabled).toBe(false);
  });

  it("says when the link stops working while the page is open", async () => {
    fetchMock.mockResolvedValueOnce(json(link()));
    const w = await open();
    fetchMock.mockResolvedValueOnce(expired());
    await type(w, "quiet-ledger-maple-77");
    expect(w.get("h1").text()).toBe("This link no longer works");
  });

  it("says what the server refused of the password, under it", async () => {
    fetchMock.mockResolvedValueOnce(json(link()));
    const w = await open();
    fetchMock.mockResolvedValueOnce(json(link()));
    await type(w, "quiet-ledger-maple-77");
    await w.findAll('input[autocomplete="new-password"]')[1]!.setValue("quiet-ledger-maple-77");
    fetchMock.mockResolvedValueOnce(
      json(
        { error: "Choose a password that is not a common one.", code: "validation", details: { field: "password" } },
        422,
      ),
    );
    await w.get("form").trigger("submit");
    await flushPromises();
    expect(w.get("h1").text()).toBe("Choose a new password");
    expect(w.get(".invalid-feedback").text()).toBe("Choose a password that is not a common one.");

    // Used elsewhere in the meantime, the link says so when it is saved with.
    fetchMock.mockResolvedValueOnce(expired());
    await w.get("form").trigger("submit");
    await flushPromises();
    expect(w.get("h1").text()).toBe("This link no longer works");
  });

  it("says when the link could not be read", async () => {
    fetchMock.mockRejectedValueOnce(new TypeError("Failed to fetch"));
    const w = await open();
    expect(card(w).get('[role="alert"]').text()).toBe(
      "Couldn't reach the server. Check your connection and try again.",
    );
    expect(card(w).get("a").attributes("href")).toBe("/sign-in");
  });
});
