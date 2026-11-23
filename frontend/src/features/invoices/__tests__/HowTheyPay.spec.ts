// SPDX-License-Identifier: Apache-2.0
import { mount, type VueWrapper } from "@vue/test-utils";
import { afterEach, describe, expect, it } from "vitest";
import { createMemoryHistory, createRouter } from "vue-router";

import { sam } from "@/__tests__/staff";
import type { SentPaying } from "@/features/invoices/api";
import HowTheyPay from "@/features/invoices/components/HowTheyPay.vue";
import { useAdminSessionStore, type Staff } from "@/stores/adminSession";

let wrapper: VueWrapper | null = null;
afterEach(() => {
  wrapper?.unmount();
  wrapper = null;
});

// What Settings › Payments has on the drawing: a card with a 3% fee, PayPal with its own, and a US bank account.
const drawn: SentPaying = {
  site: "billing.fjord.example",
  methods: ["card", "paypal", "bank_account"],
  fee_percent: 3,
  fee_fixed: 0,
  paypal_fee_percent: 3.5,
  paypal_fee_fixed: 0,
  online_only: false,
};

// card is the card, by what is turned off, as a page that holds what it changes has it.
function card(
  props: { paying?: SentPaying; currency?: string; least?: number; error?: string } = {},
  off: string[] = [],
  parts = true,
  me: Staff = sam,
): VueWrapper {
  useAdminSessionStore().me = me;
  const router = createRouter({
    history: createMemoryHistory(),
    routes: [
      { path: "/", component: { template: "<p>page</p>" } },
      { path: "/settings/payments", name: "admin-settings-payments", component: { template: "<p>page</p>" } },
    ],
  });
  const w = mount(HowTheyPay, {
    props: {
      paying: drawn,
      currency: "USD",
      least: 5000,
      error: "",
      ...props,
      off,
      "onUpdate:off": (o: string[]) => w.setProps({ off: o }),
      parts,
      "onUpdate:parts": (p: boolean) => w.setProps({ parts: p }),
    },
    global: { plugins: [router] },
  });
  wrapper = w;
  return w;
}
const ticks = (w: VueWrapper) =>
  w
    .findAll('.form-check input[type="checkbox"]:not([role="switch"])')
    .map((i) => [w.get(`label[for="${i.attributes("id")}"]`).text(), (i.element as HTMLInputElement).checked]);
const tick = (w: VueWrapper, label: string) => {
  const l = w.findAll("label").find((l) => l.text() === label)!;
  return w.get(`[id="${l.attributes("for")}"]`);
};
const parts = (w: VueWrapper) => w.get('input[role="switch"]');

describe("how they can pay", () => {
  it("ticks each way offered, with what it costs, and a check, then the part payments, as drawn", () => {
    const w = card();
    expect(w.get("h2").text()).toBe("How they can pay");
    expect(ticks(w)).toEqual([
      ["Card, with the 3% fee", true],
      ["PayPal, with the 3.5% fee", true],
      ["US bank account, no fee", true],
      ["Check or bank transfer, recorded by staff", true],
    ]);
    expect((parts(w).element as HTMLInputElement).checked).toBe(true);
    expect(w.get(`label[for="${parts(w).attributes("id")}"]`).text()).toBe("Allow part payments, at least $50.00");
    const help = w.get(`[id="${parts(w).attributes("aria-describedby")}"]`);
    expect(help.text()).toBe("As Settings › Payments has it.");
    expect(help.get("a").attributes("href")).toBe("/settings/payments");
    expect(w.get('[role="group"]').attributes("aria-labelledby")).toBe(w.get("h2").attributes("id"));
  });

  it("names a way that costs nothing alone, and says of a bank account that it has no fee beside one that does", () => {
    const free = { fee_percent: 0, paypal_fee_percent: 0 };
    let w = card({ paying: { ...drawn, ...free } });
    expect(ticks(w).map(([label]) => label)).toEqual([
      "Card",
      "PayPal",
      "US bank account",
      "Check or bank transfer, recorded by staff",
    ]);
    w.unmount();
    // A fee of a way not offered is none of its business.
    w = card({ paying: { ...drawn, methods: ["bank_account"] } });
    expect(ticks(w).map(([label]) => label)).toEqual(["US bank account", "Check or bank transfer, recorded by staff"]);
    w.unmount();
    w = card({ paying: { ...drawn, methods: ["card", "bank_account"], fee_percent: 2.9, fee_fixed: 30 } });
    expect(ticks(w).map(([label]) => label)).toEqual([
      "Card, with the 2.9% + $0.30 fee",
      "US bank account, no fee",
      "Check or bank transfer, recorded by staff",
    ]);
  });

  it("turns a way off and on again, and leaves alone one that is off and not offered now", async () => {
    const w = card({ paying: { ...drawn, methods: ["card", "bank_account"] } }, ["paypal"]);
    await tick(w, "Card, with the 3% fee").setValue(false);
    expect(w.emitted("update:off")).toEqual([[["paypal", "card"]]]);
    expect(ticks(w)[0]).toEqual(["Card, with the 3% fee", false]);
    await tick(w, "Card, with the 3% fee").setValue(true);
    expect(w.emitted("update:off")!.at(-1)).toEqual([["paypal"]]);
  });

  it("asks for one way to be left on once none is", async () => {
    const w = card({ paying: { ...drawn, methods: ["card"] } }, ["card"]);
    expect(w.find('[role="alert"]').exists()).toBe(false);
    await tick(w, "Check or bank transfer, recorded by staff").setValue(false);
    expect(w.get('[role="alert"]').text()).toBe("Leave at least one way to pay on.");
    expect(w.get('[role="group"]').attributes("aria-describedby")).toBe(w.get('[role="alert"]').attributes("id"));
    expect(tick(w, "Card, with the 3% fee").classes()).toContain("is-invalid");
    await tick(w, "Card, with the 3% fee").setValue(true);
    expect(w.find('[role="alert"]').exists()).toBe(false);
  });

  it("says what the server refused of the ticks", () => {
    const w = card({ error: "Leave a way to pay on." });
    expect(w.get('[role="alert"]').text()).toBe("Leave a way to pay on.");
  });

  it("turns part payments off, which it has nothing to let of an invoice paid by check alone", async () => {
    const w = card();
    await parts(w).setValue(false);
    expect(w.emitted("update:parts")).toEqual([[false]]);
    await parts(w).setValue(true);
    for (const label of ["Card, with the 3% fee", "PayPal, with the 3.5% fee", "US bank account, no fee"]) {
      await tick(w, label).setValue(false);
    }
    // What was chosen is kept, for when a way online is on again.
    expect((parts(w).element as HTMLInputElement).checked).toBe(false);
    expect(parts(w).attributes("disabled")).toBeDefined();
    expect(w.emitted("update:parts")).toEqual([[false], [true]]);
    await tick(w, "US bank account, no fee").setValue(true);
    expect((parts(w).element as HTMLInputElement).checked).toBe(true);
    expect(parts(w).attributes("disabled")).toBeUndefined();
  });

  it("allows a part of any amount with no least set, and says nothing of parts while customers can pay none", () => {
    let w = card({ least: 1 });
    expect(w.get(`label[for="${parts(w).attributes("id")}"]`).text()).toBe("Allow part payments");
    w.unmount();
    w = card({ least: 0 });
    expect(w.find('input[role="switch"]').exists()).toBe(false);
    expect(w.find("hr").exists()).toBe(false);
  });

  it("names Settings › Payments without leading there for a role that cannot open it", () => {
    const w = card({}, [], true, { ...sam, role: "billing", permissions: ["customers.read", "documents.write"] });
    const help = w.get(`[id="${parts(w).attributes("aria-describedby")}"]`);
    expect(help.text()).toBe("As Settings › Payments has it.");
    expect(help.find("a").exists()).toBe(false);
  });
});
