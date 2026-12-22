// SPDX-License-Identifier: Apache-2.0
import { afterEach, beforeEach, describe, expect, it, vi } from "vitest";

// The translator of a page of its own for each test, which has a part of the words more than the site's: this one's.
type Words = Record<string, unknown>;
let page: typeof import("@/i18n");
const german = vi.fn<() => Promise<Words>>();
const french = vi.fn<() => Promise<Words>>();
beforeEach(async () => {
  vi.resetModules();
  page = await import("@/i18n");
  german.mockReset().mockResolvedValue({ test: { hello: "Hallo" } });
  french.mockReset().mockResolvedValue({ test: { hello: "Bonjour" } });
  page.addWords(
    { test: { hello: "Hello", only: "Said in English alone" } },
    { "/src/content/locales/de/test.json": german, "/src/content/locales/fr/test.json": french },
  );
});
afterEach(() => {
  document.documentElement.lang = "";
  vi.restoreAllMocks();
});
const reads = () => [page.t("test.hello"), page.i18n.global.locale.value, document.documentElement.lang];

describe("the words of a language", () => {
  it("are fetched once, however often they are asked for, and leave the page in its own", async () => {
    await Promise.all([page.loadWords("de"), page.loadWords("de")]);
    await page.loadWords("de");
    expect(german).toHaveBeenCalledTimes(1);
    expect(page.t("test.hello", {}, { locale: "de" })).toBe("Hallo");
    expect(reads()).toEqual(["Hello", "en", ""]);
  });

  it("are the site's as well, and none are fetched for English", async () => {
    await page.loadWords("en");
    await page.loadWords("de");
    expect(page.i18n.global.te("notFound.title", "de")).toBe(true);
  });

  it("are said in the country the page is read in", async () => {
    await page.setLocale("de-AT");
    expect(reads()).toEqual(["Hallo", "de-AT", "de-AT"]);
  });

  it("are asked for again when they could not be fetched, which leaves the page as it was", async () => {
    german.mockRejectedValueOnce(new TypeError("Failed to fetch"));
    await expect(page.setLocale("de")).rejects.toThrow("Failed to fetch");
    expect(reads()).toEqual(["Hello", "en", ""]);
    await page.setLocale("de");
    expect(reads()).toEqual(["Hallo", "de", "de"]);
    expect(german).toHaveBeenCalledTimes(2);
  });

  it("do not undo a newer change of language by coming late", async () => {
    let arrive: (words: Words) => void = () => undefined;
    german.mockReturnValue(new Promise((resolve) => (arrive = resolve)));
    const older = page.setLocale("de");
    await page.setLocale("fr");
    arrive({ test: { hello: "Hallo" } });
    await older;
    expect(reads()).toEqual(["Bonjour", "fr", "fr"]);
  });

  it("are English's where a language lacks them, and only a key English lacks is warned of", async () => {
    const warn = vi.spyOn(console, "warn").mockImplementation(() => undefined);
    await page.setLocale("de-AT");
    expect(page.t("test.only")).toBe("Said in English alone");
    expect(warn).not.toHaveBeenCalled();
    expect(page.t("test.nothing")).toBe("test.nothing");
    expect(warn.mock.calls).toEqual([["no words for test.nothing"]]);
  });
});
