// SPDX-License-Identifier: Apache-2.0
import { flushPromises, mount, type VueWrapper } from "@vue/test-utils";
import { afterEach, beforeEach, describe, expect, it, vi } from "vitest";
import { createMemoryHistory, createRouter } from "vue-router";

import { sam } from "@/__tests__/staff";
import type { EventRecord as Detail } from "@/features/payment-events/api";
import EventRecord from "@/features/payment-events/components/EventRecord.vue";
import { useAdminSessionStore, type Staff } from "@/stores/adminSession";

import { at, declined, detail, disputedRecord, event, ignored, NOW, STILL_CLEARING } from "./events";

beforeEach(() => vi.setSystemTime(NOW));
let wrapper: VueWrapper | null = null;
afterEach(() => {
  wrapper?.unmount();
  wrapper = null;
  vi.useRealTimers();
});

const admin: Staff = { ...sam, permissions: [...sam.permissions, "records.read", "records.resend"] };
const Blank = { template: "<p>page</p>" };

async function open(record: Detail, busy = false, me: Staff = admin): Promise<VueWrapper> {
  useAdminSessionStore().me = me;
  const router = createRouter({
    history: createMemoryHistory(),
    routes: [
      { path: "/payment-events/:event?", name: "admin-payment-events", component: Blank },
      { path: "/payments/:number", name: "admin-payment", component: Blank },
      { path: "/invoices/:number", name: "admin-invoice", component: Blank },
      { path: "/customers/:slug", name: "admin-customer", component: Blank },
    ],
  });
  await router.push("/payment-events");
  wrapper = mount(EventRecord, { props: { record, busy }, global: { plugins: [router] } });
  await flushPromises();
  return wrapper;
}

// facts are the panel's facts, as pairs of what is said and what it says.
const facts = (w: VueWrapper) =>
  w
    .findAll("dl > dt")
    .map((dt) => [dt.text(), (dt.element.nextElementSibling as HTMLElement).textContent!.replace(/\s+/g, " ").trim()]);
// happened is what happened to the event as it reads, newest first: what, when, and its tone.
const happened = (w: VueWrapper) =>
  w.findAll(".bc-tl > li").map((li) => {
    const when = li.get(".when").text();
    return [li.text().replace(when, "").replace(/\s+/g, " ").trim(), when, li.classes().join(" ")];
  });
const buttons = (w: VueWrapper) => w.findAll(".d-flex.mb-4 > :is(a, button)").map((b) => b.text());

describe("A payment event's panel", () => {
  it("says an event waits for its first try, and when", async () => {
    const w = await open(
      detail(event("evt_new", { status: "pending", attempts: 0, received_at: at(7, 16, 59) }), {
        processed_at: null,
        next_attempt_at: at(7, 16, 59),
        tries: [],
      }),
    );
    expect(facts(w)).toEqual([
      ["What", "A payment went through"],
      ["From", "Stripe"],
      ["Payment", "PAY-2026-0412 · $220.00 · Visa ••4242"],
      ["Customer", "Kestrel Law"],
      ["Received", "Today, 4:59 PM"],
      ["Next try", "Today, 4:59 PM"],
      ["Event", "evt_new"],
    ]);
    expect(happened(w)).toEqual([
      ["Waiting for its first try.", "Today, 4:59 PM", "accent"],
      ["Received from Stripe, signature checked.", "Today, 4:59 PM", ""],
    ]);
    // Nothing waits for staff, and it has no page in the dashboard here.
    expect(w.find(".d-flex.mb-4").exists()).toBe(false);
    expect(w.find(".alert-danger").exists()).toBe(false);
  });

  it("says when an event that failed is tried again on its own, without saying why twice", async () => {
    const problem = "PAY-2026-0412 is not in BillCycle yet.";
    const w = await open(
      detail(event("evt_again", { status: "pending", received_at: at(7, 16, 50) }), {
        processed_at: null,
        last_error: problem,
        next_attempt_at: at(7, 16, 55),
        tries: [{ tried_at: at(7, 16, 50), outcome: "failed", problem, tried_by: "" }],
      }),
    );
    expect(facts(w).slice(4)).toEqual([
      ["Received", "Today, 4:50 PM"],
      ["Tries", "1, at 4:50 PM"],
      ["Next try", "Today, 4:55 PM"],
      ["Event", "evt_again"],
    ]);
    expect(happened(w)).toEqual([
      ["Will be tried again on its own.", "Today, 4:55 PM", "accent"],
      [`Received from Stripe, signature checked. First try failed: ${problem}`, "Today, 4:50 PM", "warn"],
    ]);
    // Still being tried, it is not yet one that failed.
    expect(w.find(".alert-danger").exists()).toBe(false);
  });

  it("says an event was found by the catch-up, and each try made after it came on a line of its own", async () => {
    const w = await open(
      detail(event("evt_found", { caught_up: true, received_at: at(5, 15, 0), attempts: 3 }), {
        processed_at: at(5, 15, 32),
        tries: [
          { tried_at: at(5, 15, 2), outcome: "failed", problem: "The database could not be reached.", tried_by: "" },
          { tried_at: at(5, 15, 7), outcome: "failed", problem: "PAY-2026-0412 is being changed.", tried_by: "" },
          { tried_at: at(5, 15, 32), outcome: "processed", problem: "", tried_by: "" },
        ],
      }),
    );
    expect(facts(w).slice(4, 6)).toEqual([
      ["Received", "Dec 5, 3:00 PM Found by the hourly catch-up: it never arrived by itself."],
      ["Tries", "3, the last on Dec 5 at 3:32 PM"],
    ]);
    expect(happened(w)).toEqual([
      ["Third try processed it.", "Dec 5, 3:32 PM", "ok"],
      ["Second try failed: PAY-2026-0412 is being changed.", "Dec 5, 3:07 PM", "warn"],
      ["First try failed: The database could not be reached.", "Dec 5, 3:02 PM", "warn"],
      ["Found at Stripe by the hourly catch-up.", "Dec 5, 3:00 PM", ""],
    ]);
  });

  it("says BillCycle does not use an event it ignored", async () => {
    const w = await open(
      detail(ignored, {
        processed_at: at(2, 22, 10),
        tries: [{ tried_at: at(2, 22, 10), outcome: "ignored", problem: "", tried_by: "" }],
      }),
    );
    expect(facts(w)).toEqual([
      ["What", "Customer details changed at Stripe Not used by BillCycle"],
      ["From", "Stripe"],
      ["Customer", "Hilltop Animal Hospital"],
      ["Received", "Dec 2, 10:10 PM"],
      ["Tries", "1, on Dec 2 at 10:10 PM"],
      ["Event", "evt_1QdXa0Ke8bT4Lw2e"],
    ]);
    expect(happened(w)).toEqual([
      [
        "Received from Stripe, signature checked. First try ignored it: BillCycle does not use it.",
        "Dec 2, 10:10 PM",
        "",
      ],
    ]);
  });

  it("names the invoices a declined payment was for, each a link, with the money and the card", async () => {
    const w = await open(detail(declined, { invoices: ["INV-2026-0101", "INV-2026-0102"] }));
    expect(facts(w)[2]).toEqual(["Invoices", "INV-2026-0101, INV-2026-0102 · $480.00 · Mastercard ••5100"]);
    expect(w.findAll("dd a").map((a) => a.attributes("href"))).toEqual([
      "/invoices/INV-2026-0101",
      "/invoices/INV-2026-0102",
      "/customers/atlas-fabrication",
    ]);
  });

  it("names a payment by its number alone when the money is not known, and a bank by its name or as a bank", async () => {
    const bare = await open(detail(event("evt_bare", { amount: 0, card_brand: "", last4: "" })));
    expect(facts(bare)[2]).toEqual(["Payment", "PAY-2026-0412"]);
    expect(bare.get("dd a").attributes("href")).toBe("/payments/PAY-2026-0412");
    wrapper!.unmount();

    const bank = await open(
      detail(event("evt_bank", { amount: 115625, card_brand: "", last4: "6789", bank_name: "" })),
    );
    expect(facts(bank)[2]).toEqual(["Payment", "PAY-2026-0412 · $1,156.25 · Bank ••6789"]);
  });

  it("says an event from the stand-in as it came, when the words do not know its name and it is not JSON", async () => {
    const w = await open(
      detail(
        event("evt_dev_1", {
          provider: "dev",
          type: "dev.something_new",
          kind: "",
          status: "ignored",
          customer: null,
          payment: null,
          amount: 0,
          card_brand: "",
          last4: "",
        }),
        { payload: "not json {" },
      ),
    );
    expect(facts(w)).toEqual([
      ["From", "Stripe stand-in"],
      ["Received", "Today, 9:11 AM"],
      ["Tries", "1, at 9:11 AM"],
      ["Event", "evt_dev_1"],
    ]);
    expect(w.find("dd .badge .bi-tools").exists()).toBe(true);
    expect(happened(w)[0]![0]).toBe("Received from the Stripe stand-in, signature checked. First try processed it.");
    expect(w.findAll("h3").map((h) => h.text())).toEqual(["What happened", "As the Stripe stand-in sent it"]);
    expect(w.get("pre").text()).toBe("not json {");
  });

  it("numbers tries past the third, and says what a replay came to", async () => {
    const problem = "PAY-2026-0412 is being changed.";
    const tries = [0, 5, 30, 90].map((m) => ({
      tried_at: new Date(new Date(at(7, 9, 11)).getTime() + m * 60_000).toISOString(),
      outcome: "failed" as const,
      problem,
      tried_by: "",
    }));
    const four = await open(
      detail(event("evt_four", { status: "failed", attempts: 4, replayable: true }), {
        processed_at: null,
        last_error: problem,
        tries,
      }),
    );
    expect(happened(four).slice(0, 2)).toEqual([
      [`Try 4 failed: ${problem} No more tries until it is replayed.`, "Today, 10:41 AM", "danger"],
      ["Third try failed, the same way.", "Today, 9:41 AM", "warn"],
    ]);
    wrapper!.unmount();

    const ignoredReplay = await open(
      detail(event("evt_replayed", { status: "ignored", attempts: 2, replayed_at: at(7, 16, 0) }), {
        replayed_by: "Sam Ortiz",
        tries: [tries[0]!, { tried_at: at(7, 16, 0), outcome: "ignored", problem: "", tried_by: "Sam Ortiz" }],
      }),
    );
    expect(happened(ignoredReplay)).toEqual([
      ["Sam Ortiz replayed it: BillCycle does not use it.", "Today, 4:00 PM", ""],
      [`Received from Stripe, signature checked. First try failed: ${problem}`, "Today, 9:11 AM", "warn"],
    ]);
    expect(facts(ignoredReplay).at(-2)).toEqual(["Replayed", "Sam Ortiz, today, 4:00 PM"]);
  });

  it("offers Replay and Mark as handled to a role that may, which wait while it is busy", async () => {
    const w = await open(disputedRecord);
    expect(buttons(w)).toEqual(["Replay", "Mark as handled", "Open in Stripe"]);
    expect(w.get(".alert-danger").text()).toBe(STILL_CLEARING);
    await w.findAll("button")[0]!.trigger("click");
    await w.findAll("button")[1]!.trigger("click");
    expect(w.emitted("replay")).toHaveLength(1);
    expect(w.emitted("handle")).toHaveLength(1);
    wrapper!.unmount();

    const busy = await open(disputedRecord, true);
    expect(busy.findAll("button").map((b) => b.attributes("disabled"))).toEqual(["", ""]);
    wrapper!.unmount();

    // A role that may not deal with the records has the dashboard alone.
    const viewer = await open(disputedRecord, false, { ...sam, role: "viewer", permissions: ["records.read"] });
    expect(buttons(viewer)).toEqual(["Open in Stripe"]);
  });
});
