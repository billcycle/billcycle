// SPDX-License-Identifier: Apache-2.0
import { DOMWrapper, flushPromises, mount, type VueWrapper } from "@vue/test-utils";
import { afterEach, beforeEach, describe, expect, it, vi } from "vitest";
import { createMemoryHistory, createRouter, type Router } from "vue-router";

import { answer, asked, type Answers } from "@/__tests__/answer";
import { json, sam } from "@/__tests__/staff";
import { app } from "@/content/app";
import type { ReceiptEmail } from "@/features/payments/api";
import PaymentView from "@/features/payments/PaymentView.vue";
import { useAdminSessionStore } from "@/stores/adminSession";
import { useBusinessStore } from "@/stores/business";
import { useTitleStore } from "@/stores/title";

import { at, payment, recordedEntry } from "./payments";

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
      { path: "/:pathMatch(.*)*", name: "admin-not-found", component: { template: "<p>Page not found</p>" } },
    ],
  });
  await router.push(at);
  wrapper = mount({ template: "<RouterView />" }, { global: { plugins: [router] } });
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
    useBusinessStore().facts = { name: "Fjord Works", email: "", phone: "", version: "" };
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
    expect(card("Refunds").text()).toBe("RefundsA check, a transfer or cash is given back outside BillCycle.");
    // The check's number is named by how it came, so it has no row of its own.
    expect(details()).toEqual([
      ["Customer", "Kestrel Law"],
      ["Method", "Check 3134"],
      ["When", "Dec 6, 2026"],
      ["How", "Recorded by Sam Ortiz"],
      ["Receipt", "RCT-2026-0414"],
    ]);
    expect(card("Details").get("dd a").attributes("href")).toBe("/customers/kestrel-law");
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

  it.each(["pending", "failed"] as const)(
    "offers no receipt for a payment %s, whose money has not come in",
    async (status) => {
      await open("/payments/PAY-2026-0414", { [`GET ${PAYMENT}`]: payment({ status }) });
      expect(wrapper!.find(".bc-acts").exists()).toBe(false);
      expect(details().map(([name]) => name)).toEqual(["Customer", "Method", "When", "How"]);
    },
  );

  it("leaves out of its trail an entry it has no words for yet, and lists three invoices as a sentence does", async () => {
    await open("/payments/PAY-2026-0414", {
      [`GET ${PAYMENT}`]: payment({
        trail: [
          {
            occurred_at: at(10, 0),
            actor_kind: "staff",
            actor_name: "Lee Chen",
            action: "payments.refunded",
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
      "Sam Ortiz recorded Check 3134 for | Today, 9:00 AM",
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
      [`GET ${PAYMENT}`]: () => json({ error: "The database is not answering.", code: "internal_error" }, 500),
    });
    expect(wrapper!.get(".alert-danger").text()).toBe("The database is not answering.");
    expect(wrapper!.find("h1").exists()).toBe(false);
    expect(useTitleStore().own).toBe("");
  });

  it("reads the payment the address names when it names another, written as it is", async () => {
    const router = await open("/payments/PAY-2026-0414", {
      "GET /admin/payments/PAY%202026%2F5": payment({ number: "PAY 2026/5", status: "pending" }),
    });
    await router.push({ name: "admin-payment", params: { number: "PAY 2026/5" } });
    await flushPromises();
    expect(asked(fetchMock).at(-1)).toBe("GET /admin/payments/PAY%202026%2F5");
    expect(wrapper!.get("h1").text()).toBe("PAY 2026/5Pending");
    expect(wrapper!.get("h1 .bc-badge").attributes("data-status")).toBe("pending");
    expect(useTitleStore().own).toBe("PAY 2026/5");
  });
});
