// SPDX-License-Identifier: Apache-2.0
import { flushPromises, mount, type VueWrapper } from "@vue/test-utils";
import { afterEach, beforeEach, describe, expect, it, vi } from "vitest";
import { createMemoryHistory, createRouter } from "vue-router";

import { answer, sent, type Answers } from "@/__tests__/answer";
import { json, sam } from "@/__tests__/staff";
import type { Setting, Settings, Value } from "@/features/settings/api";
import StaffSignInView from "@/features/settings/StaffSignInView.vue";
import { FIRST_RULES, useAdminSessionStore, type Staff } from "@/stores/adminSession";
import { useToastsStore } from "@/stores/toasts";

const fetchMock = vi.fn<typeof fetch>();
beforeEach(() => {
  vi.stubGlobal("fetch", fetchMock);
  // A day is said without its year when it is this year's.
  vi.useFakeTimers({ now: new Date(2026, 11, 24, 12), toFake: ["Date"] });
});
let wrapper: VueWrapper | null = null;
afterEach(() => {
  wrapper?.unmount();
  wrapper = null;
  fetchMock.mockReset();
  vi.unstubAllGlobals();
  vi.useRealTimers();
});

const admin: Staff = sam;
const billing: Staff = { ...sam, role: "billing", permissions: ["settings.read", "settings.billing"] };
const alex = { at: "2026-11-02T14:00:00Z", by: "Alex Rivera" };
const now = { at: "2026-12-24T15:00:00Z", by: "Sam Ortiz" };

// setting is a setting at its default, as the server sends it: every one here asks for the password typed lately.
const setting = (name: string, value: Value, more: Partial<Setting> = {}): Setting => ({
  name,
  kind: typeof value === "boolean" ? "boolean" : typeof value === "number" ? "integer" : "duration",
  value,
  default: value,
  secret: false,
  set: false,
  recent: true,
  choices: null,
  required: false,
  pinned: "",
  changed: null,
  ...more,
});

// settings are Settings › Staff sign-in as first start leaves them: passwords of 12 characters at least, common ones
// refused, a lock for 15 minutes after 5 wrong ones, reset links for 15 minutes, and a session ended after an hour
// unused and 12 hours at most.
function settings(change: Record<string, Partial<Setting>> = {}): Settings {
  const signin = [
    setting("password_length", 12),
    setting("refuse_common", true),
    setting("lock_tries", 5),
    setting("lock_minutes", 15),
    setting("reset_link_lasts", "15m", { choices: ["15m", "30m", "1h"] }),
    setting("idle_after", "1h", { choices: ["30m", "1h", "4h"] }),
    setting("session_lasts", "12h", { choices: ["8h", "12h", "24h"] }),
  ].map((s) => ({ ...s, ...change[s.name] }));
  return {
    sections: [{ name: "signin", settings: signin }],
    health: {},
    debug_ends_at: null,
    in_use: { currencies: {}, languages: {}, terms: {} },
    stripe: { webhook_url: "", events: [], last_event_at: null },
    paypal: { webhook_url: "", events: [], last_event_at: null, payments: 0, ready: false, saving: false, autopay: 0 },
    online: false,
    paying: null,
    expiring: [],
    late_fee_figures: { count: 0, totals: [], example: null },
    pictures: { logo: "", logo_dark: "", icon: "" },
    last_code: null,
  };
}

const SAVE = "PATCH /admin/settings/signin";
const answers = (more: Answers = {}): Answers => ({ "GET /admin/settings": settings(), ...more });
// saved answers a save with the settings as they then stand.
const saved = (values: Record<string, Value>) =>
  json({
    changed: Object.keys(values),
    cleared: [],
    settings: settings(
      Object.fromEntries(Object.entries(values).map(([name, value]) => [name, { value, changed: now }])),
    ),
  });

const Blank = { template: "<p>page</p>" };
async function open(more: Answers = {}, me: Staff = admin): Promise<VueWrapper> {
  useAdminSessionStore().me = me;
  answer(fetchMock, answers(more));
  const router = createRouter({
    history: createMemoryHistory(),
    routes: [
      { path: "/settings/general", name: "admin-settings-general", component: Blank },
      { path: "/settings/branding", name: "admin-settings-branding", component: Blank },
      { path: "/settings/invoicing", name: "admin-settings-invoicing", component: Blank },
      { path: "/settings/taxes", name: "admin-settings-taxes", component: Blank },
      { path: "/settings/payments", name: "admin-settings-payments", component: Blank },
      { path: "/settings/autopay", name: "admin-settings-autopay", component: Blank },
      { path: "/settings/late-fees", name: "admin-settings-late-fees", component: Blank },
      { path: "/settings/custom-fields", name: "admin-settings-custom-fields", component: Blank },
      { path: "/settings/portal", name: "admin-settings-portal", component: Blank },
      { path: "/settings/templates", name: "admin-settings-templates", component: Blank },
      { path: "/settings/mail", name: "admin-settings-mail", component: Blank },
      { path: "/settings/signin", name: "admin-settings-signin", component: StaffSignInView },
      { path: "/settings/team", name: "admin-settings-team", component: Blank },
      { path: "/settings/roles", name: "admin-settings-roles", component: Blank },
      { path: "/settings/server", name: "admin-settings-server", component: Blank },
    ],
  });
  await router.push("/settings/signin");
  wrapper = mount(StaffSignInView, { global: { plugins: [router] }, attachTo: document.body });
  await flushPromises();
  return wrapper;
}

// row is the row of a setting, found by its title.
function row(w: VueWrapper, title: string) {
  const found = w.findAll(".bc-set").find((r) => r.get("h3").text() === title);
  if (!found) {
    throw new Error(`no row ${title}`);
  }
  return found;
}
const titles = (w: VueWrapper): string[] => w.findAll(".bc-set h3").map((h) => h.text());
// box is a figure's box, found by what it is called.
const box = (w: VueWrapper, label: string) => w.get<HTMLInputElement>(`input[aria-label="${label}"]`);
const choose = (w: VueWrapper, label: string) => w.get<HTMLSelectElement>(`select[aria-label="${label}"]`);
// source is a row's source line as it reads.
const source = (w: VueWrapper, title: string): string =>
  row(w, title)
    .get(".src")
    .findAll(":scope > *")
    .map((part) => part.text())
    .join(" ");
const help = (w: VueWrapper, title: string): string => row(w, title).get("p").text();
const control = (w: VueWrapper, title: string): string =>
  row(w, title).get(".src").element.previousElementSibling!.textContent!.replace(/\s+/g, " ").trim();
const bar = (w: VueWrapper) => w.get(".bc-savebar .grow").text();
const toasts = () => useToastsStore().items.map((i) => i.message);
async function save(w: VueWrapper): Promise<void> {
  await w.get("form").trigger("submit");
  await flushPromises();
}

describe("Settings › Staff sign-in", () => {
  it("shows local accounts and sessions as drawn, each section asking for the password", async () => {
    const w = await open();
    expect(w.get(".bc-sub").text()).toBe("How staff sign in: local accounts, and how long a session lasts.");
    expect(w.findAll("section.card .bc-sec-head h2").map((h) => h.text())).toEqual([
      "Local accounts Asks you to sign in again",
      "Sessions Asks you to sign in again",
    ]);
    expect(w.findAll("section.card .bc-sec-head h2 .bc-recent i.bi-shield-lock")).toHaveLength(2);
    expect(w.findAll("section.card .bc-sec-head p").map((p) => p.text())).toEqual(["A password kept by BillCycle."]);
    // The chip is the section's, said once, and on none of the rows.
    expect(w.findAll(".bc-set .bc-recent")).toHaveLength(0);
    expect(titles(w)).toEqual([
      "Usernames",
      "Passwords are at least",
      "Common passwords",
      "Wrong passwords",
      "Reset links last",
      "Resetting a password",
      "Temporary passwords",
      "Sign out when unused for",
      "Sign out at the latest after",
      "Sign in again for a sensitive change",
    ]);
    // The page is listed in the side nav, between Sending mail and Team.
    const nav = w.findAll(".bc-sidenav a").map((a) => a.text());
    expect(nav.slice(nav.indexOf("Sending mail"), nav.indexOf("Team") + 1)).toEqual([
      "Sending mail",
      "Staff sign-in",
      "Team",
    ]);
    expect(w.get(".bc-sidenav a.router-link-active").text()).toBe("Staff sign-in");
    expect(w.get(".bc-sidenav a.router-link-active i").classes()).toContain("bi-shield-lock");

    expect(help(w, "Usernames")).toBe("Everyone signs in with a username and a password, on one form.");
    expect(row(w, "Usernames").find("a").exists()).toBe(false);
    expect(control(w, "Usernames")).toBe("One form for everyone");
    expect(row(w, "Usernames").find("i.bi-check-circle-fill.text-success").exists()).toBe(true);
    expect(source(w, "Usernames")).toBe("How BillCycle always works");

    expect(row(w, "Passwords are at least").find("h3 + p").exists()).toBe(false);
    expect(box(w, "Least length").element.value).toBe("12");
    expect(box(w, "Least length").attributes("inputmode")).toBe("numeric");
    expect(row(w, "Passwords are at least").get(".input-group-text").text()).toBe("characters");
    expect(source(w, "Passwords are at least")).toBe("Default: 12 characters");

    expect(help(w, "Common passwords")).toBe(
      "Checked against a list of common and leaked passwords kept on the server. Nothing is sent anywhere.",
    );
    expect(row(w, "Common passwords").get<HTMLInputElement>("input[role=switch]").element.checked).toBe(true);
    expect(row(w, "Common passwords").get("label").text()).toBe("Refuse common passwords");
    expect(source(w, "Common passwords")).toBe("Default: on");

    expect(help(w, "Wrong passwords")).toBe("Every address is slowed down after a few wrong tries, too.");
    expect([box(w, "Wrong tries before a lock").element.value, box(w, "Minutes locked").element.value]).toEqual([
      "5",
      "15",
    ]);
    expect(
      row(w, "Wrong passwords")
        .findAll(".input-group-text")
        .map((u) => u.text()),
    ).toEqual(["after", "tries", "lock", "min"]);
    expect(source(w, "Wrong passwords")).toBe("Default: lock for 15 minutes after 5");

    expect(help(w, "Reset links last")).toBe("A reset link works once, and is stored only as a hash.");
    expect(choose(w, "Reset links last").element.value).toBe("15m");
    expect(
      row(w, "Reset links last")
        .findAll("option")
        .map((o) => o.text()),
    ).toEqual(["15 minutes", "30 minutes", "1 hour"]);
    expect(source(w, "Reset links last")).toBe("Default: 15 minutes");

    expect(help(w, "Resetting a password")).toBe(
      "A local account can reset its own, with a link emailed to it. An Admin can send that link, or set a temporary password, on Team.",
    );
    expect(row(w, "Resetting a password").get("p a").attributes("href")).toBe("/settings/team");
    expect(control(w, "Resetting a password")).toBe("With an emailed link");
    expect(source(w, "Resetting a password")).toBe("How BillCycle always works");

    expect(help(w, "Temporary passwords")).toBe(
      "Set by an Admin on Team. They work once, within 24 hours, and must be changed at sign-in.",
    );
    expect(row(w, "Temporary passwords").get("p a").attributes("href")).toBe("/settings/team");
    expect(control(w, "Temporary passwords")).toBe("Always on");
    expect(source(w, "Temporary passwords")).toBe("Always");

    expect(row(w, "Sign out when unused for").find("h3 + p").exists()).toBe(false);
    expect(choose(w, "Sign out when unused for").element.value).toBe("1h");
    expect(
      row(w, "Sign out when unused for")
        .findAll("option")
        .map((o) => o.text()),
    ).toEqual(["30 minutes", "1 hour", "4 hours"]);
    expect(source(w, "Sign out when unused for")).toBe("Default: 1 hour");
    expect(choose(w, "Sign out at the latest after").element.value).toBe("12h");
    expect(
      row(w, "Sign out at the latest after")
        .findAll("option")
        .map((o) => o.text()),
    ).toEqual(["8 hours", "12 hours", "24 hours"]);
    expect(source(w, "Sign out at the latest after")).toBe("Default: 12 hours");

    expect(help(w, "Sign in again for a sensitive change")).toBe(
      "Keys, passwords, the team and these settings ask for the password when it was not typed in the last 15 minutes.",
    );
    expect(control(w, "Sign in again for a sensitive change")).toBe("Always on");
    expect(source(w, "Sign in again for a sensitive change")).toBe("Always");

    // The bar is the Sessions section's, at the foot of the page.
    expect(w.findAll("section.card")[1]!.find(".bc-savebar").exists()).toBe(true);
    expect(bar(w)).toBe("Every change here is saved when you press Save, and logged under Activity.");
    expect(w.text()).not.toMatch(/directory|two-step/i);
  });

  it("says how long a temporary password works and a typed one counts as the server does", async () => {
    useAdminSessionStore().rules = { ...FIRST_RULES, temporary_minutes: 48 * 60, recent_minutes: 10 };
    const w = await open();
    expect(help(w, "Temporary passwords")).toBe(
      "Set by an Admin on Team. They work once, within 48 hours, and must be changed at sign-in.",
    );
    expect(help(w, "Sign in again for a sensitive change")).toBe(
      "Keys, passwords, the team and these settings ask for the password when it was not typed in the last 10 minutes.",
    );
  });

  it("says who changed a setting, and what it was until it is saved, counting the lock once", async () => {
    const w = await open({
      "GET /admin/settings": settings({
        password_length: { value: 16, changed: alex },
        lock_minutes: { value: 60, changed: alex },
      }),
      [SAVE]: () => saved({ password_length: 20, lock_tries: 3, lock_minutes: 1440, session_lasts: "24h" }),
      "GET /admin/session": { staff: admin, rules: { ...FIRST_RULES, password_length: 20 } },
    });
    expect(source(w, "Passwords are at least")).toBe("Changed by Alex Rivera, Nov 2 · default 12 characters Reset");
    expect(source(w, "Wrong passwords")).toBe(
      "Changed by Alex Rivera, Nov 2 · default lock for 15 minutes after 5 Reset",
    );
    expect(box(w, "Minutes locked").element.value).toBe("60");

    await box(w, "Least length").setValue("20");
    expect(source(w, "Passwords are at least")).toBe("Not saved yet · was 16 characters");
    expect(row(w, "Passwords are at least").classes()).toContain("dirty");
    await box(w, "Wrong tries before a lock").setValue("3");
    expect(source(w, "Wrong passwords")).toBe("Not saved yet · was lock for 1 hour after 5");
    await box(w, "Minutes locked").setValue("1440");
    await choose(w, "Sign out at the latest after").setValue("24h");
    expect(source(w, "Sign out at the latest after")).toBe("Not saved yet · was 12 hours");
    // The lock's two boxes are one change.
    expect(bar(w)).toBe("3 unsaved changes");

    await save(w);
    expect(sent(fetchMock, SAVE)).toEqual({
      password_length: 20,
      lock_tries: 3,
      lock_minutes: 1440,
      session_lasts: "24h",
    });
    expect(toasts()).toEqual(["Saved."]);
    // The pages that say the rules have them as saved.
    expect(useAdminSessionStore().rules.password_length).toBe(20);
    expect(source(w, "Passwords are at least")).toBe("Changed by Sam Ortiz, Dec 24 · default 12 characters Reset");
    expect(source(w, "Wrong passwords")).toBe(
      "Changed by Sam Ortiz, Dec 24 · default lock for 15 minutes after 5 Reset",
    );
    expect(source(w, "Sign out at the latest after")).toBe("Changed by Sam Ortiz, Dec 24 · default 12 hours Reset");
    expect(bar(w)).toBe("Every change here is saved when you press Save, and logged under Activity.");
  });

  it("puts the defaults back as changes to save, and discards them", async () => {
    const w = await open({
      "GET /admin/settings": settings({
        refuse_common: { value: false, changed: alex },
        lock_tries: { value: 10, changed: alex },
        lock_minutes: { value: 30, changed: alex },
        idle_after: { value: "4h", changed: alex },
      }),
    });
    expect(row(w, "Common passwords").get<HTMLInputElement>("input[role=switch]").element.checked).toBe(false);
    await row(w, "Wrong passwords").get(".src button").trigger("click");
    expect([box(w, "Wrong tries before a lock").element.value, box(w, "Minutes locked").element.value]).toEqual([
      "5",
      "15",
    ]);
    expect(source(w, "Wrong passwords")).toBe("Not saved yet · was lock for 30 minutes after 10");
    await row(w, "Common passwords").get(".src button").trigger("click");
    expect(row(w, "Common passwords").get<HTMLInputElement>("input[role=switch]").element.checked).toBe(true);
    await row(w, "Sign out when unused for").get(".src button").trigger("click");
    expect(choose(w, "Sign out when unused for").element.value).toBe("1h");
    expect(bar(w)).toBe("3 unsaved changes");

    await w.get(".bc-savebar .btn-outline-secondary").trigger("click");
    expect(box(w, "Wrong tries before a lock").element.value).toBe("10");
    expect(choose(w, "Sign out when unused for").element.value).toBe("4h");
    expect(bar(w)).toBe("Every change here is saved when you press Save, and logged under Activity.");
  });

  it("sends a figure that is not a whole number as typed, and says beside its row what the server refused", async () => {
    const refusal = (setting: string, error: string) => () =>
      json({ error, code: "validation_failed", details: { setting } }, 422);
    const w = await open({
      [SAVE]: refusal("password_length", "The least length must be a whole number from 12 to 64."),
    });
    await box(w, "Least length").setValue("eight");
    await save(w);
    expect(sent(fetchMock, SAVE)).toEqual({ password_length: "eight" });
    expect(row(w, "Passwords are at least").get(".invalid-feedback").text()).toBe(
      "The least length must be a whole number from 12 to 64.",
    );
    expect(box(w, "Least length").classes()).toContain("is-invalid");
    expect(toasts()).toEqual([]);

    // One that names the minutes marks their box alone.
    answer(
      fetchMock,
      answers({ [SAVE]: refusal("lock_minutes", "The minutes locked must be a whole number from 1 to 1440.") }),
    );
    await box(w, "Least length").setValue("16");
    await box(w, "Minutes locked").setValue("0");
    await save(w);
    expect(row(w, "Wrong passwords").get(".invalid-feedback").text()).toBe(
      "The minutes locked must be a whole number from 1 to 1440.",
    );
    expect(box(w, "Minutes locked").classes()).toContain("is-invalid");
    expect(box(w, "Wrong tries before a lock").classes()).not.toContain("is-invalid");

    // One that names no row here is said above the bar.
    answer(fetchMock, answers({ [SAVE]: refusal("estimate_percent", "That is not a setting.") }));
    await save(w);
    expect(w.get(".alert-danger").text()).toBe("That is not a setting.");
  });

  it("shows a role that may not change them what they are, and how to change none", async () => {
    const w = await open({}, billing);
    expect(w.get("fieldset").attributes("disabled")).toBeDefined();
    expect(bar(w)).toBe("Your role can look at these settings, not change them.");
    expect(w.find(".bc-savebar button").exists()).toBe(false);
    await save(w);
    expect(sent(fetchMock, SAVE)).toBeUndefined();
  });

  it("says why it could not read the settings", async () => {
    const w = await open({
      "GET /admin/settings": () => json({ error: "The database is not answering." }, 503),
    });
    expect(w.get(".alert-danger").text()).toBe("The database is not answering.");
    expect(w.find("form").exists()).toBe(false);
  });
});
