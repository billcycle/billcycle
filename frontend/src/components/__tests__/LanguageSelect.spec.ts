// SPDX-License-Identifier: Apache-2.0
import { flushPromises, mount, type VueWrapper } from "@vue/test-utils";
import { afterEach, describe, expect, it } from "vitest";

import LanguageSelect from "@/components/LanguageSelect.vue";
import { app } from "@/content/app";
import { i18n } from "@/i18n";
import { firstStart, useBusinessStore } from "@/stores/business";
import { useLanguageStore } from "@/stores/language";

let wrapper: VueWrapper | null = null;
afterEach(() => {
  wrapper?.unmount();
  wrapper = null;
  localStorage.clear();
  i18n.global.locale.value = "en";
  document.documentElement.lang = "";
});

// foot is the select on a page of the site's, or of admin's (site false), where the business offers languages.
async function foot(languages: string[] | undefined, site = true, quiet = false): Promise<VueWrapper> {
  useBusinessStore().facts = {
    name: "Fjord Works",
    email: "",
    phone: "",
    version: "1.0.0",
    site: "",
    time_zone: "",
    brand: null,
    portal: firstStart,
    notice: "",
    can_pay: false,
    languages,
  };
  await useLanguageStore().init(site);
  wrapper = mount(LanguageSelect, { props: { quiet } });
  return wrapper;
}

const options = (w: VueWrapper) => w.findAll("option").map((o) => [o.text(), o.attributes("value")]);

describe("the language at the foot of a page", () => {
  it("offers those the business does, each by its own name, in the order BillCycle lists them", async () => {
    const w = await foot(["fr", "en", "zh-CN", "de"]);
    expect(options(w)).toEqual([
      ["English", "en"],
      ["Deutsch", "de"],
      ["Français", "fr"],
      ["简体中文", "zh-CN"],
    ]);
    expect(w.findAll("option").map((o) => o.attributes("lang"))).toEqual(["en", "de", "fr", "zh-CN"]);
    expect(w.get<HTMLSelectElement>("select").element.value).toBe("en");
    expect(w.get("label span").text()).toBe("Language");
    expect(w.get("label span").classes()).not.toContain("visually-hidden");
  });

  it("names the select without showing the word where the foot has no room for it", async () => {
    const w = await foot(["en", "de"], true, true);
    expect(w.get("label span").classes()).toContain("visually-hidden");
  });

  it("reads the site in the one chosen, in this browser from then on", async () => {
    const w = await foot(["en", "es"]);
    await w.get("select").setValue("es");
    await flushPromises();
    await useLanguageStore().settled();
    expect(useLanguageStore().language).toBe("es");
    expect(localStorage.getItem(app.languageKey)).toBe("es");
    expect(document.documentElement.lang).toMatch(/^es/);
    expect(w.get<HTMLSelectElement>("select").element.value).toBe("es");
  });

  it("lists the one the page is in among them, when the business offers it no longer", async () => {
    localStorage.setItem(app.languageKey, "it");
    const w = await foot(["en", "de"]);
    expect(options(w)).toEqual([
      ["English", "en"],
      ["Deutsch", "de"],
      ["Italiano", "it"],
    ]);
    expect(w.get<HTMLSelectElement>("select").element.value).toBe("it");
  });

  it("has no select where one language alone is offered, or where the business has said none", async () => {
    let w = await foot(["en"]);
    expect(w.find("select").exists()).toBe(false);
    w.unmount();
    w = await foot(undefined);
    expect(w.find("select").exists()).toBe(false);
  });

  it("has no select on admin's page, which goes by each member of staff's own", async () => {
    const w = await foot(["en", "de"], false);
    expect(w.find("select").exists()).toBe(false);
  });
});
