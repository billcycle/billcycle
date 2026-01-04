// SPDX-License-Identifier: Apache-2.0
import { describe, expect, it } from "vitest";

import { en } from "@/content/locales/en";
import { modes } from "@/stores/theme";

// Every word is reached by a key, and a key with no words behind it shows the key itself on the page ("notFound.title")
// with nothing but a console warning to say so. This finds such a key before anybody sees it: every key written in the
// source, and every key a route gives as its title, must name words in English, the language every other falls back
// to. The words themselves, in content/locales, are what is looked in, not where keys are used.
const sources = import.meta.glob(["/src/**/*.{ts,vue}", "!/src/**/__tests__/**", "!/src/content/locales/**"], {
  query: "?raw",
  import: "default",
  eager: true,
}) as Record<string, string>;

function words(key: string): unknown {
  return key.split(".").reduce<unknown>((at, part) => (at as Record<string, unknown> | undefined)?.[part], en);
}

// A key is written as t("…") wherever words are shown, and as a route's title in router/.
const written = /\bt\(\s*["']([^"']+)["']/g;
const titled = /\btitle:\s*["']([^"']+)["']/g;
const patterns = (file: string): RegExp[] => (file.startsWith("/src/router/") ? [written, titled] : [written]);

describe("the words", () => {
  const keys = new Map<string, string>();
  for (const [file, text] of Object.entries(sources)) {
    for (const pattern of patterns(file)) {
      for (const match of text.matchAll(pattern)) {
        keys.set(match[1]!, file);
      }
    }
  }

  it("are found in the source, so this test is reading it", () => {
    expect(keys.size).toBeGreaterThan(5);
  });

  it.each([...keys])("%s, used in %s, has words in English", (key) => {
    expect(typeof words(key), key).toBe("string");
  });

  // A key put together in the code cannot be read off the page, so each such family is listed here with what fills it.
  it.each(modes)("theme.%s, which the colour choice puts together, has words in English", (mode) => {
    expect(typeof words(`theme.${mode}`)).toBe("string");
  });
});
