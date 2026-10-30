// SPDX-License-Identifier: Apache-2.0
import { flushPromises, mount, type VueWrapper } from "@vue/test-utils";
import { afterEach, beforeEach, describe, expect, it, vi } from "vitest";
import { createMemoryHistory, createRouter } from "vue-router";

import { answer, asked, sent, type Answers } from "@/__tests__/answer";
import { json } from "@/__tests__/staff";
import type { PayPalOrder } from "@/features/portal-pay/api";
import DevPayPalView from "@/features/portal-pay/DevPayPalView.vue";
import { leaveFor } from "@/utils/leave";

vi.mock("@/utils/leave", () => ({ leaveFor: vi.fn() }));

const fetchMock = vi.fn<typeof fetch>();
beforeEach(() => vi.stubGlobal("fetch", fetchMock));
let wrapper: VueWrapper | null = null;
afterEach(() => {
  wrapper?.unmount();
  wrapper = null;
  fetchMock.mockReset();
  vi.mocked(leaveFor).mockClear();
  vi.unstubAllGlobals();
});

const ORDER = "/dev/paypal/5O190127TN364715T";
const ANSWERS = `POST ${ORDER}/answers`;
const BACK = "https://billing.fjord.example/pay?paying=ref-harbor-0406";

// The drawing's two invoices, paid with PayPal's 3.5% fee: an order waiting for the payer's answer.
const harbor = (more: Partial<PayPalOrder> = {}): PayPalOrder => ({
  token: "5O190127TN364715T",
  amount: 444512,
  currency: "USD",
  description: "Invoices INV-2026-0406, INV-2026-0435",
  business: "Fjord Works",
  open: true,
  saving: false,
  ...more,
});

async function open(answers: Answers): Promise<VueWrapper> {
  answer(fetchMock, answers);
  const router = createRouter({
    history: createMemoryHistory(),
    routes: [{ path: "/stand-in/paypal/:token", name: "dev-paypal", component: DevPayPalView }],
  });
  await router.push("/stand-in/paypal/5O190127TN364715T");
  wrapper = mount({ template: "<RouterView />" }, { global: { plugins: [router] } });
  await flushPromises();
  return wrapper;
}

const buttons = (w: VueWrapper) => w.findAll(".d-grid button");
const button = (w: VueWrapper, name: string) => buttons(w).find((b) => b.text() === name)!;

describe("the PayPal stand-in's page", () => {
  it("says who asks for how much, and for what, and offers PayPal's answers", async () => {
    const w = await open({ [`GET ${ORDER}`]: harbor() });
    expect(w.get("h1").text()).toBe("Pay with PayPal");
    expect(w.get(".bc-entry-icon i").classes()).toContain("bi-paypal");
    expect(w.get(".card-body > p").text()).toBe(
      "Fjord Works asks for $4,445.12, for Invoices INV-2026-0406, INV-2026-0435.",
    );
    const payer = w.get<HTMLInputElement>("input[type=email]");
    expect(w.get(`label[for="${payer.attributes("id")}"]`).text()).toBe("PayPal account");
    expect(payer.attributes("placeholder")).toBe("payer@paypal.example");
    expect(w.get(`#${payer.attributes("aria-describedby")}`).text()).toBe(
      "An address that starts with action@ is asked to approve again once back.",
    );
    expect(buttons(w).map((b) => b.text())).toEqual(["Approve", "Decline", "Leave pending", "Cancel"]);
    expect(button(w, "Approve").classes()).toContain("btn-primary");
    expect(w.get("p.small").text()).toBe(
      "This stands in for PayPal's own page on a development server. No real money moves.",
    );
  });

  it("says only what is asked for before the business has a name", async () => {
    const w = await open({ [`GET ${ORDER}`]: harbor({ business: "" }) });
    expect(w.get(".card-body > p").text()).toBe(
      "You are asked for $4,445.12, for Invoices INV-2026-0406, INV-2026-0435.",
    );
  });

  it.each([
    ["Approve", "approve"],
    ["Decline", "decline"],
    ["Leave pending", "pending"],
    ["Cancel", "cancel"],
  ])("answers %s for the payer, then goes where PayPal would send them", async (name, said) => {
    let reply!: (r: Response) => void;
    const w = await open({
      [`GET ${ORDER}`]: harbor(),
      [ANSWERS]: () => new Promise<Response>((r) => (reply = r)),
    });
    await w.get("input[type=email]").setValue("  office@harborpine.example ");
    await button(w, name).trigger("click");
    // While the answer is out, its button waits and none can be pressed twice.
    expect(button(w, name).find(".spinner-border").exists()).toBe(true);
    expect(buttons(w).every((b) => b.attributes("disabled") !== undefined)).toBe(true);
    reply(json({ to: BACK }));
    await flushPromises();
    expect(sent(fetchMock, ANSWERS)).toEqual({ answer: said, payer: "office@harborpine.example" });
    expect(leaveFor).toHaveBeenCalledWith(BACK);
    // The browser is on its way, so nothing can be answered again.
    expect(buttons(w).every((b) => b.attributes("disabled") !== undefined)).toBe(true);
  });

  it("pays from the stand-in's own account while no other is typed", async () => {
    const w = await open({ [`GET ${ORDER}`]: harbor(), [ANSWERS]: { to: BACK } });
    await button(w, "Approve").trigger("click");
    await flushPromises();
    expect(sent(fetchMock, ANSWERS)).toEqual({ answer: "approve", payer: "" });
  });

  it("says an answer the server refused in its words, and can be answered again", async () => {
    const w = await open({
      [`GET ${ORDER}`]: harbor(),
      [ANSWERS]: () =>
        json(
          {
            error: "PayPal's stand-in has no such order. It forgets them when the server stops.",
            code: "not_found",
            details: {},
          },
          404,
        ),
    });
    await button(w, "Approve").trigger("click");
    await flushPromises();
    expect(leaveFor).not.toHaveBeenCalled();
    expect(w.get(".alert-danger").text()).toBe(
      "PayPal's stand-in has no such order. It forgets them when the server stops.",
    );
    expect(buttons(w).every((b) => b.attributes("disabled") === undefined)).toBe(true);
  });

  it("only goes back for an order answered already", async () => {
    const w = await open({ [`GET ${ORDER}`]: harbor({ open: false }), [ANSWERS]: { to: BACK } });
    expect(w.get(".card-body > p").text()).toBe("This payment has been answered already.");
    expect(w.find("input").exists()).toBe(false);
    expect(buttons(w).map((b) => b.text())).toEqual(["Go back"]);
    await button(w, "Go back").trigger("click");
    await flushPromises();
    expect(sent(fetchMock, ANSWERS)).toEqual({ answer: "approve", payer: "" });
    expect(leaveFor).toHaveBeenCalledWith(BACK);
  });

  it("says why it could not go back, and can be asked again", async () => {
    const w = await open({
      [`GET ${ORDER}`]: harbor({ open: false }),
      [ANSWERS]: () => json({ error: "internal error", code: "internal_error" }, 500),
    });
    await button(w, "Go back").trigger("click");
    await flushPromises();
    expect(leaveFor).not.toHaveBeenCalled();
    expect(w.get(".alert-danger").text()).toBe("Something went wrong on the server. Try again in a moment.");
    expect(button(w, "Go back").attributes("disabled")).toBeUndefined();
  });

  it("says an order the stand-in does not have in the server's words", async () => {
    const w = await open({
      [`GET ${ORDER}`]: () =>
        json(
          {
            error: "PayPal's stand-in has no such order. It forgets them when the server stops.",
            code: "not_found",
            details: {},
          },
          404,
        ),
    });
    expect(asked(fetchMock)).toEqual([`GET ${ORDER}`]);
    expect(w.find("h1").exists()).toBe(false);
    expect(w.get(".alert-danger").text()).toBe(
      "PayPal's stand-in has no such order. It forgets them when the server stops.",
    );
  });
});

// Blue Heron Inn saving their PayPal account: nothing is paid, so there is no amount.
const saving = (more: Partial<PayPalOrder> = {}): PayPalOrder =>
  harbor({ amount: 0, currency: "", description: "", saving: true, ...more });
const SAVED = "https://billing.fjord.example/payment-methods?saving=ref-blue-heron&approval_token_id=5O190127TN364715T";

describe("the PayPal stand-in's page, saving an account", () => {
  it("says who asks to charge the account, with nothing paid, and offers the answers a saving has", async () => {
    const w = await open({ [`GET ${ORDER}`]: saving(), [ANSWERS]: { to: SAVED } });
    expect(w.get("h1").text()).toBe("Save with PayPal");
    expect(w.get(".card-body > p").text()).toBe(
      "Fjord Works asks to charge this PayPal account when you pay. Nothing is charged now.",
    );
    const payer = w.get<HTMLInputElement>("input[type=email]");
    expect(w.get(`#${payer.attributes("aria-describedby")}`).text()).toBe(
      "An address that starts with declined@ is declined when it pays, and one that starts with action@ is asked to approve its payments again.",
    );
    expect(buttons(w).map((b) => b.text())).toEqual(["Approve", "Decline", "Cancel"]);
    await payer.setValue("stay@blueheroninn.example");
    await button(w, "Approve").trigger("click");
    await flushPromises();
    expect(sent(fetchMock, ANSWERS)).toEqual({ answer: "approve", payer: "stay@blueheroninn.example" });
    expect(leaveFor).toHaveBeenCalledWith(SAVED);
  });

  it("says only what is asked before the business has a name, and only goes back once answered", async () => {
    let w = await open({ [`GET ${ORDER}`]: saving({ business: "" }) });
    expect(w.get(".card-body > p").text()).toBe(
      "You are asked to let this PayPal account be charged when you pay. Nothing is charged now.",
    );
    w.unmount();
    w = await open({ [`GET ${ORDER}`]: saving({ open: false }), [ANSWERS]: { to: SAVED } });
    expect(w.get(".card-body > p").text()).toBe("This PayPal account has been answered already.");
    expect(buttons(w).map((b) => b.text())).toEqual(["Go back"]);
  });
});
