// SPDX-License-Identifier: Apache-2.0
import { flushPromises, mount, type VueWrapper } from "@vue/test-utils";
import { afterEach, beforeEach, describe, expect, it, vi } from "vitest";
import { createMemoryHistory, createRouter } from "vue-router";

import { answer, asked, sent, type Answers } from "@/__tests__/answer";
import { json, sam } from "@/__tests__/staff";
import type { ExpiringCard, LastCode, PayPalInfo, Setting, Settings, Value } from "@/features/settings/api";
import AutopayView from "@/features/settings/AutopayView.vue";
import { subscriptionList } from "@/features/subscriptions/__tests__/subscriptions";
import { useAdminSessionStore, type Staff } from "@/stores/adminSession";
import { useToastsStore } from "@/stores/toasts";

const fetchMock = vi.fn<typeof fetch>();
beforeEach(() => {
  vi.stubGlobal("fetch", fetchMock);
  // Noon on Dec 13, 2026 in New York, where the business is: a day is said without its year when it is this year's.
  vi.useFakeTimers({ now: new Date("2026-12-13T17:00:00Z"), toFake: ["Date"] });
});
let wrapper: VueWrapper | null = null;
afterEach(() => {
  wrapper?.unmount();
  wrapper = null;
  fetchMock.mockReset();
  vi.unstubAllGlobals();
  vi.useRealTimers();
});

const billing: Staff = {
  ...sam,
  role: "billing",
  permissions: [...sam.permissions, "settings.payments", "customers.read"],
};
const viewer: Staff = { ...sam, role: "viewer", permissions: ["settings.read"] };
const alex = { at: "2026-11-02T14:00:00Z", by: "Alex Rivera" };
const now = { at: "2026-12-13T17:00:00Z", by: "Sam Ortiz" };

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

// settings are Settings › Autopay & retries as first start leaves them, beside the business's name, zone and currency,
// a card fee of 3% and PayPal's of 3.5%, which BillCycle's own agreement names; online is whether payments are taken
// online, expiring the saved cards that end in the next two months, lastCode the last time staff turned autopay on with
// a code, and paypal what the server says of PayPal: not connected, unless it says otherwise. Autopay charges 19
// customers on the issue date, as drawn, and none on the due date.
function settings(
  change: Record<string, Partial<Setting>> = {},
  online = true,
  expiring: ExpiringCard[] = [],
  lastCode: LastCode | null = null,
  paypal: Partial<PayPalInfo> = {},
): Settings {
  const autopay = [
    setting("support_code", true),
    setting("agreement", ""),
    setting("bank_accounts", true),
    setting("charge_on", "customer", { choices: ["customer", "issued", "due"] }),
    setting("email_before", false),
    setting("email_before_days", 3, { choices: ["1", "3", "7"] }),
    setting("retry_days", "3,7,14"),
    setting("email_failed", true),
    setting("after_last", "uncollectible", { choices: ["keep_due", "uncollectible"] }),
    setting("pause_subscription", false),
    setting("tell_staff", true),
    setting("expiry_reminder", 30, { choices: ["0", "14", "30", "60"] }),
  ].map((s) => ({ ...s, ...change[s.name] }));
  return {
    sections: [
      {
        name: "general",
        settings: [
          setting("business_name", "Fjord Works", { required: true, ...change.business_name }),
          setting("legal_name", "Fjord Works LLC", { ...change.legal_name }),
          setting("time_zone", "America/New_York", { required: true }),
          setting("currency", "USD", { required: true }),
        ],
      },
      {
        name: "payments",
        settings: [
          setting("card_fee", true, { ...change.card_fee }),
          setting("card_fee_percent", 3, { ...change.card_fee_percent }),
          setting("card_fee_fixed", 0),
          setting("paypal_fee", true, { ...change.paypal_fee }),
          setting("paypal_fee_percent", 3.5),
          setting("paypal_fee_fixed", 0),
        ],
      },
      { name: "autopay", settings: autopay },
    ],
    health: {},
    debug_ends_at: null,
    in_use: { currencies: {}, languages: {}, terms: {} },
    stripe: { webhook_url: "", events: [], last_event_at: null, wallets: null },
    paypal: {
      webhook_url: "",
      events: [],
      last_event_at: null,
      payments: 0,
      ready: false,
      saving: false,
      autopay: 0,
      ...paypal,
    },
    online,
    paying: null,
    expiring,
    late_fee_figures: { count: 0, totals: [], example: null },
    pictures: { logo: "", logo_dark: "", icon: "" },
    last_code: lastCode,
    charge_days: { issued: 19, due: 0 },
    bank_autopay: 0,
  };
}

// cards are two saved cards that end in the next two months, the soonest first.
const cards: ExpiringCard[] = [
  {
    id: 7,
    customer: { slug: "atlas-fabrication", name: "Atlas Fabrication" },
    brand: "mastercard",
    last4: "4444",
    exp_month: 12,
    exp_year: 2026,
    ends_on: "2026-12-31",
  },
  {
    id: 3,
    customer: { slug: "harbor-pine-dental", name: "Harbor & Pine Dental" },
    brand: "visa",
    last4: "4242",
    exp_month: 1,
    exp_year: 2027,
    ends_on: "2027-01-31",
  },
];

const SAVE = "PATCH /admin/settings/autopay";
// onAutopay are the subscriptions' figures: 3 of the 7 active charge themselves.
const ON_NOW = "GET /admin/subscriptions?limit=1";
const onAutopay = subscriptionList([], {
  figures: {
    currency: "USD",
    monthly: 700_000,
    active: 7,
    others: [],
    autopay_count: 3,
    autopay_monthly: 300_000,
    autopay_others: [],
    next: null,
    cancelled: 0,
    cancelled_ends: null,
    failing: 0,
    soonest: null,
  },
});
const answers = (more: Answers = {}): Answers => ({
  "GET /admin/settings": settings(),
  [ON_NOW]: onAutopay,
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
async function open(more: Answers = {}, me: Staff = billing): Promise<VueWrapper> {
  useAdminSessionStore().me = me;
  answer(fetchMock, answers(more));
  const router = createRouter({
    history: createMemoryHistory(),
    routes: [
      { path: "/customers/:slug", name: "admin-customer", component: Blank },
      { path: "/customers/:slug/methods", name: "admin-customer-methods", component: Blank },
      { path: "/subscriptions", name: "admin-subscriptions", component: Blank },
      { path: "/settings/general", name: "admin-settings-general", component: Blank },
      { path: "/settings/branding", name: "admin-settings-branding", component: Blank },
      { path: "/settings/invoicing", name: "admin-settings-invoicing", component: Blank },
      { path: "/settings/taxes", name: "admin-settings-taxes", component: Blank },
      { path: "/settings/payments", name: "admin-settings-payments", component: Blank },
      { path: "/settings/autopay", name: "admin-settings-autopay", component: AutopayView },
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
  await router.push("/settings/autopay");
  wrapper = mount(AutopayView, { global: { plugins: [router] }, attachTo: document.body });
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
const boxes = (w: VueWrapper) => row(w, "Try again after").findAll<HTMLInputElement>("input");
const days = (w: VueWrapper): string[] => boxes(w).map((b) => b.element.value);
const chips = (w: VueWrapper): string[] =>
  row(w, "As it plays out")
    .findAll(".badge")
    .map((c) => {
      const icon = c.find("i");
      return `${c.text()} ${c.classes().find((k) => k.startsWith("text-"))} ${icon.exists() ? icon.attributes("class") : ""}`.trim();
    });
// addTry is the button that adds a box for one more try, when there is room for one.
const addTry = (w: VueWrapper) =>
  row(w, "Try again after")
    .findAll("button")
    .find((b) => b.text() === "Add a try");
const agreement = (w: VueWrapper) => row(w, "What the customer agrees to").get<HTMLTextAreaElement>("textarea");
const bar = (w: VueWrapper) => w.get(".bc-savebar .grow").text();
const toasts = () => useToastsStore().items.map((i) => i.message);
async function save(w: VueWrapper): Promise<void> {
  await w.get("form").trigger("submit");
  await flushPromises();
}

describe("Settings › Autopay & retries", () => {
  it("shows the rules as drawn, saying where each value came from", async () => {
    const w = await open();
    expect(w.get(".bc-sub").text()).toBe(
      "Who autopay charges, when, what happens when a charge fails, and cards that expire.",
    );
    expect(w.find(".alert-warning").exists()).toBe(false);
    expect(w.findAll("section.card h2").map((h) => h.text())).toEqual([
      "Who it charges",
      "When it charges",
      "When a charge fails",
      "Saved cards that expire",
    ]);
    expect(w.findAll(".bc-set h3").map((h) => h.text())).toEqual([
      "On autopay now",
      "Staff turning it on",
      "What the customer agrees to",
      "Bank accounts",
      "PayPal accounts",
      "When to charge",
      "Tell the customer first",
      "Try again after",
      "As it plays out",
      "Email after a failed try",
      "After the last try",
      "Tell staff",
      "Remind the customer",
      "Expiring soon",
      "New card numbers",
    ]);
    // The page is listed in the side nav, after Payments.
    const nav = w.findAll(".bc-sidenav a").map((a) => a.text());
    expect(nav.slice(nav.indexOf("Payments"), nav.indexOf("Payments") + 3)).toEqual([
      "Payments",
      "Autopay & retries",
      "Late fees",
    ]);
    expect(w.get(".bc-sidenav a.router-link-active").text()).toBe("Autopay & retries");

    expect(row(w, "Staff turning it on").get<HTMLInputElement>("input[role=switch]").element.checked).toBe(true);
    expect(row(w, "Staff turning it on").get("label").text()).toBe("Let staff turn on autopay with a support code");
    expect(source(w, "Staff turning it on")).toBe("Default: on");

    // BillCycle's own words follow the business, what autopay charges, when, and the card fee.
    expect(agreement(w).element.value).toBe(
      "You let Fjord Works charge this card or bank account for each of your subscription invoices on the day it is issued. You can turn this off at any time in the portal.\n\nA 3% card fee is added to each card payment. A bank account has none.",
    );
    expect(agreement(w).attributes("aria-label")).toBe("Autopay agreement");
    expect(source(w, "What the customer agrees to")).toBe("Default: BillCycle's wording");
    expect(help(w, "Bank accounts")).toBe(
      "A bank charge takes about four business days to clear, and the invoice shows it as clearing until then.",
    );
    // PayPal accounts wait for PayPal, which is not connected.
    expect(help(w, "PayPal accounts")).toBe(
      "A saved PayPal account is charged through PayPal, at once, as a card is, with PayPal's 3.5% fee. If the customer removes Fjord Works in their PayPal settings, autopay pauses and they are emailed.",
    );
    expect(row(w, "PayPal accounts").get(".text-body-secondary").text()).toBe("Once PayPal is connected");
    expect(row(w, "PayPal accounts").find(".text-success").exists()).toBe(false);
    expect(source(w, "PayPal accounts")).toBe("Follows Saved PayPal accounts, in Payments");

    const when = row(w, "When to charge");
    expect(when.findAll(".form-check-label").map((l) => l.text())).toEqual([
      "Let each customer choose",
      "Always on the issue date",
      "Always on the due date",
    ]);
    expect(when.findAll(".form-text").map((l) => l.text())).toEqual([
      "They start on the issue date, and can change it in the portal.",
      "The day the subscription run issues the invoice.",
      "Gives the customer until then to change their mind.",
    ]);
    expect(when.get<HTMLInputElement>("input[value=customer]").element.checked).toBe(true);
    expect(when.get("[data-test=charge-now]").text()).toBe(
      "Now: 19 customers on the issue date, 0 customers on the due date",
    );
    expect(source(w, "When to charge")).toBe("Default: let each customer choose");

    const before = row(w, "Tell the customer first");
    expect(before.get<HTMLInputElement>("input[role=switch]").element.checked).toBe(false);
    expect(before.get("select").attributes("disabled")).toBeDefined();
    expect(before.findAll("option").map((o) => o.text())).toEqual(["1 day before", "3 days before", "7 days before"]);
    expect(source(w, "Tell the customer first")).toBe("Default: off");

    expect(help(w, "Try again after")).toBe("Days after the first try: 4 tries in all.");
    expect(days(w)).toEqual(["3", "7", "14"]);
    expect(boxes(w).map((b) => b.attributes("aria-label"))).toEqual(["Retry 1", "Retry 2", "Retry 3"]);
    expect(source(w, "Try again after")).toBe("Default: 3, 7 and 14 days");
    // Worked out from today where the business is: a charge declined today, and each day it is tried again.
    expect(chips(w)).toEqual([
      "1 · Dec 13 text-danger-emphasis bi bi-x-lg",
      "2 · Dec 16 text-primary-emphasis bi bi-clock",
      "3 · Dec 20 text-secondary-emphasis",
      "4 · Dec 27 text-secondary-emphasis",
    ]);
    expect(row(w, "As it plays out").get(".small").text()).toBe(
      "Next try December 16, 2026, and the last December 27, 2026.",
    );
    expect(source(w, "As it plays out")).toBe("Worked out from the days above");

    expect(source(w, "Email after a failed try")).toBe("Default: on");
    const last = row(w, "After the last try");
    expect(last.get<HTMLInputElement>("input[value=uncollectible]").element.checked).toBe(true);
    expect(last.get<HTMLInputElement>("input[type=checkbox]").element.checked).toBe(false);
    expect(source(w, "After the last try")).toBe("Default: mark it uncollectible");
    expect(help(w, "Tell staff")).toBe("Emails Admins and Billing when the last try fails.");

    const remind = row(w, "Remind the customer");
    expect(remind.get<HTMLSelectElement>("select").element.value).toBe("30");
    expect(remind.findAll("option").map((o) => o.text())).toEqual([
      "Off",
      "14 days before",
      "30 days before",
      "60 days before",
    ]);
    expect(source(w, "Remind the customer")).toBe("Default: 30 days before");
    expect(row(w, "New card numbers").find(".text-success").exists()).toBe(true);
    expect(source(w, "New card numbers")).toBe("Done by Stripe");
    expect(bar(w)).toBe("Every change here is saved when you press Save, and logged under Activity.");
  });

  it("says autopay charges nobody until a provider is connected, and leads to where one is", async () => {
    const w = await open({ "GET /admin/settings": settings({}, false) });
    const warning = w.get(".alert-warning");
    expect(warning.get("b").text()).toBe("Neither Stripe nor PayPal is connected, so autopay can't charge anyone yet.");
    expect(warning.text()).toContain("These rules can be set now, and apply once a provider is connected.");
    expect(warning.get("a").text()).toBe("Connect a provider");
    expect(warning.get("a").attributes("href")).toBe("/settings/payments");
    // The rules can be changed all the same.
    expect(w.get("fieldset").attributes("disabled")).toBeUndefined();
  });

  it("counts who is on autopay now from the subscriptions, with the way to them", async () => {
    const w = await open();
    const now = row(w, "On autopay now");
    expect(now.get(".fw-semibold").text()).toBe("3 of 7 active subscriptions");
    expect(now.get(".small").text()).toBe("43% of them · See them");
    expect(now.get("a").attributes("href")).toBe("/subscriptions?autopay=charged");
    expect(source(w, "On autopay now")).toBe("Counted from the subscriptions");
    w.unmount();
    // With none active, none is a share of nothing; one is one subscription.
    const none = subscriptionList([], { figures: { ...onAutopay.figures, active: 0, autopay_count: 0 } });
    expect(row(await open({ [ON_NOW]: none }), "On autopay now").text()).toContain("0 of 0 active subscriptions");
    expect(row(wrapper!, "On autopay now").text()).toContain("0% of them");
    wrapper!.unmount();
    const one = subscriptionList([], { figures: { ...onAutopay.figures, active: 1, autopay_count: 1 } });
    expect(
      row(await open({ [ON_NOW]: one }), "On autopay now")
        .get(".fw-semibold")
        .text(),
    ).toBe("1 of 1 active subscription");
  });

  it("says no one is on autopay before a provider is connected, says when the count could not be read, and leaves it out for those who may not see customers", async () => {
    expect(row(await open({ "GET /admin/settings": settings({}, false) }), "On autopay now").text()).toContain(
      "No one yet: customers save a card, bank account or PayPal account once a provider is connected.",
    );
    wrapper!.unmount();
    const failing = { [ON_NOW]: () => json({ error: "Something went wrong.", code: "internal" }, 500) };
    expect(
      row(await open(failing), "On autopay now")
        .get(".text-danger")
        .text(),
    ).toBe("Something went wrong.");
    wrapper!.unmount();
    // While it is being read, only where the count comes from.
    const reading = row(await open({ [ON_NOW]: () => new Promise<Response>(() => {}) }), "On autopay now");
    expect(reading.text()).toBe("On autopay nowCounted from the subscriptions");
    wrapper!.unmount();
    fetchMock.mockClear();
    const w = await open({}, viewer);
    expect(w.findAll(".bc-set h3").map((h) => h.text())).not.toContain("On autopay now");
    expect(asked(fetchMock)).not.toContain(ON_NOW);
  });

  it("keeps BillCycle's words following the settings, and what somebody writes as written", async () => {
    const w = await open({ [SAVE]: () => saved({ agreement: "I agree to be charged." }) });
    await row(w, "Bank accounts").get("input[role=switch]").setValue(false);
    await row(w, "When to charge").get("input[value=due]").setValue(true);
    expect(agreement(w).element.value).toBe(
      "You let Fjord Works charge this card for each of your subscription invoices on its due date. You can turn this off at any time in the portal.\n\nA 3% card fee is added to each card payment.",
    );
    // Written back as BillCycle puts them, they are BillCycle's own still.
    await agreement(w).setValue(`  ${agreement(w).element.value}  `);
    expect(source(w, "What the customer agrees to")).toBe("Default: BillCycle's wording");
    await row(w, "Bank accounts").get("input[role=switch]").setValue(true);
    await row(w, "When to charge").get("input[value=customer]").setValue(true);

    await agreement(w).setValue("I agree to be charged.");
    expect(source(w, "What the customer agrees to")).toBe("Not saved yet · was BillCycle's wording");
    expect(bar(w)).toBe("1 unsaved change");
    await save(w);
    expect(sent(fetchMock, SAVE)).toEqual({ agreement: "I agree to be charged." });
    expect(toasts()).toEqual(["Saved."]);
    expect(agreement(w).element.value).toBe("I agree to be charged.");
    expect(source(w, "What the customer agrees to")).toBe(
      "Changed by Sam Ortiz, Dec 13 · default BillCycle's wording Reset",
    );

    // Reset puts BillCycle's words back, as a change to save.
    await row(w, "What the customer agrees to").get(".src button").trigger("click");
    expect(agreement(w).element.value).toContain("You let Fjord Works charge");
    expect(bar(w)).toBe("1 unsaved change");
  });

  it("names the business by its name, not its legal one, and no fee when there is none", async () => {
    const w = await open({
      "GET /admin/settings": settings({ legal_name: { value: "" }, card_fee: { value: false } }),
    });
    expect(agreement(w).element.value).toBe(
      "You let Fjord Works charge this card or bank account for each of your subscription invoices on the day it is issued. You can turn this off at any time in the portal.",
    );
  });

  it("says PayPal accounts are not charged while customers can save none, unless one billed otherwise has one", async () => {
    const pal = { ready: true, saving: false, autopay: 0 };
    const w = await open({ "GET /admin/settings": settings({}, true, [], null, pal) });
    const paypal = row(w, "PayPal accounts");
    expect(paypal.get(".d-inline-flex").text()).toBe("Not charged");
    expect(paypal.find(".text-success").exists()).toBe(false);
    expect(paypal.get(".small").text()).toBe("Customers save one when Payments allows it · 0 customers now");
    w.unmount();

    const other = await open({ "GET /admin/settings": settings({}, true, [], null, { ...pal, autopay: 1 }) });
    expect(row(other, "PayPal accounts").get(".d-inline-flex").text()).toBe("Charged");
  });

  it("says PayPal accounts are charged once PayPal is connected, following Payments, with how many autopay charges", async () => {
    const pal = { ready: true, saving: true, autopay: 2 };
    const w = await open({
      "GET /admin/settings": settings({}, true, [], null, pal),
      [SAVE]: () => {
        const answered = settings({ tell_staff: { value: false, changed: now } }, true, [], null, pal);
        return json({
          changed: ["tell_staff"],
          cleared: [],
          settings: { ...answered, paypal: { ...answered.paypal, autopay: null } },
        });
      },
    });
    const paypal = row(w, "PayPal accounts");
    expect(paypal.find(".text-success").exists()).toBe(true);
    expect(paypal.get(".d-inline-flex").text()).toBe("Charged");
    expect(paypal.get(".small").text()).toBe("Customers save one when Payments allows it · 2 customers now");
    expect(paypal.get(".small a").attributes("href")).toBe("/settings/payments");
    expect(source(w, "PayPal accounts")).toBe("Follows Saved PayPal accounts, in Payments");
    // A count a save could not read back is the one the page had.
    await row(w, "Tell staff").get("input").setValue(false);
    await save(w);
    expect(row(w, "PayPal accounts").get(".small").text()).toBe(
      "Customers save one when Payments allows it · 2 customers now",
    );
    w.unmount();

    // One customer is one; a count never read is left out; and without PayPal's fee, the help names none, and a
    // business with no name yet is the customer's.
    const one = await open({ "GET /admin/settings": settings({}, true, [], null, { ...pal, autopay: 1 }) });
    expect(row(one, "PayPal accounts").get(".small").text()).toBe(
      "Customers save one when Payments allows it · 1 customer now",
    );
    one.unmount();
    const unread = await open({
      "GET /admin/settings": settings({ business_name: { value: "" }, paypal_fee: { value: false } }, true, [], null, {
        ...pal,
        autopay: null,
      }),
    });
    expect(row(unread, "PayPal accounts").get(".small").text()).toBe("Customers save one when Payments allows it");
    expect(help(unread, "PayPal accounts")).toBe(
      "A saved PayPal account is charged through PayPal, at once, as a card is. If the customer removes your business in their PayPal settings, autopay pauses and they are emailed.",
    );
  });

  it("names a PayPal account, and PayPal's fee, in BillCycle's words while customers can save one", async () => {
    const pal = { ready: true, saving: true };
    const w = await open({ "GET /admin/settings": settings({}, true, [], null, pal) });
    expect(agreement(w).element.value).toBe(
      "You let Fjord Works charge this card, bank account or PayPal account for each of your subscription invoices on the day it is issued. You can turn this off at any time in the portal.\n\nA 3% card fee is added to each card payment, and 3.5% to each PayPal payment. A bank account has none.",
    );
    await row(w, "Bank accounts").get("input[role=switch]").setValue(false);
    expect(agreement(w).element.value).toBe(
      "You let Fjord Works charge this card or PayPal account for each of your subscription invoices on the day it is issued. You can turn this off at any time in the portal.\n\nA 3% card fee is added to each card payment, and 3.5% to each PayPal payment.",
    );
    w.unmount();

    // With one fee, that one; with neither, none.
    const words = async (change: Record<string, Partial<Setting>>): Promise<string> => {
      wrapper?.unmount();
      return agreement(await open({ "GET /admin/settings": settings(change, true, [], null, pal) })).element.value;
    };
    expect(await words({ card_fee: { value: false } })).toBe(
      "You let Fjord Works charge this card, bank account or PayPal account for each of your subscription invoices on the day it is issued. You can turn this off at any time in the portal.\n\nA 3.5% processing fee is added to each PayPal payment.",
    );
    expect(await words({ paypal_fee: { value: false } })).toBe(
      "You let Fjord Works charge this card, bank account or PayPal account for each of your subscription invoices on the day it is issued. You can turn this off at any time in the portal.\n\nA 3% card fee is added to each card payment. A bank account has none.",
    );
    expect(await words({ card_fee: { value: false }, paypal_fee: { value: false } })).toBe(
      "You let Fjord Works charge this card, bank account or PayPal account for each of your subscription invoices on the day it is issued. You can turn this off at any time in the portal.",
    );
    // A fee of nothing is none, as the server has it.
    expect(await words({ card_fee_percent: { value: 0 } })).toContain("\n\nA 3.5% processing fee is added");
  });

  it("turns how long before off with the email, and saves both as one change", async () => {
    const w = await open({ [SAVE]: () => saved({ email_before: true, email_before_days: 7 }) });
    const before = row(w, "Tell the customer first");
    await before.get("input[role=switch]").setValue(true);
    expect(before.get("select").attributes("disabled")).toBeUndefined();
    await before.get("select").setValue("7");
    expect(source(w, "Tell the customer first")).toBe("Not saved yet · was off");
    expect(bar(w)).toBe("1 unsaved change");

    await save(w);
    expect(sent(fetchMock, SAVE)).toEqual({ email_before: true, email_before_days: 7 });
    expect(source(w, "Tell the customer first")).toBe("Changed by Sam Ortiz, Dec 13 · default off Reset");

    await row(w, "Tell the customer first").get(".src button").trigger("click");
    expect(row(w, "Tell the customer first").get<HTMLInputElement>("input[role=switch]").element.checked).toBe(false);
    expect(row(w, "Tell the customer first").get<HTMLSelectElement>("select").element.value).toBe("3");
  });

  it("adds a try, and works its day out with the others as they are typed", async () => {
    const w = await open({ [SAVE]: () => saved({ retry_days: "3,7,14,21" }) });
    await addTry(w)!.trigger("click");
    await flushPromises();
    expect(days(w)).toEqual(["3", "7", "14", ""]);
    expect(document.activeElement).toBe(boxes(w)[3]!.element);
    expect(bar(w)).toBe("Every change here is saved when you press Save, and logged under Activity.");

    await boxes(w)[3]!.setValue("21");
    expect(help(w, "Try again after")).toBe("Days after the first try: 5 tries in all.");
    expect(source(w, "Try again after")).toBe("Not saved yet · was 3, 7 and 14 days");
    expect(chips(w).map((c) => c.split(" text-")[0])).toEqual([
      "1 · Dec 13",
      "2 · Dec 16",
      "3 · Dec 20",
      "4 · Dec 27",
      "5 · Jan 3, 2027",
    ]);
    expect(row(w, "As it plays out").get(".small").text()).toBe(
      "Next try December 16, 2026, and the last January 3, 2027.",
    );
    expect(bar(w)).toBe("1 unsaved change");

    await save(w);
    expect(sent(fetchMock, SAVE)).toEqual({ retry_days: "3,7,14,21" });
    expect(days(w)).toEqual(["3", "7", "14", "21"]);
    expect(source(w, "Try again after")).toBe("Changed by Sam Ortiz, Dec 13 · default 3, 7 and 14 days Reset");
  });

  it("offers six tries again at the most, and drops an emptied box once saved", async () => {
    const w = await open({
      "GET /admin/settings": settings({ retry_days: { value: "1,2,3,4,5", changed: alex } }),
      [SAVE]: () => saved({ retry_days: "1,3,4,5" }),
    });
    await addTry(w)!.trigger("click");
    expect(boxes(w)).toHaveLength(6);
    expect(addTry(w)).toBeUndefined();
    await boxes(w)[5]!.setValue("6");
    expect(bar(w)).toBe("1 unsaved change");

    // Discarding puts the saved days back in their boxes, and takes away the one added.
    await w
      .findAll(".bc-savebar button")
      .find((b) => b.text() === "Discard")!
      .trigger("click");
    expect(days(w)).toEqual(["1", "2", "3", "4", "5"]);

    await boxes(w)[1]!.setValue("");
    expect(days(w)).toEqual(["1", "", "3", "4", "5"]);
    await save(w);
    expect(sent(fetchMock, SAVE)).toEqual({ retry_days: "1,3,4,5" });
    expect(days(w)).toEqual(["1", "3", "4", "5"]);
  });

  it("says a charge tried once, and one tried again once", async () => {
    const w = await open({ "GET /admin/settings": settings({ retry_days: { value: "", changed: alex } }) });
    expect(days(w)).toEqual([""]);
    expect(help(w, "Try again after")).toBe("Days after the first try: 1 try in all.");
    expect(chips(w)).toEqual(["1 · Dec 13 text-danger-emphasis bi bi-x-lg"]);
    expect(row(w, "As it plays out").get(".small").text()).toBe("It is not tried again.");
    expect(source(w, "Try again after")).toBe("Changed by Alex Rivera, Nov 2 · default 3, 7 and 14 days Reset");

    await boxes(w)[0]!.setValue("1");
    expect(row(w, "As it plays out").get(".small").text()).toBe("Next try December 14, 2026, the last.");
    expect(source(w, "Try again after")).toBe("Not saved yet · was tried once");

    const once = await open({ "GET /admin/settings": settings({ retry_days: { value: "1", changed: alex } }) });
    await boxes(once)[0]!.setValue("");
    expect(source(once, "Try again after")).toBe("Not saved yet · was 1 day");
  });

  it("saves what happens after the last try as one change, and says it", async () => {
    const w = await open({ [SAVE]: () => saved({ after_last: "keep_due", pause_subscription: true }) });
    const last = row(w, "After the last try");
    await last.get("input[value=keep_due]").setValue(true);
    await last.get("input[type=checkbox]").setValue(true);
    expect(source(w, "After the last try")).toBe("Not saved yet · was mark it uncollectible");
    expect(bar(w)).toBe("1 unsaved change");

    await save(w);
    expect(sent(fetchMock, SAVE)).toEqual({ after_last: "keep_due", pause_subscription: true });
    expect(source(w, "After the last try")).toBe("Changed by Sam Ortiz, Dec 13 · default mark it uncollectible Reset");
    await row(w, "After the last try").get("input[value=uncollectible]").setValue(true);
    expect(source(w, "After the last try")).toBe("Not saved yet · was keep it due, and pause the subscription");
  });

  it("saves the switches and the reminder, each a change of its own", async () => {
    const w = await open({
      [SAVE]: () =>
        saved({ support_code: false, email_failed: false, tell_staff: false, expiry_reminder: 0, charge_on: "issued" }),
    });
    for (const title of ["Staff turning it on", "Email after a failed try", "Tell staff"]) {
      await row(w, title).get("input[role=switch]").setValue(false);
    }
    await row(w, "Remind the customer").get("select").setValue("0");
    await row(w, "When to charge").get("input[value=issued]").setValue(true);
    expect(source(w, "Staff turning it on")).toBe("Not saved yet · was on");
    expect(source(w, "Remind the customer")).toBe("Not saved yet · was 30 days before");
    expect(bar(w)).toBe("5 unsaved changes");

    await save(w);
    expect(sent(fetchMock, SAVE)).toEqual({
      support_code: false,
      charge_on: "issued",
      email_failed: false,
      tell_staff: false,
      expiry_reminder: 0,
    });
    expect(source(w, "Remind the customer")).toBe("Changed by Sam Ortiz, Dec 13 · default 30 days before Reset");
    expect(source(w, "When to charge")).toBe("Changed by Sam Ortiz, Dec 13 · default let each customer choose Reset");
    await row(w, "When to charge").get("input[value=due]").setValue(true);
    expect(source(w, "When to charge")).toBe("Not saved yet · was always on the issue date");
  });

  it("puts each row back to its default with Reset, as changes to save", async () => {
    const values = {
      support_code: false,
      bank_accounts: false,
      charge_on: "issued",
      retry_days: "1,2",
      email_failed: false,
      after_last: "keep_due",
      pause_subscription: true,
      tell_staff: false,
      expiry_reminder: 60,
    };
    const w = await open({
      "GET /admin/settings": settings(
        Object.fromEntries(Object.entries(values).map(([name, value]) => [name, { value, changed: alex }])),
      ),
      [SAVE]: () => saved({}),
    });
    for (const title of [
      "Staff turning it on",
      "Bank accounts",
      "When to charge",
      "Try again after",
      "Email after a failed try",
      "After the last try",
      "Tell staff",
      "Remind the customer",
    ]) {
      await row(w, title).get(".src button").trigger("click");
      expect(source(w, title), title).toMatch(/^Not saved yet · was /);
    }
    expect(days(w)).toEqual(["3", "7", "14"]);
    expect(bar(w)).toBe("8 unsaved changes");
    await save(w);
    expect(sent(fetchMock, SAVE)).toEqual({
      support_code: true,
      bank_accounts: true,
      charge_on: "customer",
      retry_days: "3,7,14",
      email_failed: true,
      after_last: "uncollectible",
      pause_subscription: false,
      tell_staff: true,
      expiry_reminder: 30,
    });
  });

  it("tries a charge once with every box emptied, and leaves one box to type in once that is saved", async () => {
    const w = await open({ [SAVE]: () => saved({ retry_days: "" }) });
    for (const i of [0, 1, 2]) {
      await boxes(w)[i]!.setValue("");
    }
    expect(days(w)).toEqual(["", "", ""]);
    expect(row(w, "As it plays out").get(".small").text()).toBe("It is not tried again.");
    await save(w);
    expect(sent(fetchMock, SAVE)).toEqual({ retry_days: "" });
    expect(days(w)).toEqual([""]);
    expect(source(w, "Try again after")).toBe("Changed by Sam Ortiz, Dec 13 · default 3, 7 and 14 days Reset");
  });

  // A page left open while BillCycle is upgraded may be sent a choice that it has no words for.
  it("names a choice it has no words for as the server does", async () => {
    const w = await open({
      "GET /admin/settings": settings({
        charge_on: { value: "weekly", choices: ["customer", "issued", "due", "weekly"], changed: alex },
      }),
    });
    expect(
      row(w, "When to charge")
        .findAll(".form-check-label")
        .map((l) => l.text()),
    ).toEqual(["Let each customer choose", "Always on the issue date", "Always on the due date", "weekly"]);
    await row(w, "When to charge").get("input[value=due]").setValue(true);
    expect(source(w, "When to charge")).toBe("Not saved yet · was weekly");
  });

  it("marks the row a refusal names, and says one it has no row for above the bar", async () => {
    const refusal = (setting: string, error: string) => () =>
      json({ error, code: "validation_failed", details: { setting } }, 422);
    const w = await open({
      [SAVE]: refusal("retry_days", "The days to try again must rise, each later than the one before."),
    });
    await boxes(w)[0]!.setValue("21");
    await save(w);
    expect(row(w, "Try again after").get(".invalid-feedback").text()).toBe(
      "The days to try again must rise, each later than the one before.",
    );
    expect(boxes(w).every((b) => b.classes().includes("is-invalid"))).toBe(true);
    expect(w.find(".alert-danger").exists()).toBe(false);

    answer(fetchMock, answers({ [SAVE]: refusal("paypal", "That is not a setting.") }));
    await save(w);
    expect(w.get(".alert-danger").text()).toBe("That is not a setting.");
  });

  it("lists the saved cards that end in the next two months, each by its card and its customer", async () => {
    const w = await open({ "GET /admin/settings": settings({}, true, cards) });
    const listed = row(w, "Expiring soon")
      .findAll("li")
      .map((li) => [
        li.get(".bc-brand").text(),
        li.get("a").text(),
        li.get("a").attributes("href"),
        li.get(".small").text(),
      ]);
    expect(listed).toEqual([
      ["MC", "Atlas Fabrication", "/customers/atlas-fabrication", "Mastercard ••4444 · expires 12/26"],
      ["VISA", "Harbor & Pine Dental", "/customers/harbor-pine-dental", "Visa ••4242 · expires 01/27"],
    ]);
    expect(source(w, "Expiring soon")).toBe("Saved cards that end in the next two months");
  });

  it("names a card's customer without a link for a role that may not see customers", async () => {
    const w = await open({ "GET /admin/settings": settings({}, true, cards) }, viewer);
    const soon = row(w, "Expiring soon");
    expect(soon.find("a").exists()).toBe(false);
    expect(soon.findAll("li .fw-semibold").map((n) => n.text())).toEqual(["Atlas Fabrication", "Harbor & Pine Dental"]);
  });

  it("says who last turned autopay on with a support code, for whom and when, with the way to see how", async () => {
    const last = {
      by: "Sam Ortiz",
      customer: { slug: "juniper-ridge-veterinary", name: "Juniper Ridge Veterinary" },
      at: "2026-12-05T15:42:00Z",
    };
    let w = await open({ "GET /admin/settings": settings({}, true, [], last) });
    let said = w.get("[data-test=last-code]");
    expect(said.text().replace(/\s+/g, " ")).toBe("Last: Sam Ortiz for Juniper Ridge Veterinary, Dec 5 · See how");
    expect(said.findAll("a").map((a) => a.attributes("href"))).toEqual([
      "/customers/juniper-ridge-veterinary",
      "/customers/juniper-ridge-veterinary/methods",
    ]);
    w.unmount();

    // A role that may not see customers is told who, without the way to them.
    w = await open({ "GET /admin/settings": settings({}, true, [], last) }, viewer);
    said = w.get("[data-test=last-code]");
    expect(said.text().replace(/\s+/g, " ")).toBe("Last: Sam Ortiz for Juniper Ridge Veterinary, Dec 5");
    expect(said.find("a").exists()).toBe(false);
    w.unmount();

    // Before the first, nothing is said.
    w = await open();
    expect(w.find("[data-test=last-code]").exists()).toBe(false);
  });

  it("says how many customers autopay charges on each day as saved, not as the choice stands before it is", async () => {
    const charged = settings({ charge_on: { value: "due", changed: now } });
    const w = await open({
      [SAVE]: () =>
        json({ changed: ["charge_on"], cleared: [], settings: { ...charged, charge_days: { issued: 0, due: 19 } } }),
    });
    const said = () => row(w, "When to charge").get("[data-test=charge-now]").text();
    await row(w, "When to charge").get("input[value=due]").setValue(true);
    expect(said()).toBe("Now: 19 customers on the issue date, 0 customers on the due date");
    await save(w);
    expect(sent(fetchMock, SAVE)).toEqual({ charge_on: "due" });
    expect(said()).toBe("Now: 0 customers on the issue date, 19 customers on the due date");
    w.unmount();

    // One customer is one, and many are written as numbers are; a count a save could not read back is the one the
    // page had; and one never read is left out.
    const many = await open({
      "GET /admin/settings": { ...settings(), charge_days: { issued: 1, due: 1200 } },
      [SAVE]: () =>
        json({
          changed: ["tell_staff"],
          cleared: [],
          settings: { ...settings({ tell_staff: { value: false } }), charge_days: null },
        }),
    });
    const line = () => row(many, "When to charge").get("[data-test=charge-now]").text();
    expect(line()).toBe("Now: 1 customer on the issue date, 1,200 customers on the due date");
    await row(many, "Tell staff").get("input").setValue(false);
    await save(many);
    expect(line()).toBe("Now: 1 customer on the issue date, 1,200 customers on the due date");
    many.unmount();
    const unread = await open({ "GET /admin/settings": { ...settings(), charge_days: null } });
    expect(row(unread, "When to charge").find("[data-test=charge-now]").exists()).toBe(false);
  });

  it("says how many customers' autopay charges a bank account, and what turning that off does to them", async () => {
    const off = settings({ bank_accounts: { value: false, changed: now } });
    const w = await open({
      "GET /admin/settings": { ...settings(), bank_autopay: 3 },
      [SAVE]: () => json({ changed: ["bank_accounts"], cleared: [], settings: { ...off, bank_autopay: 0 } }),
    });
    const said = () => row(w, "Bank accounts").get("[data-test=autopay-now]");
    expect(said().text()).toBe("3 customers' autopay charges a bank account now.");
    expect(said().classes()).toContain("text-body-secondary");
    expect(said().find("i").exists()).toBe(false);

    // Turned off, it says so before it is saved; turned on again, there is nothing to say.
    await row(w, "Bank accounts").get("input").setValue(false);
    expect(said().text()).toBe(
      "3 customers' autopay charges a bank account now. Once you save, it waits for them to choose another method, and they pay their invoices by hand until then. They are emailed at autopay's next daily run.",
    );
    expect(said().classes()).toContain("text-warning-emphasis");
    expect(said().find("i.bi-exclamation-triangle-fill").exists()).toBe(true);
    await row(w, "Bank accounts").get("input").setValue(true);
    expect(said().classes()).toContain("text-body-secondary");

    await row(w, "Bank accounts").get("input").setValue(false);
    await save(w);
    expect(sent(fetchMock, SAVE)).toEqual({ bank_accounts: false });
    expect(said().text()).toBe("No customer's autopay charges a bank account now.");
    expect(said().classes()).toContain("text-body-secondary");
    w.unmount();

    // One customer is one, and many are written as numbers are; with none, turning it off does nothing to anyone; and
    // a count never read is left out.
    for (const [n, line] of [
      [1, "1 customer's autopay charges a bank account now."],
      [1200, "1,200 customers' autopay charges a bank account now."],
    ] as const) {
      const some = await open({ "GET /admin/settings": { ...settings(), bank_autopay: n } });
      expect(row(some, "Bank accounts").get("[data-test=autopay-now]").text()).toBe(line);
      some.unmount();
    }
    const none = await open();
    await row(none, "Bank accounts").get("input").setValue(false);
    expect(row(none, "Bank accounts").get("[data-test=autopay-now]").text()).toBe(
      "No customer's autopay charges a bank account now.",
    );
    none.unmount();
    const unread = await open({ "GET /admin/settings": { ...settings(), bank_autopay: null } });
    expect(row(unread, "Bank accounts").find("[data-test=autopay-now]").exists()).toBe(false);
  });

  it("says when no saved card ends in the next two months", async () => {
    const w = await open();
    const soon = row(w, "Expiring soon");
    expect(soon.find("li").exists()).toBe(false);
    expect(soon.get(".text-body-secondary").text()).toBe("None in the next two months");
  });

  it("keeps the cards it listed when a save cannot read them back", async () => {
    const w = await open({
      "GET /admin/settings": settings({}, true, cards),
      [SAVE]: () => {
        const answered = settings({ tell_staff: { value: false, changed: now } }, true, cards);
        return json({ changed: ["tell_staff"], cleared: [], settings: { ...answered, expiring: null } });
      },
    });
    await row(w, "Tell staff").get("input").setValue(false);
    await save(w);
    expect(sent(fetchMock, SAVE)).toEqual({ tell_staff: false });
    expect(row(w, "Expiring soon").findAll("li")).toHaveLength(2);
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

  it("says why the settings could not be read", async () => {
    const w = await open({ "GET /admin/settings": () => json({ error: "The database is not answering." }, 503) });
    expect(w.get(".alert-danger").text()).toBe("The database is not answering.");
    expect(w.find("form").exists()).toBe(false);
    expect(w.find(".alert-warning").exists()).toBe(false);
  });
});
