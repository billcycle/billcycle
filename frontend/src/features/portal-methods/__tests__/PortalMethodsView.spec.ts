// SPDX-License-Identifier: Apache-2.0
import { DOMWrapper, flushPromises, mount, type VueWrapper } from "@vue/test-utils";
import { afterEach, beforeEach, describe, expect, it, vi } from "vitest";
import { createMemoryHistory, createRouter, type Router } from "vue-router";

import { answer, asked, sent, type Answers } from "@/__tests__/answer";
import { notices } from "@/__tests__/notices";
import { viewed } from "@/__tests__/portal";
import { json } from "@/__tests__/staff";
import { fakeStripe } from "@/__tests__/stripe";
import { autopayOff, autopayOn } from "@/features/portal-autopay/__tests__/autopay";
import type { Autopay } from "@/features/portal-autopay/api";
import type { Methods } from "@/features/portal-methods/api";
import PortalMethodsView from "@/features/portal-methods/PortalMethodsView.vue";
import type { SavedMethod } from "@/features/portal-pay/api";
import { stripeFor } from "@/features/portal-pay/stripe";
import { care, hosting, old, support } from "@/features/portal-subscriptions/__tests__/subscriptions";
import { firstStart, useBusinessStore } from "@/stores/business";
import { usePortalSessionStore } from "@/stores/portalSession";
import { useToastsStore } from "@/stores/toasts";
import { leaveFor } from "@/utils/leave";

vi.mock("@/features/portal-pay/stripe", () => ({ stripeFor: vi.fn() }));
vi.mock("@/utils/leave", () => ({ leaveFor: vi.fn() }));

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
  vi.mocked(leaveFor).mockClear();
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
  email: "",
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
  email: "",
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
  email: "",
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
  paypal_fee: { percent: 0, fixed: 0 },
  paypal_fees: 0,
  fees_off: false,
};
// Under Stripe, nothing saved yet.
const onStripe: Methods = { ...harbor, saved: [], provider: "stripe", publishable_key: "pk_test_51Pharbor" };

const GET = "GET /portal/payment-methods";
const SAVE = "POST /portal/payment-methods";
const SETUP = "POST /portal/payment-methods/setups/seti_1";
const BANK = "POST /dev/authentications";
const AUTOPAY = "GET /portal/autopay";
const SUBS = "GET /portal/subscriptions";
// What the page reads, together: what is saved, autopay, and the subscriptions autopay pays. Unless a test says
// otherwise, autopay is off and there are no subscriptions for it to pay, so that the window offers no switch.
const READ = [GET, AUTOPAY, SUBS];
const today = "2026-12-06";
const reads = (): Answers => ({ [AUTOPAY]: autopayOff, [SUBS]: { subscriptions: [], today } });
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
  answer(fetchMock, { ...reads(), [GET]: methods, ...more });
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
  it("adds and replaces nothing while saving is turned off, says whom to write to, and still removes", async () => {
    const w = await open();
    useBusinessStore().facts = { ...useBusinessStore().facts!, portal: { ...firstStart, save_methods: false } };
    await flushPromises();
    expect(rows(w)).toEqual([
      "VISA Visa ••4242 Expires 04/28 · saved Dec 3 Remove",
      "Ledyard Bank ••3307 US bank account · saved Nov 20 Remove",
      "AMEX American Express ••0005 Expired Expired 10/26 · saved Jun 2, 2025 Remove",
    ]);
    expect(w.findAll(".card-body > .d-flex > button")).toHaveLength(0);
    expect(w.get('[data-test="turned-off"]').text()).toBe(
      "Payment methods are not saved here. To change how you pay, write to billing@fjord.example.",
    );
  });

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
      "A card or bank account is saved here, or when you turn on autopay. Paying an invoice doesn't save what you pay with.",
      "Autopay uses one method at a time. If you move it, the next charge uses the new one.",
      "A bank account is checked once with your bank, and then has no fee.",
      "Removing a method stops it being charged. If autopay uses it, move autopay first.",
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
    expect(w.findAll(".card").at(-1)!.findAll("li")).toHaveLength(4);
  });

  it("says staff see only the brand and last four digits, and take nothing online, while the business has no name", async () => {
    let w = await open();
    useBusinessStore().facts!.name = "";
    await flushPromises();
    expect(said(w.findAll(".card-header")[0]!)).toBe(
      "Saved Cards and bank accounts are kept by Stripe. Staff see only the brand and last four digits.",
    );
    expect(said(w.findAll(".card").at(-1)!.findAll("li")[0]!)).toBe(
      "Card and bank details go straight to Stripe, which keeps what you save. Staff never see a full card number.",
    );
    w.unmount();
    w = await open({ ...harbor, ready: false });
    useBusinessStore().facts!.name = "";
    await flushPromises();
    expect(said(w.get(".card-body > p.small"))).toBe(
      "Cards and bank accounts aren't taken online yet, so none can be saved.",
    );
  });

  it("says a card whose expiry is not known by when it was saved", async () => {
    const w = await open({ ...harbor, saved: [{ ...visa, exp_month: 0, exp_year: 0 }] });
    expect(rows(w)).toEqual(["VISA Visa ••4242 Saved Dec 3 Replace Remove"]);
  });

  it("says why when what is saved cannot be read, and tries again", async () => {
    const w = await open(refusal(503, "unavailable", "The database did not answer."));
    expect(said(w.get(".alert-danger"))).toBe("The database did not answer. Try again");
    answer(fetchMock, { ...reads(), [GET]: harbor });
    await w.get(".alert-danger button").trigger("click");
    await flushPromises();
    expect(rows(w)).toHaveLength(3);
  });
});

describe("saving one", () => {
  it("says nothing of fees to a customer whose processing fees are waived, on the page or in its window", async () => {
    const w = await open({ ...harbor, card_fee: { percent: 0, fixed: 0 }, fees_off: true });
    expect(w.text()).not.toMatch(/fee/i);
    await add(w, "Add a card");
    expect(
      dialog()
        .findAll(".bc-paytab")
        .map((t) => said(t)),
    ).toEqual(["Card", "US bank account"]);
    expect(dialog().text()).not.toMatch(/fee/i);
  });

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
    expect(asked(fetchMock)).toEqual([...READ, SAVE, ...READ]);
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
    expect(asked(fetchMock)).toEqual(READ);
  });

  it("saves a card once, however quickly Save card is pressed again", async () => {
    const w = await open(harbor, { [SAVE]: () => json(mastercard, 201) });
    await add(w, "Add a card");
    await typeCard();
    void dialog().get("form").trigger("submit");
    await saveNow();
    expect(asked(fetchMock).filter((a) => a === SAVE)).toHaveLength(1);
    expect(toasts()).toHaveLength(1);
  });

  it("stays closed when a card is declined after its window was closed, says so in a notice, and opens afresh", async () => {
    let decline!: () => void;
    const w = await open(harbor, {
      [SAVE]: () => new Promise<Response>((resolve) => (decline = () => resolve(declinedWith("expired_card")()))),
    });
    await add(w, "Add a card");
    await typeCard();
    await saveNow();
    expect(said(dialog().get('button[type="submit"]'))).toBe("Saving…");
    const hidden = once(dialog(), "hidden.bs.modal");
    await button(dialog(), "Cancel").trigger("click");
    await hidden;
    decline();
    await flushPromises();
    expect(dialog().classes()).not.toContain("show");
    expect(notices()).toEqual(["Your card was declined. Nothing was saved."]);
    await add(w, "Add a card");
    expect(dialog().find(".modal-body .alert-danger").exists()).toBe(false);
    expect(said(dialog().get('button[type="submit"]'))).toBe("Save card");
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
      ...reads(),
      [GET]: harbor,
      [SAVE]: refusal(422, "validation_failed", "Choose a way to pay that is offered."),
    });
    await saveNow();
    expect(said(dialog().get(".modal-body .alert-danger.small"))).toBe("Choose a way to pay that is offered.");
    expect(asked(fetchMock).slice(-4)).toEqual([SAVE, ...READ]);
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
    expect(asked(fetchMock)).toEqual([...READ, SAVE]);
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
    expect(asked(fetchMock)).toEqual([...READ, SETUP, ...READ]);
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

describe("asked to add one by a link from elsewhere in the portal", () => {
  it.each([
    ["Home's Add", "/payment-methods?add=card", "Add a card"],
    ["Add a bank account", "/payment-methods?add=bank", "Add a bank account"],
  ])("opens the window to save one from %s, and keeps no query", async (_, at, title) => {
    const shown = new Promise<void>((resolve) =>
      document.body.addEventListener("shown.bs.modal", () => resolve(), { once: true }),
    );
    await open(harbor, {}, at);
    await shown;
    await flushPromises();
    expect(router.currentRoute.value.fullPath).toBe("/payment-methods");
    expect(dialog().get(".modal-title").text()).toBe(title);
    expect(dialog().classes()).toContain("show");
    expect(dialog().find(".bc-payel").exists()).toBe(true);
  });

  it("opens nothing while saving is turned off, nor for a way it does not know", async () => {
    const opening = open(harbor, {}, "/payment-methods?add=card");
    useBusinessStore().facts = { ...useBusinessStore().facts!, portal: { ...firstStart, save_methods: false } };
    await opening;
    expect(router.currentRoute.value.fullPath).toBe("/payment-methods");
    expect(dialog().find(".bc-payel").exists()).toBe(false);
    wrapper!.unmount();
    wrapper = null;

    await open(harbor, {}, "/payment-methods?add=paypal");
    expect(dialog().find(".bc-payel").exists()).toBe(false);
  });
});

describe("removing one", () => {
  it("is asked of the server once, however quickly it is pressed again", async () => {
    const w = await open(harbor, { "DELETE /portal/payment-methods/9": () => new Response(null, { status: 204 }) });
    void button(w, "Remove Visa ••4242").trigger("click");
    await button(w, "Remove Visa ••4242").trigger("click");
    await flushPromises();
    expect(asked(fetchMock).filter((a) => a.startsWith("DELETE"))).toHaveLength(1);
    expect(toasts()).toHaveLength(1);
  });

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
    expect(asked(fetchMock)).toEqual([...READ, "DELETE /portal/payment-methods/9", ...READ]);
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

describe("nothing saved, with autopay offered", () => {
  it.each([
    [
      "one subscription for it to pay",
      [care, old],
      "Save a way to pay, and autopay can pay your subscription's invoices by itself.",
    ],
    [
      "two subscriptions for it to pay",
      [care, hosting, old],
      "Save a way to pay, and autopay can pay your subscriptions' invoices by itself.",
    ],
  ])("says, with %s, that a way saved lets autopay pay it, as drawn", async (_, subscriptions, said2) => {
    const w = await open({ ...harbor, saved: [] }, { [SUBS]: { subscriptions, today } });
    expect(said(w.get(".bc-empty"))).toBe(`Nothing saved yet Each invoice waits for you to pay it. ${said2}`);
  });

  it("says a way saved pays next time while autopay is not offered, or has only ended subscriptions", async () => {
    let w = await open({ ...harbor, saved: [] }, { [SUBS]: { subscriptions: [old], today } });
    expect(said(w.get(".bc-empty"))).toContain("and pay with it next time without typing it in again.");
    w.unmount();
    const opening = open({ ...harbor, saved: [] }, { [SUBS]: { subscriptions: [care], today } });
    useBusinessStore().facts = { ...useBusinessStore().facts!, portal: { ...firstStart, autopay: false } };
    w = await opening;
    expect(said(w.get(".bc-empty"))).toContain("and pay with it next time without typing it in again.");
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

  it("are asked for nothing by a link that asks the customer to add one", async () => {
    usePortalSessionStore().me = viewed;
    await open(harbor, {}, "/payment-methods?add=card");
    expect(router.currentRoute.value.fullPath).toBe("/payment-methods");
    expect(dialog().classes()).not.toContain("show");
    expect(dialog().find(".bc-payel").exists()).toBe(false);
  });
});

// Harbor's autopay, on with the Visa on the day each invoice is issued, in the words agreed to for it; and the
// subscriptions it pays: Website care, and Old plan, which has ended.
const onVisa: Autopay = { ...autopayOn, method: visa, methods: [visa] };
const paying: Answers = { [SUBS]: { subscriptions: [care, old], today } };
const switched = () => dialog().find<HTMLInputElement>('input[role="switch"]');
const agreeing = () => said(dialog().get('[data-test="agree"]'));
const words = (kind: "card" | "bank_account", day: "issued" | "due") => autopayOff.words[kind]![day]!;
const flat = (w: string) => w.replace(/\n\n/g, " ");

describe("autopay on payment methods", () => {
  it("chips the one autopay charges, says what it pays, and keeps it until autopay moves", async () => {
    let w = await open(harbor, { [AUTOPAY]: onVisa, [SUBS]: { subscriptions: [care, hosting, old], today } });
    expect(rows(w)).toEqual([
      "VISA Visa ••4242 Autopay Expires 04/28 · pays Website care and Hosting Replace Remove",
      "Ledyard Bank ••3307 US bank account · saved Nov 20 Replace Remove",
      "AMEX American Express ••0005 Expired Expired 10/26 · saved Jun 2, 2025 Replace Remove",
    ]);
    const remove = button(w, "Remove Visa ••4242");
    expect(remove.attributes()).toMatchObject({
      disabled: "",
      title: "Autopay uses this card. Move autopay to another method first.",
    });
    expect(button(w, "Remove Ledyard Bank ••3307").attributes()).not.toHaveProperty("title");
    expect(button(w, "Remove Ledyard Bank ••3307").attributes()).not.toHaveProperty("disabled");
    w.unmount();
    // A bank account says so, and one that ran out still says what it pays.
    w = await open(harbor, { [AUTOPAY]: { ...onVisa, method: ledyard }, ...paying });
    expect(rows(w)[1]).toBe("Ledyard Bank ••3307 Autopay US bank account · pays Website care Replace Remove");
    expect(button(w, "Remove Ledyard Bank ••3307").attributes("title")).toBe(
      "Autopay uses this bank account. Move autopay to another method first.",
    );
    w.unmount();
    w = await open(harbor, { [AUTOPAY]: { ...onVisa, method: amex }, ...paying });
    expect(rows(w)[2]).toBe(
      "AMEX American Express ••0005 Expired Autopay Expired 10/26 · pays Website care Replace Remove",
    );
    w.unmount();
    w = await open({ ...harbor, saved: [{ ...visa, exp_month: 0, exp_year: 0 }] }, { [AUTOPAY]: onVisa, ...paying });
    expect(rows(w)).toEqual(["VISA Visa ••4242 Autopay Pays Website care Replace Remove"]);
    w.unmount();
    // Paused, it charges nothing, and nothing is chipped.
    w = await open(harbor, { [AUTOPAY]: { ...onVisa, status: "paused", method: null }, ...paying });
    expect(rows(w).filter((r) => r.includes("Autopay"))).toEqual([]);
  });

  it("says it pays only the subscriptions that charge themselves while it is on", async () => {
    const w = await open(harbor, {
      [AUTOPAY]: onVisa,
      [SUBS]: { subscriptions: [care, { ...hosting, charge_itself: false }, old], today },
    });
    expect(rows(w)[0]).toBe("VISA Visa ••4242 Autopay Expires 04/28 · pays Website care Replace Remove");
  });

  it("moves autopay to one saved for it, in the words agreed to for the way it is saved by", async () => {
    const w = await open(harbor, { [AUTOPAY]: onVisa, ...paying, [SAVE]: () => json(mastercard, 201) });
    await add(w, "Add a card");
    expect(switched().element.checked).toBe(true);
    expect(said(dialog().get(".form-switch"))).toBe(
      "Use it for autopay Autopay uses Visa ••4242 now, and moves to this card.",
    );
    // The day is the one autopay charges on already, chosen on the subscription's page.
    expect(dialog().find("fieldset").exists()).toBe(false);
    expect(agreeing()).toBe(`What you agree to ${flat(words("card", "issued"))}`);
    await dialog().findAll(".bc-paytab input")[1]!.setValue();
    expect(said(dialog().get(".form-switch"))).toBe(
      "Use it for autopay Autopay uses Visa ••4242 now, and moves to this bank account.",
    );
    expect(agreeing()).toBe(`What you agree to ${words("bank_account", "issued")}`);
    await dialog().findAll(".bc-paytab input")[0]!.setValue();
    await typeCard("5555 5555 5555 4444");
    const hidden = once(dialog(), "hidden.bs.modal");
    await saveNow();
    await hidden;
    expect(sent(fetchMock, SAVE)).toEqual({
      method: "card",
      token: "ctok_dev_5555555555554444_12_2030",
      replaces: 0,
      autopay: { charge_on: "issued", words: words("card", "issued") },
    });
    expect(toasts()).toEqual([["success", "Mastercard ••4444 is saved. Autopay charges it from now on."]]);
    // The account card beside the page reads autopay again, as the page does.
    expect(asked(fetchMock)).toEqual([...READ, SAVE, AUTOPAY, SUBS, ...READ]);
  });

  it("turns autopay on with one saved for it, on the day chosen, for the subscriptions it would pay", async () => {
    const w = await open(harbor, { ...paying, [SAVE]: () => json(mastercard, 201) });
    await add(w, "Add a card");
    expect(switched().element.checked).toBe(true);
    expect(said(dialog().get(".form-switch"))).toBe(
      "Use it for autopay Pays each invoice of Website care by itself, from January 1, 2027.",
    );
    expect(
      dialog()
        .get("fieldset")
        .findAll(".form-check")
        .map((c) => said(c)),
    ).toEqual(["The day each invoice is issued · next Jan 1, 2027", "Its due date, 15 days later · next Jan 16, 2027"]);
    await dialog().get("fieldset").findAll("input")[1]!.setValue(true);
    expect(agreeing()).toBe(`What you agree to ${flat(words("card", "due"))}`);
    await typeCard("5555 5555 5555 4444");
    await saveNow();
    expect(sent(fetchMock, SAVE)).toMatchObject({ autopay: { charge_on: "due", words: words("card", "due") } });
  });

  it("dates autopay by the soonest invoice it would pay, whichever subscription comes first", async () => {
    const sameDay = { ...hosting, id: 10, name: "Backups", next: { ...hosting.next!, on: "2027-01-01" } };
    const w = await open(harbor, { [SUBS]: { subscriptions: [hosting, care, sameDay, support], today } });
    await add(w, "Add a card");
    expect(said(dialog().get(".form-switch"))).toBe(
      "Use it for autopay Pays each invoice of Hosting, Website care, Backups, and Support hours by itself, from " +
        "January 1, 2027.",
    );
    // Of the two that day, the first listed, whose invoice is due on the 16th.
    expect(
      dialog()
        .get("fieldset")
        .findAll(".form-check")
        .map((c) => said(c)),
    ).toEqual(["The day each invoice is issued · next Jan 1, 2027", "Its due date, 15 days later · next Jan 16, 2027"]);
  });

  it("says the day an Admin fixed, and agrees to it", async () => {
    const w = await open(harbor, {
      [AUTOPAY]: { ...autopayOff, fixed: true, charge_on: "due" },
      ...paying,
      [SAVE]: () => json(mastercard, 201),
    });
    await add(w, "Add a card");
    expect(said(dialog().get("fieldset"))).toBe("When it charges Fjord Works charges every invoice on its due date.");
    useBusinessStore().facts!.name = "";
    await flushPromises();
    expect(said(dialog().get("fieldset"))).toBe("When it charges Every invoice is charged on its due date.");
    await typeCard("5555 5555 5555 4444");
    await saveNow();
    expect(sent(fetchMock, SAVE)).toMatchObject({ autopay: { charge_on: "due", words: words("card", "due") } });
  });

  it("asks a customer whose autopay waits for a method to choose the day, with no invoice to date it by", async () => {
    const w = await open(harbor, { [AUTOPAY]: { ...onVisa, status: "paused", method: null, charge_on: "due" } });
    await add(w, "Add a card");
    expect(switched().element.checked).toBe(true);
    expect(said(dialog().get(".form-switch"))).toBe(
      "Use it for autopay Pays each invoice of your subscriptions by itself.",
    );
    expect(
      dialog()
        .get("fieldset")
        .findAll(".form-check")
        .map((c) => said(c)),
    ).toEqual(["The day each invoice is issued", "Its due date"]);
    expect(dialog().get<HTMLInputElement>("fieldset input:checked").element.value).toBe("due");
  });

  it("leaves autopay where it was when the switch is off, as replacing one it does not charge starts", async () => {
    let w = await open(harbor, { [AUTOPAY]: onVisa, ...paying, [SAVE]: () => json(bank, 201) });
    await add(w, "Replace Ledyard Bank ••3307");
    expect(switched().element.checked).toBe(false);
    expect(dialog().find('[data-test="agree"]').exists()).toBe(false);
    await typeAccount();
    await saveNow();
    expect(sent(fetchMock, SAVE)).toEqual({
      method: "bank_account",
      token: "ctok_dev_bank_110000000_000123456789",
      replaces: 8,
    });
    expect(toasts()).toEqual([["success", "STRIPE TEST BANK ••6789 is saved, in place of Ledyard Bank ••3307."]]);
    w.unmount();
    // Replacing the one autopay charges moves autopay with it, unless the switch is turned off.
    useToastsStore().items.splice(0);
    w = await open(harbor, { [AUTOPAY]: onVisa, ...paying, [SAVE]: () => json(mastercard, 201) });
    await add(w, "Replace Visa ••4242");
    expect(switched().element.checked).toBe(true);
    await typeCard("5555 5555 5555 4444");
    await saveNow();
    expect(sent(fetchMock, SAVE)).toMatchObject({ replaces: 9, autopay: { charge_on: "issued" } });
    expect(toasts()).toEqual([
      ["success", "Mastercard ••4444 is saved, in place of Visa ••4242. Autopay charges it from now on."],
    ]);
    w.unmount();
    // Replaced by one not agreed to, autopay waits for another, and the page says so.
    useToastsStore().items.splice(0);
    w = await open(harbor, { [AUTOPAY]: onVisa, ...paying, [SAVE]: () => json(mastercard, 201) });
    await add(w, "Replace Visa ••4242");
    await switched().setValue(false);
    await typeCard("5555 5555 5555 4444");
    await saveNow();
    expect(sent(fetchMock, SAVE)).not.toHaveProperty("autopay");
    expect(toasts()).toEqual([
      [
        "success",
        "Mastercard ••4444 is saved, in place of Visa ••4242. Autopay waits until you choose a card or bank account for it.",
      ],
    ]);
    w.unmount();
    fetchMock.mockClear();
    w = await open(harbor, { [AUTOPAY]: onVisa, ...paying, [SAVE]: () => json(mastercard, 201) });
    await add(w, "Add a card");
    await switched().setValue(false);
    expect(dialog().find('[data-test="agree"]').exists()).toBe(false);
    await typeCard("5555 5555 5555 4444");
    await saveNow();
    expect(sent(fetchMock, SAVE)).not.toHaveProperty("autopay");
  });

  it("offers no switch for a way autopay may not charge, nor while it is off with nothing for it to pay", async () => {
    let w = await open(harbor, { [AUTOPAY]: { ...onVisa, kinds: ["card"] }, ...paying });
    await add(w, "Add a bank account");
    expect(switched().exists()).toBe(false);
    await dialog().findAll(".bc-paytab input")[0]!.setValue();
    expect(switched().exists()).toBe(true);
    w.unmount();
    w = await open(harbor, { [SUBS]: { subscriptions: [old], today } });
    await add(w, "Add a card");
    expect(switched().exists()).toBe(false);
  });

  it("shows the words as they are now when they changed while the window was open, to agree to again", async () => {
    const w = await open(harbor, {
      [AUTOPAY]: onVisa,
      ...paying,
      [SAVE]: refusal(
        409,
        "words_changed",
        "What you agree to has changed. Read it again before you turn autopay on.",
        {
          words: "I agree to be charged.",
        },
      ),
    });
    await add(w, "Add a card");
    await typeCard("5555 5555 5555 4444");
    await saveNow();
    expect(agreeing()).toBe("What you agree to I agree to be charged.");
    expect(said(dialog().get(".modal-body .alert-danger.small"))).toBe(
      "What you agree to has changed. Read it again before you turn autopay on.",
    );
    answer(fetchMock, { ...reads(), [AUTOPAY]: onVisa, ...paying, [GET]: harbor, [SAVE]: () => json(mastercard, 201) });
    await saveNow();
    expect(sent(fetchMock, SAVE)).toMatchObject({ autopay: { charge_on: "issued", words: "I agree to be charged." } });
  });
});

// Granite Peak's Visa runs out at the end of this month, December 2026, and its autopay charges it next for Website
// care on January 1.
const granite: SavedMethod = { ...visa, id: 14, last4: "1881", exp_month: 12, exp_year: 2026 };
const onGranite: Autopay = { ...autopayOn, method: granite, methods: [granite] };
const warning = (w: VueWrapper) => w.find('[data-test="ends-first"]');

describe("a card that runs out before autopay charges it", () => {
  it("warns over the list with the day, the amount and what for, and replaces it from there", async () => {
    const w = await open({ ...harbor, saved: [granite, ledyard] }, { [AUTOPAY]: onGranite, ...paying });
    expect(said(warning(w))).toBe(
      "Visa ••1881 expires at the end of December 2026. Autopay charges it next on January 1, 2027: $978.50 for " +
        "Website care, with the card fee. Replace it before then, or that charge will fail. Replace card",
    );
    expect(warning(w).get("b").text()).toBe("Visa ••1881 expires at the end of December 2026.");
    // Its row has Replace alone, as drawn.
    expect(rows(w)[0]).toBe("VISA Visa ••1881 Expires soon Autopay Expires 12/26 · pays Website care Replace");
    await add(w, "Replace card");
    expect(dialog().get(".modal-title").text()).toBe("Replace Visa ••1881");
  });

  it("says the charge on its due date, and with no card fee, none", async () => {
    let w = await open(
      { ...harbor, saved: [granite], card_fee: { percent: 0, fixed: 0 } },
      {
        [AUTOPAY]: { ...onGranite, charge_on: "due", card_fee: { percent: 0, fixed: 0 } },
        [SUBS]: { subscriptions: [hosting, care], today },
      },
    );
    expect(said(warning(w))).toContain(
      "Autopay charges it next on January 16, 2027: $950.00 for Website care. Replace it before then",
    );
    w.unmount();
    // Where nothing more can be saved, there is nothing to replace it with here.
    w = await open({ ...harbor, saved: [granite], ready: false }, { [AUTOPAY]: onGranite, ...paying });
    expect(warning(w).find("button").exists()).toBe(false);
    // The row then keeps its Remove, off, saying why, as any card autopay charges does.
    expect(rows(w)[0]).toBe("VISA Visa ••1881 Expires soon Autopay Expires 12/26 · pays Website care Remove");
    w.unmount();
    // One autopay does not charge keeps Remove beside Replace.
    w = await open(
      { ...harbor, saved: [granite, ledyard] },
      { [AUTOPAY]: { ...onGranite, method: ledyard }, ...paying },
    );
    expect(rows(w)[0]).toBe("VISA Visa ••1881 Expires soon Expires 12/26 · saved Dec 3 Replace Remove");
  });

  it("offers no other card in its place while only a PayPal account can be saved", async () => {
    const w = await open(
      { ...harbor, saved: [granite], methods: ["card", "paypal"], ready: false },
      { [AUTOPAY]: onGranite, ...paying },
    );
    expect(said(warning(w))).toContain("Visa ••1881 expires at the end of December 2026.");
    expect(warning(w).find("button").exists()).toBe(false);
    expect(rows(w)[0]).toBe("VISA Visa ••1881 Expires soon Autopay Expires 12/26 · pays Website care Remove");
    expect(w.findAll(".card-body > .d-flex > button").map((b) => said(b))).toEqual(["Add a PayPal account"]);
  });

  it("says nothing while the card lasts past the next charge, autopay charges nothing, or charges another", async () => {
    const january: SavedMethod = { ...granite, exp_month: 1, exp_year: 2027 };
    let w = await open({ ...harbor, saved: [january] }, { [AUTOPAY]: { ...onGranite, method: january }, ...paying });
    expect(warning(w).exists()).toBe(false);
    // It runs out next month, which is soon all the same.
    expect(rows(w)[0]).toBe("VISA Visa ••1881 Expires soon Autopay Expires 01/27 · pays Website care Replace");
    w.unmount();
    for (const more of [
      { [AUTOPAY]: { ...onGranite, status: "paused" as const }, ...paying },
      { [AUTOPAY]: onGranite, [SUBS]: { subscriptions: [old], today } },
      { [AUTOPAY]: { ...onGranite, method: { ...granite, exp_month: 0, exp_year: 0 } }, ...paying },
      { [AUTOPAY]: { ...onGranite, method: ledyard }, ...paying },
    ]) {
      w = await open({ ...harbor, saved: [granite, ledyard] }, more);
      expect(warning(w).exists()).toBe(false);
      w.unmount();
    }
    // A card good for two months more is not chipped.
    w = await open({ ...harbor, saved: [{ ...granite, exp_month: 2, exp_year: 2027 }] });
    expect(rows(w)[0]).toBe("VISA Visa ••1881 Expires 02/27 · saved Dec 3 Replace Remove");
  });

  it("keeps Replace card off while staff view the portal", async () => {
    usePortalSessionStore().me = viewed;
    const w = await open({ ...harbor, saved: [granite] }, { [AUTOPAY]: onGranite, ...paying });
    expect(button(w, "Replace card").attributes()).toHaveProperty("disabled");
  });
});

// Blue Heron Inn's PayPal account, saved Dec 3; and what their Payment methods shows while PayPal saves accounts too,
// with its 3.5% fee: nothing saved yet, and $284.33 of PayPal fees this year, more than the card's.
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
const blueHeron: Methods = {
  ...harbor,
  saved: [],
  methods: ["card", "paypal", "bank_account"],
  paypal_fee: { percent: 3.5, fixed: 0 },
  paypal_fees: 28433,
};
const PAYPAL_PAGE = "https://billing.fjord.example/stand-in/paypal/STDEV4A2F09C1";
const BACK = "/payment-methods?saving=ref-blue-heron&approval_token_id=STDEV4A2F09C1";
const PAL_SETUP = "POST /portal/payment-methods/setups/ref-blue-heron";
const opensPayPal = refusal(402, "payment_requires_action", "PayPal opens, to save your PayPal account.", {
  approve_url: PAYPAL_PAGE,
  setup: "ref-blue-heron",
});
// The window a PayPal account is saved from, by its title, as the stand-in's bank window may come before it.
const palWindow = () =>
  new DOMWrapper(
    [...document.body.querySelectorAll<HTMLElement>(".modal")].find(
      (m) => m.querySelector(".modal-title")?.textContent === "Add a PayPal account",
    )!,
  );
const palButton = () => palWindow().get("button.bc-portal-paypal");
async function addPayPal(w: VueWrapper): Promise<void> {
  const shown = once(palWindow(), "shown.bs.modal");
  await button(w, "Add a PayPal account").trigger("click");
  await shown;
}
const notes = (w: VueWrapper) =>
  w
    .findAll(".card")
    .at(-1)!
    .findAll("li")
    .map((li) => said(li));
// opened waits for the next window to open, the one a page opens as it comes back.
const opened = () =>
  new Promise<void>((resolve) => document.body.addEventListener("shown.bs.modal", () => resolve(), { once: true }));

describe("a PayPal account", () => {
  it("is offered beside a card and a bank account, and spoken of wherever the page says what is kept", async () => {
    const w = await open(blueHeron);
    expect(said(w.get(".bc-head"))).toContain("The cards, bank accounts and PayPal accounts you pay with.");
    expect(said(w.findAll(".card-header")[0]!)).toBe(
      "Saved Cards and bank accounts are kept by Stripe, PayPal accounts by PayPal. Fjord Works sees only the brand and last four digits, or the PayPal address.",
    );
    expect(said(w.get(".bc-empty"))).toBe(
      "Nothing saved yet Each invoice waits for you to pay it. Save a card, bank account or PayPal account, and pay with it next time without giving its details again.",
    );
    expect(w.findAll(".card-body > .d-flex > button").map((b) => said(b))).toEqual([
      "Add a card",
      "Add a bank account",
      "Add a PayPal account",
    ]);
    expect(button(w, "Add a PayPal account").find(".bi-paypal").exists()).toBe(true);
    // PayPal's fees came to more than the card's this year, so the nudge is PayPal's.
    expect(said(w.findAll(".card")[1]!)).toBe(
      "Skip the PayPal fee with a bank account You have paid $284.33 in PayPal fees this year, 3.5% of each PayPal payment. A bank account has no fee. Add one",
    );
    expect(notes(w)).toEqual([
      "Card and bank details go straight to Stripe, and your PayPal sign-in to PayPal; each keeps what you save. Fjord Works never sees a full card number or your PayPal password.",
      "A card, bank account or PayPal account is saved here, or when you turn on autopay. Paying an invoice doesn't save what you pay with.",
      "Autopay uses one method at a time. If you move it, the next charge uses the new one.",
      "A bank account is checked once with your bank, and then has no fee.",
      "A PayPal account is saved through PayPal, where you agree that Fjord Works may charge it. A 3.5% processing fee is added to each PayPal payment. Removing Fjord Works in your PayPal settings stops it too.",
      "Removing a method stops it being charged. If autopay uses it, move autopay first.",
    ]);
    expect(w.findAll(".card").at(-1)!.find(".bi-paypal").exists()).toBe(true);
  });

  it("is spoken of without the business's name before it has one, and without a fee while PayPal has none", async () => {
    const w = await open({ ...blueHeron, paypal_fee: { percent: 0, fixed: 0 } });
    useBusinessStore().facts!.name = "";
    await flushPromises();
    expect(said(w.findAll(".card-header")[0]!)).toBe(
      "Saved Cards and bank accounts are kept by Stripe, PayPal accounts by PayPal. Staff see only the brand and last four digits, or the PayPal address.",
    );
    // With no PayPal fee, the card's fees are the nudge's.
    expect(said(w.findAll(".card")[1]!)).toContain("Skip the card fee with a bank account");
    expect(notes(w)[0]).toBe(
      "Card and bank details go straight to Stripe, and your PayPal sign-in to PayPal; each keeps what you save. Staff never see a full card number or your PayPal password.",
    );
    expect(notes(w)[4]).toBe(
      "A PayPal account is saved through PayPal, where you agree that it may be charged. Removing the business in your PayPal settings stops it too.",
    );
    await addPayPal(w);
    expect(said(palWindow().get(".modal-body"))).toContain(
      "PayPal opens. Sign in there, and agree that your PayPal account may be charged. Nothing is charged now.",
    );
    expect(said(palWindow().get(".modal-body p.small"))).toBe(
      "Then you come back here. PayPal keeps the account; staff see only its address.",
    );
  });

  it("says a bank account is checked once, and nothing of its having no fee, while neither a card nor PayPal costs one", async () => {
    const w = await open({ ...blueHeron, card_fee: { percent: 0, fixed: 0 }, paypal_fee: { percent: 0, fixed: 0 } });
    expect(notes(w)[3]).toBe("A bank account is checked once with your bank.");
    expect(w.text()).not.toContain("no fee");
  });

  it("says the fee without the business's name before it has one, and the business's otherwise", async () => {
    const w = await open(blueHeron);
    useBusinessStore().facts!.name = "";
    await flushPromises();
    expect(notes(w)[4]).toBe(
      "A PayPal account is saved through PayPal, where you agree that it may be charged. A 3.5% processing fee is added to each PayPal payment. Removing the business in your PayPal settings stops it too.",
    );
    useBusinessStore().facts!.name = "Fjord Works";
    w.unmount();
    const fee = await open({ ...blueHeron, paypal_fee: { percent: 0, fixed: 0 } });
    expect(notes(fee)[4]).toBe(
      "A PayPal account is saved through PayPal, where you agree that Fjord Works may charge it. Removing Fjord Works in your PayPal settings stops it too.",
    );
  });

  it("opens PayPal's window, whose button leaves for PayPal's page to save it", async () => {
    const w = await open(blueHeron, { [SAVE]: opensPayPal });
    await addPayPal(w);
    expect(palWindow().get(".modal-title").text()).toBe("Add a PayPal account");
    expect(said(palWindow().get(".modal-body > p"))).toBe(
      "PayPal opens. Sign in there, and agree that Fjord Works may charge your PayPal account. Nothing is charged now.",
    );
    expect(palButton().attributes("aria-label")).toBe("Save with PayPal");
    expect(said(palWindow().get(".modal-body p.small"))).toBe(
      "Then you come back here. PayPal keeps the account; Fjord Works sees only its address.",
    );
    expect(palWindow().find(".modal-body .bi-box-arrow-up-right").exists()).toBe(true);
    // Autopay may charge no PayPal account here, so there is no switch, and Cancel is all the footer has.
    expect(palWindow().find('input[role="switch"]').exists()).toBe(false);
    expect(
      palWindow()
        .findAll(".modal-footer button")
        .map((b) => said(b)),
    ).toEqual(["Cancel"]);

    await palButton().trigger("click");
    await flushPromises();
    expect(sent(fetchMock, SAVE)).toEqual({ method: "paypal", token: "", replaces: 0 });
    expect(leaveFor).toHaveBeenCalledWith(PAYPAL_PAGE);
    // It waits until the browser has gone.
    expect(palButton().attributes("aria-busy")).toBe("true");
    expect(palButton().find(".spinner-border").exists()).toBe(true);
  });

  it("closes PayPal's window on Cancel, asking PayPal nothing, and opens it afresh", async () => {
    const w = await open(blueHeron, { [SAVE]: refusal(409, "conflict", "PayPal can't be asked just now.") });
    await addPayPal(w);
    await palButton().trigger("click");
    await flushPromises();
    expect(palWindow().find(".alert-danger").exists()).toBe(true);
    const hidden = once(palWindow(), "hidden.bs.modal");
    await button(palWindow(), "Cancel").trigger("click");
    await hidden;
    expect(leaveFor).not.toHaveBeenCalled();
    await addPayPal(w);
    expect(palWindow().classes()).toContain("show");
    expect(palWindow().find(".alert-danger").exists()).toBe(false);
  });

  it("lists the account saved once the customer is back from PayPal, says so, and offers no other", async () => {
    let reads = 0;
    const methods = () => json(reads++ === 0 ? blueHeron : { ...blueHeron, saved: [stay] });
    const w = await open(methods, { [PAL_SETUP]: stay }, BACK);
    expect(router.currentRoute.value.fullPath).toBe("/payment-methods");
    expect(asked(fetchMock)).toEqual([...READ, PAL_SETUP, ...READ]);
    expect(sent(fetchMock, PAL_SETUP)).toEqual({ replaces: 0 });
    expect(toasts()).toEqual([["success", "Your PayPal account is saved."]]);
    expect(rows(w)).toEqual(["PayPal stay@blueheroninn.example · saved Dec 3 Remove"]);
    expect(w.get(".bc-method .small").classes()).toContain("text-break");
    expect(
      w
        .get(".bc-method")
        .findAll("button")
        .map((b) => b.attributes("aria-label")),
    ).toEqual(["Remove PayPal"]);
    expect(w.findAll(".card-body > .d-flex > button").map((b) => said(b))).toEqual([
      "Add a card",
      "Add a bank account",
    ]);
    expect(leaveFor).not.toHaveBeenCalled();
  });

  it("opens PayPal's window again to say the customer left PayPal before saving, asking after nothing", async () => {
    const shown = opened();
    await open(blueHeron, { [SAVE]: opensPayPal }, `${BACK}&cancelled=1`);
    await shown;
    expect(router.currentRoute.value.fullPath).toBe("/payment-methods");
    expect(asked(fetchMock)).toEqual(READ);
    expect(palWindow().classes()).toContain("show");
    expect(said(palWindow().get(".alert-info"))).toBe("You left PayPal before saving. Nothing was saved.");
    // Trying again forgets it.
    await palButton().trigger("click");
    await flushPromises();
    expect(palWindow().find(".alert-info").exists()).toBe(false);
    expect(leaveFor).toHaveBeenCalledWith(PAYPAL_PAGE);
  });

  it.each([
    ["a card or bank account", blueHeron, "Try again with PayPal, or add a card or bank account."],
    ["a card", { ...blueHeron, methods: ["card", "paypal"] }, "Try again with PayPal, or add a card."],
    [
      "a bank account",
      { ...blueHeron, methods: ["paypal", "bank_account"] },
      "Try again with PayPal, or add a bank account.",
    ],
    ["nothing else", { ...blueHeron, ready: false }, "Try again with PayPal."],
  ] as [string, Methods, string][])(
    "opens PayPal's window again to say PayPal didn't save it, offering %s besides",
    async (_, methods, rest) => {
      const shown = opened();
      await open(
        methods,
        {
          [PAL_SETUP]: refusal(402, "payment_failed", "PayPal didn't save your PayPal account. Nothing was saved.", {
            code: "instrument_declined",
          }),
        },
        BACK,
      );
      await shown;
      expect(said(palWindow().get(".alert-danger"))).toBe(
        `PayPal didn't save your PayPal account. Nothing was saved. ${rest}`,
      );
      expect(toasts()).toEqual([]);
    },
  );

  it("says one PayPal refused without a code as not saved, and anything else in the server's words", async () => {
    let shown = opened();
    const w = await open(blueHeron, { [PAL_SETUP]: refusal(402, "payment_failed", "Not saved.") }, BACK);
    await shown;
    expect(said(palWindow().get(".alert-danger"))).toContain("PayPal didn't save your PayPal account.");
    w.unmount();

    shown = opened();
    await open(
      blueHeron,
      { [PAL_SETUP]: refusal(409, "conflict", "That saving was called off. Add your PayPal account again.") },
      BACK,
    );
    await shown;
    expect(said(palWindow().get(".alert-danger.small"))).toBe(
      "That saving was called off. Add your PayPal account again.",
    );
    expect(asked(fetchMock).slice(-4)).toEqual([...READ, PAL_SETUP]);
  });

  it("reads the ways again when the server says PayPal is no longer offered", async () => {
    const w = await open(blueHeron, {
      [SAVE]: refusal(422, "validation_failed", "Choose a way to pay that is offered."),
    });
    await addPayPal(w);
    await palButton().trigger("click");
    await flushPromises();
    expect(said(palWindow().get(".alert-danger.small"))).toBe("Choose a way to pay that is offered.");
    expect(asked(fetchMock).slice(-4)).toEqual([SAVE, ...READ]);
    expect(leaveFor).not.toHaveBeenCalled();
  });

  it("goes back to PayPal's page when PayPal still waits for the customer to agree", async () => {
    await open(blueHeron, { [PAL_SETUP]: opensPayPal }, BACK);
    expect(leaveFor).toHaveBeenCalledWith(PAYPAL_PAGE);
  });

  it("removes the account saved, saying so, and offers another", async () => {
    let reads = 0;
    const methods = () => json(reads++ === 0 ? { ...blueHeron, saved: [stay] } : blueHeron);
    const w = await open(methods, { "DELETE /portal/payment-methods/12": () => new Response(null, { status: 204 }) });
    await button(w, "Remove PayPal").trigger("click");
    await flushPromises();
    expect(toasts()).toEqual([["success", "Your PayPal account is removed."]]);
    expect(w.findAll(".card-body > .d-flex > button").map((b) => said(b))).toEqual([
      "Add a card",
      "Add a bank account",
      "Add a PayPal account",
    ]);
  });

  it("is still spoken of while one is saved that PayPal no longer saves, and kept from staff viewing the portal", async () => {
    usePortalSessionStore().me = viewed;
    const w = await open({ ...blueHeron, methods: ["card", "bank_account"], saved: [stay] });
    expect(said(w.get(".bc-head"))).toContain("The cards, bank accounts and PayPal accounts you pay with.");
    expect(rows(w)).toEqual(["PayPal stay@blueheroninn.example · saved Dec 3 Remove"]);
    w.unmount();

    const offered = await open(blueHeron);
    expect(button(offered, "Add a PayPal account").attributes("disabled")).toBeDefined();
    await button(offered, "Add a PayPal account").trigger("click");
    await flushPromises();
    expect(palWindow().classes()).not.toContain("show");
  });
});

// Blue Heron's autopay, off, which may charge a PayPal account too, in words that name PayPal's 3.5% fee; and on with
// their PayPal account once it is saved. paying has Website care for it to pay, from January 1.
const palSaid = (when: string): string =>
  `You let Fjord Works charge this PayPal account for each of your subscription invoices ${when}. You can turn this off at any time in the portal.` +
  "\n\nA 3.5% processing fee is added to each PayPal payment.";
const palWords = { issued: palSaid("on the day it is issued"), due: palSaid("on its due date") };
const heronOff: Autopay = {
  ...autopayOff,
  kinds: ["card", "paypal", "bank_account"],
  paypal_fee: { percent: 3.5, fixed: 0 },
  words: { ...autopayOff.words, paypal: palWords },
};
const heronOn: Autopay = { ...heronOff, status: "on", method: stay, methods: [stay] };
const palSwitch = () => palWindow().find<HTMLInputElement>('input[role="switch"]');
const palAgreeing = () => said(palWindow().get('[data-test="agree"]'));

describe("a PayPal account for autopay", () => {
  it("is offered for autopay in PayPal's window, as the drawing's, and agreed to before PayPal's page", async () => {
    const w = await open(blueHeron, { [AUTOPAY]: heronOff, ...paying, [SAVE]: opensPayPal });
    await addPayPal(w);
    expect(palSwitch().element.checked).toBe(true);
    expect(said(palWindow().get(".form-switch"))).toBe(
      "Use it for autopay Pays each invoice of Website care by itself, from January 1, 2027.",
    );
    expect(
      palWindow()
        .get("fieldset")
        .findAll(".form-check")
        .map((c) => said(c)),
    ).toEqual(["The day each invoice is issued · next Jan 1, 2027", "Its due date, 15 days later · next Jan 16, 2027"]);
    expect(palAgreeing()).toBe(`What you agree to ${flat(palWords.issued)}`);
    // What it says, then the switch, When it charges and what is agreed to, and PayPal's button last.
    expect(
      [...palWindow().get(".modal-body").element.children].map((e) =>
        e.matches("p")
          ? "p"
          : e.querySelector(".form-switch")
            ? "autopay"
            : e.querySelector(".bc-portal-paypal")
              ? "button"
              : "?",
      ),
    ).toEqual(["p", "autopay", "button", "p"]);
    await palWindow().get("fieldset").findAll("input")[1]!.setValue(true);
    expect(palAgreeing()).toBe(`What you agree to ${flat(palWords.due)}`);
    expect(
      palWindow()
        .findAll(".modal-footer button")
        .map((b) => said(b)),
    ).toEqual(["Cancel"]);

    await palButton().trigger("click");
    await flushPromises();
    expect(sent(fetchMock, SAVE)).toEqual({
      method: "paypal",
      token: "",
      replaces: 0,
      autopay: { charge_on: "due", words: palWords.due },
    });
    expect(leaveFor).toHaveBeenCalledWith(PAYPAL_PAGE);
  });

  it("is saved without autopay when the switch is off", async () => {
    const w = await open(blueHeron, { [AUTOPAY]: heronOff, ...paying, [SAVE]: opensPayPal });
    await addPayPal(w);
    await palSwitch().setValue(false);
    expect(palWindow().find('[data-test="agree"]').exists()).toBe(false);
    expect(palWindow().find("fieldset").exists()).toBe(false);
    await palButton().trigger("click");
    await flushPromises();
    expect(sent(fetchMock, SAVE)).toEqual({ method: "paypal", token: "", replaces: 0 });
    // Opened again, it is on again, as it was first.
    w.unmount();
    const again = await open(blueHeron, { [AUTOPAY]: heronOff, ...paying });
    await addPayPal(again);
    expect(palSwitch().element.checked).toBe(true);
  });

  it("moves autopay to it from the card autopay charges, on the day autopay keeps", async () => {
    const onCard: Autopay = { ...heronOff, status: "on", method: visa, methods: [visa], charge_on: "due" };
    const w = await open({ ...blueHeron, saved: [visa] }, { [AUTOPAY]: onCard, ...paying, [SAVE]: opensPayPal });
    await addPayPal(w);
    expect(said(palWindow().get(".form-switch"))).toBe(
      "Use it for autopay Autopay uses Visa ••4242 now, and moves to this PayPal account.",
    );
    expect(palWindow().find("fieldset").exists()).toBe(false);
    expect(palWindow().get('[data-test="agree"]').classes()).toContain("mt-2");
    expect(palAgreeing()).toBe(`What you agree to ${flat(palWords.due)}`);
    await palButton().trigger("click");
    await flushPromises();
    expect(sent(fetchMock, SAVE)).toMatchObject({ autopay: { charge_on: "due", words: palWords.due } });
  });

  it("offers no switch while autopay may charge no PayPal account, nor while staff view the portal", async () => {
    let w = await open(blueHeron, { ...paying });
    await addPayPal(w);
    expect(palSwitch().exists()).toBe(false);
    w.unmount();
    usePortalSessionStore().me = viewed;
    w = await open(blueHeron, { [AUTOPAY]: heronOff, ...paying });
    expect(button(w, "Add a PayPal account").attributes("disabled")).toBeDefined();
  });

  it("says autopay charges the account once the customer is back from PayPal with it saved", async () => {
    let reads = 0;
    let autos = 0;
    const methods = () => json(reads++ === 0 ? blueHeron : { ...blueHeron, saved: [stay] });
    const autopay = () => json(autos++ === 0 ? heronOff : heronOn);
    await open(methods, { [AUTOPAY]: autopay, ...paying, [PAL_SETUP]: stay }, BACK);
    expect(toasts()).toEqual([["success", "Your PayPal account is saved. Autopay charges it from now on."]]);
    // The account card beside the page reads autopay again, as the page does.
    expect(asked(fetchMock)).toEqual([...READ, PAL_SETUP, ...READ, AUTOPAY, SUBS]);
  });

  it("says the next charge of the first listed when autopay charges two on the same day", async () => {
    const backups = { ...care, id: 10, name: "Backups", next: { ...care.next!, total: 1000 } };
    const w = await open(
      { ...blueHeron, saved: [stay] },
      { [AUTOPAY]: heronOn, [SUBS]: { subscriptions: [care, backups], today } },
    );
    expect(rows(w)[0]).toContain("Pays Website care and Backups · next $983.25 on Jan 1, 2027, with the 3.5% fee");
  });

  it("says what the account autopay charges pays and its next charge, with PayPal's fee, and keeps it", async () => {
    let w = await open({ ...blueHeron, saved: [stay] }, { [AUTOPAY]: heronOn, ...paying });
    expect(rows(w)).toEqual([
      "PayPal Autopay stay@blueheroninn.example · saved Dec 3 Pays Website care · next $983.25 on Jan 1, 2027, with the 3.5% fee Remove",
    ]);
    expect(button(w, "Remove PayPal").attributes()).toMatchObject({
      disabled: "",
      title: "Autopay uses this PayPal account. Move autopay to another method first.",
    });
    // PayPal's fees came to more than the card's, and autopay could charge a bank account instead.
    expect(said(w.findAll(".card")[1]!)).toBe(
      "Skip the PayPal fee with a bank account You have paid $284.33 in PayPal fees this year, 3.5% of each PayPal payment. A bank account has no fee, and autopay can use it instead. Add one",
    );
    w.unmount();
    // On the due date, and without a fee while PayPal has none, which leaves the card's nudge.
    w = await open(
      { ...blueHeron, saved: [stay], paypal_fee: { percent: 0, fixed: 0 } },
      { [AUTOPAY]: { ...heronOn, charge_on: "due", paypal_fee: { percent: 0, fixed: 0 } }, ...paying },
    );
    expect(rows(w)[0]).toContain("Pays Website care · next $950.00 on Jan 16, 2027 Remove");
    expect(said(w.findAll(".card")[1]!)).toBe(
      "Skip the card fee with a bank account You have paid $128.84 in card fees this year, 3% of each card payment. A bank account has no fee, and autopay can use it instead. Add one",
    );
    w.unmount();
    // With no invoice coming it says what it pays; with nothing to pay, nothing more; and while autopay may charge no
    // bank account, the nudge says nothing of autopay.
    w = await open(
      { ...blueHeron, saved: [stay] },
      {
        [AUTOPAY]: { ...heronOn, kinds: ["card", "paypal"] },
        [SUBS]: { subscriptions: [{ ...care, next: null }], today },
      },
    );
    expect(rows(w)[0]).toBe("PayPal Autopay stay@blueheroninn.example · saved Dec 3 Pays Website care Remove");
    expect(said(w.findAll(".card")[1]!)).toContain("A bank account has no fee. Add one");
    w.unmount();
    w = await open({ ...blueHeron, saved: [stay] }, { [AUTOPAY]: heronOn });
    expect(rows(w)[0]).toBe("PayPal Autopay stay@blueheroninn.example · saved Dec 3 Remove");
  });

  it("reads the page again when the words agreed to changed, to show them as they are now", async () => {
    let autos = 0;
    const changed = { ...palWords, issued: "I agree to be charged." };
    const autopay = () =>
      json(autos++ === 0 ? heronOff : { ...heronOff, words: { ...heronOff.words, paypal: changed } });
    const w = await open(blueHeron, {
      [AUTOPAY]: autopay,
      ...paying,
      [SAVE]: refusal(
        409,
        "words_changed",
        "What you agree to has changed. Read it again before you turn autopay on.",
        {
          words: "I agree to be charged.",
        },
      ),
    });
    await addPayPal(w);
    await palButton().trigger("click");
    await flushPromises();
    expect(said(palWindow().get(".alert-danger.small"))).toBe(
      "What you agree to has changed. Read it again before you turn autopay on.",
    );
    expect(asked(fetchMock).slice(-4)).toEqual([SAVE, ...READ]);
    expect(palAgreeing()).toBe("What you agree to I agree to be charged.");
    expect(leaveFor).not.toHaveBeenCalled();
  });
});
