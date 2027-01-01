// SPDX-License-Identifier: Apache-2.0
// Settings › Taxes for the tests of its page and windows, as the API sends it: a business that collects sales tax in
// Vermont, where six towns add a local rate, in Maine, and in New Hampshire, which has none; with customers in New York
// and Rhode Island too, where it is not registered; and one customer exempt.

import { DOMWrapper, flushPromises } from "@vue/test-utils";

import type { EUCountry, Region, TaxPage } from "@/features/taxes/api";
import type { Setting, Settings } from "@/features/settings/api";

export const vermont: Region = {
  id: 1,
  country: "US",
  region: "VT",
  taxes: [{ id: 1, name: "", registration: "4021-7781", rate: "6", next: null }],
  locals: ["Burlington", "Stowe", "Woodstock", "Middlebury", "Brattleboro", "Rutland"].map((town) => ({
    town,
    rate: "1",
  })),
  reverse_charge: false,
  customers: 5,
  in_towns: 3,
  quotes: [],
};

export const maine: Region = {
  id: 2,
  country: "US",
  region: "ME",
  taxes: [{ id: 2, name: "", registration: "1186-0042", rate: "5.5", next: null }],
  locals: [],
  reverse_charge: false,
  customers: 2,
  in_towns: 0,
  quotes: [],
};

export const newHampshire: Region = {
  id: 3,
  country: "US",
  region: "NH",
  taxes: [{ id: 3, name: "", registration: "", rate: "0", next: null }],
  locals: [],
  reverse_charge: false,
  customers: 2,
  in_towns: 0,
  quotes: [],
};

// Quebec charges two taxes by name, each with its own number, and the QST has a change set.
export const quebec: Region = {
  id: 4,
  country: "CA",
  region: "QC",
  taxes: [
    { id: 4, name: "GST", registration: "123456789 RT0001", rate: "5", next: null },
    { id: 5, name: "QST", registration: "", rate: "9.975", next: { rate: "10", from: "2027-01-01" } },
  ],
  locals: [],
  reverse_charge: false,
  customers: 3,
  in_towns: 0,
  quotes: [],
};

export const canada: Region = {
  id: 6,
  country: "CA",
  region: "",
  taxes: [{ id: 6, name: "GST", registration: "123456789 RT0001", rate: "5", next: null }],
  locals: [],
  reverse_charge: false,
  customers: 1,
  in_towns: 0,
  quotes: [],
};

export const norway: Region = {
  id: 7,
  country: "NO",
  region: "",
  taxes: [{ id: 7, name: "VAT", registration: "NO 987 654 321 MVA", rate: "25", next: null }],
  locals: [],
  reverse_charge: false,
  customers: 2,
  in_towns: 0,
  quotes: [],
};

// The European Union's countries at their standard rates, with what more says of some; its customers are theirs added up.
const VAT: Record<string, string> = {
  AT: "20",
  BE: "21",
  BG: "20",
  CY: "19",
  CZ: "21",
  DE: "19",
  DK: "25",
  EE: "24",
  ES: "21",
  FI: "25.5",
  FR: "20",
  GR: "24",
  HR: "25",
  HU: "27",
  IE: "23",
  IT: "22",
  LT: "21",
  LU: "17",
  LV: "21",
  MT: "18",
  NL: "21",
  PL: "23",
  PT: "23",
  RO: "21",
  SE: "25",
  SI: "22",
  SK: "23",
};
export function europe(more: Record<string, Partial<EUCountry>> = {}): TaxPage["eu"] {
  const countries = Object.entries(VAT).map(([country, rate]) => ({
    country,
    rate,
    next: null,
    standard: rate,
    own: false,
    customers: 0,
    quotes: [],
    ...more[country],
  }));
  return { customers: countries.reduce((n, c) => n + c.customers, 0), countries };
}

export const page = (more: Partial<TaxPage> = {}): TaxPage => ({
  today: "2026-12-08",
  countries: ["AU", "CA", "DE", "ES", "GB", "NO", "US"],
  regions: [vermont, maine, newHampshire],
  eu: europe(),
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
  counts: "paid",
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
    setting("tax_invoice_heading", false, { kind: "boolean" }),
    setting("tax_late_fees", false, { kind: "boolean" }),
    setting("tax_counts", "paid", { choices: ["paid", "issued"] }),
    setting("tax_ask_certificate", true, { kind: "boolean" }),
    setting("tax_eu_vat", false, { kind: "boolean" }),
    setting("tax_eu_number", ""),
    setting("tax_eu_consumers", "their_rate", { choices: ["their_rate", "our_rate"] }),
    setting("tax_eu_reverse_charge", true, { kind: "boolean" }),
  ].map((s) => ({ ...s, ...change[s.name] }));
  return {
    sections: [
      { name: "general", settings: [setting("business_name", "Larkspur Studio", { kind: "text", required: true })] },
      { name: "taxes", settings: taxes },
    ],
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
