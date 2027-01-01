// SPDX-License-Identifier: Apache-2.0
import { flushPromises, mount } from "@vue/test-utils";
import { afterEach, beforeEach, describe, expect, it, vi } from "vitest";
import { createMemoryHistory, createRouter } from "vue-router";

import { answer, asked, sent } from "@/__tests__/answer";
import { dana, jamie } from "@/__tests__/portal";
import { json } from "@/__tests__/staff";
import { wasAsked } from "@/features/portal-signin/asked";
import PortalSignInView from "@/features/portal-signin/PortalSignInView.vue";
import { firstStart, useBusinessStore } from "@/stores/business";
import { useToastsStore } from "@/stores/toasts";

const fetchMock = vi.fn<typeof fetch>();
beforeEach(() => {
  vi.stubGlobal("fetch", fetchMock);
  vi.setSystemTime(new Date(2026, 11, 9, 9, 2));
});
afterEach(() => {
  fetchMock.mockReset();
  vi.unstubAllGlobals();
  vi.useRealTimers();
  localStorage.clear();
});

const Blank = { template: "<p>page</p>" };
const business = {
  name: "Fjord Works",
  email: "billing@fjord.example",
  phone: "(802) 555-0142",
  version: "1.0.0",
  site: "billing.fjord.example",
  time_zone: "",
  brand: null,
  portal: firstStart,
  notice: "",
  can_pay: true,
};

// open opens the sign-in page at path, with what the history entry carries, as the page a link opens leaves it.
async function open(path = "/sign-in", state: Record<string, string | boolean> = {}) {
  const router = createRouter({
    history: createMemoryHistory(),
    routes: [
      { path: "/sign-in", name: "portal-signin", component: PortalSignInView },
      { path: "/accounts", name: "portal-accounts", component: Blank },
      { path: "/:rest(.*)*", component: Blank },
    ],
  });
  await router.push({
    path: path.split("?")[0]!,
    query: Object.fromEntries(new URLSearchParams(path.split("?")[1])),
    state,
  });
  useBusinessStore().facts = business;
  const wrapper = mount(PortalSignInView, { global: { plugins: [router] } });
  await flushPromises();
  return { wrapper, router };
}

const linkAsked = { "POST /portal/sign-in-links": { minutes: 15 } };

describe("the customers' sign-in", () => {
  it("asks for an address to email a link to, says whose invoices these are, and where an invoice's link opens", async () => {
    const { wrapper } = await open();
    expect(wrapper.get("h1").text()).toBe("Sign in");
    expect(wrapper.get(".bc-whose").text()).toBe("to see and pay your invoices from Fjord Works.");
    expect(wrapper.get('input[type="email"]').attributes("placeholder")).toBe("you@company.example");
    expect(wrapper.findAll(".card button").map((b) => b.text())).toEqual([
      "Email me a sign-in link",
      "Sign in with a password",
    ]);
    expect(wrapper.text()).toContain("Have an email with an invoice or a quote? Its link opens it without signing in.");
    expect(wrapper.find('[role="alert"]').exists()).toBe(false);
  });

  it.each([
    ["Fjord Works", true, "to see and pay your invoices from Fjord Works."],
    ["Fjord Works", false, "to see your invoices from Fjord Works."],
    ["", true, "to see and pay your invoices."],
    ["", false, "to see your invoices."],
  ])(
    "says whose invoices once the business has a name, and paying them while customers can: %j, %j",
    async (name, pay, says) => {
      const { wrapper } = await open();
      useBusinessStore().facts = { ...business, name, can_pay: pay };
      await flushPromises();
      expect(wrapper.get(".bc-whose").text()).toBe(says);
    },
  );

  it("says nothing under the title until the server has said whose invoices", async () => {
    const { wrapper } = await open();
    useBusinessStore().facts = null;
    await flushPromises();
    expect(wrapper.get(".bc-whose").text()).toBe("");
  });

  it("says a link is on its way to whatever address was typed, without saying whether it has an account", async () => {
    answer(fetchMock, linkAsked);
    const { wrapper } = await open();
    await wrapper.get('input[type="email"]').setValue("  Office@HarborPine.example ");
    await wrapper.get("form").trigger("submit");
    await flushPromises();
    expect(sent(fetchMock, "POST /portal/sign-in-links")).toEqual({
      email: "Office@HarborPine.example",
      remember: false,
    });
    expect(wrapper.get("h1").text()).toBe("Check your email");
    expect(wrapper.get("p b").text()).toBe("Office@HarborPine.example");
    expect(wrapper.text()).toContain(
      "If Office@HarborPine.example has an account with Fjord Works, a sign-in link is on its way. It works once, within 15 minutes, on any device.",
    );
    expect(wrapper.text()).toContain("Nothing after a few minutes? Look in your spam folder, or send it again.");

    // The browser is marked as where it was asked for, for the link's page to sign in at once.
    expect(wasAsked("office@harborpine.example")).toBe(true);

    // Send it again asks again for the same address, marks it again, and says it went.
    await wrapper.get(".card button.btn-outline-secondary").trigger("click");
    await flushPromises();
    expect(asked(fetchMock)).toEqual(["POST /portal/sign-in-links", "POST /portal/sign-in-links"]);
    expect(useToastsStore().items.map((t) => t.message)).toEqual(["Another link is on its way."]);
    expect(wasAsked("office@harborpine.example")).toBe(true);

    // Use a different email starts afresh.
    await wrapper.get(".card button.btn-link").trigger("click");
    expect(wrapper.get("h1").text()).toBe("Sign in");
    expect((wrapper.get('input[type="email"]').element as HTMLInputElement).value).toBe("");
  });

  it("says a link is on its way without a business's name before setup gives it one", async () => {
    answer(fetchMock, linkAsked);
    const { wrapper } = await open();
    useBusinessStore().facts = { ...business, name: "" };
    await wrapper.get('input[type="email"]').setValue("office@harborpine.example");
    await wrapper.get("form").trigger("submit");
    await flushPromises();
    expect(wrapper.text()).toContain("If office@harborpine.example has an account, a sign-in link is on its way.");
  });

  it("says a link is on its way without a business's name while the server has not said whose invoices these are", async () => {
    answer(fetchMock, linkAsked);
    const { wrapper } = await open();
    useBusinessStore().facts = null;
    await wrapper.get('input[type="email"]').setValue("office@harborpine.example");
    await wrapper.get("form").trigger("submit");
    await flushPromises();
    expect(wrapper.text()).toContain("If office@harborpine.example has an account, a sign-in link is on its way.");
  });

  it("says under the address what the server refused in it", async () => {
    answer(fetchMock, {
      "POST /portal/sign-in-links": () =>
        json(
          {
            error: "That is not an email address. Check it and try again.",
            code: "validation_failed",
            details: { field: "email" },
          },
          422,
        ),
    });
    const { wrapper } = await open();
    await wrapper.get('input[type="email"]').setValue("harborpine");
    await wrapper.get("form").trigger("submit");
    await flushPromises();
    expect(wasAsked("harborpine")).toBe(false);
    const input = wrapper.get('input[type="email"]');
    expect(input.classes()).toContain("is-invalid");
    expect(wrapper.get(`#${input.attributes("aria-describedby")}`).text()).toBe(
      "That is not an email address. Check it and try again.",
    );
  });

  it("says what the server said when a network has asked for too many, sending or sending again", async () => {
    const busy = { error: "Too many sign-in links have been asked for from your network.", code: "rate_limited" };
    answer(fetchMock, { "POST /portal/sign-in-links": () => json(busy, 429) });
    const { wrapper } = await open();
    await wrapper.get('input[type="email"]').setValue("office@harborpine.example");
    await wrapper.get("form").trigger("submit");
    await flushPromises();
    expect(wrapper.get('[role="alert"]').text()).toBe(busy.error);

    answer(fetchMock, linkAsked);
    await wrapper.get("form").trigger("submit");
    await flushPromises();
    answer(fetchMock, { "POST /portal/sign-in-links": () => json(busy, 429) });
    await wrapper.get(".card button.btn-outline-secondary").trigger("click");
    await flushPromises();
    expect(wrapper.get('[role="alert"]').text()).toBe(busy.error);
  });

  it("signs in with a password, and goes where the link asked", async () => {
    answer(fetchMock, { "POST /portal/sessions": () => json(dana, 201) });
    const { wrapper, router } = await open("/sign-in?next=/invoices");
    await wrapper
      .findAll("button")
      .find((b) => b.text() === "Sign in with a password")!
      .trigger("click");
    expect(wrapper.get('input[type="email"]').attributes("autocomplete")).toBe("username");
    await wrapper.get('input[type="email"]').setValue(" office@harborpine.example");
    await wrapper.get('input[type="password"]').setValue("harbor-pine-front-desk");
    await wrapper.get("form").trigger("submit");
    await flushPromises();
    expect(sent(fetchMock, "POST /portal/sessions")).toEqual({
      email: "office@harborpine.example",
      password: "harbor-pine-front-desk",
      remember: false,
    });
    expect(router.currentRoute.value.fullPath).toBe("/invoices");
  });

  it("keeps the device signed in when asked to, by a link or a password", async () => {
    answer(fetchMock, { ...linkAsked, "POST /portal/sessions": () => json(dana, 201) });
    const { wrapper } = await open();
    const tick = () => wrapper.get<HTMLInputElement>('input[type="checkbox"]');
    expect(wrapper.get(`label[for="${tick().attributes("id")}"]`).text()).toBe("Keep me signed in on this device");
    expect(tick().element.checked).toBe(false);
    // It is above the button that sends the link.
    expect(tick().element.compareDocumentPosition(wrapper.get('button[type="submit"]').element)).toBe(
      Node.DOCUMENT_POSITION_FOLLOWING,
    );
    await wrapper.get('input[type="email"]').setValue("office@harborpine.example");
    await tick().setValue(true);
    await wrapper.get("form").trigger("submit");
    await flushPromises();
    expect(sent(fetchMock, "POST /portal/sign-in-links")).toEqual({
      email: "office@harborpine.example",
      remember: true,
    });
    // Send it again asks as the first ask did.
    fetchMock.mockClear();
    await wrapper.get(".card button.btn-outline-secondary").trigger("click");
    await flushPromises();
    expect(sent(fetchMock, "POST /portal/sign-in-links")).toEqual({
      email: "office@harborpine.example",
      remember: true,
    });

    await wrapper.get(".card button.btn-link").trigger("click");
    await wrapper
      .findAll("button")
      .find((b) => b.text() === "Sign in with a password")!
      .trigger("click");
    expect(tick().element.compareDocumentPosition(wrapper.get('button[type="submit"]').element)).toBe(
      Node.DOCUMENT_POSITION_FOLLOWING,
    );
    await wrapper.get('input[type="email"]').setValue("office@harborpine.example");
    await wrapper.get('input[type="password"]').setValue("harbor-pine-front-desk");
    await tick().setValue(true);
    await wrapper.get("form").trigger("submit");
    await flushPromises();
    expect(sent(fetchMock, "POST /portal/sessions")).toEqual({
      email: "office@harborpine.example",
      password: "harbor-pine-front-desk",
      remember: true,
    });
  });

  it("carries what was ticked from one way in to the other, where it can be unticked", async () => {
    answer(fetchMock, { "POST /portal/sessions": () => json(dana, 201) });
    const { wrapper } = await open();
    const tick = () => wrapper.get<HTMLInputElement>('input[type="checkbox"]');
    await tick().setValue(true);
    await wrapper
      .findAll("button")
      .find((b) => b.text() === "Sign in with a password")!
      .trigger("click");
    expect(tick().element.checked).toBe(true);
    await tick().setValue(false);
    await wrapper.get('input[type="email"]').setValue("office@harborpine.example");
    await wrapper.get('input[type="password"]').setValue("harbor-pine-front-desk");
    await wrapper.get("form").trigger("submit");
    await flushPromises();
    expect(sent(fetchMock, "POST /portal/sessions")).toMatchObject({ remember: false });
  });

  it("goes to Choose an account after a password, for somebody who signs in for several, and on from it after", async () => {
    for (const [from, to] of [
      ["/sign-in?next=/invoices", "/accounts?next=/invoices"],
      ["/sign-in", "/accounts"],
    ] as const) {
      fetchMock.mockReset();
      answer(fetchMock, { "POST /portal/sessions": () => json({ ...jamie, choose: true }, 201) });
      const { wrapper, router } = await open(from);
      await wrapper
        .findAll("button")
        .find((b) => b.text() === "Sign in with a password")!
        .trigger("click");
      await wrapper.get('input[type="email"]').setValue("jamie.cole@bookkeeping.example");
      await wrapper.get('input[type="password"]').setValue("cole-bookkeeping-ledger");
      await wrapper.get("form").trigger("submit");
      await flushPromises();
      expect(router.currentRoute.value.fullPath).toBe(to);
      wrapper.unmount();
    }
  });

  it("says a wrong password in one message, and empties it", async () => {
    answer(fetchMock, { "POST /portal/sessions": () => json({ error: "x", code: "invalid_credentials" }, 401) });
    const { wrapper } = await open();
    await wrapper
      .findAll("button")
      .find((b) => b.text() === "Sign in with a password")!
      .trigger("click");
    await wrapper.get('input[type="email"]').setValue("office@harborpine.example");
    await wrapper.get('input[type="password"]').setValue("harbor-pine-back-door");
    await wrapper.get("form").trigger("submit");
    await flushPromises();
    expect(wrapper.get('[role="alert"]').text()).toBe(
      "That email and password do not match. Check both, or email yourself a sign-in link.",
    );
    expect((wrapper.get('input[type="password"]').element as HTMLInputElement).value).toBe("");
    expect(wrapper.get('input[type="password"]').classes()).toContain("is-invalid");
  });

  it("says until when a password is locked, takes none until then, offers a link meanwhile, and opens again after", async () => {
    vi.useFakeTimers({ toFake: ["setTimeout", "clearTimeout", "Date"] });
    vi.setSystemTime(new Date(2026, 11, 9, 9, 2));
    const until = new Date(2026, 11, 9, 9, 17).toISOString();
    answer(fetchMock, {
      "POST /portal/sessions": () => json({ error: "x", code: "account_locked", details: { until } }, 423),
      ...linkAsked,
    });
    const { wrapper } = await open();
    await wrapper
      .findAll("button")
      .find((b) => b.text() === "Sign in with a password")!
      .trigger("click");
    await wrapper.get('input[type="email"]').setValue("office@harborpine.example");
    await wrapper.get('input[type="password"]').setValue("harbor-pine-back-door");
    await wrapper.get("form").trigger("submit");
    await flushPromises();
    expect(wrapper.get('[role="alert"]').text()).toBe(
      "The password is locked for now. Five wrong passwords were typed in a row. It unlocks by itself at 9:17 AM, and an emailed link works now.",
    );
    expect(wrapper.get('button[type="submit"]').attributes("disabled")).toBeDefined();
    expect(wrapper.get('input[type="password"]').attributes("disabled")).toBeDefined();
    const instead = wrapper.findAll("button").find((b) => b.text() === "Email me a sign-in link instead")!;
    expect(instead.attributes("disabled")).toBeUndefined();

    vi.advanceTimersByTime(15 * 60 * 1000);
    await flushPromises();
    expect(wrapper.find('[role="alert"]').exists()).toBe(false);
    expect(wrapper.get('button[type="submit"]').attributes("disabled")).toBeUndefined();

    // Forgot it? emails a link to the address typed.
    await wrapper
      .findAll("button")
      .find((b) => b.text() === "Forgot it? Email me a sign-in link")!
      .trigger("click");
    await flushPromises();
    expect(sent(fetchMock, "POST /portal/sign-in-links")).toEqual({
      email: "office@harborpine.example",
      remember: false,
    });
    expect(wrapper.get("h1").text()).toBe("Check your email");
  });

  it("leaves alone what is said since, of a link asked for meanwhile, when the password's lock lifts", async () => {
    vi.useFakeTimers({ toFake: ["setTimeout", "clearTimeout", "Date"] });
    vi.setSystemTime(new Date(2026, 11, 9, 9, 2));
    const until = new Date(2026, 11, 9, 9, 17).toISOString();
    answer(fetchMock, {
      "POST /portal/sessions": () => json({ error: "x", code: "account_locked", details: { until } }, 423),
      ...linkAsked,
    });
    const { wrapper } = await open();
    const press = (says: string) =>
      wrapper
        .findAll("button")
        .find((b) => b.text() === says)!
        .trigger("click");
    await press("Sign in with a password");
    await wrapper.get('input[type="email"]').setValue("office@harborpine.example");
    await wrapper.get('input[type="password"]').setValue("harbor-pine-back-door");
    await wrapper.get("form").trigger("submit");
    await flushPromises();
    await press("Email me a sign-in link instead");
    await flushPromises();
    expect(wrapper.get("h1").text()).toBe("Check your email");
    const often = "Too many sign-in links have been asked for from your network. Try again in a few minutes.";
    answer(fetchMock, {
      "POST /portal/sign-in-links": () => json({ error: often, code: "rate_limited" }, 429),
    });
    await press("Send it again");
    await flushPromises();
    expect(wrapper.get('[role="alert"]').text()).toBe(often);

    vi.advanceTimersByTime(15 * 60 * 1000);
    await flushPromises();
    expect(wrapper.get("h1").text()).toBe("Check your email");
    expect(wrapper.get('[role="alert"]').text()).toBe(often);
  });

  it("says an archived customer's account is closed", async () => {
    answer(fetchMock, { "POST /portal/sessions": () => json({ error: "x", code: "forbidden" }, 403) });
    const { wrapper } = await open();
    await wrapper
      .findAll("button")
      .find((b) => b.text() === "Sign in with a password")!
      .trigger("click");
    await wrapper.get('input[type="email"]').setValue("office@harborpine.example");
    await wrapper.get('input[type="password"]').setValue("harbor-pine-front-desk");
    await wrapper.get("form").trigger("submit");
    await flushPromises();
    expect(wrapper.get('[role="alert"]').text()).toBe(
      "This account is closed. It can no longer be signed in to. Get in touch if that is a mistake.",
    );
  });

  it("leaves the way in with a password out while the business takes none", async () => {
    const { wrapper } = await open();
    useBusinessStore().facts = { ...business, portal: { ...firstStart, passwords: false } };
    await flushPromises();
    expect(wrapper.findAll(".card button").map((b) => b.text())).toEqual(["Email me a sign-in link"]);
    expect(wrapper.find("hr").exists()).toBe(false);
    expect(wrapper.text()).toContain("Have an email with an invoice or a quote? Its link opens it without signing in.");
  });

  it("says a password refused as turned off in the server's words, and goes back to the link once it knows", async () => {
    const says = "Fjord Works has turned off signing in with a password. Email yourself a sign-in link.";
    answer(fetchMock, {
      "POST /portal/sessions": () => json({ error: says, code: "turned_off", details: { setting: "passwords" } }, 403),
      "GET /business": { ...business, portal: { ...firstStart, passwords: false } },
    });
    const { wrapper } = await open();
    useBusinessStore().init("/business");
    await wrapper
      .findAll("button")
      .find((b) => b.text() === "Sign in with a password")!
      .trigger("click");
    await wrapper.get('input[type="email"]').setValue("office@harborpine.example");
    await wrapper.get('input[type="password"]').setValue("harbor-pine-front-desk");
    await wrapper.get("form").trigger("submit");
    await flushPromises();
    expect(asked(fetchMock)).toEqual(["POST /portal/sessions", "GET /business"]);
    expect(wrapper.get('[role="alert"]').text()).toBe(says);
    expect(wrapper.find('input[type="password"]').exists()).toBe(false);
    expect(wrapper.findAll(".card button").map((b) => b.text())).toEqual(["Email me a sign-in link"]);
  });

  it("says what the server said of anything else", async () => {
    answer(fetchMock, {
      "POST /portal/sessions": () => json({ error: "internal error", code: "internal_error" }, 500),
    });
    const { wrapper } = await open();
    await wrapper
      .findAll("button")
      .find((b) => b.text() === "Sign in with a password")!
      .trigger("click");
    await wrapper.get('input[type="email"]').setValue("office@harborpine.example");
    await wrapper.get('input[type="password"]').setValue("harbor-pine-front-desk");
    await wrapper.get("form").trigger("submit");
    await flushPromises();
    expect(wrapper.get('[role="alert"]').text()).toBe("Something went wrong on the server. Try again in a moment.");
  });

  it("says how long a link works as the business has it, and as the server said when one was asked for", async () => {
    answer(fetchMock, { "POST /portal/sign-in-links": { minutes: 60 } });
    const { wrapper } = await open("/sign-in?link=expired");
    useBusinessStore().facts = { ...business, portal: { ...firstStart, link_for: "30m" } };
    await flushPromises();
    expect(wrapper.get('[role="alert"]').text()).toContain("A link works once, within 30 minutes of being sent.");
    await wrapper.get('input[type="email"]').setValue("office@harborpine.example");
    await wrapper.get("form").trigger("submit");
    await flushPromises();
    expect(wrapper.text()).toContain("It works once, within 1 hour, on any device.");
  });

  it("says a link has expired, with the address it went to filled in, for a new one in one click", async () => {
    answer(fetchMock, linkAsked);
    const { wrapper, router } = await open("/sign-in?link=expired&next=/invoices", {
      email: "office@harborpine.example",
    });
    expect(wrapper.get('[role="alert"]').text()).toBe(
      "That sign-in link has expired. A link works once, within 15 minutes of being sent. Send yourself a new one.",
    );
    expect((wrapper.get('input[type="email"]').element as HTMLInputElement).value).toBe("office@harborpine.example");
    expect(wrapper.get('button[type="submit"]').text()).toBe("Email me a new link");
    await wrapper.get("form").trigger("submit");
    await flushPromises();
    expect(wrapper.get("h1").text()).toBe("Check your email");
    // The address bar no longer says the link expired, and keeps where signing in goes.
    expect(router.currentRoute.value.fullPath).toBe("/sign-in?next=/invoices");
  });

  it("says a link has expired with no address when the server said none, and forgets it for a password", async () => {
    const { wrapper, router } = await open("/sign-in?link=expired");
    expect((wrapper.get('input[type="email"]').element as HTMLInputElement).value).toBe("");
    await wrapper
      .findAll("button")
      .find((b) => b.text() === "Sign in with a password")!
      .trigger("click");
    await flushPromises();
    expect(wrapper.find('[role="alert"]').exists()).toBe(false);
    expect(router.currentRoute.value.fullPath).toBe("/sign-in");
  });

  it("says an invitation that expired was one, and how long one works", async () => {
    const { wrapper } = await open("/sign-in?link=expired", { email: "office@harborpine.example", invited: true });
    expect(wrapper.get('[role="alert"]').text()).toBe(
      "That invitation has expired. An invitation works once, within 7 days of being sent. Send yourself a sign-in link.",
    );
    expect((wrapper.get('input[type="email"]').element as HTMLInputElement).value).toBe("office@harborpine.example");
  });

  it("keeps an address the history carries only for a link that expired", async () => {
    const { wrapper } = await open("/sign-in", { email: "office@harborpine.example" });
    expect((wrapper.get('input[type="email"]').element as HTMLInputElement).value).toBe("");
  });
});
