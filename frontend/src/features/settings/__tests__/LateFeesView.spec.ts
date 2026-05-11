// SPDX-License-Identifier: Apache-2.0
import { flushPromises, mount, type VueWrapper } from "@vue/test-utils";
import { afterEach, beforeEach, describe, expect, it, vi } from "vitest";
import { createMemoryHistory, createRouter } from "vue-router";

import { answer, sent, type Answers } from "@/__tests__/answer";
import { json, sam } from "@/__tests__/staff";
import type { Setting, Settings, Value } from "@/features/settings/api";
import LateFeesView from "@/features/settings/LateFeesView.vue";
import { useAdminSessionStore, type Staff } from "@/stores/adminSession";
import { useToastsStore } from "@/stores/toasts";

const fetchMock = vi.fn<typeof fetch>();
beforeEach(() => {
  vi.stubGlobal("fetch", fetchMock);
  // A day is said without its year when it is this year's.
  vi.useFakeTimers({ now: new Date(2026, 11, 9, 12), toFake: ["Date"] });
});
let wrapper: VueWrapper | null = null;
afterEach(() => {
  wrapper?.unmount();
  wrapper = null;
  fetchMock.mockReset();
  vi.unstubAllGlobals();
  vi.useRealTimers();
});

const admin: Staff = { ...sam, permissions: [...sam.permissions, "settings.billing", "customers.read"] };
const viewer: Staff = { ...sam, role: "viewer", permissions: ["settings.read"] };
const alex = { at: "2026-11-02T14:00:00Z", by: "Alex Rivera" };
const now = { at: "2026-12-09T15:00:00Z", by: "Sam Ortiz" };

// setting is a setting at its default, as the server sends it.
const setting = (name: string, value: Value, more: Partial<Setting> = {}): Setting => ({
  name,
  kind: typeof value === "boolean" ? "boolean" : typeof value === "number" ? "integer" : "text",
  value,
  default: value,
  secret: false,
  set: false,
  recent: false,
  choices: null,
  required: false,
  pinned: "",
  changed: null,
  ...more,
});

// settings are Settings › Late fees as first start leaves them: a reminder 3 days before the due date, and 3, 7 and
// 14 days after it.
function settings(change: Record<string, Partial<Setting>> = {}): Settings {
  const lateFees = [
    setting("remind_before", true),
    setting("remind_before_days", 3, { choices: ["1", "3", "7"] }),
    setting("remind_after", "3,7,14"),
  ].map((s) => ({ ...s, ...change[s.name] }));
  return {
    sections: [{ name: "late_fees", settings: lateFees }],
    health: {},
    debug_ends_at: null,
    in_use: { currencies: {}, languages: {}, terms: {} },
    stripe: { webhook_url: "", events: [], last_event_at: null },
    online: false,
    expiring: [],
    last_code: null,
  };
}

const SAVE = "PATCH /admin/settings/late-fees";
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
      { path: "/settings/invoicing", name: "admin-settings-invoicing", component: Blank },
      { path: "/settings/taxes", name: "admin-settings-taxes", component: Blank },
      { path: "/settings/payments", name: "admin-settings-payments", component: Blank },
      { path: "/settings/autopay", name: "admin-settings-autopay", component: Blank },
      { path: "/settings/late-fees", name: "admin-settings-late-fees", component: LateFeesView },
      { path: "/settings/mail", name: "admin-settings-mail", component: Blank },
      { path: "/settings/team", name: "admin-settings-team", component: Blank },
      { path: "/settings/roles", name: "admin-settings-roles", component: Blank },
      { path: "/settings/server", name: "admin-settings-server", component: Blank },
      { path: "/customers", name: "admin-customers", component: Blank },
      { path: "/invoices", name: "admin-invoices", component: Blank },
    ],
  });
  await router.push("/settings/late-fees");
  wrapper = mount(LateFeesView, { global: { plugins: [router] }, attachTo: document.body });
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
// source is a row's source line as it reads.
const source = (w: VueWrapper, title: string): string =>
  row(w, title)
    .get(".src")
    .findAll(":scope > *")
    .map((part) => part.text())
    .join(" ");
const help = (w: VueWrapper, title: string): string => row(w, title).get("p").text();
const boxes = (w: VueWrapper) => row(w, "After the due date").findAll<HTMLInputElement>("input");
const days = (w: VueWrapper): string[] => boxes(w).map((b) => b.element.value);
const bar = (w: VueWrapper) => w.get(".bc-savebar .grow").text();
const toasts = () => useToastsStore().items.map((i) => i.message);
async function save(w: VueWrapper): Promise<void> {
  await w.get("form").trigger("submit");
  await flushPromises();
}

describe("Settings › Late fees", () => {
  it("shows the reminders as drawn, saying where each value came from", async () => {
    const w = await open();
    expect(w.get(".bc-sub").text()).toBe("Reminders before and after the due date.");
    expect(w.findAll("section.card h2").map((h) => h.text())).toEqual(["Reminders"]);
    expect(w.get("section.card .bc-sec-head p").text()).toBe(
      "Emails that ask for payment, before and after the due date.",
    );
    expect(w.findAll(".bc-set h3").map((h) => h.text())).toEqual([
      "Before the due date",
      "After the due date",
      "Opting out",
    ]);
    // The page is listed in the side nav, after Taxes.
    expect(w.findAll(".bc-sidenav a").map((a) => a.text())).toContain("Late fees");
    expect(w.get(".bc-sidenav a.router-link-active").text()).toBe("Late fees");

    const before = row(w, "Before the due date");
    expect(before.get<HTMLInputElement>("input[role=switch]").element.checked).toBe(true);
    expect(before.get("label").text()).toBe("Remind before it is due");
    expect(before.get<HTMLSelectElement>("select").element.value).toBe("3");
    expect(before.get("select").attributes("aria-label")).toBe("How long before");
    expect(before.get("select").attributes("disabled")).toBeUndefined();
    expect(before.findAll("option").map((o) => o.text())).toEqual(["1 day before", "3 days before", "7 days before"]);
    expect(source(w, "Before the due date")).toBe("Default: 3 days before");

    expect(help(w, "After the due date")).toBe("Then they stop, and the invoice waits for a person.");
    expect(days(w)).toEqual(["3", "7", "14"]);
    expect(boxes(w).map((b) => b.attributes("aria-label"))).toEqual([
      "Reminder after the due date 1",
      "Reminder after the due date 2",
      "Reminder after the due date 3",
    ]);
    expect(
      row(w, "After the due date")
        .findAll(".input-group-text")
        .map((u) => u.text()),
    ).toEqual(["days", "days", "days"]);
    expect(source(w, "After the due date")).toBe("Default: 3, 7, and 14 days after");

    expect(help(w, "Opting out")).toBe(
      "A customer, or a single invoice, can be left out of reminders, on its own page.",
    );
    const links = row(w, "Opting out").findAll("a");
    expect(links.map((a) => [a.text(), a.attributes("href")])).toEqual([
      ["On the customer", "/customers"],
      ["on the invoice", "/invoices"],
    ]);
    expect(source(w, "Opting out")).toBe("Per customer and per invoice");
    expect(bar(w)).toBe("Every change here is saved when you press Save, and logged under Activity.");
  });

  it("turns how long before off with the reminder, and saves both as one change", async () => {
    const w = await open({ [SAVE]: () => saved({ remind_before: false, remind_before_days: 7 }) });
    const before = row(w, "Before the due date");
    await before.get("select").setValue("7");
    await before.get("input[role=switch]").setValue(false);
    expect(before.get("select").attributes("disabled")).toBeDefined();
    expect(source(w, "Before the due date")).toBe("Not saved yet · was 3 days before");
    expect(bar(w)).toBe("1 unsaved change");

    await save(w);
    expect(sent(fetchMock, SAVE)).toEqual({ remind_before: false, remind_before_days: 7 });
    expect(toasts()).toEqual(["Saved."]);
    expect(source(w, "Before the due date")).toBe("Changed by Sam Ortiz, Dec 9 · default 3 days before Reset");

    // Reset puts both defaults back, as a change to save.
    await row(w, "Before the due date").get(".src button").trigger("click");
    expect(row(w, "Before the due date").get<HTMLInputElement>("input[role=switch]").element.checked).toBe(true);
    expect(row(w, "Before the due date").get<HTMLSelectElement>("select").element.value).toBe("3");
    expect(bar(w)).toBe("1 unsaved change");
  });

  it("drops an empty box from the days after, leaving the others where they are until it is saved", async () => {
    const w = await open({ [SAVE]: () => saved({ remind_after: "3,14" }) });
    await boxes(w)[1]!.setValue("");
    expect(days(w)).toEqual(["3", "", "14"]);
    expect(source(w, "After the due date")).toBe("Not saved yet · was 3, 7, and 14 days after");
    expect(bar(w)).toBe("1 unsaved change");

    await save(w);
    expect(sent(fetchMock, SAVE)).toEqual({ remind_after: "3,14" });
    expect(days(w)).toEqual(["3", "14", ""]);
    expect(source(w, "After the due date")).toBe("Changed by Sam Ortiz, Dec 9 · default 3, 7, and 14 days after Reset");

    // Discarding a change puts the saved days back in their boxes.
    await boxes(w)[2]!.setValue("30");
    await w
      .findAll(".bc-savebar button")
      .find((b) => b.text() === "Discard")!
      .trigger("click");
    expect(days(w)).toEqual(["3", "14", ""]);
  });

  it("says the days in words, one, none, and none before", async () => {
    const w = await open({
      "GET /admin/settings": settings({
        remind_before: { value: false, changed: alex },
        remind_after: { value: "1", changed: alex },
      }),
    });
    expect(source(w, "Before the due date")).toBe("Changed by Alex Rivera, Nov 2 · default 3 days before Reset");
    expect(row(w, "Before the due date").get("select").attributes("disabled")).toBeDefined();
    expect(source(w, "After the due date")).toBe(
      "Changed by Alex Rivera, Nov 2 · default 3, 7, and 14 days after Reset",
    );
    expect(days(w)).toEqual(["1", "", ""]);

    await row(w, "Before the due date").get("input[role=switch]").setValue(true);
    expect(source(w, "Before the due date")).toBe("Not saved yet · was none before");
    await boxes(w)[0]!.setValue("");
    expect(source(w, "After the due date")).toBe("Not saved yet · was 1 day after");

    const none = await open({ "GET /admin/settings": settings({ remind_after: { value: "", changed: alex } }) });
    expect(days(none)).toEqual(["", "", ""]);
    await boxes(none)[0]!.setValue("5");
    expect(source(none, "After the due date")).toBe("Not saved yet · was none after");
  });

  it("marks the row a refusal names, and says one it has no row for above the bar", async () => {
    const refusal = (setting: string, error: string) => () =>
      json({ error, code: "validation_failed", details: { setting } }, 422);
    const w = await open({
      [SAVE]: refusal("remind_after", "The days after the due date must rise, each later than the one before."),
    });
    await boxes(w)[0]!.setValue("21");
    await save(w);
    expect(row(w, "After the due date").get(".invalid-feedback").text()).toBe(
      "The days after the due date must rise, each later than the one before.",
    );
    expect(boxes(w).every((b) => b.classes().includes("is-invalid"))).toBe(true);
    expect(w.find(".alert-danger").exists()).toBe(false);

    answer(
      fetchMock,
      answers({ [SAVE]: refusal("remind_before_days", "The days before the due date must be one of: 1, 3, 7.") }),
    );
    await save(w);
    expect(row(w, "Before the due date").get(".invalid-feedback").text()).toBe(
      "The days before the due date must be one of: 1, 3, 7.",
    );

    answer(fetchMock, answers({ [SAVE]: refusal("estimate_percent", "That is not a setting.") }));
    await save(w);
    expect(w.get(".alert-danger").text()).toBe("That is not a setting.");
  });

  it("saves nothing when nothing changed", async () => {
    const w = await open();
    await save(w);
    expect(sent(fetchMock, SAVE)).toBeUndefined();
  });

  it("sees it all, and can change none of it, with no links where the role cannot go", async () => {
    const w = await open({}, viewer);
    expect(w.get("fieldset").attributes("disabled")).toBeDefined();
    expect(bar(w)).toBe("Your role can look at these settings, not change them.");
    expect(row(w, "Opting out").findAll("a")).toHaveLength(0);
    expect(row(w, "Opting out").get(".small").text()).toBe("On the customer · on the invoice");
    await save(w);
    expect(sent(fetchMock, SAVE)).toBeUndefined();
  });
});

describe("a page that cannot be read", () => {
  it("says why the settings could not be read", async () => {
    const w = await open({ "GET /admin/settings": () => json({ error: "The database is not answering." }, 503) });
    expect(w.get(".alert-danger").text()).toBe("The database is not answering.");
    expect(w.find("form").exists()).toBe(false);
  });
});
