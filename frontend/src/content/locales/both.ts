// SPDX-License-Identifier: Apache-2.0
// A language's words come in two parts, which share groups: both puts them together.

interface Words {
  [key: string]: string | Words;
}

// both is a's words with b's: a group that both have holds what each has in it.
export function both<A extends object, B extends object>(a: A, b: B): A & B {
  const out: Words = { ...(a as Words) };
  for (const [key, words] of Object.entries(b as Words)) {
    const had = out[key];
    out[key] = typeof had === "object" && typeof words === "object" ? both(had, words) : words;
  }
  return out as A & B;
}
