// SPDX-License-Identifier: Apache-2.0
import { DOMWrapper, flushPromises, mount, type VueWrapper } from "@vue/test-utils";
import { afterEach, beforeEach, describe, expect, it, vi } from "vitest";

import { answer, asked, sent, type Answers } from "@/__tests__/answer";
import { onePage } from "@/__tests__/onPage";
import { json } from "@/__tests__/staff";
import { fakeStripe } from "@/__tests__/stripe";
import type { LinkPay } from "@/features/links/api";
import LinkPaying from "@/features/links/components/LinkPaying.vue";
import type { PayWay } from "@/features/portal-pay/api";
import { stripeFor } from "@/features/portal-pay/stripe";
import { firstStart, useBusinessStore } from "@/stores/business";
import { leaveFor } from "@/utils/leave";

vi.mock("@/features/portal-pay/stripe", () => ({ stripeFor: vi.fn() }));
vi.mock("@/utils/leave", () => ({ leaveFor: vi.fn() }));

const fetchMock = vi.fn<typeof fetch>();
beforeEach(() => vi.stubGlobal("fetch", fetchMock));
let wrapper: VueWrapper | null = null;
afterEach(() => {
  wrapper?.unmount();
  wrapper = null;
  fetchMock.mockReset();
  vi.mocked(stripeFor).mockReset();
  vi.mocked(leaveFor).mockClear();
  vi.unstubAllGlobals();
});

// The drawing's: $2,337.30 owed, by card with a 3% fee, or a bank account.
const offer: LinkPay = {
  provider: "dev",
  publishable_key: "",
  currency: "USD",
  owed: 233730,
  methods: ["card", "bank_account"],
  card_fee: { percent: 3, fixed: 0, wording: "" },
  paypal_fee: { percent: 3.5, fixed: 0, wording: "" },
  least: 0,
  fees_off: false,
};

const PAY = "POST /links/4-Hq2Lk7/payments";
const RETURNS = "POST /links/4-Hq2Lk7/payments/ref-harbor-0406/returns";
const BANK = "POST /dev/authentications";
const paid = {
  reference: "ref-harbor-0406",
  status: "succeeded",
  number: "PAY-2026-0415",
  receipt_to: ["office@harborpine.example"],
};
const refusal =
  (status: number, code: string, error: string, details: Record<string, unknown> = {}) =>
  () =>
    json({ error, code, details }, status);

function box(
  pay: LinkPay = offer,
  more: Answers = {},
  returning = "",
  back: { from?: PayWay; left?: boolean } = {},
): VueWrapper {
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
  answer(fetchMock, more);
  wrapper = mount(LinkPaying, {
    props: { token: "4-Hq2Lk7", number: "INV-2026-0406", pay, returning, ...back },
    global: { plugins: [onePage()] },
    attachTo: document.body,
  });
  return wrapper;
}

// said is what an element reads as: its pieces of text a space apart, as a screen shows them.
function said(w: { element: Node }): string {
  const walker = document.createTreeWalker(w.element, NodeFilter.SHOW_TEXT);
  const pieces: string[] = [];
  for (let n = walker.nextNode(); n; n = walker.nextNode()) {
    const piece = (n.textContent ?? "").replace(/\s+/g, " ").trim();
    if (piece) {
      pieces.push(piece);
    }
  }
  return pieces.join(" ");
}
const lines = (w: VueWrapper) => w.findAll(".bc-row-line").map((l) => said(l));
const payButton = (w: VueWrapper) => w.get("button.btn-primary");
const tab = (w: VueWrapper, name: string) => w.findAll(".bc-paytab").find((l) => l.text().startsWith(name))!;
async function typeCard(w: VueWrapper, number = "4242 4242 4242 4242"): Promise<void> {
  await w.get('input[autocomplete="cc-number"]').setValue(number);
  await w.get('input[autocomplete="cc-exp"]').setValue("12 / 30");
  await w.get('input[autocomplete="cc-csc"]').setValue("123");
  await w.get('input[autocomplete="postal-code"]').setValue("04101");
}
async function payNow(w: VueWrapper): Promise<void> {
  await payButton(w).trigger("click");
  await flushPromises();
}
const bankWindow = () => new DOMWrapper(document.body.querySelector<HTMLElement>(".modal")!);
async function once(event: "shown.bs.modal" | "hidden.bs.modal"): Promise<void> {
  await new Promise<void>((resolve) => bankWindow().element.addEventListener(event, () => resolve(), { once: true }));
  await flushPromises();
}

describe("paying an invoice from its link", () => {
  it("pays all that is owed by card to start, with the fee shown before anything is charged", () => {
    const w = box();
    expect(w.get(".bc-label").text()).toBe("Paying INV-2026-0406");
    // Part payments are off: what is owed is what is paid.
    expect(w.find("input[inputmode=decimal]").exists()).toBe(false);
    expect(tab(w, "Card").classes()).toContain("on");
    expect(said(tab(w, "Card"))).toBe("Card +3% fee");
    expect(said(tab(w, "US bank account"))).toBe("US bank account No fee");
    expect(said(w.get(".bc-secure"))).toBe("Card and bank details go straight to Stripe. Fjord Works never sees them.");
    expect(lines(w)).toEqual(["Invoice $2,337.30", "Card processing fee, 3% $70.12", "You pay $2,407.42"]);
    expect(payButton(w).text()).toBe("Pay $2,407.42");
    // Pay sits close under what is paid, as the drawing spaces it.
    expect(payButton(w).classes()).toContain("mt-2");
    expect(payButton(w).classes()).not.toContain("mt-3");
    expect(w.get("p.small").text()).toBe("A card adds 3%. A US bank account has no fee.");
  });

  it("follows the way chosen, a bank account costing nothing", async () => {
    const w = box();
    await tab(w, "US bank account").get("input").setValue(true);
    expect(lines(w)).toEqual(["Invoice $2,337.30", "Bank account No fee", "You pay $2,337.30"]);
    expect(payButton(w).text()).toBe("Pay $2,337.30");
  });

  it("pays from a bank account, and tells the page the payment is clearing", async () => {
    const clearing = {
      reference: "ref-harbor-0406",
      status: "processing",
      number: "PAY-2026-0415",
      receipt_to: [],
      clears_on: "2026-12-10",
    };
    const w = box(offer, { [PAY]: () => json(clearing, 201) });
    await tab(w, "US bank account").get("input").setValue(true);
    const [routing, account] = w.findAll(".bc-payel input.form-control");
    await routing!.setValue("110000000");
    await account!.setValue("000123456789");
    await payNow(w);
    expect(sent(fetchMock, PAY)).toEqual({
      amount: 233730,
      method: "bank_account",
      token: "ctok_dev_bank_110000000_000123456789",
    });
    expect(w.emitted("paid")).toEqual([[clearing]]);
  });

  it("says nothing of a fee while a card costs nothing more", () => {
    const w = box({ ...offer, methods: ["card"], card_fee: { percent: 0, fixed: 0, wording: "" } });
    expect(said(tab(w, "Card"))).toBe("Card No fee");
    expect(lines(w)).toEqual(["Invoice $2,337.30", "Card No fee", "You pay $2,337.30"]);
    expect(w.find("p.small").exists()).toBe(false);
  });

  it("names a card's fee alone when no bank account is offered", () => {
    const w = box({ ...offer, methods: ["card"], card_fee: { percent: 2.9, fixed: 30, wording: "" } });
    expect(w.get("p.small").text()).toBe("A card adds 2.9% + $0.30.");
  });

  it("pays a part of it while parts are allowed, and says a part it cannot be", async () => {
    const w = box({ ...offer, least: 5000 });
    const amount = w.get("input[inputmode=decimal]");
    expect((amount.element as HTMLInputElement).value).toBe("2337.30");
    expect(w.get(".form-text").text()).toBe("The balance is $2,337.30. You can pay part of it, at least $50.00.");
    for (const [typed, wrong] of [
      ["twelve", "Type an amount, such as 250.00."],
      ["10.00", "Pay at least $50.00."],
      ["3000.00", "That is more than the balance, $2,337.30."],
    ]) {
      await amount.setValue(typed);
      expect(amount.classes()).toContain("is-invalid");
      expect(w.get(".form-text").text()).toBe(wrong);
      expect(payButton(w).attributes("disabled")).toBeDefined();
    }
    await amount.setValue("500.00");
    expect(lines(w)).toEqual(["Invoice $500.00", "Card processing fee, 3% $15.00", "You pay $515.00"]);
    answer(fetchMock, { [PAY]: paid });
    await typeCard(w);
    await payNow(w);
    expect(sent(fetchMock, PAY)).toEqual({ amount: 50000, method: "card", token: "ctok_dev_4242424242424242_12_2030" });
    expect(w.emitted("paid")).toEqual([[paid]]);
  });

  it("says the balance alone where a part may be any amount", () => {
    const w = box({ ...offer, least: 1 });
    expect(w.get(".form-text").text()).toBe("The balance is $2,337.30. You can pay part of it.");
  });

  it("says a declined card plainly, with what to try instead, and marks its number", async () => {
    const w = box(offer, {
      [PAY]: refusal(402, "payment_failed", "Your card was declined.", {
        code: "insufficient_funds",
        reference: "ref-harbor-0406",
      }),
    });
    await typeCard(w, "4000 0000 0000 9995");
    await payNow(w);
    expect(said(w.get(".alert-danger"))).toBe(
      "Your card was declined. Your bank said there isn't enough money on it, and nothing was charged. Try another card, or a bank account, which has no fee.",
    );
    expect(w.get('input[autocomplete="cc-number"]').classes()).toContain("is-invalid");
    expect(w.emitted("paid")).toBeUndefined();
  });

  it("opens the bank's window for a payment the bank wants approved, and pays once it is approved", async () => {
    const w = box(offer, {
      [PAY]: refusal(402, "payment_requires_action", "Your bank wants you to approve this payment.", {
        client_secret: "pi_dev_7_secret_q2",
        reference: "ref-harbor-0406",
      }),
      [BANK]: () => new Response(null, { status: 204 }),
      [RETURNS]: paid,
    });
    await typeCard(w, "4000 0025 0000 3155");
    const shown = once("shown.bs.modal");
    await payNow(w);
    await shown;
    expect(said(bankWindow().get(".modal-body"))).toContain("Fjord Works asks for $2,407.42.");
    const hidden = once("hidden.bs.modal");
    await bankWindow().get("form").trigger("submit");
    await hidden;
    await flushPromises();
    expect(sent(fetchMock, BANK)).toEqual({ client_secret: "pi_dev_7_secret_q2", approve: true });
    expect(asked(fetchMock)).toEqual([PAY, BANK, RETURNS]);
    expect(w.emitted("paid")).toEqual([[paid]]);
  });

  it("pays under Stripe with the token Stripe's card field makes, opening the bank's window with Stripe.js", async () => {
    const fake = fakeStripe();
    vi.mocked(stripeFor).mockResolvedValue(fake.stripe);
    const w = box(
      { ...offer, provider: "stripe", publishable_key: "pk_test_51Pharbor" },
      {
        [PAY]: refusal(402, "payment_requires_action", "Your bank wants you to approve this payment.", {
          client_secret: "pi_3_secret_4",
          reference: "ref-harbor-0406",
        }),
        [RETURNS]: paid,
      },
    );
    await flushPromises();
    expect(vi.mocked(fake.stripe.elements).mock.lastCall![0]).toMatchObject({ amount: 240742, currency: "usd" });
    expect(payButton(w).attributes("disabled")).toBeDefined();
    fake.ready();
    await flushPromises();
    await payNow(w);
    expect(sent(fetchMock, PAY)).toEqual({ amount: 233730, method: "card", token: "ctok_1Harbor" });
    expect(fake.stripe.handleNextAction).toHaveBeenCalledWith({ clientSecret: "pi_3_secret_4" });
    expect(asked(fetchMock)).toEqual([PAY, RETURNS]);
    expect(w.emitted("paid")).toEqual([[paid]]);
  });

  it("pays once, however often Pay is pressed", async () => {
    const w = box(offer, { [PAY]: paid });
    await typeCard(w);
    void payButton(w).trigger("click");
    await payNow(w);
    expect(asked(fetchMock)).toEqual([PAY]);
    expect(w.emitted("paid")).toEqual([[paid]]);
  });

  it("sends nothing until the card is typed right", async () => {
    const w = box(offer, { [PAY]: paid });
    await flushPromises();
    await payNow(w);
    expect(w.findAll(".invalid-feedback")).toHaveLength(4);
    expect(asked(fetchMock)).toEqual([]);
    await typeCard(w);
    await payNow(w);
    expect(asked(fetchMock)).toEqual([PAY]);
  });

  it("names nobody in the bank's window while the business is not known", async () => {
    const w = box(offer, {
      [PAY]: refusal(402, "payment_requires_action", "Your bank wants you to approve this payment.", {
        client_secret: "pi_dev_7_secret_q2",
        reference: "ref-harbor-0406",
      }),
    });
    useBusinessStore().facts = null;
    await typeCard(w, "4000 0025 0000 3155");
    const shown = once("shown.bs.modal");
    await payNow(w);
    await shown;
    expect(said(bankWindow().get(".modal-body p"))).toBe("You are asked for $2,407.42.");
  });

  it("asks after a payment a bank's own page sent whoever pays back with, at once", async () => {
    const w = box(offer, { [RETURNS]: paid }, "ref-harbor-0406");
    await flushPromises();
    expect(asked(fetchMock)).toEqual([RETURNS]);
    expect(w.emitted("paid")).toEqual([[paid]]);
  });

  it("says what is owed has changed, and has the page read it again", async () => {
    const w = box(offer, {
      [PAY]: refusal(422, "validation_failed", "INV-2026-0406 has been paid since.", { field: "invoices" }),
    });
    await typeCard(w);
    await payNow(w);
    expect(said(w.get(".alert-danger"))).toBe("INV-2026-0406 has been paid since.");
    expect(w.emitted("changed")).toHaveLength(1);
  });

  it("says another payment of the invoice is on its way, and has the page read it again", async () => {
    const w = box(offer, {
      [PAY]: refusal(409, "conflict", "INV-2026-0406 is being paid just now. Look again in a minute."),
    });
    await typeCard(w);
    await payNow(w);
    expect(said(w.get(".alert-danger"))).toBe("INV-2026-0406 is being paid just now. Look again in a minute.");
    expect(w.get('input[autocomplete="cc-number"]').classes()).not.toContain("is-invalid");
    expect(w.emitted("changed")).toHaveLength(1);
    expect(w.emitted("paid")).toBeUndefined();
  });

  it("says in the server's words a card refused after too many were declined, and reads nothing again", async () => {
    const w = box(offer, {
      [PAY]: refusal(
        429,
        "rate_limited",
        "Too many cards have been declined from your network. Try again in 42 minutes.",
        {
          until: "2026-12-11T23:42:00Z",
        },
      ),
    });
    await typeCard(w);
    await payNow(w);
    expect(said(w.get(".alert-danger"))).toBe(
      "Too many cards have been declined from your network. Try again in 42 minutes.",
    );
    expect(w.get('input[autocomplete="cc-number"]').classes()).not.toContain("is-invalid");
    expect(w.emitted("changed")).toBeUndefined();
    expect(w.emitted("paid")).toBeUndefined();
  });

  it("says a payment the provider is still working on needs nothing more", async () => {
    const w = box(offer, { [PAY]: { ...paid, status: "processing", number: "", receipt_to: [] } });
    await typeCard(w);
    await payNow(w);
    expect(w.get(".alert-info").text()).toContain("Your bank is still working on this payment.");
    expect(w.emitted("paid")).toBeUndefined();
  });
});

// The drawing's doc-link-invoice:paying: PayPal's button above the card form, at PayPal's 3.5%.
const withPayPal: LinkPay = { ...offer, methods: ["card", "paypal", "bank_account"] };
const palButton = (w: VueWrapper) => w.get("button.bc-portal-paypal");
const PAYPAL_PAGE = "https://www.paypal.com/checkoutnow?token=5O190127TN364715T";
const opensPayPal = refusal(402, "payment_requires_action", "PayPal opens, to approve this payment.", {
  approve_url: PAYPAL_PAGE,
  reference: "ref-harbor-0406",
});
// before is whether a comes before b on the page.
const before = (a: { element: Node }, b: { element: Node }) =>
  (a.element.compareDocumentPosition(b.element) & Node.DOCUMENT_POSITION_FOLLOWING) !== 0;

describe("paying an invoice from its link with PayPal", () => {
  it("offers PayPal's button above the card form, with what PayPal's fee comes to, and or between", () => {
    const w = box(withPayPal);
    expect(palButton(w).attributes("aria-label")).toBe("Pay with PayPal");
    expect(palButton(w).attributes("disabled")).toBeUndefined();
    expect(before(palButton(w), w.get(".bc-payel"))).toBe(true);
    expect(w.get("p.text-center").text()).toBe("PayPal processing fee, 3.5%: $81.81, so $2,419.11 in all");
    expect(said(w.get(".d-flex.my-3"))).toBe("or pay by card or bank account");
    // The form's own lines and Pay follow the way chosen in it, a card to start.
    expect(lines(w)).toEqual(["Invoice $2,337.30", "Card processing fee, 3% $70.12", "You pay $2,407.42"]);
    expect(payButton(w).text()).toBe("Pay $2,407.42");
    expect(w.findAll("p.small").at(-1)!.text()).toBe("A card adds 3% and PayPal 3.5%. A US bank account has no fee.");
  });

  it("pays with PayPal by no token, then leaves for PayPal's page, waiting until the browser has gone", async () => {
    const w = box(withPayPal, { [PAY]: opensPayPal });
    await palButton(w).trigger("click");
    await flushPromises();
    expect(sent(fetchMock, PAY)).toEqual({ amount: 233730, method: "paypal", token: "" });
    expect(leaveFor).toHaveBeenCalledWith(PAYPAL_PAGE);
    expect(palButton(w).attributes("aria-busy")).toBe("true");
    // Pay waits too, saying what it would pay rather than that it is paying.
    expect(payButton(w).attributes("disabled")).toBeDefined();
    expect(payButton(w).text()).toBe("Pay $2,407.42");
    expect(w.emitted("paid")).toBeUndefined();
  });

  it("leaves for PayPal's page once, however often its button is pressed", async () => {
    const w = box(withPayPal, { [PAY]: opensPayPal });
    void palButton(w).trigger("click");
    await palButton(w).trigger("click");
    await flushPromises();
    expect(asked(fetchMock)).toEqual([PAY]);
    expect(leaveFor).toHaveBeenCalledTimes(1);
  });

  it("pays a part with PayPal as typed, and keeps PayPal's button off while the part is wrong", async () => {
    const w = box({ ...withPayPal, least: 5000 }, { [PAY]: opensPayPal });
    const amount = w.get("input[inputmode=decimal]");
    await amount.setValue("10.00");
    expect(palButton(w).attributes("disabled")).toBeDefined();
    await palButton(w).trigger("click");
    expect(fetchMock).not.toHaveBeenCalled();
    await amount.setValue("500.00");
    expect(w.get("p.text-center").text()).toBe("PayPal processing fee, 3.5%: $17.50, so $517.50 in all");
    await palButton(w).trigger("click");
    await flushPromises();
    expect(sent(fetchMock, PAY)).toEqual({ amount: 50000, method: "paypal", token: "" });
  });

  it("asks after a payment back from PayPal's page at once, and says what PayPal declined as PayPal's", async () => {
    const w = box(
      withPayPal,
      {
        [RETURNS]: refusal(402, "payment_failed", "PayPal declined the payment. Nothing was charged.", {
          code: "instrument_declined",
          reference: "ref-harbor-0406",
        }),
      },
      "ref-harbor-0406",
      { from: "paypal" },
    );
    await flushPromises();
    expect(asked(fetchMock)).toEqual([RETURNS]);
    expect(said(w.get(".alert-danger"))).toBe(
      "PayPal declined the payment. Nothing was charged. Pay with PayPal again to choose another way to pay in PayPal, or pay by card or bank account.",
    );
    expect(w.get('input[autocomplete="cc-number"]').classes()).not.toContain("is-invalid");
  });

  it("says PayPal is still finishing a payment it holds back", async () => {
    const w = box(
      withPayPal,
      { [RETURNS]: { ...paid, status: "processing", number: "", receipt_to: [] } },
      "ref-harbor-0406",
      { from: "paypal" },
    );
    await flushPromises();
    expect(w.get(".alert-info").text()).toBe(
      "PayPal is still finishing this payment. Nothing more is needed: the receipt comes by email once it goes through.",
    );
    expect(w.emitted("paid")).toBeUndefined();
  });

  it("says nothing was charged when whoever pays left PayPal before paying, and asks after nothing", async () => {
    const w = box(withPayPal, { [PAY]: opensPayPal }, "ref-harbor-0406", { from: "paypal", left: true });
    await flushPromises();
    expect(fetchMock).not.toHaveBeenCalled();
    expect(w.get(".alert-info").text()).toBe("You left PayPal before paying. Nothing was charged.");
    await palButton(w).trigger("click");
    await flushPromises();
    expect(w.find(".alert-info").exists()).toBe(false);
    expect(leaveFor).toHaveBeenCalledWith(PAYPAL_PAGE);
  });

  it("offers PayPal's button alone while the card provider takes no payments", () => {
    const w = box({ ...withPayPal, methods: ["paypal"] });
    expect(palButton(w).attributes("disabled")).toBeUndefined();
    expect(w.get("p.text-center").text()).toBe("PayPal processing fee, 3.5%: $81.81, so $2,419.11 in all");
    expect(w.find(".bc-payel").exists()).toBe(false);
    expect(w.find(".d-flex.my-3").exists()).toBe(false);
    expect(w.find("button.btn-primary").exists()).toBe(false);
    expect(w.findAll("p.small").map((p) => p.text())).toEqual([
      "PayPal processing fee, 3.5%: $81.81, so $2,419.11 in all",
    ]);
  });

  it.each([
    [
      "PayPal alone costing more",
      { ...withPayPal, card_fee: { percent: 0, fixed: 0, wording: "" } },
      "PayPal adds 3.5%. A US bank account has no fee.",
      "or pay by card or bank account",
    ],
    [
      "a card alone costing more",
      { ...withPayPal, paypal_fee: { percent: 0, fixed: 0, wording: "" } },
      "A card adds 3%. A US bank account has no fee.",
      "or pay by card or bank account",
    ],
    [
      "a card and PayPal costing more, with no bank account",
      { ...withPayPal, methods: ["card", "paypal"] },
      "A card adds 3% and PayPal 3.5%.",
      "or pay by card",
    ],
    [
      "PayPal costing more, with a bank account alone besides",
      { ...withPayPal, methods: ["paypal", "bank_account"] },
      "PayPal adds 3.5%. A US bank account has no fee.",
      "or pay from a bank account",
    ],
  ] as [string, LinkPay, string, string][])("says what each way adds: %s", (_, pay, note, or) => {
    const w = box(pay);
    expect(w.findAll("p.small").at(-1)!.text()).toBe(note);
    expect(said(w.get(".d-flex.my-3"))).toBe(or);
  });

  it("says nothing of PayPal's fee under its button while it costs nothing more", () => {
    const w = box({ ...withPayPal, paypal_fee: { percent: 0, fixed: 0, wording: "" } });
    expect(w.find("p.text-center").exists()).toBe(false);
  });
});

describe("paying the invoice of a customer whose processing fees are waived", () => {
  it("says nothing of fees, whichever way is chosen", async () => {
    const w = box({
      ...withPayPal,
      card_fee: { percent: 0, fixed: 0, wording: "" },
      paypal_fee: { percent: 0, fixed: 0, wording: "" },
      fees_off: true,
    });
    expect(w.findAll(".bc-paytab").map((l) => said(l))).toEqual(["Card", "US bank account"]);
    expect(lines(w)).toEqual(["Invoice $2,337.30", "You pay $2,337.30"]);
    await tab(w, "US bank account").get("input").setValue(true);
    expect(lines(w)).toEqual(["Invoice $2,337.30", "You pay $2,337.30"]);
    expect(w.text()).not.toMatch(/fee/i);
  });
});
