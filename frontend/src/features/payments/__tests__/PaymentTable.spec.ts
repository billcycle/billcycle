// SPDX-License-Identifier: Apache-2.0
import { flushPromises, mount, type VueWrapper } from "@vue/test-utils";
import { afterEach, beforeEach, describe, expect, it, vi } from "vitest";
import { createMemoryHistory, createRouter, type Router } from "vue-router";

import type { Listed } from "@/features/payments/api";
import PaymentTable from "@/features/payments/components/PaymentTable.vue";

import { listedCheck, listedClearing, listedOnline, listedReturned, listedTransfer } from "./payments";

// The days are said as this year's, which leaves the year out, on the tests' today.
beforeEach(() => vi.setSystemTime(new Date(2026, 11, 8, 12, 0)));
let wrapper: VueWrapper | null = null;
afterEach(() => {
  wrapper?.unmount();
  wrapper = null;
  vi.useRealTimers();
});

const Blank = { template: "<p>page</p>" };
async function open(
  payments: Listed[],
  empty = "Nothing here matches. Try other filters.",
  withCustomer = true,
): Promise<Router> {
  const router = createRouter({
    history: createMemoryHistory(),
    routes: [
      { path: "/payments", name: "admin-payments", component: Blank },
      { path: "/payments/:number", name: "admin-payment", component: Blank },
    ],
  });
  await router.push("/payments");
  wrapper = mount(PaymentTable, { props: { payments, empty, withCustomer }, global: { plugins: [router] } });
  await flushPromises();
  return router;
}

const cells = (row: number) =>
  wrapper!
    .findAll("tbody tr")
    [row]!.findAll("td")
    .map((td) => td.text());

describe("a list of payments", () => {
  it("says each one's number and who recorded it, who it came from, the day, how it came, what it paid, its fee and where it stands", async () => {
    await open([listedCheck, listedTransfer]);
    expect(wrapper!.findAll("th").map((th) => th.text())).toEqual([
      "Payment",
      "Customer",
      "Date",
      "Method",
      "Amount",
      "Fee",
      "Status",
    ]);
    // Under the number, who recorded it, or on a phone, where the Customer column is hidden, whom it came from.
    expect(cells(0)).toEqual([
      "PAY-2026-0414Recorded by Sam OrtizKestrel Law",
      "KLKestrel Law",
      "Dec 6",
      "Check 3134",
      "$1,156.25",
      "—",
      "Succeeded",
    ]);
    // A payment of another year says its year, and one in another currency is written in it.
    expect(cells(1)).toEqual([
      "PAY-2025-0098Recorded by Lee ChenHarbor & Pine Dental",
      "HPHarbor & Pine Dental",
      "Dec 30, 2025",
      "Bank transfer",
      "CA$300.00",
      "—",
      "Succeeded",
    ]);
    // The number is the link to the payment, for the keyboard.
    expect(wrapper!.findAll("tbody a").map((a) => a.attributes("href"))).toEqual([
      "/payments/PAY-2026-0414",
      "/payments/PAY-2025-0098",
    ]);
    // No fee is a muted dash rather than nothing at all.
    expect(wrapper!.findAll("tbody tr")[0]!.findAll("td")[5]!.get("span").classes()).toContain("text-body-secondary");
    expect(wrapper!.findAll("tbody .bc-badge").map((b) => b.attributes("data-tone"))).toEqual(["ok", "ok"]);
  });

  it("says a payment was paid online, and names it by its card, its mark beside it", async () => {
    await open([listedOnline]);
    expect(cells(0)).toEqual([
      "PAY-2026-0398Paid onlineHarbor & Pine Dental",
      "HPHarbor & Pine Dental",
      "Dec 1",
      "VISAVisa ••4242",
      "$950.00",
      "$28.50",
      "Succeeded",
    ]);
    wrapper!.unmount();
    await open([listedOnline], "", false);
    expect(cells(0)[0]).toBe("PAY-2026-0398Dec 1 · Paid online");
  });

  it("says who charged a payment to the customer's saved card", async () => {
    await open([{ ...listedOnline, recorded_by: "Sam Ortiz" }]);
    expect(cells(0)[0]).toBe("PAY-2026-0398Charged by Sam OrtizHarbor & Pine Dental");
  });

  it("says autopay charged a payment, by itself or when staff tried it now, as the drawing does", async () => {
    await open([
      { ...listedOnline, autopay: true },
      { ...listedOnline, number: "PAY-2026-0399", autopay: true, recorded_by: "Sam Ortiz" },
    ]);
    expect([cells(0)[0], cells(1)[0]]).toEqual([
      "PAY-2026-0398AutopayHarbor & Pine Dental",
      "PAY-2026-0399AutopayHarbor & Pine Dental",
    ]);
  });

  it("names a bank payment by its bank, and says under its status when it should clear, or in red why it came back", async () => {
    await open([listedClearing, listedReturned]);
    expect(cells(0)).toEqual([
      "PAY-2026-0412Paid onlineOsprey Charter Services",
      "OCOsprey Charter Services",
      "Dec 4",
      "Ledyard Bank ••3307",
      "$650.00",
      "—",
      "PendingClears about Dec 10",
    ]);
    expect(cells(1)[6]).toBe("FailedThe bank account has insufficient funds to cover this payment.");
    const subs = wrapper!.findAll("tbody td:nth-child(7) .bc-cell-sub");
    expect(subs.map((s) => s.classes().includes("text-danger"))).toEqual([false, true]);
    // A payment of another year is cleared about a day of that year, which says its year.
    wrapper!.unmount();
    await open([{ ...listedClearing, received_on: "2026-12-30", clears_on: "2027-01-05" }]);
    expect(cells(0)[6]).toBe("PendingClears about Jan 5, 2027");
  });

  it("says a processing fee in the payment's currency, and badges each status as it stands", async () => {
    await open([
      { ...listedCheck, number: "PAY-2026-0420", status: "pending", fee: 350 },
      { ...listedCheck, number: "PAY-2026-0421", status: "failed" },
      { ...listedCheck, number: "PAY-2026-0422", status: "refunded" },
      { ...listedCheck, number: "PAY-2026-0423", status: "part_refunded" },
    ]);
    expect(cells(0)[5]).toBe("$3.50");
    expect(wrapper!.findAll("tbody tr")[0]!.findAll("td")[5]!.find("span").exists()).toBe(false);
    expect(wrapper!.findAll("tbody .bc-badge").map((b) => b.text())).toEqual([
      "Pending",
      "Failed",
      "Refunded",
      "Part refunded",
    ]);
    // Pending in the kit's own stamp, failed in red, and a refund muted.
    expect(
      wrapper!.findAll("tbody .bc-badge").map((b) => [b.attributes("data-status"), b.attributes("data-tone")]),
    ).toEqual([
      ["pending", undefined],
      [undefined, "danger"],
      [undefined, undefined],
      [undefined, undefined],
    ]);
  });

  it("opens a payment's page from anywhere on its row, and leaves a click on its number to the link", async () => {
    const router = await open([listedCheck, listedTransfer]);
    const push = vi.spyOn(router, "push");
    await wrapper!.findAll("tbody tr")[1]!.findAll("td")[3]!.trigger("click");
    await flushPromises();
    expect(router.currentRoute.value.fullPath).toBe("/payments/PAY-2025-0098");
    expect(push).toHaveBeenCalledTimes(1);
    // The link opens it itself, once, rather than the row opening it again.
    push.mockClear();
    await wrapper!.findAll("tbody a")[0]!.trigger("click");
    await flushPromises();
    expect(router.currentRoute.value.fullPath).toBe("/payments/PAY-2026-0414");
    expect(push).toHaveBeenCalledTimes(1);
  });

  it("links a customer's own payments' receipts, once each one's money has come in, and leaves a click on one to the link", async () => {
    const router = await open(
      [
        listedCheck,
        { ...listedCheck, number: "PAY-2026-0420", receipt: "RCT-2026-0420", status: "pending" },
        { ...listedCheck, number: "PAY-2026-0421", receipt: "RCT-2026-0421", status: "failed" },
        { ...listedCheck, number: "PAY-2026-0423", receipt: "RCT-2026-0423", status: "part_refunded" },
      ],
      "No payments yet",
      false,
    );
    const last = wrapper!.findAll("th").at(-1)!;
    expect([last.text(), last.classes()]).toEqual(["Receipt", ["d-none", "d-md-table-cell"]]);
    expect(last.get("span").classes()).toEqual(["visually-hidden"]);
    const receipts = wrapper!.findAll("tbody tr").map((tr) => tr.findAll("td").at(-1)!.find("a"));
    expect(receipts.map((a) => (a.exists() ? a.text() : null))).toEqual([
      "Receipt RCT-2026-0414",
      null,
      null,
      "Receipt RCT-2026-0423",
    ]);
    expect(receipts[0]!.attributes()).toMatchObject({
      href: "/api/v1/admin/payments/PAY-2026-0414/receipt",
      target: "_blank",
      rel: "noopener",
    });
    const push = vi.spyOn(router, "push");
    await receipts[0]!.trigger("click");
    expect(push).not.toHaveBeenCalled();
  });

  it("says what it is empty of across the whole row when it has no payments", async () => {
    await open([], "No payments this year.");
    expect(wrapper!.findAll("tbody tr")).toHaveLength(1);
    expect(wrapper!.get("tbody td").text()).toBe("No payments this year.");
    expect(wrapper!.get("tbody td").attributes("colspan")).toBe("7");
    // A customer's own list has their receipts in place of their name.
    wrapper!.unmount();
    await open([], "No payments yet", false);
    expect(wrapper!.get("tbody td").attributes("colspan")).toBe("7");
  });
});
