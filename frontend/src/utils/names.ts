// SPDX-License-Identifier: Apache-2.0
// How a sentence calls a person it has named in full.

// callName is how a sentence calls a customer's contact once it has named them in full: by their first name, "Dana"
// for Dana Whitlock, and a doctor by title and surname, "Dr. Park" for Dr. Elena Park, as the drawing's sentences have
// them. A name of one word is itself, and no name is none.
export function callName(name: string): string {
  const words = name.trim().split(/\s+/).filter(Boolean);
  if (words.length > 1 && /^dr\.?$/i.test(words[0]!)) {
    return `${words[0]} ${words.at(-1)}`;
  }
  return words[0] ?? "";
}
