// SPDX-License-Identifier: Apache-2.0
import { flushPromises, mount, type VueWrapper } from "@vue/test-utils";
import { createPinia, setActivePinia } from "pinia";
import { afterEach, beforeEach, describe, expect, it, vi } from "vitest";
import { createMemoryHistory, createRouter } from "vue-router";

import { northeast } from "@/__tests__/brand";
import { json } from "@/__tests__/staff";
import BarePage from "@/components/BarePage.vue";
import { type Business, firstStart, useBusinessStore } from "@/stores/business";

const fetchMock = vi.fn<typeof fetch>();
beforeEach(() => vi.stubGlobal("fetch", fetchMock));
afterEach(() => {
  fetchMock.mockReset();
  vi.unstubAllGlobals();
});

const larkspur: Business = {
  name: "Larkspur Studio",
  email: "accounts@larkspur.example",
  phone: "(802) 555-0188",
  version: "1.0.0",
  site: "billing.fjord.example",
  time_zone: "",
  brand: null,
  portal: firstStart,
  notice: "",
  can_pay: false,
};

const router = () =>
  createRouter({
    history: createMemoryHistory(),
    routes: ["/", "/sign-in"].map((path) => ({ path, component: { template: "<p/>" } })),
  });

// The line of a bare page's foot, once the server has answered what it knows of the business. The colour menu beside
// it keeps its choices in the page, hidden until it opens, so its words are left out, and so is Powered by.
function line(wrapper: VueWrapper): string {
  const span = wrapper.find("footer > span:not(.bc-logo)");
  return span.exists() ? span.text() : "";
}

// Each foot is on a page of its own, with stores of its own, since a page asks for the facts only once.
async function foot(facts: Business, kind?: "contact" | "version" | "business"): Promise<string> {
  setActivePinia(createPinia());
  fetchMock.mockResolvedValue(json(facts));
  useBusinessStore().init("/business");
  const wrapper = mount(BarePage, { props: kind ? { foot: kind } : {}, global: { plugins: [router()] } });
  await flushPromises();
  return line(wrapper);
}

describe("the foot of a bare page", () => {
  it("says the business's name and how to reach it, unless told otherwise", async () => {
    expect(await foot(larkspur)).toBe("Larkspur Studio · accounts@larkspur.example · (802) 555-0188");
  });

  it("leaves out what the business has not given", async () => {
    expect(await foot({ ...larkspur, phone: "" })).toBe("Larkspur Studio · accounts@larkspur.example");
  });

  it("says which BillCycle this is, on setup", async () => {
    expect(await foot(larkspur, "version")).toBe("BillCycle 1.0.0");
  });

  it("says the business and which BillCycle it runs, on staff's ways in", async () => {
    expect(await foot(larkspur, "business")).toBe("Larkspur Studio · BillCycle 1.0.0");
  });

  it("says which BillCycle this is until the business has a name", async () => {
    const before = {
      name: "",
      email: "",
      phone: "",
      version: "1.0.0",
      site: "billing.fjord.example",
      time_zone: "",
      brand: null,
      portal: firstStart,
      notice: "",
      can_pay: false,
    };
    expect(await foot(before)).toBe("BillCycle 1.0.0");
    expect(await foot(before, "business")).toBe("BillCycle 1.0.0");
    expect(await foot({ ...before, version: "", site: "billing.fjord.example" }, "version")).toBe("BillCycle");
  });

  it("keeps the colour mode within reach, even with nothing to say", async () => {
    fetchMock.mockResolvedValue(json({}, 500));
    useBusinessStore().init("/business");
    const wrapper = mount(BarePage, { global: { plugins: [router()] } });
    await flushPromises();
    expect(line(wrapper)).toBe("");
    expect(wrapper.get("footer [data-bs-toggle=dropdown]").attributes("aria-label")).toBe("Colour: System");
  });
});

describe("the top of a bare page", () => {
  it("is the large logo over the card, leading to the front page", async () => {
    fetchMock.mockResolvedValue(json(larkspur));
    useBusinessStore().init("/business");
    const wrapper = mount(BarePage, { slots: { default: "<p>card</p>" }, global: { plugins: [router()] } });
    await flushPromises();
    expect(wrapper.find("header.bc-ptop").exists()).toBe(false);
    expect(wrapper.find("a.btn").exists()).toBe(false);
    expect(wrapper.get(".bc-bare > header > a").attributes("href")).toBe("/");
    expect(wrapper.get(".bc-bare > header > a").attributes("aria-label")).toBe("BillCycle");
    expect(wrapper.get(".bc-bare").classes()).not.toContain("under-bar");
  });

  it("is a bar with the logo, what the page is and Sign in, on a document opened from an email", async () => {
    fetchMock.mockResolvedValue(json(larkspur));
    useBusinessStore().init("/business");
    const wrapper = mount(BarePage, {
      props: { bar: "Opened from your email link" },
      slots: { default: "<p>card</p>" },
      global: { plugins: [router()] },
    });
    await flushPromises();
    expect(wrapper.get("header.bc-ptop a").attributes("href")).toBe("/");
    expect(wrapper.get("header.bc-ptop a").attributes("aria-label")).toBe("BillCycle");
    expect(wrapper.get("header.bc-ptop .small").text()).toBe("Opened from your email link");
    const signIn = wrapper.get("header.bc-ptop a.btn");
    expect(signIn.text()).toBe("Sign in");
    expect(signIn.attributes("href")).toBe("/sign-in");
    // The logo is on the bar alone, and the page sits under it, with its foot as ever.
    expect(wrapper.find(".bc-bare > header > a").exists()).toBe(false);
    expect(wrapper.get(".bc-bare").classes()).toEqual(expect.arrayContaining(["under-bar", "pt-4"]));
    expect(wrapper.get("main").text()).toBe("card");
    expect(line(wrapper)).toBe("Larkspur Studio · accounts@larkspur.example · (802) 555-0188");
  });
});

describe("the notice on a bare page", () => {
  it.each([
    { where: "across the top", bar: "", band: ".bc-notice + .bc-bare" },
    { where: "under the bar", bar: "Opened from your email link", band: "header.bc-ptop + .bc-notice" },
  ])("is $where on the site's page while one is in force", async ({ bar, band }) => {
    fetchMock.mockResolvedValue(json({ ...larkspur, notice: "Closed for the holidays." }));
    useBusinessStore().init("/business", true);
    const wrapper = mount(BarePage, { props: { bar }, global: { plugins: [router()] } });
    await flushPromises();
    expect(wrapper.find(band).exists()).toBe(true);
    expect(wrapper.get(".bc-notice").text()).toBe("Closed for the holidays.");
  });

  it("is never on admin's page", async () => {
    fetchMock.mockResolvedValue(json({ ...larkspur, notice: "Closed for the holidays." }));
    useBusinessStore().init("/admin/business");
    const wrapper = mount(BarePage, { global: { plugins: [router()] } });
    await flushPromises();
    expect(wrapper.find(".bc-notice").exists()).toBe(false);
  });
});

describe("a bare page of a business with a logo of its own", () => {
  it.each([
    { where: "over the card", bar: "", logo: ".bc-bare > header > a" },
    { where: "on the bar", bar: "Opened from your email link", logo: "header.bc-ptop a" },
  ])(
    "wears the logo $where, named for the business, and says at the foot it is powered by BillCycle",
    async ({ bar, logo }) => {
      fetchMock.mockResolvedValue(json({ ...larkspur, brand: northeast }));
      useBusinessStore().init("/business", true);
      const wrapper = mount(BarePage, { props: { bar }, global: { plugins: [router()] } });
      await flushPromises();
      expect(wrapper.get(logo).attributes("aria-label")).toBe("Larkspur Studio");
      expect(wrapper.get(`${logo} .bc-own-logo img`).attributes("src")).toBe(northeast.logo);
      expect(line(wrapper)).toBe("Larkspur Studio · accounts@larkspur.example · (802) 555-0188");
      expect(wrapper.get("footer > a:last-child > .bc-logo").attributes("title")).toBe("Powered by BillCycle");
    },
  );

  it("keeps BillCycle's on admin's page", async () => {
    fetchMock.mockResolvedValue(json({ ...larkspur, brand: northeast }));
    useBusinessStore().init("/admin/business");
    const wrapper = mount(BarePage, { global: { plugins: [router()] } });
    await flushPromises();
    expect(wrapper.get(".bc-bare > header > a").attributes("aria-label")).toBe("BillCycle");
    expect(wrapper.find(".bc-own-logo").exists()).toBe(false);
    expect(wrapper.find("footer .bc-logo").exists()).toBe(false);
  });
});
