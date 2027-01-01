// SPDX-License-Identifier: Apache-2.0
import { flushPromises, mount, type VueWrapper } from "@vue/test-utils";
import { afterEach, beforeEach, describe, expect, it, vi } from "vitest";
import { createMemoryHistory, createRouter, type Router } from "vue-router";

import { sam } from "@/__tests__/staff";
import type { PaymentEvent } from "@/features/payment-events/api";
import EventTable from "@/features/payment-events/components/EventTable.vue";
import { useAdminSessionStore } from "@/stores/adminSession";

import { at, disputed, event, NOW } from "./events";

beforeEach(() => vi.setSystemTime(NOW));
let wrapper: VueWrapper | null = null;
let router: Router;
afterEach(() => {
  wrapper?.unmount();
  wrapper = null;
  vi.useRealTimers();
});

const Blank = { template: "<p>page</p>" };
async function open(events: PaymentEvent[], busy = "") {
  useAdminSessionStore().me = { ...sam, permissions: [...sam.permissions, "records.read", "records.resend"] };
  router = createRouter({
    history: createMemoryHistory(),
    routes: [{ path: "/payment-events/:event?", name: "admin-payment-events", component: Blank }],
  });
  await router.push("/payment-events?status=failed");
  wrapper = mount(EventTable, { props: { events, empty: "No events match.", busy }, global: { plugins: [router] } });
  await flushPromises();
  return wrapper;
}

// statusOf is what the status cell of row says under its badge.
const statusOf = (w: VueWrapper, row: number) =>
  w.findAll("tbody tr")[row]!.findAll("td")[4]!.find(".bc-cell-sub").text();

describe("A list of payment events", () => {
  it("says when an event was replayed, or that it was marked handled", async () => {
    const w = await open([
      event("evt_a", { replayed_at: at(7, 16, 58) }),
      event("evt_b", { replayed_at: at(6, 10, 0) }),
      event("evt_c", { replayed_at: at(2, 10, 0) }),
      event("evt_d", { status: "failed", handled: true, replayed_at: at(6, 10, 0) }),
    ]);
    expect([0, 1, 2, 3].map((row) => statusOf(w, row))).toEqual([
      "Replayed today",
      "Replayed yesterday",
      "Replayed Dec 2",
      "Marked handled",
    ]);
  });

  it("names a provider these words do not know, and says an event of a name they do not know as it is", async () => {
    const w = await open([event("evt_x", { provider: "acme", type: "acme.thing", status: "ignored" })]);
    const cells = w.findAll("tbody td");
    expect(cells[1]!.text()).toBe("acme");
    expect(cells[1]!.find(".bi-plug").exists()).toBe(true);
    expect(cells[2]!.get(".bc-cell-sub").text()).toBe("not used by BillCycle · acme · Today, 9:11 AM");
  });

  it("says PayPal's events in plain words, from PayPal or its stand-in, each with its own mark", async () => {
    const paypal = { card_brand: "", last4: "", payment: null };
    const w = await open([
      event("WH-58D329510W468432D-8HN650336L201105X", {
        ...paypal,
        provider: "paypal",
        type: "PAYMENT.CAPTURE.COMPLETED",
      }),
      event("WH-dev-2", { ...paypal, provider: "dev_paypal", type: "PAYMENT.CAPTURE.DENIED", status: "processed" }),
      event("WH-dev-3", { ...paypal, provider: "dev_paypal", type: "PAYMENT.CAPTURE.REFUNDED", status: "processed" }),
      event("WH-dev-4", { ...paypal, provider: "dev_paypal", type: "CUSTOMER.DISPUTE.CREATED", status: "processed" }),
      event("WH-dev-5", { ...paypal, provider: "dev_paypal", type: "CUSTOMER.DISPUTE.UPDATED", status: "processed" }),
      event("WH-dev-6", { ...paypal, provider: "dev_paypal", type: "CUSTOMER.DISPUTE.RESOLVED", status: "processed" }),
    ]);
    const rows = w.findAll("tbody tr").map((tr) => tr.findAll("td"));
    expect(rows.map((cells) => cells[1]!.text())).toEqual([
      "PayPal",
      "PayPal stand-in",
      "PayPal stand-in",
      "PayPal stand-in",
      "PayPal stand-in",
      "PayPal stand-in",
    ]);
    expect(rows[0]![1]!.find(".bi-paypal").exists()).toBe(true);
    expect(rows[1]![1]!.find(".bi-tools").exists()).toBe(true);
    expect(rows.map((cells) => cells[2]!.get(".bc-cell-sub").text())).toEqual([
      "A PayPal payment went through · PayPal · Today, 9:11 AM",
      "A PayPal payment was declined · PayPal stand-in · Today, 9:11 AM",
      "A PayPal refund went through · PayPal stand-in · Today, 9:11 AM",
      "A customer disputed a PayPal payment · PayPal stand-in · Today, 9:11 AM",
      "A PayPal dispute was updated · PayPal stand-in · Today, 9:11 AM",
      "A PayPal dispute was resolved · PayPal stand-in · Today, 9:11 AM",
    ]);
    // What it is about is the customer, PayPal and the money, as PayPal names no card.
    expect(rows.map((cells) => cells[3]!.text())).toEqual(Array(6).fill("Kestrel Law · PayPal · $220.00"));
  });

  it("says a charge Stripe changed in plain words, as it does once it knows its fee", async () => {
    const w = await open([event("evt_fee", { type: "charge.updated", kind: "charge_changed", status: "processed" })]);
    const cells = w.findAll("tbody td");
    expect(cells[2]!.get(".bc-cell-sub").text()).toBe(
      "A charge was updated, as with the fee Stripe kept · Stripe · Today, 9:11 AM",
    );
    expect(cells[3]!.text()).toBe("Kestrel Law · Visa ••4242");
  });

  it("says a dispute Stripe decided, and the money a dispute took coming back, in plain words, about the customer and the money", async () => {
    const w = await open([
      event("evt_decided", { type: "charge.dispute.closed", kind: "dispute_closed", status: "processed" }),
      event("evt_back", { type: "charge.dispute.funds_reinstated", kind: "dispute_closed", status: "processed" }),
    ]);
    const rows = w.findAll("tbody tr").map((tr) => tr.findAll("td"));
    expect(rows.map((cells) => cells[2]!.get(".bc-cell-sub").text())).toEqual([
      "A dispute was decided · Stripe · Today, 9:11 AM",
      "Money a dispute took came back · Stripe · Today, 9:11 AM",
    ]);
    expect(rows.map((cells) => cells[3]!.text())).toEqual(["Kestrel Law · $220.00", "Kestrel Law · $220.00"]);
  });

  it("says PayPal's events of a PayPal account saved or removed, about the customer and the account's address", async () => {
    const vault = {
      card_brand: "",
      last4: "",
      payment: null,
      amount: 0,
      currency: "",
      payer_email: "stay@blueheroninn.example",
      customer: { slug: "blue-heron-inn", name: "Blue Heron Inn" },
    };
    const saved = { ...vault, type: "VAULT.PAYMENT-TOKEN.CREATED", kind: "method_saved" as const };
    const w = await open([
      event("WH-1", { ...saved, provider: "paypal" }),
      event("WH-2", { ...vault, provider: "dev_paypal", type: "VAULT.PAYMENT-TOKEN.DELETED", kind: "method_removed" }),
      // One the customer saved for autopay to charge says so, as drawn.
      event("WH-3", { ...saved, provider: "paypal", for_autopay: true }),
    ]);
    const rows = w.findAll("tbody tr").map((tr) => tr.findAll("td"));
    expect(rows.map((cells) => cells[2]!.get(".bc-cell-sub").text())).toEqual([
      "A PayPal account was saved · PayPal · Today, 9:11 AM",
      "A saved PayPal account was removed · PayPal stand-in · Today, 9:11 AM",
      "A PayPal account was saved for autopay · PayPal · Today, 9:11 AM",
    ]);
    expect(rows.map((cells) => cells[3]!.text())).toEqual([
      "Blue Heron Inn · PayPal · stay@blueheroninn.example",
      "Blue Heron Inn · PayPal · stay@blueheroninn.example",
      "Blue Heron Inn · PayPal · stay@blueheroninn.example",
    ]);
  });

  it("opens an event from anywhere on its row, keeping the list's tab, but not from its Replay", async () => {
    const w = await open([disputed]);
    await w.get("tbody button").trigger("click");
    await flushPromises();
    expect(w.emitted("replay")).toEqual([[disputed]]);
    expect(router.currentRoute.value.fullPath).toBe("/payment-events?status=failed");
    await w.findAll("tbody td")[3]!.trigger("click");
    await flushPromises();
    expect(router.currentRoute.value.fullPath).toBe("/payment-events/evt_1QdXr2Ke8bT4Lw2e?status=failed");
  });

  it("waits on the event being replayed", async () => {
    const w = await open([disputed, event("evt_other", { status: "failed", replayable: true })], disputed.event);
    expect(w.findAll("tbody button").map((b) => b.attributes("disabled"))).toEqual(["", undefined]);
  });

  it("says why there are none", async () => {
    const w = await open([]);
    const cell = w.get("tbody td");
    expect(cell.text()).toBe("No events match.");
    expect(cell.attributes("colspan")).toBe("5");
  });
});
