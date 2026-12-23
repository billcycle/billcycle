// SPDX-License-Identifier: Apache-2.0
import { flushPromises, mount, type VueWrapper } from "@vue/test-utils";
import { afterEach, beforeEach, describe, expect, it, vi } from "vitest";
import { createMemoryHistory, createRouter } from "vue-router";

import { json, sam } from "@/__tests__/staff";
import type { Setting, Settings, Value } from "@/features/settings/api";
import GeneralView from "@/features/settings/GeneralView.vue";
import { useAdminSessionStore, type Staff } from "@/stores/adminSession";
import { type Business, firstStart, useBusinessStore } from "@/stores/business";

const fetchMock = vi.fn<typeof fetch>();
// Days are said as this year's, which leaves the year out, so the clock is held at a day in the year they are of.
beforeEach(() => {
  vi.stubGlobal("fetch", fetchMock);
  vi.setSystemTime(new Date(2026, 11, 8, 12, 0));
});
let wrapper: VueWrapper | null = null;
afterEach(() => {
  wrapper?.unmount();
  wrapper = null;
  fetchMock.mockReset();
  vi.unstubAllGlobals();
  vi.useRealTimers();
});

const stamp = { at: "2026-11-02T14:00:00Z", by: "Sam Ortiz" };
const text = (name: string, value: string, more: Partial<Setting> = {}): Setting => ({
  name,
  kind: "text",
  value,
  default: "",
  secret: false,
  set: false,
  recent: false,
  choices: null,
  required: false,
  pinned: "",
  changed: value ? stamp : null,
  ...more,
});
const currencies = ["USD", "CAD", "EUR", "GBP", "AUD", "MXN", "BRL", "CHF", "JPY"];
const languages = ["en", "de", "es", "fr", "it", "nl", "pl", "pt-BR", "ko", "ja", "zh-CN"];

// Settings › General as first start leaves it for a business, as the server sends it (api/v1/admin/settings).
function view(change: Record<string, Partial<Setting>> = {}): Settings {
  const general: Setting[] = [
    text("business_name", "Harbor & Pine", { required: true }),
    text("legal_name", "Harbor & Pine LLC"),
    text("address", "12 Wharf Road\nPortland, ME 04101"),
    text("tax_number", ""),
    text("billing_email", "billing@harborpine.example", { required: true }),
    text("phone", "(207) 555-0199"),
    text("website", "harborpine.example"),
    text("time_zone", "America/New_York", { default: "UTC", required: true }),
    text("date_format", "month_day_year", {
      default: "month_day_year",
      changed: null,
      choices: ["month_day_year", "day_month_year", "numeric", "iso"],
    }),
    text("week_start", "sunday", { default: "monday", choices: ["monday", "sunday"] }),
    { ...text("customers_choose_currency", ""), kind: "boolean" as const, value: false, default: false, changed: null },
    text("currency", "USD", { default: "USD", required: true, choices: currencies }),
    text("currencies_offered", "USD,CAD,EUR"),
    text("language", "en", { default: "en", changed: null, choices: languages }),
    text("languages_offered", languages.join(","), { default: languages.join(","), changed: null }),
  ].map((s) => ({ ...s, ...change[s.name] }));
  return {
    sections: [
      { name: "general", settings: general },
      {
        name: "server",
        settings: [
          text("log_level", "info", { default: "info", changed: null }),
          { ...text("subscriptions_at", "06:00", { default: "06:00", changed: null }), ...change.subscriptions_at },
        ],
      },
    ],
    health: { mail: "ok" },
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

const Blank = { template: "<p>page</p>" };

async function open(
  me: Staff = { ...sam, permissions: [...sam.permissions, "settings.billing"] },
  settings: Settings | Response = view(),
) {
  useAdminSessionStore().me = me;
  fetchMock.mockResolvedValueOnce(settings instanceof Response ? settings : json(settings));
  const router = createRouter({
    history: createMemoryHistory(),
    routes: [
      { path: "/settings/general", name: "admin-settings-general", component: GeneralView },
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
      { path: "/settings/signin", name: "admin-settings-signin", component: Blank },
      { path: "/settings/team", name: "admin-settings-team", component: Blank },
      { path: "/settings/roles", name: "admin-settings-roles", component: Blank },
      { path: "/settings/server", name: "admin-settings-server", component: Blank },
      { path: "/profile", name: "admin-profile", component: Blank },
    ],
  });
  await router.push("/settings/general");
  wrapper = mount(GeneralView, { global: { plugins: [router] } });
  await flushPromises();
  return wrapper;
}

// row is the row of a setting, found by its title.
function row(w: VueWrapper, title: string) {
  const found = w.findAll(".bc-set").find((r) => r.get("h3").text().startsWith(title));
  if (!found) {
    throw new Error(`no row ${title}`);
  }
  return found;
}

// source is a row's source line as it reads: its parts stand apart by the line's gap, not by spaces between them.
function source(w: VueWrapper, title: string): string {
  return row(w, title)
    .get(".src")
    .findAll(":scope > *")
    .map((part) => part.text())
    .join(" ");
}

// saved answers a save with the settings as they then stand.
function saved(values: Record<string, Value>) {
  const change = Object.fromEntries(
    Object.entries(values).map(([name, value]) => [
      name,
      { value, changed: { at: "2026-12-07T15:00:00Z", by: "Sam Ortiz" } },
    ]),
  );
  return json({ changed: Object.keys(values), cleared: [], settings: view(change) });
}

function sent(call = 1): { method: string; path: string; body: unknown } {
  const [path, init] = fetchMock.mock.calls[call]!;
  return { method: init!.method!, path: String(path), body: JSON.parse(String(init!.body)) };
}

// refused is the server's refusal of a setting, "" for one it doesn't name.
const refused = (error: string, setting = "") =>
  json({ error, code: "validation_failed", details: setting ? { setting } : {} }, 422);

// asking is the window that says what moves with the time zone, once it has opened; closing waits until it is gone.
async function asking(w: VueWrapper): Promise<HTMLElement> {
  const dialog = document.body.querySelector<HTMLElement>(".modal")!;
  const shown = new Promise((resolve) => dialog.addEventListener("shown.bs.modal", resolve, { once: true }));
  await w.get("form").trigger("submit");
  await shown;
  return dialog;
}
async function closing(dialog: HTMLElement): Promise<void> {
  const hidden = new Promise((resolve) => dialog.addEventListener("hidden.bs.modal", resolve, { once: true }));
  dialog.querySelector<HTMLButtonElement>("[data-bs-dismiss=modal]")!.click();
  await hidden;
  await flushPromises();
}

describe("Settings › General", () => {
  it("says where each value came from", async () => {
    const w = await open();
    expect(source(w, "Business name")).toBe("Set by Sam Ortiz, Nov 2");
    expect(source(w, "Tax number")).toBe("Default: none");
    expect(source(w, "Dates")).toMatch(/^Default: the month first, as in \w{3} \d{1,2}, \d{4}$/);
    expect(source(w, "Weeks start on")).toBe("Changed by Sam Ortiz, Nov 2 · default Monday Reset");
    expect(source(w, "Currency")).toBe("Set by Sam Ortiz, Nov 2");
    expect(source(w, "Language")).toBe("Default: English");
    expect(w.get(".bc-savebar .grow").text()).toBe(
      "Every change here is saved when you press Save, and logged under Activity.",
    );
    expect(w.get<HTMLButtonElement>('button[type="submit"]').element.disabled).toBe(true);
  });

  it("says the currency is the default until one of its three settings is changed", async () => {
    const w = await open(undefined, view({ currency: { changed: null }, currencies_offered: { changed: null } }));
    expect(source(w, "Currency")).toBe("Default: one currency for everyone, US dollars");
  });

  it("counts a change, says what saving it does, and sends only it", async () => {
    const w = await open();
    await row(w, "Address").get("textarea").setValue("12 Wharf Road, Suite 6\nPortland, ME 04101");
    const address = row(w, "Address");
    expect(address.classes()).toContain("dirty");
    expect(source(w, "Address")).toBe("Not saved yet · was 12 Wharf Road, Portland, ME 04101");
    expect(w.get(".bc-savebar").text()).toContain("1 unsaved change · documents already sent keep the old address");

    fetchMock.mockResolvedValueOnce(saved({ address: "12 Wharf Road, Suite 6\nPortland, ME 04101" }));
    await w.get("form").trigger("submit");
    await flushPromises();
    expect(sent()).toEqual({
      method: "PATCH",
      path: "/api/v1/admin/settings/general",
      body: { address: "12 Wharf Road, Suite 6\nPortland, ME 04101" },
    });
    expect(row(w, "Address").classes()).not.toContain("dirty");
    expect(w.get(".bc-savebar").classes()).not.toContain("dirty");
  });

  it("saves the business's own details and how dates are written together, and nothing when nothing changed", async () => {
    const w = await open();
    await w.get("form").trigger("submit");
    expect(fetchMock).toHaveBeenCalledTimes(1);

    await row(w, "Business name").get("input").setValue("Harbor & Pine Dental");
    await row(w, "Legal name").get("input").setValue("Harbor & Pine Dental LLC");
    await row(w, "Tax number").get("input").setValue("12-3456789");
    await row(w, "Billing email").get("input").setValue("accounts@harborpine.example");
    await row(w, "Dates").get("select").setValue("iso");
    await row(w, "Weeks start on").get("select").setValue("monday");
    expect(source(w, "Dates")).toBe("Not saved yet · was the month first, as in Dec 8, 2026");
    expect(source(w, "Tax number")).toBe("Not saved yet · was none");
    // None of these needs a word of what saving it does.
    expect(w.get(".bc-savebar .grow").text()).toBe("6 unsaved changes");
    fetchMock.mockResolvedValueOnce(saved({ date_format: "iso" }));
    await w.get("form").trigger("submit");
    await flushPromises();
    expect(sent().body).toEqual({
      business_name: "Harbor & Pine Dental",
      legal_name: "Harbor & Pine Dental LLC",
      tax_number: "12-3456789",
      billing_email: "accounts@harborpine.example",
      date_format: "iso",
      week_start: "monday",
    });
    expect(source(w, "Dates")).toBe("Changed by Sam Ortiz, Dec 7 · default the month first, as in Dec 8, 2026 Reset");
    await row(w, "Dates").get(".src button").trigger("click");
    expect(source(w, "Dates")).toBe("Not saved yet · was the year first, as in 2026-12-08");
    expect(row(w, "Dates").get<HTMLSelectElement>("select").element.value).toBe("month_day_year");
  });

  it("writes to new customers in another language, each by its own name, and in English again with Reset", async () => {
    const w = await open();
    expect(
      row(w, "Language")
        .findAll("option")
        .map((o) => [o.text(), o.attributes("lang")]),
    ).toEqual([
      ["English", "en"],
      ["Deutsch", "de"],
      ["Español", "es"],
      ["Français", "fr"],
      ["Italiano", "it"],
      ["Nederlands", "nl"],
      ["Polski", "pl"],
      ["Português (Brasil)", "pt-BR"],
      ["한국어", "ko"],
      ["日本語", "ja"],
      ["简体中文", "zh-CN"],
    ]);
    await row(w, "Language").get("select").setValue("fr");
    expect(source(w, "Language")).toBe("Not saved yet · was English");
    fetchMock.mockResolvedValueOnce(
      json({
        changed: ["language"],
        cleared: [],
        settings: view({ language: { value: "fr", changed: stamp } }),
      }),
    );
    await w.get("form").trigger("submit");
    await flushPromises();
    expect(sent().body).toEqual({ language: "fr" });
    expect(source(w, "Language")).toBe("Changed by Sam Ortiz, Nov 2 · default English Reset");
    await row(w, "Language").get(".src button").trigger("click");
    expect(row(w, "Language").get<HTMLSelectElement>("select").element.value).toBe("en");
  });

  // offered are the checks of Languages offered, each language by its name, ticked or not, and disabled or not.
  const offered = (w: VueWrapper) =>
    row(w, "Languages offered")
      .findAll<HTMLInputElement>("input[type=checkbox]")
      .map((c) => [c.element.labels![0]!.textContent, c.element.checked, c.element.disabled]);
  const check = (w: VueWrapper, name: string) =>
    row(w, "Languages offered")
      .findAll<HTMLInputElement>("input[type=checkbox]")
      .find((c) => c.element.labels![0]!.textContent === name)!;

  it("offers every language until some are taken off, with the one new customers start in always among them", async () => {
    const w = await open();
    const languagesRow = row(w, "Languages offered");
    expect(languagesRow.get("p").text()).toBe(
      "Customers choose from these in the portal, and staff on the customer. Admin is in each staff member's own language, set on Your profile.",
    );
    expect(languagesRow.get("p a").attributes("href")).toBe("/profile");
    expect(source(w, "Languages offered")).toBe("Default: all 11");
    expect(offered(w)).toEqual([
      ["English", true, true],
      ["Deutsch", true, false],
      ["Español", true, false],
      ["Français", true, false],
      ["Italiano", true, false],
      ["Nederlands", true, false],
      ["Polski", true, false],
      ["Português (Brasil)", true, false],
      ["한국어", true, false],
      ["日本語", true, false],
      ["简体中文", true, false],
    ]);
    const english = check(w, "English");
    expect(languagesRow.get(`[id="${english.attributes("aria-describedby")}"]`).text()).toBe(
      "The language for new customers",
    );
    expect(check(w, "Deutsch").attributes("aria-describedby")).toBeUndefined();

    // The one a new customer starts in is offered whatever is ticked, and English can then be taken off.
    await row(w, "Language").get("select").setValue("de");
    expect(offered(w).slice(0, 2)).toEqual([
      ["English", true, false],
      ["Deutsch", true, true],
    ]);
    await check(w, "English").setValue(false);
    expect(offered(w).slice(0, 2)).toEqual([
      ["English", false, false],
      ["Deutsch", true, true],
    ]);
    expect(source(w, "Languages offered")).toBe("Not saved yet · was all 11");
  });

  it("saves the languages offered, in the order BillCycle lists them, and counts them as one change", async () => {
    const w = await open();
    for (const name of ["简体中文", "日本語", "한국어", "Português (Brasil)", "Polski", "Nederlands", "Italiano"]) {
      await check(w, name).setValue(false);
    }
    expect(w.get(".bc-savebar .grow").text()).toBe("1 unsaved change");
    // Taken off and put back is no change.
    await check(w, "Italiano").setValue(true);
    await check(w, "Italiano").setValue(false);
    fetchMock.mockResolvedValueOnce(saved({ languages_offered: "en,de,es,fr" }));
    await w.get("form").trigger("submit");
    await flushPromises();
    expect(sent().body).toEqual({ languages_offered: "en,de,es,fr" });
    expect(source(w, "Languages offered")).toBe("Changed by Sam Ortiz, Dec 7 · default all 11 Reset");

    // One more taken off is said by what was saved, and Reset puts every language back.
    await check(w, "Français").setValue(false);
    expect(source(w, "Languages offered")).toBe("Not saved yet · was English, Deutsch, Español, Français");
    await check(w, "Français").setValue(true);
    expect(row(w, "Languages offered").classes()).not.toContain("dirty");
    await row(w, "Languages offered").get(".src button").trigger("click");
    expect(source(w, "Languages offered")).toBe("Not saved yet · was English, Deutsch, Español, Français");
    expect(offered(w).every(([, checked]) => checked)).toBe(true);
  });

  it("says under the languages what the server refused of them", async () => {
    const w = await open();
    await check(w, "Deutsch").setValue(false);
    const why = 'The languages offered include "tlh", which BillCycle does not write in.';
    fetchMock.mockResolvedValueOnce(refused(why, "languages_offered"));
    await w.get("form").trigger("submit");
    await flushPromises();
    expect(row(w, "Languages offered").get(".invalid-feedback").text()).toBe(why);
    expect(check(w, "Deutsch").classes()).toContain("is-invalid");
    expect(w.findAll(".bc-set-pad.py-3 .alert")).toHaveLength(0);
  });

  it("puts a default back as a change, and discards changes", async () => {
    const w = await open();
    await row(w, "Weeks start on").get(".src button").trigger("click");
    expect(row(w, "Weeks start on").get<HTMLSelectElement>("select").element.value).toBe("monday");
    expect(source(w, "Weeks start on")).toBe("Not saved yet · was Sunday");
    await w.get(".bc-savebar").findAll("button")[0]!.trigger("click");
    expect(row(w, "Weeks start on").get<HTMLSelectElement>("select").element.value).toBe("sunday");
    expect(w.find(".bc-set.dirty").exists()).toBe(false);
  });

  it("says what moves with a new time zone before saving it", async () => {
    const w = await open();
    await row(w, "Time zone").get("select").setValue("America/Chicago");
    expect(source(w, "Time zone")).toBe("Not saved yet · was Eastern");
    await w.get("form").trigger("submit");
    expect(fetchMock).toHaveBeenCalledTimes(1);

    // The dialog takes Bootstrap's moment to open, and to close again, which the test waits out.
    const dialog = document.body.querySelector<HTMLElement>(".modal")!;
    await new Promise((resolve) => dialog.addEventListener("shown.bs.modal", resolve, { once: true }));
    expect(dialog.querySelector(".modal-title")!.textContent).toBe("Change the time zone to Central?");
    expect(dialog.querySelector(".modal-body p")!.textContent).toBe(
      "Everything BillCycle does at a time of day happens an hour later than it does now.",
    );
    expect(dialog.querySelector("li")!.textContent).toBe(
      "The subscription run issues the day's invoices at 6:00 AM Central.",
    );

    fetchMock.mockResolvedValueOnce(saved({ time_zone: "America/Chicago" }));
    const hidden = new Promise((resolve) => dialog.addEventListener("hidden.bs.modal", resolve, { once: true }));
    dialog.querySelector("form")!.dispatchEvent(new Event("submit"));
    await flushPromises();
    expect(sent().body).toEqual({ time_zone: "America/Chicago" });
    await hidden;
    expect(source(w, "Time zone")).toBe("Set by Sam Ortiz, Dec 7");
  });

  it("writes its own times, and the dates' examples, in the zone just saved, without being read again", async () => {
    // Half past ten at night on the 7th in New York, and the afternoon of the 8th in Auckland.
    vi.setSystemTime(new Date("2026-12-08T03:30:00Z"));
    const business = useBusinessStore();
    business.init("/admin/business");
    const facts = (time_zone: string): Business => ({
      name: "Harbor & Pine",
      email: "billing@harborpine.example",
      phone: "",
      version: "1.0.0",
      site: "billing.harborpine.example",
      time_zone,
      brand: null,
      portal: firstStart,
      notice: "",
      can_pay: false,
    });
    business.facts = facts("America/New_York");
    const by = { at: "2026-12-07T20:15:00Z", by: "Sam Ortiz" };
    const w = await open(undefined, view({ phone: { changed: by } }));
    const formats = () => row(w, "Dates").findAll("option")[0]!.text();
    expect(source(w, "Phone")).toBe("Set by Sam Ortiz, Dec 7");
    expect(formats()).toBe("Dec 7, 2026");

    await row(w, "Time zone").get("select").setValue("Pacific/Auckland");
    const dialog = await asking(w);
    fetchMock
      .mockResolvedValueOnce(
        json({
          changed: ["time_zone"],
          cleared: [],
          settings: view({ time_zone: { value: "Pacific/Auckland", changed: by }, phone: { changed: by } }),
        }),
      )
      .mockResolvedValueOnce(json(facts("Pacific/Auckland")));
    const hidden = new Promise((resolve) => dialog.addEventListener("hidden.bs.modal", resolve, { once: true }));
    dialog.querySelector("form")!.dispatchEvent(new Event("submit"));
    await flushPromises();
    await hidden;
    expect(JSON.parse(fetchMock.mock.calls.at(-2)![1]!.body as string)).toEqual({ time_zone: "Pacific/Auckland" });
    expect(String(fetchMock.mock.calls.at(-1)![0])).toBe("/api/v1/admin/business");
    expect(source(w, "Phone")).toBe("Set by Sam Ortiz, Dec 8");
    expect(formats()).toBe("Dec 8, 2026");
  });

  it("leaves the time zone as it was when the window is put aside", async () => {
    const w = await open();
    await row(w, "Time zone").get("select").setValue("America/Phoenix");
    const dialog = await asking(w);
    await closing(dialog);
    expect(fetchMock).toHaveBeenCalledTimes(1);
    // The choice is still there to save, or to discard.
    expect(source(w, "Time zone")).toBe("Not saved yet · was Eastern");
    expect(row(w, "Time zone").get<HTMLSelectElement>("select").element.value).toBe("America/Phoenix");
    // Opened again, it is asked again.
    expect((await asking(w)).querySelector(".modal-title")!.textContent).toBe("Change the time zone to Arizona?");
  });

  it.each([
    ["America/New_York", "Asia/Kabul", "9 hours and 30 minutes earlier"],
    ["America/New_York", "America/Halifax", "an hour earlier"],
    ["Asia/Dubai", "Asia/Tehran", "30 minutes later"],
  ])("says how far everything moves from %s to %s", async (from, to, amount) => {
    const w = await open(undefined, view({ time_zone: { value: from } }));
    await row(w, "Time zone").get("select").setValue(to);
    const dialog = await asking(w);
    expect(dialog.querySelector(".modal-body p")!.textContent).toBe(
      `Everything BillCycle does at a time of day happens ${amount} than it does now.`,
    );
    // A zone with no everyday name is called by its own.
    expect(dialog.querySelector(".modal-title")!.textContent).toBe(`Change the time zone to ${to}?`);
  });

  it("says when the subscription run goes in the new zone, as Settings › Server sets it", async () => {
    const w = await open(undefined, view({ subscriptions_at: { value: "00:00" } }));
    await row(w, "Time zone").get("select").setValue("America/Chicago");
    expect((await asking(w)).querySelector("li")!.textContent).toBe(
      "The subscription run issues the day's invoices at 12:00 AM Central.",
    );
  });

  it("bills everyone in another currency, or in one again", async () => {
    const w = await open(
      undefined,
      view({ customers_choose_currency: { value: true, changed: stamp }, currencies_offered: { value: "USD" } }),
    );
    // With no other currency offered, the example is the one customers start in.
    expect(w.get('[role="note"]').text()).toContain("A customer who chooses US dollars is billed in US dollars");
    await row(w, "Currency").findAll('input[type="radio"]')[0]!.setValue(true);
    expect(w.find('[role="note"]').exists()).toBe(false);
    expect(row(w, "Currency").findAll('input[type="checkbox"]')).toHaveLength(0);
    await row(w, "Currency").get("select").setValue("EUR");
    expect(source(w, "Currency")).toBe("Not saved yet · was customers choose from US dollars");
    fetchMock.mockResolvedValueOnce(refused("Euros are not a currency Stripe can charge here.", "currency"));
    await w.get("form").trigger("submit");
    await flushPromises();
    expect(sent().body).toEqual({ customers_choose_currency: false, currency: "EUR" });
    expect(row(w, "Currency").get(".invalid-feedback").text()).toBe("Euros are not a currency Stripe can charge here.");
    expect(row(w, "Currency").get("select").classes()).toContain("is-invalid");
  });

  it("stops offering a currency, and puts the list to add from away when nothing is chosen in it", async () => {
    const w = await open(undefined, view({ customers_choose_currency: { value: true, changed: stamp } }));
    await row(w, "Currency").findAll('input[type="checkbox"]')[1]!.setValue(false);
    await row(w, "Currency").get(".ps-4 button").trigger("click");
    await row(w, "Currency").get("select.bc-currency-add").trigger("blur");
    expect(row(w, "Currency").find("select.bc-currency-add").exists()).toBe(false);
    expect(row(w, "Currency").get(".ps-4 button").text()).toBe("Add a currency");
    fetchMock.mockResolvedValueOnce(saved({ currencies_offered: "USD,EUR" }));
    await w.get("form").trigger("submit");
    await flushPromises();
    expect(sent().body).toEqual({ currencies_offered: "USD,EUR" });
  });

  it("lets customers choose their currency, as one change", async () => {
    const w = await open();
    const currency = row(w, "Currency");
    await currency.findAll('input[type="radio"]')[1]!.setValue(true);
    const offered = row(w, "Currency").findAll('input[type="checkbox"]');
    expect(offered.map((c) => c.element.parentElement!.querySelector("label")!.textContent)).toEqual([
      "US dollar · USD",
      "Canadian dollar · CAD",
      "Euro · EUR",
      "British pound · GBP",
      "Australian dollar · AUD",
      "Mexican peso · MXN",
    ]);
    expect(offered.map((c) => (c.element as HTMLInputElement).checked)).toEqual([
      true,
      true,
      true,
      false,
      false,
      false,
    ]);
    expect((offered[0]!.element as HTMLInputElement).disabled).toBe(true);
    expect(w.get('[role="note"]').text()).toContain(
      "A customer who chooses Canadian dollars is billed in Canadian dollars",
    );
    expect(source(w, "Currency")).toBe("Not saved yet · was one currency for everyone, US dollars");

    await offered[3]!.setValue(true);
    expect(w.get(".bc-savebar").text()).toContain(
      "1 unsaved change · customers with no invoice yet can choose their currency from their next sign-in",
    );
    fetchMock.mockResolvedValueOnce(saved({ customers_choose_currency: true, currencies_offered: "USD,CAD,EUR,GBP" }));
    await w.get("form").trigger("submit");
    await flushPromises();
    expect(sent().body).toEqual({ customers_choose_currency: true, currencies_offered: "USD,CAD,EUR,GBP" });
  });

  it("offers any currency, and starts new customers in any offered", async () => {
    const w = await open(undefined, view({ customers_choose_currency: { value: true, changed: stamp } }));
    await row(w, "Currency").get(".ps-4 button").trigger("click");
    const add = row(w, "Currency").get("select.bc-currency-add");
    expect(add.findAll("option").map((o) => o.text())).toEqual([
      "The currency to offer",
      "Brazilian real · BRL",
      "Swiss franc · CHF",
      "Japanese yen · JPY",
    ]);
    await add.setValue("JPY");
    expect(row(w, "Currency").findAll('input[type="checkbox"]')).toHaveLength(7);

    await row(w, "Currency").get(".bc-currency-start select").setValue("CAD");
    const boxes = row(w, "Currency").findAll<HTMLInputElement>('input[type="checkbox"]');
    expect(boxes.map((b) => b.element.disabled)).toEqual([false, true, false, false, false, false, false]);
    fetchMock.mockResolvedValueOnce(saved({ currency: "CAD", currencies_offered: "CAD,USD,EUR,JPY" }));
    await w.get("form").trigger("submit");
    await flushPromises();
    expect(sent().body).toEqual({ currency: "CAD", currencies_offered: "USD,CAD,EUR,JPY" });
  });

  it("says what the server refused under the row it names", async () => {
    const w = await open();
    await row(w, "Website").get("input").setValue("harbor pine");
    fetchMock.mockResolvedValueOnce(
      json(
        {
          error: "The website must be an address, such as example.com.",
          code: "validation_failed",
          details: { setting: "website" },
        },
        422,
      ),
    );
    await w.get("form").trigger("submit");
    await flushPromises();
    const website = row(w, "Website");
    expect(website.get("input").classes()).toContain("is-invalid");
    expect(website.get(".invalid-feedback").text()).toBe("The website must be an address, such as example.com.");
    expect(website.classes()).toContain("dirty");
  });

  it("says above the bar what the server refused that has no row here", async () => {
    const w = await open();
    await row(w, "Phone").get("input").setValue("(207) 555-0142");
    fetchMock.mockResolvedValueOnce(refused("Changing this needs the Billing role."));
    await w.get("form").trigger("submit");
    await flushPromises();
    expect(w.get(".alert-danger").text()).toBe("Changing this needs the Billing role.");
    expect(w.find(".is-invalid").exists()).toBe(false);
  });

  it("says why the settings could not be read", async () => {
    const w = await open(undefined, json({ error: "The database is not answering." }, 503));
    expect(w.get(".alert-danger").text()).toBe("The database is not answering.");
    expect(w.find("form").exists()).toBe(false);
  });

  it("shows a role that may only look what is set, and changes nothing", async () => {
    const viewer: Staff = { ...sam, id: 3, role: "viewer", permissions: ["settings.read"] };
    const w = await open(viewer);
    expect(w.get<HTMLFieldSetElement>("form > fieldset").element.disabled).toBe(true);
    expect(w.get(".bc-savebar").text()).toBe("Your role can look at these settings, not change them.");
    expect(w.find('button[type="submit"]').exists()).toBe(false);
  });

  it("turns off a setting the environment decides", async () => {
    const w = await open(undefined, view({ language: { pinned: "LANGUAGE" } }));
    const language = row(w, "Language");
    expect(language.classes()).toContain("pinned");
    expect(language.get<HTMLFieldSetElement>("fieldset").element.disabled).toBe(true);
    expect(source(w, "Language")).toBe("LANGUAGE Set in the server's environment, so it is changed there");
  });

  it("says how many customers are billed and written to in each, in the choices' order and then any other", async () => {
    const w = await open(undefined, {
      ...view(),
      in_use: { currencies: { XTS: 1, CAD: 2, USD: 40, EUR: 0 }, languages: { de: 2, en: 43 }, terms: {} },
    });
    expect(row(w, "Currency").text()).toContain(
      "In use: US dollar · 40 customers, Canadian dollar · 2 customers, XTS · 1 customer",
    );
    expect(row(w, "Language").text()).toContain("In use: English · 43 customers, Deutsch · 2 customers");
  });

  it("keeps what is in use and how the sections stand when a save that stands could not read them back", async () => {
    const w = await open(undefined, { ...view(), in_use: { currencies: { USD: 40 }, languages: {}, terms: {} } });
    await row(w, "Phone").get("input").setValue("(207) 555-0142");
    const answer = { ...view({ phone: { value: "(207) 555-0142" } }), health: null, in_use: null };
    fetchMock.mockResolvedValueOnce(json({ changed: ["phone"], cleared: [], settings: answer }));
    await w.get("form").trigger("submit");
    await flushPromises();
    expect(row(w, "Phone").classes()).not.toContain("dirty");
    expect(row(w, "Currency").text()).toContain("In use: US dollar · 40 customers");
  });

  it("says nothing of what is in use while there are no customers, and names a language it has no words for by its code", async () => {
    const w = await open(undefined, { ...view(), in_use: { currencies: {}, languages: { tlh: 1 }, terms: {} } });
    expect(row(w, "Currency").text()).not.toContain("In use");
    expect(row(w, "Language").text()).toContain("In use: tlh · 1 customer");
  });
});
