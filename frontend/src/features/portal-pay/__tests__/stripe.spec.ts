// SPDX-License-Identifier: Apache-2.0
import { afterEach, beforeEach, describe, expect, it, vi } from "vitest";

import type { Stripe, StripeOptions } from "@/features/portal-pay/stripe";

// Each test has a loader of its own, with nothing loaded or made yet.
let loader: typeof import("@/features/portal-pay/stripe");
beforeEach(async () => {
  vi.resetModules();
  loader = await import("@/features/portal-pay/stripe");
});
afterEach(() => {
  delete window.Stripe;
  for (const tag of tags()) {
    tag.remove();
  }
});

// tags are the script tags the loader has put in the page. The test's browser never fetches them: each test says
// whether one loaded.
const tags = () => [...document.head.querySelectorAll<HTMLScriptElement>("script")];
const stripeOf = (key: string) => ({ key }) as unknown as Stripe;

describe("loading Stripe.js", () => {
  it("loads Stripe's endive release from js.stripe.com once, and makes one Stripe for each key", async () => {
    const make = vi.fn<(key: string, options: StripeOptions) => Stripe>(stripeOf);
    const first = loader.stripeFor("pk_test_1");
    const again = loader.stripeFor("pk_test_1");
    expect(tags().map((t) => [t.src, t.async])).toEqual([["https://js.stripe.com/endive/stripe.js", true]]);
    window.Stripe = make;
    tags()[0]!.dispatchEvent(new Event("load"));
    expect(await first).toEqual({ key: "pk_test_1" });
    expect(await again).toBe(await first);
    // Another key, as the settings may change it while the page is open, makes another, from the script loaded.
    expect(await loader.stripeFor("pk_test_2")).toEqual({ key: "pk_test_2" });
    // Neither lays Stripe's testing assistant over the page, which test keys would bring with them.
    const plain = { developerTools: { assistant: { enabled: false } } };
    expect(make.mock.calls).toEqual([
      ["pk_test_1", plain],
      ["pk_test_2", plain],
    ]);
    expect(tags()).toHaveLength(1);
  });

  it("loads the script once for two keys asked for while it loads", async () => {
    const [first, second] = [loader.stripeFor("pk_test_1"), loader.stripeFor("pk_test_2")];
    expect(tags()).toHaveLength(1);
    window.Stripe = vi.fn(stripeOf);
    tags()[0]!.dispatchEvent(new Event("load"));
    expect(await Promise.all([first, second])).toEqual([{ key: "pk_test_1" }, { key: "pk_test_2" }]);
    expect(tags()).toHaveLength(1);
  });

  it("uses Stripe.js already in the page", async () => {
    window.Stripe = vi.fn(stripeOf);
    expect(await loader.stripeFor("pk_test_1")).toEqual({ key: "pk_test_1" });
    expect(tags()).toHaveLength(0);
  });

  it("answers null when the script cannot be loaded, and loads it afresh the next time", async () => {
    const first = loader.stripeFor("pk_test_1");
    tags()[0]!.dispatchEvent(new Event("error"));
    expect(await first).toBeNull();
    expect(tags()).toHaveLength(0);
    const second = loader.stripeFor("pk_test_1");
    expect(tags()).toHaveLength(1);
    window.Stripe = vi.fn(stripeOf);
    tags()[0]!.dispatchEvent(new Event("load"));
    expect(await second).toEqual({ key: "pk_test_1" });
  });

  it("answers null when the script ran without making Stripe", async () => {
    const first = loader.stripeFor("pk_test_1");
    tags()[0]!.dispatchEvent(new Event("load"));
    expect(await first).toBeNull();
  });

  it("answers null for a key Stripe refuses, and asks Stripe again the next time", async () => {
    window.Stripe = vi.fn(() => {
      throw new Error("Invalid API key");
    });
    expect(await loader.stripeFor("pk_nope")).toBeNull();
    expect(await loader.stripeFor("pk_nope")).toBeNull();
    expect(window.Stripe).toHaveBeenCalledTimes(2);
  });
});
