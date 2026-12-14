// SPDX-License-Identifier: Apache-2.0
import { mount } from "@vue/test-utils";
import { afterEach, beforeEach, describe, expect, it, vi } from "vitest";
import { h, reactive } from "vue";
import { useI18n } from "vue-i18n";

import { readIn } from "@/__tests__/language";
import { useDocumentLanguage, type Speech } from "@/composables/useDocumentLanguage";
import { i18n, loadWords } from "@/i18n";
import type { Language } from "@/i18n/languages";

// The words come as they do in the browser, but for the test that says otherwise.
vi.mock("@/i18n", async (original) => {
  const real = await original<typeof import("@/i18n")>();
  return { ...real, loadWords: vi.fn<typeof real.loadWords>(real.loadWords) };
});
const real = vi.mocked(loadWords).getMockImplementation()!;
beforeEach(() => vi.mocked(loadWords).mockClear());
afterEach(() => vi.mocked(loadWords).mockImplementation(real));

// written is a document drawn in a page, with what its sheet says its words with, and what the page does.
function written(language: string, country = "") {
  const document = reactive({ language, country });
  let speech!: Speech;
  let page!: Speech;
  mount({
    setup() {
      page = useI18n();
      speech = useDocumentLanguage(() => document);
      return () => h("p");
    },
  });
  return { document, speech, page };
}
const settle = () => vi.waitFor(() => Promise.all(vi.mocked(loadWords).mock.results.map((r) => r.value as unknown)));

describe("a document's language", () => {
  it.each([
    ["en", "en", "US", "en"],
    ["de-AT", "de", "DE", "de-DE"],
    ["es", "es", "", "es"],
  ])("asks for nothing on a page in %s for one in it (%s, %s)", (page, language, country, locale) => {
    readIn(page);
    expect(written(language, country).speech.locale.value).toBe(locale);
    expect(loadWords).not.toHaveBeenCalled();
  });

  it("is the page's until its own words are here, and then its own, words and numbers alike", async () => {
    const { speech, page } = written("de", "AT");
    const said = () => [
      speech.locale.value,
      speech.t("invoices.sheet.number"),
      speech.t("invoices.sheet.paidInFull", { date: "X" }),
      speech.t("invoices.termsWords", { n: 15 }, 15),
      speech.t("lengths.days", 3),
    ];
    const inLocale = (locale: string) => {
      const t = (key: string, named: Record<string, unknown> = {}, plural = 1) =>
        i18n.global.t(key, named, { locale, plural });
      return [
        locale,
        t("invoices.sheet.number"),
        t("invoices.sheet.paidInFull", { date: "X" }),
        t("invoices.termsWords", { n: 15 }, 15),
        t("lengths.days", { n: 3 }, 3),
      ];
    };
    expect(said()).toEqual(inLocale("en"));
    await settle();
    expect(said()).toEqual(inLocale("de-AT"));
    expect(said()[1]).not.toBe(inLocale("en")[1]);
    // The page goes on in its own.
    expect([page.locale.value, page.t("invoices.sheet.number")]).toEqual(inLocale("en").slice(0, 2));
    // A word there is, one the language says as English does, and one nobody has.
    expect(["invoices.sheet.number", "customFields.kinds.date", "bogus.key"].map((k) => speech.te(k))).toEqual([
      true,
      true,
      false,
    ]);
  });

  it("follows the document as it becomes another's, and the page as it is read in another language", async () => {
    const { document, speech } = written("fr", "CA");
    await settle();
    expect(speech.locale.value).toBe("fr-CA");
    Object.assign(document, { language: "nl", country: "BE" });
    expect(speech.locale.value).toBe("en");
    await vi.waitFor(() => expect(speech.locale.value).toBe("nl-BE"));
    readIn("nl");
    expect(speech.locale.value).toBe("nl-BE");
  });

  it("is English's for a document sent before its language was kept", () => {
    expect(written("", "US").speech.locale.value).toBe("en");
    expect(written("tlh", "US").speech.locale.value).toBe("en");
  });

  it("stays the page's when its words cannot be fetched", async () => {
    vi.mocked(loadWords).mockImplementation((language: Language) => Promise.reject(new Error(`no ${language}`)));
    const { speech } = written("pl", "PL");
    await new Promise((resolve) => setTimeout(resolve));
    expect(loadWords).toHaveBeenCalledWith("pl");
    expect(speech.locale.value).toBe("en");
  });
});
