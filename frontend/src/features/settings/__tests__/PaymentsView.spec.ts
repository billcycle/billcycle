// SPDX-License-Identifier: Apache-2.0
import { flushPromises, mount, type VueWrapper } from "@vue/test-utils";
import { afterEach, beforeEach, describe, expect, it, vi } from "vitest";
import { createMemoryHistory, createRouter } from "vue-router";

import { answer, sent, type Answers } from "@/__tests__/answer";
import { json, sam } from "@/__tests__/staff";
import type { Setting, Settings, Value } from "@/features/settings/api";
import PaymentsView from "@/features/settings/PaymentsView.vue";
import { useAdminSessionStore, type Staff } from "@/stores/adminSession";
import { useToastsStore } from "@/stores/toasts";

const fetchMock = vi.fn<typeof fetch>();
beforeEach(() => {
  vi.stubGlobal("fetch", fetchMock);
  // A day is said without its year when it is this year's.
  vi.useFakeTimers({ now: new Date(2026, 11, 10, 12), toFake: ["Date"] });
});
let wrapper: VueWrapper | null = null;
afterEach(() => {
  wrapper?.unmount();
  wrapper = null;
  fetchMock.mockReset();
  vi.unstubAllGlobals();
  vi.useRealTimers();
});

const billing: Staff = { ...sam, role: "billing", permissions: ["settings.read", "settings.payments"] };
const viewer: Staff = { ...sam, role: "viewer", permissions: ["settings.read"] };
const alex = { at: "2026-11-02T14:00:00Z", by: "Alex Rivera" };
const now = { at: "2026-12-10T15:00:00Z", by: "Sam Ortiz" };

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

// settings are Settings › Payments as first start leaves them: cards and bank accounts offered, no card fee (3% when
// it is turned on), no part payments (a dollar at the least when there are), and checks, transfers and others recorded
// by hand. The business bills in US dollars.
function settings(change: Record<string, Partial<Setting>> = {}): Settings {
  const payments = [
    setting("offer_cards", true),
    setting("offer_bank_accounts", true),
    setting("card_fee", false),
    setting("card_fee_percent", 3, { kind: "number" }),
    setting("card_fee_fixed", 0),
    setting("card_fee_wording", ""),
    setting("part_payments", false),
    setting("part_payment_least", 100),
    setting("hand_methods", "check,transfer,other"),
  ].map((s) => ({ ...s, ...change[s.name] }));
  return {
    sections: [
      { name: "general", settings: [setting("currency", "USD", { required: true })] },
      { name: "payments", settings: payments },
    ],
    health: {},
    debug_ends_at: null,
    in_use: { currencies: {}, languages: {}, terms: {} },
    stripe: { webhook_url: "", events: [], last_event_at: null },
    online: false,
    expiring: [],
    late_fee_figures: { count: 0, totals: [], example: null },
    last_code: null,
  };
}

const SAVE = "PATCH /admin/settings/payments";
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
async function open(more: Answers = {}, me: Staff = billing): Promise<VueWrapper> {
  useAdminSessionStore().me = me;
  answer(fetchMock, answers(more));
  const router = createRouter({
    history: createMemoryHistory(),
    routes: [
      { path: "/settings/general", name: "admin-settings-general", component: Blank },
      { path: "/settings/invoicing", name: "admin-settings-invoicing", component: Blank },
      { path: "/settings/taxes", name: "admin-settings-taxes", component: Blank },
      { path: "/settings/payments", name: "admin-settings-payments", component: PaymentsView },
      { path: "/settings/autopay", name: "admin-settings-autopay", component: Blank },
      { path: "/settings/late-fees", name: "admin-settings-late-fees", component: Blank },
      { path: "/settings/mail", name: "admin-settings-mail", component: Blank },
      { path: "/settings/team", name: "admin-settings-team", component: Blank },
      { path: "/settings/roles", name: "admin-settings-roles", component: Blank },
      { path: "/settings/server", name: "admin-settings-server", component: Blank },
    ],
  });
  await router.push("/settings/payments");
  wrapper = mount(PaymentsView, { global: { plugins: [router] }, attachTo: document.body });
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
const on = (w: VueWrapper, title: string): boolean =>
  row(w, title).get<HTMLInputElement>("input[role=switch]").element.checked;
const flip = async (w: VueWrapper, title: string, value: boolean): Promise<void> => {
  await row(w, title).get("input[role=switch]").setValue(value);
};
const box = (w: VueWrapper, label: string) => w.get<HTMLInputElement>(`input[aria-label="${label}"]`);
const wording = (w: VueWrapper) => w.get<HTMLTextAreaElement>("textarea");
const methods = (w: VueWrapper) =>
  row(w, "Methods")
    .findAll<HTMLInputElement>("input[type=checkbox]")
    .map((c) => [c.element.labels?.[0]?.textContent?.trim(), c.element.checked]);
const bar = (w: VueWrapper) => w.get(".bc-savebar .grow").text();
const toasts = () => useToastsStore().items.map((i) => i.message);
async function save(w: VueWrapper): Promise<void> {
  await w.get("form").trigger("submit");
  await flushPromises();
}

describe("Settings › Payments", () => {
  it("shows how customers pay as drawn, saying where each value came from", async () => {
    const w = await open();
    expect(w.get(".bc-sub").text()).toBe(
      "The payment provider, Stripe: its connection, what customers can pay with, and its processing fee.",
    );
    expect(w.findAll("section.card h2").map((h) => h.text())).toEqual([
      "Stripe",
      "Paying online",
      "Payments recorded by hand",
    ]);
    expect(w.findAll(".bc-set h3").map((h) => h.text())).toEqual([
      "Cards",
      "US bank accounts (ACH)",
      "Processing fee",
      "What the customer reads",
      "Part payments",
      "Methods",
    ]);
    // The page is listed in the side nav, between Taxes and Autopay & retries.
    const nav = w.findAll(".bc-sidenav a").map((a) => a.text());
    expect(nav.slice(nav.indexOf("Taxes"), nav.indexOf("Late fees") + 1)).toEqual([
      "Taxes",
      "Payments",
      "Autopay & retries",
      "Late fees",
    ]);
    expect(w.get(".bc-sidenav a.router-link-active").text()).toBe("Payments");

    expect(help(w, "Cards")).toBe(
      "Visa, Mastercard, American Express and Discover, and Apple Pay and Google Pay where the device has them.",
    );
    expect(on(w, "Cards")).toBe(true);
    expect(row(w, "Cards").get("label").text()).toBe("Offer cards");
    expect(source(w, "Cards")).toBe("Default: on");
    expect(on(w, "US bank accounts (ACH)")).toBe(true);
    expect(row(w, "US bank accounts (ACH)").get("label").text()).toBe("Offer bank accounts");
    expect(source(w, "US bank accounts (ACH)")).toBe("Default: on");

    // No fee yet, so its figures and the customer's words wait for it.
    expect(on(w, "Processing fee")).toBe(false);
    expect(box(w, "Fee on card payments, percent").element.value).toBe("3");
    expect(box(w, "Fee on card payments, fixed amount").element.value).toBe("0.00");
    expect(box(w, "Fee on card payments, percent").attributes("disabled")).toBeDefined();
    expect(
      row(w, "Processing fee")
        .findAll(".input-group-text")
        .map((u) => u.text()),
    ).toEqual(["%", "+ $"]);
    expect(source(w, "Processing fee")).toBe("Default: off");
    expect(wording(w).element.value).toBe(
      "A 3% processing fee is added to card payments. Pay from a bank account to avoid it.",
    );
    expect(wording(w).attributes("disabled")).toBeDefined();
    expect(source(w, "What the customer reads")).toBe("Default: BillCycle’s wording");
    expect(w.get(".alert-warning").text()).toContain("no more than 3% on Visa and Mastercard");

    expect(help(w, "Part payments")).toBe(
      "Customers may pay less than the balance online. Staff can always record a part payment.",
    );
    expect(on(w, "Part payments")).toBe(false);
    expect(row(w, "Part payments").get(".input-group-text").text()).toBe("At least $");
    expect(box(w, "Smallest part payment").element.value).toBe("1.00");
    expect(box(w, "Smallest part payment").attributes("disabled")).toBeDefined();
    expect(source(w, "Part payments")).toBe("Default: off");

    expect(help(w, "Methods")).toBe("Each shows in Record a payment.");
    expect(methods(w)).toEqual([
      ["Check", true],
      ["Bank transfer", true],
      ["Cash", false],
      ["Other, with a note", true],
    ]);
    expect(source(w, "Methods")).toBe("Default: check, bank transfer, other");
    expect(bar(w)).toBe("Every change here is saved when you press Save, and logged under Activity.");
  });

  it("turns a fee on as one change, with the customer's words following it", async () => {
    const w = await open({ [SAVE]: () => saved({ card_fee: true, card_fee_percent: 2.5 }) });
    await flip(w, "Processing fee", true);
    await box(w, "Fee on card payments, percent").setValue("2.5");
    expect(wording(w).element.value).toBe(
      "A 2.5% processing fee is added to card payments. Pay from a bank account to avoid it.",
    );
    expect(wording(w).attributes("disabled")).toBeUndefined();
    expect(source(w, "Processing fee")).toBe("Not saved yet · was off");
    expect(source(w, "What the customer reads")).toBe("Default: BillCycle’s wording");
    expect(bar(w)).toBe("1 unsaved change · customers see the new fee on their next payment");

    await save(w);
    expect(sent(fetchMock, SAVE)).toEqual({ card_fee: true, card_fee_percent: 2.5 });
    expect(toasts()).toEqual(["Saved."]);
    expect(source(w, "Processing fee")).toBe("Changed by Sam Ortiz, Dec 10 · default off Reset");
    expect(box(w, "Fee on card payments, percent").element.value).toBe("2.5");

    // Reset puts the fee's three defaults back, as one change to save.
    await row(w, "Processing fee").get(".src button").trigger("click");
    expect(on(w, "Processing fee")).toBe(false);
    expect(box(w, "Fee on card payments, percent").element.value).toBe("3");
    expect(bar(w)).toBe("1 unsaved change · customers see the new fee on their next payment");
    await flip(w, "Processing fee", true);
    await box(w, "Fee on card payments, percent").setValue("2.5");

    // A fixed part joins the percent in the words; a fixed part alone is the words' fee.
    await box(w, "Fee on card payments, fixed amount").setValue("0.30");
    expect(wording(w).element.value).toBe(
      "A 2.5% + $0.30 processing fee is added to card payments. Pay from a bank account to avoid it.",
    );
    await box(w, "Fee on card payments, percent").setValue("0");
    expect(wording(w).element.value).toMatch(/^A \$0\.30 processing fee is added/);
    // With no bank account to pay from, the words do not offer one.
    await flip(w, "US bank accounts (ACH)", false);
    expect(wording(w).element.value).toBe("A $0.30 processing fee is added to card payments.");
    expect(bar(w)).toBe("2 unsaved changes · customers see the new fee on their next payment");

    // Discarding puts back what is saved, figures and all.
    await w
      .findAll(".bc-savebar button")
      .find((b) => b.text() === "Discard")!
      .trigger("click");
    expect(box(w, "Fee on card payments, percent").element.value).toBe("2.5");
    expect(box(w, "Fee on card payments, fixed amount").element.value).toBe("0.00");
    expect(on(w, "US bank accounts (ACH)")).toBe(true);
  });

  it("keeps words of the business's own, and BillCycle's again when they are written back", async () => {
    const own = "Cards cost 3% more. Pay by bank to save it.";
    const w = await open({
      "GET /admin/settings": settings({ card_fee: { value: true, changed: alex } }),
      [SAVE]: () =>
        json({
          changed: ["card_fee_wording"],
          cleared: [],
          settings: settings({
            card_fee: { value: true, changed: alex },
            card_fee_wording: { value: own, changed: now },
          }),
        }),
    });
    expect(source(w, "Processing fee")).toBe("Changed by Alex Rivera, Nov 2 · default off Reset");
    await wording(w).setValue(own);
    expect(source(w, "What the customer reads")).toBe("Not saved yet · was BillCycle’s wording");
    await save(w);
    expect(sent(fetchMock, SAVE)).toEqual({ card_fee_wording: own });
    expect(source(w, "What the customer reads")).toBe(
      "Changed by Sam Ortiz, Dec 10 · default BillCycle’s wording Reset",
    );

    // Their own words follow nothing: a new percent leaves them as written.
    await box(w, "Fee on card payments, percent").setValue("2");
    expect(wording(w).element.value).toBe(own);
    // BillCycle's words, written back, are BillCycle's again.
    await wording(w).setValue("A 2% processing fee is added to card payments. Pay from a bank account to avoid it.");
    await flushPromises();
    expect(source(w, "What the customer reads")).toBe(`Not saved yet · was ${own}`);
    expect(wording(w).element.value).toBe(
      "A 2% processing fee is added to card payments. Pay from a bank account to avoid it.",
    );
  });

  it("allows part payments from a least amount, and saves both as one change", async () => {
    const w = await open({ [SAVE]: () => saved({ part_payments: true, part_payment_least: 5000 }) });
    await flip(w, "Part payments", true);
    await box(w, "Smallest part payment").setValue("50");
    expect(source(w, "Part payments")).toBe("Not saved yet · was off");
    expect(bar(w)).toBe("1 unsaved change");
    await save(w);
    expect(sent(fetchMock, SAVE)).toEqual({ part_payments: true, part_payment_least: 5000 });
    expect(box(w, "Smallest part payment").element.value).toBe("50.00");
    expect(source(w, "Part payments")).toBe("Changed by Sam Ortiz, Dec 10 · default off Reset");

    await box(w, "Smallest part payment").setValue("25");
    expect(source(w, "Part payments")).toBe("Not saved yet · was on, at least $50.00");
  });

  it("offers the methods ticked, in the order Record a payment offers them", async () => {
    const w = await open({ [SAVE]: () => saved({ hand_methods: "check,transfer,cash" }) });
    const boxes = row(w, "Methods").findAll("input[type=checkbox]");
    await boxes[3]!.setValue(false);
    await boxes[2]!.setValue(true);
    expect(source(w, "Methods")).toBe("Not saved yet · was check, bank transfer, other");
    await save(w);
    expect(sent(fetchMock, SAVE)).toEqual({ hand_methods: "check,transfer,cash" });
    expect(methods(w)).toEqual([
      ["Check", true],
      ["Bank transfer", true],
      ["Cash", true],
      ["Other, with a note", false],
    ]);
    expect(source(w, "Methods")).toBe("Changed by Sam Ortiz, Dec 10 · default check, bank transfer, other Reset");
  });

  it("sends what does not read as a figure as typed, and marks the row the server refuses", async () => {
    const refusal = (setting: string, error: string) => () =>
      json({ error, code: "validation_failed", details: { setting } }, 422);
    const w = await open({
      "GET /admin/settings": settings({ card_fee: { value: true, changed: alex } }),
      [SAVE]: refusal("card_fee_percent", "The card fee's percent must be a number."),
    });
    await box(w, "Fee on card payments, percent").setValue("three");
    await save(w);
    expect(sent(fetchMock, SAVE)).toEqual({ card_fee_percent: "three" });
    expect(row(w, "Processing fee").get(".invalid-feedback").text()).toBe("The card fee's percent must be a number.");
    expect(box(w, "Fee on card payments, percent").classes()).toContain("is-invalid");
    expect(w.find(".alert-danger").exists()).toBe(false);

    answer(fetchMock, answers({ [SAVE]: refusal("tax_the_fee", "That is not a setting.") }));
    await save(w);
    expect(w.get(".alert-danger").text()).toBe("That is not a setting.");
  });

  it("saves nothing when nothing changed", async () => {
    const w = await open();
    await save(w);
    expect(sent(fetchMock, SAVE)).toBeUndefined();
  });

  it("sees it all, and can change none of it", async () => {
    const w = await open({}, viewer);
    expect(w.get("fieldset").attributes("disabled")).toBeDefined();
    expect(bar(w)).toBe("Your role can look at these settings, not change them.");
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
