// SPDX-License-Identifier: Apache-2.0
import { DOMWrapper, flushPromises, mount, type VueWrapper } from "@vue/test-utils";
import { afterEach, beforeEach, describe, expect, it, vi } from "vitest";

import { answer, asked, sent, type Answers } from "@/__tests__/answer";
import { json } from "@/__tests__/staff";
import { autopayOff, autopayOn, said as agreeTo, visa } from "@/features/portal-autopay/__tests__/autopay";
import type { Autopay } from "@/features/portal-autopay/api";
import TurnOnModal from "@/features/portal-autopay/components/TurnOnModal.vue";
import { care, hosting, line, today } from "@/features/portal-subscriptions/__tests__/subscriptions";
import type { SubscriptionPage } from "@/features/portal-subscriptions/api";
import { useToastsStore } from "@/stores/toasts";

const fetchMock = vi.fn<typeof fetch>();
let wrapper: VueWrapper | null = null;
beforeEach(() => {
  vi.stubGlobal("fetch", fetchMock);
});
afterEach(() => {
  wrapper?.unmount();
  wrapper = null;
  fetchMock.mockReset();
  vi.unstubAllGlobals();
  document.body.innerHTML = "";
});

const carePage: SubscriptionPage = { ...care, invoices: [], this_year: 12, today };
const PUT = "PUT /portal/autopay";
const SAVE = "POST /portal/payment-methods";
const issued = "on the day it is issued";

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
const modal = (n: number) => new DOMWrapper(document.body.querySelectorAll<HTMLElement>(".modal")[n]!);
const dialog = () => modal(0);
async function once(m: DOMWrapper<HTMLElement>, event: "shown.bs.modal" | "hidden.bs.modal"): Promise<void> {
  await new Promise<void>((resolve) => m.element.addEventListener(event, () => resolve(), { once: true }));
  await flushPromises();
}

async function open(autopay: Autopay, more: Answers = {}, sub = carePage): Promise<VueWrapper> {
  answer(fetchMock, more);
  wrapper = mount(TurnOnModal, { props: { open: false, autopay, sub, business: "Fjord Works" } });
  await flushPromises();
  const shown = once(dialog(), "shown.bs.modal");
  await wrapper.setProps({ open: true });
  await shown;
  return wrapper;
}
// rows are the ways to pay offered, as they read; days, the days autopay can charge on.
const rows = () =>
  dialog()
    .findAll(".bc-method")
    .map((r) => said(r));
const days = () =>
  dialog()
    .get("fieldset")
    .findAll(".form-check")
    .map((c) => said(c));
const agree = () => said(dialog().get('[data-test="agree"]'));
const submit = async () => {
  await dialog().get("form").trigger("submit");
  await flushPromises();
};
const toasts = () => useToastsStore().items.map((t) => [t.kind, t.message]);

describe("turning autopay on", () => {
  it("offers the saved cards, or a new one, when it charges, and the words agreed to, which follow the choice", async () => {
    await open({ ...autopayOn, status: "off", method: null, agreement: null });
    expect(dialog().get(".modal-title").text()).toBe("Pay Website care automatically");
    expect(said(dialog().get(".modal-body > p"))).toBe(
      "Each invoice of this subscription is paid by itself, starting with the next: $950.00.",
    );
    expect(rows()).toEqual([
      "VISA Visa ••4242 Expires 12/30 · saved +3% fee",
      "A new card or bank account Saved by Stripe. A card adds the 3% fee; a bank account has none",
    ]);
    expect(days()).toEqual([
      "The day each invoice is issued · next Jan 1, 2027",
      "Its due date, 15 days later · next Jan 16, 2027",
    ]);
    expect(dialog().text()).toContain("Nothing is charged now.");
    expect(agree()).toBe(`What you agree to ${agreeTo("Visa ••4242", issued).replace("\n\n", " ")}`);

    await dialog().get("fieldset").findAll("input")[1]!.setValue(true);
    expect(agree()).toContain(
      "You let Fjord Works charge Visa ••4242 for each of your subscription invoices on its due date.",
    );
    await dialog().findAll(".bc-method input")[1]!.setValue(true);
    expect(agree()).toContain(
      "charge this card or bank account for each of your subscription invoices on its due date.",
    );
    expect(dialog().find(".bc-payel").exists()).toBe(true);
    expect(dialog().text()).toContain("Saved for autopay. Nothing is charged now.");
  });

  it("agrees to a saved card, and says autopay is on", async () => {
    await open({ ...autopayOn, status: "off", method: null, agreement: null }, { [PUT]: autopayOn });
    await submit();
    expect(sent(fetchMock, PUT)).toEqual({
      method_id: visa.id,
      charge_on: "issued",
      words: agreeTo("Visa ••4242", issued),
    });
    expect(wrapper!.emitted("changed")).toEqual([[autopayOn]]);
    expect(toasts()).toEqual([["success", "Autopay is on. Visa ••4242 pays each invoice of this subscription."]]);
  });

  it("shows the words as they are now when they changed, to agree to again", async () => {
    await open(
      { ...autopayOn, status: "off", method: null, agreement: null },
      {
        [PUT]: () =>
          json(
            {
              error: "What you agree to has changed. Read it again before you turn autopay on.",
              code: "words_changed",
              details: { words: "I agree to be charged." },
            },
            409,
          ),
      },
    );
    await submit();
    expect(agree()).toBe("What you agree to I agree to be charged.");
    expect(said(dialog().get(".alert-danger"))).toBe(
      "What you agree to has changed. Read it again before you turn autopay on.",
    );
    answer(fetchMock, { [PUT]: autopayOn });
    await submit();
    expect(sent(fetchMock, PUT)).toEqual({ method_id: visa.id, charge_on: "issued", words: "I agree to be charged." });
  });

  it("saves a new card for autopay, agreed as it is saved", async () => {
    await open(autopayOff, { [SAVE]: { ...visa, id: 4 }, "GET /portal/autopay": autopayOn });
    expect(rows()).toEqual(["Card or bank account Saved by Stripe. A card adds the 3% fee; a bank account has none"]);
    await dialog().get('input[autocomplete="cc-number"]').setValue("4242 4242 4242 4242");
    await dialog().get('input[autocomplete="cc-exp"]').setValue("12 / 30");
    await dialog().get('input[autocomplete="cc-csc"]').setValue("123");
    await dialog().get('input[autocomplete="postal-code"]').setValue("04101");
    await submit();
    expect(sent(fetchMock, SAVE)).toEqual({
      method: "card",
      token: "ctok_dev_4242424242424242_12_2030",
      replaces: 0,
      autopay: { charge_on: "issued", words: agreeTo("this card or bank account", issued) },
    });
    expect(asked(fetchMock)).toEqual([SAVE, "GET /portal/autopay"]);
    expect(wrapper!.emitted("changed")).toEqual([[autopayOn]]);
  });

  it("shows the words as they are now when they changed while a new card was being saved", async () => {
    await open(autopayOff, {
      [SAVE]: () =>
        json(
          {
            error: "What you agree to has changed. Read it again before you turn autopay on.",
            code: "words_changed",
            details: { words: "I agree to be charged." },
          },
          409,
        ),
    });
    await dialog().get('input[autocomplete="cc-number"]').setValue("4242 4242 4242 4242");
    await dialog().get('input[autocomplete="cc-exp"]').setValue("12 / 30");
    await dialog().get('input[autocomplete="cc-csc"]').setValue("123");
    await dialog().get('input[autocomplete="postal-code"]').setValue("04101");
    await submit();
    expect(agree()).toBe("What you agree to I agree to be charged.");
    expect(dialog().text()).toContain("What you agree to has changed.");
  });

  it("says the first invoice for one that has not started, the day an Admin fixed, and nothing to come", async () => {
    await open({ ...autopayOn, fixed: true, charge_on: "due" }, {}, { ...hosting, invoices: [], this_year: 0, today });
    expect(said(dialog().get(".modal-body > p"))).toMatch(
      /^Each invoice of this subscription is paid by itself, starting with the first: /,
    );
    expect(said(dialog().get("fieldset"))).toBe("When it charges Fjord Works charges every invoice on its due date.");
    await wrapper!.setProps({ business: "" });
    expect(said(dialog().get("fieldset"))).toBe("When it charges Every invoice is charged on its due date.");
    wrapper!.unmount();
    document.body.innerHTML = "";
    await open(autopayOn, {}, { ...carePage, next: null });
    expect(said(dialog().get(".modal-body > p"))).toBe("Each invoice of this subscription is paid by itself.");
  });

  it("says the setup a quote bills with the first invoice, or the next, and what each after it comes to", async () => {
    const next = {
      ...care.next!,
      lines: [line("Website care, January 2027", 7900), line("Website setup", 60000, true)],
      subtotal: 67900,
      total: 67900,
    };
    const cases: [SubscriptionPage, string][] = [
      [
        { ...carePage, status: "scheduled", amount: 7900, next },
        "Each invoice of this subscription is paid by itself, starting with the first: $679.00, with the setup from the quote. After that, $79.00 a month.",
      ],
      [
        { ...carePage, amount: 7900, every_count: 3, next },
        "Each invoice of this subscription is paid by itself, starting with the next: $679.00, with the setup from the quote. After that, $79.00 a quarter.",
      ],
    ];
    for (const [page, words] of cases) {
      await open(autopayOn, {}, page);
      expect(said(dialog().get(".modal-body > p"))).toBe(words);
      wrapper!.unmount();
      document.body.innerHTML = "";
    }
  });

  it("leaves out a saved card that has run out, as Pay does", async () => {
    await open({ ...autopayOn, status: "off", methods: [{ ...visa, id: 5, last4: "0005", exp_year: 2020 }, visa] });
    expect(rows()).toEqual([
      "VISA Visa ••4242 Expires 12/30 · saved +3% fee",
      "A new card or bank account Saved by Stripe. A card adds the 3% fee; a bank account has none",
    ]);
    expect(dialog().get<HTMLInputElement>(".bc-method input:checked").element.value).toBe(String(visa.id));
  });

  it("offers a new card alone where no bank account can be saved for autopay", async () => {
    await open({ ...autopayOn, status: "off", kinds: ["card"] });
    expect(rows()).toEqual([
      "VISA Visa ••4242 Expires 12/30 · saved +3% fee",
      "A new card Saved by Stripe. A card adds the 3% fee",
    ]);
  });
});
