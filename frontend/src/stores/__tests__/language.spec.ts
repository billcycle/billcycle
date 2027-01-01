// SPDX-License-Identifier: Apache-2.0
import { afterEach, beforeEach, describe, expect, it, vi } from "vitest";

import { app } from "@/content/app";
import { setLocale } from "@/i18n";
import { useLanguageStore } from "@/stores/language";

vi.mock("@/i18n", async (original) => ({ ...(await original<typeof import("@/i18n")>()), setLocale: vi.fn() }));

const browser = (...languages: string[]) => vi.spyOn(navigator, "languages", "get").mockReturnValue(languages);
beforeEach(() => {
  vi.mocked(setLocale).mockReset().mockResolvedValue(undefined);
  browser("en-US");
});
afterEach(() => {
  vi.restoreAllMocks();
  localStorage.clear();
  document.documentElement.lang = "";
});
const turnedTo = () => vi.mocked(setLocale).mock.lastCall![0];

describe("the language the page is in", () => {
  it("is the one the server wrote into it until it is known who reads it, and English for none", async () => {
    await useLanguageStore().init(true);
    expect(turnedTo()).toBe("en");
  });

  it("is the reader's own once they are known, written as their country writes it", async () => {
    document.documentElement.lang = "fr-CA";
    const store = useLanguageStore();
    await store.init(true);
    expect([turnedTo(), store.language]).toEqual(["fr-CA", "fr"]);
    store.read({ language: "es", country: "MX" });
    expect([turnedTo(), store.locale, store.language]).toEqual(["es-MX", "es-MX", "es"]);
    // A member of staff who has chosen none reads the one the page started in, as does nobody at all.
    store.read({ language: "", country: "" });
    expect(turnedTo()).toBe("fr-CA");
    store.read(null);
    expect(turnedTo()).toBe("fr-CA");
  });

  it.each([
    [["en-US", "de-AT", "de-DE"], "de-AT"],
    [["de-Latn-CH"], "de-CH"],
    [["de", "de-AT"], "de"],
    [["en-US"], "de"],
  ])("is written as the country of a browser that asks for %s does, where theirs is not known", (asks, locale) => {
    browser(...asks);
    useLanguageStore().read({ language: "de", country: "" });
    expect(turnedTo()).toBe(locale);
  });

  it("is the one chosen in this browser on the site's pages, and not on admin's", async () => {
    localStorage.setItem(app.languageKey, "it");
    const store = useLanguageStore();
    await store.init(true);
    expect([turnedTo(), store.chosen]).toEqual(["it", "it"]);
    await store.init(false);
    expect([turnedTo(), store.chosen]).toEqual(["en", ""]);
  });

  it("is not one kept by this browser that the page does not know, or that it will not give", async () => {
    localStorage.setItem(app.languageKey, "sv");
    const store = useLanguageStore();
    await store.init(true);
    expect(turnedTo()).toBe("en");
    vi.spyOn(Storage.prototype, "getItem").mockImplementation(() => {
      throw new DOMException("denied", "SecurityError");
    });
    await store.init(true);
    expect(turnedTo()).toBe("en");
  });
});

describe("choosing a language", () => {
  it("reads the site in it whoever is reading, in their country, until the choice is given up", async () => {
    const store = useLanguageStore();
    store.read({ language: "es", country: "MX" });
    await store.choose("de");
    expect([turnedTo(), localStorage.getItem(app.languageKey)]).toEqual(["de-MX", "de"]);
    store.read({ language: "fr", country: "" });
    expect(turnedTo()).toBe("de");
    await store.choose("");
    expect([turnedTo(), localStorage.getItem(app.languageKey)]).toEqual(["fr", null]);
  });

  it("applies to the page when the browser will not keep it", async () => {
    vi.spyOn(Storage.prototype, "setItem").mockImplementation(() => {
      throw new DOMException("denied", "SecurityError");
    });
    await useLanguageStore().choose("nl");
    expect(turnedTo()).toBe("nl");
  });

  it("is settled once its words are here, and when they cannot be fetched", async () => {
    let refuse: (why: Error) => void = () => undefined;
    vi.mocked(setLocale).mockReturnValue(new Promise((_, reject) => (refuse = reject)));
    const store = useLanguageStore();
    await store.settled();
    void store.choose("ja");
    const settled = vi.fn();
    const waiting = store.settled().then(settled);
    await Promise.resolve();
    expect(settled).not.toHaveBeenCalled();
    refuse(new TypeError("Failed to fetch"));
    await waiting;
    expect(settled).toHaveBeenCalledTimes(1);
  });
});
