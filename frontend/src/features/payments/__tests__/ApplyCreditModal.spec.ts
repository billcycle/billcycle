// SPDX-License-Identifier: Apache-2.0
import { DOMWrapper, flushPromises, mount, type VueWrapper } from "@vue/test-utils";
import { afterEach, beforeEach, describe, expect, it, vi } from "vitest";

import { answer, sent, type Answers } from "@/__tests__/answer";
import { json } from "@/__tests__/staff";
import type { Applied, Credit } from "@/features/payments/api";
import ApplyCreditModal from "@/features/payments/components/ApplyCreditModal.vue";

const fetchMock = vi.fn<typeof fetch>();
beforeEach(() => {
  vi.stubGlobal("fetch", fetchMock);
});
let wrapper: VueWrapper | null = null;
afterEach(() => {
  wrapper?.unmount();
  wrapper = null;
  fetchMock.mockReset();
  vi.unstubAllGlobals();
  document.body.innerHTML = "";
});

const APPLY = "POST /admin/payments/credit";
// Summit Peak HOA's account credit: $150.00, held on two payments, the first received first.
const credit: Credit = {
  amount: 15000,
  currency: "USD",
  from: [
    {
      number: "PAY-2026-0012",
      received_on: "2026-11-14",
      credit_note: false,
      issued_on: "",
      reason: "",
      amount: 10000,
    },
    { number: "PAY-2026-0015", received_on: "2026-11-20", credit_note: false, issued_on: "", reason: "", amount: 5000 },
  ],
};
// The invoice as $120.00 of credit left it: paid.
const applied: Applied = {
  number: "INV-2026-0432",
  status: "paid",
  amount_paid: 12000,
  amount_credit: 12000,
  balance: 0,
  paid_on: "2026-12-08",
};
const refused =
  (error: string, field?: string, status = 422, code = "validation_failed") =>
  () =>
    json({ error, code, details: field ? { field } : {} }, status);

// once is when the window next says it has opened or closed: Bootstrap takes a moment over each.
async function once(el: Element, event: "shown.bs.modal" | "hidden.bs.modal"): Promise<void> {
  await new Promise<void>((resolve) => el.addEventListener(event, () => resolve(), { once: true }));
  await flushPromises();
}
const win = () => new DOMWrapper(document.body.querySelector<HTMLElement>(".modal")!);
const amountField = () => win().get<HTMLInputElement>(".modal-body input");
const applyButton = () => win().get<HTMLButtonElement>('.modal-footer button[type="submit"]');
const lines = () =>
  win()
    .findAll(".bc-row-line")
    .map((l) => l.text());
const cancel = () =>
  win()
    .findAll(".modal-footer button")
    .find((b) => b.text() === "Cancel")!;

// The window over Summit Peak HOA's invoice for $120.00, nothing of it clearing.
const over = {
  number: "INV-2026-0432",
  customer: "Summit Peak HOA",
  credit,
  balance: 12000,
  clearing: 0,
  payable: 12000,
  currency: "USD",
};
async function open(answers: Answers = { [APPLY]: applied }, more: Partial<typeof over> = {}) {
  answer(fetchMock, answers);
  wrapper = mount(ApplyCreditModal, { props: { open: false, ...over, ...more }, attachTo: document.body });
  const shown = once(win().element, "shown.bs.modal");
  await wrapper.setProps({ open: true });
  await shown;
  return wrapper;
}

describe("the window that applies account credit", () => {
  it("says how much credit there is and where it came from, starting with all the invoice owes, as drawn", async () => {
    await open();
    expect(win().get(".modal-title").text()).toBe("Apply account credit");
    expect(win().get(".modal-body p").text()).toBe(
      "Summit Peak HOA has $150.00 of credit from PAY-2026-0012 and PAY-2026-0015.",
    );
    expect(win().get(".modal-body label").text()).toBe("Apply to INV-2026-0432");
    expect(win().get(".input-group-text").text()).toBe("$");
    expect(amountField().element.value).toBe("120.00");
    expect(win().get(".form-text").text()).toBe("Balance $120.00. What is left stays as credit for the next invoice.");
    expect(amountField().attributes("aria-describedby")).toBe(win().get(".form-text").attributes("id"));
    expect(lines()).toEqual(["Credit left after$30.00", "Invoice balance after$0.00"]);
    expect(
      win()
        .findAll(".modal-footer button")
        .map((b) => b.text()),
    ).toEqual(["Cancel", "Apply $120.00"]);
    expect(applyButton().classes()).toContain("btn-primary");
  });

  it("starts with all the credit when the invoice can take more, and says what a bank payment still clearing brings", async () => {
    await open(undefined, { balance: 50000, clearing: 20000, payable: 30000 });
    expect(amountField().element.value).toBe("150.00");
    expect(win().get(".form-text").text()).toBe(
      "Balance $500.00, $200.00 of it clearing. What is left stays as credit for the next invoice.",
    );
    expect(lines()).toEqual(["Credit left after$0.00", "Invoice balance after$350.00"]);
  });

  it("applies the amount typed, and says so once the window has closed", async () => {
    const w = await open();
    await amountField().setValue("50");
    expect(lines()).toEqual(["Credit left after$100.00", "Invoice balance after$70.00"]);
    expect(applyButton().text()).toBe("Apply $50.00");
    const hidden = once(win().element, "hidden.bs.modal");
    await win().get("form").trigger("submit");
    await flushPromises();
    expect(sent(fetchMock, APPLY)).toEqual({ invoice: "INV-2026-0432", amount: 5000 });
    expect(w.emitted("applied")).toBeUndefined();
    await hidden;
    expect(w.emitted("applied")).toEqual([[applied, 5000]]);
  });

  it("waits for an amount it can apply, and says when it is more than there is room for", async () => {
    await open();
    for (const typed of ["fifty", "0", ""]) {
      await amountField().setValue(typed);
      expect(applyButton().element.disabled).toBe(true);
      expect(applyButton().text()).toBe("Apply");
      expect(lines()).toEqual(["Credit left after$150.00", "Invoice balance after$120.00"]);
      // Enter in the field sends nothing until there is an amount to apply.
      await win().get("form").trigger("submit");
      await flushPromises();
      expect(fetchMock).not.toHaveBeenCalled();
    }
    await amountField().setValue("120.01");
    expect(applyButton().element.disabled).toBe(true);
    expect(amountField().classes()).toContain("is-invalid");
    expect(win().get(".invalid-feedback").text()).toBe("No more than $120.00 can be applied.");
    expect(lines()).toEqual(["Credit left after$150.00", "Invoice balance after$120.00"]);
    await amountField().setValue("120");
    expect(win().find(".invalid-feedback").exists()).toBe(false);
  });

  it("says what the server refuses under the amount until it is changed, and anything else below it all", async () => {
    await open({
      [APPLY]: refused("Summit Peak HOA has $100.00 of credit, so no more than that can be applied.", "amount"),
    });
    await win().get("form").trigger("submit");
    await flushPromises();
    expect(win().get(".invalid-feedback").text()).toBe(
      "Summit Peak HOA has $100.00 of credit, so no more than that can be applied.",
    );
    expect(win().find(".alert-danger").exists()).toBe(false);
    await amountField().setValue("100");
    expect(win().find(".invalid-feedback").exists()).toBe(false);

    wrapper!.unmount();
    document.body.innerHTML = "";
    fetchMock.mockReset();
    await open({
      [APPLY]: refused("INV-2026-0432 is not owed, so no credit can be applied to it.", undefined, 409, "conflict"),
    });
    await win().get("form").trigger("submit");
    await flushPromises();
    expect(win().get(".alert-danger").text()).toBe("INV-2026-0432 is not owed, so no credit can be applied to it.");
    expect(win().find(".invalid-feedback").exists()).toBe(false);
  });

  it("applies once however often it is asked while applying", async () => {
    let release: (r: Response) => void = () => {};
    const w = await open({
      [APPLY]: () => new Promise<Response>((resolve) => (release = resolve)) as unknown as Response,
    });
    await win().get("form").trigger("submit");
    expect(applyButton().element.disabled).toBe(true);
    expect(applyButton().text()).toBe("Applying…");
    await win().get("form").trigger("submit");
    expect(fetchMock).toHaveBeenCalledTimes(1);
    const hidden = once(win().element, "hidden.bs.modal");
    release(json(applied));
    await flushPromises();
    await hidden;
    expect(w.emitted("applied")).toEqual([[applied, 12000]]);
  });

  // Cancel, Escape and a click beside the window still close it while the credit is being applied. It is applied all
  // the same, and the window tells of it when the answer comes, or the invoice's page would offer the credit again.
  it("tells of credit applied after the window was closed while it was being applied", async () => {
    let give: (r: Response) => void = () => {};
    const waiting = new Promise<Response>((resolve) => (give = resolve));
    const w = await open({ [APPLY]: () => waiting as unknown as Response });
    await win().get("form").trigger("submit");
    await flushPromises();
    const hidden = once(win().element, "hidden.bs.modal");
    await cancel().trigger("click");
    await hidden;
    expect(w.emitted("applied")).toBeUndefined();
    give(json(applied));
    await flushPromises();
    expect(w.emitted("applied")).toEqual([[applied, 12000]]);
  });

  it("starts afresh each time it opens: the most it can apply, nothing said", async () => {
    const w = await open({ [APPLY]: refused("Nope.", "amount") });
    await amountField().setValue("10");
    await win().get("form").trigger("submit");
    await flushPromises();
    expect(win().find(".invalid-feedback").exists()).toBe(true);
    const hidden = once(win().element, "hidden.bs.modal");
    await cancel().trigger("click");
    await hidden;
    await w.setProps({ open: false });
    const shown = once(win().element, "shown.bs.modal");
    await w.setProps({ open: true });
    await shown;
    expect(amountField().element.value).toBe("120.00");
    expect(win().find(".invalid-feedback").exists()).toBe(false);
    expect(w.emitted("applied")).toBeUndefined();
  });
});
