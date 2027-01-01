// SPDX-License-Identifier: Apache-2.0
import { flushPromises, mount, type VueWrapper } from "@vue/test-utils";
import { afterEach, beforeEach, describe, expect, it, vi } from "vitest";
import { createMemoryHistory, createRouter } from "vue-router";

import { answer, asked, sent, type Answers } from "@/__tests__/answer";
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

// text is a setting of text at its default of nothing, and secret one that is sealed on the server, none at first.
const text = (name: string): Setting => setting(name, "", { kind: "text" });
const secret = (name: string): Setting => setting(name, "", { kind: "text", value: null, secret: true });

// settings are Settings › Staff sign-in as first start leaves them: the directory off, with nothing typed for it,
// passwords of 12 characters at least, common ones refused, a lock for 15 minutes after 5 wrong ones, reset links for
// 15 minutes, two-step sign-in off, and a session ended after an hour unused and 12 hours at most.
function settings(change: Record<string, Partial<Setting>> = {}): Settings {
  const signin = [
    setting("directory", false),
    text("directory_servers"),
    text("directory_ca"),
    text("bind_dn"),
    secret("bind_password"),
    text("base_dn"),
    text("user_filter"),
    text("directory_groups"),
    setting("password_length", 12),
    setting("refuse_common", true),
    setting("lock_tries", 5),
    setting("lock_minutes", 15),
    setting("reset_link_lasts", "15m", { choices: ["15m", "30m", "1h"] }),
    setting("two_step", false),
    setting("idle_after", "1h", { choices: ["30m", "1h", "4h"] }),
    setting("session_lasts", "12h", { choices: ["8h", "12h", "24h"] }),
  ].map((s) => ({ ...s, ...change[s.name] }));
  return {
    sections: [{ name: "signin", settings: signin }],
    health: {},
    debug_ends_at: null,
    in_use: { currencies: {}, languages: {}, terms: {} },
    stripe: { webhook_url: "", events: [], last_event_at: null, wallets: null },
    paypal: { webhook_url: "", events: [], last_event_at: null, payments: 0, ready: false, saving: false, autopay: 0 },
    online: false,
    paying: null,
    expiring: [],
    late_fee_figures: { count: 0, totals: [], example: null },
    pictures: { logo: "", logo_dark: "", icon: "" },
    last_code: null,
    charge_days: { issued: 0, due: 0 },
    bank_autopay: 0,
  };
}

const SAVE = "PATCH /admin/settings/signin";
const FACTS = "GET /admin/settings/signin/facts";
const answers = (more: Answers = {}): Answers => ({
  "GET /admin/settings": settings(),
  [FACTS]: { certificates: [], signed_in: {}, two_step: { set_up: 3, of: 4 } },
  ...more,
});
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
      { path: "/profile", name: "admin-profile", component: Blank },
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
// source is a row's source line as it reads: the one after its control, as a control can hold a line of its own.
const source = (w: VueWrapper, title: string): string =>
  row(w, title)
    .get("fieldset ~ .src")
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
  it("shows local accounts, two-step sign-in and sessions as drawn, each section asking for the password", async () => {
    const w = await open();
    expect(w.get(".bc-sub").text()).toBe(
      "How staff sign in: local accounts, the directory and its groups, two-step sign-in, and how long a session lasts.",
    );
    expect(w.findAll("section.card .bc-sec-head h2").map((h) => h.text())).toEqual([
      "Directory (AD/LDAP) Asks you to sign in again",
      "Local accounts Asks you to sign in again",
      "Two-step sign-in Asks you to sign in again",
      "Sessions Asks you to sign in again",
    ]);
    expect(w.findAll("section.card .bc-sec-head h2 .bc-recent i.bi-shield-lock")).toHaveLength(4);
    expect(w.findAll("section.card .bc-sec-head p").map((p) => p.text())).toEqual([
      "A password kept by BillCycle. At least one Admin keeps one, so admin can be reached when the directory is down.",
      "After the password, a 6-digit code from an authenticator app on the staff member's phone.",
    ]);
    // The chip is the section's, said once, and on none of the rows.
    expect(w.findAll(".bc-set .bc-recent")).toHaveLength(0);
    expect(titles(w)).toEqual([
      "Sign in with the directory",
      "Usernames",
      "Allow local accounts",
      "Passwords are at least",
      "Common passwords",
      "Wrong passwords",
      "Reset links last",
      "Resetting a password",
      "Temporary passwords",
      "Ask for a code",
      "Set up",
      "A lost phone",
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

    // Turned off, the directory is its switch alone.
    expect(help(w, "Sign in with the directory")).toBe(
      "Staff sign in with their directory account, and their groups give their role. Off: local accounts only.",
    );
    expect(row(w, "Sign in with the directory").get<HTMLInputElement>("input[role=switch]").element.checked).toBe(
      false,
    );
    expect(row(w, "Sign in with the directory").get("label").text()).toBe("Use the directory");
    expect(source(w, "Sign in with the directory")).toBe("Default: off");

    expect(help(w, "Usernames")).toBe(
      "Everyone signs in with a username and a password, on one form. BillCycle works out whether the account is local or in the directory.",
    );
    expect(row(w, "Usernames").find("a").exists()).toBe(false);
    expect(control(w, "Usernames")).toBe("One form for everyone");
    expect(row(w, "Usernames").find("i.bi-check-circle-fill.text-success").exists()).toBe(true);
    expect(source(w, "Usernames")).toBe("How BillCycle always works");

    // Local accounts are always allowed: the way in when the directory is down.
    const local = row(w, "Allow local accounts").get<HTMLInputElement>("input[role=switch]");
    expect([local.element.checked, local.element.disabled]).toEqual([true, true]);
    expect(row(w, "Allow local accounts").get("label").text()).toBe("Local accounts");
    expect(source(w, "Allow local accounts")).toBe("Always: the way in when the directory is down");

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
      "A local account can reset its own, with a link emailed to it. An Admin can send that link, or set a temporary password, on Team. A directory password is reset in the directory.",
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

    // Two-step sign-in, off as first start leaves it, with how many of the staff who can sign in have set it up, and
    // what an Admin does for a lost phone. The drawing's link to the sign-in page is left out, as the one under
    // Usernames is.
    expect(help(w, "Ask for a code")).toBe("For every staff member, local and directory alike.");
    expect(row(w, "Ask for a code").find("p a").exists()).toBe(false);
    expect(row(w, "Ask for a code").get<HTMLInputElement>("input[role=switch]").element.checked).toBe(false);
    expect(row(w, "Ask for a code").get("label").text()).toBe("Two-step sign-in for all staff");
    expect(source(w, "Ask for a code")).toBe("Default: off");
    expect(help(w, "Set up")).toBe(
      "Each person sets it up at their first sign-in after it is turned on, on Your profile.",
    );
    expect(row(w, "Set up").get("p a").attributes("href")).toBe("/profile");
    expect(control(w, "Set up")).toBe("3 of 4 staff · Team");
    expect(row(w, "Set up").get(".fw-semibold").text()).toBe("3 of 4");
    expect(row(w, "Set up").get(".text-body-secondary a").attributes("href")).toBe("/settings/team");
    expect(source(w, "Set up")).toBe("Counted from the team");
    expect(help(w, "A lost phone")).toBe(
      "An Admin resets that person's two-step on Team, and they set it up again at their next sign-in.",
    );
    expect(control(w, "A lost phone")).toBe("Reset by an Admin");
    expect(row(w, "A lost phone").find("i.bi-check-circle-fill.text-success").exists()).toBe(true);
    expect(source(w, "A lost phone")).toBe("How BillCycle always works");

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
    expect(w.findAll("section.card")[3]!.find(".bc-savebar").exists()).toBe(true);
    expect(bar(w)).toBe("Every change here is saved when you press Save, and logged under Activity.");
  });

  it("turns two-step sign-in on for all staff, saying who did and since when", async () => {
    const w = await open({
      [SAVE]: () => saved({ two_step: true }),
      "GET /admin/session": { staff: admin, rules: FIRST_RULES },
    });
    await row(w, "Ask for a code").get("input[role=switch]").setValue(true);
    expect(source(w, "Ask for a code")).toBe("Not saved yet · was off");
    expect(bar(w)).toBe("1 unsaved change");
    await save(w);
    expect(sent(fetchMock, SAVE)).toEqual({ two_step: true });
    expect(toasts()).toEqual(["Saved."]);
    expect(source(w, "Ask for a code")).toBe("Changed by Sam Ortiz, Dec 24 · default off Reset");
    // Turning it off again is a change to save, as any is.
    await row(w, "Ask for a code").get(".src button").trigger("click");
    expect(row(w, "Ask for a code").get<HTMLInputElement>("input[role=switch]").element.checked).toBe(false);
    expect(bar(w)).toBe("1 unsaved change");
  });

  it("says nothing of how many have set two-step sign-in up until it is read", async () => {
    const w = await open({
      [FACTS]: () => json({ error: "The database is not answering.", code: "internal_error" }, 500),
    });
    expect(control(w, "Set up")).toBe("");
    expect(source(w, "Set up")).toBe("Counted from the team");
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

  it("saves the lengths and the switches as chosen, and puts each one's default back", async () => {
    const w = await open({
      [SAVE]: () =>
        saved({
          password_length: 16,
          refuse_common: false,
          reset_link_lasts: "1h",
          two_step: true,
          idle_after: "30m",
          session_lasts: "8h",
        }),
      "GET /admin/session": { staff: admin, rules: FIRST_RULES },
    });
    const isOn = (title: string) => row(w, title).get<HTMLInputElement>("input[role=switch]").element.checked;
    await box(w, "Least length").setValue("16");
    await row(w, "Common passwords").get("input[role=switch]").setValue(false);
    await choose(w, "Reset links last").setValue("1h");
    await row(w, "Ask for a code").get("input[role=switch]").setValue(true);
    await choose(w, "Sign out when unused for").setValue("30m");
    await choose(w, "Sign out at the latest after").setValue("8h");
    await save(w);
    expect(sent(fetchMock, SAVE)).toEqual({
      password_length: 16,
      refuse_common: false,
      reset_link_lasts: "1h",
      two_step: true,
      idle_after: "30m",
      session_lasts: "8h",
    });

    for (const title of [
      "Passwords are at least",
      "Common passwords",
      "Reset links last",
      "Ask for a code",
      "Sign out when unused for",
      "Sign out at the latest after",
    ]) {
      await row(w, title).get(".src button").trigger("click");
      expect(source(w, title), title).toMatch(/^Not saved yet · was /);
    }
    expect(box(w, "Least length").element.value).toBe("12");
    expect([isOn("Common passwords"), isOn("Ask for a code")]).toEqual([true, false]);
    expect(
      ["Reset links last", "Sign out when unused for", "Sign out at the latest after"].map(
        (l) => choose(w, l).element.value,
      ),
    ).toEqual(["15m", "1h", "12h"]);
    expect(bar(w)).toBe("6 unsaved changes");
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

  // onDirectory is a directory saved on: dc1, the authority's certificate, the bind account with its password sealed,
  // where people are, and two groups.
  const onDirectory = (change: Record<string, Partial<Setting>> = {}) =>
    settings({
      directory: { value: true, changed: alex },
      directory_servers: { value: "ldaps://dc1.example.com:636", changed: alex },
      directory_ca: { value: "-----BEGIN CERTIFICATE-----\nMIIB\n-----END CERTIFICATE-----", changed: alex },
      bind_dn: { value: "CN=svc-billcycle,OU=Service Accounts,DC=example,DC=com", changed: alex },
      bind_password: { set: true, changed: alex },
      base_dn: { value: "DC=example,DC=com", changed: alex },
      user_filter: { value: "(&(objectClass=user)(sAMAccountName={username}))", changed: alex },
      directory_groups: {
        value:
          "admin: CN=BillCycle Admins,OU=Groups,DC=example,DC=com\nbilling: CN=Accounting,OU=Groups,DC=example,DC=com",
        changed: alex,
      },
      ...change,
    });
  const groupRows = (w: VueWrapper) =>
    row(w, "Groups and roles")
      .findAll("tbody tr")
      .map((tr) => [
        tr
          .get("td")
          .findAll("span")
          .map((name) => name.text())
          .join(" "),
        tr.get("select").element.value,
      ]);
  const warning = (w: VueWrapper) => w.get(".alert-warning[role=note]").text();
  // certificate is what the certificate's row names, and its button.
  const certificate = (w: VueWrapper) => [
    row(w, "Certificate").get("span.small").text(),
    row(w, "Certificate").get("button").text(),
  ];

  it("shows a saved directory as drawn", async () => {
    const w = await open({ "GET /admin/settings": onDirectory() });
    expect(w.findAll("section.card .bc-sec-head p")[0]!.text()).toBe(
      "Staff sign in with their directory username and password, and their groups give their role.",
    );
    expect(titles(w).slice(0, 6)).toEqual([
      "Sign in with the directory",
      "Servers",
      "Certificate",
      "Bind account",
      "Where people are",
      "Groups and roles",
    ]);
    expect(row(w, "Sign in with the directory").find("h3 + p").exists()).toBe(false);
    expect(source(w, "Sign in with the directory")).toBe("Changed by Alex Rivera, Nov 2 · default off Reset");

    expect(help(w, "Servers")).toBe("Tried in order. LDAPS, or StartTLS on port 389.");
    expect(box(w, "Server").element.value).toBe("ldaps://dc1.example.com:636");
    expect(w.find('input[aria-label="Backup server"]').exists()).toBe(false);
    // The button spans the box, as the backup's box will once it is asked for.
    expect(row(w, "Servers").get(".d-grid > button").text()).toBe("Add a backup server");
    expect(source(w, "Servers")).toBe("Changed by Alex Rivera, Nov 2 · default none Reset");

    expect(help(w, "Certificate")).toBe("The authority that signed the directory's certificate, when it is your own.");
    expect(certificate(w)).toEqual(["A certificate of your own", "Replace"]);
    expect(source(w, "Certificate")).toBe("Changed by Alex Rivera, Nov 2 · default the public authorities Reset");

    expect(help(w, "Bind account")).toBe("A service account that may read users and groups, and nothing more.");
    expect(w.get<HTMLTextAreaElement>('textarea[aria-label="Bind DN"]').element.value).toBe(
      "CN=svc-billcycle,OU=Service Accounts,DC=example,DC=com",
    );
    expect(row(w, "Bind account").get("input[readonly]").attributes("aria-label")).toBe(
      "Saved and sealed: it is never shown",
    );
    expect(row(w, "Bind account").get(".d-grid .src").text()).toBe(
      "Sealed and write-only · saved by Alex Rivera, Nov 2",
    );
    expect(source(w, "Bind account")).toBe("Changed by Alex Rivera, Nov 2 · default none Reset");

    expect(help(w, "Where people are")).toBe("The base DN to search under, and how a username is found.");
    expect(box(w, "Base DN").element.value).toBe("DC=example,DC=com");
    expect(w.get<HTMLTextAreaElement>('textarea[aria-label="User filter"]').element.value).toBe(
      "(&(objectClass=user)(sAMAccountName={username}))",
    );
    expect(w.get<HTMLTextAreaElement>('textarea[aria-label="User filter"]').attributes("placeholder")).toBe(
      "(&(objectClass=user)(sAMAccountName={username}))",
    );
    expect(source(w, "Where people are")).toBe("Changed by Alex Rivera, Nov 2 · default none Reset");

    expect(help(w, "Groups and roles")).toMatch(/^Each group gives a role, Admin included\./);
    expect(groupRows(w)).toEqual([
      ["BillCycle Admins CN=BillCycle Admins,OU=Groups,DC=example,DC=com", "admin"],
      ["Accounting CN=Accounting,OU=Groups,DC=example,DC=com", "billing"],
    ]);
    expect(source(w, "Groups and roles")).toBe("Changed by Alex Rivera, Nov 2 · default no groups Reset");
    expect(
      choose(w, "Role for Accounting")
        .findAll("option")
        .map((o) => o.text()),
    ).toEqual(["Admin", "Billing", "Staff", "Viewer"]);
    expect(warning(w)).toBe(
      "Members of BillCycle Admins are Admins here, so whoever can change that group's members in the directory decides who is an Admin. Keep it to people who already are.",
    );
    expect(bar(w)).toBe("Saving tries the directory first, so a change cannot lock you out.");
  });

  it("turns the directory on, its settings following, and sends them as lines", async () => {
    const w = await open({ [SAVE]: () => json({ error: "The directory is not answering." }, 503) });
    await row(w, "Sign in with the directory").get("input[role=switch]").setValue(true);
    expect(titles(w).slice(0, 6)).toEqual([
      "Sign in with the directory",
      "Servers",
      "Certificate",
      "Bind account",
      "Where people are",
      "Groups and roles",
    ]);
    expect(bar(w)).toBe("1 unsaved change · the directory is tried again first");
    expect(certificate(w)).toEqual(["The public authorities", "Add a certificate"]);
    expect(source(w, "Groups and roles")).toBe("Default: no groups");
    expect(w.find(".alert-warning[role=note]").exists()).toBe(false);

    await box(w, "Server").setValue(" ldaps://dc1.example.com ");
    await row(w, "Servers").get("button").trigger("click");
    expect(document.activeElement).toBe(box(w, "Backup server").element);
    await box(w, "Backup server").setValue("ldap://10.0.4.12");
    expect(source(w, "Servers")).toBe("Not saved yet · was none");
    await w.get('textarea[aria-label="Bind DN"]').setValue("cn=billcycle,dc=example,dc=com");
    await row(w, "Bind account").get("input[type=password]").setValue("looks people up");
    await box(w, "Base DN").setValue("dc=example,dc=com");

    await row(w, "Groups and roles").get("button.btn-sm:not([aria-label])").trigger("click");
    expect(document.activeElement).toBe(box(w, "Group DN").element);
    await choose(w, "Role for the new group").setValue("admin");
    await box(w, "Group DN").setValue("cn=Admins\\, Owners,ou=groups,dc=example,dc=com");
    expect(groupRows(w)).toEqual([["", "admin"]]);
    expect(warning(w)).toBe(
      "Members of Admins, Owners are Admins here, so whoever can change that group's members in the directory decides who is an Admin. Keep it to people who already are.",
    );
    await row(w, "Groups and roles").get("button.btn-sm:not([aria-label])").trigger("click");
    await choose(w, "Role for the new group").setValue("admin");
    await w.findAll<HTMLInputElement>('input[aria-label="Group DN"]')[1]!.setValue("cn=It,dc=example,dc=com");
    expect(warning(w)).toMatch(
      /^Members of Admins, Owners and It are Admins here, so whoever can change those groups'/,
    );
    await w.get('button[aria-label="Remove It"]').trigger("click");
    expect(bar(w)).toBe("5 unsaved changes · the directory is tried again first");

    await save(w);
    expect(sent(fetchMock, SAVE)).toEqual({
      directory: true,
      directory_servers: "ldaps://dc1.example.com\nldap://10.0.4.12",
      bind_dn: "cn=billcycle,dc=example,dc=com",
      bind_password: "looks people up",
      base_dn: "dc=example,dc=com",
      directory_groups: "admin: cn=Admins\\, Owners,ou=groups,dc=example,dc=com",
    });
    expect(w.get(".alert-danger").text()).toBe("The directory is not answering.");
  });

  it("finds people by the filter typed, and turns the directory off again with Reset", async () => {
    const filter = "(&(objectClass=person)(uid={username}))";
    const w = await open({ "GET /admin/settings": onDirectory(), [SAVE]: () => saved({ directory: false }) });
    await w.get('textarea[aria-label="User filter"]').setValue(filter);
    expect(source(w, "Where people are")).toBe("Not saved yet · was DC=example,DC=com");
    expect(bar(w)).toBe("1 unsaved change · the directory is tried again first");
    // Turned off, its settings are put away as they were typed, and saving them tries nothing.
    await row(w, "Sign in with the directory").get(".src button").trigger("click");
    expect(titles(w)).not.toContain("Where people are");
    expect(bar(w)).toBe("2 unsaved changes");
    await save(w);
    expect(sent(fetchMock, SAVE)).toEqual({ directory: false, user_filter: filter });
    expect(source(w, "Sign in with the directory")).toBe("Changed by Sam Ortiz, Dec 24 · default off Reset");
  });

  // Reset puts back the default of nothing, as it was before the directory was set up. While the directory is on, the
  // server refuses to be without a server, a bind account or a base DN, which is said under the row as ever.
  const reset = (w: VueWrapper, title: string) => row(w, title).get("fieldset ~ .src button").trigger("click");
  const refusing = (setting: string, error: string) => ({
    [SAVE]: () => json({ error, code: "validation_failed", details: { setting } }, 422),
  });

  it("clears the servers with Reset, the backup too, and asks for the bind password again", async () => {
    const needed = "Give the directory's server, such as ldaps://dc1.example.com.";
    const w = await open({
      "GET /admin/settings": onDirectory({
        directory_servers: { value: "ldaps://dc1.example.com:636\nldap://10.0.4.12", changed: alex },
      }),
      ...refusing("directory_servers", needed),
    });
    expect(box(w, "Backup server").element.value).toBe("ldap://10.0.4.12");
    await reset(w, "Servers");
    expect(box(w, "Server").element.value).toBe("");
    expect(w.find('input[aria-label="Backup server"]').exists()).toBe(false);
    expect(row(w, "Servers").get(".d-grid > button").text()).toBe("Add a backup server");
    expect(source(w, "Servers")).toBe("Not saved yet · was dc1 and 10.0.4.12");
    expect(source(w, "Bind account")).toBe(
      "Not saved yet · type the bind password again for the new server or account",
    );
    expect(bar(w)).toBe("1 unsaved change · the directory is tried again first");
    await save(w);
    expect(sent(fetchMock, SAVE)).toEqual({ directory_servers: "" });
    expect(row(w, "Servers").get(".invalid-feedback").text()).toBe(needed);
    expect(box(w, "Server").classes()).toContain("is-invalid");
  });

  it("clears the bind account and its sealed password together with Reset, until the change is discarded", async () => {
    const needed = "Give the bind account that looks people up, such as cn=billcycle,ou=service,dc=example,dc=com.";
    const w = await open({ "GET /admin/settings": onDirectory(), ...refusing("bind_dn", needed) });
    const dn = () => w.get<HTMLTextAreaElement>('textarea[aria-label="Bind DN"]').element;
    await reset(w, "Bind account");
    expect(dn().value).toBe("");
    // The dots of the sealed password give way to an empty field, as when it is left empty to remove it.
    expect(row(w, "Bind account").find("input[readonly]").exists()).toBe(false);
    expect(row(w, "Bind account").get<HTMLInputElement>("input[type=password]").element.value).toBe("");
    expect(row(w, "Bind account").find(".d-grid .src").exists()).toBe(false);
    expect(source(w, "Bind account")).toBe(
      "Not saved yet · was CN=svc-billcycle,OU=Service Accounts,DC=example,DC=com",
    );
    expect(bar(w)).toBe("1 unsaved change · the directory is tried again first");
    await save(w);
    expect(sent(fetchMock, SAVE)).toEqual({ bind_dn: "", bind_password: "" });
    expect(row(w, "Bind account").get(".invalid-feedback").text()).toBe(needed);
    expect(dn().classList).toContain("is-invalid");

    await w
      .findAll(".bc-savebar button")
      .find((b) => b.text() === "Discard")!
      .trigger("click");
    expect(dn().value).toBe("CN=svc-billcycle,OU=Service Accounts,DC=example,DC=com");
    expect(row(w, "Bind account").find("input[readonly]").exists()).toBe(true);
    expect(source(w, "Bind account")).toBe("Changed by Alex Rivera, Nov 2 · default none Reset");
  });

  // A password that went with its server, or was never saved, was none; one that was sealed is said to have been.
  it.each<[boolean, string]>([
    [true, "the sealed password"],
    [false, "none"],
  ])("says what the bind password was while it alone is changed: sealed %s", async (set, was) => {
    const w = await open({ "GET /admin/settings": onDirectory({ bind_password: { set, changed: null } }) });
    if (set) {
      await row(w, "Bind account").get(".input-group button").trigger("click");
    }
    await row(w, "Bind account").get("input[type=password]").setValue("looks people up");
    expect(source(w, "Bind account")).toBe(`Not saved yet · was ${was}`);
  });

  it("clears the base DN and the user filter together with Reset", async () => {
    const needed = "Give the base DN to look for people under, such as dc=example,dc=com.";
    const w = await open({ "GET /admin/settings": onDirectory(), ...refusing("base_dn", needed) });
    await reset(w, "Where people are");
    expect(box(w, "Base DN").element.value).toBe("");
    expect(w.get<HTMLTextAreaElement>('textarea[aria-label="User filter"]').element.value).toBe("");
    expect(source(w, "Where people are")).toBe("Not saved yet · was DC=example,DC=com");
    expect(bar(w)).toBe("1 unsaved change · the directory is tried again first");
    await save(w);
    expect(sent(fetchMock, SAVE)).toEqual({ base_dn: "", user_filter: "" });
    expect(row(w, "Where people are").get(".invalid-feedback").text()).toBe(needed);
  });

  it("clears the groups with Reset, and saves them so with the directory turned off", async () => {
    const w = await open({
      "GET /admin/settings": onDirectory(),
      [SAVE]: () => saved({ directory: false, directory_groups: "" }),
    });
    await reset(w, "Groups and roles");
    expect(groupRows(w)).toEqual([]);
    // No group is left to make an Admin, so there is nothing to warn of.
    expect(w.find(".alert-warning[role=note]").exists()).toBe(false);
    expect(source(w, "Groups and roles")).toBe("Not saved yet · was 2 groups");
    await row(w, "Sign in with the directory").get("input[role=switch]").setValue(false);
    expect(bar(w)).toBe("2 unsaved changes");
    await save(w);
    expect(sent(fetchMock, SAVE)).toEqual({ directory: false, directory_groups: "" });
    expect(toasts()).toEqual(["Saved."]);
  });

  // The server refuses to save a group without a role, or with one that BillCycle doesn't have, so one is only ever
  // met where the settings were written some other way.
  it("shows a group that has no role it knows with none chosen, and gives it the one chosen", async () => {
    const w = await open({
      "GET /admin/settings": onDirectory({
        directory_groups: { value: "CN=Bosses,DC=example,DC=com\nowner: CN=Owners,DC=example,DC=com", changed: alex },
        bind_password: { set: true, changed: null },
      }),
      [SAVE]: () =>
        json(
          {
            error: "Give each group a role.",
            code: "validation_failed",
            details: { setting: "directory_groups", line: 2 },
          },
          422,
        ),
    });
    expect(groupRows(w)).toEqual([
      ["Bosses CN=Bosses,DC=example,DC=com", ""],
      ["Owners CN=Owners,DC=example,DC=com", ""],
    ]);
    await choose(w, "Role for Bosses").setValue("admin");
    await save(w);
    expect(sent(fetchMock, SAVE)).toEqual({
      directory_groups: "admin: CN=Bosses,DC=example,DC=com\nowner: CN=Owners,DC=example,DC=com",
    });
    expect(choose(w, "Role for Owners").classes()).toContain("is-invalid");
    expect(choose(w, "Role for Bosses").classes()).not.toContain("is-invalid");
    // A bind password that nobody is known to have saved is said to be sealed, and no more.
    expect(row(w, "Bind account").get(".d-grid .src").text()).toBe("Sealed and write-only");
  });

  it("marks the first server when the servers are refused as a whole", async () => {
    const w = await open({
      [SAVE]: () =>
        json(
          {
            error: "Give the directory's server.",
            code: "validation_failed",
            details: { setting: "directory_servers" },
          },
          422,
        ),
    });
    await row(w, "Sign in with the directory").get("input[role=switch]").setValue(true);
    await row(w, "Servers").get("button").trigger("click");
    await save(w);
    expect(row(w, "Servers").get(".invalid-feedback").text()).toBe("Give the directory's server.");
    expect(box(w, "Server").classes()).toContain("is-invalid");
    expect(box(w, "Backup server").classes()).not.toContain("is-invalid");
  });

  it("says what the server refused at the box or the group it names", async () => {
    const refusal = (setting: string, line: number, error: string) => () =>
      json({ error, code: "validation_failed", details: { setting, line } }, 422);
    const w = await open({
      "GET /admin/settings": onDirectory(),
      [SAVE]: refusal("directory_groups", 2, "CN=Accounting,OU=Groups,DC=example,DC=com is given twice."),
    });
    await choose(w, "Role for Accounting").setValue("staff");
    await save(w);
    expect(row(w, "Groups and roles").get(".invalid-feedback").text()).toBe(
      "CN=Accounting,OU=Groups,DC=example,DC=com is given twice.",
    );
    expect(
      row(w, "Groups and roles")
        .findAll("tbody tr")
        .map((tr) => tr.classes("table-danger")),
    ).toEqual([false, true]);

    answer(
      fetchMock,
      answers({
        "GET /admin/settings": onDirectory(),
        [SAVE]: refusal("directory_servers", 2, '"ldap//dc2" is not a server.'),
      }),
    );
    await row(w, "Servers").get("button").trigger("click");
    await box(w, "Backup server").setValue("ldap//dc2");
    await row(w, "Bind account").get(".input-group button").trigger("click");
    await row(w, "Bind account").get("input[type=password]").setValue("again");
    await save(w);
    expect(box(w, "Backup server").classes()).toContain("is-invalid");
    expect(box(w, "Server").classes()).not.toContain("is-invalid");
  });

  it("asks for the bind password again for another server, and says when it went with one", async () => {
    const w = await open({
      "GET /admin/settings": onDirectory(),
      [SAVE]: () =>
        json({
          changed: ["directory", "directory_servers"],
          cleared: ["bind_password"],
          settings: settings({ directory_servers: { value: "ldaps://dc9.example.com", changed: now } }),
        }),
    });
    await box(w, "Server").setValue("ldaps://dc9.example.com");
    expect(source(w, "Bind account")).toBe(
      "Not saved yet · type the bind password again for the new server or account",
    );
    expect(row(w, "Bind account").get("input[readonly]").classes()).not.toContain("is-invalid");
    await row(w, "Sign in with the directory").get("input[role=switch]").setValue(false);
    await save(w);
    expect(w.get(".alert-warning[role=status]").text()).toBe(
      "The bind password was removed: it was typed for the servers and the bind account before they changed. Type it again before turning the directory on.",
    );
    expect(titles(w)[0]).toBe("Sign in with the directory");
    expect(titles(w)[1]).toBe("Usernames");
  });

  it("says which servers answered a save that tried them first, and where it was refused", async () => {
    const w = await open({
      "GET /admin/settings": onDirectory(),
      [SAVE]: () =>
        json({
          changed: ["directory_servers"],
          cleared: [],
          answered: ["ldaps://dc1.example.com:636", "ldap://10.0.4.12"],
          settings: onDirectory({
            directory_servers: { value: "ldaps://dc1.example.com:636\nldap://10.0.4.12", changed: now },
          }),
        }),
    });
    await row(w, "Servers").get("button").trigger("click");
    await box(w, "Backup server").setValue("ldap://10.0.4.12");
    await row(w, "Bind account").get(".input-group button").trigger("click");
    await row(w, "Bind account").get("input[type=password]").setValue("looks people up");
    await save(w);
    expect(toasts()).toEqual(["Saved: the directory answered from dc1 and 10.0.4.12."]);
    expect(box(w, "Backup server").element.value).toBe("ldap://10.0.4.12");

    // One server that answered is named alone.
    answer(
      fetchMock,
      answers({
        [SAVE]: () =>
          json({
            changed: ["base_dn"],
            cleared: [],
            answered: ["ldaps://dc1.example.com:636"],
            settings: onDirectory({ base_dn: { value: "OU=Staff,DC=example,DC=com", changed: now } }),
          }),
      }),
    );
    await box(w, "Base DN").setValue("OU=Staff,DC=example,DC=com");
    await save(w);
    expect(toasts().at(-1)).toBe("Saved: the directory answered from dc1.");

    // A refusal of turning it on is said at its switch.
    w.unmount();
    const off = await open({
      [SAVE]: () =>
        json(
          {
            error: "Keep an Admin with a local account before turning the directory on.",
            code: "conflict",
            details: { setting: "directory" },
          },
          409,
        ),
    });
    await row(off, "Sign in with the directory").get("input[role=switch]").setValue(true);
    await save(off);
    expect(row(off, "Sign in with the directory").get(".invalid-feedback").text()).toBe(
      "Keep an Admin with a local account before turning the directory on.",
    );
  });

  it("reads a certificate chosen as a file, and puts the public authorities back", async () => {
    const w = await open({ "GET /admin/settings": onDirectory({ directory_ca: {} }) });
    const pem = "-----BEGIN CERTIFICATE-----\nMIIC\n-----END CERTIFICATE-----\n";
    const field = w.get<HTMLInputElement>('input[type=file][aria-label="Choose the authority\'s certificate, in PEM"]');
    Object.defineProperty(field.element, "files", { value: [new File([pem], "example-root-ca.pem")] });
    await field.trigger("change");
    await flushPromises();
    expect(certificate(w)).toEqual(["example-root-ca.pem", "Replace"]);
    expect(source(w, "Certificate")).toBe("Not saved yet · was the public authorities");
    expect(bar(w)).toBe("1 unsaved change · the directory is tried again first");
    await save(w);
    expect(sent(fetchMock, SAVE)).toEqual({ directory_ca: pem });
  });

  it("opens the file chooser with its button, keeps the certificate when no file is chosen, and goes back to the public authorities with Reset", async () => {
    const w = await open({ "GET /admin/settings": onDirectory() });
    const field = w.get<HTMLInputElement>('input[type=file][aria-label="Choose the authority\'s certificate, in PEM"]');
    const opened = vi.spyOn(field.element, "click").mockImplementation(() => {});
    await row(w, "Certificate").get("button").trigger("click");
    expect(opened).toHaveBeenCalledOnce();
    await field.trigger("change");
    await flushPromises();
    expect(certificate(w)).toEqual(["A certificate of your own", "Replace"]);
    expect(bar(w)).toBe("Saving tries the directory first, so a change cannot lock you out.");

    await row(w, "Certificate").get(".src button").trigger("click");
    expect(certificate(w)).toEqual(["The public authorities", "Add a certificate"]);
    expect(source(w, "Certificate")).toBe("Not saved yet · was a certificate of your own");
    // The bind password goes only to servers known by the certificate it was typed for.
    expect(source(w, "Bind account")).toBe(
      "Not saved yet · type the bind password again for the new server or account",
    );
  });

  it("names the saved certificate, and who signed in with each group's role", async () => {
    const admins = "CN=BillCycle Admins,OU=Groups,DC=example,DC=com";
    const w = await open({
      "GET /admin/settings": onDirectory(),
      [FACTS]: {
        certificates: [{ subject: "Example Root CA", expires_at: "2036-12-01T12:00:00Z" }],
        signed_in: { [admins]: ["Alex Rivera", "Sam Ortiz"] },
      },
    });
    expect(certificate(w)).toEqual(["Example Root CA · until Dec 1, 2036", "Replace"]);
    expect(
      row(w, "Groups and roles")
        .findAll("thead th")
        .map((th) => th.text()),
    ).toEqual(["Directory group", "Role", "Signed in", "Remove"]);
    expect(
      row(w, "Groups and roles")
        .findAll("tbody td:nth-child(3)")
        .map((td) => td.text()),
    ).toEqual(["Alex Rivera, Sam Ortiz", "No one yet"]);

    // A bundle goes by its first certificate, and the soonest to stop working.
    w.unmount();
    const bundle = await open({
      "GET /admin/settings": onDirectory(),
      [FACTS]: {
        certificates: [
          { subject: "Example Root CA", expires_at: "2036-12-01T12:00:00Z" },
          { subject: "Example Issuing CA", expires_at: "2031-06-30T12:00:00Z" },
        ],
        signed_in: {},
      },
    });
    expect(certificate(bundle)).toEqual(["Example Root CA and 1 more · until Jun 30, 2031", "Replace"]);
  });

  // TESTS is where Test with my account goes; tested answers it.
  const TESTS = "POST /admin/settings/signin/directory-tests";
  const dc1 = "ldaps://dc1.example.com:636";
  const dc2 = "ldaps://dc2.example.com:636";
  const step = (name: string, server: string, more: Record<string, unknown> = {}) => ({
    name,
    server,
    state: "passed",
    why: "",
    detail: "",
    took_ms: 12,
    ...more,
  });
  const alexFound = {
    username: "arivera",
    name: "Alex Rivera",
    email: "alex@example.com",
    role: "admin",
    group: "CN=BillCycle Admins,OU=Groups,DC=example,DC=com",
  };
  const tested = (more: Record<string, unknown> = {}) => ({
    steps: [step("reach", dc1), step("bind", dc1), step("base", dc1)],
    stopped: null,
    answered: [dc1],
    took_ms: 84,
    person: alexFound,
    local_has_username: false,
    you_are_local: true,
    ...more,
  });
  // testAs types a username and a password into the Test, and tests.
  async function testAs(w: VueWrapper, username = "arivera", password = "correct-horse"): Promise<void> {
    const fields = w.findAll<HTMLInputElement>("[data-test=directory-try] input");
    await fields[0]!.setValue(username);
    await fields[1]!.setValue(password);
    await w.get("[data-test=directory-try] button").trigger("click");
    await flushPromises();
  }
  const note = (w: VueWrapper) => w.get("[data-test=directory-test] .alert");

  it("tests with my account as typed, and says what the directory answered, as drawn", async () => {
    const w = await open({
      "GET /admin/settings": onDirectory(),
      [TESTS]: tested({
        steps: [step("reach", dc1), step("bind", dc1), step("base", dc1), step("reach", dc2), step("bind", dc2)],
        answered: [dc1, dc2],
      }),
    });
    expect(w.get("[data-test=directory-try] h3").text()).toBe("Test with my account");
    expect(w.get("[data-test=directory-try] p").text()).toBe(
      "Signs in to the directory as you, with the settings above as typed. Nothing is saved, and the password is not kept.",
    );
    expect(w.findAll("[data-test=directory-try] label").map((l) => l.text())).toEqual([
      "Your directory username",
      "Password",
    ]);

    await row(w, "Servers").get("button").trigger("click");
    await box(w, "Backup server").setValue(dc2);
    await row(w, "Bind account").get(".input-group button").trigger("click");
    await row(w, "Bind account").get("input[type=password]").setValue("looks people up");
    await testAs(w);
    expect(sent(fetchMock, TESTS)).toEqual({
      username: "arivera",
      password: "correct-horse",
      settings: { directory_servers: `${dc1}\n${dc2}`, bind_password: "looks people up" },
    });
    expect(note(w).classes()).toContain("alert-success");
    expect(note(w).text()).toBe(
      "The directory answered in 84 ms, from dc1 and from dc2. Found Alex Rivera (arivera, alex@example.com) in BillCycle Admins, so you would sign in as an Admin. Your local account stays as it is.",
    );
    expect(bar(w)).toBe("2 unsaved changes · the directory is tried again first");

    // What it said stands while the settings it tried are what is typed.
    await box(w, "Base DN").setValue("OU=Staff,DC=example,DC=com");
    expect(w.find("[data-test=directory-test]").exists()).toBe(false);
  });

  it("holds Save while the directory refuses the bind account, as drawn", async () => {
    const w = await open({
      "GET /admin/settings": onDirectory(),
      // Both servers refuse it, and only the first is said: a sign-in that is refused there never asks the backup.
      [TESTS]: tested({
        steps: [
          step("reach", dc1),
          step("bind", dc1, { state: "failed", why: "refused", detail: "invalid credentials (LDAP 49)" }),
          step("base", dc1, { state: "not_reached" }),
          step("reach", dc2),
          step("bind", dc2, { state: "failed", why: "refused", detail: "invalid credentials (LDAP 49)" }),
          step("base", dc2, { state: "not_reached" }),
        ],
        stopped: step("bind", dc1, { state: "failed", why: "refused", detail: "invalid credentials (LDAP 49)" }),
        answered: [],
        person: null,
      }),
    });
    await row(w, "Bind account").get(".input-group button").trigger("click");
    await row(w, "Bind account").get("input[type=password]").setValue("wrong-password");
    await testAs(w);
    expect(note(w).classes()).toContain("alert-danger");
    expect(note(w).text()).toBe(
      "The directory refused the bind account: invalid credentials (LDAP 49). Check the bind DN and its password. Nothing was saved.",
    );
    expect(row(w, "Bind account").get(".invalid-feedback").text()).toBe("Refused: invalid credentials");
    expect(row(w, "Bind account").get("input[type=password]").classes()).toContain("is-invalid");
    expect(bar(w)).toBe("1 unsaved change · the directory must answer first");
    expect(w.get<HTMLButtonElement>(".bc-savebar button[type=submit]").element.disabled).toBe(true);
    await save(w);
    expect(sent(fetchMock, SAVE)).toBeUndefined();

    // Another password is another question: Save may try it.
    await row(w, "Bind account").get("input[type=password]").setValue("the right one");
    expect(bar(w)).toBe("1 unsaved change · the directory is tried again first");
    expect(row(w, "Bind account").find(".invalid-feedback").exists()).toBe(false);
  });

  it("has words for each answer the directory gives", async () => {
    const cases: [string, Record<string, unknown>, string, string][] = [
      [
        "a server passed over",
        {
          steps: [
            step("reach", dc1, {
              state: "failed",
              why: "not_answering",
              detail: "nothing came back on port 636 in 10 seconds",
            }),
            step("reach", dc2),
            step("bind", dc2),
            step("base", dc2),
          ],
          answered: [dc2],
        },
        "alert-success",
        "The directory answered in 84 ms, from dc2. Found Alex Rivera (arivera, alex@example.com) in BillCycle Admins, so you would sign in as an Admin. Your local account stays as it is. dc1 was passed over: nothing came back on port 636 in 10 seconds.",
      ],
      [
        "a backup that fails",
        {
          steps: [
            step("reach", dc1),
            step("bind", dc1),
            step("base", dc1),
            step("reach", dc2, {
              state: "failed",
              why: "not_answering",
              detail: "nothing came back on port 636 in 10 seconds",
            }),
          ],
        },
        "alert-success",
        "The directory answered in 84 ms, from dc1. Found Alex Rivera (arivera, alex@example.com) in BillCycle Admins, so you would sign in as an Admin. Your local account stays as it is. The backup server, dc2, failed the test: nothing came back on port 636 in 10 seconds.",
      ],
      [
        "every server passed over",
        {
          steps: [
            step("reach", dc1, { state: "failed", why: "not_answering", detail: "connection refused" }),
            step("reach", dc2, { state: "failed", why: "not_answering", detail: "connection refused" }),
          ],
          stopped: step("reach", dc1, { state: "failed", why: "not_answering", detail: "connection refused" }),
          answered: [],
          person: null,
        },
        "alert-danger",
        "dc1 is not answering: connection refused. Check the server and its port. Nothing was saved. The backup server, dc2, failed the test: connection refused.",
      ],
      [
        "nobody",
        {
          stopped: step("person", dc1, { state: "failed", why: "nobody", detail: "(sAMAccountName=arivera)" }),
          person: null,
        },
        "alert-danger",
        "The directory has nobody with the username arivera. It looked for (sAMAccountName=arivera). Check the username, the base DN and the user filter.",
      ],
      [
        "a wrong password",
        {
          stopped: step("password", dc1, { state: "failed", why: "refused", detail: "invalid credentials (LDAP 49)" }),
        },
        "alert-danger",
        "The directory refused your password: invalid credentials (LDAP 49).",
      ],
      [
        "in no group",
        {
          stopped: step("groups", dc1, {
            state: "failed",
            why: "no_group",
            detail: "the directory has no CN=Accounting,OU=Groups,DC=example,DC=com",
          }),
          person: { ...alexFound, role: "", group: "" },
        },
        "alert-danger",
        "You are in none of the groups above, so you could not sign in. Add yourself to one of them in the directory, or add one of your groups here. Of the groups above, the directory has no CN=Accounting,OU=Groups,DC=example,DC=com.",
      ],
      [
        "a certificate refused",
        {
          stopped: step("reach", dc1, {
            state: "failed",
            why: "not_trusted",
            detail: "x509: certificate signed by unknown authority",
          }),
          answered: [],
          person: null,
        },
        "alert-danger",
        "dc1's certificate is not trusted: x509: certificate signed by unknown authority. Check the certificate, and that the server's name is the one on its own. Nothing was saved.",
      ],
      [
        "a server that would not encrypt",
        {
          stopped: step("reach", dc1, { state: "failed", why: "not_encrypted", detail: "it does not take StartTLS" }),
          answered: [],
          person: null,
        },
        "alert-danger",
        "dc1 would not encrypt the connection: it does not take StartTLS. Use ldaps://, or a server that takes StartTLS. Nothing was saved.",
      ],
      [
        "a bind account it doesn't have",
        {
          stopped: step("bind", dc1, { state: "failed", why: "otherwise", detail: "invalid DN syntax (LDAP 34)" }),
          answered: [],
          person: null,
        },
        "alert-danger",
        "dc1 would not take the bind account: invalid DN syntax (LDAP 34). Check the bind DN. Nothing was saved.",
      ],
      [
        "a base DN it doesn't have",
        {
          stopped: step("base", dc1, { state: "failed", why: "otherwise", detail: "no such object (LDAP 32)" }),
          answered: [],
          person: null,
        },
        "alert-danger",
        "dc1 could not search the base DN: no such object (LDAP 32). Check the base DN, and that the bind account may read it. Nothing was saved.",
      ],
      [
        "several people",
        {
          stopped: step("person", dc1, { state: "failed", why: "several", detail: "(sAMAccountName=arivera)" }),
          person: null,
        },
        "alert-danger",
        "Several people in the directory have the username arivera, so nobody could sign in with it. It looked for (sAMAccountName=arivera). Have the user filter find one.",
      ],
      [
        "a search refused",
        {
          stopped: step("person", dc1, { state: "failed", why: "otherwise", detail: "size limit exceeded (LDAP 4)" }),
          person: null,
        },
        "alert-danger",
        "The directory could not look for arivera: size limit exceeded (LDAP 4).",
      ],
      [
        "a person kept out",
        { stopped: step("password", dc1, { state: "failed", why: "kept_out", detail: "the account is disabled" }) },
        "alert-danger",
        "The directory keeps you out: the account is disabled.",
      ],
      [
        "the groups not said",
        {
          stopped: step("groups", dc1, { state: "failed", why: "not_answering", detail: "the connection was closed" }),
          person: { ...alexFound, role: "", group: "" },
        },
        "alert-danger",
        "The directory could not say which groups you are in: the connection was closed.",
      ],
      [
        "somebody with no name or email there, tested by an Admin from the directory",
        { took_ms: 0, person: { ...alexFound, name: "", email: "" }, you_are_local: false },
        "alert-success",
        "The directory answered in under 1 ms, from dc1. Found arivera in BillCycle Admins, so you would sign in as an Admin.",
      ],
      [
        "a local account with that username",
        { local_has_username: true },
        "alert-warning",
        "A local account has the username arivera, so signing in as arivera uses it, and never reaches the directory.",
      ],
    ];
    for (const [name, answer_, tone, words] of cases) {
      const w = await open({ "GET /admin/settings": onDirectory(), [TESTS]: tested(answer_) });
      await testAs(w);
      expect(note(w).classes(), name).toContain(tone);
      expect(note(w).text().replace(/\s+/g, " "), name).toBe(words);
      w.unmount();
    }
  });

  it.each([
    ["Servers", "reach", "not_encrypted", "it does not take StartTLS", "Would not encrypt"],
    ["Servers", "reach", "not_answering", "connection refused", "Not answering"],
    ["Certificate", "reach", "not_trusted", "x509: certificate signed by unknown authority", "Not trusted"],
    ["Bind account", "bind", "otherwise", "invalid DN syntax (LDAP 34)", "Refused: invalid DN syntax"],
    ["Where people are", "base", "otherwise", "no such object (LDAP 32)", "Could not search it"],
  ])("points to %s when a server stops the test at %s: %s", async (title, name, why, detail, words) => {
    const w = await open({
      "GET /admin/settings": onDirectory(),
      [TESTS]: tested({ stopped: step(name, dc1, { state: "failed", why, detail }), answered: [], person: null }),
    });
    await testAs(w);
    expect(row(w, title).get(".invalid-feedback").text()).toBe(words);
    expect(w.findAll(".invalid-feedback")).toHaveLength(1);
    // Saving the settings as tested would be refused the same, so it waits.
    await row(w, "Common passwords").get("input[role=switch]").setValue(false);
    expect(bar(w)).toBe("1 unsaved change · the directory must answer first");
  });

  it("tests once however often it is asked, with Enter in either box", async () => {
    let answered: (r: Response) => void = () => {};
    const w = await open({
      "GET /admin/settings": onDirectory(),
      [TESTS]: () => new Promise<Response>((resolve) => (answered = resolve)),
    });
    const [username, password] = w.findAll<HTMLInputElement>("[data-test=directory-try] input");
    await username!.setValue("arivera");
    await password!.setValue("correct-horse");
    await username!.trigger("keydown", { key: "Enter" });
    const button = w.get("[data-test=directory-try] button");
    expect(button.attributes("disabled")).toBeDefined();
    expect(button.find(".spinner-border").exists()).toBe(true);
    await password!.trigger("keydown", { key: "Enter" });
    answered(json(tested()));
    await flushPromises();
    expect(asked(fetchMock).filter((a) => a === TESTS)).toHaveLength(1);
    expect(note(w).classes()).toContain("alert-success");
    expect(button.attributes("disabled")).toBeUndefined();
    // Of somebody else, it says nothing until they are tested.
    await username!.setValue("sortiz");
    expect(w.find("[data-test=directory-test]").exists()).toBe(false);
  });

  it.each([
    [
      "what is not typed",
      () =>
        json(
          { error: "Type your directory username.", code: "validation_failed", details: { field: "username" } },
          422,
        ),
      "Type your directory username.",
    ],
    [
      "a server that fails",
      () => json({ error: "Something went wrong.", code: "internal" }, 500),
      "Something went wrong.",
    ],
  ])("says %s under the boxes, and holds nothing", async (_, refusal, words) => {
    const w = await open({ "GET /admin/settings": onDirectory(), [TESTS]: refusal });
    await testAs(w, "", "");
    expect(note(w).classes()).toContain("alert-danger");
    expect(note(w).text()).toBe(words);
    expect(w.find(".invalid-feedback").exists()).toBe(false);
    expect(bar(w)).toBe("Saving tries the directory first, so a change cannot lock you out.");
  });

  it("says a refusal of the settings as sent at the row it names, and holds nothing", async () => {
    const w = await open({
      "GET /admin/settings": onDirectory(),
      [TESTS]: () =>
        json(
          {
            error: '"ldap//dc2" is not a server.',
            code: "validation_failed",
            details: { setting: "directory_servers", line: 2 },
          },
          422,
        ),
    });
    await row(w, "Servers").get("button").trigger("click");
    await box(w, "Backup server").setValue("ldap//dc2");
    await testAs(w);
    expect(note(w).text()).toBe('"ldap//dc2" is not a server.');
    expect(box(w, "Backup server").classes()).toContain("is-invalid");
    expect(row(w, "Servers").get(".invalid-feedback").text()).toBe('"ldap//dc2" is not a server.');
    expect(bar(w)).toBe("1 unsaved change · the directory is tried again first");

    // A refusal of a setting of one line names no line of it.
    answer(
      fetchMock,
      answers({
        [TESTS]: () =>
          json(
            {
              error: "Type the bind password again: the servers changed.",
              code: "validation_failed",
              details: { setting: "bind_password" },
            },
            422,
          ),
      }),
    );
    await box(w, "Backup server").setValue("ldap://dc2.example.com");
    await testAs(w);
    expect(row(w, "Bind account").get(".invalid-feedback").text()).toBe(
      "Type the bind password again: the servers changed.",
    );
    expect(row(w, "Servers").find(".invalid-feedback").exists()).toBe(false);
  });

  it("says why it could not read the settings", async () => {
    const w = await open({
      "GET /admin/settings": () => json({ error: "The database is not answering." }, 503),
    });
    expect(w.get(".alert-danger").text()).toBe("The database is not answering.");
    expect(w.find("form").exists()).toBe(false);
  });
});
