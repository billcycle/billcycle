// SPDX-License-Identifier: Apache-2.0
import { flushPromises, mount, type VueWrapper } from "@vue/test-utils";
import { afterEach, beforeEach, describe, expect, it, vi } from "vitest";
import { createMemoryHistory, createRouter } from "vue-router";

import { answer, sent, type Answers } from "@/__tests__/answer";
import { readIn } from "@/__tests__/language";
import { json, sam } from "@/__tests__/staff";
import type { LateFeeFigures, Setting, Settings, Value } from "@/features/settings/api";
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

// drawn are the late fees the drawing counts this year: one, of $25.00, added on Nov 28 to Copperline Logistics'
// INV-2026-0358, $1,450.00 due Nov 14, 1.5% of which is less than the smallest fee.
const drawn: LateFeeFigures = {
  count: 1,
  totals: [{ currency: "USD", total: 2500 }],
  example: {
    number: "INV-2026-0358",
    customer: { slug: "copperline-logistics", name: "Copperline Logistics" },
    currency: "USD",
    due_on: "2026-11-14",
    base: 145_000,
    fee: { added_on: "2026-11-28", percent: 1.5, smallest: 2500 },
  },
};

// settings are Settings › Late fees as first start leaves them: a reminder 3 days before the due date, and 3, 7 and
// 14 days after it, none while autopay is collecting an invoice or a bank payment towards it is clearing; late fees
// off, and when they are on, 1.5% of what is overdue, at least $25.00, from 14 days after the due date, every 30 days,
// 3 at most, each emailed to the customer; with the fees added this year, as the drawing has them unless figures says.
function settings(change: Record<string, Partial<Setting>> = {}, figures: LateFeeFigures = drawn): Settings {
  const lateFees = [
    setting("remind_before", true),
    setting("remind_before_days", 3, { choices: ["1", "3", "7"] }),
    setting("remind_after", "3,7,14"),
    setting("skip_autopay", true),
    setting("skip_clearing", true),
    setting("add_fees", false),
    setting("fee_percent", 1.5, { kind: "number" }),
    setting("fee_least", 2500),
    setting("fee_after", 14),
    setting("fee_every", 30),
    setting("fee_most", 3),
    setting("tell_customer", true),
  ].map((s) => ({ ...s, ...change[s.name] }));
  return {
    sections: [{ name: "late_fees", settings: lateFees }],
    health: {},
    debug_ends_at: null,
    in_use: { currencies: {}, languages: {}, terms: {} },
    stripe: { webhook_url: "", events: [], last_event_at: null, wallets: null },
    paypal: { webhook_url: "", events: [], last_event_at: null, payments: 0, ready: false, saving: false, autopay: 0 },
    online: false,
    paying: null,
    expiring: [],
    late_fee_figures: figures,
    pictures: { logo: "", logo_dark: "", icon: "" },
    last_code: null,
    charge_days: { issued: 0, due: 0 },
    bank_autopay: 0,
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
      { path: "/settings/branding", name: "admin-settings-branding", component: Blank },
      { path: "/settings/invoicing", name: "admin-settings-invoicing", component: Blank },
      { path: "/settings/taxes", name: "admin-settings-taxes", component: Blank },
      { path: "/settings/payments", name: "admin-settings-payments", component: Blank },
      { path: "/settings/autopay", name: "admin-settings-autopay", component: Blank },
      { path: "/settings/late-fees", name: "admin-settings-late-fees", component: LateFeesView },
      { path: "/settings/custom-fields", name: "admin-settings-custom-fields", component: Blank },
      { path: "/settings/portal", name: "admin-settings-portal", component: Blank },
      { path: "/settings/templates", name: "admin-settings-templates", component: Blank },
      { path: "/settings/mail", name: "admin-settings-mail", component: Blank },
      { path: "/settings/signin", name: "admin-settings-signin", component: Blank },
      { path: "/settings/team", name: "admin-settings-team", component: Blank },
      { path: "/settings/roles", name: "admin-settings-roles", component: Blank },
      { path: "/settings/server", name: "admin-settings-server", component: Blank },
      { path: "/customers", name: "admin-customers", component: Blank },
      { path: "/invoices", name: "admin-invoices", component: Blank },
      { path: "/invoices/:number", name: "admin-invoice", component: Blank },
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
const titles = (w: VueWrapper): string[] => w.findAll(".bc-set h3").map((h) => h.text());
// box is a figure's box, found by what it is called.
const box = (w: VueWrapper, label: string) => w.get<HTMLInputElement>(`input[aria-label="${label}"]`);
// on is late fees turned on, as saved by Alex Rivera on Nov 2.
const on = { add_fees: { value: true, changed: alex } };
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
    expect(w.get(".bc-sub").text()).toBe(
      "Reminders before and after the due date, and the fee added when an invoice stays unpaid.",
    );
    expect(w.findAll("section.card h2").map((h) => h.text())).toEqual(["Reminders", "Late fees"]);
    expect(w.findAll("section.card .bc-sec-head p").map((p) => p.text())).toEqual([
      "Emails that ask for payment, before and after the due date. Each says how to pay, and when a late fee would be added.",
      "An amount added to an invoice that stays unpaid.",
    ]);
    // Off, as first start leaves it, the Late fees section is its switch alone.
    expect(titles(w)).toEqual([
      "Before the due date",
      "After the due date",
      "No reminders for",
      "Opting out",
      "Add late fees",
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
    expect(source(w, "After the due date")).toBe("Default: 3, 7 and 14 days after");

    const skip = row(w, "No reminders for");
    expect(skip.findAll("input[type=checkbox]").map((c) => (c.element as HTMLInputElement).checked)).toEqual([
      true,
      true,
    ]);
    expect(skip.findAll("label").map((l) => l.text())).toEqual([
      "Invoices on autopay while tries are left",
      "Invoices with a bank payment clearing",
    ]);
    expect(source(w, "No reminders for")).toBe("Default: both kinds of invoice");

    expect(help(w, "Opting out")).toBe(
      "A customer, or a single invoice, can be left out of reminders and late fees, on its own page.",
    );
    const links = row(w, "Opting out").findAll("a");
    expect(links.map((a) => [a.text(), a.attributes("href")])).toEqual([
      ["On the customer", "/customers"],
      ["on the invoice", "/invoices"],
    ]);
    expect(source(w, "Opting out")).toBe("Per customer and per invoice");

    expect(help(w, "Add late fees")).toBe("Overdue invoices get reminders only.");
    expect(row(w, "Add late fees").get<HTMLInputElement>("input[role=switch]").element.checked).toBe(false);
    expect(row(w, "Add late fees").get("label").text()).toBe("Add late fees");
    expect(source(w, "Add late fees")).toBe("Default: off");
    expect(w.find(".alert-warning").exists()).toBe(false);
    // The bar is the Late fees section's, at the foot of the page.
    expect(w.findAll("section.card")[1]!.find(".bc-savebar").exists()).toBe(true);
    expect(bar(w)).toBe("Every change here is saved when you press Save, and logged under Activity.");
  });

  it("shows the late fee's rule as drawn while it is on", async () => {
    const w = await open({ "GET /admin/settings": settings(on) });
    expect(titles(w)).toEqual([
      "Before the due date",
      "After the due date",
      "No reminders for",
      "Opting out",
      "Add late fees",
      "How much",
      "When",
      "Worked example",
      "Tell the customer",
      "This year",
    ]);
    expect(row(w, "Add late fees").find("p").exists()).toBe(false);
    expect(source(w, "Add late fees")).toBe("Changed by Alex Rivera, Nov 2 · default off Reset");

    expect(help(w, "How much")).toBe("A percent of what is overdue, and never less than a set amount.");
    expect(box(w, "Percent of the overdue balance").element.value).toBe("1.5");
    expect(box(w, "Smallest late fee").element.value).toBe("25.00");
    expect(
      row(w, "How much")
        .findAll(".input-group-text")
        .map((u) => u.text()),
    ).toEqual(["%", "at least $"]);
    expect(source(w, "How much")).toBe("Default: 1.5%, at least $25.00");

    expect(help(w, "When")).toBe("The first fee, then again while it stays unpaid.");
    expect(
      ["Days after the due date", "Days between fees", "Most fees on one invoice"].map((l) => box(w, l).element.value),
    ).toEqual(["14", "30", "3"]);
    expect(
      row(w, "When")
        .findAll(".input-group-text")
        .map((u) => u.text()),
    ).toEqual(["after", "days", "every", "days", "at most", "times"]);
    expect(source(w, "When")).toBe("Default: after 14 days, every 30, 3 times at most");

    expect(help(w, "Worked example")).toBe("INV-2026-0358, Copperline Logistics.");
    expect(row(w, "Worked example").get("h3 + p a").attributes("href")).toBe("/invoices/INV-2026-0358");
    expect(row(w, "Worked example").get("p.small").text()).toBe(
      "$1,450.00 was due Nov 14. 1.5% of it is $21.75, less than $25.00, so $25.00 was added on Nov 28.",
    );
    expect(source(w, "Worked example")).toBe("Worked out from the rule above");

    expect(help(w, "Tell the customer")).toBe("Emails them the fee and the new balance.");
    expect(row(w, "Tell the customer").get<HTMLInputElement>("input[role=switch]").element.checked).toBe(true);
    expect(row(w, "Tell the customer").get("label").text()).toBe("Email the customer");
    expect(source(w, "Tell the customer")).toBe("Default: on");

    expect(row(w, "This year").find("h3 + p").exists()).toBe(false);
    expect(
      row(w, "This year").get(".src").element.previousElementSibling!.textContent!.replace(/\s+/g, " ").trim(),
    ).toBe("1 late fee, $25.00 · Overdue invoices");
    expect(row(w, "This year").get(".fw-semibold").text()).toBe("1 late fee, $25.00");
    expect(row(w, "This year").get("a").attributes("href")).toBe("/invoices?status=overdue");
    expect(source(w, "This year")).toBe("Added up from the invoices");

    const warning = w.get(".alert-warning");
    expect(warning.text()).toBe(
      "Some states cap late fees, or allow them only when your terms say so. Put the rule in the note on invoices, under Invoices & quotes.",
    );
    expect(warning.get("a").attributes("href")).toBe("/settings/invoicing");
  });

  it("says what a changed part of the rule was, counts each row once, and saves the figures as read", async () => {
    const w = await open({
      "GET /admin/settings": settings(on),
      [SAVE]: () => saved({ add_fees: true, fee_percent: 2, fee_least: 3000, fee_after: 10, fee_every: 14 }),
    });
    await box(w, "Percent of the overdue balance").setValue("2");
    expect(source(w, "How much")).toBe("Not saved yet · was 1.5%");
    await box(w, "Smallest late fee").setValue("30");
    expect(source(w, "How much")).toBe("Not saved yet · was 1.5%, at least $25.00");
    await box(w, "Percent of the overdue balance").setValue("1.5");
    expect(source(w, "How much")).toBe("Not saved yet · was at least $25.00");
    await box(w, "Percent of the overdue balance").setValue("2");
    expect(bar(w)).toBe("1 unsaved change");

    await box(w, "Days between fees").setValue("14");
    expect(source(w, "When")).toBe("Not saved yet · was every 30");
    await box(w, "Days after the due date").setValue("10");
    expect(source(w, "When")).toBe("Not saved yet · was after 14 days, every 30");
    expect(bar(w)).toBe("2 unsaved changes");

    await save(w);
    expect(sent(fetchMock, SAVE)).toEqual({ fee_percent: 2, fee_least: 3000, fee_after: 10, fee_every: 14 });
    expect(toasts()).toEqual(["Saved."]);
    // A save writes each figure as the page would.
    expect(box(w, "Smallest late fee").element.value).toBe("30.00");
    expect(source(w, "How much")).toBe("Changed by Sam Ortiz, Dec 9 · default 1.5%, at least $25.00 Reset");
    expect(source(w, "When")).toBe(
      "Changed by Sam Ortiz, Dec 9 · default after 14 days, every 30, 3 times at most Reset",
    );

    // A figure that does not read is sent as typed, for the server to say what is wrong with it.
    answer(
      fetchMock,
      answers({
        [SAVE]: () =>
          json(
            {
              error: "The most late fees on one invoice must be a whole number from 1 to 12.",
              code: "validation_failed",
              details: { setting: "fee_most" },
            },
            422,
          ),
      }),
    );
    await box(w, "Most fees on one invoice").setValue("a few");
    expect(source(w, "When")).toBe("Not saved yet · was 3 times at most");
    await save(w);
    expect(sent(fetchMock, SAVE)).toEqual({ fee_most: "a few" });
    expect(row(w, "When").get(".invalid-feedback").text()).toBe(
      "The most late fees on one invoice must be a whole number from 1 to 12.",
    );
    expect(box(w, "Most fees on one invoice").classes()).toContain("is-invalid");
    expect(box(w, "Days after the due date").classes()).not.toContain("is-invalid");
  });

  it("reads each figure in the reader's own way, or in another that can be read only one way", async () => {
    readIn("en-DE");
    const w = await open({ "GET /admin/settings": settings(on), [SAVE]: () => saved({ remind_after: "5,7,14" }) });
    expect(box(w, "Percent of the overdue balance").element.value).toBe("1,5");
    expect(box(w, "Smallest late fee").element.value).toBe("25,00");
    await box(w, "Percent of the overdue balance").setValue("2.25");
    await box(w, "Smallest late fee").setValue("30.00");
    await box(w, "Days after the due date").setValue("１０");
    await boxes(w)[0]!.setValue("５");
    await save(w);
    expect(sent(fetchMock, SAVE)).toEqual({
      remind_after: "5,7,14",
      fee_percent: 2.25,
      fee_least: 3000,
      fee_after: 10,
    });
    // A part of a day in one box is not two days once the boxes are one setting.
    await boxes(w)[0]!.setValue("1,5");
    await save(w);
    expect(sent(fetchMock, SAVE)).toMatchObject({ remind_after: "1.5,7,14" });
  });

  it("works the rule out on the invoice as it is typed, as the drawing's unsaved changes do", async () => {
    const w = await open({ "GET /admin/settings": settings(on) });
    const worked = () => row(w, "Worked example").get("p.small").text();
    await box(w, "Percent of the overdue balance").setValue("2");
    expect(worked()).toBe("2% of $1,450.00 is $29.00, so $29.00 would be added 14 days after the due date.");
    await box(w, "Percent of the overdue balance").setValue("1.5");
    expect(worked()).toBe(
      "$1,450.00 was due Nov 14. 1.5% of it is $21.75, less than $25.00, so $25.00 was added on Nov 28.",
    );
    await box(w, "Days after the due date").setValue("1");
    expect(worked()).toBe(
      "1.5% of $1,450.00 is $21.75, less than $25.00, so $25.00 would be added 1 day after the due date.",
    );
    // Rounded half up, as the server works it out: 1.25% of $1,450.00 is $18.125.
    await box(w, "Smallest late fee").setValue("0");
    await box(w, "Percent of the overdue balance").setValue("1.25");
    expect(worked()).toBe("1.25% of $1,450.00 is $18.13, so $18.13 would be added 1 day after the due date.");
    await box(w, "Percent of the overdue balance").setValue("0");
    await box(w, "Smallest late fee").setValue("40");
    expect(worked()).toBe("$40.00 would be added 1 day after the due date.");
    // A figure it needs that does not read leaves it out until it does.
    await box(w, "Days after the due date").setValue("soon");
    expect(titles(w)).not.toContain("Worked example");
    await box(w, "Days after the due date").setValue("14");
    expect(titles(w)).toContain("Worked example");
  });

  it.each<[string, Record<string, Partial<Setting>>, LateFeeFigures["example"], string]>([
    [
      "what a fee over the smallest came to",
      { fee_percent: { value: 2 } },
      { ...drawn.example!, fee: { added_on: "2026-11-28", percent: 2, smallest: 2500 } },
      "$1,450.00 was due Nov 14. 2% of it is $29.00, so $29.00 was added on Nov 28.",
    ],
    [
      "what a fixed fee came to",
      { fee_percent: { value: 0 } },
      { ...drawn.example!, fee: { added_on: "2026-11-28", percent: 0, smallest: 2500 } },
      "$1,450.00 was due Nov 14, so $25.00 was added on Nov 28.",
    ],
    [
      "what the rule would add to a fee added by another",
      { fee_percent: { value: 2 } },
      drawn.example,
      "2% of $1,450.00 is $29.00, so $29.00 would be added 14 days after the due date.",
    ],
    [
      "what the rule would add to an invoice with none yet",
      {},
      { ...drawn.example!, fee: null },
      "1.5% of $1,450.00 is $21.75, less than $25.00, so $25.00 would be added 14 days after the due date.",
    ],
  ])("says %s", async (_, change, example, said) => {
    const w = await open({ "GET /admin/settings": settings({ ...on, ...change }, { ...drawn, example }) });
    expect(row(w, "Worked example").get("p.small").text()).toBe(said);
  });

  it("counts no fees, or fees in several currencies, and works the rule out on no invoice when there is none", async () => {
    let w = await open({
      "GET /admin/settings": settings(on, { count: 0, totals: [], example: null }),
    });
    expect(titles(w)).not.toContain("Worked example");
    expect(row(w, "This year").get(".fw-semibold").text()).toBe("No late fees");
    w.unmount();

    w = await open({
      "GET /admin/settings": settings(on, {
        ...drawn,
        count: 3,
        totals: [
          { currency: "USD", total: 5000 },
          { currency: "EUR", total: 2500 },
        ],
      }),
    });
    expect(row(w, "This year").get(".fw-semibold").text()).toBe("3 late fees, $50.00 and €25.00");
  });

  it("keeps the figures it had when a save could not read them again", async () => {
    const w = await open({
      "GET /admin/settings": settings(on),
      [SAVE]: () =>
        json({
          changed: ["tell_customer"],
          cleared: [],
          settings: {
            ...settings({ ...on, tell_customer: { value: false, changed: now } }),
            late_fee_figures: null,
          },
        }),
    });
    await row(w, "Tell the customer").get("input[role=switch]").setValue(false);
    await save(w);
    expect(toasts()).toEqual(["Saved."]);
    expect(row(w, "This year").get(".fw-semibold").text()).toBe("1 late fee, $25.00");
    expect(titles(w)).toContain("Worked example");
  });

  it("shows the rule as late fees are turned on, and says a refusal of a row it hides above the bar", async () => {
    const refused = () =>
      json(
        {
          error: "The late fee's percent must be from 0 to 25.",
          code: "validation_failed",
          details: { setting: "fee_percent" },
        },
        422,
      );
    const w = await open({ [SAVE]: refused });
    await row(w, "Add late fees").get("input[role=switch]").setValue(true);
    expect(titles(w)).toContain("How much");
    expect(source(w, "Add late fees")).toBe("Not saved yet · was off");
    await box(w, "Percent of the overdue balance").setValue("30");
    expect(bar(w)).toBe("2 unsaved changes");
    await row(w, "Add late fees").get("input[role=switch]").setValue(false);
    expect(titles(w)).not.toContain("How much");
    await save(w);
    expect(sent(fetchMock, SAVE)).toEqual({ fee_percent: 30 });
    expect(w.get(".alert-danger").text()).toBe("The late fee's percent must be from 0 to 25.");
    // Shown again, the row says it beside it.
    await row(w, "Add late fees").get("input[role=switch]").setValue(true);
    expect(w.find(".alert-danger").exists()).toBe(false);
    expect(row(w, "How much").get(".invalid-feedback").text()).toBe("The late fee's percent must be from 0 to 25.");
  });

  it("says which kinds of invoice get no reminders, and saves them as one change", async () => {
    const w = await open({ [SAVE]: () => saved({ skip_autopay: false }) });
    const boxes = () => row(w, "No reminders for").findAll("input[type=checkbox]");
    await boxes()[0]!.setValue(false);
    expect(source(w, "No reminders for")).toBe("Not saved yet · was both kinds of invoice");
    await boxes()[1]!.setValue(false);
    expect(bar(w)).toBe("1 unsaved change");
    await boxes()[1]!.setValue(true);
    await save(w);
    expect(sent(fetchMock, SAVE)).toEqual({ skip_autopay: false });
    expect(source(w, "No reminders for")).toBe("Changed by Sam Ortiz, Dec 9 · default both kinds of invoice Reset");
    w.unmount();

    for (const [autopay, clearing, said] of [
      [true, false, "invoices on autopay"],
      [false, true, "invoices with a bank payment clearing"],
      [false, false, "neither kind of invoice"],
    ] as const) {
      const one = await open({
        "GET /admin/settings": settings({
          skip_autopay: { value: autopay, changed: alex },
          skip_clearing: { value: clearing, changed: alex },
        }),
      });
      await row(one, "No reminders for").findAll("input[type=checkbox]")[0]!.setValue(!autopay);
      expect(source(one, "No reminders for")).toBe(`Not saved yet · was ${said}`);
      one.unmount();
    }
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
    expect(source(w, "After the due date")).toBe("Not saved yet · was 3, 7 and 14 days after");
    expect(bar(w)).toBe("1 unsaved change");

    await save(w);
    expect(sent(fetchMock, SAVE)).toEqual({ remind_after: "3,14" });
    expect(days(w)).toEqual(["3", "14", ""]);
    expect(source(w, "After the due date")).toBe("Changed by Sam Ortiz, Dec 9 · default 3, 7 and 14 days after Reset");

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
      "Changed by Alex Rivera, Nov 2 · default 3, 7 and 14 days after Reset",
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

  it("puts each row back to its default with Reset, as changes to save", async () => {
    const values = {
      remind_before: false,
      remind_before_days: 7,
      remind_after: "1,2",
      skip_autopay: false,
      skip_clearing: false,
      fee_percent: 2,
      fee_least: 3000,
      fee_after: 10,
      fee_every: 14,
      fee_most: 6,
      tell_customer: false,
      add_fees: true,
    };
    const w = await open({
      "GET /admin/settings": settings(
        Object.fromEntries(Object.entries(values).map(([name, value]) => [name, { value, changed: alex }])),
      ),
      [SAVE]: () => saved({}),
    });
    for (const title of [
      "Before the due date",
      "After the due date",
      "No reminders for",
      "How much",
      "When",
      "Tell the customer",
      "Add late fees",
    ]) {
      await row(w, title).get(".src button").trigger("click");
      expect(source(w, title), title).toMatch(/^Not saved yet · was /);
    }
    expect(days(w)).toEqual(["3", "7", "14"]);
    expect(bar(w)).toBe("7 unsaved changes");
    await save(w);
    expect(sent(fetchMock, SAVE)).toEqual({
      remind_before: true,
      remind_before_days: 3,
      remind_after: "3,7,14",
      skip_autopay: true,
      skip_clearing: true,
      fee_percent: 1.5,
      fee_least: 2500,
      fee_after: 14,
      fee_every: 30,
      fee_most: 3,
      tell_customer: true,
      add_fees: false,
    });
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
    w.unmount();

    // The rule is seen as it stands, and the warning's link is a link still: Invoices & quotes is seen as this page is.
    const fees = await open({ "GET /admin/settings": settings(on) }, viewer);
    expect(titles(fees)).toContain("When");
    expect(fees.get(".alert-warning a").attributes("href")).toBe("/settings/invoicing");
    // The invoice the rule is worked out on, and the overdue invoices, are named without links.
    expect(help(fees, "Worked example")).toBe("INV-2026-0358, Copperline Logistics.");
    expect(row(fees, "Worked example").findAll("a")).toHaveLength(0);
    expect(row(fees, "This year").findAll("a")).toHaveLength(0);
    expect(
      row(fees, "This year").get(".src").element.previousElementSibling!.textContent!.replace(/\s+/g, " ").trim(),
    ).toBe("1 late fee, $25.00 · Overdue invoices");
  });
});

describe("a page that cannot be read", () => {
  it("says why the settings could not be read", async () => {
    const w = await open({ "GET /admin/settings": () => json({ error: "The database is not answering." }, 503) });
    expect(w.get(".alert-danger").text()).toBe("The database is not answering.");
    expect(w.find("form").exists()).toBe(false);
  });
});
