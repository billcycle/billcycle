// SPDX-License-Identifier: Apache-2.0
import { flushPromises, mount, type VueWrapper } from "@vue/test-utils";
import { afterEach, beforeEach, describe, expect, it, vi } from "vitest";
import { createMemoryHistory, createRouter } from "vue-router";

import { answer, sent, type Answers } from "@/__tests__/answer";
import { readIn } from "@/__tests__/language";
import { json, sam } from "@/__tests__/staff";
import type { Setting, Settings, Value, Wallets } from "@/features/settings/api";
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

// PayPal is PayPal's connection: none, as first start leaves it; connected, with saving accounts allowed; or connected
// to a business PayPal doesn't let save accounts.
type PayPal = "none" | "connected" | "refused";

// settings are Settings › Payments as first start leaves them: cards and bank accounts offered, no card fee (3% when
// it is turned on); PayPal offered, with saved accounts and no fee (3.5% when it is turned on); no part payments (a
// dollar at the least when there are), and checks, transfers and others recorded by hand. The business bills in US
// dollars. Connected, 14 payments came through PayPal this year.
function settings(change: Record<string, Partial<Setting>> = {}, paypal: PayPal = "none"): Settings {
  const payments = [
    setting("offer_cards", true),
    setting("offer_bank_accounts", true),
    setting("card_fee", false),
    setting("card_fee_percent", 3, { kind: "number" }),
    setting("card_fee_fixed", 0),
    setting("card_fee_wording", ""),
    setting("offer_paypal", true),
    setting("paypal_saving", true),
    setting("paypal_fee", false),
    setting("paypal_fee_percent", 3.5, { kind: "number" }),
    setting("paypal_fee_fixed", 0),
    setting("paypal_fee_wording", ""),
    setting("part_payments", false),
    setting("part_payment_least", 100),
    setting("hand_methods", "check,transfer,other"),
  ].map((s) => ({ ...s, ...change[s.name] }));
  const on = paypal !== "none";
  return {
    sections: [
      { name: "general", settings: [setting("currency", "USD", { required: true })] },
      { name: "payments", settings: payments },
      {
        name: "paypal",
        settings: [
          setting("paypal_client_id", on ? "AXq7ExampleClientIDOfTheFjordWorksApp0Vd3P" : "", {
            changed: on ? alex : null,
          }),
          setting("paypal_secret", "", { value: null, default: null, secret: true, set: on, recent: true }),
          setting("paypal_live", on),
          setting("paypal_webhook_id", on ? "WH-6RJ12345AB678901C-0K3" : ""),
          setting("paypal_account_name", on ? "Fjord Works LLC" : ""),
          setting("paypal_account_email", ""),
          setting("paypal_vault", paypal === "connected"),
        ],
      },
    ],
    health: {},
    debug_ends_at: null,
    in_use: { currencies: {}, languages: {}, terms: {} },
    stripe: { webhook_url: "", events: [], last_event_at: null, wallets: null },
    paypal: {
      webhook_url: "",
      events: [],
      last_event_at: null,
      payments: on ? 14 : 0,
      ready: false,
      saving: false,
      autopay: 0,
    },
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
      { path: "/settings/branding", name: "admin-settings-branding", component: Blank },
      { path: "/settings/invoicing", name: "admin-settings-invoicing", component: Blank },
      { path: "/settings/taxes", name: "admin-settings-taxes", component: Blank },
      { path: "/settings/payments", name: "admin-settings-payments", component: PaymentsView },
      { path: "/settings/autopay", name: "admin-settings-autopay", component: Blank },
      { path: "/settings/late-fees", name: "admin-settings-late-fees", component: Blank },
      { path: "/settings/custom-fields", name: "admin-settings-custom-fields", component: Blank },
      { path: "/settings/portal", name: "admin-settings-portal", component: Blank },
      { path: "/settings/templates", name: "admin-settings-templates", component: Blank },
      { path: "/settings/mail", name: "admin-settings-mail", component: Blank },
      { path: "/settings/signin", name: "admin-settings-signin", component: Blank },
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

// section is a section of the page, found by its title.
function section(w: VueWrapper, title: string) {
  const found = w.findAll("section.card").find((s) => s.get("h2").text() === title);
  if (!found) {
    throw new Error(`no section ${title}`);
  }
  return found;
}
// row is the row of a setting, found by its title, in the page or one of its sections: the first of that title.
function row(w: VueWrapper | ReturnType<typeof section>, title: string) {
  const found = w.findAll(".bc-set").find((r) => r.get("h3").text() === title);
  if (!found) {
    throw new Error(`no row ${title}`);
  }
  return found;
}
// source is a row's source line as it reads.
const source = (w: VueWrapper | ReturnType<typeof section>, title: string): string =>
  row(w, title)
    .get(".src")
    .findAll(":scope > *")
    .map((part) => part.text())
    .join(" ");
const help = (w: VueWrapper | ReturnType<typeof section>, title: string): string => row(w, title).get("p").text();
const on = (w: VueWrapper | ReturnType<typeof section>, title: string): boolean =>
  row(w, title).get<HTMLInputElement>("input[role=switch]").element.checked;
const flip = async (w: VueWrapper | ReturnType<typeof section>, title: string, value: boolean): Promise<void> => {
  await row(w, title).get("input[role=switch]").setValue(value);
};
const box = (w: VueWrapper, label: string) => w.get<HTMLInputElement>(`input[aria-label="${label}"]`);
const wording = (w: VueWrapper) => w.get<HTMLTextAreaElement>("textarea");
const paypalWording = (w: VueWrapper) => w.get<HTMLTextAreaElement>("textarea[aria-label='PayPal fee wording']");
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
  it("says under Cards whether Apple Pay and Google Pay are on where customers pay, while cards are offered", async () => {
    const standing = (wallets: Wallets | null): Answers => ({
      "GET /admin/settings": { ...settings(), stripe: { ...settings().stripe, wallets } },
    });
    // What the switch is described by, after its row's own help and source.
    const said = (w: VueWrapper): HTMLElement | null => {
      const cards = row(w, "Cards");
      const ids = cards.get("input[role=switch]").attributes("aria-describedby")!.split(" ");
      const line = document.getElementById(ids.at(-1)!)!;
      return line.querySelector(".bc-dot") && !line.classList.contains("src") ? line : null;
    };
    let w = await open(standing({ domain: "billing.example.com", problem: "" }));
    expect(said(w)!.textContent.trim()).toBe("Apple Pay and Google Pay are on for billing.example.com.");
    expect(said(w)!.querySelector(".bc-dot.ok")).not.toBeNull();
    await flip(w, "Cards", false);
    expect(said(w)).toBeNull();
    expect(row(w, "Cards").text()).not.toContain("billing.example.com");
    w.unmount();

    w = await open(standing({ domain: "billing.example.com", problem: "Stripe hasn’t turned on Apple Pay." }));
    expect(said(w)!.textContent.trim()).toBe("Stripe hasn’t turned on Apple Pay.");
    expect(said(w)!.querySelector(".bc-dot.warn")).not.toBeNull();
    w.unmount();

    w = await open(standing(null));
    expect(said(w)).toBeNull();
  });

  it("shows how customers pay as drawn, saying where each value came from", async () => {
    const w = await open();
    expect(w.get(".bc-sub").text()).toBe(
      "The payment providers, Stripe and PayPal: their connections, what customers can pay with, and each one’s processing fee.",
    );
    expect(w.findAll("section.card h2").map((h) => h.text())).toEqual([
      "Stripe",
      "PayPal",
      "Paying online",
      "Payments recorded by hand",
    ]);
    expect(w.findAll(".bc-set h3").map((h) => h.text())).toEqual([
      "Cards",
      "US bank accounts (ACH)",
      "Processing fee",
      "What the customer reads",
      "PayPal",
      "Saved PayPal accounts",
      "Processing fee",
      "What the customer reads",
      "Part payments",
      "Fees on autopay",
      "Saving a card or PayPal account",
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
    // How BillCycle always works, for every provider.
    expect(help(w, "Fees on autopay")).toBe(
      "Autopay pays the fee of the method it charges, as a payment by hand does.",
    );
    expect(row(w, "Fees on autopay").find(".bi-check-circle-fill").exists()).toBe(true);
    expect(row(w, "Fees on autopay").text()).toContain("Included");
    expect(source(w, "Fees on autopay")).toBe("How BillCycle always works");
    expect(help(w, "Saving a card or PayPal account")).toBe(
      "One used for a one-time payment is not saved. One the customer saved can pay any invoice, one-time ones too.",
    );
    expect(row(w, "Saving a card or PayPal account").text()).toContain("Only when the customer saves it");
    expect(source(w, "Saving a card or PayPal account")).toBe("How BillCycle always works");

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

  it("warns of the card networks' limits right under the fee's words, with no line between, as drawn", async () => {
    const w = await open();
    const warning = section(w, "Stripe").findAll(".alert-warning").at(-1)!;
    expect(warning.text()).toContain("Card networks limit fees like this");
    expect(warning.element.parentElement!.className).toBe("bc-set-pad pb-3");
    expect(warning.element.parentElement!.previousElementSibling!.querySelector("h3")!.textContent).toBe(
      "What the customer reads",
    );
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

  // press types into a box a key at a time, as a person does, and gives what the box holds after each key.
  const press = async (typed: ReturnType<typeof box>, keys: string): Promise<string[]> => {
    await typed.setValue("");
    const held = [typed.element.value];
    for (const key of keys) {
      await typed.setValue(typed.element.value + key);
      held.push(typed.element.value);
    }
    return held;
  };

  it("holds a figure as it is typed, a key at a time", async () => {
    const w = await open({ [SAVE]: () => saved({ card_fee: true, card_fee_percent: 2.9, card_fee_fixed: 30 }) });
    await flip(w, "Processing fee", true);
    const percent = box(w, "Fee on card payments, percent");
    const fixed = box(w, "Fee on card payments, fixed amount");
    expect(await press(percent, "2.9")).toEqual(["", "2", "2.", "2.9"]);
    expect(await press(fixed, "0.3")).toEqual(["", "0", "0.", "0.3"]);
    await save(w);
    expect(sent(fetchMock, SAVE)).toEqual({ card_fee: true, card_fee_percent: 2.9, card_fee_fixed: 30 });
    expect([percent.element.value, fixed.element.value]).toEqual(["2.9", "0.30"]);
  });

  it("shows and reads a fee as the reader's language writes numbers, or with a point", async () => {
    readIn("en-DE");
    const w = await open({ [SAVE]: () => saved({ card_fee: true, card_fee_percent: 2.9, card_fee_fixed: 3000 }) });
    await flip(w, "Processing fee", true);
    const percent = box(w, "Fee on card payments, percent");
    const fixed = box(w, "Fee on card payments, fixed amount");
    expect(fixed.element.value).toBe("0,00");
    expect(await press(percent, "2,9")).toEqual(["", "2", "2,", "2,9"]);
    // Neither is ever read a thousand times over.
    await percent.setValue("2.9");
    await fixed.setValue("30.00");
    await save(w);
    expect(sent(fetchMock, SAVE)).toEqual({ card_fee: true, card_fee_percent: 2.9, card_fee_fixed: 3000 });
    expect([percent.element.value, fixed.element.value]).toEqual(["2,9", "30,00"]);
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

  it("stops offering cards, and offers them again", async () => {
    const w = await open({ [SAVE]: () => saved({ offer_cards: false }) });
    await flip(w, "Cards", false);
    expect(source(w, "Cards")).toBe("Not saved yet · was on");
    await save(w);
    expect(sent(fetchMock, SAVE)).toEqual({ offer_cards: false });
    expect(on(w, "Cards")).toBe(false);
    expect(source(w, "Cards")).toBe("Changed by Sam Ortiz, Dec 10 · default on Reset");
    await row(w, "Cards").get(".src button").trigger("click");
    expect(on(w, "Cards")).toBe(true);
  });

  it("puts each row back to its default with Reset, as changes to save", async () => {
    const values = {
      offer_cards: false,
      offer_bank_accounts: false,
      card_fee_wording: "Cards cost 3% more.",
      offer_paypal: false,
      paypal_saving: false,
      paypal_fee_wording: "PayPal costs 3.5% more.",
      part_payments: true,
      part_payment_least: 5000,
      hand_methods: "cash",
    };
    const w = await open({
      "GET /admin/settings": settings(
        Object.fromEntries(Object.entries(values).map(([name, value]) => [name, { value, changed: alex }])),
      ),
      [SAVE]: () => saved({}),
    });
    for (const [title, rows] of [
      ["Stripe", ["Cards", "US bank accounts (ACH)", "What the customer reads"]],
      ["PayPal", ["PayPal", "Saved PayPal accounts", "What the customer reads"]],
      ["Paying online", ["Part payments"]],
      ["Payments recorded by hand", ["Methods"]],
    ] as const) {
      for (const named of rows) {
        await row(section(w, title), named).get(".src button").trigger("click");
        expect(source(section(w, title), named), `${title}: ${named}`).toMatch(/^Not saved yet · was /);
      }
    }
    expect(bar(w)).toBe("8 unsaved changes");
    expect(box(w, "Smallest part payment").element.value).toBe("1.00");
    await save(w);
    expect(sent(fetchMock, SAVE)).toEqual({
      offer_cards: true,
      offer_bank_accounts: true,
      card_fee_wording: "",
      offer_paypal: true,
      paypal_saving: true,
      paypal_fee_wording: "",
      part_payments: false,
      part_payment_least: 100,
      hand_methods: "check,transfer,other",
    });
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

  // The server dots Payments while a provider has its keys, by how their payment events stand, and leaves it bare
  // while none has (health: {}), as the drawing's side nav dots every section that holds a connection.
  it.each([
    ["ok", undefined],
    ["warn", "Needs attention"],
  ] as const)("dots Payments in the side nav as its payment events stand: %s", async (state, said) => {
    const w = await open({ "GET /admin/settings": { ...settings(), health: { payments: state, mail: "ok" } } });
    const payments = w.findAll(".bc-sidenav a").find((a) => a.text().startsWith("Payments"))!;
    expect(payments.get(".bc-dot").classes()).toContain(state);
    expect(payments.find(".visually-hidden").exists() ? payments.get(".visually-hidden").text() : undefined).toBe(said);
  });

  it("leaves Payments without a dot while no provider has its keys", async () => {
    const w = await open();
    const payments = w.findAll(".bc-sidenav a").find((a) => a.text().startsWith("Payments"))!;
    expect(payments.find(".bc-dot").exists()).toBe(false);
  });
});

describe("PayPal's section", () => {
  it("shows PayPal's rows as drawn, before PayPal is connected", async () => {
    const w = await open();
    const paypal = section(w, "PayPal");
    expect(paypal.get(".bc-sec-head p").text()).toBe("PayPal accounts. PayPal moves the money.");
    expect(paypal.find(".bc-steps").exists()).toBe(true);

    expect(help(paypal, "PayPal")).toBe("Customers pay from their PayPal account, approving each payment at PayPal.");
    expect(on(paypal, "PayPal")).toBe(true);
    expect(row(paypal, "PayPal").get("label").text()).toBe("Offer PayPal");
    expect(source(paypal, "PayPal")).toBe("Default: on");

    expect(help(paypal, "Saved PayPal accounts")).toBe(
      "Customers can save a PayPal account, in Payment methods or when they turn autopay on, agreeing at PayPal. Autopay charges it, and it can pay any invoice. PayPal keeps the account; BillCycle keeps only PayPal’s token for it.",
    );
    expect(on(paypal, "Saved PayPal accounts")).toBe(true);
    expect(row(paypal, "Saved PayPal accounts").get("input").attributes("disabled")).toBeUndefined();
    expect(row(paypal, "Saved PayPal accounts").get(".small.mt-2").text()).toBe(
      "Your PayPal business account must allow saved accounts. Check connection says whether it does.",
    );
    expect(source(paypal, "Saved PayPal accounts")).toBe("Default: on");

    expect(help(paypal, "Processing fee")).toBe(
      "Added to every PayPal payment, to cover what PayPal charges. Shown before the customer pays, and on the receipt.",
    );
    expect(on(paypal, "Processing fee")).toBe(false);
    expect(row(paypal, "Processing fee").get("label").text()).toBe("Fee on PayPal payments");
    expect(box(w, "Fee on PayPal payments, percent").element.value).toBe("3.5");
    expect(box(w, "Fee on PayPal payments, fixed amount").element.value).toBe("0.00");
    expect(box(w, "Fee on PayPal payments, percent").attributes("disabled")).toBeDefined();
    expect(source(paypal, "Processing fee")).toBe("Default: off");
    expect(paypalWording(w).element.value).toBe(
      "A 3.5% processing fee is added to PayPal payments. Pay from a bank account to avoid it.",
    );
    expect(paypalWording(w).attributes("disabled")).toBeDefined();
    expect(source(paypal, "What the customer reads")).toBe("Default: BillCycle’s wording");
  });

  it("says how many payments came through PayPal this year, once it is connected", async () => {
    const w = await open({ "GET /admin/settings": settings({}, "connected") });
    const paypal = section(w, "PayPal");
    expect(paypal.get(".bc-sec-head p").text()).toBe(
      "PayPal accounts. PayPal moves the money; 14 payments came this way this year.",
    );
    expect(paypal.findAll(".bc-set h3").map((h) => h.text())).toEqual([
      "Account",
      "Client ID",
      "SecretAsks you to sign in again",
      "Payment events",
      "PayPal",
      "Saved PayPal accounts",
      "Processing fee",
      "What the customer reads",
    ]);
    expect(on(paypal, "Saved PayPal accounts")).toBe(true);
  });

  it("can't let customers save a PayPal account while PayPal doesn't let the business", async () => {
    const w = await open({ "GET /admin/settings": settings({}, "refused") });
    const saving = row(section(w, "PayPal"), "Saved PayPal accounts");
    expect(saving.get<HTMLInputElement>("input").element.checked).toBe(false);
    expect(saving.get("input").attributes("disabled")).toBeDefined();
    expect(saving.get(".small.mt-2").classes()).toContain("text-warning-emphasis");
    expect(saving.get(".small.mt-2").text()).toBe(
      "PayPal doesn’t let your business account save accounts yet, so none can be saved. Check connection says once it does.",
    );
    // The setting stays as it was, for when PayPal does.
    expect(source(section(w, "PayPal"), "Saved PayPal accounts")).toBe("Default: on");
    expect(bar(w)).toBe("Every change here is saved when you press Save, and logged under Activity.");
  });

  it("says how many customers' autopay charges a PayPal account, and what turning PayPal or saving off does to them", async () => {
    const connected = settings({}, "connected");
    const w = await open({
      "GET /admin/settings": { ...connected, paypal: { ...connected.paypal, ready: true, autopay: 2 } },
    });
    const paypal = section(w, "PayPal");
    const said = () => row(paypal, "Saved PayPal accounts").get("[data-test=autopay-now]");
    expect(said().text()).toBe("2 customers' autopay charges a PayPal account now.");
    expect(said().classes()).toContain("text-body-secondary");
    for (const title of ["Saved PayPal accounts", "PayPal"]) {
      await flip(paypal, title, false);
      expect(said().text()).toBe(
        "2 customers' autopay charges a PayPal account now. Once you save, it waits for them to choose another method, and they pay their invoices by hand until then. They are emailed at autopay's next daily run.",
      );
      expect(said().classes()).toContain("text-warning-emphasis");
      await flip(paypal, title, true);
      expect(said().classes()).toContain("text-body-secondary");
    }
    w.unmount();

    // Before PayPal takes payments, there is nobody to count.
    const before = await open();
    expect(before.find("[data-test=autopay-now]").exists()).toBe(false);
  });

  it("turns PayPal's fee on as one change, with its words following it", async () => {
    const w = await open({
      [SAVE]: () => saved({ paypal_fee: true, paypal_fee_percent: 3.49, paypal_fee_fixed: 49 }),
    });
    const paypal = section(w, "PayPal");
    await flip(paypal, "Processing fee", true);
    await box(w, "Fee on PayPal payments, percent").setValue("3.49");
    await box(w, "Fee on PayPal payments, fixed amount").setValue("0.49");
    expect(paypalWording(w).element.value).toBe(
      "A 3.49% + $0.49 processing fee is added to PayPal payments. Pay from a bank account to avoid it.",
    );
    expect(paypalWording(w).attributes("disabled")).toBeUndefined();
    expect(source(paypal, "Processing fee")).toBe("Not saved yet · was off");
    expect(bar(w)).toBe("1 unsaved change · customers see the new fee on their next payment");
    // The card's fee is a change of its own.
    await flip(w, "Processing fee", true);
    expect(bar(w)).toBe("2 unsaved changes · customers see the new fee on their next payment");
    await flip(w, "Processing fee", false);

    await save(w);
    expect(sent(fetchMock, SAVE)).toEqual({ paypal_fee: true, paypal_fee_percent: 3.49, paypal_fee_fixed: 49 });
    expect(source(section(w, "PayPal"), "Processing fee")).toBe("Changed by Sam Ortiz, Dec 10 · default off Reset");
    expect(box(w, "Fee on PayPal payments, fixed amount").element.value).toBe("0.49");

    // Reset puts its three defaults back, as one change.
    await row(section(w, "PayPal"), "Processing fee").get(".src button").trigger("click");
    expect(box(w, "Fee on PayPal payments, percent").element.value).toBe("3.5");
    expect(bar(w)).toBe("1 unsaved change · customers see the new fee on their next payment");
  });

  it("turns PayPal off and saving accounts off, and keeps the business's own words", async () => {
    const own = "PayPal costs 3.5% more.";
    const w = await open({
      "GET /admin/settings": settings({ paypal_fee: { value: true, changed: alex } }),
      // The fee stays on, as it was.
      [SAVE]: () => saved({ offer_paypal: false, paypal_saving: false, paypal_fee_wording: own, paypal_fee: true }),
    });
    const paypal = section(w, "PayPal");
    await flip(paypal, "PayPal", false);
    await flip(paypal, "Saved PayPal accounts", false);
    await paypalWording(w).setValue(own);
    expect(source(paypal, "PayPal")).toBe("Not saved yet · was on");
    expect(source(paypal, "What the customer reads")).toBe("Not saved yet · was BillCycle’s wording");
    expect(bar(w)).toBe("3 unsaved changes");
    await save(w);
    expect(sent(fetchMock, SAVE)).toEqual({ offer_paypal: false, paypal_saving: false, paypal_fee_wording: own });
    expect(source(section(w, "PayPal"), "PayPal")).toBe("Changed by Sam Ortiz, Dec 10 · default on Reset");

    // With no bank account to pay from, BillCycle's words do not offer one.
    await paypalWording(w).setValue("");
    await flip(w, "US bank accounts (ACH)", false);
    expect(paypalWording(w).element.value).toBe("A 3.5% processing fee is added to PayPal payments.");
  });
});

describe("a page that cannot be read", () => {
  it("says why the settings could not be read", async () => {
    const w = await open({ "GET /admin/settings": () => json({ error: "The database is not answering." }, 503) });
    expect(w.get(".alert-danger").text()).toBe("The database is not answering.");
    expect(w.find("form").exists()).toBe(false);
  });
});
