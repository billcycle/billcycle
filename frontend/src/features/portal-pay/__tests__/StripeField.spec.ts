// SPDX-License-Identifier: Apache-2.0
import { flushPromises, mount, type VueWrapper } from "@vue/test-utils";
import { afterEach, beforeEach, describe, expect, it, vi } from "vitest";

import { readIn } from "@/__tests__/language";
import { fakeStripe, type FakeStripe } from "@/__tests__/stripe";
import type { PayMethod } from "@/features/portal-pay/api";
import StripeField from "@/features/portal-pay/components/StripeField.vue";
import { stripeFor, type ElementsOptions } from "@/features/portal-pay/stripe";

vi.mock("@/features/portal-pay/stripe", () => ({ stripeFor: vi.fn() }));

// The palette as styles/_brand.scss sets it, in each mode, and the page's font.
const palettes: Record<string, Record<string, string>> = {
  light: {
    "--bc-accent": "#2f5bff",
    "--bc-accent-wash": "#eaefff",
    "--bc-surface": "#ffffff",
    "--bc-fg": "#0e1017",
    "--bc-muted": "#596074",
    "--bc-danger": "#c4262e",
    "--bc-border": "#e0e2e9",
  },
  dark: {
    "--bc-accent": "#6e8bff",
    "--bc-accent-wash": "#1f243a",
    "--bc-surface": "#161924",
    "--bc-fg": "#ffffff",
    "--bc-muted": "#a1a7b8",
    "--bc-danger": "#ff6b6b",
    "--bc-border": "#272c3b",
  },
};
const mode = () => document.documentElement.getAttribute("data-bs-theme") ?? "light";

let fake: FakeStripe;
let wrapper: VueWrapper | null = null;
beforeEach(() => {
  fake = fakeStripe();
  vi.mocked(stripeFor).mockResolvedValue(fake.stripe);
  vi.spyOn(window, "getComputedStyle").mockImplementation(
    () =>
      ({
        getPropertyValue: (property: string) => palettes[mode()]![property] ?? "",
        fontFamily: "Inter, system-ui, sans-serif",
      }) as CSSStyleDeclaration,
  );
  document.documentElement.setAttribute("data-bs-theme", "light");
});
afterEach(() => {
  wrapper?.unmount();
  wrapper = null;
  vi.mocked(stripeFor).mockReset();
  vi.restoreAllMocks();
  document.documentElement.removeAttribute("data-bs-theme");
});

type Field = VueWrapper & { vm: { token: () => Promise<string | null>; ready: boolean } };
async function field(amount = 442364, currency = "USD", method: PayMethod = "card", saving = false): Promise<Field> {
  wrapper = mount(StripeField, {
    props: { method, publishableKey: "pk_test_51Pharbor", amount, currency, saving },
    attachTo: document.body,
  });
  await flushPromises();
  return wrapper as Field;
}
const opened = (): ElementsOptions => vi.mocked(fake.stripe.elements).mock.lastCall![0];

describe("Stripe's fields", () => {
  it("says it is opening until Stripe.js has loaded", async () => {
    vi.mocked(stripeFor).mockReturnValue(new Promise(() => {}));
    const w = await field();
    expect(w.get('[role="status"]').text()).toBe("Opening the card field…");
    expect(fake.stripe.elements).not.toHaveBeenCalled();
  });

  it("is in the page's language, by the name Stripe has for it", async () => {
    readIn("es-MX");
    await field();
    expect(opened().locale).toBe("es-419");
  });

  it("opens for what is to be paid, cards and their wallets, in the page's colours, and draws itself into the page", async () => {
    const w = await field();
    expect(stripeFor).toHaveBeenCalledWith("pk_test_51Pharbor");
    expect(opened()).toEqual({
      mode: "payment",
      amount: 442364,
      currency: "usd",
      allowedPaymentMethodTypes: ["card"],
      locale: "en",
      appearance: {
        theme: "stripe",
        labels: "above",
        variables: {
          fontFamily: "Inter, system-ui, sans-serif",
          fontSizeBase: "16px",
          borderRadius: "8px",
          colorPrimary: "#2f5bff",
          colorBackground: "#ffffff",
          colorText: "#0e1017",
          colorTextSecondary: "#596074",
          colorTextPlaceholder: "#596074",
          colorDanger: "#c4262e",
        },
        rules: {
          ".Input": { border: "1px solid #e0e2e9", boxShadow: "none", padding: "8px 12px", lineHeight: "1.4" },
          ".Input:focus": { border: "1px solid #2f5bff", boxShadow: "0 0 0 0.2rem rgba(47, 91, 255, 0.35)" },
          ".Input--invalid": { border: "1px solid #c4262e", boxShadow: "none" },
          ".Label": { fontSize: "14px", fontWeight: "600" },
          ".Error": { fontSize: "13px" },
          ".Tab": { border: "1px solid #e0e2e9", boxShadow: "none" },
          ".Tab--selected": {
            backgroundColor: "#eaefff",
            border: "1px solid #2f5bff",
            boxShadow: "0 0 0 1px #2f5bff",
          },
          ".TabLabel": { fontSize: "13px", fontWeight: "600" },
          ".TabLabel--selected": { color: "#2f5bff" },
          ".TabIcon--selected": { fill: "#2f5bff" },
        },
      },
      fonts: [
        {
          family: "Inter",
          src: expect.stringMatching(/^url\(http:\/\/[^)]+inter-latin-400-normal[^)]*\.woff2\)$/),
          weight: "400",
        },
        {
          family: "Inter",
          src: expect.stringMatching(/^url\(http:\/\/[^)]+inter-latin-600-normal[^)]*\.woff2\)$/),
          weight: "600",
        },
        {
          family: "Inter",
          src: expect.stringMatching(/^url\(http:\/\/[^)]+inter-latin-ext-400-normal[^)]*\.woff2\)$/),
          weight: "400",
          unicodeRange: "U+0100-02BA",
        },
        {
          family: "Inter",
          src: expect.stringMatching(/^url\(http:\/\/[^)]+inter-latin-ext-600-normal[^)]*\.woff2\)$/),
          weight: "600",
          unicodeRange: "U+0100-02BA",
        },
      ],
    });
    expect(fake.elements.create).toHaveBeenCalledWith("payment", {
      layout: "tabs",
      wallets: { applePay: "auto", googlePay: "auto", link: "never" },
    });
    const host = vi.mocked(fake.element.mount).mock.lastCall![0];
    expect(w.element.contains(host)).toBe(true);
    expect(w.find('[role="status"]').exists()).toBe(false);
  });

  it("is drawn on Stripe's dark theme in the dark, and again whenever the mode changes", async () => {
    document.documentElement.setAttribute("data-bs-theme", "dark");
    await field();
    expect(opened().appearance.theme).toBe("night");
    expect(opened().appearance.variables.colorBackground).toBe("#161924");
    document.documentElement.setAttribute("data-bs-theme", "light");
    await flushPromises();
    expect(fake.elements.update).toHaveBeenLastCalledWith({
      appearance: expect.objectContaining({
        theme: "stripe",
        variables: expect.objectContaining({ colorText: "#0e1017" }),
      }),
    });
  });

  it("leaves a colour that is not #rrggbb as it is for the ring", async () => {
    palettes.light!["--bc-accent"] = "blue";
    try {
      await field();
      expect(opened().appearance.rules[".Input:focus"]).toEqual({
        border: "1px solid blue",
        boxShadow: "0 0 0 0.2rem blue",
      });
    } finally {
      palettes.light!["--bc-accent"] = "#2f5bff";
    }
  });

  it("is told what is to be paid as it changes, but never nothing", async () => {
    const w = await field();
    await w.setProps({ amount: 50000 });
    expect(fake.elements.update).toHaveBeenLastCalledWith({ amount: 50000, currency: "usd" });
    await w.setProps({ amount: 0 });
    expect(fake.elements.update).toHaveBeenCalledTimes(1);
    await w.setProps({ amount: 0, currency: "EUR" });
    expect(fake.elements.update).toHaveBeenCalledTimes(1);
  });

  it("opens for something to be paid when there is nothing yet", async () => {
    await field(0);
    expect(opened().amount).toBe(1);
  });

  it("makes the confirmation token of the card typed, once Stripe has drawn the field", async () => {
    const w = await field();
    expect(w.vm.ready).toBe(false);
    fake.ready();
    expect(w.vm.ready).toBe(true);
    // Stripe is asked at once, within the press of Pay, or a browser would not let a wallet's sheet open.
    const made = w.vm.token();
    expect(fake.elements.submit).toHaveBeenCalledTimes(1);
    expect(await made).toBe("ctok_1Harbor");
    expect(fake.elements.submit).toHaveBeenCalledTimes(1);
    expect(fake.stripe.createConfirmationToken).toHaveBeenCalledWith({ elements: fake.elements });
    expect(w.find('[role="alert"]').exists()).toBe(false);
  });

  it("makes no token while the field opens, nor of a card typed wrong, and says what else went wrong", async () => {
    const w = await field();
    expect(await w.vm.token()).toBeNull();
    await flushPromises();
    expect(w.get('[role="alert"]').text()).toBe("The card field is still opening. Try again in a moment.");

    fake.ready();
    // Stripe marks what is typed wrong beside the card itself.
    vi.mocked(fake.elements.submit).mockResolvedValueOnce({
      error: { type: "validation_error", message: "Incomplete." },
    });
    expect(await w.vm.token()).toBeNull();
    await flushPromises();
    expect(w.find('[role="alert"]').exists()).toBe(false);

    vi.mocked(fake.elements.submit).mockResolvedValueOnce({ error: { type: "api_error", message: "Stripe is busy." } });
    expect(await w.vm.token()).toBeNull();
    await flushPromises();
    expect(w.get('[role="alert"]').text()).toBe("Stripe is busy.");

    vi.mocked(fake.elements.submit).mockResolvedValueOnce({ error: { type: "api_error" } });
    expect(await w.vm.token()).toBeNull();
    await flushPromises();
    expect(w.get('[role="alert"]').text()).toBe("Your card couldn't be checked. Try again.");

    vi.mocked(fake.stripe.createConfirmationToken).mockResolvedValueOnce({
      error: { type: "card_error", message: "Your card is not supported." },
    });
    expect(await w.vm.token()).toBeNull();
    await flushPromises();
    expect(w.get('[role="alert"]').text()).toBe("Your card is not supported.");

    vi.mocked(fake.stripe.createConfirmationToken).mockResolvedValueOnce({ error: { type: "api_error" } });
    expect(await w.vm.token()).toBeNull();
    await flushPromises();
    expect(w.get('[role="alert"]').text()).toBe("Your card couldn't be checked. Try again.");
  });

  it("says when Stripe.js could not be loaded, and tries again", async () => {
    vi.mocked(stripeFor).mockResolvedValueOnce(null);
    const w = await field();
    expect(w.get(".alert-danger").text()).toContain("The card field couldn't be loaded from Stripe.");
    expect(fake.stripe.elements).not.toHaveBeenCalled();
    await w.get(".alert-danger button").trigger("click");
    await flushPromises();
    expect(stripeFor).toHaveBeenCalledTimes(2);
    expect(fake.element.mount).toHaveBeenCalledTimes(1);
    expect(w.find(".alert-danger").exists()).toBe(false);
  });

  it("says when Stripe could not load the field itself, and opens it afresh to try again", async () => {
    const w = await field();
    fake.ready();
    fake.failToLoad();
    await flushPromises();
    expect(w.vm.ready).toBe(false);
    expect(w.get(".alert-danger").text()).toContain("The card field couldn't be loaded from Stripe.");
    await w.get(".alert-danger button").trigger("click");
    await flushPromises();
    expect(fake.element.destroy).toHaveBeenCalledTimes(1);
    expect(fake.element.mount).toHaveBeenCalledTimes(2);
  });

  it("lets go of the field when it goes, and no longer follows the mode", async () => {
    const w = await field();
    w.unmount();
    wrapper = null;
    expect(fake.element.destroy).toHaveBeenCalledTimes(1);
    document.documentElement.setAttribute("data-bs-theme", "dark");
    await flushPromises();
    expect(fake.elements.update).not.toHaveBeenCalled();
  });

  it("opens a bank account's field for US bank accounts alone, checked by signing in to the bank", async () => {
    const w = await field(429480, "USD", "bank_account");
    expect(opened()).toMatchObject({
      mode: "payment",
      amount: 429480,
      currency: "usd",
      allowedPaymentMethodTypes: ["us_bank_account"],
      paymentMethodOptions: { us_bank_account: { verification_method: "instant" } },
      appearance: { theme: "stripe", labels: "above" },
    });
    expect(fake.bank.elements.create).toHaveBeenCalledWith("payment", {
      layout: "tabs",
      wallets: { applePay: "never", googlePay: "never", link: "never" },
    });
    expect(w.element.contains(vi.mocked(fake.bank.element.mount).mock.lastCall![0])).toBe(true);
    expect(fake.element.mount).not.toHaveBeenCalled();
    fake.bank.ready();
    expect(await w.vm.token()).toBe("ctok_1HarborBank");
    expect(fake.stripe.createConfirmationToken).toHaveBeenCalledWith({ elements: fake.bank.elements });
  });

  it.each([
    ["card" as const, ["card"], undefined],
    ["bank_account" as const, ["us_bank_account"], { us_bank_account: { verification_method: "instant" } }],
  ])("opens to save a %s with nothing to pay, and is told of no amount after", async (method, types, options) => {
    const w = await field(0, "USD", method, true);
    expect(opened()).toMatchObject({ mode: "setup", currency: "usd", allowedPaymentMethodTypes: types });
    // Neither wallet, whose number is its device's, for autopay to charge.
    const { elements } = method === "card" ? fake : fake.bank;
    expect(elements.create).toHaveBeenCalledWith("payment", {
      layout: "tabs",
      wallets: { applePay: "never", googlePay: "never", link: "never" },
    });
    expect(opened()).not.toHaveProperty("amount");
    expect(opened().paymentMethodOptions).toEqual(options);
    await w.setProps({ amount: 5000 });
    expect(fake.elements.update).not.toHaveBeenCalled();
    expect(fake.bank.elements.update).not.toHaveBeenCalled();
  });

  it("says a bank account's field is opening in its own words", async () => {
    vi.mocked(stripeFor).mockReturnValue(new Promise(() => {}));
    const w = await field(429480, "USD", "bank_account");
    expect(w.get('[role="status"]').text()).toBe("Opening the bank account field…");
  });

  it("says what went wrong with a bank account's field in its own words", async () => {
    vi.mocked(stripeFor).mockResolvedValueOnce(null);
    const w = await field(429480, "USD", "bank_account");
    expect(w.get(".alert-danger").text()).toContain("The bank account field couldn't be loaded from Stripe.");
    await w.get(".alert-danger button").trigger("click");
    await flushPromises();
    expect(await w.vm.token()).toBeNull();
    await flushPromises();
    expect(w.get('[role="alert"]').text()).toBe("The bank account field is still opening. Try again in a moment.");
    fake.bank.ready();
    vi.mocked(fake.bank.elements.submit).mockResolvedValueOnce({ error: { type: "api_error" } });
    expect(await w.vm.token()).toBeNull();
    await flushPromises();
    expect(w.get('[role="alert"]').text()).toBe("Your bank account couldn't be checked. Try again.");
  });

  it("opens nothing when it goes before Stripe.js has loaded", async () => {
    let loaded!: (s: typeof fake.stripe) => void;
    vi.mocked(stripeFor).mockReturnValue(new Promise((resolve) => (loaded = resolve)));
    const w = await field();
    w.unmount();
    wrapper = null;
    loaded(fake.stripe);
    await flushPromises();
    expect(fake.stripe.elements).not.toHaveBeenCalled();
  });
});
