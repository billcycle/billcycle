// SPDX-License-Identifier: Apache-2.0
// Which of a word's forms a number takes in each language. English gives a word that is counted in two forms, "one |
// many", or in three where none of a thing has words of its own, "none | one | many", and so does every language that
// counts as it does, by vue-i18n's own rule. The others give the forms they have:
//
// French and Portuguese say none as they say one, and a part of a second too: "0 facture", "1,5 heure".
// Polish has a form for two to four, and for every number that ends in them but 12 to 14: "one | few | many", or "none |
// one | few | many". A number with a part to it takes the form for few, as "1,5 godziny" does.
// Japanese, Chinese and Korean have the one, "any", or "none | any"; and where one of a thing has words of its own, as
// "every month" has beside "every {n} months", "none | one | any".
//
// The server counts by the same rules in what it writes itself (utils.Locale.Form).

type Rule = (n: number, forms: number) => number;

const asOne: Rule = (n, forms) => (n === 0 ? 0 : forms - (n < 2 ? 2 : 1));

const polish: Rule = (n, forms) => {
  if (n === 0 && forms === 4) {
    return 0;
  }
  const few = !Number.isInteger(n) || ([2, 3, 4].includes(n % 10) && ![12, 13, 14].includes(n % 100));
  return forms - (n === 1 ? 3 : few ? 2 : 1);
};

const single: Rule = (n, forms) => (n === 0 || (n === 1 && forms === 3) ? n : forms - 1);

export const pluralRules: Record<string, Rule> = {
  fr: asOne,
  "pt-BR": asOne,
  pl: polish,
  ko: single,
  ja: single,
  "zh-CN": single,
};
