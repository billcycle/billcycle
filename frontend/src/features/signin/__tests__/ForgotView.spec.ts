// SPDX-License-Identifier: Apache-2.0
import { flushPromises, mount } from "@vue/test-utils";
import { afterEach, beforeEach, describe, expect, it, vi } from "vitest";
import { createMemoryHistory, createRouter } from "vue-router";

import { json } from "@/__tests__/staff";
import CustomersSignIn from "@/features/signin/components/CustomersSignIn.vue";
import ForgotView from "@/features/signin/ForgotView.vue";

const fetchMock = vi.fn<typeof fetch>();
beforeEach(() => vi.stubGlobal("fetch", fetchMock));
afterEach(() => {
  fetchMock.mockReset();
  vi.unstubAllGlobals();
});

const Blank = { template: "<p>page</p>" };

async function open(path = "/forgot") {
  const router = createRouter({
    history: createMemoryHistory(),
    routes: [
      { path: "/forgot", name: "admin-forgot", component: ForgotView },
      { path: "/sign-in", name: "admin-sign-in", component: Blank },
    ],
  });
  await router.push(path);
  return mount(ForgotView, { global: { plugins: [router] } });
}

const asked = (call: number) => {
  const [path, init] = fetchMock.mock.calls[call]!;
  return [String(path), init!.method, JSON.parse(String(init!.body))];
};

describe("Forgot your password?", () => {
  it("says under the card where customers sign in, as signing in does", async () => {
    const w = await open();
    expect(w.findComponent(CustomersSignIn).exists()).toBe(true);
    expect(w.find(".card").findComponent(CustomersSignIn).exists()).toBe(false);
  });

  it("emails a link, and says the same whether or not there is such an account", async () => {
    const w = await open("/forgot?username=lchen");
    expect(w.get("h2").text()).toBe("Forgot your password?");
    expect(w.get<HTMLInputElement>('input[autocomplete="username"]').element.value).toBe("lchen");
    expect(w.get('button[type="submit"]').text()).toBe("Email me a reset link");
    expect(w.find('[role="status"]').exists()).toBe(false);

    fetchMock.mockResolvedValue(json({ minutes: 15 }));
    await w.get("form").trigger("submit");
    await flushPromises();
    expect(asked(0)).toEqual(["/api/v1/admin/password-resets", "POST", { username: "lchen" }]);
    expect(w.get('[role="status"]').text()).toBe(
      "If lchen has a password kept in BillCycle, a reset link is on its way to the email address on that account. It works once, within 15 minutes.",
    );
    expect(w.get('button[type="submit"]').text()).toBe("Send it again");

    // The notice names the username the link was asked for, and goes back to sign-in with what is typed.
    await w.get('input[autocomplete="username"]').setValue(" sortiz ");
    await w.get("form").trigger("submit");
    await flushPromises();
    expect(asked(1)[2]).toEqual({ username: "sortiz" });
    expect(w.get('[role="status"] b').text()).toBe(
      "If sortiz has a password kept in BillCycle, a reset link is on its way",
    );
    expect(w.get('a[href^="/sign-in"]').attributes("href")).toBe("/sign-in?username=sortiz");
  });

  it("says where a work network password is changed while the directory is on, whatever was typed", async () => {
    const w = await open("/forgot?username=farah");
    fetchMock.mockResolvedValue(json({ minutes: 15, directory: true }));
    await w.get("form").trigger("submit");
    await flushPromises();
    expect(w.get('[role="status"]').text()).toBe(
      "If farah has a password kept in BillCycle, a reset link is on its way to the email address on that account. It works once, within 15 minutes. If you sign in with your work network account, change your password where you change it for your computer: BillCycle never keeps it.",
    );
  });

  it("says how long the link works as Staff sign-in sets it, an hour as a sentence says it", async () => {
    const w = await open("/forgot?username=lchen");
    fetchMock.mockResolvedValue(json({ minutes: 60 }));
    await w.get("form").trigger("submit");
    await flushPromises();
    expect(w.get('[role="status"]').text()).toContain("It works once, within an hour.");
  });

  it("says what the server refused: the username under its field, anything else above the form", async () => {
    const w = await open();
    expect(w.get('a[href^="/sign-in"]').attributes("href")).toBe("/sign-in");

    fetchMock.mockResolvedValueOnce(
      json({ error: "Type your username.", code: "validation", details: { field: "username" } }, 422),
    );
    await w.get("form").trigger("submit");
    await flushPromises();
    const field = w.get('input[autocomplete="username"]');
    expect(field.classes()).toContain("is-invalid");
    expect(w.get(".invalid-feedback").text()).toBe("Type your username.");
    expect(field.attributes("aria-describedby")).toBe(w.get(".invalid-feedback").attributes("id"));
    expect(w.find('[role="alert"]').exists()).toBe(false);

    fetchMock.mockResolvedValueOnce(
      json({ error: "Too many reset links were asked for. Try again later.", code: "rate_limited" }, 429),
    );
    await field.setValue("lchen");
    await w.get("form").trigger("submit");
    await flushPromises();
    expect(w.get('[role="alert"]').text()).toBe("Too many reset links were asked for. Try again later.");
    expect(field.classes()).not.toContain("is-invalid");
    expect(w.find('[role="status"]').exists()).toBe(false);
  });
});
