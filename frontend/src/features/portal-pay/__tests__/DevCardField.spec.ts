// SPDX-License-Identifier: Apache-2.0
import { mount, type VueWrapper } from "@vue/test-utils";
import { afterEach, describe, expect, it } from "vitest";
import { nextTick } from "vue";

import DevCardField from "@/features/portal-pay/components/DevCardField.vue";

let wrapper: VueWrapper | null = null;
afterEach(() => {
  wrapper?.unmount();
  wrapper = null;
});

// The day the tests take it to be, so that a card's expiry is in the future or the past whenever they run.
const now = new Date(2026, 11, 11);

type Field = InstanceType<typeof DevCardField>;
function open(): { w: VueWrapper; field: Field } {
  wrapper = mount(DevCardField);
  return { w: wrapper, field: wrapper.vm as unknown as Field };
}
async function type(w: VueWrapper, typed: { number?: string; expiry?: string; cvc?: string; zip?: string }) {
  const inputs = w.findAll("input");
  const values = [typed.number ?? "", typed.expiry ?? "", typed.cvc ?? "", typed.zip ?? ""];
  for (const [i, v] of values.entries()) {
    await inputs[i]!.setValue(v);
  }
}
const good = { number: "4242 4242 4242 4242", expiry: "04 / 28", cvc: "123", zip: "04101" };

describe("the development stand-in's card field", () => {
  it("is drawn as Stripe's card tab is, with the brands it takes", () => {
    const { w } = open();
    expect(w.findAll("label").map((l) => l.text().replace(/\s+/g, " ").trim())).toEqual([
      "Card number VISAMCAMEXDISC",
      "Expiry",
      "Security code",
      "ZIP code",
    ]);
    expect(w.findAll("input").map((i) => i.attributes("placeholder"))).toEqual([
      "1234 1234 1234 1234",
      "MM / YY",
      "CVC",
      "12345",
    ]);
    expect(w.findAll(".bc-brand").map((b) => b.text())).toEqual(["VISA", "MC", "AMEX", "DISC"]);
  });

  it("makes the stand-in's token for a good card, as Stripe's field makes one", async () => {
    const { w, field } = open();
    await type(w, good);
    expect(field.token(now)).toBe("ctok_dev_4242424242424242_04_2028");
    expect(w.findAll(".is-invalid")).toHaveLength(0);
    // A card is good until its month ends.
    await type(w, { ...good, expiry: "12/26" });
    expect(field.token(now)).toBe("ctok_dev_4242424242424242_12_2026");
  });

  it("says what is wrong with each field, and makes no token", async () => {
    const tests: [string, Partial<typeof good>, string][] = [
      [
        "a number that is not a card's",
        { number: "4242 4242 4242 4241" },
        "Your card number is incomplete or not right.",
      ],
      ["a number too short", { number: "4242" }, "Your card number is incomplete or not right."],
      ["an expiry it cannot read", { expiry: "april" }, "Type the expiry as MM / YY."],
      ["a month there is not", { expiry: "13 / 28" }, "Type the expiry as MM / YY."],
      ["a card that has expired", { expiry: "11 / 26" }, "Your card has expired."],
      ["a security code too short", { cvc: "12" }, "Your card's security code is incomplete."],
      ["a ZIP code too short", { zip: "041" }, "Your ZIP code is incomplete."],
    ];
    for (const [name, typed, why] of tests) {
      const { w, field } = open();
      await type(w, { ...good, ...typed });
      expect(field.token(now), name).toBeNull();
      await nextTick();
      expect(
        w.findAll(".invalid-feedback").map((f) => f.text()),
        name,
      ).toEqual([why]);
      wrapper!.unmount();
      wrapper = null;
    }
  });
});
