// SPDX-License-Identifier: Apache-2.0
import { flushPromises, mount, type VueWrapper } from "@vue/test-utils";
import { afterEach, beforeEach, describe, expect, it, vi } from "vitest";
import { createMemoryHistory, createRouter } from "vue-router";

import { json, sam } from "@/__tests__/staff";
import type { Setting, Settings, Value } from "@/features/settings/api";
import GeneralView from "@/features/settings/GeneralView.vue";
import { useAdminSessionStore, type Staff } from "@/stores/adminSession";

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
    text("language", "en", { default: "en", changed: null, choices: ["en"] }),
  ].map((s) => ({ ...s, ...change[s.name] }));
  return {
    sections: [
      { name: "general", settings: general },
      { name: "server", settings: [text("log_level", "info", { default: "info", changed: null })] },
    ],
    health: { mail: "ok" },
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
    charge_days: { issued: 0, due: 0 },
  };
}

const Blank = { template: "<p>page</p>" };

async function open(me: Staff = { ...sam, permissions: [...sam.permissions, "settings.billing"] }, settings = view()) {
  useAdminSessionStore().me = me;
  fetchMock.mockResolvedValueOnce(json(settings));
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
      in_use: { currencies: { XTS: 1, CAD: 2, USD: 40, EUR: 0 }, languages: { en: 43 }, terms: {} },
    });
    expect(row(w, "Currency").text()).toContain(
      "In use: US dollar · 40 customers, Canadian dollar · 2 customers, XTS · 1 customer",
    );
    expect(row(w, "Language").text()).toContain("In use: English · 43 customers");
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
