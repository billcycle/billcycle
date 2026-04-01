// SPDX-License-Identifier: Apache-2.0
import { flushPromises, mount, type VueWrapper } from "@vue/test-utils";
import { afterEach, beforeEach, describe, expect, it, vi } from "vitest";

import { answer, type Answers } from "@/__tests__/answer";
import { dana } from "@/__tests__/portal";
import { json } from "@/__tests__/staff";
import type { Paying, TheirPayment } from "@/features/portal-payments/api";
import PortalPaymentsView from "@/features/portal-payments/PortalPaymentsView.vue";
import { useBusinessStore } from "@/stores/business";
import { usePortalSessionStore } from "@/stores/portalSession";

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
  payments: [check, transfer, online],
};

// open shows Payments for Dana, the server answering as answers say and the page read as paying is, from a business
// called business.
async function open(paying: Paying = harbor, answers: Answers = {}, business = "Fjord Works"): Promise<VueWrapper> {
  useBusinessStore().facts = { name: business, email: "billing@fjord.example", phone: "", version: "1.0.0" };
  usePortalSessionStore().me = dana;
  answer(fetchMock, { "GET /portal/payments": paying, ...answers });
  wrapper = mount(PortalPaymentsView);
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

  it("counts one payment as one", async () => {
    const w = await open({ ...harbor, this_year: 1 });
    expect(w.get(".bc-kpi .sub").text()).toBe("1 payment");
  });

  it("says nothing of who recorded a payment when the business has no name yet", async () => {
    const w = await open(harbor, {}, "");
    expect(w.findAll("tbody td:nth-child(3) .bc-cell-sub")).toHaveLength(0);
  });

  it("says a customer who has paid nothing yet will see their payments here", async () => {
    const w = await open({ paid_this_year: [{ currency: "USD", amount: 0 }], this_year: 0, payments: [] });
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
