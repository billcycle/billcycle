// SPDX-License-Identifier: Apache-2.0
import { describe, expect, it } from "vitest";
import { createApp, defineComponent, h } from "vue";

import { usePaymentWords } from "@/features/payments/composables/usePaymentWords";
import { i18n } from "@/i18n";

// The words, as a page that uses them has them.
function words(): ReturnType<typeof usePaymentWords> {
  let got: ReturnType<typeof usePaymentWords> | null = null;
  const app = createApp(
    defineComponent({
      setup() {
        got = usePaymentWords();
        return () => h("div");
      },
    }),
  );
  app.use(i18n);
  app.mount(document.createElement("div"));
  return got!;
}

describe("a payment's facts in words", () => {
  it("say where it stands, and a status they have no word for yet by its name", () => {
    const w = words();
    expect(w.status("succeeded")).toBe("Succeeded");
    expect(w.status("pending")).toBe("Pending");
    expect(w.status("failed")).toBe("Failed");
    expect(w.status("refunded")).toBe("Refunded");
    expect(w.status("part_refunded")).toBe("Part refunded");
    expect(w.status("disputed")).toBe("Disputed");
    expect(w.status("written_off")).toBe("written_off");
  });

  it("badge one that succeeded in green, one pending in the kit's own stamp, one failed or disputed in red, and the rest muted", () => {
    const w = words();
    expect(w.badge("succeeded")).toEqual({ tone: "ok" });
    expect(w.badge("pending")).toEqual({ status: "pending" });
    expect(w.badge("failed")).toEqual({ tone: "danger" });
    expect(w.badge("disputed")).toEqual({ tone: "danger" });
    expect(w.badge("refunded")).toEqual({});
    expect(w.badge("part_refunded")).toEqual({});
  });

  it("name each way a payment comes, and one they do not know by its name", () => {
    const w = words();
    expect(w.methodName("check")).toBe("Check");
    expect(w.methodName("transfer")).toBe("Bank transfer");
    expect(w.methodName("cash")).toBe("Cash");
    expect(w.methodName("other")).toBe("Other");
    expect(w.methodName("card")).toBe("Card");
    expect(w.methodName("bank_account")).toBe("Bank account");
    expect(w.methodName("barter")).toBe("barter");
  });

  it("name a card by its brand and last four digits, a brand they do not know as the provider gives it", () => {
    const w = words();
    expect(w.card("visa", "4242")).toBe("Visa ••4242");
    expect(w.card("amex", "0005")).toBe("American Express ••0005");
    expect(w.card("cartes_bancaires", "1001")).toBe("cartes_bancaires ••1001");
    expect(w.card("", "4242")).toBe("Card ••4242");
    expect(w.card("visa", "")).toBe("Visa");
    expect(w.card("", "")).toBe("Card");
  });

  it("say how it came as a list names it: a check by its number, and some other way by what staff wrote with it", () => {
    const w = words();
    expect(w.method("check", "3134")).toBe("Check 3134");
    // A reference that says it was a check already is said as it is, rather than as "Check Check 3134".
    expect(w.method("check", "Check 3134")).toBe("Check 3134");
    expect(w.method("check", "check no. 3134")).toBe("check no. 3134");
    expect(w.method("check", "")).toBe("Check");
    // A transfer and cash are said by the way's name: what staff wrote has a row of its own where there is room.
    expect(w.method("transfer", "Wire 88213")).toBe("Bank transfer");
    expect(w.method("cash", "Front desk")).toBe("Cash");
    expect(w.method("other", "Venmo @kestrel")).toBe("Venmo @kestrel");
    expect(w.method("other", "")).toBe("Other");
    expect(w.method("barter", "4242")).toBe("barter");
  });

  it("say how a payment came by its card when it was paid online with one, and any other way as a list names it", () => {
    const w = words();
    expect(w.how({ method: "card", reference: "", card: "visa", last4: "4242" })).toBe("Visa ••4242");
    expect(w.how({ method: "card", reference: "", card: "", last4: "4242" })).toBe("Card ••4242");
    expect(w.how({ method: "card", reference: "" })).toBe("Card");
    // A card is said only of a payment that came by one.
    expect(w.how({ method: "check", reference: "3134", card: "visa", last4: "4242" })).toBe("Check 3134");
    expect(w.how({ method: "check", reference: "3134" })).toBe("Check 3134");
  });

  it("say how a payment came by its bank when it came from a bank account, as the drawing names one", () => {
    const w = words();
    expect(w.how({ method: "bank_account", reference: "", bank: "Ledyard Bank", last4: "3307" })).toBe(
      "Ledyard Bank ••3307",
    );
    expect(w.how({ method: "bank_account", reference: "", bank: "", last4: "6789" })).toBe("Bank account ••6789");
    expect(w.how({ method: "bank_account", reference: "", bank: "TEST BANK" })).toBe("TEST BANK");
    expect(w.how({ method: "bank_account", reference: "" })).toBe("Bank account");
    // A bank is said only of a payment that came from one.
    expect(w.how({ method: "card", reference: "", bank: "Ledyard Bank", last4: "4242" })).toBe("Card ••4242");
    expect(w.bank("Mascoma Bank", "")).toBe("Mascoma Bank");
  });

  it("mark a card by its brand's short word, one of another brand as a card, and any other way by its icon", () => {
    const w = words();
    expect(w.mark({ method: "card", reference: "", card: "amex", last4: "0005" })).toEqual({ text: "AMEX" });
    expect(w.mark({ method: "card", reference: "", card: "discover", last4: "1117" })).toEqual({ text: "DISC" });
    expect(w.mark({ method: "card", reference: "", card: "jcb", last4: "0505" })).toEqual({ text: "CARD" });
    expect(w.mark({ method: "card", reference: "", last4: "0505" })).toEqual({ text: "CARD" });
    expect(w.mark({ method: "card", reference: "" })).toEqual({ icon: "credit-card" });
    expect(w.mark({ method: "transfer", reference: "", card: "visa", last4: "4242" })).toEqual({
      icon: "arrow-left-right",
    });
  });

  it("give each way its mark, and a way they do not know the mark of money", () => {
    const w = words();
    expect(w.icon("check")).toBe("envelope-paper");
    expect(w.icon("transfer")).toBe("arrow-left-right");
    expect(w.icon("cash")).toBe("cash");
    expect(w.icon("other")).toBe("three-dots");
    expect(w.icon("card")).toBe("credit-card");
    expect(w.icon("bank_account")).toBe("bank");
    expect(w.icon("barter")).toBe("cash-coin");
  });

  it("say amounts in the payment's currency, to the places it has", () => {
    const w = words();
    expect(w.amount(115_625, "USD")).toBe("$1,156.25");
    expect(w.amount(30_000, "CAD")).toBe("CA$300.00");
    expect(w.amount(5000, "JPY")).toBe("¥5,000");
    expect(w.amount(0, "USD")).toBe("$0.00");
  });
});
