// SPDX-License-Identifier: Apache-2.0
import { describe, expect, it } from "vitest";
import { createApp, defineComponent, h } from "vue";

import { i18n } from "@/i18n";
import { useCustomerWords } from "@/features/customers/composables/useCustomerWords";

import { harbor, juniper } from "./customers";

// The words, as a page that uses them has them.
function words(): ReturnType<typeof useCustomerWords> {
  let got: ReturnType<typeof useCustomerWords> | null = null;
  const app = createApp(
    defineComponent({
      setup() {
        got = useCustomerWords();
        return () => h("div");
      },
    }),
  );
  app.use(i18n);
  app.mount(document.createElement("div"));
  return got!;
}

describe("a customer's facts in words", () => {
  it("say where they are, and their address as it prints", () => {
    const w = words();
    expect(w.place(harbor)).toBe("Portland, ME");
    expect(w.place({ city: "", region: "ME", country: "US" })).toBe("ME");
    expect(w.place(juniper)).toBe("");
    expect(w.addressLines(harbor)).toEqual(["88 Commercial Street", "Suite 2", "Portland, ME 04101", "United States"]);
    expect(w.addressLines({ ...juniper, postcode: "SW1A 1AA", country: "GB" })).toEqual(["SW1A 1AA", "United Kingdom"]);
    expect(w.addressLines(juniper)).toEqual([]);
  });

  it("name a country by its code, and say a code nobody knows as it is", () => {
    const w = words();
    expect(w.country("CA")).toBe("Canada");
    expect(w.country("")).toBe("");
    expect(w.country("not a code")).toBe("not a code");
  });

  it("say terms, a currency and a language, by their codes when the words have no name for them", () => {
    const w = words();
    expect(w.terms(0)).toBe("Due on receipt");
    expect(w.terms(30)).toBe("Net 30");
    expect(w.currency("CAD")).toBe("Canadian dollar (CAD)");
    expect(w.currency("XTS")).toBe("XTS");
    expect(w.language("en")).toBe("English");
    expect(w.language("zh-CN")).toBe("简体中文");
    expect(w.language("tlh")).toBe("tlh");
  });
});
