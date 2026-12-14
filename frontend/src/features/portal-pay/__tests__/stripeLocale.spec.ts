// SPDX-License-Identifier: Apache-2.0
import { describe, expect, it } from "vitest";

import { stripeLocale } from "@/features/portal-pay/stripeLocale";

describe("the page's locale as Stripe names it", () => {
  it.each([
    ["en", "en"],
    ["en-CA", "en"],
    ["de", "de"],
    ["de-AT", "de"],
    ["es", "es"],
    ["es-ES", "es"],
    ["es-MX", "es-419"],
    ["fr", "fr"],
    ["fr-BE", "fr"],
    ["fr-CA", "fr-CA"],
    ["it-CH", "it"],
    ["nl-BE", "nl"],
    ["pl", "pl"],
    ["pt-BR", "pt-BR"],
    ["ko", "ko"],
    ["ja-JP", "ja"],
    ["zh-CN", "zh"],
  ])("says %s as %s", (locale, theirs) => {
    expect(stripeLocale(locale)).toBe(theirs);
  });
});
