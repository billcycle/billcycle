// SPDX-License-Identifier: Apache-2.0
import { mount } from "@vue/test-utils";
import { describe, expect, it, vi } from "vitest";

import { harbor } from "@/features/customers/__tests__/customers";
import { choices } from "@/features/invoices/__tests__/invoices";
import QuoteSheet from "@/features/quotes/components/QuoteSheet.vue";
import type { SheetQuote, SheetQuoteLine } from "@/features/quotes/sheet";
import { i18n } from "@/i18n";
import { firstStart, useBusinessStore, type Portal } from "@/stores/business";
import { money } from "@/utils/money";

const line = (more: Partial<SheetQuoteLine>): SheetQuoteLine => ({
  kind: "item",
  description: "",
  details: "",
  quantity: 1000,
  unit_price: 0,
  taxable: false,
  discount_percent: 0,
  amount: 0,
  monthly: false,
  ...more,
});
const network = line({
  description: "Network setup",
  details: "Cabling, switch and Wi-Fi",
  unit_price: 240_000,
  amount: 240_000,
});
const workstations = line({
  description: "Desktop workstation",
  quantity: 2000,
  unit_price: 62_000,
  taxable: true,
  amount: 124_000,
});
const care = line({ description: "Website care", unit_price: 15_000, amount: 15_000, monthly: true });
const tenOff = line({
  kind: "discount",
  description: "Discount",
  quantity: 0,
  discount_percent: 10_000,
  amount: -36_400,
});

// The second office's quote as the editor's Preview draws it: setup and two workstations billed once, ten percent off
// them, Maine's tax on what is left of the workstations, and website care every month.
const quote: SheetQuote = {
  number: "QUO-2026-0093",
  status: "draft",
  issued_on: "2026-12-05",
  valid_until: "2027-01-04",
  title: "Second office: network, phones and website",
  note: "Prices hold for 30 days.",
  currency: "USD",
  lines: [network, care, workstations, tenOff],
  taxes: [
    { kind: "state", region: "ME", town: "", name: "", rate: "5.5", base: 111_600, amount: 6138, registration: "" },
    { kind: "local", region: "ME", town: "Portland", name: "", rate: "0", base: 0, amount: 0, registration: "" },
  ],
  subtotal: 327_600,
  total: 333_738,
  monthly_total: 15_000,
  deposit_percent: 0,
  deposit: 0,
  one_time_as: "invoice",
};

function sheet(more: Partial<SheetQuote> = {}, showRates = false) {
  return mount(QuoteSheet, {
    props: { quote: { ...quote, ...more }, business: choices.business, customer: harbor, language: "en", showRates },
  });
}
const texts = (w: ReturnType<typeof sheet>, selector: string): string[] => w.findAll(selector).map((e) => e.text());
const cells = (w: ReturnType<typeof sheet>): string[][] =>
  w.findAll(".bc-lines tbody tr").map((tr) => tr.findAll("td").map((td) => td.text()));

describe("a quote as the customer reads it", () => {
  it("is in the language it was written in, whatever language the page is in, as its PDF is", async () => {
    const w = mount(QuoteSheet, {
      props: {
        quote: { ...quote, status: "approved", decision: { by: "Dana", given_on: "2026-12-14" } },
        business: choices.business,
        customer: { ...harbor, country: "JP" },
        language: "ja",
        showRates: true,
        billed: { monthly: "2027-01-01", once: "2026-12-20", first: true },
      },
    });
    await vi.waitFor(() => expect(w.get("article").attributes("lang")).toBe("ja-JP"));
    const ja = (key: string, named = {}) => i18n.global.t(key, named, { locale: "ja" });
    const all = w.text();
    expect(all).toContain(ja("quotes.sheet.monthlyFrom", { date: "2027年1月1日" }));
    expect(all).toContain(ja("quotes.sheet.approvedBy", { by: "Dana", day: "2026年12月14日" }));
    expect(all).toContain(money(quote.total, quote.currency, "ja-JP"));
    expect(w.get(".bc-sheet-facts dt").text()).toBe(ja("quotes.sheet.number"));
  });

  it("says who it is from, with its number, its day and the last day it is valid", () => {
    const w = sheet();
    expect(w.get("article").attributes("aria-label")).toBe("Quote QUO-2026-0093");
    expect(texts(w, ".bc-sheet-from p")).toEqual([
      "Fjord Works",
      "Fjord Works LLC",
      "12 Church Street\nBurlington, VT 05401",
      "Tax ID 83-1234567",
      "billing@fjordworks.example",
    ]);
    // Beside it, the number it collects a tax the quote charges under.
    const gst = { ...quote.taxes[0]!, kind: "place" as const, name: "GST", registration: "123456789 RT0001" };
    expect(texts(sheet({ taxes: [gst] }), ".bc-sheet-from p").slice(3, 5)).toEqual([
      "Tax ID 83-1234567",
      "GST number 123456789 RT0001",
    ]);
    expect(w.get(".bc-sheet-word").text()).toBe("Quote");
    expect(texts(w, ".bc-sheet-facts dt")).toEqual(["Quote", "Date", "Valid until"]);
    expect(texts(w, ".bc-sheet-facts dd")).toEqual(["QUO-2026-0093", "Dec 5, 2026", "Jan 4, 2027"]);
  });

  it("says the customer's number, and that they account for the VAT, when it is left to them", () => {
    const vat = { ...quote.taxes[0]!, kind: "reverse" as const, region: "FR", name: "VAT", rate: "0", amount: 0 };
    const w = sheet({ taxes: [vat] });
    expect(texts(w, ".bc-sheet-party")[0]).toBe(
      "Harbor & Pine Dental\nDana Whitfield\nPortland, ME\nbilling@harborpine.example\nVAT number 47-2918360",
    );
    expect(texts(w, ".bc-sheet-notes > div")[0]).toBe(
      "Reverse chargeThe customer accounts for the VAT, so none is charged.",
    );
  });

  it("is prepared for the customer's contact, town and email, and says what it is for", () => {
    const w = sheet();
    expect(texts(w, ".bc-sheet-label")).toEqual(["Prepared for", "For"]);
    expect(texts(w, ".bc-sheet-party")).toEqual([
      "Harbor & Pine Dental\nDana Whitfield\nPortland, ME\nbilling@harborpine.example",
      "Second office: network, phones and website",
    ]);
    // Without a title, it says nothing of what it is for.
    expect(texts(sheet({ title: "" }), ".bc-sheet-label")).toEqual(["Prepared for"]);
  });

  it("lists what is billed once, then what is billed every month, each under its heading, a month's for those", () => {
    const w = sheet();
    expect(texts(w, ".bc-lines th")).toEqual(["Description", "Qty", "Rate", "Amount"]);
    expect(w.findAll("tr.group td").map((td) => [td.text(), td.attributes("colspan")])).toEqual([
      ["One-time", "4"],
      ["Every month", "4"],
    ]);
    expect(cells(w)).toEqual([
      ["One-time"],
      ["Network setupCabling, switch and Wi-Fi", "1", "$2,400.00", "$2,400.00"],
      ["Desktop workstation", "2", "$620.00", "$1,240.00"],
      ["Discount", "", "10%", "−$364.00"],
      ["Every month"],
      ["Website care", "1", "$150.00/mo", "$150.00/mo"],
    ]);
  });

  it("says under each line of a quote approved when the subscription bills it, as drawn", () => {
    const billed = (one_time_as: SheetQuote["one_time_as"], first: boolean, once = "2027-01-01") =>
      mount(QuoteSheet, {
        props: {
          quote: { ...quote, status: "approved", one_time_as, lines: [network, care] },
          business: choices.business,
          customer: harbor,
          language: "en",
          showRates: false,
          billed: { monthly: "2027-01-01", once, first },
        },
      });
    expect(cells(billed("subscription", true)).map((c) => c[0])).toEqual([
      "One-time",
      "Network setupCabling, switch and Wi-FiBilled with the first invoice, Jan 1",
      "Every month",
      "Website careMonthly, from Jan 1, 2027",
    ]);
    expect(texts(billed("subscription", false), "td .desc")).toEqual([
      "Cabling, switch and Wi-Fi",
      "Billed with the next invoice, Jan 1",
      "Monthly, from Jan 1, 2027",
    ]);
    // Invoiced apart, or on a day not known, the one-time part has no note.
    expect(texts(billed("invoice", true), "td .desc")).toEqual([
      "Cabling, switch and Wi-Fi",
      "Monthly, from Jan 1, 2027",
    ]);
    expect(texts(billed("subscription", true, ""), "td .desc")).toHaveLength(2);
    const unknown = mount(QuoteSheet, {
      props: {
        quote: { ...quote, status: "approved", lines: [care] },
        business: choices.business,
        customer: harbor,
        language: "en",
        showRates: false,
        billed: { monthly: "", once: "", first: true },
      },
    });
    expect(unknown.find("td .desc").exists()).toBe(false);
  });

  it("heads neither group when all of it is billed once, and only the monthly one when none of it is", () => {
    const once = sheet({ lines: [network, workstations], monthly_total: 0 });
    expect(once.find("tr.group").exists()).toBe(false);
    expect(cells(once).map((c) => c[0])).toEqual(["Network setupCabling, switch and Wi-Fi", "Desktop workstation"]);
    const monthly = sheet({ lines: [care] });
    expect(texts(monthly, "tr.group")).toEqual(["Every month"]);
  });

  it("totals what is billed once, with each tax on what it is charged on, then what is billed every month", () => {
    const w = sheet();
    expect(texts(w, ".bc-totals dt")).toEqual([
      "Subtotal",
      "Maine sales tax 5.5% on $1,116.00",
      "One-time total",
      "Then every month",
    ]);
    expect(texts(w, ".bc-totals dd")).toEqual(["$3,276.00", "$61.38", "$3,337.38", "$150.00"]);
    expect(w.get(".bc-totals dt.total").text()).toBe("One-time total");
    // Nothing every month, nothing said of it.
    expect(texts(sheet({ monthly_total: 0 }), ".bc-totals dt")).not.toContain("Then every month");
  });

  it("puts the deposit approving it invoices under the totals, as what is due", () => {
    const w = sheet({ deposit_percent: 25, deposit: 83_435 });
    expect(texts(w, ".bc-totals dt").at(-1)).toBe("Deposit on approval, 25%");
    expect(texts(w, ".bc-totals dd").at(-1)).toBe("$834.35");
    expect(texts(w, ".bc-totals .due")).toEqual(["Deposit on approval, 25%", "$834.35"]);
    expect(sheet().find(".bc-totals .due").exists()).toBe(false);
  });

  it("shows each line's tax when the business puts rates on documents, a dash where there is none", () => {
    const w = sheet({}, true);
    expect(texts(w, ".bc-lines th")).toEqual(["Description", "Qty", "Rate", "Tax", "Amount"]);
    expect(w.get("tr.group td").attributes("colspan")).toBe("5");
    expect(cells(w).map((c) => c[3])).toEqual([undefined, "—", "5.5%", "—", undefined, "—"]);
    const untaxed = sheet({ taxes: [] }, true);
    expect(cells(untaxed)[2]![3]).toBe("—");
  });

  it("prints its note under the totals, whom to ask, and at the foot the business, the number and the page", () => {
    const w = sheet();
    expect(texts(w, ".bc-sheet-message")).toEqual(["Prices hold for 30 days."]);
    expect(texts(w, ".bc-sheet-notes > div")).toEqual([
      "ApprovingApprove or decline online with the link in your email. Approving starts the work and sends the invoice.",
      "Questionsbilling@fjordworks.example · (802) 555-0140",
    ]);
    expect(w.get(".bc-sheet-foot").text()).toBe("Fjord Works · Quote QUO-2026-0093 · Page 1 of 1");
    // An amount off says it in the amount alone; with no note and nobody to ask, neither is printed, and one answered
    // already says nothing of how to answer it.
    const bare = mount(QuoteSheet, {
      props: {
        quote: { ...quote, status: "approved", note: "", lines: [{ ...tenOff, discount_percent: 0, amount: -5000 }] },
        business: { ...choices.business, legal_name: "", tax_number: "", email: "", phone: "", address: "" },
        customer: { ...harbor, contact: "", email: "" },
        language: "en",
        showRates: false,
      },
    });
    expect(cells(bare)).toEqual([["Discount", "", "", "−$50.00"]]);
    expect(bare.find(".bc-sheet-message").exists()).toBe(false);
    expect(bare.find(".bc-sheet-notes").exists()).toBe(false);
    expect(texts(bare, ".bc-sheet-from p")).toEqual(["Fjord Works"]);
    expect(texts(bare, ".bc-sheet-party")[0]).toBe("Harbor & Pine Dental\nPortland, ME");
  });

  it("starts its foot with the quote before the business has a name", () => {
    const w = mount(QuoteSheet, {
      props: { quote, business: { ...choices.business, name: "" }, customer: harbor, language: "en", showRates: false },
    });
    expect(w.get(".bc-sheet-foot").text()).toBe("Quote QUO-2026-0093 · Page 1 of 1");
  });

  it("says when a quote that ran out was valid until, and where to ask for a new one, before whom to ask", () => {
    const w = sheet({ status: "expired", valid_until: "2026-12-03" });
    expect(texts(w, ".bc-sheet-notes > div")).toEqual([
      "ExpiredOn December 3, 2026. Ask at billing@fjordworks.example for a new quote.",
      "Questionsbilling@fjordworks.example · (802) 555-0140",
    ]);
    const nowhere = mount(QuoteSheet, {
      props: {
        quote: { ...quote, status: "expired", valid_until: "2026-12-03" },
        business: { ...choices.business, email: "", phone: "" },
        customer: harbor,
        language: "en",
        showRates: false,
      },
    });
    expect(texts(nowhere, ".bc-sheet-notes > div")).toEqual(["ExpiredOn December 3, 2026."]);
  });

  it("says who approved one, and on what day, before whom to ask", () => {
    const yes = { by: "Dana Whitfield", given_on: "2026-12-07" };
    expect(texts(sheet({ status: "approved", decision: yes }), ".bc-sheet-notes > div")).toEqual([
      "ApprovedDana Whitfield approved it on December 7, 2026. Thank you.",
      "Questionsbilling@fjordworks.example · (802) 555-0140",
    ]);
    const quiet = mount(QuoteSheet, {
      props: {
        quote: { ...quote, status: "approved", decision: yes },
        business: { ...choices.business, email: "", phone: "" },
        customer: harbor,
        language: "en",
        showRates: false,
      },
    });
    expect(texts(quiet, ".bc-sheet-notes > div")).toEqual([
      "ApprovedDana Whitfield approved it on December 7, 2026. Thank you.",
    ]);
    // Only an approved quote says so, and only one whose approval was kept.
    expect(texts(sheet({ status: "pending", decision: yes }), ".bc-sheet-notes > div")).not.toContain(
      "ApprovedDana Whitfield approved it on December 7, 2026. Thank you.",
    );
    expect(texts(sheet({ status: "approved", decision: null }), ".bc-sheet-notes > div")).toHaveLength(1);
  });

  it("says how to answer one waiting, in their account at the address customers sign in at, and what approving starts", () => {
    useBusinessStore().facts = {
      name: "Fjord Works",
      email: "",
      phone: "",
      version: "1.0.0",
      site: "billing.fjord.example",
      time_zone: "",
      brand: null,
      portal: firstStart,
      notice: "",
      can_pay: false,
    };
    const how =
      "ApprovingApprove or decline online with the link in your email, or in your account at billing.fjord.example.";
    expect(
      texts(sheet({ status: "pending", one_time_as: "deposit", deposit: 83_435 }), ".bc-sheet-notes > div")[0],
    ).toBe(`${how} Approving starts the work and sends the deposit invoice.`);
    expect(texts(sheet({ status: "pending", one_time_as: "later" }), ".bc-sheet-notes > div")[0]).toBe(
      `${how} Approving starts the work.`,
    );
    // Nothing billed once is nothing to invoice.
    expect(texts(sheet({ status: "pending", total: 0 }), ".bc-sheet-notes > div")[0]).toBe(
      `${how} Approving starts the work.`,
    );
    expect(texts(sheet({ status: "expired" }), ".bc-sheet-notes > div")[0]).toMatch(/^Expired/);
    useBusinessStore().facts = null;
  });

  it("says only the ways Settings › Customer portal lets one waiting be answered", () => {
    const store = useBusinessStore();
    const noted = (portal: Partial<Portal>, email = "billing@fjord.example"): string | undefined => {
      store.facts = {
        name: "Fjord Works",
        email,
        phone: "",
        version: "1.0.0",
        site: "billing.fjord.example",
        time_zone: "",
        brand: null,
        portal: { ...firstStart, ...portal },
        notice: "",
        can_pay: false,
      };
      const pending = { ...quote, status: "pending", one_time_as: "later" } as const;
      const props = {
        quote: pending,
        business: { ...choices.business, email },
        customer: harbor,
        language: "en",
        showRates: false,
      };
      return texts(mount(QuoteSheet, { props }), ".bc-sheet-notes > div")[0];
    };
    expect(noted({ approve: false })).toBe(
      "ApprovingApprove or decline online with the link in your email. Approving starts the work.",
    );
    expect(noted({ approve_from_link: false })).toBe(
      "ApprovingApprove or decline online in your account at billing.fjord.example. Approving starts the work.",
    );
    expect(noted({ approve: false, approve_from_link: false })).toBe(
      "ApprovingTo approve or decline, write to billing@fjord.example. Approving starts the work.",
    );
    expect(noted({ approve: false, approve_from_link: false }, "")).toBe("ApprovingApproving starts the work.");
    store.facts = null;
  });

  it("says when one was declined, and where to ask for a new one, before whom to ask", () => {
    const no = { by: "Dr. Ian Murray", given_on: "2026-11-19" };
    expect(texts(sheet({ status: "declined", decision: no }), ".bc-sheet-notes > div")).toEqual([
      "DeclinedOn November 19, 2026. Ask at billing@fjordworks.example for a new quote.",
      "Questionsbilling@fjordworks.example · (802) 555-0140",
    ]);
    // One declined before answers were kept says nothing of when.
    expect(texts(sheet({ status: "declined", decision: null }), ".bc-sheet-notes > div")).toEqual([
      "Questionsbilling@fjordworks.example · (802) 555-0140",
    ]);
  });

  it("is stamped with where it stands once sent, in the kit's colour where it has one, unless the page says not", () => {
    const stamps = (more: Partial<SheetQuote>, unstamped = false) =>
      mount(QuoteSheet, {
        props: {
          quote: { ...quote, ...more },
          business: choices.business,
          customer: harbor,
          language: "en",
          showRates: false,
          unstamped,
        },
      })
        .findAll(".bc-sheet-parties .bc-stamp")
        .map((e) => [e.text(), e.attributes("data-status")]);
    expect(stamps({})).toEqual([]);
    expect(stamps({ status: "pending" })).toEqual([["Pending", "pending"]]);
    expect(stamps({ status: "expired" })).toEqual([["Expired", undefined]]);
    expect(stamps({ status: "pending" }, true)).toEqual([]);
  });
});

// A quote heads with the logo it was sent with, as an invoice does, and says at its foot it is powered by BillCycle
// once that is the business's own.
describe("the logo a quote heads with", () => {
  const drawn = (logo: string) =>
    mount(QuoteSheet, {
      props: { quote, business: { ...choices.business, logo }, customer: harbor, language: "en", showRates: false },
    });

  it("is BillCycle's while it was sent with none", () => {
    const w = drawn("");
    expect(w.find(".bc-sheet-from .bc-logo").exists()).toBe(true);
    expect(w.find(".bc-sheet-logo").exists()).toBe(false);
    expect(w.find(".bc-sheet-foot .bc-logo").exists()).toBe(false);
  });

  it("is the business's own, with Powered by BillCycle at the foot", () => {
    const w = drawn("/brand/logo-6c1f0e.png");
    expect(w.find(".bc-sheet-from .bc-logo").exists()).toBe(false);
    expect(w.get(".bc-sheet-from .bc-sheet-logo img").attributes("src")).toBe("/brand/logo-6c1f0e.png");
    expect(w.get(".bc-sheet-foot > a > .bc-logo").attributes("title")).toBe("Powered by BillCycle");
  });
});
