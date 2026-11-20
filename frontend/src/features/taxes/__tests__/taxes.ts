// SPDX-License-Identifier: Apache-2.0
// Settings › Taxes for the tests of its page and windows, as the API sends it: a business that collects sales tax in
// Vermont, where six towns add a local rate, in Maine, and in New Hampshire, which has none; with customers in New York
// and Rhode Island too, where it is not registered; and one customer exempt.

import { DOMWrapper, flushPromises } from "@vue/test-utils";

import type { Region, TaxPage } from "@/features/taxes/api";
import type { Setting, Settings } from "@/features/settings/api";

export const vermont: Region = {
  id: 1,
  country: "US",
  region: "VT",
  registration: "4021-7781",
  rate: "6",
  next: null,
  locals: ["Burlington", "Stowe", "Woodstock", "Middlebury", "Brattleboro", "Rutland"].map((town) => ({
    town,
    rate: "1",
  })),
  customers: 5,
  in_towns: 3,
  quotes: [],
};

export const maine: Region = {
  id: 2,
  country: "US",
  region: "ME",
  registration: "1186-0042",
  rate: "5.5",
  next: null,
  locals: [],
  customers: 2,
  in_towns: 0,
  quotes: [],
};

export const newHampshire: Region = {
  id: 3,
  country: "US",
  region: "NH",
  registration: "",
  rate: "0",
  next: null,
  locals: [],
  customers: 2,
  in_towns: 0,
  quotes: [],
};

export const page = (more: Partial<TaxPage> = {}): TaxPage => ({
  today: "2026-12-08",
  regions: [vermont, maine, newHampshire],
  elsewhere: {
    customers: 2,
    places: [
      { country: "US", region: "NY", customers: 1 },
      { country: "US", region: "RI", customers: 1 },
    ],
    no_place: 0,
  },
  rates: [{ id: 1, name: "Sales tax", rate: "6", default: true, invoices: 9 }],
  exempt: [
    {
      slug: "mapleton-library-foundation",
      name: "Mapleton Library Foundation",
      certificate: "E-2291-0417",
      expires: "2027-06-30",
    },
  ],
  collected: [{ currency: "USD", amount: 37610 }],
  exempt_invoices: 2,
  ...more,
});

const stamp = { at: "2026-12-08T14:00:00Z", by: "Sam Ortiz" };
const setting = (name: string, value: Setting["value"], more: Partial<Setting> = {}): Setting => ({
  name,
  kind: "text",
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

// settings are every section as the server sends them, the taxes section taxing by location, which was changed from
// its default, and the rest at their defaults; change says otherwise of a setting.
export function settings(change: Record<string, Partial<Setting>> = {}): Settings {
  const taxes: Setting[] = [
    setting("tax_by", "location", { default: "one_rate", changed: stamp, choices: ["location", "one_rate"] }),
    setting("tax_prices", "before_tax", { choices: ["before_tax", "including_tax"] }),
    setting("tax_rounding", "total", { choices: ["total", "line"] }),
    setting("tax_show_rates", true, { kind: "boolean" }),
    setting("tax_late_fees", false, { kind: "boolean" }),
    setting("tax_ask_certificate", true, { kind: "boolean" }),
  ].map((s) => ({ ...s, ...change[s.name] }));
  return {
    sections: [
      { name: "general", settings: [setting("business_name", "Larkspur Studio", { kind: "text", required: true })] },
      { name: "taxes", settings: taxes },
    ],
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
    charge_days: { issued: 0, due: 0 },
    bank_autopay: 0,
  };
}

// once is when a window next says it has opened (shown.bs.modal) or closed (hidden.bs.modal): Bootstrap takes a
// moment over each, and a window still opening cannot be closed. Ask for it before what opens or closes the window.
export async function once(el: Element, event: "shown.bs.modal" | "hidden.bs.modal"): Promise<void> {
  await new Promise<void>((resolve) => el.addEventListener(event, () => resolve(), { once: true }));
  await flushPromises();
}

// win is the window a test of one has mounted, drawn over the page as it is in the browser, where Bootstrap opens and
// closes it as it does there.
export const win = () => new DOMWrapper(document.body.querySelector<HTMLElement>(".modal")!);

// field is the control a label names.
export function field(label: string): DOMWrapper<HTMLInputElement> {
  const found = win()
    .findAll("label")
    .find((l) => l.text() === label);
  if (!found) {
    throw new Error(`no field ${label}`);
  }
  return win().find<HTMLInputElement>(`#${CSS.escape(found.attributes("for")!)}`);
}

// under is what is said under a field, in its column: its refusal, else its help.
export const under = (label: string): string =>
  field(label).element.closest("[class*=col]")!.querySelector(".invalid-feedback, .form-text")?.textContent?.trim() ??
  "";

// button is a button of the window by its name: what a screen reader calls it.
export function button(label: string) {
  const found = win()
    .findAll("button")
    .find((b) => (b.attributes("aria-label") ?? b.text()) === label);
  if (!found) {
    throw new Error(`no button ${label}`);
  }
  return found;
}
// footer is what the window's buttons say, in order.
export const footer = () =>
  win()
    .findAll(".modal-footer button")
    .map((b) => b.text());

// submit sends the form, and waits for the window to close when it should.
export async function submit(closes = true): Promise<void> {
  const hidden = closes ? once(win().element, "hidden.bs.modal") : null;
  await win().get("form").trigger("submit");
  await flushPromises();
  await hidden;
}
