// SPDX-License-Identifier: Apache-2.0
import { describe, expect, it } from "vitest";
import { createApp, defineComponent, h } from "vue";

import type { Tax } from "@/features/invoices/api";
import { useInvoiceWords } from "@/features/invoices/composables/useInvoiceWords";
import { i18n } from "@/i18n";

// The words, as a page that uses them has them.
function words(): ReturnType<typeof useInvoiceWords> {
  let got: ReturnType<typeof useInvoiceWords> | null = null;
  const app = createApp(
    defineComponent({
      setup() {
        got = useInvoiceWords();
        return () => h("div");
      },
    }),
  );
  app.use(i18n);
  app.mount(document.createElement("div"));
  return got!;
}

const tax = (more: Partial<Tax>): Tax => ({
  kind: "state",
  region: "VT",
  town: "",
  name: "",
  rate: "6",
  base: 100_000,
  amount: 6000,
  registration: "",
  ...more,
});

describe("an invoice's facts in words", () => {
  it("say where it stands, and a status they have no word for yet by its name", () => {
    const w = words();
    expect(w.status("draft")).toBe("Draft");
    expect(w.status("sent")).toBe("sent");
  });

  it("say the terms as a word and as the sentence an invoice prints", () => {
    const w = words();
    expect(w.terms(15)).toBe("Net 15");
    expect(w.terms(0)).toBe("Due on receipt");
    expect(w.termsWords(15)).toBe("Payment is due within 15 days.");
    expect(w.termsWords(1)).toBe("Payment is due within 1 day.");
    expect(w.termsWords(0)).toBe("Payment is due on receipt.");
  });

  it("name a tax by its rate, and add up the rates a taxable line pays", () => {
    const w = words();
    expect(w.taxName(tax({}))).toBe("Vermont sales tax 6%");
    expect(w.taxName(tax({ kind: "local", town: "Burlington", rate: "1" }))).toBe("Burlington local tax 1%");
    expect(w.rate([tax({}), tax({ kind: "local", town: "Burlington", rate: "1" })])).toBe("7%");
    expect(w.rate([tax({ rate: "5.5" }), tax({ rate: "0.125" })])).toBe("5.625%");
    expect(w.rate([])).toBe("0%");
  });

  it("say the business's own number, and what it collects each tax under, one that is both once", () => {
    const w = words();
    const gst = tax({ kind: "place", region: "CA-QC", name: "GST", registration: "123456789 RT0001" });
    const qst = tax({ kind: "place", region: "CA-QC", name: "QST", registration: "1234567890 TQ0001" });
    const both = ["GST number 123456789 RT0001", "QST number 1234567890 TQ0001"];
    expect(w.taxNumbers("12-3456789", [gst, qst])).toEqual(["Tax ID 12-3456789", ...both]);
    expect(w.taxNumbers("123456789rt0001", [gst, qst])).toEqual(both);
    // A tax on nothing is not printed, nor is its number; a state's has none to print.
    expect(w.taxNumbers("12-3456789", [{ ...gst, base: 0 }, tax({})])).toEqual(["Tax ID 12-3456789"]);
    expect(w.taxNumbers("", [tax({})])).toEqual([]);
    expect([w.taxLabel("US"), w.taxLabel("NO")]).toEqual(["Sales tax", "Tax"]);
  });

  it("say the customer's number by the tax they account for themselves, and that they do", () => {
    const w = words();
    const vat = tax({ kind: "reverse", region: "FR", name: "VAT", rate: "0", registration: "DE123456789" });
    expect(w.taxName(vat)).toBe("VAT reverse charge");
    expect(w.taxNumbers("", [vat])).toEqual(["VAT number DE123456789"]);
    expect(w.customerNumber("FR12345678901", [tax({}), vat])).toBe("VAT number FR12345678901");
    expect(w.reverseNote([tax({}), vat])).toBe("The customer accounts for the VAT, so none is charged.");
    // Not on a document with nothing taxable, nor one that charges its taxes, nor by a number they do not have.
    for (const taxes of [[{ ...vat, base: 0 }], [tax({})]]) {
      expect(w.customerNumber("FR12345678901", taxes)).toBe("");
      expect(w.reverseNote(taxes)).toBe("");
    }
    expect(w.customerNumber("", [vat])).toBe("");
  });

  it("say why there is no tax, naming the customer's place where the reason does", () => {
    const w = words();
    const maine = { country: "US", region: "ME" };
    expect(w.noTax("no_customer", maine)).toBe("From the customer’s address");
    expect(w.noTax("exempt", maine)).toBe("Exempt");
    expect(w.noTax("not_registered", maine)).toBe("None: not registered in Maine");
    expect(w.noTax("no_place", { country: "", region: "" })).toBe("None until the address says where they are");
    expect(w.noTax("", maine)).toBe("");
  });

  it("write a day as the business writes dates, and one they cannot read as it is", () => {
    const w = words();
    expect(w.day("2026-12-07", "month_day_year")).toBe("Dec 7, 2026");
    expect(w.day("2026-12-07", "day_month_year")).toBe("7 Dec 2026");
    expect(w.day("2026-12-07", "iso")).toBe("2026-12-07");
    expect(w.day("", "month_day_year")).toBe("");
  });

  it("say amounts in the invoice's currency, and quantities to the places they need", () => {
    const w = words();
    expect(w.amount(115_625, "USD")).toBe("$1,156.25");
    expect(w.amount(-11_200, "USD")).toBe("−$112.00");
    expect(w.quantity(9250)).toBe("9.25");
    expect(w.quantity(1_250_000)).toBe("1,250");
  });
});
