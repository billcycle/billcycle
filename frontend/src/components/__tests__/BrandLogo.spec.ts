// SPDX-License-Identifier: Apache-2.0
import { flushPromises, mount } from "@vue/test-utils";
import { afterEach, beforeEach, describe, expect, it, vi } from "vitest";

import { billCycle, northeast } from "@/__tests__/brand";
import { json } from "@/__tests__/staff";
import BrandLogo from "@/components/BrandLogo.vue";
import { useBusinessStore, type Brand } from "@/stores/business";

const fetchMock = vi.fn<typeof fetch>();
beforeEach(() => vi.stubGlobal("fetch", fetchMock));
afterEach(() => {
  fetchMock.mockReset();
  vi.unstubAllGlobals();
});

// logo draws the logo on a page that wears the business's look (branded) or BillCycle's, once the server has said how
// the business looks.
async function logo(brand: Brand | null, branded = true, large = false) {
  fetchMock.mockResolvedValue(
    json({ name: "Northeast Web Co.", email: "", phone: "", version: "1.0.0", site: "", brand }),
  );
  const business = useBusinessStore();
  business.init("/business", branded);
  await business.load();
  const wrapper = mount(BrandLogo, { props: { large } });
  await flushPromises();
  return wrapper;
}

describe("the logo at the top of the site's pages", () => {
  it("is the business's own, with its light version for dark pages, named for the business", async () => {
    const w = await logo(northeast);
    expect(w.classes()).toEqual(["bc-own-logo"]);
    const [light, dark] = w.findAll("img");
    expect(light!.attributes()).toMatchObject({ src: northeast.logo, class: "for-light", alt: "Northeast Web Co." });
    expect(dark!.attributes()).toMatchObject({ src: northeast.logo_dark, class: "for-dark", alt: "Northeast Web Co." });
  });

  it("stands on a white tile on dark pages when the business has no light version", async () => {
    const w = await logo({ ...northeast, logo_dark: "" });
    expect(w.classes()).toEqual(["bc-own-logo", "tiled"]);
    expect(w.findAll("img").map((i) => i.attributes("src"))).toEqual([northeast.logo]);
  });

  it.each([
    { what: "before the business has a logo", brand: billCycle, branded: true },
    { what: "when the server could not say", brand: null, branded: true },
    { what: "on admin's page", brand: northeast, branded: false },
  ])("is BillCycle's $what", async ({ brand, branded }) => {
    const w = await logo(brand, branded);
    expect(w.classes()).toEqual(["bc-logo"]);
    expect(w.find("img").exists()).toBe(false);
  });

  it("is BillCycle's large one over a bare page's card", async () => {
    const w = await logo(billCycle, true, true);
    expect(w.classes()).toEqual(["bc-logo", "lg"]);
  });
});
