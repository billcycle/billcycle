// SPDX-License-Identifier: Apache-2.0
// Things named one after another, as the reader's language writes them.

import { i18n } from "@/i18n";

// commas are what each language puts between two things of a list that goes on after them, once it has been asked: ", ",
// and in Japanese and Chinese "、".
const commas = new Map<string, string>();
function commaOf(locale: string): string {
  let comma = commas.get(locale);
  if (comma === undefined) {
    const parts = new Intl.ListFormat(locale, { type: "conjunction" }).formatToParts(["1", "2", "3", "4"]);
    comma = parts.find((p) => p.type === "literal")!.value;
    commas.set(locale, comma);
  }
  return comma;
}

// inRow is things one after another with no word before the last: "Checks, Cash". It is how a line of facts lists them,
// and the start of a list whose end is put on in words ("a, b and c"). Addresses, which somebody may copy into a mail
// app, are not joined by it but by a comma in every language.
export function inRow(things: string[], locale = i18n.global.locale.value): string {
  return things.join(commaOf(locale));
}

// sentences is what is said in several sentences, one after another, leaving out any that is empty: a space parts them,
// but none follows the full stop of Japanese and Chinese, which is as wide as a letter and leaves its own.
export function sentences(said: (string | undefined)[]): string {
  return said.reduce<string>(
    (all, one) => (one ? all + (all === "" || /[。！？]$/.test(all) ? "" : " ") + one : all),
    "",
  );
}
