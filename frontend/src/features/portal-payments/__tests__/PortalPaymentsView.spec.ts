// SPDX-License-Identifier: Apache-2.0
import { flushPromises, mount, type VueWrapper } from "@vue/test-utils";
import { afterEach, beforeEach, describe, expect, it, vi } from "vitest";
import { createMemoryHistory, createRouter } from "vue-router";

import { answer, asked, sent, type Answers } from "@/__tests__/answer";
import { dana, jamie, offered, owing, viewed } from "@/__tests__/portal";
import { json } from "@/__tests__/staff";
import type { Paying, TheirCredit, TheirPayment } from "@/features/portal-payments/api";
import PortalPaymentsView from "@/features/portal-payments/PortalPaymentsView.vue";
import { firstStart, useBusinessStore } from "@/stores/business";
import { usePortalAccountStore, type AutopayGlance } from "@/stores/portalAccount";
import { usePortalSessionStore } from "@/stores/portalSession";
import { useToastsStore } from "@/stores/toasts";

const fetchMock = vi.fn<typeof fetch>();
const openMock = vi.fn();
let wrapper: VueWrapper | null = null;
beforeEach(() => {
  vi.stubGlobal("fetch", fetchMock);
  vi.stubGlobal("open", openMock);
});
afterEach(() => {
  wrapper?.unmount();
  wrapper = null;
  fetchMock.mockReset();
  openMock.mockReset();
  vi.unstubAllGlobals();
});

// What Harbor & Pine Dental paid, the newest first: a check that paid two invoices, a transfer, and a payment made
// online with its card fee on top, which went to one invoice.
const check: TheirPayment = {
  number: "PAY-2026-0412",
  receipt: "RCT-2026-0412",
  received_on: "2026-12-03",
  method: "check",
  reference: "2901",
  card: "",
  last4: "",
  amount: 150000,
  fee: 0,
  currency: "USD",
  by_hand: true,
  autopay: false,
  invoices: ["INV-2026-0401", "INV-2026-0406"],
};
const transfer: TheirPayment = {
  ...check,
  number: "PAY-2026-0398",
  receipt: "RCT-2026-0398",
  received_on: "2026-11-14",
  method: "transfer",
  reference: "",
  amount: 95000,
  invoices: ["INV-2026-0368"],
};
const online: TheirPayment = {
  ...check,
  number: "PAY-2025-0331",
  receipt: "RCT-2025-0331",
  received_on: "2025-12-01",
  method: "card",
  reference: "",
  card: "visa",
  last4: "4242",
  amount: 95000,
  fee: 2850,
  by_hand: false,
  invoices: ["INV-2025-0340"],
};
const harbor: Paying = {
  paid_this_year: [{ currency: "USD", amount: 245000 }],
  this_year: 2,
  autopay_this_year: 0,
  fees_this_year: [{ currency: "USD", amount: 0 }],
  payments: [check, transfer, online],
  credit: null,
};

// open shows Payments for Dana, the server answering as answers say and the page read as paying is, from a business
// called business.
async function open(paying: Paying = harbor, answers: Answers = {}, business = "Fjord Works"): Promise<VueWrapper> {
  useBusinessStore().facts = {
    name: business,
    email: "billing@fjord.example",
    phone: "",
    version: "1.0.0",
    site: "billing.fjord.example",
    time_zone: "",
    brand: null,
    portal: firstStart,
    notice: "",
    can_pay: false,
  };
  usePortalSessionStore().me = dana;
  answer(fetchMock, { "GET /portal/payments": paying, ...answers });
  const router = createRouter({
    history: createMemoryHistory(),
    routes: [
      { path: "/payments", name: "portal-payments", component: PortalPaymentsView },
      { path: "/payment-methods", name: "portal-methods", component: { template: "<p>page</p>" } },
    ],
  });
  await router.push("/payments");
  wrapper = mount(PortalPaymentsView, { global: { plugins: [router] } });
  await flushPromises();
  return wrapper;
}

// cells are each row's cells, by the parts the drawing gives them: a cell's own words, then each line under them.
const cells = (w: VueWrapper) =>
  w.findAll("tbody tr").map((tr) =>
    tr.findAll("td").map((td) => {
      const subs = td.findAll(".bc-cell-sub").map((s) => s.text());
      const own = subs.reduce((text, sub) => text.replace(sub, ""), td.text()).trim();
      return [own, ...subs];
    }),
  );

describe("Payments", () => {
  it("shows what Dana paid this year and every payment, the newest first, each with its receipt", async () => {
    const w = await open();
    expect(w.get("h1").text()).toBe("Payments");
    expect(w.get(".bc-head .bc-sub").text()).toBe("What you have paid, and the receipt for each.");
    const tile = w.get(".bc-kpi");
    expect(tile.get(".lbl").text()).toBe("Paid this year");
    expect(tile.find(".lbl .bi-cash-coin").exists()).toBe(true);
    expect(tile.get(".val").text()).toBe("$2,450.00");
    expect(tile.findAll(".sub").map((s) => s.text())).toEqual(["2 payments"]);
    expect(w.find(".bc-kpi a").exists()).toBe(false);

    expect(w.get(".card-header h2").text()).toBe("Payments");
    expect(w.get(".card-header .bc-sub").text()).toBe("Newest first, each with its receipt.");
    const statement = w.get(".card-header a");
    expect(statement.text()).toBe("Statement");
    expect(statement.attributes()).toMatchObject({ href: "/api/v1/portal/statement", target: "_blank" });

    expect(w.findAll("thead th").map((th) => th.text())).toEqual([
      "Date",
      "Receipt",
      "Paid with",
      "Amount",
      "Download",
    ]);
    expect(cells(w)).toEqual([
      [
        ["Dec 3, 2026"],
        ["RCT-2026-0412", "for INV-2026-0401, INV-2026-0406", "Dec 3, 2026"],
        ["Check 2901", "Recorded by Fjord Works"],
        ["$1,500.00"],
        ["Receipt RCT-2026-0412"],
      ],
      [
        ["Nov 14, 2026"],
        ["RCT-2026-0398", "for INV-2026-0368", "Nov 14, 2026"],
        ["Bank transfer", "Recorded by Fjord Works"],
        ["$950.00"],
        ["Receipt RCT-2026-0398"],
      ],
      [
        ["Dec 1, 2025"],
        ["RCT-2025-0331", "for INV-2025-0340", "Dec 1, 2025"],
        // The card's mark, for the eye, then its words.
        ["VISAVisa ••4242"],
        ["$978.50", "with $28.50 card fee"],
        ["Receipt RCT-2025-0331"],
      ],
    ]);
    // On a phone the invoices a payment paid wrap between numbers, each kept whole.
    expect(
      w
        .findAll("tbody tr")[0]!
        .findAll("td:nth-child(2) .bc-cell-sub .text-nowrap")
        .map((n) => n.text()),
    ).toEqual(["INV-2026-0401", "INV-2026-0406"]);
  });

  it("opens each receipt to read in a tab of its own, and saves it from the last column", async () => {
    const w = await open();
    const row = w.findAll("tbody tr")[0]!;
    expect(row.get("td:nth-child(2) a").attributes()).toMatchObject({
      href: "/api/v1/portal/payments/PAY-2026-0412/receipt",
      target: "_blank",
      rel: "noopener",
    });
    expect(row.get("td:last-child a").attributes("href")).toBe(
      "/api/v1/portal/payments/PAY-2026-0412/receipt?download=1",
    );
    expect(row.find("td:last-child a .bi-download").exists()).toBe(true);
  });

  it("opens a row's receipt from anywhere on the row, but leaves a click on a link in it to the link", async () => {
    const w = await open();
    const row = w.findAll("tbody tr")[1]!;
    // The test's document goes nowhere when a link is followed: the click is all that is tried here.
    row.element.addEventListener("click", (e) => e.preventDefault());
    await row.get("td:nth-child(3)").trigger("click");
    expect(openMock).toHaveBeenCalledExactlyOnceWith(
      "/api/v1/portal/payments/PAY-2026-0398/receipt",
      "_blank",
      "noopener",
    );
    await row.get("td:nth-child(2) a").trigger("click");
    await row.get("td:last-child a").trigger("click");
    expect(openMock).toHaveBeenCalledOnce();
  });

  it("puts what was paid in another currency on a line of its own under the figure", async () => {
    const w = await open({
      ...harbor,
      paid_this_year: [
        { currency: "USD", amount: 245000 },
        { currency: "EUR", amount: 30000 },
      ],
      this_year: 3,
    });
    expect(w.get(".bc-kpi .val").text()).toBe("$2,450.00");
    expect(w.findAll(".bc-kpi .sub").map((s) => s.text())).toEqual(["3 payments", "+ €300.00"]);
  });

  it("names a payment with PayPal, and PayPal's fee on top of it", async () => {
    const w = await open({
      ...harbor,
      payments: [{ ...online, method: "paypal", card: "", last4: "", amount: 233730, fee: 8181 }],
    });
    expect(w.find("tbody td:nth-child(3) .bi-paypal").exists()).toBe(true);
    expect(cells(w)[0]!.slice(2, 4)).toEqual([["PayPal"], ["$2,419.11", "with $81.81 PayPal fee"]]);
  });

  it("counts one payment as one", async () => {
    const w = await open({ ...harbor, this_year: 1 });
    expect(w.get(".bc-kpi .sub").text()).toBe("1 payment");
  });

  it("says nothing of who recorded a payment when the business has no name yet", async () => {
    const w = await open(harbor, {}, "");
    expect(w.findAll("tbody td:nth-child(3) .bc-cell-sub")).toHaveLength(0);
  });

  it("says a customer who has paid nothing yet will see their payments here", async () => {
    const w = await open({
      paid_this_year: [{ currency: "USD", amount: 0 }],
      this_year: 0,
      autopay_this_year: 0,
      fees_this_year: [{ currency: "USD", amount: 0 }],
      payments: [],
      credit: null,
    });
    expect(w.get(".bc-kpi .val").text()).toBe("$0.00");
    expect(w.get(".bc-kpi .sub").text()).toBe("0 payments");
    expect(w.findAll("tbody tr").map((tr) => tr.text())).toEqual([
      "No payments yet. Each one you make shows here, with its receipt.",
    ]);
  });

  it("says when the payments cannot be read, and reads them again on asking", async () => {
    const w = await open(harbor, {
      "GET /portal/payments": () => json({ error: "internal error", code: "internal_error" }, 500),
    });
    expect(w.get(".alert-danger").text()).toContain("Something went wrong on the server. Try again in a moment.");
    expect(w.find(".card").exists()).toBe(false);
    answer(fetchMock, { "GET /portal/payments": harbor });
    await w.get(".alert-danger button").trigger("click");
    await flushPromises();
    expect(w.find(".alert-danger").exists()).toBe(false);
    expect(w.findAll("tbody tr")).toHaveLength(3);
  });

  it("has no figure while the server has given none", async () => {
    const w = await open({ ...harbor, paid_this_year: [] });
    expect(w.get(".bc-kpi .val").text()).toBe("");
  });
});

// Dana's autopay, on with the Visa, and two card payments it made this year, each with its 3% fee.
const visa = { method: "card", brand: "visa", bank: "", last4: "4242" };
const autopayOn: AutopayGlance = {
  status: "on",
  method: visa,
  charge_on: "issued",
  card_fee: { percent: 3, fixed: 0 },
  paypal_fee: { percent: 0, fixed: 0 },
};
const byAutopay: TheirPayment = {
  ...check,
  number: "PAY-2026-0431",
  receipt: "RCT-2026-0431",
  received_on: "2026-12-01",
  method: "card",
  reference: "",
  card: "visa",
  last4: "4242",
  amount: 95000,
  fee: 2850,
  by_hand: false,
  autopay: true,
  invoices: ["INV-2026-0430"],
};
const autopaid: Paying = {
  ...harbor,
  paid_this_year: [{ currency: "USD", amount: 343850 }],
  this_year: 3,
  autopay_this_year: 1,
  fees_this_year: [{ currency: "USD", amount: 2850 }],
  payments: [byAutopay, check, transfer],
};
// tiles are the figures over the payments, each by its label, figure, icon and lines under it.
const tiles = (w: VueWrapper) =>
  w
    .findAll(".bc-kpi")
    .map((k) => [
      k.get(".lbl").text(),
      k.get(".val").text(),
      k.get(".lbl .bi").classes().at(-1),
      ...k.findAll(".sub").map((s) => s.text()),
    ]);

describe("Payments and autopay", () => {
  it("counts the payments autopay made this year, with the card it charges, and what card fees came to", async () => {
    usePortalAccountStore().autopay = autopayOn;
    usePortalAccountStore().offer = { ...offered, methods: ["card", "bank_account"] };
    const w = await open(autopaid);
    expect(tiles(w)).toEqual([
      ["Paid this year", "$3,438.50", "bi-cash-coin", "3 payments"],
      ["By autopay", "1 of 3", "bi-arrow-repeat", "Visa ••4242"],
      ["Card fees", "$28.50", "bi-credit-card", "A bank account has none"],
    ]);
    // Each tile is a third of the row from a wide screen, as drawn.
    expect(w.findAll(".row > div").map((d) => d.classes())).toEqual(
      Array.from({ length: 3 }, () => ["col-sm-6", "col-lg-4"]),
    );
    expect(w.get(".bc-kpi .sub a").attributes("href")).toBe("/payment-methods?add=bank");
    // The payment autopay made says so under how it came.
    expect(cells(w)[0]![2]).toEqual(["VISAVisa ••4242", "Autopay"]);

    // A person whose role does not keep the payment methods is told the same, with no way there.
    usePortalSessionStore().me = jamie;
    await flushPromises();
    expect(tiles(w)[2]).toEqual(["Card fees", "$28.50", "bi-credit-card", "A bank account has none"]);
    expect(w.find(".bc-kpi .sub a").exists()).toBe(false);
  });

  it("names a bank account or PayPal where autopay charges one, and that autopay is paused or off", async () => {
    const cases: [AutopayGlance | null, Paying, string[] | null][] = [
      [
        { ...autopayOn, method: { method: "bank_account", brand: "", bank: "Ledyard Bank", last4: "3307" } },
        autopaid,
        ["By autopay", "1 of 3", "bi-arrow-repeat", "Ledyard Bank ••3307"],
      ],
      [
        { ...autopayOn, method: { method: "paypal", brand: "", bank: "", last4: "" } },
        autopaid,
        ["By autopay", "1 of 3", "bi-arrow-repeat", "PayPal"],
      ],
      [
        { ...autopayOn, status: "paused", method: null },
        harbor,
        ["By autopay", "0 of 2", "bi-arrow-repeat", "Autopay paused"],
      ],
      [
        { ...autopayOn, status: "off", method: null },
        autopaid,
        ["By autopay", "1 of 3", "bi-arrow-repeat", "Autopay is off"],
      ],
      [null, autopaid, ["By autopay", "1 of 3", "bi-arrow-repeat", "Autopay is off"]],
      // Autopay has had no part in a year whose payments were all made otherwise, while it is off.
      [{ ...autopayOn, status: "off", method: null }, harbor, null],
      [null, harbor, null],
    ];
    for (const [autopay, paying, tile] of cases) {
      usePortalAccountStore().autopay = autopay;
      const w = await open(paying);
      expect(tiles(w).find(([label]) => label === "By autopay") ?? null).toEqual(tile);
      w.unmount();
      wrapper = null;
    }
  });

  it("has no Card fees while none were paid this year, and no link to a bank account that cannot be added", async () => {
    // Fees in another currency only: the customer's own figure is nothing, with the other on a line of its own.
    usePortalAccountStore().autopay = autopayOn;
    let w = await open({
      ...autopaid,
      fees_this_year: [
        { currency: "USD", amount: 0 },
        { currency: "EUR", amount: 900 },
      ],
    });
    // A card alone is offered: there is no bank account to add.
    expect(tiles(w).at(-1)).toEqual(["Card fees", "$0.00", "bi-credit-card", "+ €9.00"]);
    w.unmount();
    // Autopay charges a bank account already: there is no other to add.
    usePortalAccountStore().autopay = {
      ...autopayOn,
      method: { method: "bank_account", brand: "", bank: "Ledyard Bank", last4: "3307" },
    };
    usePortalAccountStore().offer = { ...offered, methods: ["card", "bank_account"] };
    w = await open(autopaid);
    expect(tiles(w).at(-1)).toEqual(["Card fees", "$28.50", "bi-credit-card"]);
    expect(w.find(".bc-kpi a").exists()).toBe(false);
    w.unmount();
    w = await open({ ...autopaid, fees_this_year: [{ currency: "USD", amount: 0 }] });
    expect(tiles(w).map(([label]) => label)).toEqual(["Paid this year", "By autopay"]);
    w.unmount();
    w = await open({ ...autopaid, fees_this_year: [] });
    expect(tiles(w).map(([label]) => label)).toEqual(["Paid this year", "By autopay"]);
  });

  it("says nothing of a bank account having no fee once a card costs none, as when the customer's fees are waived", async () => {
    usePortalAccountStore().autopay = autopayOn;
    usePortalAccountStore().offer = {
      ...offered,
      methods: ["card", "bank_account"],
      card_fee: { percent: 0, fixed: 0 },
    };
    const w = await open(autopaid);
    // What they paid in card fees this year before is still what it was.
    expect(tiles(w).at(-1)).toEqual(["Card fees", "$28.50", "bi-credit-card"]);
    expect(w.find(".bc-kpi a").exists()).toBe(false);
  });
});

// credit is Harbor & Pine Dental's account credit, as the drawing has Summit Peak HOA's: $150.00, left over from the
// check of Dec 2, which would pay INV-2026-0432, due Dec 16, in full and leave $30.00.
const credit: TheirCredit = {
  amount: 15000,
  currency: "USD",
  from: [{ receipt: "RCT-2026-0412", received_on: "2026-12-02", credit_note: "", issued_on: "", reason: "" }],
  use_on: { number: "INV-2026-0432", due_on: "2026-12-16", payable: 12000 },
};
// note is the drawing's credit note, CN-2026-0007, which gave Summit Peak HOA their credit.
const note = {
  receipt: "",
  received_on: "",
  credit_note: "CN-2026-0007",
  issued_on: "2026-12-02",
  reason: "Community website down Nov 12–14",
};
const withCredit = (more: Partial<TheirCredit> = {}): Paying => ({ ...harbor, credit: { ...credit, ...more } });

const card = (w: VueWrapper) => w.get(".vstack > .card");
const toasts = () => useToastsStore().items.map((t) => [t.kind, t.message]);
const USE = "POST /portal/payments/credit";

describe("account credit", () => {
  it("shows Dana's credit above the payments: how much, where it came from, and what using it would do", async () => {
    const w = await open(withCredit());
    // The figure over the payments stays first, as it is on every page; the Credit card comes before the list.
    expect(w.find(".bc-kpi").exists()).toBe(true);
    expect(w.findAll(".vstack > .card h2").map((h) => h.text())).toEqual(["Credit", "Payments"]);
    expect(card(w).get(".col-md-5 .bc-label").text()).toBe("Account credit");
    expect(card(w).get(".col-md-5 .bc-figure-plain").text()).toBe("$150.00");
    expect(card(w).get(".col-md-5 p").text()).toBe("Left over from your payment RCT-2026-0412, December 2, 2026.");
    expect(card(w).get(".col-md-7 p").text()).toBe(
      "Use it on INV-2026-0432, due December 16, 2026: $120.00 of it pays that in full, and $30.00 stays for a later " +
        "invoice. Or keep it all for later.",
    );
    const button = card(w).get(".col-md-7 button");
    expect(button.text()).toBe("Use it on INV-2026-0432");
    expect(button.classes()).toContain("btn-primary");
    expect(button.attributes("disabled")).toBeUndefined();
  });

  it("says credit pays an invoice in full exactly, or what part of one it pays", async () => {
    for (const [payable, says] of [
      [15000, "Use it on INV-2026-0432, due December 16, 2026: it pays that in full. Or keep it for later."],
      [
        20000,
        "Use it on INV-2026-0432, due December 16, 2026: it pays $150.00 of the $200.00 owed. Or keep it for later.",
      ],
    ] as const) {
      const w = await open(withCredit({ use_on: { ...credit.use_on!, payable } }));
      expect(card(w).get(".col-md-7 p").text()).toBe(says);
      w.unmount();
    }
    wrapper = null;
  });

  it("names each payment the credit was left over from when there are several", async () => {
    const w = await open(
      withCredit({
        from: [
          { receipt: "RCT-2026-0398", received_on: "2026-11-14", credit_note: "", issued_on: "", reason: "" },
          { receipt: "RCT-2026-0412", received_on: "2026-12-02", credit_note: "", issued_on: "", reason: "" },
        ],
      }),
    );
    expect(card(w).get(".col-md-5 p").text()).toBe("Left over from your payments RCT-2026-0398 and RCT-2026-0412.");
    // Only a credit note has a PDF to open.
    expect(card(w).find(".col-md-7 a").exists()).toBe(false);
  });

  it("names the credit note that gave the credit, as drawn, and opens its PDF", async () => {
    const w = await open(withCredit({ from: [note] }));
    expect(card(w).get(".col-md-5 p").text()).toBe(
      "From credit note CN-2026-0007, December 2, 2026: Community website down Nov 12–14.",
    );
    const pdf = card(w).get(".col-md-7 a");
    expect(pdf.text()).toBe("Credit note");
    expect(pdf.attributes("href")).toBe("/api/v1/portal/credit-notes/CN-2026-0007/pdf");
    expect(pdf.attributes("target")).toBe("_blank");
    expect(pdf.classes()).toContain("btn-outline-secondary");
    expect(pdf.find(".bi-file-earmark-pdf").exists()).toBe(true);
    // After Use it, as drawn.
    expect(
      card(w)
        .findAll(".col-md-7 .d-flex > *")
        .map((b) => b.text()),
    ).toEqual(["Use it on INV-2026-0432", "Credit note"]);
  });

  it("names each credit note among several by its number, and offers each one's PDF with no invoice to use it on", async () => {
    const w = await open(
      withCredit({
        use_on: null,
        from: [
          credit.from[0]!,
          { ...note, reason: "Community website down Nov 12–14." },
          { ...note, credit_note: "CN-2026-0009" },
        ],
      }),
    );
    expect(card(w).get(".col-md-5 p").text()).toBe(
      "From RCT-2026-0412, credit note CN-2026-0007, and credit note CN-2026-0009.",
    );
    expect(card(w).get(".col-md-7 p").text()).toBe("It comes off your next invoice on its own.");
    expect(card(w).get(".col-md-7 p").classes()).toContain("mb-3");
    expect(card(w).find("button").exists()).toBe(false);
    expect(
      card(w)
        .findAll(".col-md-7 a")
        .map((a) => [a.text(), a.attributes("href")]),
    ).toEqual([
      ["Credit note CN-2026-0007", "/api/v1/portal/credit-notes/CN-2026-0007/pdf"],
      ["Credit note CN-2026-0009", "/api/v1/portal/credit-notes/CN-2026-0009/pdf"],
    ]);
    w.unmount();
    // A reason that ends its own sentence is not ended twice.
    const one = await open(withCredit({ from: [{ ...note, reason: "Community website down Nov 12–14." }] }));
    expect(card(one).get(".col-md-5 p").text()).toBe(
      "From credit note CN-2026-0007, December 2, 2026: Community website down Nov 12–14.",
    );
  });

  it("says credit no invoice can take now comes off the next one, and offers nothing to use it on", async () => {
    const w = await open(withCredit({ use_on: null }));
    expect(card(w).get(".col-md-7 p").text()).toBe("It comes off your next invoice on its own.");
    expect(card(w).get(".col-md-7 p").classes()).toContain("mb-0");
    expect(card(w).find("button").exists()).toBe(false);
  });

  it("uses the credit on the invoice, says it paid that in full, and reads the page and the account card again", async () => {
    const w = await open(withCredit(), {
      [USE]: { number: "INV-2026-0432", used: 12000, balance: 0, currency: "USD" },
      "GET /portal/overview": owing,
      "GET /portal/pay": () => json({ error: "not ready", code: "conflict" }, 409),
    });
    answer(fetchMock, {
      [USE]: { number: "INV-2026-0432", used: 12000, balance: 0, currency: "USD" },
      "GET /portal/payments": withCredit({ amount: 3000, use_on: null }),
      "GET /portal/overview": owing,
      "GET /portal/pay": () => json({ error: "not ready", code: "conflict" }, 409),
    });
    await card(w).get("button").trigger("click");
    await flushPromises();
    expect(sent(fetchMock, USE)).toEqual({ invoice: "INV-2026-0432" });
    expect(toasts()).toEqual([["success", "INV-2026-0432 is paid in full from your account credit."]]);
    expect(asked(fetchMock).slice(1).sort()).toEqual([
      "GET /portal/overview",
      "GET /portal/pay",
      "GET /portal/payments",
      USE,
    ]);
    expect(usePortalAccountStore().overview).toEqual(owing);
    expect(card(w).get(".bc-figure-plain").text()).toBe("$30.00");
    expect(card(w).find("button").exists()).toBe(false);
  });

  it("says how much of the credit went to an invoice it paid part of", async () => {
    const w = await open(withCredit({ use_on: { ...credit.use_on!, payable: 20000 } }), {
      [USE]: { number: "INV-2026-0432", used: 15000, balance: 5000, currency: "USD" },
      "GET /portal/overview": owing,
      "GET /portal/pay": () => json({ error: "not ready", code: "conflict" }, 409),
    });
    await card(w).get("button").trigger("click");
    await flushPromises();
    expect(toasts()).toEqual([["success", "$150.00 of your account credit went to INV-2026-0432."]]);
  });

  it("says why credit could not be used, and reads the page again, as what it showed may have changed", async () => {
    const w = await open(withCredit(), {
      [USE]: () =>
        json({ error: "INV-2026-0432 is paid, so your credit stays for a later invoice.", code: "conflict" }, 409),
      "GET /portal/overview": owing,
      "GET /portal/pay": () => json({ error: "not ready", code: "conflict" }, 409),
    });
    await card(w).get("button").trigger("click");
    await flushPromises();
    expect(toasts()).toEqual([["danger", "INV-2026-0432 is paid, so your credit stays for a later invoice."]]);
    expect(asked(fetchMock).filter((a) => a === "GET /portal/payments")).toHaveLength(2);
  });

  it("uses it once, however often the button is pressed while it does", async () => {
    let answerUse: (r: Response) => void = () => {};
    const w = await open(withCredit(), {
      [USE]: () => new Promise<Response>((done) => (answerUse = done)) as unknown as Response,
      "GET /portal/overview": owing,
      "GET /portal/pay": () => json({ error: "not ready", code: "conflict" }, 409),
    });
    const button = card(w).get("button");
    void button.trigger("click");
    await button.trigger("click");
    expect(button.attributes("disabled")).toBeDefined();
    await button.trigger("click");
    answerUse(json({ number: "INV-2026-0432", used: 12000, balance: 0, currency: "USD" }));
    await flushPromises();
    expect(asked(fetchMock).filter((a) => a === USE)).toHaveLength(1);
  });

  it("leaves the button off for staff viewing the portal as Dana, as the server would refuse it", async () => {
    const w = await open(withCredit());
    usePortalSessionStore().me = viewed;
    await flushPromises();
    const button = card(w).get("button");
    expect(button.attributes("disabled")).toBeDefined();
    await button.trigger("click");
    expect(asked(fetchMock)).toEqual(["GET /portal/payments"]);
  });
});
