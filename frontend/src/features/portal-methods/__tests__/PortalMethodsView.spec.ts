// SPDX-License-Identifier: Apache-2.0
import { DOMWrapper, flushPromises, mount, type VueWrapper } from "@vue/test-utils";
import { afterEach, beforeEach, describe, expect, it, vi } from "vitest";
import { createMemoryHistory, createRouter, type Router } from "vue-router";

import { answer, asked, sent, type Answers } from "@/__tests__/answer";
import { viewed } from "@/__tests__/portal";
import { json } from "@/__tests__/staff";
import { fakeStripe } from "@/__tests__/stripe";
import type { Methods } from "@/features/portal-methods/api";
import PortalMethodsView from "@/features/portal-methods/PortalMethodsView.vue";
import type { SavedMethod } from "@/features/portal-pay/api";
import { stripeFor } from "@/features/portal-pay/stripe";
import { useBusinessStore } from "@/stores/business";
import { usePortalSessionStore } from "@/stores/portalSession";
import { useToastsStore } from "@/stores/toasts";

vi.mock("@/features/portal-pay/stripe", () => ({ stripeFor: vi.fn() }));

const fetchMock = vi.fn<typeof fetch>();
let wrapper: VueWrapper | null = null;
beforeEach(() => {
  // The drawing's day, December 6, 2026.
  vi.useFakeTimers({ toFake: ["Date"] });
  vi.setSystemTime(new Date("2026-12-06T15:00:00Z"));
  vi.stubGlobal("fetch", fetchMock);
  vi.mocked(stripeFor).mockReturnValue(new Promise(() => {}));
});
afterEach(() => {
  wrapper?.unmount();
  wrapper = null;
  fetchMock.mockReset();
  vi.mocked(stripeFor).mockReset();
  vi.unstubAllGlobals();
  vi.useRealTimers();
});

// What Harbor & Pine Dental saved: a Visa, the newest, a bank account, and an American Express that ran out in
// October.
const visa: SavedMethod = {
  id: 9,
  method: "card",
  brand: "visa",
  bank: "",
  last4: "4242",
  exp_month: 4,
  exp_year: 2028,
  saved_at: "2026-12-03T15:04:00Z",
};
const ledyard: SavedMethod = {
  id: 8,
  method: "bank_account",
  brand: "",
  bank: "Ledyard Bank",
  last4: "3307",
  exp_month: 0,
  exp_year: 0,
  saved_at: "2026-11-20T15:04:00Z",
};
const amex: SavedMethod = {
  id: 4,
  method: "card",
  brand: "amex",
  bank: "",
  last4: "0005",
  exp_month: 10,
  exp_year: 2026,
  saved_at: "2025-06-02T15:04:00Z",
};
const mastercard: SavedMethod = {
  ...visa,
  id: 10,
  brand: "mastercard",
  last4: "4444",
  saved_at: "2026-12-06T15:00:00Z",
};
const bank: SavedMethod = { ...ledyard, id: 11, bank: "STRIPE TEST BANK", last4: "6789" };
// On a development server: the stand-in saves both ways, a card costs 3%, and $128.84 of card fees this year.
const harbor: Methods = {
  saved: [visa, ledyard, amex],
  ready: true,
  provider: "dev",
  publishable_key: "",
  currency: "USD",
  methods: ["card", "bank_account"],
  card_fee: { percent: 3, fixed: 0 },
  card_fees: 12884,
};
// Under Stripe, nothing saved yet.
const onStripe: Methods = { ...harbor, saved: [], provider: "stripe", publishable_key: "pk_test_51Pharbor" };

const GET = "GET /portal/payment-methods";
const SAVE = "POST /portal/payment-methods";
const SETUP = "POST /portal/payment-methods/setups/seti_1";
const BANK = "POST /dev/authentications";
// refusal is the server refusing with code, saying error, with details.
const refusal =
  (status: number, code: string, error: string, details: Record<string, unknown> = {}) =>
  () =>
    json({ error, code, details }, status);
const declinedWith = (code: string) =>
  refusal(402, "payment_failed", "Your card was declined. Nothing was saved.", { code });
const approval = refusal(402, "payment_requires_action", "Your bank wants you to approve this card.", {
  client_secret: "seti_1_secret_2",
  setup: "seti_1",
});

const Page = { template: "<p>page</p>" };
let router: Router;
async function open(methods: Methods | (() => Response) = harbor, more: Answers = {}, at = "/payment-methods") {
  useBusinessStore().facts = { name: "Fjord Works", email: "billing@fjord.example", phone: "", version: "1.0.0" };
  answer(fetchMock, { [GET]: methods, ...more });
  router = createRouter({
    history: createMemoryHistory(),
    routes: [
      { path: "/payment-methods", name: "portal-methods", component: PortalMethodsView },
      { path: "/", name: "portal-home", component: Page },
    ],
  });
  await router.push(at);
  wrapper = mount(PortalMethodsView, { global: { plugins: [router] } });
  await flushPromises();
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
const rows = (w: VueWrapper) => w.findAll(".bc-method").map((r) => said(r));
const button = (w: VueWrapper | DOMWrapper<Element>, name: string) =>
  w.findAll("button").find((b) => said(b) === name || b.attributes("aria-label") === name)!;
// The window one is saved in, and the stand-in's bank window, which the page puts over itself.
const modal = (n: number) => new DOMWrapper(document.body.querySelectorAll<HTMLElement>(".modal")[n]!);
const dialog = () => modal(0);
const bankWindow = () => modal(1);
// once is when a window next says it has opened or closed: Bootstrap takes a moment over each.
async function once(m: DOMWrapper<HTMLElement>, event: "shown.bs.modal" | "hidden.bs.modal"): Promise<void> {
  await new Promise<void>((resolve) => m.element.addEventListener(event, () => resolve(), { once: true }));
  await flushPromises();
}
async function add(w: VueWrapper, name: string): Promise<void> {
  const shown = once(dialog(), "shown.bs.modal");
  await button(w, name).trigger("click");
  await shown;
}
async function typeCard(number = "4242 4242 4242 4242"): Promise<void> {
  await dialog().get('input[autocomplete="cc-number"]').setValue(number);
  await dialog().get('input[autocomplete="cc-exp"]').setValue("12 / 30");
  await dialog().get('input[autocomplete="cc-csc"]').setValue("123");
  await dialog().get('input[autocomplete="postal-code"]').setValue("04101");
}
async function typeAccount(routing = "110000000", account = "000123456789"): Promise<void> {
  const [r, a] = dialog().findAll(".bc-payel input.form-control");
  await r!.setValue(routing);
  await a!.setValue(account);
}
async function saveNow(): Promise<void> {
  await dialog().get("form").trigger("submit");
  await flushPromises();
}
const toasts = () => useToastsStore().items.map((t) => [t.kind, t.message]);
const declinedAlert = () => said(dialog().get(".modal-body .alert-danger"));

describe("payment methods", () => {
  it("lists what is saved, the newest first, each to replace or remove, and the ways another can be saved", async () => {
    const w = await open();
    expect(w.get("h1").text()).toBe("Payment methods");
    expect(said(w.get(".bc-head"))).toContain("The cards and bank accounts you pay with.");
    expect(said(w.findAll(".card-header")[0]!)).toBe(
      "Saved Cards and bank accounts are kept by Stripe. Fjord Works sees only the brand and last four digits.",
    );
    expect(rows(w)).toEqual([
      "VISA Visa ••4242 Expires 04/28 · saved Dec 3 Replace Remove",
      "Ledyard Bank ••3307 US bank account · saved Nov 20 Replace Remove",
      "AMEX American Express ••0005 Expired Expired 10/26 · saved Jun 2, 2025 Replace Remove",
    ]);
    const first = w.findAll(".bc-method")[0]!;
    expect(first.findAll("button").map((b) => b.attributes("aria-label"))).toEqual([
      "Replace Visa ••4242",
      "Remove Visa ••4242",
    ]);
    expect(w.findAll(".card-body > .d-flex > button").map((b) => said(b))).toEqual([
      "Add a card",
      "Add a bank account",
    ]);
    // A bank account is saved, so nothing nudges to one.
    expect(w.text()).not.toContain("Skip the card fee");
    expect(
      w
        .findAll(".card")
        .at(-1)!
        .findAll("li")
        .map((li) => said(li)),
    ).toEqual([
      "Card and bank details go straight to Stripe, which keeps what you save. Fjord Works never sees a full card number.",
      "A card or bank account is saved here. Paying an invoice doesn't save what you pay with.",
      "A bank account is checked once with your bank, and then has no fee.",
      "Removing a method stops it being charged.",
    ]);
  });

  it("says nothing is saved yet, and nudges to a bank account while card fees were paid this year", async () => {
    let w = await open({ ...harbor, saved: [] });
    expect(said(w.get(".bc-empty"))).toBe(
      "Nothing saved yet Each invoice waits for you to pay it. Save a card or bank account, and pay with it next time without typing it in again.",
    );
    expect(said(w.findAll(".card")[1]!)).toBe(
      "Skip the card fee with a bank account You have paid $128.84 in card fees this year, 3% of each card payment. A bank account has no fee. Add one",
    );
    const shown = once(dialog(), "shown.bs.modal");
    await button(w, "Add one").trigger("click");
    await shown;
    expect(dialog().get(".modal-title").text()).toBe("Add a bank account");
    w.unmount();
    // No nudge with no card fees paid this year, with no card fee, or with no bank accounts to save.
    for (const methods of [
      { ...harbor, saved: [visa], card_fees: 0 },
      { ...harbor, saved: [visa], card_fee: { percent: 0, fixed: 0 } },
      { ...harbor, saved: [visa], methods: ["card"] } as Methods,
    ]) {
      w = await open(methods);
      expect(w.text()).not.toContain("Skip the card fee");
      w.unmount();
    }
    wrapper = null;
  });

  it("offers nothing to save while the provider takes none, and each one saved can still be removed", async () => {
    const w = await open({ ...harbor, ready: false });
    expect(rows(w)).toEqual([
      "VISA Visa ••4242 Expires 04/28 · saved Dec 3 Remove",
      "Ledyard Bank ••3307 US bank account · saved Nov 20 Remove",
      "AMEX American Express ••0005 Expired Expired 10/26 · saved Jun 2, 2025 Remove",
    ]);
    expect(button(w, "Add a card")).toBeUndefined();
    expect(said(w.get(".card-body > p.small"))).toBe(
      "Fjord Works doesn't take cards or bank accounts online yet, so none can be saved.",
    );
    expect(w.findAll(".card").at(-1)!.findAll("li")).toHaveLength(3);
  });

  it("says a card whose expiry is not known by when it was saved", async () => {
    const w = await open({ ...harbor, saved: [{ ...visa, exp_month: 0, exp_year: 0 }] });
    expect(rows(w)).toEqual(["VISA Visa ••4242 Saved Dec 3 Replace Remove"]);
  });

  it("says why when what is saved cannot be read, and tries again", async () => {
    const w = await open(refusal(503, "unavailable", "The database did not answer."));
    expect(said(w.get(".alert-danger"))).toBe("The database did not answer. Try again");
    answer(fetchMock, { [GET]: harbor });
    await w.get(".alert-danger button").trigger("click");
    await flushPromises();
    expect(rows(w)).toHaveLength(3);
  });
});

describe("saving one", () => {
  it("saves a card typed into the stand-in's field, saying so, and reads what is saved again", async () => {
    const w = await open(harbor, { [SAVE]: () => json(mastercard, 201) });
    await add(w, "Add a card");
    expect(dialog().get(".modal-title").text()).toBe("Add a card");
    expect(
      dialog()
        .findAll(".bc-paytab")
        .map((t) => said(t)),
    ).toEqual(["Card +3% fee", "US bank account No fee"]);
    expect(said(dialog().get(".modal-body > p.small"))).toBe(
      "Nothing is charged now. Stripe checks the card with your bank.",
    );
    expect(said(dialog().get('button[type="submit"]'))).toBe("Save card");
    await typeCard("5555 5555 5555 4444");
    const hidden = once(dialog(), "hidden.bs.modal");
    await saveNow();
    await hidden;
    expect(sent(fetchMock, SAVE)).toEqual({ method: "card", token: "ctok_dev_5555555555554444_12_2030", replaces: 0 });
    expect(toasts()).toEqual([["success", "Mastercard ••4444 is saved."]]);
    expect(asked(fetchMock)).toEqual([GET, SAVE, GET]);
    // The field goes with the window, and what was typed with it.
    expect(dialog().find('input[autocomplete="cc-number"]').exists()).toBe(false);
  });

  it("saves a bank account from the stand-in's field, the window following the way chosen", async () => {
    const w = await open(harbor, { [SAVE]: () => json(bank, 201) });
    await add(w, "Add a bank account");
    expect(dialog().get(".modal-title").text()).toBe("Add a bank account");
    expect(said(dialog().get(".modal-body > p.small"))).toBe(
      "Nothing is charged now. Stripe checks the account with your bank.",
    );
    await dialog().findAll(".bc-paytab input")[0]!.setValue();
    expect(dialog().get(".modal-title").text()).toBe("Add a card");
    expect(said(dialog().get('button[type="submit"]'))).toBe("Save card");
    await dialog().findAll(".bc-paytab input")[1]!.setValue();
    expect(said(dialog().get('button[type="submit"]'))).toBe("Save bank account");
    await typeAccount();
    await saveNow();
    expect(sent(fetchMock, SAVE)).toEqual({
      method: "bank_account",
      token: "ctok_dev_bank_110000000_000123456789",
      replaces: 0,
    });
    expect(toasts()).toEqual([["success", "STRIPE TEST BANK ••6789 is saved."]]);
  });

  it("replaces one with another, saying what the new one takes the place of", async () => {
    const w = await open(harbor, { [SAVE]: () => json(mastercard, 201) });
    await add(w, "Replace Visa ••4242");
    expect(dialog().get(".modal-title").text()).toBe("Replace Visa ••4242");
    expect(said(dialog().get(".modal-body > p"))).toBe("Once the new one is saved, Visa ••4242 is removed.");
    await typeCard("5555 5555 5555 4444");
    await saveNow();
    expect(sent(fetchMock, SAVE)).toMatchObject({ method: "card", replaces: 9 });
    expect(toasts()).toEqual([["success", "Mastercard ••4444 is saved, in place of Visa ••4242."]]);
  });

  it("opens a bank account to be replaced on its own tab, or the first offered when bank accounts are not", async () => {
    let w = await open();
    await add(w, "Replace Ledyard Bank ••3307");
    expect(dialog().get(".bc-paytab.on").text()).toContain("US bank account");
    w.unmount();
    w = await open({ ...harbor, methods: ["card"] });
    await add(w, "Replace Ledyard Bank ••3307");
    expect(
      dialog()
        .findAll(".bc-paytab")
        .map((t) => said(t)),
    ).toEqual(["Card +3% fee"]);
    expect(dialog().get(".modal-title").text()).toBe("Replace Ledyard Bank ••3307");
  });

  it("sends nothing until the card is typed right", async () => {
    const w = await open();
    await add(w, "Add a card");
    await saveNow();
    expect(dialog().findAll(".invalid-feedback").length).toBe(4);
    expect(asked(fetchMock)).toEqual([GET]);
  });

  it("says in the window a card the bank declined, marking its number, and forgets it once the window is closed", async () => {
    const w = await open(harbor, { [SAVE]: declinedWith("expired_card") });
    await add(w, "Add a card");
    await typeCard();
    await saveNow();
    expect(declinedAlert()).toBe(
      "Your card was declined. Your bank said it has expired, and nothing was saved. Try another card.",
    );
    expect(dialog().get('input[autocomplete="cc-number"]').classes()).toContain("is-invalid");
    expect(toasts()).toEqual([]);
    const hidden = once(dialog(), "hidden.bs.modal");
    await button(dialog(), "Cancel").trigger("click");
    await hidden;
    await add(w, "Add a card");
    expect(dialog().find(".modal-body .alert-danger").exists()).toBe(false);
    expect(dialog().get<HTMLInputElement>('input[autocomplete="cc-number"]').element.value).toBe("");
  });

  it("says in the window card or bank details the provider could not use", async () => {
    const w = await open(harbor, {
      [SAVE]: refusal(422, "card_details", "Those details can't be used. Give them again."),
    });
    await add(w, "Add a card");
    await typeCard();
    await saveNow();
    expect(declinedAlert()).toBe(
      "Those card details can't be used. Nothing was saved. Type them in again, or try another card.",
    );
    await dialog().findAll(".bc-paytab input")[1]!.setValue();
    await typeAccount();
    await saveNow();
    expect(declinedAlert()).toBe(
      "Those bank details can't be used. Nothing was saved. Try again, or another bank account.",
    );
  });

  it("says in the window, in the server's words, what else went wrong, and reads again what has changed", async () => {
    const w = await open(harbor, {
      [SAVE]: refusal(503, "unavailable", "Cards and bank accounts can't be saved just now. Try again later."),
    });
    await add(w, "Add a card");
    await typeCard();
    await saveNow();
    expect(said(dialog().get(".modal-body .alert-danger.small"))).toBe(
      "Cards and bank accounts can't be saved just now. Try again later.",
    );
    answer(fetchMock, {
      [GET]: harbor,
      [SAVE]: refusal(422, "validation_failed", "Choose a way to pay that is offered."),
    });
    await saveNow();
    expect(said(dialog().get(".modal-body .alert-danger.small"))).toBe("Choose a way to pay that is offered.");
    expect(asked(fetchMock).slice(-2)).toEqual([SAVE, GET]);
  });
});

describe("a card the bank wants approved", () => {
  it("puts the window away for the stand-in's bank window, and saves the card once it is approved", async () => {
    const w = await open(harbor, {
      [SAVE]: approval,
      [BANK]: () => new Response(null, { status: 204 }),
      [SETUP]: visa,
    });
    await add(w, "Replace Ledyard Bank ••3307");
    await dialog().findAll(".bc-paytab input")[0]!.setValue();
    await typeCard("4000 0025 0000 3155");
    const away = once(dialog(), "hidden.bs.modal");
    const shown = once(bankWindow(), "shown.bs.modal");
    await saveNow();
    await away;
    await shown;
    expect(bankWindow().get(".modal-title").text()).toBe("Approve this card");
    expect(said(bankWindow().get(".modal-body"))).toBe(
      "Fjord Works asks to keep your card on file. Nothing is charged now. This stands in for your bank's own window on a development server. No real money moves.",
    );
    const hidden = once(bankWindow(), "hidden.bs.modal");
    await bankWindow().get("form").trigger("submit");
    await hidden;
    await flushPromises();
    expect(sent(fetchMock, BANK)).toEqual({ client_secret: "seti_1_secret_2", approve: true });
    expect(sent(fetchMock, SETUP)).toEqual({ replaces: 8 });
    expect(toasts()).toEqual([["success", "Visa ••4242 is saved, in place of Ledyard Bank ••3307."]]);
    expect(dialog().classes()).not.toContain("show");
    expect(dialog().find(".bc-payel").exists()).toBe(false);
  });

  it("brings the window back to say a card the bank's window refused wasn't approved", async () => {
    const w = await open(harbor, {
      [SAVE]: approval,
      [BANK]: () => new Response(null, { status: 204 }),
      [SETUP]: declinedWith("payment_intent_authentication_failure"),
    });
    await add(w, "Add a card");
    await typeCard("4000 0025 0000 3155");
    const shown = once(bankWindow(), "shown.bs.modal");
    await saveNow();
    await shown;
    const back = once(dialog(), "shown.bs.modal");
    await bankWindow().findAll(".modal-footer button")[0]!.trigger("click");
    await back;
    expect(sent(fetchMock, BANK)).toEqual({ client_secret: "seti_1_secret_2", approve: false });
    expect(declinedAlert()).toBe(
      "The card wasn't approved. Your bank didn't approve it, and nothing was saved. Try another card.",
    );
    // What was typed is still there, marked.
    expect(dialog().get('input[autocomplete="cc-number"]').classes()).toContain("is-invalid");
  });

  it("brings the window back to say a card whose bank's window was closed unanswered wasn't approved", async () => {
    const w = await open(harbor, { [SAVE]: approval });
    await add(w, "Add a card");
    await typeCard("4000 0025 0000 3155");
    const shown = once(bankWindow(), "shown.bs.modal");
    await saveNow();
    await shown;
    const back = once(dialog(), "shown.bs.modal");
    await bankWindow().get(".btn-close").trigger("click");
    await back;
    expect(declinedAlert()).toBe(
      "The card wasn't approved. Nothing was saved. Save it again to approve it, or try another card.",
    );
    expect(dialog().get('input[autocomplete="cc-number"]').classes()).not.toContain("is-invalid");
    expect(asked(fetchMock)).toEqual([GET, SAVE]);
  });

  it("saves under Stripe with the token of Stripe's field, opened to save, and approves it with Stripe.js", async () => {
    const fake = fakeStripe();
    vi.mocked(stripeFor).mockResolvedValue(fake.stripe);
    const w = await open(onStripe, { [SAVE]: approval, [SETUP]: visa });
    expect(stripeFor).not.toHaveBeenCalled();
    await add(w, "Add a card");
    await flushPromises();
    expect(stripeFor).toHaveBeenCalledWith("pk_test_51Pharbor");
    const options = vi.mocked(fake.stripe.elements).mock.lastCall![0];
    expect(options).toMatchObject({ mode: "setup", currency: "usd", allowedPaymentMethodTypes: ["card"] });
    expect(options).not.toHaveProperty("amount");
    expect(dialog().get('button[type="submit"]').attributes("disabled")).toBeDefined();
    fake.ready();
    await flushPromises();
    const away = once(dialog(), "hidden.bs.modal");
    await saveNow();
    await away;
    await flushPromises();
    expect(sent(fetchMock, SAVE)).toEqual({ method: "card", token: "ctok_1Harbor", replaces: 0 });
    expect(fake.stripe.handleNextAction).toHaveBeenCalledWith({ clientSecret: "seti_1_secret_2" });
    expect(sent(fetchMock, SETUP)).toEqual({ replaces: 0 });
    expect(toasts()).toEqual([["success", "Visa ••4242 is saved."]]);
    expect(dialog().find(".bc-payel").exists()).toBe(false);
  });

  it("asks after a card back from the bank's own page, once what is saved has been read", async () => {
    const w = await open(
      harbor,
      { [SETUP]: mastercard },
      "/payment-methods?setup_intent=seti_1&setup_intent_client_secret=seti_1_secret_2&redirect_status=succeeded&replacing=9",
    );
    expect(router.currentRoute.value.fullPath).toBe("/payment-methods");
    expect(asked(fetchMock)).toEqual([GET, SETUP, GET]);
    expect(sent(fetchMock, SETUP)).toEqual({ replaces: 9 });
    expect(toasts()).toEqual([["success", "Mastercard ••4444 is saved, in place of Visa ••4242."]]);
    expect(rows(w)).toHaveLength(3);
    expect(dialog().find(".bc-payel").exists()).toBe(false);
  });

  it("opens the window to say a card back from the bank's own page wasn't saved", async () => {
    const shown = new Promise<void>((resolve) =>
      document.body.addEventListener("shown.bs.modal", () => resolve(), { once: true }),
    );
    await open(harbor, { [SETUP]: declinedWith("card_declined") }, "/payment-methods?setup_intent=seti_1");
    await shown;
    await flushPromises();
    expect(dialog().get(".modal-title").text()).toBe("Add a card");
    expect(declinedAlert()).toBe("Your card was declined. Nothing was saved. Try another card.");
  });
});

describe("removing one", () => {
  it("removes it at once, says so, and reads what is saved again", async () => {
    let removed!: () => void;
    const w = await open(harbor, {
      "DELETE /portal/payment-methods/9": () => new Response(null, { status: 204 }),
    });
    fetchMock.mockImplementationOnce(
      () => new Promise<Response>((resolve) => (removed = () => resolve(new Response(null, { status: 204 })))),
    );
    await button(w, "Remove Visa ••4242").trigger("click");
    expect(w.findAll(".bc-method")[0]!.find(".spinner-border").exists()).toBe(true);
    expect(w.findAll(".bc-method button").every((b) => b.attributes("disabled") !== undefined)).toBe(true);
    removed();
    await flushPromises();
    expect(toasts()).toEqual([["success", "Visa ••4242 is removed."]]);
    expect(asked(fetchMock)).toEqual([GET, "DELETE /portal/payment-methods/9", GET]);
    expect(w.findAll(".spinner-border")).toHaveLength(0);
  });

  it("says nothing more of one removed already, and says in the server's words why another wasn't", async () => {
    const w = await open(harbor, {
      "DELETE /portal/payment-methods/9": refusal(404, "not_found", "There is no such card or bank account saved."),
      "DELETE /portal/payment-methods/8": refusal(503, "unavailable", "The database did not answer."),
    });
    await button(w, "Remove Visa ••4242").trigger("click");
    await flushPromises();
    expect(toasts()).toEqual([]);
    await button(w, "Remove Ledyard Bank ••3307").trigger("click");
    await flushPromises();
    expect(toasts()).toEqual([["danger", "The database did not answer."]]);
    expect(asked(fetchMock).filter((a) => a === GET)).toHaveLength(3);
  });
});

describe("staff viewing the portal as the customer", () => {
  it("see the page as the customer would, with every button off", async () => {
    usePortalSessionStore().me = viewed;
    const w = await open({ ...harbor, saved: [visa] });
    const buttons = w.findAll("button");
    expect(buttons.map((b) => said(b))).toEqual(["Replace", "Remove", "Add a card", "Add a bank account", "Add one"]);
    expect(buttons.every((b) => b.attributes("disabled") !== undefined)).toBe(true);
  });
});
