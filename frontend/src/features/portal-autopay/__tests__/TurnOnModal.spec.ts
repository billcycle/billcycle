// SPDX-License-Identifier: Apache-2.0
import { DOMWrapper, flushPromises, mount, type VueWrapper } from "@vue/test-utils";
import { afterEach, beforeEach, describe, expect, it, vi } from "vitest";

import { answer, asked, sent, type Answers } from "@/__tests__/answer";
import { onePage } from "@/__tests__/onPage";
import { json } from "@/__tests__/staff";
import { fakeStripe } from "@/__tests__/stripe";
import { autopayOff, autopayOn, said as agreeTo, visa } from "@/features/portal-autopay/__tests__/autopay";
import type { Autopay } from "@/features/portal-autopay/api";
import TurnOnModal from "@/features/portal-autopay/components/TurnOnModal.vue";
import type { SavedMethod } from "@/features/portal-pay/api";
import { stripeFor } from "@/features/portal-pay/stripe";
import { care, hosting, line, today } from "@/features/portal-subscriptions/__tests__/subscriptions";
import type { SubscriptionPage } from "@/features/portal-subscriptions/api";
import { useToastsStore } from "@/stores/toasts";
import { leaveFor } from "@/utils/leave";

vi.mock("@/features/portal-pay/stripe", () => ({ stripeFor: vi.fn() }));
vi.mock("@/utils/leave", () => ({ leaveFor: vi.fn() }));

const fetchMock = vi.fn<typeof fetch>();
let wrapper: VueWrapper | null = null;
beforeEach(() => {
  vi.stubGlobal("fetch", fetchMock);
});
afterEach(() => {
  wrapper?.unmount();
  wrapper = null;
  fetchMock.mockReset();
  vi.mocked(stripeFor).mockReset();
  vi.mocked(leaveFor).mockClear();
  vi.unstubAllGlobals();
  document.body.innerHTML = "";
});

const carePage: SubscriptionPage = { ...care, invoices: [], this_year: 12, today };
const PUT = "PUT /portal/autopay";
const SAVE = "POST /portal/payment-methods";
const issued = "on the day it is issued";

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
const modal = (n: number) => new DOMWrapper(document.body.querySelectorAll<HTMLElement>(".modal")[n]!);
const dialog = () => modal(0);
async function once(m: DOMWrapper<HTMLElement>, event: "shown.bs.modal" | "hidden.bs.modal"): Promise<void> {
  await new Promise<void>((resolve) => m.element.addEventListener(event, () => resolve(), { once: true }));
  await flushPromises();
}

async function open(autopay: Autopay, more: Answers = {}, sub = carePage): Promise<VueWrapper> {
  answer(fetchMock, more);
  wrapper = mount(TurnOnModal, {
    props: { open: false, autopay, sub, business: "Fjord Works" },
    global: { plugins: [onePage()] },
  });
  await flushPromises();
  const shown = once(dialog(), "shown.bs.modal");
  await wrapper.setProps({ open: true });
  await shown;
  return wrapper;
}
// rows are the ways to pay offered, as they read; days, the days autopay can charge on.
const rows = () =>
  dialog()
    .findAll(".bc-method")
    .map((r) => said(r));
const days = () =>
  dialog()
    .get("fieldset")
    .findAll(".form-check")
    .map((c) => said(c));
const agree = () => said(dialog().get('[data-test="agree"]'));
const submit = async () => {
  await dialog().get("form").trigger("submit");
  await flushPromises();
};
async function typeCard(number = "4242 4242 4242 4242"): Promise<void> {
  await dialog().get('input[autocomplete="cc-number"]').setValue(number);
  await dialog().get('input[autocomplete="cc-exp"]').setValue("12 / 30");
  await dialog().get('input[autocomplete="cc-csc"]').setValue("123");
  await dialog().get('input[autocomplete="postal-code"]').setValue("04101");
}
const toasts = () => useToastsStore().items.map((t) => [t.kind, t.message]);

describe("turning autopay on", () => {
  it("offers the saved cards, or a new one, when it charges, and the words agreed to, which follow the choice", async () => {
    await open({ ...autopayOn, status: "off", method: null, agreement: null });
    expect(dialog().get(".modal-title").text()).toBe("Pay Website care automatically");
    expect(said(dialog().get(".modal-body > p"))).toBe(
      "Each invoice of this subscription is paid by itself, starting with the next: $950.00.",
    );
    expect(rows()).toEqual([
      "VISA Visa ••4242 Expires 12/30 · saved +3% fee",
      "A new card or bank account Saved by Stripe. A card adds the 3% fee; a bank account has none",
    ]);
    expect(days()).toEqual([
      "The day each invoice is issued · next Jan 1, 2027",
      "Its due date, 15 days later · next Jan 16, 2027",
    ]);
    expect(dialog().text()).toContain("Nothing is charged now.");
    expect(agree()).toBe(`What you agree to ${agreeTo("Visa ••4242", issued).replace("\n\n", " ")}`);

    await dialog().get("fieldset").findAll("input")[1]!.setValue(true);
    expect(agree()).toContain(
      "You let Fjord Works charge Visa ••4242 for each of your subscription invoices on its due date.",
    );
    await dialog().findAll(".bc-method input")[1]!.setValue(true);
    expect(agree()).toContain(
      "charge this card or bank account for each of your subscription invoices on its due date.",
    );
    expect(dialog().find(".bc-payel").exists()).toBe(true);
    expect(dialog().text()).toContain("Saved for autopay. Nothing is charged now.");
    // Back on the saved one, the field goes and the words are its own again.
    await dialog().findAll(".bc-method input")[0]!.setValue(true);
    expect(dialog().find(".bc-payel").exists()).toBe(false);
    expect(agree()).toContain("charge Visa ••4242 for each of your subscription invoices on its due date.");
  });

  it("agrees to a saved card, and says autopay is on", async () => {
    await open({ ...autopayOn, status: "off", method: null, agreement: null }, { [PUT]: autopayOn });
    await submit();
    expect(sent(fetchMock, PUT)).toEqual({
      method_id: visa.id,
      charge_on: "issued",
      words: agreeTo("Visa ••4242", issued),
    });
    expect(wrapper!.emitted("changed")).toEqual([[autopayOn]]);
    expect(toasts()).toEqual([["success", "Autopay is on. Visa ••4242 pays each invoice of this subscription."]]);
  });

  it("agrees once, however quickly Turn on autopay is pressed again", async () => {
    await open({ ...autopayOn, status: "off", method: null, agreement: null }, { [PUT]: autopayOn });
    void dialog().get("form").trigger("submit");
    await submit();
    expect(asked(fetchMock)).toEqual([PUT]);
    expect(wrapper!.emitted("changed")).toHaveLength(1);
  });

  it("says why a saved card was not agreed to, with the words it had", async () => {
    await open(
      { ...autopayOn, status: "off", method: null, agreement: null },
      { [PUT]: () => json({ error: "That card or bank account is no longer saved.", code: "not_found" }, 404) },
    );
    const words = agree();
    await submit();
    expect(said(dialog().get(".alert-danger"))).toBe("That card or bank account is no longer saved.");
    expect(agree()).toBe(words);
    expect(dialog().classes()).toContain("show");
    expect(wrapper!.emitted("changed")).toBeUndefined();
  });

  it("shows the words as they are now when they changed, to agree to again", async () => {
    await open(
      { ...autopayOn, status: "off", method: null, agreement: null },
      {
        [PUT]: () =>
          json(
            {
              error: "What you agree to has changed. Read it again before you turn autopay on.",
              code: "words_changed",
              details: { words: "I agree to be charged." },
            },
            409,
          ),
      },
    );
    await submit();
    expect(agree()).toBe("What you agree to I agree to be charged.");
    expect(said(dialog().get(".alert-danger"))).toBe(
      "What you agree to has changed. Read it again before you turn autopay on.",
    );
    answer(fetchMock, { [PUT]: autopayOn });
    await submit();
    expect(sent(fetchMock, PUT)).toEqual({ method_id: visa.id, charge_on: "issued", words: "I agree to be charged." });
  });

  it("saves a new card for autopay, agreed as it is saved", async () => {
    await open(autopayOff, { [SAVE]: { ...visa, id: 4 }, "GET /portal/autopay": autopayOn });
    expect(rows()).toEqual(["Card or bank account Saved by Stripe. A card adds the 3% fee; a bank account has none"]);
    await typeCard();
    await submit();
    expect(sent(fetchMock, SAVE)).toEqual({
      method: "card",
      token: "ctok_dev_4242424242424242_12_2030",
      replaces: 0,
      autopay: { charge_on: "issued", words: agreeTo("this card or bank account", issued) },
    });
    expect(asked(fetchMock)).toEqual([SAVE, "GET /portal/autopay"]);
    expect(wrapper!.emitted("changed")).toEqual([[autopayOn]]);
  });

  it("saves a bank account for autopay from its own tab, in the same words", async () => {
    await open(autopayOff, { [SAVE]: { ...visa, id: 4 }, "GET /portal/autopay": autopayOn });
    const words = agree();
    await dialog().findAll(".bc-paytab input")[1]!.setValue(true);
    expect(agree()).toBe(words);
    const [routing, account] = dialog().findAll(".bc-payel input.form-control");
    await routing!.setValue("110000000");
    await account!.setValue("000123456789");
    await submit();
    expect(sent(fetchMock, SAVE)).toMatchObject({
      method: "bank_account",
      token: "ctok_dev_bank_110000000_000123456789",
      autopay: { charge_on: "issued", words: agreeTo("this card or bank account", issued) },
    });
  });

  it("sends nothing until the card is typed right", async () => {
    await open(autopayOff);
    await submit();
    expect(dialog().findAll(".invalid-feedback")).toHaveLength(4);
    expect(asked(fetchMock)).toEqual([]);
    expect(dialog().get(".modal-footer button[type=submit]").attributes("disabled")).toBeUndefined();
  });

  it("reads autopay again when the ways to pay it have changed since", async () => {
    const now: Autopay = { ...autopayOff, kinds: ["bank_account"] };
    await open(autopayOff, {
      [SAVE]: () => json({ error: "Choose a way to pay that is offered.", code: "validation_failed" }, 422),
      "GET /portal/autopay": now,
    });
    await typeCard();
    await submit();
    expect(asked(fetchMock)).toEqual([SAVE, "GET /portal/autopay"]);
    expect(wrapper!.emitted("changed")).toEqual([[now]]);
    expect(said(dialog().get(".alert-danger"))).toBe("Choose a way to pay that is offered.");
  });

  it("shows the words as they are now when they changed while a new card was being saved", async () => {
    await open(autopayOff, {
      [SAVE]: () =>
        json(
          {
            error: "What you agree to has changed. Read it again before you turn autopay on.",
            code: "words_changed",
            details: { words: "I agree to be charged." },
          },
          409,
        ),
    });
    await typeCard();
    await submit();
    expect(agree()).toBe("What you agree to I agree to be charged.");
    expect(dialog().text()).toContain("What you agree to has changed.");
  });

  it("says the first invoice for one that has not started, the day an Admin fixed, and nothing to come", async () => {
    await open({ ...autopayOn, fixed: true, charge_on: "due" }, {}, { ...hosting, invoices: [], this_year: 0, today });
    expect(said(dialog().get(".modal-body > p"))).toMatch(
      /^Each invoice of this subscription is paid by itself, starting with the first: /,
    );
    expect(said(dialog().get("fieldset"))).toBe("When it charges Fjord Works charges every invoice on its due date.");
    await wrapper!.setProps({ business: "" });
    expect(said(dialog().get("fieldset"))).toBe("When it charges Every invoice is charged on its due date.");
    wrapper!.unmount();
    document.body.innerHTML = "";
    await open(autopayOn, {}, { ...carePage, next: null });
    expect(said(dialog().get(".modal-body > p"))).toBe("Each invoice of this subscription is paid by itself.");
  });

  it("says the setup a quote bills with the first invoice, or the next, and what each after it comes to", async () => {
    const next = {
      ...care.next!,
      lines: [line("Website care, January 2027", 7900), line("Website setup", 60000, true)],
      subtotal: 67900,
      total: 67900,
    };
    const cases: [SubscriptionPage, string][] = [
      [
        { ...carePage, status: "scheduled", amount: 7900, next },
        "Each invoice of this subscription is paid by itself, starting with the first: $679.00, with the setup from the quote. After that, $79.00 a month.",
      ],
      [
        { ...carePage, amount: 7900, every_count: 3, next },
        "Each invoice of this subscription is paid by itself, starting with the next: $679.00, with the setup from the quote. After that, $79.00 a quarter.",
      ],
    ];
    for (const [page, words] of cases) {
      await open(autopayOn, {}, page);
      expect(said(dialog().get(".modal-body > p"))).toBe(words);
      wrapper!.unmount();
      document.body.innerHTML = "";
    }
  });

  it("leaves out a saved card that has run out, as Pay does", async () => {
    await open({ ...autopayOn, status: "off", methods: [{ ...visa, id: 5, last4: "0005", exp_year: 2020 }, visa] });
    expect(rows()).toEqual([
      "VISA Visa ••4242 Expires 12/30 · saved +3% fee",
      "A new card or bank account Saved by Stripe. A card adds the 3% fee; a bank account has none",
    ]);
    expect(dialog().get<HTMLInputElement>(".bc-method input:checked").element.value).toBe(String(visa.id));
  });

  it("offers a new card alone where no bank account can be saved for autopay", async () => {
    await open({ ...autopayOn, status: "off", kinds: ["card"] });
    expect(rows()).toEqual([
      "VISA Visa ••4242 Expires 12/30 · saved +3% fee",
      "A new card Saved by Stripe. A card adds the 3% fee",
    ]);
    wrapper!.unmount();
    document.body.innerHTML = "";
    // With none saved, it is not called new.
    await open({ ...autopayOff, kinds: ["card"] });
    expect(rows()).toEqual(["Card Saved by Stripe. A card adds the 3% fee"]);
  });

  it("says nothing of fees to a customer whose processing fees are waived", async () => {
    const ledyard: SavedMethod = {
      ...visa,
      id: 4,
      method: "bank_account",
      brand: "",
      bank: "Ledyard Bank",
      last4: "3307",
      exp_month: 0,
      exp_year: 0,
    };
    // The server's words, which say nothing of a fee to them either.
    const free = (what: string) => ({
      issued: agreeTo(what, issued, false),
      due: agreeTo(what, "on its due date", false),
    });
    await open({
      ...autopayOn,
      status: "off",
      method: null,
      agreement: null,
      methods: [visa, ledyard],
      card_fee: { percent: 0, fixed: 0 },
      fees_off: true,
      words: {
        card: free("this card"),
        bank_account: free("this bank account"),
        either: free("this card or bank account"),
        "3": free("Visa ••4242"),
        "4": free("Ledyard Bank ••3307"),
      },
    });
    expect(rows()).toEqual([
      "VISA Visa ••4242 Expires 12/30 · saved",
      "Ledyard Bank ••3307 US bank account · saved",
      "A new card or bank account Saved by Stripe",
    ]);
    await dialog().findAll(".bc-method input")[2]!.setValue(true);
    expect(
      dialog()
        .findAll(".bc-paytab")
        .map((t) => said(t)),
    ).toEqual(["Card", "US bank account"]);
    expect(dialog().text()).not.toMatch(/fee/i);
  });
});

// Autopay, off, where a PayPal account can be saved for it too, with PayPal's 3.5% fee beside the card's 3%: the words
// for a new card or bank account name all three, as the drawing's do, and a new PayPal account's name it alone.
const due = "on its due date";
const flat = (w: string) => w.replace(/\n\n/g, " ");
const anySaid = (when: string): string =>
  `You let Fjord Works charge this card, bank account or PayPal account for each of your subscription invoices ${when}. You can turn this off at any time in the portal.` +
  "\n\nA 3% card fee is added to each card payment, and 3.5% to each PayPal payment. A bank account has none.";
const palSaid = (when: string): string =>
  `You let Fjord Works charge this PayPal account for each of your subscription invoices ${when}. You can turn this off at any time in the portal.` +
  "\n\nA 3.5% processing fee is added to each PayPal payment.";
const palOff: Autopay = {
  ...autopayOff,
  kinds: ["card", "paypal", "bank_account"],
  paypal_fee: { percent: 3.5, fixed: 0 },
  words: {
    ...autopayOff.words,
    either: { issued: anySaid(issued), due: anySaid(due) },
    paypal: { issued: palSaid(issued), due: palSaid(due) },
  },
};
// Blue Heron Inn's PayPal account, and a bank account, saved.
const stay: SavedMethod = {
  id: 12,
  method: "paypal",
  brand: "",
  bank: "",
  last4: "",
  exp_month: 0,
  exp_year: 0,
  email: "stay@blueheroninn.example",
  saved_at: "2026-12-03T15:21:00Z",
};
const ledyard: SavedMethod = { ...stay, id: 8, method: "bank_account", bank: "Ledyard Bank", last4: "3307", email: "" };
const PAYPAL_PAGE = "https://billing.fjord.example/stand-in/paypal/STDEV4A2F09C1";
const opensPayPal = () =>
  json(
    {
      error: "PayPal opens, to save your PayPal account.",
      code: "payment_requires_action",
      details: { approve_url: PAYPAL_PAGE, setup: "ref-care" },
    },
    402,
  );
const palButton = () => dialog().get("button.bc-portal-paypal");
const chosen = () => dialog().get<HTMLInputElement>(".bc-method input:checked").element.value;
const footer = () =>
  dialog()
    .findAll(".modal-footer button")
    .map((b) => said(b));

describe("turning autopay on with a PayPal account", () => {
  it("offers a PayPal account under a new card or bank account, as the drawing's rows, in words naming all three", async () => {
    await open(palOff);
    expect(rows()).toEqual([
      "Card or bank account Saved by Stripe. A card adds the 3% fee; a bank account has none",
      "PayPal Saved by PayPal, which asks you to agree. Adds the 3.5% fee",
    ]);
    expect(chosen()).toBe("0");
    expect(dialog().find(".bc-payel").exists()).toBe(true);
    expect(agree()).toBe(`What you agree to ${flat(anySaid(issued))}`);
    expect(dialog().find("button.bc-portal-paypal").exists()).toBe(false);
    expect(footer()).toEqual(["Cancel", "Turn on autopay"]);
  });

  it("leaves for PayPal's page to save one, with the day and the words agreed to, from this subscription", async () => {
    await open(palOff, { [SAVE]: opensPayPal });
    await dialog().findAll(".bc-method input")[1]!.setValue(true);
    // PayPal's page takes the account, so the field goes, and PayPal's button takes Turn on autopay's place.
    expect(dialog().find(".bc-payel").exists()).toBe(false);
    expect(dialog().text()).not.toContain("Saved for autopay.");
    expect(said(dialog().findAll(".modal-body > p")[1]!)).toBe(
      "PayPal opens. Sign in there, and agree that Fjord Works may charge your PayPal account. Nothing is charged now.",
    );
    expect(agree()).toBe(`What you agree to ${flat(palSaid(issued))}`);
    await dialog().get("fieldset").findAll("input")[1]!.setValue(true);
    expect(agree()).toBe(`What you agree to ${flat(palSaid(due))}`);
    expect(palButton().attributes("aria-label")).toBe("Save with PayPal");
    expect(said(dialog().findAll(".modal-body > p").at(-1)!)).toBe(
      "Then you come back here. PayPal keeps the account; Fjord Works sees only its address.",
    );
    expect(footer()).toEqual(["Cancel"]);

    await palButton().trigger("click");
    await flushPromises();
    expect(sent(fetchMock, SAVE)).toEqual({
      method: "paypal",
      token: "",
      replaces: 0,
      autopay: { charge_on: "due", words: palSaid(due) },
      subscription: care.id,
    });
    expect(leaveFor).toHaveBeenCalledWith(PAYPAL_PAGE);
    // It waits until the browser has gone.
    expect(palButton().attributes("aria-busy")).toBe("true");
  });

  it("chooses PayPal first while nothing else can be saved, and says it without a fee or a name when there is none", async () => {
    await open({ ...palOff, ready: false, paypal_fee: { percent: 0, fixed: 0 } });
    expect(rows()).toEqual(["PayPal Saved by PayPal, which asks you to agree"]);
    expect(chosen()).toBe("-1");
    await wrapper!.setProps({ business: "" });
    expect(said(dialog().findAll(".modal-body > p")[1]!)).toBe(
      "PayPal opens. Sign in there, and agree that your PayPal account may be charged. Nothing is charged now.",
    );
    expect(said(dialog().findAll(".modal-body > p").at(-1)!)).toBe(
      "Then you come back here. PayPal keeps the account; staff see only its address.",
    );
  });

  it("offers PayPal alone where autopay may charge nothing else", async () => {
    await open({ ...palOff, kinds: ["paypal"] });
    expect(rows()).toEqual(["PayPal Saved by PayPal, which asks you to agree. Adds the 3.5% fee"]);
    expect(chosen()).toBe("-1");
    expect(dialog().find(".bc-payel").exists()).toBe(false);
    expect(footer()).toEqual(["Cancel"]);
  });

  it("offers the PayPal account saved, by its address and with its fee, and no other", async () => {
    const words = { issued: "I agree to PayPal.", due: "I agree to PayPal later." };
    await open({ ...palOff, methods: [stay, ledyard], words: { ...palOff.words, "12": words } }, { [PUT]: autopayOn });
    expect(rows()).toEqual([
      "PayPal stay@blueheroninn.example · saved +3.5% fee",
      "Ledyard Bank ••3307 US bank account · saved No fee",
      "A new card or bank account Saved by Stripe. A card adds the 3% fee; a bank account has none",
    ]);
    expect(dialog().get(".bc-method .small").classes()).toContain("text-break");
    expect(chosen()).toBe("12");
    expect(agree()).toBe("What you agree to I agree to PayPal.");
    await submit();
    expect(sent(fetchMock, PUT)).toEqual({ method_id: 12, charge_on: "issued", words: "I agree to PayPal." });
    wrapper!.unmount();
    document.body.innerHTML = "";
    // Without PayPal's fee there is nothing beside it.
    await open({ ...palOff, paypal_fee: { percent: 0, fixed: 0 }, methods: [stay] });
    expect(rows()[0]).toBe("PayPal stay@blueheroninn.example · saved");
  });

  it("reads autopay again when the words changed, for them as they are now", async () => {
    await open(palOff, {
      [SAVE]: () =>
        json(
          {
            error: "What you agree to has changed. Read it again before you turn autopay on.",
            code: "words_changed",
            details: { words: "I agree to be charged." },
          },
          409,
        ),
      "GET /portal/autopay": palOff,
    });
    await dialog().findAll(".bc-method input")[1]!.setValue(true);
    await palButton().trigger("click");
    await flushPromises();
    expect(asked(fetchMock)).toEqual([SAVE, "GET /portal/autopay"]);
    expect(wrapper!.emitted("changed")).toEqual([[palOff]]);
    expect(said(dialog().get(".alert-danger"))).toBe(
      "What you agree to has changed. Read it again before you turn autopay on.",
    );
    expect(leaveFor).not.toHaveBeenCalled();
  });
});

// A new card its bank wants approved: the bank's window is the development stand-in's, over the page with this one put
// away, as over Payment methods.
const BANK = "POST /dev/authentications";
const CARD_SETUP = "POST /portal/payment-methods/setups/seti_1";
const approval = () =>
  json(
    {
      error: "Your bank wants you to approve this card.",
      code: "payment_requires_action",
      details: { client_secret: "seti_1_secret_2", setup: "seti_1" },
    },
    402,
  );
const bankWindow = () => modal(1);
// The stand-in's card whose bank asks for approval.
const ASKS = "4000 0025 0000 3155";

describe("a card for autopay the bank wants approved", () => {
  // Off, with a Visa saved, which the window opens on.
  const withVisa: Autopay = { ...autopayOn, status: "off", method: null, agreement: null };
  // A new card chosen in place of the Visa, on its due date, and typed: what the window is put away with.
  async function another(): Promise<void> {
    await dialog().findAll(".bc-method input")[1]!.setValue(true);
    await dialog().get("fieldset").findAll("input")[1]!.setValue(true);
    await typeCard(ASKS);
    const shown = once(bankWindow(), "shown.bs.modal");
    await submit();
    await shown;
  }
  const isAsItWas = () => {
    expect(chosen()).toBe("0");
    expect(dialog().get<HTMLInputElement>("fieldset input:checked").element.value).toBe("due");
    expect(dialog().get<HTMLInputElement>('input[autocomplete="cc-number"]').element.value).toBe(ASKS);
  };

  it("puts the window away for the bank's, and turns autopay on once the card is approved", async () => {
    await open(autopayOff, {
      [SAVE]: approval,
      [BANK]: () => new Response(null, { status: 204 }),
      [CARD_SETUP]: { ...visa, id: 4 },
      "GET /portal/autopay": autopayOn,
    });
    await typeCard(ASKS);
    const away = once(dialog(), "hidden.bs.modal");
    const shown = once(bankWindow(), "shown.bs.modal");
    await submit();
    await away;
    await shown;
    expect(bankWindow().get(".modal-title").text()).toBe("Approve this card");
    const hidden = once(bankWindow(), "hidden.bs.modal");
    await bankWindow().get("form").trigger("submit");
    await hidden;
    await flushPromises();
    expect(sent(fetchMock, BANK)).toEqual({ client_secret: "seti_1_secret_2", approve: true });
    // What was agreed to goes with the card, asked after once it is approved.
    expect(sent(fetchMock, CARD_SETUP)).toEqual({
      replaces: 0,
      autopay: { charge_on: "issued", words: agreeTo("this card or bank account", issued) },
    });
    expect(wrapper!.emitted("changed")).toEqual([[autopayOn]]);
    expect(toasts()).toEqual([["success", "Autopay is on. Visa ••4242 pays each invoice of this subscription."]]);
    expect(dialog().classes()).not.toContain("show");
  });

  it("comes back as it was, saying the card wasn't approved, once the bank's window is closed unanswered", async () => {
    await open(withVisa, { [SAVE]: approval });
    await another();
    const back = once(dialog(), "shown.bs.modal");
    await bankWindow().get(".btn-close").trigger("click");
    await back;
    expect(said(dialog().get(".alert-danger"))).toBe(
      "The card wasn't approved. Nothing was saved. Save it again to approve it, or try another card.",
    );
    isAsItWas();
    // Closed, and opened again from the page, it starts afresh.
    await wrapper!.setProps({ open: false });
    await once(dialog(), "hidden.bs.modal");
    const shown = once(dialog(), "shown.bs.modal");
    await wrapper!.setProps({ open: true });
    await shown;
    expect(dialog().find(".alert-danger").exists()).toBe(false);
    expect(chosen()).toBe(String(visa.id));
  });

  it("comes back as it was, marking the card the bank refused", async () => {
    await open(withVisa, {
      [SAVE]: approval,
      [BANK]: () => new Response(null, { status: 204 }),
      [CARD_SETUP]: () =>
        json(
          {
            error: "Your card wasn't approved. Nothing was saved.",
            code: "payment_failed",
            details: { code: "setup_intent_authentication_failure" },
          },
          402,
        ),
    });
    await another();
    const back = once(dialog(), "shown.bs.modal");
    await bankWindow().findAll(".modal-footer button")[0]!.trigger("click");
    await back;
    expect(sent(fetchMock, BANK)).toEqual({ client_secret: "seti_1_secret_2", approve: false });
    expect(said(dialog().get(".alert-danger"))).toBe(
      "The card wasn't approved. Your bank didn't approve it, and nothing was saved. Try another card.",
    );
    expect(dialog().get('input[autocomplete="cc-number"]').classes()).toContain("is-invalid");
    isAsItWas();
  });

  it("comes back with the words as they are now, when they changed while the bank was asked", async () => {
    await open(withVisa, {
      [SAVE]: approval,
      [BANK]: () => new Response(null, { status: 204 }),
      [CARD_SETUP]: () =>
        json(
          {
            error: "What you agree to has changed. Read it again before you turn autopay on.",
            code: "words_changed",
            details: { words: "I agree to be charged." },
          },
          409,
        ),
    });
    await another();
    const back = once(dialog(), "shown.bs.modal");
    await bankWindow().get("form").trigger("submit");
    await back;
    expect(said(dialog().get(".alert-danger"))).toBe(
      "What you agree to has changed. Read it again before you turn autopay on.",
    );
    expect(agree()).toBe("What you agree to I agree to be charged.");
    isAsItWas();
  });

  it("is approved with Stripe.js under Stripe, and comes back to say when that can't be loaded", async () => {
    const fake = fakeStripe();
    vi.mocked(stripeFor).mockResolvedValue(fake.stripe);
    const onStripe: Autopay = { ...autopayOff, provider: "stripe", publishable_key: "pk_test_51Pharbor" };
    await open(onStripe, { [SAVE]: approval });
    await flushPromises();
    // Nothing can be agreed to until Stripe has drawn its field.
    const turnOn = () => dialog().get(".modal-footer button[type=submit]");
    expect(turnOn().attributes("disabled")).toBeDefined();
    await submit();
    expect(asked(fetchMock)).toEqual([]);
    fake.ready();
    await flushPromises();
    expect(turnOn().attributes("disabled")).toBeUndefined();

    vi.mocked(stripeFor).mockResolvedValue(null);
    const back = once(dialog(), "shown.bs.modal");
    await submit();
    await back;
    expect(sent(fetchMock, SAVE)).toMatchObject({ method: "card", token: "ctok_1Harbor" });
    expect(said(dialog().get(".alert-danger"))).toBe(
      "The card field couldn't be loaded from Stripe. Check your connection, and that nothing in your browser blocks " +
        "js.stripe.com, then try again.",
    );

    // Tried again, it is approved, and autopay is on.
    vi.mocked(stripeFor).mockResolvedValue(fake.stripe);
    answer(fetchMock, { [SAVE]: approval, [CARD_SETUP]: { ...visa, id: 4 }, "GET /portal/autopay": autopayOn });
    const gone = once(dialog(), "hidden.bs.modal");
    await submit();
    await gone;
    await flushPromises();
    expect(stripeFor).toHaveBeenLastCalledWith("pk_test_51Pharbor");
    expect(fake.stripe.handleNextAction).toHaveBeenCalledWith({ clientSecret: "seti_1_secret_2" });
    expect(wrapper!.emitted("changed")).toEqual([[autopayOn]]);
    expect(document.body.querySelectorAll(".modal")).toHaveLength(1);
  });
});
