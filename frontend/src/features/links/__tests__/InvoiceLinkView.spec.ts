// SPDX-License-Identifier: Apache-2.0
import { flushPromises, mount, type VueWrapper } from "@vue/test-utils";
import { afterEach, beforeEach, describe, expect, it, vi } from "vitest";
import { createMemoryHistory, createRouter, type Router } from "vue-router";

import { answer, asked, sent, type Answers } from "@/__tests__/answer";
import { json } from "@/__tests__/staff";
import { openedInvoice } from "@/features/invoices/__tests__/invoices";
import type { LinkPaid, LinkPay, Linked } from "@/features/links/api";
import InvoiceLinkView from "@/features/links/InvoiceLinkView.vue";
import { firstStart, useBusinessStore } from "@/stores/business";
import { useTitleStore } from "@/stores/title";

const fetchMock = vi.fn<typeof fetch>();
beforeEach(() => vi.stubGlobal("fetch", fetchMock));
let wrapper: VueWrapper | null = null;
afterEach(() => {
  wrapper?.unmount();
  wrapper = null;
  fetchMock.mockReset();
  vi.unstubAllGlobals();
  vi.useRealTimers();
});

const LINK = "/links/4-Hq2Lk7";

// linked is the invoice as its link opens it: due, nothing paid of it yet, and nothing to pay online.
const linked = (more: Partial<Linked> = {}): Linked => ({
  ...openedInvoice(),
  payments: [],
  pay: null,
  sign_in_to_pay: false,
  ...more,
});
// offer is what it can be paid online: all of it, by card with a 3% fee.
const offer: LinkPay = {
  provider: "dev",
  publishable_key: "",
  currency: "USD",
  owed: 103869,
  methods: ["card"],
  card_fee: { percent: 3, fixed: 0, wording: "" },
  paypal_fee: { percent: 3.5, fixed: 0, wording: "" },
  least: 0,
  fees_off: false,
};
// byVisa is the payment by Visa ••4242 that paid amount of it, on December 11.
const byVisa = (amount: number): LinkPaid => ({
  number: "PAY-2026-0415",
  receipt: "RCT-2026-0415",
  received_on: "2026-12-11",
  method: "card",
  card: "visa",
  last4: "4242",
  amount,
});
// What a link that has run out says of itself, as the server refuses it.
const expired = (sentTo: string) => () =>
  json(
    {
      error: "This link has expired.",
      code: "link_expired",
      details: { number: "INV-2026-0004", stopped_at: "2026-11-30T17:00:00Z", sent_to: sentTo },
    },
    410,
  );

async function open(answers: Answers, at = "/i/4-Hq2Lk7"): Promise<Router> {
  useBusinessStore().facts = {
    name: "Fjord Works",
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
  answer(fetchMock, answers);
  const router = createRouter({
    history: createMemoryHistory(),
    routes: [
      { path: "/", component: { template: "<p>front</p>" } },
      { path: "/sign-in", name: "portal-signin", component: { template: "<p>Sign in</p>" } },
      { path: "/invoices/:number", name: "portal-invoice", component: { template: "<p>Invoice</p>" } },
      { path: "/i/:token", name: "invoice-link", component: InvoiceLinkView },
      { path: "/:pathMatch(.*)*", name: "not-found", component: { template: "<p>Page not found</p>" } },
    ],
  });
  await router.push(at);
  wrapper = mount({ template: "<RouterView />" }, { global: { plugins: [router] } });
  await flushPromises();
  return router;
}

const box = () => wrapper!.get(".col-lg-4 .card");

describe("an invoice opened from its email", () => {
  it("is the invoice as it was sent, under the bar, with what is owed and by when, and that the link is safe to pass on", async () => {
    await open({ [`GET ${LINK}`]: linked() });
    expect(asked(fetchMock)).toEqual([`GET ${LINK}`]);
    expect(useTitleStore().own).toBe("Invoice INV-2026-0004");
    expect(wrapper!.get("header.bc-ptop .small").text()).toBe("Opened from your email link");
    expect(wrapper!.get("article").attributes("aria-label")).toBe("Invoice INV-2026-0004");
    expect(wrapper!.get(".bc-sheet-stamp").text()).toBe("Due");
    expect(box().get(".bc-label").text()).toBe("Amount due");
    expect(box().get(".bc-figure").text()).toBe("$1,038.69");
    expect(box().get("p").text()).toBe("Due December 22, 2026");
    expect(box().get("p").classes()).toContain("text-body-secondary");
    // Download PDF saves the invoice as its PDF prints, under its name.
    const pdf = box().get(".d-grid a.btn");
    expect(pdf.text()).toBe("Download PDF");
    expect(pdf.attributes("href")).toBe("/api/v1/links/4-Hq2Lk7/pdf?download=1");
    expect(pdf.find(".bi-file-earmark-pdf").exists()).toBe(true);
    expect(box().get("p.mb-0").text()).toBe(
      "This link opens this invoice only, so it is safe to forward to whoever pays. To see your account, sign in.",
    );
    // Signing in, from the box or the bar, leads to the customer's account.
    expect(box().get("p.mb-0 a").text()).toBe("sign in");
    expect(box().get("p.mb-0 a").attributes("href")).toBe("/sign-in");
    expect(wrapper!.get("header.bc-ptop a.btn").attributes("href")).toBe("/sign-in");
  });

  it("says in red how long ago an overdue invoice was due", async () => {
    await open({ [`GET ${LINK}`]: linked({ status: "overdue", due_on: "2026-11-19" }) });
    expect(box().get(".bc-label").text()).toBe("Overdue");
    expect(box().get("p").text()).toBe("Was due November 19, 2026, 19 days ago.");
    expect(box().get("p").classes()).toEqual(expect.arrayContaining(["text-danger", "fw-semibold"]));
    expect(wrapper!.get(".bc-sheet-stamp").text()).toBe("Overdue");
  });

  it("says the late fee added to an overdue invoice, and what several came to, the last on its day", async () => {
    const fee = (n: number, day: string) => ({ fee_no: n, added_on: day, amount: 2500, tax: 0, total: 2500 });
    await open({
      [`GET ${LINK}`]: linked({ status: "overdue", due_on: "2026-11-14", late_fees: [fee(1, "2026-11-28")] }),
    });
    expect(box().get("p").text()).toBe(
      "Was due November 14, 2026, 24 days ago. A late fee of $25.00 was added on Nov 28.",
    );
    wrapper!.unmount();
    await open({
      [`GET ${LINK}`]: linked({
        status: "overdue",
        due_on: "2026-10-15",
        late_fees: [fee(1, "2026-10-29"), { ...fee(2, "2026-11-28"), amount: 2500, tax: 175, total: 2675 }],
      }),
    });
    expect(box().get("p").text()).toBe(
      "Was due October 15, 2026, 54 days ago. Late fees of $51.75 were added, the last on Nov 28.",
    );
  });

  it("says a day late in the singular, on the day after it was due", async () => {
    await open({ [`GET ${LINK}`]: linked({ status: "overdue", due_on: "2026-12-08" }) });
    expect(box().get("p").text()).toBe("Was due December 8, 2026, 1 day ago.");
  });

  it("says a void invoice owes nothing", async () => {
    await open({ [`GET ${LINK}`]: linked({ status: "void", balance: 0 }) });
    expect(box().get(".bc-label").text()).toBe("Nothing owed");
    expect(box().get(".bc-figure").text()).toBe("$0.00");
    expect(box().get("p").text()).toBe("This invoice was voided, so nothing is owed on it.");
    expect(wrapper!.get(".bc-sheet-stamp").text()).toBe("Void");
    expect(box().get(".d-grid a.btn").text()).toBe("Download PDF");
  });

  it("says on its sheet how it could be paid online when it was sent", async () => {
    const sent = linked();
    const paying = {
      site: "billing.fjordworks.example",
      methods: ["card", "paypal", "bank_account"],
      fee_percent: 0,
      fee_fixed: 0,
      paypal_fee_percent: 0,
      paypal_fee_fixed: 0,
    };
    await open({ [`GET ${LINK}`]: linked({ sent_as: { ...sent.sent_as, paying } }) });
    expect(wrapper!.get(".bc-sheet-notes > div").text()).toBe(
      "PayingPay online at billing.fjordworks.example: card, PayPal or bank account. " +
        "Checks to Fjord Works LLC, at the address above.",
    );
  });

  it("says a part-paid invoice owes what payments have left of it, as its sheet does", async () => {
    await open({ [`GET ${LINK}`]: linked({ amount_paid: 50000, balance: 53869 }) });
    expect(box().get(".bc-label").text()).toBe("Amount due");
    expect(box().get(".bc-figure").text()).toBe("$538.69");
    expect(box().get("p").text()).toBe("Due December 22, 2026");
    expect(wrapper!.get(".bc-sheet-stamp").text()).toBe("Part paid");
    expect(wrapper!.findAll(".bc-totals dd").at(-1)!.text()).toBe("$538.69");
    // Something is still owed, so the link is still safe to forward to whoever pays.
    expect(box().get("p.mb-0").text()).toContain("safe to forward to whoever pays");
  });

  it("has the paid box in place of what is owed once it is paid in full: stamped, with thanks, and the invoice to keep", async () => {
    await open({
      [`GET ${LINK}`]: linked({ status: "paid", amount_paid: 103869, balance: 0, paid_on: "2026-12-08" }),
    });
    const stamp = box().get(".bc-stamp");
    expect(stamp.text()).toBe("Paid");
    expect(stamp.attributes("data-status")).toBe("paid");
    expect(box().get("h2").text()).toBe("Paid. Thank you.");
    expect(box().get("p").text()).toBe("$1,038.69, paid in full on December 8, 2026.");
    // Download invoice saves it as its PDF prints, under its name.
    const pdf = box().get(".d-grid a.btn");
    expect(pdf.text()).toBe("Download invoice");
    expect(pdf.attributes("href")).toBe("/api/v1/links/4-Hq2Lk7/pdf?download=1");
    expect(pdf.find(".bi-file-earmark-pdf").exists()).toBe(true);
    // It fills the box with its icon and words at the left, as the drawing draws every icon button.
    expect(pdf.classes()).toEqual(expect.arrayContaining(["d-inline-flex", "align-items-center", "gap-2"]));
    expect(pdf.classes()).not.toContain("justify-content-center");
    // Nothing is left to pay, so the box says nothing of forwarding it to whoever pays; the bar still signs in.
    expect(box().find(".bc-label").exists()).toBe(false);
    expect(box().find(".bc-figure").exists()).toBe(false);
    expect(box().find("hr").exists()).toBe(false);
    expect(box().text()).not.toContain("safe to forward");
    expect(wrapper!.get("header.bc-ptop a.btn").attributes("href")).toBe("/sign-in");
    expect(wrapper!.get(".bc-sheet-stamp").text()).toBe("Paid");
  });

  it("offers Pay while it can be paid online, and says the ways it can be, with what each costs", async () => {
    await open({ [`GET ${LINK}`]: linked({ pay: offer }) });
    const [pay, pdf] = box().findAll(".d-grid > .btn");
    expect(pay!.text()).toBe("Pay $1,038.69");
    expect(pay!.classes()).toContain("btn-primary");
    expect(pdf!.text()).toBe("Download PDF");
    expect(box().get("p.mt-3").text()).toBe("Card (+3% fee).");
    await pay!.trigger("click");
    expect(box().get(".bc-label").text()).toBe("Paying INV-2026-0004");
    expect(box().text()).not.toContain("Amount due");
  });

  it.each([
    ["a card with a fee or a bank account", ["card", "bank_account"], 3, "Card (+3% fee) or US bank account (no fee)."],
    ["a card or a bank account, neither costing more", ["card", "bank_account"], 0, "Card or US bank account."],
  ])("names the ways it can be paid: %s", async (_, methods, percent, want) => {
    const pay = { ...offer, methods: methods as LinkPay["methods"], card_fee: { percent, fixed: 0, wording: "" } };
    await open({ [`GET ${LINK}`]: linked({ pay }) });
    expect(box().get("p.mt-3").text()).toBe(want);
  });

  it.each([
    [
      "a card, PayPal or a bank account, a card and PayPal each costing more",
      ["card", "paypal", "bank_account"],
      3,
      3.5,
      "Card (+3% fee), PayPal (+3.5% fee) or US bank account (no fee).",
    ],
    ["PayPal alone, costing more", ["paypal"], 3, 3.5, "PayPal (+3.5% fee)."],
    ["a card or PayPal, neither costing more", ["card", "paypal"], 0, 0, "Card or PayPal."],
    ["a card at no more, or PayPal costing more", ["card", "paypal"], 0, 3.5, "Card or PayPal (+3.5% fee)."],
  ])("names the ways it can be paid with PayPal among them: %s", async (_, methods, card, paypal, want) => {
    const pay = {
      ...offer,
      methods: methods as LinkPay["methods"],
      card_fee: { percent: card, fixed: 0, wording: "" },
      paypal_fee: { percent: paypal, fixed: 0, wording: "" },
    };
    await open({ [`GET ${LINK}`]: linked({ pay }) });
    expect(box().get("p.mt-3").text()).toBe(want);
  });

  it("says nothing of the ways while a card alone costs nothing more", async () => {
    await open({ [`GET ${LINK}`]: linked({ pay: { ...offer, card_fee: { percent: 0, fixed: 0, wording: "" } } }) });
    expect(box().find("p.mt-3").exists()).toBe(false);
  });

  it("has the paid box once paid on the page: how, by the card, where the receipt went, and the receipt to keep", async () => {
    let reads = 0;
    await open({
      [`GET ${LINK}`]: () => {
        reads++;
        return json(
          reads === 1
            ? linked({ pay: offer })
            : linked({
                status: "paid",
                amount_paid: 103869,
                balance: 0,
                paid_on: "2026-12-11",
                payments: [byVisa(103869)],
              }),
        );
      },
      [`POST ${LINK}/payments`]: {
        reference: "ref-harbor-0004",
        status: "succeeded",
        number: "PAY-2026-0415",
        receipt_to: ["office@harborpine.example"],
      },
    });
    await box().get(".d-grid > .btn-primary").trigger("click");
    await box().get('input[autocomplete="cc-number"]').setValue("4242 4242 4242 4242");
    await box().get('input[autocomplete="cc-exp"]').setValue("12 / 30");
    await box().get('input[autocomplete="cc-csc"]').setValue("123");
    await box().get('input[autocomplete="postal-code"]').setValue("04101");
    await box().get("button.btn-primary").trigger("click");
    await flushPromises();
    expect(sent(fetchMock, `POST ${LINK}/payments`)).toEqual({
      amount: 103869,
      method: "card",
      token: "ctok_dev_4242424242424242_12_2030",
    });
    expect(asked(fetchMock)).toEqual([`GET ${LINK}`, `POST ${LINK}/payments`, `GET ${LINK}`]);
    expect(box().get("h2").text()).toBe("Paid. Thank you.");
    expect(box().get("p").text()).toBe(
      "$1,038.69 by Visa ••4242 on December 11, 2026. A receipt is on its way to office@harborpine.example.",
    );
    const [receipt, pdf] = box().findAll(".d-grid a.btn");
    expect(receipt!.text()).toBe("Download receipt");
    expect(receipt!.attributes("href")).toBe("/api/v1/links/4-Hq2Lk7/receipts/PAY-2026-0415?download=1");
    expect(receipt!.find(".bi-download").exists()).toBe(true);
    expect(pdf!.text()).toBe("Download invoice");
    for (const b of [receipt!, pdf!]) {
      expect(b.classes()).toContain("d-inline-flex");
      expect(b.classes()).not.toContain("justify-content-center");
    }
  });

  it("thanks whoever paid a part of it on the page over what is still owed", async () => {
    let reads = 0;
    await open({
      [`GET ${LINK}`]: () => {
        reads++;
        return json(
          reads === 1
            ? linked({ pay: { ...offer, least: 5000 } })
            : linked({ amount_paid: 50000, balance: 53869, payments: [byVisa(50000)], pay: { ...offer, owed: 53869 } }),
        );
      },
      [`POST ${LINK}/payments`]: {
        reference: "ref-harbor-0004",
        status: "succeeded",
        number: "PAY-2026-0415",
        receipt_to: ["office@harborpine.example"],
      },
    });
    await box().get(".d-grid > .btn-primary").trigger("click");
    await box().get("input[inputmode=decimal]").setValue("500.00");
    await box().get('input[autocomplete="cc-number"]').setValue("4242 4242 4242 4242");
    await box().get('input[autocomplete="cc-exp"]').setValue("12 / 30");
    await box().get('input[autocomplete="cc-csc"]').setValue("123");
    await box().get('input[autocomplete="postal-code"]').setValue("04101");
    await box().get("button.btn-primary").trigger("click");
    await flushPromises();
    expect(box().get(".alert-success").text()).toBe(
      "Thank you. $500.00 is paid by Visa ••4242. A receipt is on its way to office@harborpine.example.",
    );
    expect(box().get(".bc-figure").text()).toBe("$538.69");
    expect(box().get(".d-grid > .btn-primary").text()).toBe("Pay $538.69");
  });

  it("says what a bank payment is clearing of it, and that nothing more is due, offering no Pay", async () => {
    await open({ [`GET ${LINK}`]: linked({ clearing: 103869 }) });
    expect(box().get(".bc-label").text()).toBe("Amount due");
    expect(box().get(".bc-figure").text()).toBe("$1,038.69");
    expect(box().get("p.d-flex").text()).toBe(
      "A bank payment of $1,038.69 is clearing. Until the bank answers, nothing more is due.",
    );
    expect(box().get("p.d-flex i").classes()).toContain("bi-hourglass-split");
    expect(
      box()
        .findAll(".d-grid > .btn")
        .map((b) => b.text()),
    ).toEqual(["Download PDF"]);
    expect(box().find(".alert").exists()).toBe(false);
  });

  it("offers Pay for what a bank payment clearing leaves of it", async () => {
    await open({ [`GET ${LINK}`]: linked({ clearing: 50000, pay: { ...offer, owed: 53869 } }) });
    expect(box().get("p.d-flex").text()).toBe(
      "A bank payment of $500.00 is clearing. The rest, $538.69, is still due.",
    );
    expect(box().get(".d-grid > .btn-primary").text()).toBe("Pay $538.69");
  });

  it("offers Sign in to pay in place of Pay while links may not pay but the portal takes the payment", async () => {
    await open({ [`GET ${LINK}`]: linked({ sign_in_to_pay: true }) });
    useBusinessStore().facts = { ...useBusinessStore().facts!, portal: { ...firstStart, pay_from_link: false } };
    await flushPromises();
    const signIn = box().get(".d-grid > a.btn-primary");
    expect(signIn.text()).toBe("Sign in to pay");
    expect(signIn.attributes("href")).toBe("/sign-in?next=/invoices/INV-2026-0004");
    expect(box().find("button").exists()).toBe(false);
    expect(box().find("[data-test=turned-off]").exists()).toBe(false);
  });

  it("says to write to the business to pay by check or transfer while neither the link nor the portal takes payments", async () => {
    const line = "To pay by check or bank transfer, write to billing@fjord.example: Fjord Works says where to send it.";
    for (const [more, says] of [
      [{}, line],
      [{ clearing: 103869 }, ""],
      [{ status: "void", balance: 0 }, ""],
    ] as const) {
      await open({ [`GET ${LINK}`]: linked(more) });
      useBusinessStore().facts = {
        ...useBusinessStore().facts!,
        portal: { ...firstStart, pay_from_link: false, pay: false },
        notice: "",
      };
      await flushPromises();
      expect(box().find(".btn-primary").exists()).toBe(false);
      const said = box().find("[data-test=turned-off]");
      expect(said.exists() ? said.text() : "").toBe(says);
      wrapper!.unmount();
      wrapper = null;
    }
  });

  it("says a bank payment made on the page is on its way, and the day it should clear by", async () => {
    vi.useFakeTimers({ toFake: ["Date"] });
    vi.setSystemTime(new Date(2026, 11, 6, 10, 22));
    let reads = 0;
    await open({
      [`GET ${LINK}`]: () => {
        reads++;
        return json(
          reads === 1 ? linked({ pay: { ...offer, methods: ["card", "bank_account"] } }) : linked({ clearing: 103869 }),
        );
      },
      [`POST ${LINK}/payments`]: () =>
        json(
          {
            reference: "ref-harbor-0004",
            status: "processing",
            number: "PAY-2026-0415",
            receipt_to: [],
            clears_on: "2026-12-10",
          },
          201,
        ),
    });
    await box().get(".d-grid > .btn-primary").trigger("click");
    await box().findAll(".bc-paytab input")[1]!.setValue(true);
    const [routing, account] = box().findAll(".bc-payel input.form-control");
    await routing!.setValue("110000000");
    await account!.setValue("000123456789");
    await box().get("button.btn-primary").trigger("click");
    await flushPromises();
    expect(sent(fetchMock, `POST ${LINK}/payments`)).toEqual({
      amount: 103869,
      method: "bank_account",
      token: "ctok_dev_bank_110000000_000123456789",
    });
    const alert = box().get(".alert-info");
    expect(alert.attributes("role")).toBe("status");
    expect(alert.text()).toBe(
      "Payment on its way. Your bank payment has started, and should clear by Thursday, December 10. The receipt " +
        "comes when it clears; if the bank turns it down, we email you.",
    );
    expect(alert.get("b").text()).toBe("Payment on its way.");
    expect(box().get("p.d-flex").text()).toBe(
      "A bank payment of $1,038.69 is clearing. Until the bank answers, nothing more is due.",
    );
    expect(box().find(".alert-success").exists()).toBe(false);
  });

  it("names how a paid invoice was paid by its one card when opened later, with its receipt", async () => {
    await open({
      [`GET ${LINK}`]: linked({
        status: "paid",
        amount_paid: 103869,
        balance: 0,
        paid_on: "2026-12-11",
        payments: [byVisa(103869)],
      }),
    });
    expect(box().get("p").text()).toBe("$1,038.69 by Visa ••4242 on December 11, 2026.");
    expect(
      box()
        .findAll(".d-grid a.btn")
        .map((a) => a.text()),
    ).toEqual(["Download receipt", "Download invoice"]);
  });

  it("says the day a paid invoice was paid in full when several payments paid it, and offers no one receipt", async () => {
    await open({
      [`GET ${LINK}`]: linked({
        status: "paid",
        amount_paid: 103869,
        balance: 0,
        paid_on: "2026-12-11",
        payments: [byVisa(50000), { ...byVisa(53869), number: "PAY-2026-0416", receipt: "RCT-2026-0416" }],
      }),
    });
    expect(box().get("p").text()).toBe("$1,038.69, paid in full on December 11, 2026.");
    expect(
      box()
        .findAll(".d-grid a.btn")
        .map((a) => a.text()),
    ).toEqual(["Download invoice"]);
  });

  it("asks after a payment a bank's own page sent whoever pays back with, and leaves the address as the link", async () => {
    const router = await open(
      {
        [`GET ${LINK}`]: linked({ pay: offer }),
        [`POST ${LINK}/payments/ref-harbor-0004/returns`]: {
          reference: "ref-harbor-0004",
          status: "processing",
          number: "",
          receipt_to: [],
        },
      },
      "/i/4-Hq2Lk7?paying=ref-harbor-0004",
    );
    expect(router.currentRoute.value.fullPath).toBe("/i/4-Hq2Lk7");
    expect(asked(fetchMock)).toContain(`POST ${LINK}/payments/ref-harbor-0004/returns`);
    expect(box().get(".bc-label").text()).toBe("Paying INV-2026-0004");
    expect(box().get(".alert-info").text()).toContain("Your bank is still working on this payment.");
  });

  it("comes back from PayPal's page to the paid box, saying it was paid with PayPal", async () => {
    let reads = 0;
    const router = await open(
      {
        [`GET ${LINK}`]: () => {
          reads++;
          return json(
            reads === 1
              ? linked({ pay: { ...offer, methods: ["card", "paypal"] } })
              : linked({
                  status: "paid",
                  amount_paid: 103869,
                  balance: 0,
                  paid_on: "2026-12-11",
                  payments: [{ ...byVisa(103869), method: "paypal", card: "", last4: "" }],
                }),
          );
        },
        [`POST ${LINK}/payments/ref-harbor-0004/returns`]: {
          reference: "ref-harbor-0004",
          status: "succeeded",
          number: "PAY-2026-0415",
          receipt_to: ["office@harborpine.example"],
        },
      },
      "/i/4-Hq2Lk7?paying=ref-harbor-0004&token=5O190127TN364715T&PayerID=QYR5Z8XDVJNXQ",
    );
    expect(router.currentRoute.value.fullPath).toBe("/i/4-Hq2Lk7");
    expect(asked(fetchMock)).toEqual([`GET ${LINK}`, `POST ${LINK}/payments/ref-harbor-0004/returns`, `GET ${LINK}`]);
    expect(box().get("h2").text()).toBe("Paid. Thank you.");
    expect(box().get("p").text()).toBe(
      "$1,038.69 with PayPal on December 11, 2026. A receipt is on its way to office@harborpine.example.",
    );
  });

  it("says what PayPal declined as PayPal's, back from its page", async () => {
    await open(
      {
        [`GET ${LINK}`]: linked({ pay: { ...offer, methods: ["card", "paypal"] } }),
        [`POST ${LINK}/payments/ref-harbor-0004/returns`]: () =>
          json(
            {
              error: "PayPal declined the payment. Nothing was charged.",
              code: "payment_failed",
              details: { code: "instrument_declined", reference: "ref-harbor-0004" },
            },
            402,
          ),
      },
      "/i/4-Hq2Lk7?paying=ref-harbor-0004&token=5O190127TN364715T",
    );
    expect(box().get(".alert-danger").text()).toBe(
      "PayPal declined the payment. Nothing was charged. Pay with PayPal again to choose another way to pay in PayPal, or pay by card.",
    );
  });

  it("says nothing was charged when whoever pays left PayPal before paying, and asks after nothing", async () => {
    const router = await open(
      { [`GET ${LINK}`]: linked({ pay: { ...offer, methods: ["card", "paypal"] } }) },
      "/i/4-Hq2Lk7?paying=ref-harbor-0004&token=5O190127TN364715T&cancelled=1",
    );
    expect(router.currentRoute.value.fullPath).toBe("/i/4-Hq2Lk7");
    expect(asked(fetchMock)).toEqual([`GET ${LINK}`]);
    expect(box().get(".bc-label").text()).toBe("Paying INV-2026-0004");
    expect(box().get(".alert-info").text()).toBe("You left PayPal before paying. Nothing was charged.");
    expect(box().find(".bc-portal-paypal").exists()).toBe(true);
  });

  it("reads the invoice again when what is owed has changed since, and says when it cannot", async () => {
    let reads = 0;
    await open({
      [`GET ${LINK}`]: () => {
        reads++;
        return reads === 1
          ? json(linked({ pay: offer }))
          : json({ error: "Something went wrong.", code: "unavailable", details: {} }, 503);
      },
      [`POST ${LINK}/payments`]: () =>
        json({ error: "INV-2026-0004 has been paid since.", code: "validation_failed", details: {} }, 422),
    });
    await box().get(".d-grid > .btn-primary").trigger("click");
    await box().get('input[autocomplete="cc-number"]').setValue("4242 4242 4242 4242");
    await box().get('input[autocomplete="cc-exp"]').setValue("12 / 30");
    await box().get('input[autocomplete="cc-csc"]').setValue("123");
    await box().get('input[autocomplete="postal-code"]').setValue("04101");
    await box().get("button.btn-primary").trigger("click");
    await flushPromises();
    expect(asked(fetchMock)).toEqual([`GET ${LINK}`, `POST ${LINK}/payments`, `GET ${LINK}`]);
    expect(wrapper!.text()).toContain("Something went wrong.");
  });

  it("says what a paid invoice came to as plainly as it can without the day it was paid", async () => {
    await open({ [`GET ${LINK}`]: linked({ status: "paid", amount_paid: 103869, balance: 0 }) });
    expect(box().get("p").text()).toBe("$1,038.69, paid in full on .");
  });

  it("says when a link has run out and emails a fresh one to the address it was sent to, once asked", async () => {
    await open({
      [`GET ${LINK}`]: expired("d•••a@harborpine.example"),
      [`POST ${LINK}/renewals`]: { sent_to: "d•••a@harborpine.example" },
    });
    expect(useTitleStore().own).toBe("This link has expired");
    expect(wrapper!.find("header.bc-ptop").exists()).toBe(false);
    expect(wrapper!.get("h1").text()).toBe("This link has expired");
    expect(wrapper!.get(".bc-entry-icon").classes()).toContain("bg-warning-subtle");
    const said = wrapper!.findAll(".card-body > p").map((p) => p.text());
    expect(said[0]).toMatch(
      /^The link to invoice INV-2026-0004 stopped working on (November 30|December 1), 2026\. Links in emails work for 90 days\.$/,
    );
    expect(wrapper!.get(".card-body > p b").text()).toBe("INV-2026-0004");
    expect(said[1]).toBe(
      "The invoice is still there. We can email a fresh link to d•••a@harborpine.example, the address it was sent to.",
    );
    // Signing in shows every invoice instead.
    const signIn = wrapper!.get(".card .d-grid a.btn");
    expect(signIn.text()).toBe("Sign in to see all your invoices");
    expect(signIn.attributes("href")).toBe("/sign-in");
    await wrapper!.get(".card button").trigger("click");
    await flushPromises();
    expect(asked(fetchMock)).toContain(`POST ${LINK}/renewals`);
    expect(wrapper!.get("h1").text()).toBe("Check your email");
    expect(wrapper!.get(".bc-entry-icon").classes()).toContain("bg-primary-subtle");
    expect(wrapper!.get(".card-body > p").text()).toBe(
      "A fresh link to invoice INV-2026-0004 is on its way to d•••a@harborpine.example. It works for 90 days.",
    );
  });

  it("says links in emails work as long as the business has them work", async () => {
    await open({
      [`GET ${LINK}`]: expired("d•••a@harborpine.example"),
      [`POST ${LINK}/renewals`]: { sent_to: "d•••a@harborpine.example" },
    });
    useBusinessStore().facts = { ...useBusinessStore().facts!, portal: { ...firstStart, links_for: "8760h" } };
    await flushPromises();
    expect(wrapper!.get(".card-body > p").text()).toMatch(/Links in emails work for 1 year\.$/);
    await wrapper!.get(".card button").trigger("click");
    await flushPromises();
    expect(wrapper!.get(".card-body > p").text()).toMatch(/It works for 1 year\.$/);
  });

  it("says when a fresh link could not be sent, and lets it be asked for again", async () => {
    await open({
      [`GET ${LINK}`]: expired("d•••a@harborpine.example"),
      [`POST ${LINK}/renewals`]: () =>
        json({ error: "Too many fresh links asked for. Try again later.", code: "rate_limited" }, 429),
    });
    await wrapper!.get(".card button").trigger("click");
    await flushPromises();
    expect(wrapper!.get(".alert-danger").text()).toBe("Too many fresh links asked for. Try again later.");
    expect(wrapper!.get(".card button").attributes("disabled")).toBeUndefined();
    expect(wrapper!.get("h1").text()).toBe("This link has expired");
  });

  it("says to ask for a fresh link when the one that ran out was sent to nobody", async () => {
    await open({ [`GET ${LINK}`]: expired("") });
    expect(wrapper!.findAll(".card-body > p").at(-1)!.text()).toBe(
      "The invoice is still there. Ask whoever gave you this link for a fresh one.",
    );
    expect(wrapper!.find(".card button").exists()).toBe(false);
    expect(wrapper!.get(".card .d-grid a.btn").text()).toBe("Sign in to see all your invoices");
  });

  it("reads a refusal that does not say what it should as plainly as it can", async () => {
    await open({
      [`GET ${LINK}`]: () =>
        json({ error: "This link has expired.", code: "link_expired", details: { number: 4 } }, 410),
    });
    expect(wrapper!.get(".card-body > p").text()).toBe(
      "The link to invoice  stopped working on . Links in emails work for 90 days.",
    );
    expect(wrapper!.find(".card button").exists()).toBe(false);
  });

  it("is the not-found page, at the address asked for, for a link that opens nothing", async () => {
    const router = await open(
      { "GET /links/nope": () => json({ error: "There is no such link.", code: "not_found" }, 404) },
      "/i/nope?utm=mail#token=x",
    );
    expect(router.currentRoute.value.name).toBe("not-found");
    expect(router.currentRoute.value.fullPath).toBe("/i/nope?utm=mail#token=x");
    expect(wrapper!.text()).toBe("Page not found");
  });

  it("says when the invoice could not be read", async () => {
    await open({
      [`GET ${LINK}`]: () => json({ error: "internal error", code: "internal_error" }, 500),
    });
    expect(wrapper!.get(".alert-danger").text()).toBe("Something went wrong on the server. Try again in a moment.");
    expect(useTitleStore().own).toBe("");
  });

  it("opens the invoice another link names, and leaves an answer for the link before it where it is", async () => {
    let first: (r: Response) => void = () => {};
    const router = await open({
      [`GET ${LINK}`]: () => new Promise<Response>((resolve) => (first = resolve)) as unknown as Response,
      "GET /links/5-Zx9": linked({ number: "INV-2026-0005" }),
    });
    await router.push("/i/5-Zx9");
    await flushPromises();
    first(json(linked()));
    await flushPromises();
    expect(wrapper!.get("article").attributes("aria-label")).toBe("Invoice INV-2026-0005");
  });

  it("leaves a refusal for the link before it where it is", async () => {
    let first: (r: Response) => void = () => {};
    const router = await open({
      [`GET ${LINK}`]: () => new Promise<Response>((resolve) => (first = resolve)) as unknown as Response,
      "GET /links/5-Zx9": linked({ number: "INV-2026-0005" }),
    });
    await router.push("/i/5-Zx9");
    await flushPromises();
    first(expired("d•••a@harborpine.example")());
    await flushPromises();
    expect(wrapper!.find(".bc-entry-icon").exists()).toBe(false);
    expect(wrapper!.get("article").attributes("aria-label")).toBe("Invoice INV-2026-0005");
  });

  it("leaves an invoice read again too late, after a payment, off another link's page", async () => {
    let reads = 0;
    let late: (r: Response) => void = () => {};
    const router = await open(
      {
        [`GET ${LINK}`]: () =>
          reads++ === 0
            ? json(linked({ pay: offer }))
            : (new Promise<Response>((resolve) => (late = resolve)) as unknown as Response),
        [`POST ${LINK}/payments/ref-harbor-0004/returns`]: {
          reference: "ref-harbor-0004",
          status: "succeeded",
          number: "PAY-2026-0415",
          receipt_to: [],
        },
        "GET /links/5-Zx9": linked({ number: "INV-2026-0005" }),
      },
      "/i/4-Hq2Lk7?paying=ref-harbor-0004",
    );
    expect(reads).toBe(2);
    await router.push("/i/5-Zx9");
    await flushPromises();
    late(json(linked({ status: "paid", amount_paid: 103869, balance: 0 })));
    await flushPromises();
    expect(wrapper!.get("article").attributes("aria-label")).toBe("Invoice INV-2026-0005");
    expect(box().get(".bc-label").text()).toBe("Amount due");
  });
});
