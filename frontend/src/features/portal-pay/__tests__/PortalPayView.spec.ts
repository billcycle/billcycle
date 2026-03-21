// SPDX-License-Identifier: Apache-2.0
import { flushPromises, mount, type VueWrapper } from "@vue/test-utils";
import { afterEach, beforeEach, describe, expect, it, vi } from "vitest";
import { createMemoryHistory, createRouter } from "vue-router";

import { answer } from "@/__tests__/answer";
import { json } from "@/__tests__/staff";
import type { ToPay } from "@/features/portal-pay/api";
import PortalPayView from "@/features/portal-pay/PortalPayView.vue";
import { useBusinessStore } from "@/stores/business";

const fetchMock = vi.fn<typeof fetch>();
let wrapper: VueWrapper | null = null;
beforeEach(() => vi.stubGlobal("fetch", fetchMock));
afterEach(() => {
  wrapper?.unmount();
  wrapper = null;
  fetchMock.mockReset();
  vi.unstubAllGlobals();
});

// What Harbor & Pine Dental can pay, as the drawing has it: two open invoices, a 3% card fee, part payments of $50.00
// at least, and Stripe taking payments.
const harbor: ToPay = {
  ready: true,
  provider: "stripe",
  publishable_key: "pk_test_51Pharbor",
  currency: "USD",
  owed: 429480,
  invoices: [
    { number: "INV-2026-0406", title: "Workstation replacements", due_on: "2026-12-18", owed: 233730 },
    { number: "INV-2026-0435", title: "Patient portal integration, November", due_on: "2027-01-02", owed: 195750 },
  ],
  methods: ["card", "bank_account"],
  card_fee: { percent: 3, fixed: 0, wording: "" },
  least: 5000,
};

const Page = { template: "<p>page</p>" };
async function open(toPay: ToPay | (() => Response) = harbor): Promise<VueWrapper> {
  useBusinessStore().facts = { name: "Fjord Works", email: "billing@fjord.example", phone: "", version: "1.0.0" };
  answer(fetchMock, { "GET /portal/pay": toPay });
  const router = createRouter({
    history: createMemoryHistory(),
    routes: [
      { path: "/pay", name: "portal-pay", component: PortalPayView },
      { path: "/invoices", name: "portal-invoices", component: Page },
    ],
  });
  wrapper = mount(PortalPayView, { global: { plugins: [router] } });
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
// summary is the summary's lines, as they read.
const summary = (w: VueWrapper) => w.findAll(".bc-row-line").map((l) => said(l));
const figure = (w: VueWrapper) => w.get(".bc-figure-plain").text();
const payButton = (w: VueWrapper) => w.get("button.btn-primary");
const tab = (w: VueWrapper, name: string) => w.findAll(".bc-paytab").find((l) => l.text().startsWith(name))!;

describe("paying invoices", () => {
  it("starts with every open invoice ticked, all of it, by card, with the fee shown before anything is charged", async () => {
    const w = await open();
    expect(w.get("h1").text()).toBe("Pay invoices");
    expect(said(w.get(".bc-head"))).toContain("2 invoices · $4,294.80 due");
    expect(w.findAll('input[type="checkbox"]').map((c) => (c.element as HTMLInputElement).checked)).toEqual([
      true,
      true,
    ]);
    expect(said(w.findAll(".list-group-item")[0]!)).toBe(
      "INV-2026-0406 Workstation replacements · due Dec 18 $2,337.30",
    );
    expect(said(tab(w, "Card"))).toBe("Card +3% fee");
    expect(tab(w, "Card").classes()).toContain("on");
    expect(said(tab(w, "US bank account"))).toBe("US bank account No fee");
    expect(figure(w)).toBe("$4,423.64");
    expect(summary(w)).toEqual([
      "INV-2026-0406 $2,337.30",
      "INV-2026-0435 $1,957.50",
      "Card processing fee, 3% $128.84",
      "Total $4,423.64",
    ]);
    expect(said(payButton(w))).toBe("Pay $4,423.64");
    expect(said(w.get(".col-lg-5 p.small"))).toBe("A bank account has no fee: it would save you $128.84 here.");
    expect(said(w.get(".bc-secure"))).toBe("Card and bank details go straight to Stripe. Fjord Works never sees them.");
  });

  it("drops the fee by bank account, and says it takes days to clear", async () => {
    const w = await open();
    await tab(w, "US bank account").get("input").setValue();
    expect(tab(w, "US bank account").classes()).toContain("on");
    expect(figure(w)).toBe("$4,294.80");
    expect(summary(w)).toEqual([
      "INV-2026-0406 $2,337.30",
      "INV-2026-0435 $1,957.50",
      "Bank account No fee",
      "Total $4,294.80",
    ]);
    expect(said(w.get(".col-lg-5 p.small"))).toBe(
      "A bank payment takes about four business days to clear. Your invoices show it as clearing until then.",
    );
    expect(said(w.get(".col-lg-7"))).toContain("Paying doesn't save this bank account.");
  });

  it("pays only the invoices ticked", async () => {
    const w = await open();
    await w.findAll('input[type="checkbox"]')[0]!.setValue(false);
    expect(summary(w)).toEqual(["INV-2026-0435 $1,957.50", "Card processing fee, 3% $58.73", "Total $2,016.23"]);
    expect(w.get("label.form-check-label").text()).toBe("All of it, $1,957.50");
  });

  it("shares a part payment from the invoice due first, and says what it cannot take", async () => {
    const w = await open();
    const box = w.get('input[inputmode="decimal"]');
    expect(box.attributes("disabled")).toBeDefined();
    expect(said(w.get(".ps-4.form-text"))).toBe("At least $50.00. A part payment goes to the invoice due first.");
    await w.findAll('input[type="radio"]')[1]!.setValue();
    expect(box.attributes("disabled")).toBeUndefined();
    await box.setValue("3,000.00");
    expect(summary(w)).toEqual([
      "INV-2026-0406 $2,337.30",
      "INV-2026-0435 $662.70",
      "Card processing fee, 3% $90.00",
      "Total $3,090.00",
    ]);
    for (const [typed, why] of [
      ["ten", "Type an amount, such as 250.00."],
      ["20", "Pay at least $50.00."],
      ["5000", "That is more than the invoices ticked come to, $4,294.80."],
    ]) {
      await box.setValue(typed);
      expect(box.classes()).toContain("is-invalid");
      expect(said(w.get(".ps-4.form-text"))).toBe(why);
    }
    await box.setValue("");
    expect(box.classes()).not.toContain("is-invalid");
  });

  it("says a fee with a fixed part, or none, and no part payments when they are off", async () => {
    const w = await open({
      ...harbor,
      methods: ["card"],
      card_fee: { percent: 2.9, fixed: 30, wording: "" },
      least: 0,
    });
    expect(said(tab(w, "Card"))).toBe("Card +2.9% + $0.30 fee");
    expect(summary(w)[2]).toBe("Card processing fee, 2.9% + $0.30 $124.85");
    expect(w.findAll('input[type="radio"]').map((r) => (r.element as HTMLInputElement).value)).not.toContain("false");
    expect(w.find(".col-lg-5 p.small").exists()).toBe(false);
    wrapper!.unmount();

    const fixed = await open({ ...harbor, card_fee: { percent: 0, fixed: 50, wording: "" } });
    expect(said(tab(fixed, "Card"))).toBe("Card +$0.50 fee");
    fixed.unmount();

    const free = await open({ ...harbor, card_fee: { percent: 0, fixed: 0, wording: "" } });
    expect(said(tab(free, "Card"))).toBe("Card No fee");
    expect(summary(free)[2]).toBe("Card No fee");
  });

  it("says when nothing can be paid online, or nothing is owed", async () => {
    let w = await open({ ...harbor, ready: false });
    expect(said(w.get(".alert-info"))).toBe(
      "Fjord Works doesn't take payments online yet. Your invoices say how else to pay.",
    );
    w.unmount();
    w = await open({ ...harbor, methods: [] });
    expect(w.find(".alert-info").exists()).toBe(true);
    w.unmount();
    w = await open({ ...harbor, owed: 0, invoices: [] });
    expect(said(w.get(".bc-empty"))).toBe("Nothing to pay Every invoice is paid. Thank you.");
    expect(said(w.get(".bc-head"))).toContain("No invoices · $0.00 due");
  });

  it("says why when what is owed cannot be read, and tries again", async () => {
    const w = await open(() => json({ error: "The database did not answer.", code: "internal" }, 500));
    expect(said(w.get(".alert-danger"))).toBe("The database did not answer. Try again");
    answer(fetchMock, { "GET /portal/pay": harbor });
    await w.get(".alert-danger button").trigger("click");
    await flushPromises();
    expect(figure(w)).toBe("$4,423.64");
  });
});
