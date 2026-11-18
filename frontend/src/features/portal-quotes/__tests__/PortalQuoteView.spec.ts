// SPDX-License-Identifier: Apache-2.0
import { DOMWrapper, flushPromises, mount, type VueWrapper } from "@vue/test-utils";
import { afterEach, beforeEach, describe, expect, it, vi } from "vitest";
import { createMemoryHistory, createRouter, type Router } from "vue-router";

import { answer, asked, held, sent, type Answers } from "@/__tests__/answer";
import { notices } from "@/__tests__/notices";
import { viewed } from "@/__tests__/portal";
import { json } from "@/__tests__/staff";
import type { OpenedQuote } from "@/features/links/api";
import PortalQuoteView from "@/features/portal-quotes/PortalQuoteView.vue";
import { sentQuote } from "@/features/quotes/__tests__/quotes";
import QuoteSheet from "@/features/quotes/components/QuoteSheet.vue";
import { firstStart, useBusinessStore } from "@/stores/business";
import { usePortalSessionStore } from "@/stores/portalSession";
import { useTitleStore } from "@/stores/title";
import { useToastsStore } from "@/stores/toasts";

const fetchMock = vi.fn<typeof fetch>();
// The days are said as this year's, which leaves the year out, on the day the quote's today is.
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

const QUOTE = "/portal/quotes/QUO-2026-0090";

// opened is Harbor & Pine Dental's quote as the portal shows it on December 8.
function opened(more: Partial<OpenedQuote> = {}): OpenedQuote {
  const q = sentQuote();
  return {
    number: q.number,
    status: "pending",
    today: q.today,
    title: q.title,
    issued_on: q.issued_on,
    valid_until: q.valid_until,
    currency: q.currency,
    note: q.note,
    lines: q.lines,
    taxes: q.taxes,
    subtotal: q.subtotal,
    tax_total: q.tax_total,
    total: q.total,
    monthly_total: q.monthly_total,
    deposit_percent: q.deposit_percent,
    deposit: q.deposit,
    sent_on: q.sent_on,
    sent_as: q.sent_as!,
    version: 1,
    one_time_as: q.one_time_as,
    monthly_as: q.monthly_as,
    subscription: null,
    terms: "Approving this quote accepts the work and the prices above.",
    signer: "Dana Whitlock",
    billed_in: "USD",
    decision: null,
    started: [],
    billed_from: { monthly: "", once: "" },
    ...more,
  };
}

async function open(answers: Answers, at = "/quotes/QUO-2026-0090"): Promise<Router> {
  answer(fetchMock, answers);
  const router = createRouter({
    history: createMemoryHistory(),
    routes: [
      { path: "/quotes", name: "portal-quotes", component: { template: "<p>quotes</p>" } },
      { path: "/quotes/:number", name: "portal-quote", component: PortalQuoteView },
      { path: "/invoices", name: "portal-invoices", component: { template: "<p>invoices</p>" } },
      { path: "/:pathMatch(.*)*", name: "not-found", component: { template: "<p>Page not found</p>" } },
    ],
  });
  await router.push(at);
  wrapper = mount({ template: "<RouterView />" }, { global: { plugins: [router] }, attachTo: document.body });
  await flushPromises();
  return router;
}

// box is the box across the top as it reads, a part to a line.
const box = (w: VueWrapper) => w.findAll(".card-body .row > div").map((col) => col.text());
const button = (words: string) => wrapper!.findAll("button").find((b) => b.text() === words)!;
const toasts = () => useToastsStore().items.map((t) => t.message);

// once is when a window next says it has opened or closed: Bootstrap takes a moment over each.
async function once(event: "shown.bs.modal" | "hidden.bs.modal", title: string): Promise<void> {
  const el = [...document.body.querySelectorAll(".modal")].find(
    (m) => m.querySelector(".modal-title")?.textContent === title,
  )!;
  await new Promise<void>((resolve) => el.addEventListener(event, () => resolve(), { once: true }));
  await flushPromises();
}
const dialog = (title: string) =>
  new DOMWrapper(
    [...document.body.querySelectorAll<HTMLElement>(".modal")].find(
      (m) => m.querySelector(".modal-title")?.textContent === title,
    )!,
  );

// asking is the quote asking for a deposit and adding to a subscription autopay pays, as the drawing's does.
const asking = (more: Partial<OpenedQuote> = {}): OpenedQuote =>
  opened({
    one_time_as: "deposit",
    deposit_percent: 25,
    deposit: 228_474,
    monthly_as: "add",
    subscription: {
      name: "Managed IT & website care",
      status: "active",
      monthly: 95_000,
      starts_on: "2024-03-01",
      made: false,
      method: { method: "card", brand: "visa", bank: "", last4: "4242" },
    },
    ...more,
  });
const approvedBy = (): OpenedQuote =>
  asking({
    status: "approved",
    terms: "",
    subscription: { ...asking().subscription!, monthly: 134_000 },
    decision: {
      answer: "approved",
      by: "Dana Whitlock",
      typed_name: "Dana Whitlock",
      through: "portal",
      given_as: "",
      given_on: "2026-12-06",
      decided_at: new Date(2026, 11, 6, 10, 14).toISOString(),
      reason: "",
    },
    started: [{ part: "deposit", number: "INV-2026-0042", total: 228_474, to: "office@harborpine.example", others: 2 }],
  });

describe("a quote in the portal", () => {
  it("says whom to write to in place of Approve and Decline while answering is turned off", async () => {
    useBusinessStore().facts = {
      name: "Fjord Works",
      email: "billing@fjord.example",
      phone: "",
      version: "1.0.0",
      site: "billing.fjord.example",
      time_zone: "",
      brand: null,
      portal: { ...firstStart, approve: false },
      notice: "",
      can_pay: false,
    };
    await open({ [`GET ${QUOTE}`]: opened() });
    const w = wrapper!;
    expect(w.findAll(".card-body .btn").map((b) => b.text())).toEqual(["Download PDF"]);
    expect(w.get('[data-test="turned-off"]').text()).toBe(
      "To approve or decline, write to billing@fjord.example: Fjord Works records your answer for you.",
    );
  });

  it("shows a quote waiting as drawn: what it comes to, until when it is valid, its PDF and the quote", async () => {
    await open({ [`GET ${QUOTE}`]: opened() });
    const w = wrapper!;
    expect(asked(fetchMock)).toEqual([`GET ${QUOTE}`]);
    const back = w.get("a.link-secondary");
    expect(back.text()).toBe("Quotes");
    expect(back.attributes("href")).toBe("/quotes");
    expect(w.get("h1").text()).toBe("QUO-2026-0090Pending");
    expect(w.get("h1 .bc-badge").attributes("data-status")).toBe("pending");
    expect(w.get(".bc-head .bc-sub").text()).toBe("Second office: network, phones and website · sent Nov 30, 2026");
    expect(useTitleStore().own).toBe("Quote QUO-2026-0090");

    expect(w.get(".bc-label").text()).toBe("One-time total");
    expect(w.get(".bc-figure-plain").text()).toBe("$9,138.95");
    expect(w.get(".card-body .col-md-4 p").text()).toBe("then $390.00 a month");
    expect(w.findAll(".bc-row-line span").map((s) => s.text())).toEqual(["Valid until", "Dec 30 · in 3 weeks"]);
    const buttons = w.findAll(".card-body .btn");
    expect(buttons.map((b) => b.text())).toEqual(["Approve", "Decline", "Download PDF"]);
    expect(buttons[2]!.attributes("href")).toBe("/api/v1/portal/quotes/QUO-2026-0090/pdf?download=1");
    expect(w.get(".card-body hr + .bc-label").text()).toBe("What approving starts");
    expect(w.findAll(".card-body li").map((li) => li.text())).toEqual([
      "An invoice for the one-time total, $9,138.95, sent at once.",
      "$390.00 a month as a new subscription, from January 1, 2027.",
    ]);
    expect(w.findAll(".card-body .row > div").map((c) => c.classes().filter((k) => k.startsWith("order")))).toEqual([
      [],
      ["order-2", "order-md-1"],
      ["order-1", "order-md-2"],
    ]);

    const sheet = w.getComponent(QuoteSheet);
    expect(sheet.props("quote")).toMatchObject({ number: "QUO-2026-0090", total: 913_895 });
    expect(sheet.props("business")).toMatchObject({ name: "Fjord Works" });
    expect(sheet.props("showRates")).toBe(false);
  });

  it("says a quote with nothing monthly is one payment, as its link does, and names an untitled quote's sending alone", async () => {
    await open({ [`GET ${QUOTE}`]: opened({ monthly_total: 0, title: "" }) });
    expect(wrapper!.get(".card-body .col-md-4 p").text()).toBe("one payment");
    expect(wrapper!.get(".bc-head .bc-sub").text()).toBe("Sent Nov 30, 2026");
  });

  it("says a quote ran out as its link does, with Ask for a new quote", async () => {
    await open({ [`GET ${QUOTE}`]: opened({ status: "expired", today: "2027-01-20" }) });
    const w = wrapper!;
    expect(w.get("h1").text()).toBe("QUO-2026-0090Expired");
    expect(w.get("h1 .bc-badge").attributes("data-status")).toBeUndefined();
    expect(box(w)).toEqual([
      "Expired$9,138.95It was valid until December 30, 2026, 3 weeks ago.",
      "Prices and plans may have changed since it was written, so it can no longer be approved. Ask for a fresh one, and Fjord Works will send it.",
      "Ask for a new quoteDownload PDF",
    ]);
    expect(w.get(".card-body .col-md-4 p").classes()).toEqual(expect.arrayContaining(["text-danger", "fw-semibold"]));
    expect(w.get(".card-body .btn-primary").attributes("href")).toBe(
      "mailto:billing@fjordworks.example?subject=A%20new%20quote%20in%20place%20of%20QUO-2026-0090",
    );
    expect(w.find(".bc-row-line").exists()).toBe(false);
  });

  it("leaves Ask for a new quote out when the business has no address to ask", async () => {
    const q = opened({ status: "expired", today: "2027-01-20" });
    q.sent_as = { ...q.sent_as, business: { ...q.sent_as.business, email: "" } };
    await open({ [`GET ${QUOTE}`]: q });
    expect(wrapper!.findAll(".card-body .btn").map((b) => b.text())).toEqual(["Download PDF"]);
  });

  // adds is what What approving starts says of the subscription the quote's monthly lines join.
  const adds = () => wrapper!.findAll(".card-body li")[1]!.text();
  const added =
    "$390.00 a month added to your Managed IT & website care subscription, making it $1,340.00 a month. Autopay pays it with";

  it.each([
    ["Ledyard Bank ••3307", { method: "bank_account" as const, brand: "", bank: "Ledyard Bank", last4: "3307" }],
    ["PayPal", { method: "paypal" as const, brand: "", bank: "", last4: "" }],
  ])("says autopay pays their subscription with %s, where it does", async (name, method) => {
    await open({ [`GET ${QUOTE}`]: asking({ subscription: { ...asking().subscription!, method } }) });
    expect(adds()).toBe(`${added} ${name}.`);
  });

  it("approves it in the drawn window, signed as the person signed in, and then says by whom and what it started", async () => {
    await open({
      [`GET ${QUOTE}`]: asking(),
      [`POST ${QUOTE}/approve`]: approvedBy(),
      "GET /portal/quotes/waiting": { count: 0 },
    });
    expect(box(wrapper!)[1]).toBe("Deposit on approval, 25%$2,284.74Valid untilDec 30 · in 3 weeks");
    const title = "Approve QUO-2026-0090";
    const shown = once("shown.bs.modal", title);
    await button("Approve").trigger("click");
    await shown;
    const d = dialog(title);
    expect(d.get(".modal-dialog").classes()).toContain("modal-lg");
    expect(d.findAll(".bc-row-line").map((r) => r.text())).toEqual([
      "One-time total$9,138.95",
      "Then every month$390.00",
      "Deposit now, 25%$2,284.74",
    ]);
    expect(d.findAll("h3").map((h) => h.text())).toEqual(["What approving starts", "Terms"]);
    expect((d.get("input[type=text]").element as HTMLInputElement).value).toBe("Dana Whitlock");
    expect(d.findAll(".modal-footer button").map((b) => b.text())).toEqual(["Cancel", "Approve quote"]);
    await d.get("input[type=checkbox]").setValue(true);
    const hidden = once("hidden.bs.modal", title);
    await d.get("form").trigger("submit");
    await flushPromises();
    await hidden;
    expect(sent(fetchMock, `POST ${QUOTE}/approve`)).toEqual({
      version: 1,
      name: "Dana Whitlock",
      agreed: true,
      terms: "Approving this quote accepts the work and the prices above.",
    });
    expect(toasts()).toEqual(["Approved. Fjord Works has been told, and the deposit invoice is on its way."]);
    expect(asked(fetchMock)).toContain("GET /portal/quotes/waiting");
    expect(box(wrapper!)).toEqual([
      "Approvedby Dana WhitlockDecember 6, 2026 at 10:14 AM, signed “Dana Whitlock”",
      "One-time total$9,138.95Then every month$390.00Deposit, 25%$2,284.74",
      "Download PDFSee invoices",
    ]);
    expect(wrapper!.get(".card-body .col-md-4 .h3").text()).toBe("by Dana Whitlock");
    expect(wrapper!.get(".card-body hr + .bc-label").text()).toBe("What it started");
    expect(wrapper!.findAll(".card-body li").map((li) => li.text())).toEqual([
      "A deposit invoice for $2,284.74, 25% of the one-time total, is on its way to office@harborpine.example and 2 others.",
      "$390.00 a month added to your Managed IT & website care subscription, making it $1,340.00 a month. Autopay pays it with Visa ••4242.",
      "The rest, $6,854.21, invoiced when the work is done.",
    ]);
    expect(wrapper!.get("a[href='/invoices']").text()).toBe("See invoices");
  });

  it("says which quote was approved once the page has been left", async () => {
    const late = held();
    const router = await open({
      [`GET ${QUOTE}`]: asking(),
      [`POST ${QUOTE}/approve`]: late.answer,
      "GET /portal/quotes/waiting": { count: 0 },
    });
    const title = "Approve QUO-2026-0090";
    const shown = once("shown.bs.modal", title);
    await button("Approve").trigger("click");
    await shown;
    await dialog(title).get("input[type=checkbox]").setValue(true);
    await dialog(title).get("form").trigger("submit");
    await router.push("/invoices");
    await late.give(approvedBy());
    expect(notices()).toEqual([
      "QUO-2026-0090 Approved. Fjord Works has been told, and the deposit invoice is on its way.",
    ]);
  });

  it("says what it started: an invoice for all of it, and a subscription of its own from its first day", async () => {
    const own = { ...asking().subscription!, name: "Website care", starts_on: "2027-01-01", made: true, method: null };
    await open({
      [`GET ${QUOTE}`]: {
        ...approvedBy(),
        one_time_as: "invoice",
        deposit: 0,
        subscription: own,
        started: [
          { part: "one_time", number: "INV-2026-0042", total: 913_895, to: "office@harborpine.example", others: 0 },
        ],
      },
    });
    expect(wrapper!.findAll(".card-body li").map((li) => li.text())).toEqual([
      "An invoice for the one-time total, $9,138.95, is on its way to office@harborpine.example.",
      "$390.00 a month as your new Website care subscription, from January 1, 2027.",
    ]);
  });

  it("says nothing of autopay for a subscription it joins that is emailed to pay", async () => {
    await open({ [`GET ${QUOTE}`]: asking({ subscription: { ...asking().subscription!, method: null } }) });
    expect(adds()).toBe(
      "$390.00 a month added to your Managed IT & website care subscription, making it $1,340.00 a month.",
    );
  });

  it("says a quote approved for them by staff, how it was given, and leaves its invoices out until it made some", async () => {
    await open({
      [`GET ${QUOTE}`]: {
        ...approvedBy(),
        decision: {
          ...approvedBy().decision!,
          through: "staff",
          typed_name: "",
          given_as: "phone",
          given_on: "2026-12-05",
        },
        started: [],
      },
    });
    expect(box(wrapper!)[0]).toBe("Approvedby Dana WhitlockDecember 5, 2026, by phone");
    expect(box(wrapper!)[2]).toBe("Download PDF");
  });

  // named is q as sent by a business of that name, or of none yet.
  const named = (q: OpenedQuote, name: string): OpenedQuote => ({
    ...q,
    sent_as: { ...q.sent_as, business: { ...q.sent_as.business, name } },
  });
  const parts = { deposit: ["deposit"], invoice: ["one_time"], none: [] } as const;

  it.each([
    ["Fjord Works", "invoice", "Approved. Fjord Works has been told, and the invoice is on its way."],
    ["Fjord Works", "none", "Approved. Fjord Works has been told."],
    ["", "deposit", "Approved. Staff have been told, and the deposit invoice is on its way."],
    ["", "invoice", "Approved. Staff have been told, and the invoice is on its way."],
    ["", "none", "Approved. Staff have been told."],
  ] as const)("says who was told of an approval by %j that sent %s", async (name, sentWhat, said) => {
    const started = parts[sentWhat].map((part) => ({
      part,
      number: "INV-2026-0042",
      total: 228_474,
      to: "office@harborpine.example",
      others: 0,
    }));
    await open({
      [`GET ${QUOTE}`]: named(asking(), name),
      [`POST ${QUOTE}/approve`]: named({ ...approvedBy(), started }, name),
      "GET /portal/quotes/waiting": { count: 0 },
    });
    const title = "Approve QUO-2026-0090";
    const shown = once("shown.bs.modal", title);
    await button("Approve").trigger("click");
    await shown;
    await dialog(title).get("input[type=checkbox]").setValue(true);
    const hidden = once("hidden.bs.modal", title);
    await dialog(title).get("form").trigger("submit");
    await flushPromises();
    await hidden;
    expect(toasts()).toEqual([said]);
  });

  it("says staff are told, and asks for a new quote plainly, when it was sent before the business had a name", async () => {
    await open({ [`GET ${QUOTE}`]: named(opened({ status: "expired", today: "2027-01-20" }), "") });
    expect(box(wrapper!)[1]).toBe(
      "Prices and plans may have changed since it was written, so it can no longer be approved. Ask for a fresh one.",
    );
    wrapper!.unmount();
    wrapper = null;

    await open({ [`GET ${QUOTE}`]: named(opened({ billed_in: "CAD" }), "") });
    expect(wrapper!.get("[data-test=other-currency]").text()).toBe(
      "This quote is in USD, and you are billed in CAD now. Ask for it to be sent again in CAD.",
    );
    wrapper!.unmount();
    wrapper = null;

    await open({
      [`GET ${QUOTE}`]: named(asking(), ""),
      [`POST ${QUOTE}/decline`]: named({ ...approvedBy(), status: "declined" }, ""),
      "GET /portal/quotes/waiting": { count: 0 },
    });
    const title = "Decline QUO-2026-0090?";
    const shown = once("shown.bs.modal", title);
    await button("Decline").trigger("click");
    await shown;
    expect(dialog(title).get(".modal-body p").text()).toBe(
      "Staff are told, and the quote stays here, marked declined.",
    );
    const hidden = once("hidden.bs.modal", title);
    await dialog(title).get("form").trigger("submit");
    await flushPromises();
    await hidden;
    await flushPromises();
    expect(toasts()).toEqual(["QUO-2026-0090 is declined. Staff have been told."]);
  });

  it("declines it in its window, saying why, and goes back to Quotes", async () => {
    const declined = asking({
      status: "declined",
      terms: "",
      decision: {
        answer: "declined",
        by: "Dana Whitlock",
        typed_name: "",
        through: "portal",
        given_as: "",
        given_on: "2026-12-08",
        decided_at: new Date(2026, 11, 8, 9, 30).toISOString(),
        reason: "The timing does not work.",
      },
    });
    const router = await open({
      [`GET ${QUOTE}`]: asking(),
      [`POST ${QUOTE}/decline`]: declined,
      "GET /portal/quotes/waiting": { count: 0 },
    });
    const title = "Decline QUO-2026-0090?";
    const shown = once("shown.bs.modal", title);
    await button("Decline").trigger("click");
    await shown;
    await dialog(title).get("textarea").setValue("The timing does not work.");
    const hidden = once("hidden.bs.modal", title);
    await dialog(title).get("form").trigger("submit");
    await flushPromises();
    await hidden;
    await flushPromises();
    expect(sent(fetchMock, `POST ${QUOTE}/decline`)).toEqual({ version: 1, reason: "The timing does not work." });
    expect(toasts()).toEqual(["QUO-2026-0090 is declined. Fjord Works has been told."]);
    expect(router.currentRoute.value.name).toBe("portal-quotes");
    wrapper!.unmount();
    wrapper = null;

    await open({ [`GET ${QUOTE}`]: declined });
    expect(box(wrapper!)).toEqual([
      "Declinedby Dana WhitlockDecember 8, 2026 at 9:30 AM",
      "The reason given“The timing does not work.”",
      "Ask for a new quoteDownload PDF",
    ]);
    expect(wrapper!.find(".card-body li").exists()).toBe(false);
  });

  it("says it is declined after its window was closed while it was being declined", async () => {
    let release: (r: Response) => void = () => {};
    const router = await open({
      [`GET ${QUOTE}`]: asking(),
      [`POST ${QUOTE}/decline`]: () => new Promise<Response>((resolve) => (release = resolve)) as unknown as Response,
      "GET /portal/quotes/waiting": { count: 0 },
    });
    const title = "Decline QUO-2026-0090?";
    const shown = once("shown.bs.modal", title);
    await button("Decline").trigger("click");
    await shown;
    await dialog(title).get("form").trigger("submit");
    await flushPromises();
    const hidden = once("hidden.bs.modal", title);
    await dialog(title).get('[data-bs-dismiss="modal"]').trigger("click");
    await hidden;
    expect(toasts()).toEqual([]);
    release(json({ ...approvedBy(), status: "declined" }));
    await flushPromises();
    expect(toasts()).toEqual(["QUO-2026-0090 is declined. Fjord Works has been told."]);
    expect(router.currentRoute.value.name).toBe("portal-quotes");
  });

  it("reads the quote again when an approval is refused as answered meanwhile, and says why", async () => {
    await open({
      [`GET ${QUOTE}`]: asking(),
      [`POST ${QUOTE}/approve`]: () => json({ error: "QUO-2026-0090 was declined already.", code: "conflict" }, 409),
    });
    const title = "Approve QUO-2026-0090";
    const shown = once("shown.bs.modal", title);
    await button("Approve").trigger("click");
    await shown;
    await dialog(title).get("input[type=checkbox]").setValue(true);
    const hidden = once("hidden.bs.modal", title);
    await dialog(title).get("form").trigger("submit");
    await flushPromises();
    await hidden;
    expect(asked(fetchMock).filter((a) => a === `GET ${QUOTE}`)).toHaveLength(2);
    expect(wrapper!.get(".alert-warning").text()).toBe("QUO-2026-0090 was declined already.");
  });

  // asks presses a button of the box, and gives the window it opens once it has opened.
  async function asks(words: string, title: string) {
    const shown = once("shown.bs.modal", title);
    await button(words).trigger("click");
    await shown;
    return dialog(title);
  }
  // leaves closes a window by its own Cancel.
  async function leaves(title: string): Promise<void> {
    const hidden = once("hidden.bs.modal", title);
    await dialog(title).get('.modal-footer [data-bs-dismiss="modal"]').trigger("click");
    await hidden;
  }

  it("says in a notice why it was not approved once the window was closed, and what changed on the page alone", async () => {
    const [first, second] = [held(), held()];
    const answers = [first, second];
    await open({ [`GET ${QUOTE}`]: asking(), [`POST ${QUOTE}/approve`]: () => answers.shift()!.answer() });
    const title = "Approve QUO-2026-0090";
    async function approvesAndLeaves(): Promise<void> {
      const d = await asks("Approve", title);
      await d.get("input[type=checkbox]").setValue(true);
      await d.get("form").trigger("submit");
      await leaves(title);
    }
    await approvesAndLeaves();
    await first.give(json({ error: "internal error", code: "internal_error" }, 500));
    expect(notices()).toEqual(["Something went wrong on the server. Try again in a moment."]);
    expect(wrapper!.find(".alert-warning").exists()).toBe(false);

    await approvesAndLeaves();
    await second.give(json({ error: "QUO-2026-0090 was declined already.", code: "conflict" }, 409));
    expect(wrapper!.get(".alert-warning").text()).toBe("QUO-2026-0090 was declined already.");
    expect(notices()).toHaveLength(1);
  });

  it("approves it once, signed with the name typed, however often Approve quote is pressed", async () => {
    await open({
      [`GET ${QUOTE}`]: asking(),
      [`POST ${QUOTE}/approve`]: approvedBy(),
      "GET /portal/quotes/waiting": { count: 0 },
    });
    const title = "Approve QUO-2026-0090";
    const d = await asks("Approve", title);
    await d.get("input[type=text]").setValue(" Dana M. Whitlock ");
    await d.get("input[type=checkbox]").setValue(true);
    const hidden = once("hidden.bs.modal", title);
    void d.get("form").trigger("submit");
    await d.get("form").trigger("submit");
    await hidden;
    expect(asked(fetchMock).filter((a) => a === `POST ${QUOTE}/approve`)).toHaveLength(1);
    expect(sent(fetchMock, `POST ${QUOTE}/approve`)).toMatchObject({ name: "Dana M. Whitlock", agreed: true });
  });

  it("approves nothing when the window is closed by its own button, and starts it afresh the next time", async () => {
    await open({ [`GET ${QUOTE}`]: asking() });
    const title = "Approve QUO-2026-0090";
    const d = await asks("Approve", title);
    await d.get("input[type=text]").setValue("Someone else");
    await d.get("input[type=checkbox]").setValue(true);
    await leaves(title);
    expect(asked(fetchMock)).toEqual([`GET ${QUOTE}`]);
    const again = await asks("Approve", title);
    expect((again.get("input[type=text]").element as HTMLInputElement).value).toBe("Dana Whitlock");
    expect((again.get("input[type=checkbox]").element as HTMLInputElement).checked).toBe(false);
  });

  it("says in the window why it could not be approved, above the form or under what was refused", async () => {
    await open({
      [`GET ${QUOTE}`]: asking(),
      [`POST ${QUOTE}/approve`]: () => json({ error: "internal error", code: "internal_error" }, 500),
    });
    const d = await asks("Approve", "Approve QUO-2026-0090");
    await d.get("input[type=checkbox]").setValue(true);
    await d.get("form").trigger("submit");
    await flushPromises();
    expect(d.get(".alert-danger").text()).toBe("Something went wrong on the server. Try again in a moment.");
    // What was typed and ticked is kept, to try again as it is.
    expect((d.get("input[type=checkbox]").element as HTMLInputElement).checked).toBe(true);
    answer(fetchMock, {
      [`POST ${QUOTE}/approve`]: () =>
        json({ error: "Type your full name to sign.", code: "validation_failed", details: { field: "name" } }, 422),
    });
    await d.get("form").trigger("submit");
    await flushPromises();
    expect(d.find(".alert-danger").exists()).toBe(false);
    expect(d.get("input[type=text]").classes()).toContain("is-invalid");
    expect(d.get(".invalid-feedback").text()).toBe("Type your full name to sign.");
    // The quote was not read again: it stands as it did.
    expect(asked(fetchMock).filter((a) => a === `GET ${QUOTE}`)).toHaveLength(1);
  });

  it("declines it once, however often Decline quote is pressed", async () => {
    const router = await open({
      [`GET ${QUOTE}`]: asking(),
      [`POST ${QUOTE}/decline`]: { ...approvedBy(), status: "declined" },
      "GET /portal/quotes/waiting": { count: 0 },
    });
    const title = "Decline QUO-2026-0090?";
    const d = await asks("Decline", title);
    const hidden = once("hidden.bs.modal", title);
    void d.get("form").trigger("submit");
    await d.get("form").trigger("submit");
    await hidden;
    await flushPromises();
    expect(asked(fetchMock).filter((a) => a === `POST ${QUOTE}/decline`)).toHaveLength(1);
    expect(router.currentRoute.value.name).toBe("portal-quotes");
  });

  it("declines nothing when the window is closed by its own button, and forgets the reason typed", async () => {
    const router = await open({ [`GET ${QUOTE}`]: asking() });
    const title = "Decline QUO-2026-0090?";
    const d = await asks("Decline", title);
    await d.get("textarea").setValue("The price");
    await leaves(title);
    expect(asked(fetchMock)).toEqual([`GET ${QUOTE}`]);
    expect(toasts()).toEqual([]);
    expect(router.currentRoute.value.name).toBe("portal-quote");
    const again = await asks("Decline", title);
    expect((again.get("textarea").element as HTMLTextAreaElement).value).toBe("");
  });

  it("says in the window why it could not be declined, and reads the quote again only when it was answered", async () => {
    await open({
      [`GET ${QUOTE}`]: asking(),
      [`POST ${QUOTE}/decline`]: () => json({ error: "internal error", code: "internal_error" }, 500),
    });
    const d = await asks("Decline", "Decline QUO-2026-0090?");
    await d.get("form").trigger("submit");
    await flushPromises();
    expect(d.get(".alert-danger").text()).toBe("Something went wrong on the server. Try again in a moment.");
    expect(asked(fetchMock).filter((a) => a === `GET ${QUOTE}`)).toHaveLength(1);
    answer(fetchMock, {
      [`GET ${QUOTE}`]: approvedBy(),
      [`POST ${QUOTE}/decline`]: () => json({ error: "QUO-2026-0090 was approved already.", code: "conflict" }, 409),
    });
    await d.get("form").trigger("submit");
    await flushPromises();
    expect(d.get(".alert-danger").text()).toBe("QUO-2026-0090 was approved already.");
    expect(d.classes()).toContain("show");
    expect(wrapper!.get("h1").text()).toBe("QUO-2026-0090Approved");
  });

  it("offers nothing to staff viewing the portal, and no Approve for a quote in another currency", async () => {
    usePortalSessionStore().me = viewed;
    await open({ [`GET ${QUOTE}`]: opened() });
    expect(button("Approve").attributes("disabled")).toBeDefined();
    expect(button("Decline").attributes("disabled")).toBeDefined();
    wrapper!.unmount();
    wrapper = null;

    usePortalSessionStore().me = null;
    await open({ [`GET ${QUOTE}`]: opened({ billed_in: "CAD" }) });
    expect(wrapper!.get("[data-test=other-currency]").text()).toBe(
      "This quote is in USD, and you are billed in CAD now. Ask Fjord Works to send it again in CAD.",
    );
    expect(wrapper!.findAll(".card-body .btn").map((b) => b.text())).toEqual(["Decline", "Download PDF"]);
  });

  it("is the not-found page for a number that is not one of the customer's quotes", async () => {
    const router = await open({
      [`GET ${QUOTE}`]: () => json({ error: "There is no quote QUO-2026-0090.", code: "not_found" }, 404),
    });
    expect(router.currentRoute.value.name).toBe("not-found");
    expect(router.currentRoute.value.fullPath).toBe("/quotes/QUO-2026-0090");
    expect(wrapper!.text()).toBe("Page not found");
  });

  it("says why a quote cannot be shown", async () => {
    await open({ [`GET ${QUOTE}`]: () => json({ error: "internal error", code: "internal_error" }, 500) });
    expect(wrapper!.get(".alert-danger").text()).toBe("Something went wrong on the server. Try again in a moment.");
    expect(wrapper!.find("h1").exists()).toBe(false);
  });
});
