// SPDX-License-Identifier: Apache-2.0
import { flushPromises, mount, type VueWrapper } from "@vue/test-utils";
import { afterEach, beforeEach, describe, expect, it, vi } from "vitest";
import { createMemoryHistory, createRouter } from "vue-router";

import { sam } from "@/__tests__/staff";
import type { InvoiceAutopay } from "@/features/payments/api";
import AutopayTriesCard from "@/features/payments/components/AutopayTriesCard.vue";
import { bankKept, declinedTry, palKept, retryingAutopay } from "@/features/payments/__tests__/payments";
import { useAdminSessionStore, type Permission } from "@/stores/adminSession";

let wrapper: VueWrapper | null = null;
// The days are said from the tests' today, December 8, 2026.
beforeEach(() => {
  vi.useFakeTimers({ toFake: ["Date"] });
  vi.setSystemTime(new Date(2026, 11, 8, 12, 0));
});
afterEach(() => {
  wrapper?.unmount();
  wrapper = null;
  vi.useRealTimers();
});

const Page = { template: "<p>page</p>" };
// Billing, who may charge, ask for a card and change Settings › Autopay & retries.
const billing: Permission[] = [
  "customers.read",
  "payments.charge",
  "autopay.turn_on",
  "settings.read",
  "settings.payments",
];

// open draws the card as a page does, for staff who may do what permissions say.
async function open(
  autopay: InvoiceAutopay,
  more: Record<string, unknown> = {},
  permissions: Permission[] = billing,
): Promise<void> {
  useAdminSessionStore().me = { ...sam, permissions };
  const router = createRouter({
    history: createMemoryHistory(),
    routes: [
      { path: "/", component: Page },
      { path: "/settings/autopay", name: "admin-settings-autopay", component: Page },
    ],
  });
  await router.push("/");
  wrapper = mount(AutopayTriesCard, { props: { autopay, ...more }, global: { plugins: [router] } });
  await flushPromises();
}

// Each line of the timeline, its words and when, and its tone.
const lines = () =>
  wrapper!.findAll(".bc-tl li").map((li) => {
    const when = li.get(".when").text();
    return [li.text().replace(when, ""), when, li.classes().join(" ")];
  });
const buttons = () => wrapper!.findAll("button").map((b) => b.text());

describe("autopay's tries at an invoice", () => {
  it("shows the card it charges, the next try and each made, the latest first, as the invoice's page has them", async () => {
    await open(retryingAutopay());
    expect(wrapper!.get("h2").text()).toBe("Autopay");
    expect(wrapper!.get(".bc-sub").text()).toBe("Visa ••4242 · expires 08/28");
    expect(lines()).toEqual([
      ["Try 3 of 4, on its own", "Dec 9", "accent"],
      ["Try 2 of 4: declined. Your card has insufficient funds.", "Yesterday, 7:01 AM", "danger"],
      ["Try 1 of 4: declined. Your card has insufficient funds.", "Dec 2, 7:01 AM", "danger"],
    ]);
    const note = wrapper!.get("p.small");
    expect(note.text()).toBe(
      "After the fourth try fails, the invoice stays due and autopay is paused for Harbor & Pine Dental until they update the card. Change this",
    );
    expect(note.get("a").attributes("href")).toBe("/settings/autopay");
    expect(buttons()).toEqual(["Try now", "Ask for a new card"]);
    expect(wrapper!.get("button.btn-primary").text()).toBe("Try now");
    expect(wrapper!.find(".bi-envelope").exists()).toBe(true);
    expect(wrapper!.find('[role="alert"]').exists()).toBe(false);

    await wrapper!.findAll("button")[0]!.trigger("click");
    await wrapper!.findAll("button")[1]!.trigger("click");
    expect(wrapper!.emitted("try")).toHaveLength(1);
    expect(wrapper!.emitted("ask")).toHaveLength(1);
  });

  it("says who tried one now, one that went through, and the bank's word alone when it gave no reason", async () => {
    await open(
      retryingAutopay({
        tries: [
          declinedTry(1, 2, { reason: "" }),
          declinedTry(2, 7, { by: "Sam Ortiz" }),
          declinedTry(3, 8, { status: "succeeded", reason: "", code: "", payment: "PAY-2026-0009", by: "Sam Ortiz" }),
          declinedTry(4, 8, { status: "processing", reason: "", code: "" }),
        ],
        next: "",
        after_last: "uncollectible",
      }),
    );
    expect(lines()).toEqual([
      ["Try 4 of 4: under way", "Today, 7:01 AM", "accent"],
      ["Try 3 of 4: went through. Tried now by Sam Ortiz.", "Today, 7:01 AM", "ok"],
      [
        "Try 2 of 4: declined. Your card has insufficient funds. Tried now by Sam Ortiz.",
        "Yesterday, 7:01 AM",
        "danger",
      ],
      ["Try 1 of 4: declined", "Dec 2, 7:01 AM", "danger"],
    ]);
    expect(wrapper!.get("p.small").text()).toContain("the invoice is marked uncollectible");
  });

  it("names a bank account without an expiry, and the last try's card while autopay charges none", async () => {
    await open(retryingAutopay({ method: bankKept }));
    expect(wrapper!.get(".bc-sub").text()).toBe("Ledyard Bank ••3307");

    wrapper!.unmount();
    await open(retryingAutopay({ method: null, state: "kept_due", next: "", paused: true }));
    expect(wrapper!.get(".bc-sub").text()).toBe("Visa ••4242");
  });

  it("offers only Ask for a new card once the last try was declined, and says nothing more under the tries", async () => {
    await open(retryingAutopay({ state: "uncollectible", next: "" }));
    expect(lines()).toHaveLength(2);
    expect(wrapper!.find("p.small").exists()).toBe(false);
    expect(buttons()).toEqual(["Ask for a new card"]);
  });

  it("says autopay stopped before its next try, and offers nothing", async () => {
    await open(retryingAutopay({ state: "stopped", next: "" }));
    expect(wrapper!.get("p.small").text()).toBe("Autopay stopped before its next try, so the invoice is paid by hand.");
    expect(wrapper!.get("p.small").classes()).toContain("mb-0");
    expect(buttons()).toEqual([]);
  });

  it("offers each button to a role that may, and Change this to one that may change the settings", async () => {
    await open(retryingAutopay(), {}, ["customers.read", "payments.charge"]);
    expect(buttons()).toEqual(["Try now"]);
    expect(wrapper!.find("p.small a").exists()).toBe(false);

    wrapper!.unmount();
    await open(retryingAutopay(), {}, ["customers.read", "autopay.turn_on"]);
    expect(buttons()).toEqual(["Ask for a new card"]);

    wrapper!.unmount();
    await open(retryingAutopay(), {}, ["customers.read"]);
    expect(buttons()).toEqual([]);
    expect(wrapper!.get("p.small").classes()).toContain("mb-0");
  });

  it("holds a button while its action is busy, and says the last one's error", async () => {
    await open(retryingAutopay(), { tryBusy: true, error: "The bank declined the card." });
    const [tryNow, ask] = wrapper!.findAll("button");
    expect(tryNow!.attributes("disabled")).toBeDefined();
    expect(ask!.attributes("disabled")).toBeUndefined();
    expect(wrapper!.get('[role="alert"]').text()).toBe("The bank declined the card.");
  });
});

describe("autopay's tries at a PayPal account", () => {
  const pal = { method: "paypal" as const, card: "", last4: "", payer_email: "office@harborpine.example" };
  const declined = retryingAutopay({ tries: [declinedTry(1, 2, pal), declinedTry(2, 7, pal)], method: palKept });

  it("asks for the PayPal account to be updated, and says another method starts autopay again", async () => {
    await open(declined);
    expect(buttons()).toEqual(["Try now", "Ask to update PayPal"]);
    expect(wrapper!.get("p.small").text()).toContain(
      "After the fourth try fails, the invoice stays due and autopay is paused for Harbor & Pine Dental until they choose another method for it.",
    );

    wrapper!.unmount();
    await open(declined, { variant: "subscription", then: "2026-12-16" });
    expect(wrapper!.get("p.small").text()).toBe(
      "Then on Dec 16, the last try. After that the invoice stays due and autopay is paused until another method is chosen for it.",
    );
  });

  it("asks for another bank account when a bank account was declined", async () => {
    const bank = { method: "bank_account" as const, card: "", bank: "Ledyard Bank", last4: "3307" };
    await open(retryingAutopay({ tries: [declinedTry(1, 2, bank)], method: bankKept }), {
      variant: "subscription",
    });
    expect(buttons()).toEqual(["Try now", "Ask for another bank account"]);
    expect(wrapper!.get("p.small").text()).toContain("autopay is paused until the bank account is updated.");
  });

  it("asks the customer to pay the invoice once the bank wanted them to approve the payment", async () => {
    await open(
      retryingAutopay({ state: "kept_due", next: "", tries: [declinedTry(1, 2, { code: "authentication_required" })] }),
    );
    expect(buttons()).toEqual(["Ask to pay this invoice"]);
  });
});

describe("autopay's tries on a subscription's page", () => {
  it("is titled by the invoice, and says the try after the next and what comes after the last", async () => {
    await open(retryingAutopay(), { variant: "subscription", then: "2026-12-16" });
    expect(wrapper!.get("h2").text()).toBe("Tries for INV-2026-0004");
    expect(wrapper!.get("p.small").text()).toBe(
      "Then on Dec 16, the last try. After that the invoice stays due and autopay is paused until the card is updated.",
    );
    expect(wrapper!.find("p.small a").exists()).toBe(false);
  });

  it("counts the tries after the one after the next, and leaves it out when the next is the last", async () => {
    const once = retryingAutopay({ tries: [declinedTry(1, 7)], next: "2026-12-10", after_last: "uncollectible" });
    await open(once, { variant: "subscription", then: "2026-12-14" });
    expect(wrapper!.get("p.small").text()).toBe(
      "Then on Dec 14, and one more after it. After that the invoice is marked uncollectible and autopay is paused until the card is updated.",
    );

    wrapper!.unmount();
    await open({ ...once, of: 5 }, { variant: "subscription", then: "2026-12-14" });
    expect(wrapper!.get("p.small").text()).toContain("Then on Dec 14, and 2 more after it.");

    wrapper!.unmount();
    await open(retryingAutopay({ tries: [1, 2, 3].map((n) => declinedTry(n, n + 1)) }), { variant: "subscription" });
    expect(wrapper!.get("p.small").text()).toBe(
      "After that the invoice stays due and autopay is paused until the card is updated.",
    );
  });
});
