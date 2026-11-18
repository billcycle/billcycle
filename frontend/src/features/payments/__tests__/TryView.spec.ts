// SPDX-License-Identifier: Apache-2.0
import { DOMWrapper, flushPromises, mount, type VueWrapper } from "@vue/test-utils";
import { afterEach, beforeEach, describe, expect, it, vi } from "vitest";
import { createMemoryHistory, createRouter, type Router } from "vue-router";

import { answer, asked, held, type Answers } from "@/__tests__/answer";
import { notices } from "@/__tests__/notices";
import { json, sam } from "@/__tests__/staff";
import type { DeclinedTry } from "@/features/payments/api";
import TryView from "@/features/payments/TryView.vue";
import { useAdminSessionStore, type Staff } from "@/stores/adminSession";
import { useTitleStore } from "@/stores/title";
import { useToastsStore } from "@/stores/toasts";

import { chargedVisa, declinedTryPage, harborRef } from "./payments";

const fetchMock = vi.fn<typeof fetch>();
// The days are said as this year's, which leaves the year out, on the tests' today.
beforeEach(() => {
  vi.stubGlobal("fetch", fetchMock);
  vi.setSystemTime(new Date(2026, 11, 8, 12, 0));
});
let wrapper: VueWrapper | null = null;
afterEach(() => {
  wrapper?.unmount();
  wrapper = null;
  fetchMock.mockReset();
  vi.unstubAllGlobals();
  vi.useRealTimers();
});

// The roles, by what they may do about a try: a biller tries again now and asks for a new card, and a viewer reads.
const biller: Staff = {
  ...sam,
  role: "billing",
  permissions: ["customers.read", "payments.charge", "autopay.turn_on", "records.read"],
};
const viewer: Staff = { ...sam, role: "viewer", permissions: ["customers.read"] };

const TRY = "GET /admin/payments/tries/INV-2026-0004/2";
const TRY_NOW = "POST /admin/payments/tries/INV-2026-0004";
const ASK = "POST /admin/payments/tries/INV-2026-0004/card-requests";
const FAILING = "GET /admin/subscriptions/failing";

const Blank = { template: "<p>page</p>" };
async function open(at = "/payments/tries/INV-2026-0004/2", me: Staff = biller, more: Answers = {}): Promise<Router> {
  useAdminSessionStore().me = me;
  answer(fetchMock, { [TRY]: declinedTryPage(), [FAILING]: { count: 1 }, ...more });
  const router = createRouter({
    history: createMemoryHistory(),
    routes: [
      { path: "/payments/tries/:invoice/:attempt", name: "admin-payment-try", component: TryView },
      { path: "/payments", name: "admin-payments", component: Blank },
      { path: "/customers/:slug", name: "admin-customer", component: Blank },
      { path: "/invoices/:number", name: "admin-invoice", component: Blank },
      { path: "/payment-events/:event?", name: "admin-payment-events", component: Blank },
      { path: "/:pathMatch(.*)*", name: "admin-not-found", component: { template: "<p>Page not found</p>" } },
    ],
  });
  await router.push(at);
  wrapper = mount({ template: "<RouterView />" }, { global: { plugins: [router] }, attachTo: document.body });
  await flushPromises();
  return router;
}

// The cards, by what each heads itself.
function card(title: string): DOMWrapper<Element> {
  const found = wrapper!.findAll(".card").find((c) => c.find(".card-header h2").text() === title);
  return new DOMWrapper(found!.element);
}
const lines = () =>
  card("The try")
    .findAll(".bc-row-line")
    .map((l) => l.text());
// The details as their names and what each says.
const details = () =>
  card("Details")
    .findAll("dt")
    .map((dt) => [dt.text(), dt.element.nextElementSibling!.textContent!.trim()]);
// The trail as each entry's sentence and when it happened.
const trail = () =>
  wrapper!
    .findAll(".bc-tl li")
    .map((li) => li.text().replace(li.get(".when").text(), "").trim() + " | " + li.get(".when").text());
const notice = () => wrapper!.get("[data-test=try-notice]");
const buttons = () => wrapper!.findAll(".bc-acts button").map((b) => b.text());
const toasts = () => useToastsStore().items.map((t) => t.message);

describe("a try autopay made that the bank declined", () => {
  it("is what it tried to charge, what it was for, its details and its trail, as the drawing has it", async () => {
    await open();
    expect(asked(fetchMock)).toEqual([TRY]);
    expect(wrapper!.get("h1").text()).toBe("Autopay try 2Failed");
    expect(wrapper!.get("h1 .bc-badge").attributes("data-tone")).toBe("danger");
    expect(wrapper!.get(".bc-sub").text()).toBe("Harbor & Pine Dental · December 7, 2026 · INV-2026-0004");
    expect(wrapper!.get(".bc-sub a").attributes("href")).toBe("/customers/harbor-pine-dental");
    // The tab says which try it is, and the bar leads back to the Failed tab, ending with the try.
    const titles = useTitleStore();
    expect(titles.own).toBe("Autopay try 2");
    expect(titles.crumb).toBe("Try 2");
    expect(titles.trail).toEqual([{ words: "Payments", to: { name: "admin-payments", query: { show: "failed" } } }]);
    expect(buttons()).toEqual(["Try now", "Ask for a new card"]);
    expect(wrapper!.get("[data-test=try-now]").classes()).toContain("btn-primary");
    expect(wrapper!.find("[data-test=try-now] .bi-arrow-repeat").exists()).toBe(true);
    expect(wrapper!.find("[data-test=ask-for-card] .bi-envelope").exists()).toBe(true);
    // Over the page: no money moved, what the bank said, and the next try, the third of 4.
    expect(notice().classes()).toContain("alert-danger");
    expect(notice().get("b").text()).toBe("No money moved.");
    expect(notice().text()).toBe(
      "No money moved. The bank said: Your card has insufficient funds (insufficient_funds). The next try is " +
        "December 9, 2026, the third of 4.",
    );
    // The try: the card it tried, what it tried to charge with the card fee on top, and nothing moved.
    expect(card("The try").get(".bc-label").text()).toBe("Tried on Visa ••4242");
    expect(card("The try").get(".bc-figure").text()).toBe("$1,069.85");
    expect(lines()).toEqual(["Toward invoices$1,038.69", "Card processing fee, 3%$31.16", "Moved$0.00"]);
    expect(
      card("What it was for")
        .findAll("th")
        .map((th) => th.text()),
    ).toEqual(["Invoice", "For", "Tried"]);
    const row = card("What it was for").get("tbody tr");
    expect(row.findAll("td").map((td) => td.text())).toEqual(["INV-2026-0004", "Website care, December", "$1,038.69"]);
    expect(row.get("a").attributes("href")).toBe("/invoices/INV-2026-0004");
    expect(row.classes()).toEqual(["bc-row-open"]);
    // What it tried is on the left, and the details on the right, from 1200 pixels wide, as drawn.
    expect(wrapper!.findAll(".row.g-4 > div").map((d) => d.classes()[0])).toEqual(["col-xl-7", "col-xl-5"]);
    expect(details()).toEqual([
      ["Customer", "Harbor & Pine Dental"],
      ["Method", "VISAVisa ••4242Expires 08/28"],
      ["When", "Dec 7, 2026, 7:01 AM"],
      ["How", "Autopay, tried on its own"],
      ["Stripe", "insufficient_funds"],
      ["Receipt", "No receipt: nothing was paid"],
    ]);
    expect(card("Details").get("dd .font-monospace").text()).toBe("insufficient_funds");
    // Its trail: the next try, the email that told Dana Whitlock, and Stripe's event, in red, which leads to it.
    expect(trail()).toEqual([
      "Try 3 of 4, on its own | Dec 9",
      "Emailed Dana Whitlock: autopay failed, we'll try again Dec 9 | Yesterday, 7:02 AM",
      "Stripe: payment_intent.payment_failed | Yesterday, 7:01 AM",
    ]);
    expect(wrapper!.findAll(".bc-tl li").map((li) => li.classes())).toEqual([["accent"], [], ["danger"]]);
    expect(wrapper!.get(".bc-tl li.danger a").attributes("href")).toBe("/payment-events/evt_3Qd9");
  });

  it("opens the invoice from the whole row of what it was for", async () => {
    const router = await open();
    await card("What it was for").findAll("tbody td")[2]!.trigger("click");
    await flushPromises();
    expect(router.currentRoute.value.fullPath).toBe("/invoices/INV-2026-0004");
  });

  it("opens the invoice once from its number in the row, a click on the link being the link's own", async () => {
    const router = await open();
    const push = vi.spyOn(router, "push");
    await card("What it was for").get("tbody a").trigger("click");
    await flushPromises();
    expect(router.currentRoute.value.fullPath).toBe("/invoices/INV-2026-0004");
    expect(push).toHaveBeenCalledTimes(1);
  });

  it("says a card with no fee charged none, that the bank gave no reason, and nothing more once autopay is done with it", async () => {
    await open("/payments/tries/INV-2026-0004/2", viewer, {
      [TRY]: declinedTryPage({ fee: 0, amount: 103869, reason: "", code: "", state: "waiting", next: "", said: "" }),
    });
    expect(lines()).toEqual(["Toward invoices$1,038.69", "FeesNone", "Moved$0.00"]);
    expect(notice().text()).toBe("No money moved. The bank gave no reason.");
  });

  it("says who tried it now, an earlier try with no next, and a bank account with no fee and no code", async () => {
    await open("/payments/tries/INV-2026-0004/1", viewer, {
      "GET /admin/payments/tries/INV-2026-0004/1": declinedTryPage({
        attempt: 1,
        at: new Date(2026, 11, 2, 7, 1).toISOString(),
        latest: false,
        said: "2026-12-07",
        by: "Sam Ortiz",
        method: "bank_account",
        card: "",
        bank: "Ledyard Bank",
        last4: "3307",
        fee: 0,
        amount: 103869,
        code: "",
        reason: "The bank account has insufficient funds.",
        charged: null,
        events: [],
      }),
    });
    // A viewer reads it and does neither.
    expect(wrapper!.find(".bc-acts").exists()).toBe(false);
    expect(notice().text()).toBe("No money moved. The bank said: The bank account has insufficient funds.");
    expect(card("The try").get(".bc-label").text()).toBe("Tried on Ledyard Bank ••3307");
    expect(lines()).toEqual(["Toward invoices$1,038.69", "Processing feeNone on bank payments", "Moved$0.00"]);
    expect(details()).toEqual([
      ["Customer", "Harbor & Pine Dental"],
      ["Method", "Ledyard Bank ••3307"],
      ["When", "Dec 2, 2026, 7:01 AM"],
      ["How", "Autopay, tried now by Sam Ortiz"],
      ["Receipt", "No receipt: nothing was paid"],
    ]);
    // The next try was made since, so there is none to head the trail; the email said the day it was to be.
    expect(trail()).toEqual(["Emailed Dana Whitlock: autopay failed, we'll try again Dec 7 | Yesterday, 7:02 AM"]);
  });

  it("names PayPal's fee by its terms on a try made with PayPal", async () => {
    await open("/payments/tries/INV-2026-0004/2", biller, {
      [TRY]: declinedTryPage({
        method: "paypal",
        card: "",
        last4: "",
        fee: 3635,
        amount: 103869 + 3635,
        fee_percent: 3.5,
        provider: "paypal",
        charged: null,
      }),
    });
    expect(card("The try").get(".bc-label").text()).toBe("Tried on PayPal");
    expect(lines()).toEqual(["Toward invoices$1,038.69", "PayPal processing fee, 3.5%$36.35", "Moved$0.00"]);
  });

  // A fee kept with neither a percent nor a fixed part is named alone rather than "0%".
  it.each<[string, Partial<DeclinedTry>, string]>([
    ["a card's", {}, "Card processing fee$31.16"],
    [
      "PayPal's",
      { method: "paypal", card: "", last4: "", provider: "paypal", charged: null },
      "PayPal processing fee$31.16",
    ],
  ])("names %s fee kept without its terms by its name alone", async (_, more, said) => {
    await open("/payments/tries/INV-2026-0004/2", biller, {
      [TRY]: declinedTryPage({ ...more, fee_percent: 0, fee_fixed: 0 }),
    });
    expect(lines()[1]).toBe(said);
  });

  // PayPal declined it, not a bank, as the email that told the customer says.
  it.each([
    [
      "with its code",
      { reason: "The instrument was declined.", code: "INSTRUMENT_DECLINED" },
      "No money moved. PayPal said: The instrument was declined (INSTRUMENT_DECLINED).",
    ],
    [
      "without a code",
      { reason: "The instrument was declined.", code: "" },
      "No money moved. PayPal said: The instrument was declined.",
    ],
    ["with no reason", { reason: "", code: "instrument_declined" }, "No money moved. PayPal gave no reason."],
  ])("says what PayPal said of a try made with PayPal, %s", async (_, said, words) => {
    await open("/payments/tries/INV-2026-0004/2", biller, {
      [TRY]: declinedTryPage({ method: "paypal", card: "", last4: "", provider: "paypal", charged: null, ...said }),
    });
    expect(notice().text().slice(0, words.length)).toBe(words);
    expect(notice().text()).not.toContain("bank");
  });

  it.each([
    [
      "kept due, autopay paused",
      { state: "kept_due", paused: true },
      "That was the last try, so the invoice stays due, and autopay is paused for Harbor & Pine Dental until they update the card.",
      ["Ask for a new card"],
    ],
    [
      "uncollectible",
      { state: "uncollectible", paused: false },
      "That was the last try, so the invoice is marked uncollectible.",
      ["Ask for a new card"],
    ],
    ["stopped", { state: "stopped" }, "Autopay stopped before its next try, so the invoice is paid by hand.", []],
    ["with no try left", { next: "" }, "There is no try left to make.", ["Try now", "Ask for a new card"]],
    ["paid since", { invoice_status: "paid", state: "charged" }, "INV-2026-0004 has been paid since.", []],
    ["voided since", { invoice_status: "void" }, "INV-2026-0004 has been voided since.", []],
  ] as const)("says what came of the invoice after it: %s", async (_, more, said, offered) => {
    await open("/payments/tries/INV-2026-0004/2", biller, {
      [TRY]: declinedTryPage({ next: "", said: "", ...more }),
    });
    expect(notice().text()).toBe(
      `No money moved. The bank said: Your card has insufficient funds (insufficient_funds). ${said}`,
    );
    expect(buttons()).toEqual(offered);
  });

  it("says the email told the customer it was the last try, and leaves out an email not yet gone", async () => {
    await open("/payments/tries/INV-2026-0004/2", biller, {
      [TRY]: declinedTryPage({
        state: "kept_due",
        next: "",
        said: "",
        events: [],
        emails: [
          {
            name: "",
            to: "dana@harborpine.example",
            status: "sent",
            sent_at: new Date(2026, 11, 7, 7, 2).toISOString(),
          },
          { name: "Dana Whitlock", to: "dana@harborpine.example", status: "queued", sent_at: null },
        ],
      }),
    });
    expect(trail()).toEqual(["Emailed dana@harborpine.example: autopay failed on its last try | Yesterday, 7:02 AM"]);
  });

  // Stripe words a payment the bank wants the customer to approve for its developers: the page says it in BillCycle's
  // words, with the code, and that autopay tries the invoice no more; the email said as much. Staff are offered to ask
  // the customer to pay it.
  it.each([
    ["the bank", { method: "card" as const }, "The bank wants the customer to approve this payment themselves"],
    [
      "PayPal",
      { method: "paypal" as const, card: "", last4: "", provider: "paypal", charged: null },
      "PayPal wants the customer to approve this payment themselves",
    ],
  ])("says %s wanted the customer to approve it, and that the invoice is left to them", async (_, more, wants) => {
    await open("/payments/tries/INV-2026-0004/2", biller, {
      [TRY]: declinedTryPage({
        ...more,
        code: "authentication_required",
        reason:
          "This payment requires authentication. If the customer is off session, ask them to return to your application and complete the payment.",
        state: "kept_due",
        next: "",
        said: "",
        events: [],
        emails: [
          {
            name: "Dana Whitlock",
            to: "dana@harborpine.example",
            status: "sent",
            sent_at: new Date(2026, 11, 7, 7, 2).toISOString(),
          },
        ],
      }),
    });
    expect(notice().text()).toBe(
      `No money moved. ${wants} (authentication_required). Autopay can't, so it doesn't try again: the invoice stays due for Dana Whitlock to pay.`,
    );
    expect(trail()).toEqual([
      "Emailed Dana Whitlock: autopay failed, for them to approve the payment | Yesterday, 7:02 AM",
    ]);
    // The card is fine, so staff ask the customer to pay the invoice, from its link, not for another.
    expect(buttons()).toEqual(["Ask to pay this invoice"]);
  });

  it("leaves the invoice to the customer, by their name, where their contact has none", async () => {
    await open("/payments/tries/INV-2026-0004/2", biller, {
      [TRY]: declinedTryPage({ code: "authentication_required", state: "kept_due", next: "", said: "", contact: "" }),
    });
    expect(notice().text()).toContain("the invoice stays due for Harbor & Pine Dental to pay.");
  });

  it("reddens in its trail only the provider's word that it was declined", async () => {
    const event = declinedTryPage().events[0]!;
    await open("/payments/tries/INV-2026-0004/2", viewer, {
      [TRY]: declinedTryPage({
        latest: false,
        emails: [],
        events: [event, { ...event, event: "evt_3Qd8", type: "payment_intent.created" }],
      }),
    });
    expect(
      wrapper!.findAll(".bc-tl li").map((li) => [li.text().split(": ")[1]!.split("Yest")[0], li.classes()]),
    ).toEqual([
      ["payment_intent.payment_failed", ["danger"]],
      ["payment_intent.created", []],
    ]);
  });

  it("has no trail with nothing in it, and says an event it could not apply failed", async () => {
    await open("/payments/tries/INV-2026-0004/2", viewer, {
      [TRY]: declinedTryPage({ latest: false, emails: [], events: [] }),
    });
    expect(wrapper!.findAll(".card-header h2").map((h) => h.text())).toEqual(["The try", "What it was for", "Details"]);
    wrapper!.unmount();
    await open("/payments/tries/INV-2026-0004/2", viewer, {
      [TRY]: declinedTryPage({
        emails: [],
        events: [{ ...declinedTryPage().events[0]!, type: "charge.failed", status: "failed" }],
      }),
    });
    // A viewer, who may not read payment events, sees the event's name alone.
    expect(trail()).toEqual([
      "Try 3 of 4, on its own | Dec 9",
      "Stripe: charge.failed, which failed to process | Yesterday, 7:01 AM",
    ]);
    expect(wrapper!.find(".bc-tl a").exists()).toBe(false);
  });

  it("tries again now, says what the payment came to, and reads it again", async () => {
    await open("/payments/tries/INV-2026-0004/2", biller, {
      [TRY_NOW]: () => json({ reference: "try-0011", status: "succeeded", payment: chargedVisa() }, 201),
    });
    answer(fetchMock, {
      [TRY]: declinedTryPage({ latest: false, state: "charged", invoice_status: "paid", next: "" }),
      [TRY_NOW]: () => json({ reference: "try-0011", status: "succeeded", payment: chargedVisa() }, 201),
      [FAILING]: { count: 0 },
    });
    await wrapper!.get("[data-test=try-now]").trigger("click");
    await flushPromises();
    expect(asked(fetchMock).slice(1)).toEqual([TRY_NOW, FAILING, TRY]);
    expect(toasts()).toEqual(["PAY-2026-0415 charged: $2,407.42 to Visa ••4242."]);
    expect(notice().text()).toContain("INV-2026-0004 has been paid since.");
    expect(buttons()).toEqual([]);
  });

  // What came of it is said as Charge says it: a bank payment only starts, and the provider may still be at a card's.
  it.each([
    [
      "that a bank payment started",
      () =>
        chargedVisa({
          status: "pending",
          method: "bank_account",
          card: "",
          bank: "Ledyard Bank",
          last4: "3307",
          fee: 0,
        }),
      "PAY-2026-0415 started: $2,337.30 from Ledyard Bank ••3307, clearing in a few business days.",
    ],
    [
      "that the provider is still at it",
      () => null,
      "Autopay's try is still going through. The invoice shows the payment once it does.",
    ],
  ])("tries again now, and says %s", async (_, made, said) => {
    await open("/payments/tries/INV-2026-0004/2", biller, {
      [TRY_NOW]: () => json({ reference: "try-0011", status: "processing", payment: made() }, 201),
    });
    await wrapper!.get("[data-test=try-now]").trigger("click");
    await flushPromises();
    expect(toasts()).toEqual([said]);
  });

  it("says which invoice was tried again once the page has been left", async () => {
    const late = held();
    const router = await open("/payments/tries/INV-2026-0004/2", biller, { [TRY_NOW]: late.answer });
    await wrapper!.get("[data-test=try-now]").trigger("click");
    await router.push("/nowhere");
    await late.give(json({ reference: "try-0011", status: "processing", payment: null }, 201));
    expect(notices()).toEqual([
      "INV-2026-0004 Autopay's try is still going through. The invoice shows the payment once it does.",
    ]);
  });

  it("asks for the rail's count of failing subscriptions again only for a role that sees it", async () => {
    await open(
      "/payments/tries/INV-2026-0004/2",
      { ...biller, permissions: ["payments.charge"] },
      { [TRY_NOW]: () => json({ reference: "try-0011", status: "succeeded", payment: chargedVisa() }, 201) },
    );
    await wrapper!.get("[data-test=try-now]").trigger("click");
    await flushPromises();
    expect(asked(fetchMock).slice(1)).toEqual([TRY_NOW, TRY]);
  });

  it("says why a try now was declined, over the page read again", async () => {
    await open();
    answer(fetchMock, {
      [TRY]: declinedTryPage({ latest: false }),
      [TRY_NOW]: () =>
        json(
          {
            error: "The bank declined the card: Your card has insufficient funds.",
            code: "payment_failed",
            details: { code: "insufficient_funds", reference: "try-0012" },
          },
          402,
        ),
      [FAILING]: { count: 1 },
    });
    await wrapper!.get("[data-test=try-now]").trigger("click");
    await flushPromises();
    expect(toasts()).toEqual([]);
    expect(wrapper!.get(".alert-danger[role=alert]").text()).toBe(
      "The bank declined the card: Your card has insufficient funds.",
    );
  });

  it("asks the customer for a new card, and says whom it emailed", async () => {
    await open("/payments/tries/INV-2026-0004/2", biller, {
      [ASK]: () => new Response(null, { status: 204 }),
      [TRY]: declinedTryPage({ contact: "", customer: harborRef }),
    });
    await wrapper!.get("[data-test=ask-for-card]").trigger("click");
    await flushPromises();
    expect(asked(fetchMock).slice(1)).toEqual([ASK, TRY]);
    expect(toasts()).toEqual(["Harbor & Pine Dental was emailed for a new card."]);
  });

  it("asks for a PayPal account it declined to be updated, naming it by its address, and says another method starts autopay again", async () => {
    await open("/payments/tries/INV-2026-0004/2", biller, {
      [ASK]: () => new Response(null, { status: 204 }),
      [TRY]: declinedTryPage({
        method: "paypal",
        card: "",
        last4: "",
        payer_email: "office@harborpine.example",
        provider: "paypal",
        charged: null,
        state: "kept_due",
        paused: true,
        next: "",
        said: "",
      }),
    });
    expect(notice().text()).toContain(
      "That was the last try, so the invoice stays due, and autopay is paused for Harbor & Pine Dental until they choose another method for it.",
    );
    expect(buttons()).toEqual(["Ask to update PayPal"]);
    await wrapper!.get("[data-test=ask-for-card]").trigger("click");
    await flushPromises();
    expect(toasts()).toEqual(["Dana Whitlock was emailed to update PayPal (office@harborpine.example)."]);
  });

  it("is the not-found page, at the address asked for, for a try that is not there", async () => {
    const router = await open("/payments/tries/INV-2026-0004/9?from=list", biller, {
      "GET /admin/payments/tries/INV-2026-0004/9": () =>
        json({ error: "Autopay has no failed try 9 at INV-2026-0004.", code: "not_found" }, 404),
    });
    expect(router.currentRoute.value.name).toBe("admin-not-found");
    expect(router.currentRoute.value.fullPath).toBe("/payments/tries/INV-2026-0004/9?from=list");
    expect(wrapper!.text()).toBe("Page not found");
    expect(asked(fetchMock)).toEqual(["GET /admin/payments/tries/INV-2026-0004/9"]);
  });

  it("says when it could not be read", async () => {
    await open("/payments/tries/INV-2026-0004/2", biller, {
      [TRY]: () => json({ error: "internal error", code: "internal_error" }, 500),
    });
    expect(wrapper!.get(".alert-danger").text()).toBe("Something went wrong on the server. Try again in a moment.");
    expect(wrapper!.find("h1").exists()).toBe(false);
    expect(useTitleStore().own).toBe("");
  });

  it("reads the try the address names, its invoice's number written as it is", async () => {
    await open("/payments/tries/INV%202026%2F4/1", biller, {
      "GET /admin/payments/tries/INV%202026%2F4/1": declinedTryPage({ invoice: "INV 2026/4", attempt: 1 }),
    });
    expect(asked(fetchMock)[0]).toBe("GET /admin/payments/tries/INV%202026%2F4/1");
    expect(wrapper!.get("h1").text()).toBe("Autopay try 1Failed");
  });
});
