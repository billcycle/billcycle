// SPDX-License-Identifier: Apache-2.0
import { mount, type VueWrapper } from "@vue/test-utils";
import { afterEach, describe, expect, it } from "vitest";
import { nextTick } from "vue";

import DevBankField from "@/features/portal-pay/components/DevBankField.vue";

let wrapper: VueWrapper | null = null;
afterEach(() => {
  wrapper?.unmount();
  wrapper = null;
});

type Field = InstanceType<typeof DevBankField>;
function open(): { w: VueWrapper; field: Field } {
  wrapper = mount(DevBankField);
  return { w: wrapper, field: wrapper.vm as unknown as Field };
}
async function type(w: VueWrapper, typed: { routing?: string; account?: string }) {
  const [routing, account] = w.findAll("input");
  await routing!.setValue(typed.routing ?? "");
  await account!.setValue(typed.account ?? "");
}
// Stripe's test bank, and its account that clears.
const good = { routing: "110000000", account: "000123456789" };

describe("the development stand-in's bank account field", () => {
  it("takes the routing number and the account number, as Stripe's form for typing them does", () => {
    const { w } = open();
    expect(w.findAll("label").map((l) => l.text())).toEqual(["Routing number", "Account number"]);
    expect(w.findAll("input").map((i) => i.attributes("placeholder"))).toEqual(["123456789", "000123456789"]);
    expect(w.findAll("input").map((i) => i.attributes("inputmode"))).toEqual(["numeric", "numeric"]);
  });

  it("makes the stand-in's token for an account, as Stripe's field makes one", async () => {
    const { w, field } = open();
    await type(w, { routing: " 110000000 ", account: "000222222227 " });
    expect(field.token()).toBe("ctok_dev_bank_110000000_000222222227");
    expect(w.findAll(".is-invalid")).toHaveLength(0);
  });

  it("says what is wrong with each number, and makes no token", async () => {
    const tests: [string, Partial<typeof good>, string[]][] = [
      ["nothing typed", { routing: "", account: "" }, ["routing", "account"]],
      ["nine digits that are no routing number", { routing: "110000001" }, ["routing"]],
      ["a routing number too short", { routing: "11000000" }, ["routing"]],
      ["a routing number with a letter", { routing: "11000000O" }, ["routing"]],
      ["an account number too short", { account: "123" }, ["account"]],
      ["an account number too long", { account: "123456789012345678" }, ["account"]],
    ];
    const words = {
      routing: "Your routing number is incomplete or not right.",
      account: "Your account number is incomplete or not right.",
    };
    for (const [name, typed, wrong] of tests) {
      const { w, field } = open();
      await type(w, { ...good, ...typed });
      expect(field.token(), name).toBeNull();
      await nextTick();
      expect(
        w.findAll(".invalid-feedback").map((f) => f.text()),
        name,
      ).toEqual(wrong.map((which) => words[which as keyof typeof words]));
      wrapper!.unmount();
      wrapper = null;
    }
  });

  it("marks both numbers refused until either is changed", async () => {
    const { w, field } = open();
    await type(w, good);
    field.refuse();
    await nextTick();
    expect(w.findAll(".is-invalid")).toHaveLength(2);
    await type(w, { ...good, routing: "011000015" });
    expect(w.findAll(".is-invalid")).toHaveLength(0);
    // Typed back as refused, they are marked again.
    await type(w, good);
    expect(w.findAll(".is-invalid")).toHaveLength(2);
  });
});
