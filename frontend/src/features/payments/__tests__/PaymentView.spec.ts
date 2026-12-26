// SPDX-License-Identifier: Apache-2.0
import { DOMWrapper, flushPromises, mount, type VueWrapper } from "@vue/test-utils";
import { afterEach, beforeEach, describe, expect, it, vi } from "vitest";
import { createMemoryHistory, createRouter, type Router } from "vue-router";

import { answer, asked, held, sent, type Answers } from "@/__tests__/answer";
import { notices } from "@/__tests__/notices";
import { json, sam } from "@/__tests__/staff";
import { app } from "@/content/app";
import type { Payment, ProviderEvent, ReceiptEmail, Refund, TrailEntry } from "@/features/payments/api";
import PaymentView from "@/features/payments/PaymentView.vue";
import { useAdminSessionStore, type Staff } from "@/stores/adminSession";
import { firstStart, useBusinessStore } from "@/stores/business";
import { useTitleStore } from "@/stores/title";
import { useToastsStore } from "@/stores/toasts";

import {
  at,
  bankEmail,
  bankStartedEntry,
  chargedEntry,
  chargedVisa,
  clearingBank,
  paidOnline,
  paidOnlineEntry,
  paidWithPayPal,
  payment,
  recordedEntry,
  visaKept,
} from "./payments";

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

const PAYMENT = "/admin/payments/PAY-2026-0414";

// mailed is an email that carried the receipt, to an address, where it stands, when it went, and why it failed.
const mailed = (
  id: number,
  to: string,
  status: ReceiptEmail["status"],
  sentAt: string | null = null,
  error = "",
): ReceiptEmail => ({ id, to, status, sent_at: sentAt, error });

const Blank = { template: "<p>page</p>" };
async function open(at = "/payments/PAY-2026-0414", more: Answers = {}): Promise<Router> {
  answer(fetchMock, { [`GET ${PAYMENT}`]: payment(), ...more });
  const router = createRouter({
    history: createMemoryHistory(),
    routes: [
      { path: "/payments/:number", name: "admin-payment", component: PaymentView },
      { path: "/customers/:slug", name: "admin-customer", component: Blank },
      { path: "/invoices/:number", name: "admin-invoice", component: Blank },
      { path: "/emails", name: "admin-emails", component: Blank },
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
const money = () => card("The money");
const lines = () =>
  money()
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

describe("a payment", () => {
  it("is the money, what it paid, its details and its trail, as the drawing has it", async () => {
    useBusinessStore().facts = {
      name: "Fjord Works",
      email: "",
      phone: "",
      version: "",
      site: "billing.fjord.example",
      time_zone: "",
      brand: null,
      portal: firstStart,
      notice: "",
      can_pay: false,
    };
    await open();
    expect(asked(fetchMock)).toEqual([`GET ${PAYMENT}`]);
    expect(useTitleStore().own).toBe("PAY-2026-0414");
    expect(wrapper!.get("h1").text()).toBe("PAY-2026-0414Succeeded");
    expect(wrapper!.get("h1 .bc-badge").attributes("data-tone")).toBe("ok");
    expect(wrapper!.get(".bc-sub").text()).toBe("Kestrel Law · December 6, 2026 · Recorded by Sam Ortiz");
    expect(wrapper!.get(".bc-sub a").attributes("href")).toBe("/customers/kestrel-law");
    expect(wrapper!.find(".alert").exists()).toBe(false);
    // The money: how it came, the figure, and, recorded by hand, no fees, so the business keeps all of it.
    expect(money().get(".bc-label").text()).toBe("Check 3134");
    expect(money().get(".bc-figure").text()).toBe("$1,156.25");
    expect(lines()).toEqual(["Toward invoices$1,156.25", "FeesNone", "Fjord Works keeps$1,156.25"]);
    // The money and what it paid are on the left, and the details on the right, from 1200 pixels wide, as drawn.
    expect(wrapper!.findAll(".row.g-4 > div").map((d) => d.classes()[0])).toEqual(["col-xl-7", "col-xl-5"]);
    // What it paid: each invoice, what it was for, and how much went to it, each a link to the invoice.
    const paid = card("What it paid");
    expect(paid.findAll("th").map((th) => th.text())).toEqual(["Invoice", "For", "Applied"]);
    expect(paid.findAll("tbody tr").map((tr) => tr.findAll("td").map((td) => td.text()))).toEqual([
      ["INV-2026-0401", "Contract review, October", "$620.00"],
      ["INV-2026-0402", "Contract review, November", "$536.25"],
    ]);
    expect(paid.findAll("tbody a").map((a) => a.attributes("href"))).toEqual([
      "/invoices/INV-2026-0401",
      "/invoices/INV-2026-0402",
    ]);
    expect(card("Refunds").text()).toBe(
      "RefundsA check is refunded outside BillCycle; record it here as a refund to keep the balance right.",
    );
    // The check's number is named by how it came, so it has no row of its own.
    expect(details()).toEqual([
      ["Customer", "Kestrel Law"],
      ["Method", "Check 3134"],
      ["When", "Dec 6, 2026"],
      ["How", "Recorded by Sam Ortiz"],
      ["Receipt", "RCT-2026-0414"],
    ]);
    expect(card("Details").get("dd a").attributes("href")).toBe("/customers/kestrel-law");
    expect(wrapper!.text()).not.toContain("Account credit");
    // Its receipt, which shares its number, opens as a PDF from the head and from the details.
    const receipt = "/api/v1/admin/payments/PAY-2026-0414/receipt";
    const head = wrapper!.get(".bc-acts a.btn");
    expect(head.text()).toBe("Receipt");
    expect(head.attributes()).toMatchObject({ href: receipt, target: "_blank", rel: "noopener" });
    expect(head.find(".bi-receipt").exists()).toBe(true);
    expect(card("Details").findAll("dd a").at(-1)!.attributes()).toMatchObject({ href: receipt, target: "_blank" });
    expect(card("Details").find("dd .bi-envelope-paper").exists()).toBe(true);
    // Its trail: who recorded it, in bold, how it came and the invoices it went to, each number kept whole.
    expect(trail()).toEqual(["Sam Ortiz recorded Check 3134 for INV-2026-0401 and INV-2026-0402 | Today, 9:12 AM"]);
    expect(wrapper!.get(".bc-tl li").classes()).toEqual(["ok"]);
    expect(wrapper!.get(".bc-tl li b").text()).toBe("Sam Ortiz");
    expect(wrapper!.findAll(".bc-tl li .text-nowrap").map((s) => s.text())).toEqual(["INV-2026-0401", "INV-2026-0402"]);
  });

  it("says where its receipt was emailed once each email has gone, and says so in its trail when the last went", async () => {
    await open(undefined, {
      [`GET ${PAYMENT}`]: payment({
        receipt_emails: [
          mailed(31, "office@harborpine.example", "sent", at(9, 13)),
          mailed(32, "dana@harborpine.example", "sent", at(9, 14)),
          mailed(33, "frontdesk@harborpine.example", "sent", at(9, 13)),
        ],
      }),
    });
    expect(details().at(-1)).toEqual(["Receipt", "RCT-2026-0414, emailed to office@harborpine.example and 2 others"]);
    expect(card("Details").findAll("dd a").at(-1)!.text()).toBe("RCT-2026-0414");
    expect(trail()).toEqual([
      "Receipt RCT-2026-0414 emailed to office@harborpine.example and 2 others | Today, 9:14 AM",
      "Sam Ortiz recorded Check 3134 for INV-2026-0401 and INV-2026-0402 | Today, 9:12 AM",
    ]);
    expect(wrapper!.get(".bc-tl li").classes()).toEqual(["ok"]);
  });

  it("says its receipt is on its way while an email waits to go, naming in its trail only those gone", async () => {
    await open(undefined, {
      [`GET ${PAYMENT}`]: payment({
        receipt_emails: [
          mailed(31, "office@harborpine.example", "sent", at(9, 13)),
          mailed(32, "dana@harborpine.example", "queued"),
        ],
      }),
    });
    expect(details().at(-1)).toEqual(["Receipt", "RCT-2026-0414, on its way to office@harborpine.example and 1 other"]);
    expect(trail()[0]).toBe("Receipt RCT-2026-0414 emailed to office@harborpine.example | Today, 9:13 AM");
  });

  it("says why its receipt was not sent, with Fix it, until somebody deals with the email that failed", async () => {
    await open(undefined, {
      [`GET ${PAYMENT}`]: payment({
        receipt_emails: [
          mailed(31, "office@harborpine.example", "queued"),
          mailed(32, "dana@harborpine.example", "failed", null, "550 mailbox full"),
        ],
      }),
    });
    expect(details().at(-1)).toEqual([
      "Receipt",
      "Not sent: the email to dana@harborpine.example failed (550 mailbox full) · Fix it",
    ]);
    expect(card("Details").get("dd .text-warning-emphasis").text()).toBe(
      "Not sent: the email to dana@harborpine.example failed (550 mailbox full)",
    );
    expect(card("Details").findAll("dd a").at(-1)!.attributes("href")).toBe("/emails?status=failed&email=32");
    expect(trail()).toHaveLength(1);
  });

  it("says no more than its receipt's number once every email that failed has been dealt with", async () => {
    await open(undefined, {
      [`GET ${PAYMENT}`]: payment({ receipt_emails: [mailed(32, "dana@harborpine.example", "failed")] }),
    });
    expect(details().at(-1)).toEqual(["Receipt", "RCT-2026-0414"]);
    expect(trail()).toHaveLength(1);
  });

  it("is listed among what was opened lately, by its number, once it is read", async () => {
    localStorage.clear();
    useAdminSessionStore().me = sam;
    await open();
    expect(localStorage.getItem(`${app.openedKey}-${sam.id}`)).toBe('["payment:PAY-2026-0414"]');
    wrapper!.unmount();
    wrapper = null;
    fetchMock.mockReset();

    await open("/payments/PAY-2026-0999", {
      "GET /admin/payments/PAY-2026-0999": () =>
        json({ error: "There is no payment PAY-2026-0999.", code: "not_found" }, 404),
    });
    expect(localStorage.getItem(`${app.openedKey}-${sam.id}`)).toBe('["payment:PAY-2026-0414"]');
  });

  it("says what is kept without the business's name while its name is not known", async () => {
    await open();
    expect(lines()[2]).toBe("Kept$1,156.25");
  });

  it("gives the reference a row of its own when how it came does not name it", async () => {
    await open("/payments/PAY-2026-0414", {
      [`GET ${PAYMENT}`]: payment({ method: "transfer", reference: "Wire 88213" }),
    });
    expect(money().get(".bc-label").text()).toBe("Bank transfer");
    expect(details()).toEqual([
      ["Customer", "Kestrel Law"],
      ["Method", "Bank transfer"],
      ["Reference", "Wire 88213"],
      ["When", "Dec 6, 2026"],
      ["How", "Recorded by Sam Ortiz"],
      ["Receipt", "RCT-2026-0414"],
    ]);
    expect(trail()[0]).toBe("Sam Ortiz recorded Bank transfer for INV-2026-0401 and INV-2026-0402 | Today, 9:12 AM");
  });

  it("says a transfer or cash is given back outside BillCycle, as a check is", async () => {
    await open("/payments/PAY-2026-0414", { [`GET ${PAYMENT}`]: payment({ method: "transfer", reference: "" }) });
    expect(card("Refunds").text()).toBe(
      "RefundsA check, a transfer or cash is given back outside BillCycle: record it here as a refund to keep the " +
        "balance right.",
    );
  });

  it("opens an invoice from its whole row of what it paid", async () => {
    const router = await open();
    const rows = card("What it paid").findAll("tbody tr");
    expect(rows.map((r) => r.classes())).toEqual([["bc-row-open"], ["bc-row-open"]]);
    await rows[1]!.findAll("td")[2]!.trigger("click");
    await flushPromises();
    expect(router.currentRoute.value.fullPath).toBe("/invoices/INV-2026-0402");
  });

  it("opens an invoice once from its number in the row, a click on the link being the link's own", async () => {
    const router = await open();
    const push = vi.spyOn(router, "push");
    await card("What it paid").findAll("tbody a")[1]!.trigger("click");
    await flushPromises();
    expect(router.currentRoute.value.fullPath).toBe("/invoices/INV-2026-0402");
    expect(push).toHaveBeenCalledTimes(1);
  });

  it("starts its trail with each invoice it paid that a subscription's run sent, as drawn", async () => {
    const sent = at(6, 0, 1);
    await open("/payments/PAY-2026-0414", {
      [`GET ${PAYMENT}`]: payment({
        paid: [
          {
            number: "INV-2026-0401",
            title: "Contract review, October",
            amount: 62000,
            from_credit: false,
            applied_on: "",
            applied_by: "",
            run_sent: sent,
          },
          {
            number: "INV-2026-0401",
            title: "Contract review, October",
            amount: 1000,
            from_credit: true,
            applied_on: "2026-12-08",
            applied_by: "Sam Ortiz",
            run_sent: sent,
          },
          {
            number: "INV-2026-0402",
            title: "Contract review, November",
            amount: 53625,
            from_credit: false,
            applied_on: "",
            applied_by: "",
            run_sent: null,
          },
        ],
      }),
    });
    expect(trail()).toEqual([
      "Sam Ortiz recorded Check 3134 for INV-2026-0401 and INV-2026-0402 | Today, 9:12 AM",
      "INV-2026-0401 issued by its subscription | Dec 1, 6:00 AM",
    ]);
    expect(wrapper!.findAll(".bc-tl li")[1]!.classes()).toEqual([]);
  });

  it("lists the business's own fields on payments under its details, each with what it holds", async () => {
    await open("/payments/PAY-2026-0414", {
      [`GET ${PAYMENT}`]: payment({
        fields: [
          { name: "Deposit slip", kind: "text", value: "DS-1207", on_pdf: true, in_portal: false },
          { name: "Cheque batch", kind: "text", value: "", on_pdf: false, in_portal: false },
          { name: "Banked", kind: "yes_no", value: "", on_pdf: false, in_portal: false },
          { name: "Paid towards", kind: "several_of", value: ["Rent", "Fees"], on_pdf: false, in_portal: false },
        ],
      }),
    });
    const list = card("Details").get('[data-test="custom-fields"]');
    expect(list.element.previousElementSibling!.textContent).toBe("Custom fields");
    expect(
      list.findAll("dt").map((dt) => `${dt.text()}: ${dt.element.nextElementSibling!.textContent!.trim()}`),
    ).toEqual(["Deposit slip: DS-1207", "Cheque batch: Not set", "Banked: No", "Paid towards: Rent, Fees"]);
    wrapper!.unmount();
    wrapper = null;
    await open();
    expect(card("Details").find('[data-test="custom-fields"]').exists()).toBe(false);
    expect(card("Details").find("hr").exists()).toBe(false);
  });

  it.each([
    ["some other way, which its reference names", "other", "Venmo @kestrel", "Venmo @kestrel"],
    ["cash with nothing written with it", "cash", "", "Cash"],
  ])("gives the reference no row of its own for %s", async (_, method, reference, label) => {
    await open("/payments/PAY-2026-0414", {
      [`GET ${PAYMENT}`]: payment({ method: method as "other" | "cash", reference }),
    });
    expect(money().get(".bc-label").text()).toBe(label);
    expect(details().map(([name]) => name)).toEqual(["Customer", "Method", "When", "How", "Receipt"]);
  });

  it.each([
    ["pending", "Sent when it clears"],
    ["failed", "No receipt: nothing was paid"],
  ] as const)("offers no receipt for a payment %s, whose money has not come in, and says why", async (status, why) => {
    await open("/payments/PAY-2026-0414", { [`GET ${PAYMENT}`]: payment({ status }) });
    expect(wrapper!.find(".bc-acts").exists()).toBe(false);
    expect(details()).toEqual([
      ["Customer", "Kestrel Law"],
      ["Method", "Check 3134"],
      ["When", "Dec 6, 2026"],
      ["How", "Recorded by Sam Ortiz"],
      ["Receipt", why],
    ]);
  });

  it("leaves out of its trail an entry it has no words for yet, and lists three invoices as a sentence does", async () => {
    await open("/payments/PAY-2026-0414", {
      [`GET ${PAYMENT}`]: payment({
        trail: [
          {
            occurred_at: at(10, 0),
            actor_kind: "staff",
            actor_name: "Lee Chen",
            action: "payments.disputed",
            details: { amount: 5000 },
          },
          recordedEntry({ occurred_at: at(16, 5, 7) }, [
            { number: "INV-2026-0401", amount: 40000, paid: true },
            { number: "INV-2026-0402", amount: 40000, paid: true },
            { number: "INV-2026-0403", amount: 35625, paid: false },
          ]),
        ],
      }),
    });
    expect(trail()).toEqual([
      "Sam Ortiz recorded Check 3134 for INV-2026-0401, INV-2026-0402, and INV-2026-0403 | Yesterday, 4:05 PM",
    ]);
  });

  it("names in its trail only the invoices an entry wrote down by their numbers", async () => {
    await open("/payments/PAY-2026-0414", {
      [`GET ${PAYMENT}`]: payment({
        trail: [
          recordedEntry({}, [{ number: "INV-2026-0401" }, "INV-2026-0402", null, { number: 403 }, { amount: 5 }]),
          recordedEntry({ occurred_at: at(9, 0) }, "INV-2026-0401"),
        ],
      }),
    });
    expect(trail()).toEqual([
      "Sam Ortiz recorded Check 3134 for INV-2026-0401 | Today, 9:12 AM",
      "Sam Ortiz recorded Check 3134 | Today, 9:00 AM",
    ]);
  });

  it("is the not-found page, at the address asked for, for a payment nobody has", async () => {
    const router = await open("/payments/PAY-2026-0999?from=list#trail", {
      "GET /admin/payments/PAY-2026-0999": () =>
        json({ error: "There is no payment PAY-2026-0999.", code: "not_found" }, 404),
    });
    expect(router.currentRoute.value.name).toBe("admin-not-found");
    expect(router.currentRoute.value.fullPath).toBe("/payments/PAY-2026-0999?from=list#trail");
    expect(wrapper!.text()).toBe("Page not found");
    // The payment is not asked for again as the not-found page takes its place.
    expect(asked(fetchMock)).toEqual(["GET /admin/payments/PAY-2026-0999"]);
  });

  it("says when it could not be read", async () => {
    await open("/payments/PAY-2026-0414", {
      [`GET ${PAYMENT}`]: () => json({ error: "internal error", code: "internal_error" }, 500),
    });
    expect(wrapper!.get(".alert-danger").text()).toBe("Something went wrong on the server. Try again in a moment.");
    expect(wrapper!.find("h1").exists()).toBe(false);
    expect(useTitleStore().own).toBe("");
  });

  it("reads the payment the address names, written as it is", async () => {
    await open("/payments/PAY%202026%2F5", {
      "GET /admin/payments/PAY%202026%2F5": payment({ number: "PAY 2026/5", status: "pending" }),
    });
    expect(asked(fetchMock)[0]).toBe("GET /admin/payments/PAY%202026%2F5");
    expect(wrapper!.get("h1").text()).toBe("PAY 2026/5Pending");
    expect(wrapper!.get("h1 .bc-badge").attributes("data-status")).toBe("pending");
    expect(useTitleStore().own).toBe("PAY 2026/5");
  });
});

// A member of Billing who may give money back.
// The clipboard the page copies with, whose writing does what the test says; a browser has one only on a page served
// over HTTPS or from the computer it is opened on.
function clipboard(writeText: () => Promise<void>): void {
  Object.defineProperty(navigator, "clipboard", { value: { writeText }, configurable: true });
}

describe("a payment that came to more than its invoices took", () => {
  const rowsOf = (title: string) =>
    card(title)
      .findAll("tbody tr")
      .map((tr) => tr.findAll("td").map((td) => td.text()));

  it("says what was kept as account credit among the money, under what it paid and in its trail", async () => {
    useBusinessStore().facts = {
      name: "Fjord Works",
      email: "",
      phone: "",
      version: "",
      site: "billing.fjord.example",
      time_zone: "",
      brand: null,
      portal: firstStart,
      notice: "",
      can_pay: false,
    };
    const entry = recordedEntry();
    entry.details = { ...entry.details, amount: 123125, credit: 7500 };
    await open(undefined, {
      [`GET ${PAYMENT}`]: payment({ amount: 123125, credit: 7500, refundable: 123125, trail: [entry] }),
    });
    expect(trail()).toEqual([
      "Sam Ortiz recorded Check 3134 for INV-2026-0401 and INV-2026-0402, and kept $75.00 as account credit | Today, 9:12 AM",
    ]);
    expect(lines()).toEqual([
      "Toward invoices$1,156.25",
      "Account credit$75.00",
      "FeesNone",
      "Fjord Works keeps$1,231.25",
    ]);
    // On a phone, where For is hidden, what becomes of it is said under its name.
    expect(rowsOf("What it paid")).toEqual([
      ["INV-2026-0401", "Contract review, October", "$620.00"],
      ["INV-2026-0402", "Contract review, November", "$536.25"],
      ["Account creditComes off their next invoice", "Comes off their next invoice", "$75.00"],
    ]);
  });

  it("says what is left of the credit under what it paid once some has gone back, the money as it came in", async () => {
    await open(undefined, {
      [`GET ${PAYMENT}`]: payment({
        status: "part_refunded",
        amount: 123125,
        credit: 2500,
        refundable: 118125,
        refunds: [{ ...gaveBack(5000, 7), invoices: [] }],
      }),
    });
    expect(lines()).toEqual([
      "Toward invoices$1,156.25",
      "Account credit$75.00",
      "FeesNone",
      "Refunded, Dec 7−$50.00",
      "Kept$1,181.25",
    ]);
    expect(rowsOf("What it paid").at(-1)).toEqual([
      "Account creditComes off their next invoice",
      "Comes off their next invoice",
      "$25.00",
    ]);
  });

  it("is all account credit when it went to no invoice", async () => {
    const entry = recordedEntry({}, []);
    entry.details = { ...entry.details, amount: 50000, credit: 50000 };
    await open(undefined, {
      [`GET ${PAYMENT}`]: payment({ amount: 50000, credit: 50000, refundable: 50000, paid: [], trail: [entry] }),
    });
    expect(lines()).toEqual(["Toward invoices$0.00", "Account credit$500.00", "FeesNone", "Kept$500.00"]);
    expect(rowsOf("What it paid")).toEqual([
      ["Account creditComes off their next invoice", "Comes off their next invoice", "$500.00"],
    ]);
    expect(trail()).toEqual(["Sam Ortiz recorded Check 3134, kept as account credit | Today, 9:12 AM"]);
  });

  it("says what was marked to give back among the money, under what it paid while it waits, and in its trail", async () => {
    useBusinessStore().facts = {
      name: "Fjord Works",
      email: "",
      phone: "",
      version: "",
      site: "billing.fjord.example",
      time_zone: "",
      brand: null,
      portal: firstStart,
      notice: "",
      can_pay: false,
    };
    const entry = recordedEntry();
    entry.details = { ...entry.details, amount: 123125, give_back: 7500 };
    await open(undefined, {
      [`GET ${PAYMENT}`]: payment({
        amount: 123125,
        give_back: 7500,
        left_over: "give_back",
        refundable: 123125,
        trail: [entry],
      }),
    });
    expect(trail()).toEqual([
      "Sam Ortiz recorded Check 3134 for INV-2026-0401 and INV-2026-0402, and marked $75.00 to give back | Today, 9:12 AM",
    ]);
    expect(lines()).toEqual([
      "Toward invoices$1,156.25",
      "To give back$75.00",
      "FeesNone",
      "Fjord Works keeps$1,231.25",
    ]);
    expect(rowsOf("What it paid")).toEqual([
      ["INV-2026-0401", "Contract review, October", "$620.00"],
      ["INV-2026-0402", "Contract review, November", "$536.25"],
      ["To give backListed under Refunds until it is returned", "Listed under Refunds until it is returned", "$75.00"],
    ]);
  });

  it("is all to give back when it went to no invoice, and says so once it has gone back", async () => {
    const entry = recordedEntry({}, []);
    entry.details = { ...entry.details, amount: 50000, give_back: 50000 };
    await open(undefined, {
      [`GET ${PAYMENT}`]: payment({
        status: "refunded",
        amount: 50000,
        left_over: "give_back",
        paid: [],
        refunds: [{ ...gaveBack(50000, 7), invoices: [] }],
        trail: [entry],
      }),
    });
    expect(lines()).toEqual([
      "Toward invoices$0.00",
      "To give back$500.00",
      "FeesNone",
      "Refunded, Dec 7−$500.00",
      "Kept$0.00",
    ]);
    expect(rowsOf("What it paid")).toEqual([]);
    expect(trail()).toEqual(["Sam Ortiz recorded Check 3134, marked to give back | Today, 9:12 AM"]);
  });

  it("lists what its credit paid later under what it paid, when and by whom, the money as it came in", async () => {
    await open(undefined, {
      [`GET ${PAYMENT}`]: payment({
        amount: 123125,
        credit: 2500,
        refundable: 123125,
        paid: [
          ...payment().paid,
          {
            number: "INV-2026-0410",
            title: "Contract review, December",
            amount: 5000,
            from_credit: true,
            applied_on: "2026-12-07",
            applied_by: "Lee Chen",
            run_sent: null,
          },
        ],
      }),
    });
    // What came in went to two invoices and $75.00 of credit, whatever the credit paid since.
    expect(lines()).toEqual(["Toward invoices$1,156.25", "Account credit$75.00", "FeesNone", "Kept$1,231.25"]);
    expect(rowsOf("What it paid")).toEqual([
      ["INV-2026-0401", "Contract review, October", "$620.00"],
      ["INV-2026-0402", "Contract review, November", "$536.25"],
      ["INV-2026-0410From account credit, Dec 7, by Lee Chen", "Contract review, December", "$50.00"],
      ["Account creditComes off their next invoice", "Comes off their next invoice", "$25.00"],
    ]);
    expect(
      card("What it paid")
        .findAll("tbody a")
        .map((a) => a.attributes("href")),
    ).toEqual(["/invoices/INV-2026-0401", "/invoices/INV-2026-0402", "/invoices/INV-2026-0410"]);
  });

  it("keeps it for the next invoice once a bank payment clears, and keeps none of one the bank returned", async () => {
    await open("/payments/PAY-2026-0412", {
      "GET /admin/payments/PAY-2026-0412": clearingBank({ amount: 70000, credit: 5000 }),
    });
    expect(rowsOf("What it paid").at(-1)).toEqual([
      "Account creditKept for their next invoice once it clears",
      "Kept for their next invoice once it clears",
      "$50.00",
    ]);
    wrapper!.unmount();
    await open("/payments/PAY-2026-0412", {
      "GET /admin/payments/PAY-2026-0412": clearingBank({ amount: 70000, credit: 5000, status: "failed" }),
    });
    expect(wrapper!.text()).not.toContain("Account credit");
  });
});

describe("a payment paid online", () => {
  const ONLINE = "/admin/payments/PAY-2026-0398";
  afterEach(() => Reflect.deleteProperty(navigator, "clipboard"));
  const opened = (more = paidOnline()) => open("/payments/PAY-2026-0398", { [`GET ${ONLINE}`]: more });

  it("is the money charged to its card with the card fee on top, its details and its trail, as the drawing has it", async () => {
    useBusinessStore().facts = {
      name: "Fjord Works",
      email: "",
      phone: "",
      version: "",
      site: "billing.fjord.example",
      time_zone: "",
      brand: null,
      portal: firstStart,
      notice: "",
      can_pay: false,
    };
    await opened();
    expect(wrapper!.get("h1").text()).toBe("PAY-2026-0398Succeeded");
    expect(wrapper!.get(".bc-sub").text()).toBe("Harbor & Pine Dental · December 1, 2026 · Paid online");
    // The money: the card it was charged to, the figure with the fee in, the fee named by its terms, and all of it kept.
    expect(money().get(".bc-label").text()).toBe("Charged to Visa ••4242");
    expect(money().get(".bc-figure").text()).toBe("$978.50");
    expect(lines()).toEqual(["Toward invoices$950.00", "Card processing fee, 3%$28.50", "Fjord Works keeps$978.50"]);
    // The details: the card, the moment it was paid, and the provider's own ID for it, to select.
    expect(details()).toEqual([
      ["Customer", "Harbor & Pine Dental"],
      ["Method", "VISAVisa ••4242"],
      ["When", "Dec 1, 2026, 6:01 AM"],
      ["How", "Paid online"],
      ["Stripe", "pi_3Qd1h7o4cp7304"],
      ["Receipt", "RCT-2026-0398"],
    ]);
    expect(card("Details").get(".bc-code span").classes()).toContain("user-select-all");
    expect(card("Details").find(".bc-code button").exists()).toBe(false);
    // Its trail: who paid which invoices with the card, in blue, the customer's name plain.
    expect(trail()).toEqual(["Dana Whitlock paid INV-2026-0407 with Visa ••4242 in the portal | Dec 1, 6:01 AM"]);
    expect(wrapper!.get(".bc-tl li").classes()).toEqual(["accent"]);
    expect(wrapper!.find(".bc-tl li b").exists()).toBe(false);
  });

  it("says since when autopay charges the PayPal account it came from, and who agreed, as drawn", async () => {
    // Fake timers keep the date its year is left out of: this year's, as the page's clock has it.
    vi.useFakeTimers({ now: new Date("2026-12-13T17:00:00Z"), toFake: ["Date"] });
    const since = { how: "portal" as const, agreed_by: "Martha Quinn", agreed_at: "2026-12-03T15:21:00Z" };
    await opened(paidWithPayPal({ autopay_since: since }));
    expect(details()[1]).toEqual([
      "Method",
      "PayPalPaid from dana@harborpine.exampleSaved for autopay since, by Martha Quinn in the portal, Dec 3",
    ]);
    expect(card("Details").get("[data-test=autopay-since]").classes()).toEqual(
      expect.arrayContaining(["d-block", "small", "text-body-secondary"]),
    );
    wrapper!.unmount();
    // Turned on with a support code, it names the member of staff it was read back to.
    await opened(paidWithPayPal({ autopay_since: { ...since, how: "support_code", agreed_by: "Sam Ortiz" } }));
    expect(card("Details").get("[data-test=autopay-since]").text()).toBe(
      "Saved for autopay since, by Sam Ortiz with a support code, Dec 3",
    );
  });

  it("is the money paid with PayPal, PayPal's fee on top, the account it came from and PayPal's capture, as drawn", async () => {
    vi.useFakeTimers({ now: new Date(2026, 11, 8, 12, 0), toFake: ["Date", "setTimeout"] });
    const writeText = vi.fn(() => Promise.resolve());
    clipboard(writeText);
    await opened(paidWithPayPal());
    expect(wrapper!.get(".bc-sub").text()).toBe("Harbor & Pine Dental · December 1, 2026 · Paid online with PayPal");
    expect(money().get(".bc-label").text()).toBe("Paid with PayPal");
    expect(money().get(".bc-figure").text()).toBe("$983.25");
    expect(lines()).toEqual(["Toward invoices$950.00", "PayPal processing fee, 3.5%$33.25", "Kept$983.25"]);
    // The details: PayPal, and the account it came from, under it; and PayPal's capture in place of its order, with
    // Copy.
    expect(details()).toEqual([
      ["Customer", "Harbor & Pine Dental"],
      ["Method", "PayPalPaid from dana@harborpine.example"],
      ["When", "Dec 1, 2026, 6:01 AM"],
      ["How", "Paid online with PayPal"],
      ["PayPal capture", "7KX40912TB3385519"],
      ["Receipt", "RCT-2026-0398"],
    ]);
    expect(card("Details").find(".bi-paypal").exists()).toBe(true);
    await card("Details").get('.bc-code button[aria-label="Copy"]').trigger("click");
    await flushPromises();
    expect(writeText).toHaveBeenCalledWith("7KX40912TB3385519");
    // Its trail: PayPal's word that the capture went through, in green, over who paid with PayPal.
    expect(trail()).toEqual([
      "PayPal confirmed it: PAYMENT.CAPTURE.COMPLETED | Dec 1, 6:02 AM",
      "Dana Whitlock paid INV-2026-0407 with PayPal in the portal | Dec 1, 6:01 AM",
    ]);
    expect(wrapper!.findAll(".bc-tl li").map((li) => li.classes())).toEqual([["ok"], ["accent"]]);

    // Before anything has moved, there is no capture to name, and its order is named by its provider.
    wrapper!.unmount();
    await opened(paidWithPayPal({ provider: "dev_paypal", provider_charge: "" }));
    expect(details()[4]).toEqual(["PayPal stand-in", "5O190127TN364715T"]);
  });

  it("says in its trail what Stripe said of it, each event leading to it on Payment events for a role that may read them", async () => {
    // Stripe's word that it went through, in green; a dispute BillCycle could not apply, in red, as it waits for staff;
    // and a refund that failed, which somebody dealt with, plain.
    const said = (
      event: string,
      type: string,
      status: ProviderEvent["status"],
      receivedAt: string,
      handled = false,
    ) => ({
      event,
      provider: "stripe",
      type,
      status,
      handled,
      received_at: receivedAt,
    });
    const events: ProviderEvent[] = [
      said("evt_refund", "charge.refunded", "failed", at(10, 0, 4), true),
      said("evt_dispute", "charge.dispute.created", "failed", at(13, 2, 3)),
      said("evt_paid", "payment_intent.succeeded", "processed", at(6, 2, 1)),
    ];
    useAdminSessionStore().me = { ...sam, permissions: [...sam.permissions, "records.read"] };
    await opened({ ...paidOnline(), events });
    expect(trail()).toEqual([
      "Stripe: charge.refunded | Dec 4, 10:00 AM",
      "Stripe: charge.dispute.created, which failed to process | Dec 3, 1:02 PM",
      "Stripe confirmed it: payment_intent.succeeded | Dec 1, 6:02 AM",
      "Dana Whitlock paid INV-2026-0407 with Visa ••4242 in the portal | Dec 1, 6:01 AM",
    ]);
    expect(wrapper!.findAll(".bc-tl li").map((li) => li.classes())).toEqual([[], ["danger"], ["ok"], ["accent"]]);
    expect(wrapper!.findAll(".bc-tl li a").map((a) => [a.text(), a.attributes("href")])).toEqual([
      ["charge.refunded", "/payment-events/evt_refund"],
      ["charge.dispute.created", "/payment-events/evt_dispute"],
      ["payment_intent.succeeded", "/payment-events/evt_paid"],
    ]);

    // A role that may not read them is told the same, with nothing to follow.
    wrapper!.unmount();
    useAdminSessionStore().me = sam;
    await opened({ ...paidOnline(), events });
    expect(trail()[2]).toBe("Stripe confirmed it: payment_intent.succeeded | Dec 1, 6:02 AM");
    expect(wrapper!.find(".bc-tl li a").exists()).toBe(false);
  });

  it("copies the provider's ID, and says so for a moment", async () => {
    vi.useFakeTimers({ now: new Date(2026, 11, 8, 12, 0), toFake: ["Date", "setTimeout"] });
    const writeText = vi.fn(() => Promise.resolve());
    clipboard(writeText);
    await opened();
    const button = card("Details").get('.bc-code button[aria-label="Copy"]');
    expect(button.find(".bi-copy").exists()).toBe(true);
    await button.trigger("click");
    await flushPromises();
    expect(writeText).toHaveBeenCalledWith("pi_3Qd1h7o4cp7304");
    expect(button.find(".bi-check-lg").exists()).toBe(true);
    vi.advanceTimersByTime(2000);
    await flushPromises();
    expect(button.find(".bi-copy").exists()).toBe(true);
  });

  it("says nothing was copied when the browser refuses", async () => {
    clipboard(() => Promise.reject(new DOMException("Not allowed", "NotAllowedError")));
    await opened();
    const button = card("Details").get(".bc-code button");
    await button.trigger("click");
    await flushPromises();
    expect(button.find(".bi-copy").exists()).toBe(true);
  });

  it.each([
    ["the development stand-in, by its name", "dev", "Stripe stand-in"],
    ["PayPal", "paypal", "PayPal"],
    ["PayPal's development stand-in, named apart", "dev_paypal", "PayPal stand-in"],
    ["a provider it has no word for, as the server names it", "acme", "acme"],
  ])("names %s", async (_, provider, said) => {
    await opened(paidOnline({ provider }));
    expect(details()[4]).toEqual([said, "pi_3Qd1h7o4cp7304"]);
  });

  it("names the fee by both its parts, and says none where none was charged", async () => {
    await opened(paidOnline({ fee: 2785, fee_percent: 2.9, fee_fixed: 30 }));
    expect(lines()[1]).toBe("Card processing fee, 2.9% + $0.30$27.85");
    wrapper!.unmount();
    await opened(paidOnline({ fee: 0, fee_percent: 0, provider_payment: "" }));
    expect(lines()).toEqual(["Toward invoices$950.00", "FeesNone", "Kept$950.00"]);
    expect(money().get(".bc-figure").text()).toBe("$950.00");
    // With no ID from the provider there is nothing to show, or copy.
    expect(details().map(([name]) => name)).toEqual(["Customer", "Method", "When", "How", "Receipt"]);
  });

  // A fee kept with neither a percent nor a fixed part, as an import may have brought one with its amount alone, is named
  // alone rather than "0%".
  it("names a fee kept without its terms by its name alone, a card's or PayPal's", async () => {
    await opened(paidOnline({ fee: 2850, fee_percent: 0, fee_fixed: 0 }));
    expect(lines()[1]).toBe("Card processing fee$28.50");
    wrapper!.unmount();
    await opened(paidWithPayPal({ fee: 3325, fee_percent: 0, fee_fixed: 0 }));
    expect(lines()[1]).toBe("PayPal processing fee$33.25");
  });

  it("says in its trail what was paid when none of it went to an invoice", async () => {
    await opened(paidOnline({ trail: [paidOnlineEntry([])] }));
    expect(trail()).toEqual(["Dana Whitlock paid $950.00 with Visa ••4242 in the portal | Dec 1, 6:01 AM"]);
  });

  it("names in its trail each invoice it paid, as a sentence lists them, with each number kept whole", async () => {
    await opened(paidOnline({ trail: [paidOnlineEntry([{ number: "INV-2026-0407" }, { number: "INV-2026-0408" }])] }));
    expect(trail()).toEqual([
      "Dana Whitlock paid INV-2026-0407 and INV-2026-0408 with Visa ••4242 in the portal | Dec 1, 6:01 AM",
    ]);
    expect(wrapper!.findAll(".bc-tl .text-nowrap").map((n) => n.text())).toEqual(["INV-2026-0407", "INV-2026-0408"]);
  });

  it("says in its trail that one paid from an invoice's emailed link was paid from it, as drawn", async () => {
    const fromLink = (invoices?: unknown): TrailEntry => {
      const e = paidOnlineEntry(invoices);
      return { ...e, details: { ...e.details, through: "link" } };
    };
    await opened(paidOnline({ trail: [fromLink()] }));
    expect(trail()).toEqual([
      "Dana Whitlock paid INV-2026-0407 with Visa ••4242, from the emailed link | Dec 1, 6:01 AM",
    ]);
    wrapper!.unmount();
    await opened(paidOnline({ trail: [fromLink([])] }));
    expect(trail()).toEqual(["Dana Whitlock paid $950.00 with Visa ••4242, from the emailed link | Dec 1, 6:01 AM"]);
    wrapper!.unmount();
    // One paid in the portal says so, as one paid before the trail kept where it was paid from does.
    const inPortal = paidOnlineEntry();
    await opened(paidOnline({ trail: [{ ...inPortal, details: { ...inPortal.details, through: "portal" } }] }));
    expect(trail()).toEqual(["Dana Whitlock paid INV-2026-0407 with Visa ••4242 in the portal | Dec 1, 6:01 AM"]);
  });

  it("says who charged one to the customer's saved card, and in its trail what they charged it for", async () => {
    await opened(chargedVisa());
    expect(wrapper!.get(".bc-sub").text()).toBe("Harbor & Pine Dental · December 8, 2026 · Charged by Sam Ortiz");
    expect(details()).toContainEqual(["How", "Charged by Sam Ortiz"]);
    expect(trail()).toEqual(["Sam Ortiz charged Visa ••4242 for INV-2026-0406 | Today, 11:20 AM"]);
    wrapper!.unmount();
    // What was charged, when none of it went to an invoice.
    await opened(chargedVisa({ trail: [{ ...chargedEntry(), details: { ...chargedEntry().details, invoices: [] } }] }));
    expect(trail()).toEqual(["Sam Ortiz charged Visa ••4242 $2,337.30 | Today, 11:20 AM"]);
  });

  it("says under its card when the card expires, as it is saved now, as drawn", async () => {
    await opened(paidOnline({ saved: visaKept }));
    expect(details()).toContainEqual(["Method", "VISAVisa ••4242Expires 08/28"]);
    wrapper!.unmount();
    // A card the provider gave no expiry for says none.
    await opened(paidOnline({ saved: { ...visaKept, exp_month: 0, exp_year: 0 } }));
    expect(details()).toContainEqual(["Method", "VISAVisa ••4242"]);
  });

  it("says autopay charged one on its own, as the drawing's Card, by autopay, and what it charged it for", async () => {
    // Autopay's own entry is BillCycle's, which names autopay rather than itself.
    const autopaid = (invoices?: unknown): TrailEntry => {
      const e = paidOnlineEntry(invoices);
      return { ...e, actor_kind: "system", actor_name: "BillCycle", details: { ...e.details, autopay: true } };
    };
    await opened(paidOnline({ autopay: true, trail: [autopaid()] }));
    expect(wrapper!.get(".bc-sub").text()).toBe("Harbor & Pine Dental · December 1, 2026 · Autopay");
    expect(details()).toContainEqual(["How", "Autopay, charged on its own"]);
    expect(trail()).toEqual(["Autopay charged Visa ••4242 for INV-2026-0407 | Dec 1, 6:01 AM"]);
    wrapper!.unmount();
    await opened(paidOnline({ autopay: true, trail: [autopaid([])] }));
    expect(trail()).toEqual(["Autopay charged Visa ••4242 $950.00 | Dec 1, 6:01 AM"]);
    wrapper!.unmount();
    // Tried now by staff, it says who, and the trail says who charged it.
    await opened(chargedVisa({ autopay: true }));
    expect(wrapper!.get(".bc-sub").text()).toBe("Harbor & Pine Dental · December 8, 2026 · Autopay");
    expect(details()).toContainEqual(["How", "Autopay, tried now by Sam Ortiz"]);
    expect(trail()).toEqual(["Sam Ortiz charged Visa ••4242 for INV-2026-0406 | Today, 11:20 AM"]);
  });
});

describe("what the payment provider kept of a payment", () => {
  const ONLINE = "/admin/payments/PAY-2026-0398";
  const opened = (more: Payment) => open("/payments/PAY-2026-0398", { [`GET ${ONLINE}`]: more });
  // all is all of amount paid towards INV-2026-0407, as a payment's page is sent what it paid.
  const all = (amount: number) => [
    {
      number: "INV-2026-0407",
      title: "Managed IT & website care",
      amount,
      from_credit: false,
      applied_on: "",
      applied_by: "",
      run_sent: null,
    },
  ];
  beforeEach(() => {
    useBusinessStore().facts = {
      name: "Fjord Works",
      email: "",
      phone: "",
      version: "",
      site: "billing.fjord.example",
      time_zone: "",
      brand: null,
      portal: firstStart,
      notice: "",
      can_pay: false,
    };
  });

  it("is said by the provider's name, and comes off what the business keeps, as the drawing's Card and PayPal have it", async () => {
    await opened(paidOnline({ provider_fee: 2868, provider_fee_currency: "USD" }));
    expect(lines()).toEqual([
      "Toward invoices$950.00",
      "Card processing fee, 3%$28.50",
      "What Stripe kept−$28.68",
      "Fjord Works keeps$949.82",
    ]);
    expect(money().get("[data-test=provider-kept] .bc-money").text()).toBe("−$28.68");
    wrapper!.unmount();
    // The drawing's PayPal: $260.00 and a $9.10 fee, of which PayPal kept $9.88.
    await opened(
      paidWithPayPal({ amount: 26000, fee: 910, provider_fee: 988, provider_fee_currency: "USD", paid: all(26000) }),
    );
    expect(lines()).toEqual([
      "Toward invoices$260.00",
      "PayPal processing fee, 3.5%$9.10",
      "What PayPal kept−$9.88",
      "Fjord Works keeps$259.22",
    ]);
  });

  it("names each stand-in, and any provider the words do not know, and says a fee of nothing", async () => {
    for (const [provider, said] of [
      ["dev", "What the Stripe stand-in kept"],
      ["dev_paypal", "What the PayPal stand-in kept"],
      ["square", "What the provider kept"],
    ]) {
      await opened(paidOnline({ provider, provider_fee: 0, provider_fee_currency: "USD" }));
      expect(lines().slice(2)).toEqual([`${said}$0.00`, "Fjord Works keeps$978.50"]);
      wrapper!.unmount();
      wrapper = null;
    }
  });

  it("says nothing of it until the provider has, nor of a bank payment the bank returned", async () => {
    await opened(paidOnline());
    expect(lines()).toEqual(["Toward invoices$950.00", "Card processing fee, 3%$28.50", "Fjord Works keeps$978.50"]);
    wrapper!.unmount();
    await opened(
      clearingBank({
        status: "failed",
        clears_on: "",
        failure: "The bank account has insufficient funds.",
        provider_fee: 500,
        provider_fee_currency: "USD",
      }),
    );
    expect(lines()).toEqual(["Toward invoices$650.00", "Processing feeNone on bank payments", "Moved$0.00"]);
  });

  it("comes off what the business keeps once a bank payment clears, and after what went back", async () => {
    await opened(
      clearingBank({
        status: "succeeded",
        clears_on: "",
        cleared_on: "2026-12-08",
        provider_fee: 500,
        provider_fee_currency: "USD",
      }),
    );
    expect(lines()).toEqual([
      "Toward invoices$650.00",
      "Processing feeNone on bank payments",
      "What Stripe kept−$5.00",
      "Fjord Works keeps$645.00",
    ]);
    wrapper!.unmount();
    // Stripe keeps its fee when money goes back: refunded all but $100.00, the business keeps less than that.
    await opened(
      paidOnline({
        status: "part_refunded",
        provider_fee: 2868,
        provider_fee_currency: "USD",
        refunds: [
          {
            amount: 87850,
            fee: 0,
            reason: "customer_asked",
            note: "",
            refunded_on: "2026-12-05",
            refunded_by: "Lee Chen",
            invoices: [],
            reversed_on: "",
          },
        ],
      }),
    );
    expect(lines().slice(2)).toEqual(["Refunded, Dec 5−$878.50", "What Stripe kept−$28.68", "Fjord Works keeps$71.32"]);
  });

  it("is said in its own currency, never converted, and leaves what the business keeps unsaid", async () => {
    await opened(
      paidOnline({
        currency: "EUR",
        amount: 20000,
        fee: 600,
        provider_fee: 650,
        provider_fee_currency: "USD",
        paid: all(20000),
      }),
    );
    expect(lines()).toEqual(["Toward invoices€200.00", "Card processing fee, 3%€6.00", "What Stripe kept−$6.50"]);
  });

  it("for a dispute is said under what it kept of it, in the same words, and comes off what the business keeps", async () => {
    await opened(
      paidOnline({
        status: "disputed",
        provider_fee: 2868,
        provider_fee_currency: "USD",
        dispute_fee: 1500,
        dispute_fee_currency: "USD",
      }),
    );
    expect(lines()).toEqual([
      "Toward invoices$950.00",
      "Card processing fee, 3%$28.50",
      "What Stripe kept−$28.68",
      "What Stripe kept for the dispute−$15.00",
      "Fjord Works keeps$934.82",
    ]);
    expect(money().get("[data-test=dispute-kept] .bc-money").text()).toBe("−$15.00");
  });

  it("for a dispute names each stand-in, and any provider the words do not know, and says one given back as nothing", async () => {
    for (const [provider, said] of [
      ["paypal", "What PayPal kept for the dispute"],
      ["dev", "What the Stripe stand-in kept for the dispute"],
      ["dev_paypal", "What the PayPal stand-in kept for the dispute"],
      ["square", "What the provider kept for the dispute"],
    ]) {
      await opened(paidOnline({ provider, dispute_fee: 0, dispute_fee_currency: "" }));
      expect(lines().slice(2)).toEqual([`${said}$0.00`, "Fjord Works keeps$978.50"]);
      wrapper!.unmount();
      wrapper = null;
    }
  });

  it("for a dispute is said in its own currency, never converted, and leaves what the business keeps unsaid", async () => {
    await opened(
      paidOnline({
        currency: "EUR",
        amount: 20000,
        fee: 600,
        dispute_fee: 1500,
        dispute_fee_currency: "USD",
        paid: all(20000),
      }),
    );
    expect(lines()).toEqual([
      "Toward invoices€200.00",
      "Card processing fee, 3%€6.00",
      "What Stripe kept for the dispute−$15.00",
    ]);
  });

  it("for a dispute stays once it was lost and its money came back, as the money that came back does", async () => {
    await opened(
      paidOnline({
        status: "succeeded",
        dispute_fee: 1500,
        dispute_fee_currency: "USD",
        refunds: [
          {
            amount: 97850,
            fee: 2850,
            reason: "dispute_lost",
            note: "",
            refunded_on: "2026-12-04",
            refunded_by: "Stripe",
            invoices: [],
            reversed_on: "2026-12-06",
          },
        ],
      }),
    );
    expect(lines().slice(2)).toEqual(["What Stripe kept for the dispute−$15.00", "Fjord Works keeps$963.50"]);
  });
});

const refunder: Staff = { ...sam, role: "billing", permissions: ["customers.read", "payments.refund"] };
// gaveBack is money given back from check 3134 on a day this month, by Lee Chen because the customer asked, unless more
// says otherwise, all of it off the second invoice it paid.
const gaveBack = (amount: number, day: number, more: Partial<Refund> = {}): Refund => ({
  amount,
  fee: 0,
  reason: "customer_asked",
  note: "",
  refunded_on: `2026-12-${String(day).padStart(2, "0")}`,
  refunded_by: "Lee Chen",
  reversed_on: "",
  invoices: [
    {
      number: "INV-2026-0402",
      title: "Contract review, November",
      amount,
      from_credit: false,
      applied_on: "",
      applied_by: "",
      run_sent: null,
    },
  ],
  ...more,
});
// refundedEntry is a refund in the trail, as services/payments writes it down.
const refundedEntry = (who: string, amount: number, when: string, reason: string, note = ""): TrailEntry => ({
  occurred_at: when,
  actor_kind: "staff",
  actor_name: who,
  action: "payments.refunded",
  details: { number: "PAY-2026-0414", amount, currency: "USD", reason, note },
});
// twiceRefunded is the check once $50.00 went back yesterday because the customer asked, and $40.00 today, written
// why: $1,066.25 of it can still go back.
const twiceRefunded = payment({
  status: "part_refunded",
  refundable: 106625,
  refunds: [
    gaveBack(5000, 7),
    gaveBack(4000, 8, {
      reason: "other",
      note: "Booking widget dropped from the project",
      refunded_by: "Sam Ortiz",
    }),
  ],
  trail: [
    refundedEntry("Sam Ortiz", 4000, at(10, 0), "other", "Booking widget dropped from the project"),
    refundedEntry("Lee Chen", 5000, at(15, 0, 7), "customer_asked"),
    recordedEntry({ occurred_at: at(9, 12, 6) }),
  ],
});
const buttons = () => wrapper!.findAll(".bc-acts > a, .bc-acts > button").map((b) => b.text());
const toasts = () => useToastsStore().items.map((t) => t.message);
const refundWindow = () => new DOMWrapper(document.body.querySelector<HTMLElement>(".modal")!);
async function once(event: "shown.bs.modal" | "hidden.bs.modal"): Promise<void> {
  const el = refundWindow().element;
  await new Promise<void>((resolve) => el.addEventListener(event, () => resolve(), { once: true }));
  await flushPromises();
}

describe("money given back from a payment", () => {
  afterEach(() => {
    useAdminSessionStore().me = null;
    useToastsStore().items = [];
  });

  it("is offered from the head, to a role that may give money back, while some of it can still go back", async () => {
    useAdminSessionStore().me = refunder;
    await open();
    expect(buttons()).toEqual(["Receipt", "Refund"]);
    expect(wrapper!.get(".bc-acts button").find(".bi-arrow-counterclockwise").exists()).toBe(true);
    expect(document.body.querySelector(".modal")).not.toBeNull();
    wrapper!.unmount();
    wrapper = null;

    useAdminSessionStore().me = sam;
    await open();
    expect(buttons()).toEqual(["Receipt"]);
    expect(document.body.querySelector(".modal")).toBeNull();
    wrapper!.unmount();
    wrapper = null;

    // Nothing can go back of a payment refunded in full, nor of one whose money has not come in.
    useAdminSessionStore().me = refunder;
    await open(undefined, { [`GET ${PAYMENT}`]: payment({ status: "refunded", refundable: 0 }) });
    expect(buttons()).toEqual(["Receipt"]);
    wrapper!.unmount();
    wrapper = null;
    await open(undefined, { [`GET ${PAYMENT}`]: payment({ status: "pending", refundable: 0 }) });
    expect(wrapper!.find(".bc-acts").exists()).toBe(false);
  });

  it("says a refund makes the one invoice it paid due again, though it paid it as it came and from its credit", async () => {
    useAdminSessionStore().me = refunder;
    const [first] = payment().paid;
    await open(undefined, {
      [`GET ${PAYMENT}`]: payment({
        amount: 100000,
        refundable: 100000,
        paid: [
          { ...first!, amount: 60000 },
          { ...first!, amount: 40000, from_credit: true, applied_on: "2026-12-07", applied_by: "Sam Ortiz" },
        ],
      }),
    });
    const shown = once("shown.bs.modal");
    await wrapper!.get(".bc-acts button").trigger("click");
    await shown;
    expect(refundWindow().get(".modal-body p.small").text()).toContain(
      "The invoice becomes due again unless you also void it.",
    );
  });

  it("says what went back over the page, in its money, in Refunds and in its trail", async () => {
    useBusinessStore().facts = {
      name: "Fjord Works",
      email: "",
      phone: "",
      version: "",
      site: "billing.fjord.example",
      time_zone: "",
      brand: null,
      portal: firstStart,
      notice: "",
      can_pay: false,
    };
    useAdminSessionStore().me = refunder;
    await open(undefined, { [`GET ${PAYMENT}`]: twiceRefunded });
    expect(wrapper!.get("h1").text()).toBe("PAY-2026-0414Part refunded");
    // Over the page, the last refund and why, its amount in bold.
    const alert = wrapper!.get(".alert-secondary");
    expect(alert.attributes("role")).toBe("status");
    expect(alert.text()).toBe("$40.00 refunded on December 8, 2026: Booking widget dropped from the project.");
    expect(alert.get("b").text()).toBe("$40.00 refunded");
    // The money says each refund, the day it went back, and what the business keeps once they have.
    expect(lines()).toEqual([
      "Toward invoices$1,156.25",
      "FeesNone",
      "Refunded, Dec 7−$50.00",
      "Refunded, Dec 8−$40.00",
      "Fjord Works keeps$1,066.25",
    ]);
    // Refunds lists each, how much, the day, who and why, the reason's words when nobody wrote why, and what is left.
    const listed = card("Refunds").findAll("li");
    expect(listed.map((li) => li.get(".bc-refund-line").text())).toEqual([
      "$50.00Dec 7, 2026 · by Lee Chen · Customer asked",
      "$40.00Dec 8, 2026 · by Sam Ortiz · Booking widget dropped from the project",
    ]);
    expect(listed.map((li) => li.get(".bc-badge").text())).toEqual(["Refunded", "Refunded"]);
    expect(card("Refunds").get("p").text()).toBe("$1,066.25 can still be refunded.");
    // The trail says who gave back how much, and why, the latest first, in amber.
    expect(trail()).toEqual([
      "Sam Ortiz refunded $40.00: Booking widget dropped from the project | Today, 10:00 AM",
      "Lee Chen refunded $50.00: Customer asked | Yesterday, 3:00 PM",
      "Sam Ortiz recorded Check 3134 for INV-2026-0401 and INV-2026-0402 | Dec 6, 9:12 AM",
    ]);
    expect(wrapper!.findAll(".bc-tl li").map((li) => li.classes())).toEqual([["warn"], ["warn"], ["ok"]]);
    expect(wrapper!.findAll(".bc-tl li b").map((b) => b.text())).toEqual(["Sam Ortiz", "Lee Chen", "Sam Ortiz"]);
    expect(buttons()).toEqual(["Receipt", "Refund"]);
  });

  it("says no more can go back once all of it has, and offers no Refund", async () => {
    useAdminSessionStore().me = refunder;
    await open(undefined, {
      [`GET ${PAYMENT}`]: payment({ status: "refunded", refundable: 0, refunds: [gaveBack(115625, 8)] }),
    });
    expect(wrapper!.get("h1").text()).toBe("PAY-2026-0414Refunded");
    expect(lines().at(-1)).toBe("Kept$0.00");
    expect(card("Refunds").find("p").exists()).toBe(false);
    expect(buttons()).toEqual(["Receipt"]);
  });

  it("says in its trail what a refund written down without its figures can", async () => {
    await open(undefined, {
      [`GET ${PAYMENT}`]: payment({
        trail: [{ ...refundedEntry("Lee Chen", 0, at(10, 0), ""), details: {} }, recordedEntry()],
      }),
    });
    expect(trail()[0]).toBe("Lee Chen refunded $0.00: | Today, 10:00 AM");
  });

  it("gives money back from the refund window, says so, and is the payment as it then stands", async () => {
    useAdminSessionStore().me = refunder;
    await open(undefined, {
      "POST /admin/payments/PAY-2026-0414/refunds": () => json(twiceRefunded, 201),
    });
    const shown = once("shown.bs.modal");
    await wrapper!.get(".bc-acts button").trigger("click");
    await shown;
    expect(refundWindow().get(".modal-body p").text()).toBe("$1,156.25, paid Dec 6 by Check 3134.");
    expect(refundWindow().get('.modal-footer button[type="submit"]').text()).toBe("Refund $1,156.25");
    const hidden = once("hidden.bs.modal");
    await refundWindow().get("form").trigger("submit");
    await flushPromises();
    await hidden;
    expect(sent(fetchMock, "POST /admin/payments/PAY-2026-0414/refunds")).toEqual({
      amount: 115625,
      fee: false,
      reason: "customer_asked",
      note: "",
      invoice: "",
    });
    expect(toasts()).toEqual(["$40.00 of PAY-2026-0414 refunded."]);
    expect(wrapper!.get(".alert-secondary").text()).toContain("$40.00 refunded");
    // The page is the payment the server answered: it is not read again.
    expect(asked(fetchMock)).toEqual([`GET ${PAYMENT}`, "POST /admin/payments/PAY-2026-0414/refunds"]);
  });
});

describe("money marked to give back", () => {
  afterEach(() => {
    useAdminSessionStore().me = null;
    useToastsStore().items = [];
  });

  // Check 3134 came to $75.00 more than its two invoices took, marked to give back as it was recorded.
  const marked = (more: Partial<Payment> = {}): Payment =>
    payment({ amount: 123125, give_back: 7500, left_over: "give_back", refundable: 123125, ...more });
  const KEEP = "POST /admin/payments/PAY-2026-0414/credit";
  const REFUNDS = "POST /admin/payments/PAY-2026-0414/refunds";
  const both: Staff = {
    ...sam,
    role: "billing",
    permissions: ["customers.read", "payments.record", "payments.refund"],
  };
  const waiting = () => wrapper!.get(".alert-warning");
  const acts = () =>
    waiting()
      .findAll("button")
      .map((b) => b.text());

  it("says over the page how much waits to go back, where it is listed, and offers what each role may do", async () => {
    useAdminSessionStore().me = both;
    await open(undefined, { [`GET ${PAYMENT}`]: marked() });
    expect(waiting().get("b").text()).toBe("$75.00 to give back.");
    expect(waiting().get(".flex-grow-1").text()).toBe(
      "$75.00 to give back. It is listed under Refunds until it is returned: give it back by check or transfer, " +
        "then record the refund here.",
    );
    expect(acts()).toEqual(["Refund $75.00", "Keep as account credit"]);
    expect(waiting().classes()).toContain("bc-alert-acts");
    wrapper!.unmount();
    wrapper = null;

    // A role that may give money back but records none, and one that records but gives none back.
    useAdminSessionStore().me = refunder;
    await open(undefined, { [`GET ${PAYMENT}`]: marked() });
    expect(acts()).toEqual(["Refund $75.00"]);
    wrapper!.unmount();
    wrapper = null;
    useAdminSessionStore().me = { ...both, permissions: ["customers.read", "payments.record"] };
    await open(undefined, { [`GET ${PAYMENT}`]: marked() });
    expect(acts()).toEqual(["Keep as account credit"]);
    wrapper!.unmount();
    wrapper = null;

    // A role that may do neither is told, with nothing to press.
    useAdminSessionStore().me = sam;
    await open(undefined, { [`GET ${PAYMENT}`]: marked() });
    expect(acts()).toEqual([]);
    expect(waiting().classes()).not.toContain("bc-alert-acts");
    wrapper!.unmount();
    wrapper = null;

    // Once none waits, nothing is said.
    useAdminSessionStore().me = both;
    await open(undefined, { [`GET ${PAYMENT}`]: marked({ give_back: 0, credit: 7500, left_over: "credit" }) });
    expect(wrapper!.find(".alert-warning").exists()).toBe(false);
  });

  it("opens the refund window at what is marked, from what no invoice took, and the head's Refund at all of it", async () => {
    useAdminSessionStore().me = both;
    const back = marked({
      status: "part_refunded",
      give_back: 0,
      refundable: 115625,
      refunds: [{ ...gaveBack(7500, 8), invoices: [] }],
    });
    await open(undefined, { [`GET ${PAYMENT}`]: marked(), [REFUNDS]: () => json(back, 201) });
    const shown = once("shown.bs.modal");
    await waiting().get("button").trigger("click");
    await shown;
    expect(refundWindow().get('.modal-footer button[type="submit"]').text()).toBe("Refund $75.00");
    // What no invoice took goes back first, so neither invoice is due again.
    expect(refundWindow().get(".modal-body p.small").text()).toBe(
      "BillCycle sends nothing back itself: return the money by check or transfer, and this records that it went.",
    );
    const hidden = once("hidden.bs.modal");
    await refundWindow().get("form").trigger("submit");
    await flushPromises();
    await hidden;
    expect(sent(fetchMock, REFUNDS)).toEqual({
      amount: 7500,
      fee: false,
      reason: "customer_asked",
      note: "",
      invoice: "",
    });
    expect(toasts()).toEqual(["$75.00 of PAY-2026-0414 refunded."]);
    expect(wrapper!.find(".alert-warning").exists()).toBe(false);

    const again = once("shown.bs.modal");
    await wrapper!.get(".bc-acts button").trigger("click");
    await again;
    expect(refundWindow().get('.modal-footer button[type="submit"]').text()).toBe("Refund $1,156.25");
  });

  it("keeps it as account credit after all, says so, and is the payment as the server answers it", async () => {
    useAdminSessionStore().me = both;
    const keptEntry: TrailEntry = {
      occurred_at: at(11, 30),
      actor_kind: "staff",
      actor_name: "Lee Chen",
      action: "payments.kept_as_credit",
      details: { number: "PAY-2026-0414", customer: "Kestrel Law", amount: 7500, currency: "USD" },
    };
    const kept = marked({ give_back: 0, credit: 7500, left_over: "credit", trail: [keptEntry, recordedEntry()] });
    await open(undefined, { [`GET ${PAYMENT}`]: marked(), [KEEP]: () => json(kept) });
    const keep = waiting().findAll("button")[1]!;
    await keep.trigger("click");
    expect(keep.element.disabled).toBe(true);
    await flushPromises();
    expect(asked(fetchMock)).toEqual([`GET ${PAYMENT}`, KEEP]);
    expect(toasts()).toEqual(["$75.00 is kept as Kestrel Law’s account credit."]);
    expect(wrapper!.find(".alert-warning").exists()).toBe(false);
    expect(lines()).toEqual(["Toward invoices$1,156.25", "Account credit$75.00", "FeesNone", "Kept$1,231.25"]);
    expect(trail()[0]).toBe("Lee Chen kept $75.00 as account credit | Today, 11:30 AM");
    expect(wrapper!.get(".bc-tl li").classes()).toEqual(["ok"]);
  });

  it("keeps it once, however quickly Keep as account credit is pressed", async () => {
    useAdminSessionStore().me = both;
    const kept = marked({ give_back: 0, credit: 7500, left_over: "credit" });
    await open(undefined, { [`GET ${PAYMENT}`]: marked(), [KEEP]: () => json(kept) });
    const keep = waiting().findAll("button")[1]!;
    void keep.trigger("click");
    await keep.trigger("click");
    await flushPromises();
    expect(asked(fetchMock).filter((a) => a === KEEP)).toHaveLength(1);
    expect(toasts()).toEqual(["$75.00 is kept as Kestrel Law’s account credit."]);
  });

  it("says why it could not be kept as account credit, and leaves the page as it was", async () => {
    useAdminSessionStore().me = both;
    await open(undefined, {
      [`GET ${PAYMENT}`]: marked(),
      [KEEP]: () =>
        json(
          {
            error:
              "PAY-2026-0414 is in USD, and Kestrel Law is billed in CAD now, so it cannot be their account credit: " +
              "give it back.",
            code: "conflict",
          },
          409,
        ),
    });
    await waiting().findAll("button")[1]!.trigger("click");
    await flushPromises();
    expect(toasts()).toEqual([
      "PAY-2026-0414 is in USD, and Kestrel Law is billed in CAD now, so it cannot be their account credit: give it back.",
    ]);
    expect(acts()).toEqual(["Refund $75.00", "Keep as account credit"]);
    expect(waiting().findAll("button")[1]!.element.disabled).toBe(false);
  });

  it("says which could not be kept as account credit once the page has been left", async () => {
    useAdminSessionStore().me = both;
    const late = held();
    const router = await open(undefined, { [`GET ${PAYMENT}`]: marked(), [KEEP]: late.answer });
    await waiting().findAll("button")[1]!.trigger("click");
    await router.push("/nowhere");
    await late.give(json({ error: "internal error", code: "internal_error" }, 500));
    expect(notices()).toEqual(["PAY-2026-0414 Something went wrong on the server. Try again in a moment."]);
  });
});

describe("money given back from a payment paid online", () => {
  const ONLINE = "/admin/payments/PAY-2026-0398";
  const opened = (more = paidOnline()) => open("/payments/PAY-2026-0398", { [`GET ${ONLINE}`]: more });
  const said = (w: { text(): string }): string => w.text().replace(/\s+/g, " ");
  afterEach(() => {
    useAdminSessionStore().me = null;
    useToastsStore().items = [];
  });
  // The $405.00 that went back to the card yesterday, written why, none of it the card fee unless more says otherwise.
  const toCard = (more: Partial<Refund> = {}): Refund =>
    gaveBack(40500, 8, {
      reason: "other",
      note: "Booking widget dropped from the project",
      refunded_by: "Sam Ortiz",
      invoices: [
        {
          number: "INV-2026-0407",
          title: "Managed IT & website care",
          amount: 40500,
          from_credit: false,
          applied_on: "",
          applied_by: "",
          run_sent: null,
        },
      ],
      ...more,
    });

  it("says all or part can go back with the card fee, and what Stripe keeps, until any has; Refund all or part opens the window", async () => {
    useAdminSessionStore().me = refunder;
    await opened();
    const nothing = card("Refunds").get("p");
    expect(said(nothing)).toBe(
      "Nothing refunded. Refund all or part, the card fee too; Stripe keeps its own fee either way.",
    );
    const shown = once("shown.bs.modal");
    await nothing.get("button").trigger("click");
    await shown;
    expect(refundWindow().get(".modal-body p").text()).toBe(
      "$950.00 and a $28.50 card fee, paid Dec 1 by Visa ••4242.",
    );
    expect(refundWindow().get('.modal-footer button[type="submit"]').text()).toBe("Refund $978.50");
    expect(refundWindow().get<HTMLInputElement>('input[type="checkbox"]').element.checked).toBe(true);
    expect(refundWindow().get(".form-text").text()).toBe("Stripe keeps its own fee on a refund either way.");
  });

  it("says so without a link to a role that may not give money back, and names no fee a payment never carried", async () => {
    useAdminSessionStore().me = sam;
    await opened();
    expect(card("Refunds").find("p button").exists()).toBe(false);
    expect(said(card("Refunds").get("p"))).toBe(
      "Nothing refunded. Refund all or part, the card fee too; Stripe keeps its own fee either way.",
    );
    wrapper!.unmount();
    wrapper = null;
    await opened(paidOnline({ fee: 0, refundable: 95000, refundable_fee: 0, provider: "dev" }));
    expect(said(card("Refunds").get("p"))).toBe(
      "Nothing refunded. Refund all or part; the stand-in keeps no fee of its own.",
    );
  });

  it("names the card each refund went to, and says over the page when the card fee was kept", async () => {
    useAdminSessionStore().me = refunder;
    await opened(
      paidOnline({ status: "part_refunded", refundable: 97850 - 40500, refundable_fee: 2850, refunds: [toCard()] }),
    );
    expect(wrapper!.get(".alert-secondary").text()).toBe(
      "$405.00 refunded on December 8, 2026: Booking widget dropped from the project. The card fee was kept.",
    );
    expect(card("Refunds").get(".bc-refund-line").text()).toBe(
      "$405.00Dec 8, 2026 · to Visa ••4242 · by Sam Ortiz · Booking widget dropped from the project",
    );
    expect(card("Refunds").get("p").text()).toBe("$573.50 can still be refunded.");
    wrapper!.unmount();
    wrapper = null;

    // A refund that gave some of the fee back did not keep it.
    await opened(
      paidOnline({
        status: "part_refunded",
        refundable: 97850 - 41700,
        refundable_fee: 1650,
        refunds: [toCard({ amount: 41700, fee: 1200 })],
      }),
    );
    expect(wrapper!.get(".alert-secondary").text()).toBe(
      "$417.00 refunded on December 8, 2026: Booking widget dropped from the project.",
    );
  });
});

describe("money given back from a payment paid with PayPal", () => {
  const ONLINE = "/admin/payments/PAY-2026-0398";
  const opened = (more: Partial<Payment> = {}) =>
    open("/payments/PAY-2026-0398", { [`GET ${ONLINE}`]: paidWithPayPal(more) });
  const said = (w: { text(): string }): string => w.text().replace(/\s+/g, " ").trim();
  afterEach(() => {
    useAdminSessionStore().me = null;
  });

  it("offers Refund through PayPal, and says where a refund goes and what PayPal keeps, as the drawing has it", async () => {
    useAdminSessionStore().me = refunder;
    await opened();
    expect(buttons()).toEqual(["Receipt", "Refund through PayPal"]);
    expect(said(card("Refunds").get("p"))).toBe(
      "Nothing refunded. A refund, all or part and the PayPal fee too, goes back through PayPal to " +
        "dana@harborpine.example. PayPal keeps its own fee either way.",
    );
    expect(card("Refunds").find("p button").exists()).toBe(false);
    const shown = once("shown.bs.modal");
    await wrapper!.get(".bc-acts > button").trigger("click");
    await shown;
    expect(refundWindow().get(".modal-body p").text()).toBe("$950.00 and a $33.25 PayPal fee, paid Dec 1 by PayPal.");
    expect(refundWindow().get('input[type="checkbox"] + label').text()).toBe("Give back the PayPal fee too");
    expect(refundWindow().get(".form-text").text()).toBe("PayPal keeps its own fee on a refund either way.");
    expect(refundWindow().get(".modal-body p.small").text()).toBe(
      "The money goes back to dana@harborpine.example through PayPal. The invoice becomes due again unless you also " +
        "void it.",
    );
  });

  it("says where a refund goes when PayPal named no account, and what the stand-in keeps, with no fee to name", async () => {
    await opened({ payer_email: "" });
    expect(said(card("Refunds").get("p"))).toBe(
      "Nothing refunded. A refund, all or part and the PayPal fee too, goes back through PayPal. PayPal keeps its " +
        "own fee either way.",
    );
    wrapper!.unmount();
    wrapper = null;
    await opened({ provider: "dev_paypal", fee: 0, refundable: 95000, refundable_fee: 0 });
    expect(said(card("Refunds").get("p"))).toBe(
      "Nothing refunded. A refund, all or part, goes back through PayPal to dana@harborpine.example. The PayPal " +
        "stand-in keeps its own fee either way.",
    );
  });

  it("names PayPal as where each refund went, and says over the page when the PayPal fee was kept", async () => {
    await opened({
      status: "part_refunded",
      refundable: 98325 - 40500,
      refunds: [gaveBack(40500, 8, { reason: "customer_asked", refunded_by: "Sam Ortiz" })],
    });
    expect(wrapper!.get(".alert-secondary").text()).toBe(
      "$405.00 refunded on December 8, 2026: Customer asked. The PayPal fee was kept.",
    );
    expect(card("Refunds").get(".bc-refund-line").text()).toBe(
      "$405.00Dec 8, 2026 · to PayPal · by Sam Ortiz · Customer asked",
    );
  });
});

describe("a payment disputed", () => {
  const ONLINE = "/admin/payments/PAY-2026-0398";
  const opened = (more: Partial<Payment>) =>
    open("/payments/PAY-2026-0398", {
      [`GET ${ONLINE}`]: paidOnline({ status: "disputed", refundable: 0, refundable_fee: 0, ...more }),
    });
  const said = (w: { text(): string }): string => w.text().replace(/\s+/g, " ").trim();
  const alert = () => wrapper!.get(".alert-danger");
  afterEach(() => {
    useAdminSessionStore().me = null;
  });

  it("says over the page what a dispute is and where it is answered, with Open in Stripe, and offers no refund", async () => {
    useAdminSessionStore().me = refunder;
    await opened({ dashboard_url: "https://dashboard.stripe.com/payments/pi_3Qd1h7o4cp7304" });
    expect(wrapper!.get("h1").text()).toBe("PAY-2026-0398Disputed");
    expect(alert().attributes("role")).toBe("note");
    expect(alert().classes()).toContain("bc-alert-acts");
    expect(said(alert().get(".flex-grow-1"))).toBe(
      "Disputed. The card holder's bank is asking for this payment back, and none of it can be refunded while the " +
        "bank decides. The dispute is answered in Stripe, by the date Stripe gives.",
    );
    expect(alert().get(".flex-grow-1 b").text()).toBe("Disputed.");
    const stripe = alert().get("a");
    expect([stripe.text(), stripe.attributes("href"), stripe.attributes("target"), stripe.attributes("rel")]).toEqual([
      "Open in Stripe",
      "https://dashboard.stripe.com/payments/pi_3Qd1h7o4cp7304",
      "_blank",
      "noopener",
    ]);
    expect(buttons()).toEqual(["Receipt"]);
    expect(said(card("Refunds").get("p"))).toBe("Nothing refunded, and nothing can be while the payment is disputed.");
  });

  it("names no place to answer it that the words do not know, and opens nothing where there is no page", async () => {
    await opened({ provider: "dev" });
    expect(said(alert().get(".flex-grow-1"))).toMatch(/while the bank decides\. The stand-in asks for no answer\.$/);
    expect(alert().find("a").exists()).toBe(false);
    expect(alert().classes()).not.toContain("bc-alert-acts");
    wrapper!.unmount();
    wrapper = null;

    await opened({ provider: "elsewhere" });
    expect(said(alert().get(".flex-grow-1"))).toMatch(/while the bank decides\.$/);
  });

  it("says one paid with PayPal is asked back of PayPal, and answered there, with Open in PayPal", async () => {
    const capture = "https://www.paypal.com/activity/payment/7KX40912TB3385519";
    await open("/payments/PAY-2026-0398", {
      [`GET ${ONLINE}`]: paidWithPayPal({
        status: "disputed",
        refundable: 0,
        refundable_fee: 0,
        dashboard_url: capture,
      }),
    });
    expect(said(alert().get(".flex-grow-1"))).toBe(
      "Disputed. The payer is asking PayPal for this payment back, and none of it can be refunded while PayPal " +
        "decides. The dispute is answered in PayPal, by the date PayPal gives.",
    );
    const paypal = alert().get("a");
    expect([paypal.text(), paypal.attributes("href")]).toEqual(["Open in PayPal", capture]);
    expect(said(card("Refunds").get("p"))).toBe("Nothing refunded, and nothing can be while the payment is disputed.");
  });

  it("lists what went back before the dispute, with nothing more to refund", async () => {
    await opened({ refunds: [gaveBack(40500, 8, { reason: "customer_asked", refunded_by: "Sam Ortiz" })] });
    expect(card("Refunds").findAll(".list-group-item")).toHaveLength(1);
    expect(card("Refunds").find("p").exists()).toBe(false);
  });

  // The provider's word of how the dispute ended, as services/payments writes it down.
  const ended = (action: string, details: Record<string, unknown>): TrailEntry => ({
    occurred_at: at(10, 0),
    actor_kind: "system",
    actor_name: "Stripe",
    action,
    details: { number: "PAY-2026-0398", amount: 97850, currency: "USD", ...details },
  });

  it("says in the trail, in green, that a dispute was won, the payment no longer disputed", async () => {
    await opened({
      status: "succeeded",
      refundable: 97850,
      refundable_fee: 2850,
      trail: [ended("payments.dispute_won", { dispute: "du_1", now: "succeeded" }), paidOnlineEntry()],
    });
    expect(wrapper!.find(".alert-danger").exists()).toBe(false);
    expect(trail()).toEqual([
      "Stripe said the dispute was won | Today, 10:00 AM",
      "Dana Whitlock paid INV-2026-0407 with Visa ••4242 in the portal | Dec 1, 6:01 AM",
    ]);
    expect(wrapper!.findAll(".bc-tl li").map((li) => li.classes())).toEqual([["ok"], ["accent"]]);
    expect(wrapper!.get(".bc-tl li b").text()).toBe("Stripe");
  });

  it("says a dispute lost as the money that went back for it, over the page, in Refunds and in the trail", async () => {
    await opened({
      status: "refunded",
      refunds: [gaveBack(97850, 8, { fee: 2850, reason: "dispute_lost", refunded_by: "Stripe" })],
      trail: [
        ended("payments.refunded", {
          fee: 2850,
          reason: "dispute_lost",
          note: "",
          provider: "stripe",
          provider_refund: "du_1",
        }),
        paidOnlineEntry(),
      ],
    });
    expect(wrapper!.find(".alert-danger").exists()).toBe(false);
    expect(wrapper!.get(".alert-secondary").text()).toBe("$978.50 refunded on December 8, 2026: Dispute lost.");
    expect(
      card("Refunds")
        .findAll("li")
        .map((li) => li.get(".bc-refund-line").text()),
    ).toEqual(["$978.50Dec 8, 2026 · to Visa ••4242 · by Stripe · Dispute lost"]);
    expect(trail()[0]).toBe("Stripe refunded $978.50: Dispute lost | Today, 10:00 AM");
  });

  // The dispute of December 4 lost, its money back on December 6.
  const lostThenBack = (more: Partial<Refund> = {}): Refund =>
    gaveBack(97850, 4, {
      fee: 2850,
      reason: "dispute_lost",
      refunded_by: "Stripe",
      invoices: [],
      reversed_on: "2026-12-06",
      ...more,
    });
  // named names the business Fjord Works, for the money to say what it keeps.
  const named = () => {
    useBusinessStore().facts = {
      name: "Fjord Works",
      email: "",
      phone: "",
      version: "",
      site: "billing.fjord.example",
      time_zone: "",
      brand: null,
      portal: firstStart,
      notice: "",
      can_pay: false,
    };
  };

  it("lists a lost dispute whose money came back in Refunds alone, marked Reversed in green, with the day", async () => {
    named();
    await opened({
      status: "succeeded",
      refundable: 97850,
      refundable_fee: 2850,
      refunds: [lostThenBack()],
      trail: [
        ended("payments.dispute_reversed", { amount: 97850, fee: 2850, dispute: "du_1", settled: true }),
        paidOnlineEntry(),
      ],
    });
    expect(wrapper!.find(".alert-danger").exists()).toBe(false);
    expect(wrapper!.find(".alert-secondary").exists()).toBe(false);
    expect(lines()).toEqual(["Toward invoices$950.00", "Card processing fee, 3%$28.50", "Fjord Works keeps$978.50"]);
    const li = card("Refunds").get("li");
    expect(li.findAll(".bc-refund-line > div").map((d) => d.text())).toEqual([
      "$978.50",
      "Dec 4, 2026 · to Visa ••4242 · by Stripe · Dispute lost",
      "Reversed Dec 6, 2026: the money came back",
    ]);
    const badge = li.get(".bc-badge");
    expect([badge.text(), badge.attributes("data-tone")]).toEqual(["Reversed", "ok"]);
    expect(said(card("Refunds").get("p"))).toBe("$978.50 can still be refunded.");
  });

  it("says what stands given back of a payment whose lost dispute came back, and nothing of the loss", async () => {
    named();
    await opened({
      status: "part_refunded",
      refundable: 97850 - 40500,
      refundable_fee: 2850,
      refunds: [lostThenBack(), gaveBack(40500, 8, { reason: "customer_asked", refunded_by: "Sam Ortiz" })],
    });
    expect(wrapper!.get(".alert-secondary").text()).toBe(
      "$405.00 refunded on December 8, 2026: Customer asked. The card fee was kept.",
    );
    expect(lines().slice(2)).toEqual(["Refunded, Dec 8−$405.00", "Fjord Works keeps$573.50"]);
    expect(
      card("Refunds")
        .findAll(".bc-badge")
        .map((b) => b.text()),
    ).toEqual(["Reversed", "Refunded"]);
    expect(card("Refunds").findAll("[data-test=refund-reversed]")).toHaveLength(1);
  });

  it("says in the trail how else a dispute ended, each in its colour", async () => {
    await opened({
      status: "succeeded",
      refundable: 97850,
      refundable_fee: 2850,
      trail: [
        ended("payments.dispute_currency", { amount: 91500, currency: "EUR", paid_in: "USD", dispute: "du_4" }),
        ended("payments.dispute_over", { amount: 99850, left: 97850, over: 2000, dispute: "du_3" }),
        ended("payments.dispute_reversed", { amount: 97850, fee: 2850, dispute: "du_2", settled: false }),
        ended("payments.dispute_reversed", { amount: 97850, fee: 2850, dispute: "du_1", settled: true }),
        ended("payments.inquiry_closed", { dispute: "du_0", now: "succeeded" }),
        paidOnlineEntry(),
      ],
    });
    expect(trail()).toEqual([
      "Stripe said the dispute was lost for €915.00, in another currency than the payment's, so nothing was taken " +
        "off it | Today, 10:00 AM",
      "Stripe said the dispute was lost for $998.50, more than was left of the payment, and $978.50 was recorded " +
        "lost. Stripe usually gives back what was refunded before: check the dispute there | Today, 10:00 AM",
      "Stripe said the lost dispute was reversed, and $978.50 came back: its invoices changed since, so record it " +
        "by hand | Today, 10:00 AM",
      "Stripe said the lost dispute was reversed, and $978.50 came back | Today, 10:00 AM",
      "Stripe said the inquiry closed with no dispute | Today, 10:00 AM",
      "Dana Whitlock paid INV-2026-0407 with Visa ••4242 in the portal | Dec 1, 6:01 AM",
    ]);
    expect(wrapper!.findAll(".bc-tl li").map((li) => li.classes())).toEqual([
      ["danger"],
      ["danger"],
      ["warn"],
      ["ok"],
      ["ok"],
      ["accent"],
    ]);
  });
});

describe("a bank payment", () => {
  const BANK = "/admin/payments/PAY-2026-0412";
  const opened = (more: Partial<Payment> = {}) =>
    open("/payments/PAY-2026-0412", { [`GET ${BANK}`]: clearingBank(more) });
  const said = (w: { text(): string }): string => w.text().replace(/\s+/g, " ").trim();
  const headings = () => wrapper!.findAll(".card-header h2").map((h) => h.text());
  // The trail's entry for the bank's answer, written down in the provider's name on December 7.
  const answered = (action: string, details: Record<string, unknown> = {}): TrailEntry => ({
    occurred_at: at(9, 0, 7),
    actor_kind: "system",
    actor_name: "Stripe",
    action,
    details: { number: "PAY-2026-0412", amount: 65000, currency: "USD", method: "bank_account", ...details },
  });
  beforeEach(() => {
    useBusinessStore().facts = {
      name: "Fjord Works",
      email: "",
      phone: "",
      version: "",
      site: "billing.fjord.example",
      time_zone: "",
      brand: null,
      portal: firstStart,
      notice: "",
      can_pay: false,
    };
    useAdminSessionStore().me = refunder;
  });
  afterEach(() => {
    useAdminSessionStore().me = null;
  });

  it("is clearing, as the drawing's Bank, clearing has it", async () => {
    await opened();
    expect(wrapper!.get("h1").text()).toBe("PAY-2026-0412Pending");
    expect(wrapper!.get("h1 .bc-badge").attributes("data-status")).toBe("pending");
    expect(wrapper!.get(".bc-sub").text()).toBe("Osprey Charter Services · December 4, 2026 · Paid online");
    // Over the page: how long clearing takes, the day it should clear about, the invoice that shows it as clearing,
    // and who is emailed if the bank returns it.
    const alert = wrapper!.get(".alert-info");
    expect(alert.attributes("role")).toBe("status");
    expect(alert.find(".bi-hourglass-split").exists()).toBe(true);
    expect(alert.get("b").text()).toBe("Clearing.");
    expect(said(alert)).toBe(
      "Clearing. A bank payment takes about four business days; this one should clear about December 10, 2026. " +
        "INV-2026-0431 shows it as clearing. If the bank returns it, the invoice is due again and Rosa Delgado is emailed.",
    );
    expect(alert.findAll(".text-nowrap").map((s) => s.text())).toEqual(["INV-2026-0431"]);
    expect(wrapper!.find(".alert-danger").exists()).toBe(false);
    // The money: the bank it is coming from, no fee, and what the business gets once it clears.
    expect(money().get(".bc-label").text()).toBe("Coming from Ledyard Bank ••3307");
    expect(money().get(".bc-figure").text()).toBe("$650.00");
    expect(lines()).toEqual([
      "Toward invoices$650.00",
      "Processing feeNone on bank payments",
      "Fjord Works gets, once cleared$650.00",
    ]);
    expect(
      card("What it paid")
        .findAll("th")
        .map((th) => th.text()),
    ).toEqual(["Invoice", "For", "Applied"]);
    expect(said(card("Refunds").get("p"))).toBe("A payment can be refunded once it has cleared.");
    // No receipt and no refund until it clears.
    expect(buttons()).toEqual([]);
    expect(details()).toEqual([
      ["Customer", "Osprey Charter Services"],
      ["Method", "Ledyard Bank ••3307"],
      ["When", "Dec 4, 2026, 4:38 PM"],
      ["How", "Paid online"],
      ["Stripe", "pi_3Qe7bk0412"],
      ["Receipt", "Sent when it clears"],
    ]);
    // Its trail: the day it should clear about, then who was emailed that it started, what Stripe said, and who paid
    // which invoice from which bank, as the drawing has it.
    expect(trail()).toEqual([
      "Expected to clear | Dec 10",
      "Emailed Rosa Delgado: received, pending until the bank clears it | Dec 4, 4:40 PM",
      "Stripe: payment_intent.processing | Dec 4, 4:39 PM",
      "Rosa Delgado paid INV-2026-0431 from Ledyard Bank ••3307 in the portal | Dec 4, 4:38 PM",
    ]);
    expect(wrapper!.findAll(".bc-tl li").map((li) => li.classes())).toEqual([["accent"], [], [], ["accent"]]);
  });

  it("names the invoices it is clearing towards as a sentence does, and the customer when no contact is named", async () => {
    await opened({
      paid: [
        {
          number: "INV-2026-0431",
          title: "Charter fuel, November",
          amount: 40000,
          from_credit: false,
          applied_on: "",
          applied_by: "",
          run_sent: null,
        },
        {
          number: "INV-2026-0432",
          title: "Charter fuel, December",
          amount: 25000,
          from_credit: false,
          applied_on: "",
          applied_by: "",
          run_sent: null,
        },
      ],
      contact: "",
      trail: [bankStartedEntry([])],
      events: [],
      bank_emails: [],
      autopay_since: null,
      saved: null,
      fields: [],
    });
    expect(said(wrapper!.get(".alert-info"))).toMatch(
      /INV-2026-0431 and INV-2026-0432 show it as clearing\. If the bank returns it, the invoices are due again and the customer is emailed\.$/,
    );
    // An entry that wrote down no invoice says what was paid.
    expect(trail()[1]).toBe("Rosa Delgado paid $650.00 from Ledyard Bank ••3307 in the portal | Dec 4, 4:38 PM");
  });

  it("says in its trail that one started from an invoice's emailed link was paid from it", async () => {
    const fromLink = (invoices?: unknown): TrailEntry => {
      const e = bankStartedEntry(invoices);
      return { ...e, details: { ...e.details, through: "link" } };
    };
    await opened({ trail: [fromLink()] });
    expect(trail()).toContain(
      "Rosa Delgado paid INV-2026-0431 from Ledyard Bank ••3307, from the emailed link | Dec 4, 4:38 PM",
    );
    wrapper!.unmount();
    await opened({ paid: [], trail: [fromLink([])] });
    expect(trail()).toContain(
      "Rosa Delgado paid $650.00 from Ledyard Bank ••3307, from the emailed link | Dec 4, 4:38 PM",
    );
  });

  it("says only how long clearing takes while it is clearing towards no invoice", async () => {
    await opened({ paid: [] });
    expect(said(wrapper!.get(".alert-info"))).toBe(
      "Clearing. A bank payment takes about four business days; this one should clear about December 10, 2026.",
    );
  });

  it("is returned by the bank, said as a failed try is drawn", async () => {
    const why = "The bank account has insufficient funds to cover this payment.";
    await opened({
      status: "failed",
      clears_on: "",
      failure: why,
      trail: [answered("payments.returned", { code: "insufficient_funds", reason: why }), bankStartedEntry()],
      events: [],
      bank_emails: [bankEmail("bank_started", at(16, 40, 4)), bankEmail("bank_returned", at(9, 1, 7))],
      autopay_since: null,
      saved: null,
      fields: [],
    });
    expect(wrapper!.get("h1").text()).toBe("PAY-2026-0412Failed");
    expect(wrapper!.find(".alert-info").exists()).toBe(false);
    const alert = wrapper!.get(".alert-danger");
    expect(alert.attributes("role")).toBe("note");
    expect(alert.find(".bi-exclamation-octagon-fill").exists()).toBe(true);
    expect(alert.get("b").text()).toBe("Returned.");
    expect(said(alert)).toBe(
      "Returned. The bank said: The bank account has insufficient funds to cover this payment. INV-2026-0431 is due " +
        "again, and Rosa Delgado was emailed.",
    );
    // The money: tried on the bank, and moving nothing; what it was for; and nothing to refund.
    expect(money().get(".bc-label").text()).toBe("Tried on Ledyard Bank ••3307");
    expect(lines()).toEqual(["Toward invoices$650.00", "Processing feeNone on bank payments", "Moved$0.00"]);
    expect(
      card("What it was for")
        .findAll("th")
        .map((th) => th.text()),
    ).toEqual(["Invoice", "For", "Tried"]);
    expect(headings()).toEqual(["The money", "What it was for", "Details", "Its trail"]);
    expect(buttons()).toEqual([]);
    expect(details().at(-1)).toEqual(["Receipt", "No receipt: nothing was paid"]);
    // Its trail: the bank's answer, and why, in red, with no day to expect it any more, and who was told of it and of
    // the start; the emails are no receipt.
    expect(trail()).toEqual([
      "Emailed Rosa Delgado: the bank returned the payment | Yesterday, 9:01 AM",
      "The bank returned it: The bank account has insufficient funds to cover this payment | Yesterday, 9:00 AM",
      "Emailed Rosa Delgado: received, pending until the bank clears it | Dec 4, 4:40 PM",
      "Rosa Delgado paid INV-2026-0431 from Ledyard Bank ••3307 in the portal | Dec 4, 4:38 PM",
    ]);
    expect(wrapper!.findAll(".bc-tl li").map((li) => li.classes())).toEqual([[], ["danger"], [], ["accent"]]);
  });

  it("says the bank gave no reason when it gave none, and names the invoices due again", async () => {
    await opened({
      status: "failed",
      clears_on: "",
      paid: [
        {
          number: "INV-2026-0431",
          title: "Charter fuel, November",
          amount: 40000,
          from_credit: false,
          applied_on: "",
          applied_by: "",
          run_sent: null,
        },
        {
          number: "INV-2026-0432",
          title: "Charter fuel, December",
          amount: 25000,
          from_credit: false,
          applied_on: "",
          applied_by: "",
          run_sent: null,
        },
      ],
      trail: [answered("payments.returned")],
      events: [],
      // The email that says so waits to go, and joins the trail once it has gone.
      bank_emails: [bankEmail("bank_returned", null)],
      autopay_since: null,
      saved: null,
      fields: [],
    });
    expect(said(wrapper!.get(".alert-danger"))).toBe(
      "Returned. The bank gave no reason. INV-2026-0431 and INV-2026-0432 are due again, and Rosa Delgado was emailed.",
    );
    expect(trail()).toEqual(["The bank returned it | Yesterday, 9:00 AM"]);
  });

  it("says the day it cleared, the bank it was paid from, and that the bank confirmed it", async () => {
    await opened({
      status: "succeeded",
      clears_on: "",
      cleared_on: "2026-12-07",
      refundable: 65000,
      trail: [answered("payments.cleared"), bankStartedEntry()],
      events: [],
    });
    expect(wrapper!.find(".alert").exists()).toBe(false);
    expect(money().get(".bc-label").text()).toBe("Paid from Ledyard Bank ••3307");
    expect(lines()).toEqual([
      "Toward invoices$650.00",
      "Processing feeNone on bank payments",
      "Fjord Works keeps$650.00",
    ]);
    expect(details()).toEqual([
      ["Customer", "Osprey Charter Services"],
      ["Method", "Ledyard Bank ••3307"],
      ["When", "Dec 4, 2026, 4:38 PM"],
      ["Cleared", "Dec 7, 2026"],
      ["How", "Paid online"],
      ["Stripe", "pi_3Qe7bk0412"],
      ["Receipt", "RCT-2026-0412"],
    ]);
    expect(buttons()).toEqual(["Receipt", "Refund"]);
    expect(said(card("Refunds").get("p"))).toBe(
      "Nothing refunded. Refund all or part; Stripe keeps its own fee either way.",
    );
    expect(trail()).toEqual([
      "Cleared: the bank confirmed it | Yesterday, 9:00 AM",
      "Emailed Rosa Delgado: received, pending until the bank clears it | Dec 4, 4:40 PM",
      "Rosa Delgado paid INV-2026-0431 from Ledyard Bank ••3307 in the portal | Dec 4, 4:38 PM",
    ]);
    expect(wrapper!.get(".bc-tl li").classes()).toEqual(["ok"]);
  });

  it("says in one line whom the email that it started went to, by name or address, once the last of them went", async () => {
    await opened({
      bank_emails: [
        bankEmail("bank_started", at(16, 40, 4)),
        { ...bankEmail("bank_started", at(16, 41, 4)), name: "", to: "ap@ospreycharter.example" },
        { ...bankEmail("bank_started", at(16, 39, 4)), name: "", to: "books@ospreycharter.example" },
        // One that failed, or waits to go, told nobody.
        { ...bankEmail("bank_started", null), status: "failed", to: "old@ospreycharter.example" },
        bankEmail("bank_started", null),
      ],
      autopay_since: null,
      saved: null,
      fields: [],
    });
    expect(trail().filter((line) => line.startsWith("Emailed"))).toEqual([
      "Emailed Rosa Delgado and 2 others: received, pending until the bank clears it | Dec 4, 4:41 PM",
    ]);
  });

  it("says the email that the bank returned it above the one that it started when both went at once", async () => {
    await opened({
      status: "failed",
      clears_on: "",
      trail: [answered("payments.returned"), bankStartedEntry()],
      events: [],
      bank_emails: [bankEmail("bank_started", at(9, 1, 7)), bankEmail("bank_returned", at(9, 1, 7))],
      autopay_since: null,
      saved: null,
      fields: [],
    });
    expect(trail().slice(0, 2)).toEqual([
      "Emailed Rosa Delgado: the bank returned the payment | Yesterday, 9:01 AM",
      "Emailed Rosa Delgado: received, pending until the bank clears it | Yesterday, 9:01 AM",
    ]);
  });

  it("says what is gained once it clears without the business's name while its name is not known", async () => {
    useBusinessStore().facts = null;
    await opened();
    expect(lines().at(-1)).toBe("Once cleared$650.00");
  });
});
