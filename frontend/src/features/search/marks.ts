// SPDX-License-Identifier: Apache-2.0

// Part is a stretch of a name or a number as the search box writes it, marked where it is what was typed.
export interface Part {
  text: string;
  marked: boolean;
}

// marks is text in parts, with the first place what was typed is in it marked, whatever its case, as the drawing marks
// a name or a number found. Text found for another reason (its contact's name, an amount) has nothing marked, and nor
// does text when nothing was typed.
export function marks(text: string, typed: string): Part[] {
  const q = typed.trim().toLocaleLowerCase();
  if (q === "") {
    return [{ text, marked: false }];
  }
  // Each place is compared in turn rather than looking in the text in small letters, which can be longer than the text
  // itself (a capital İ is two characters in small letters), and so put the mark in the wrong place.
  for (let i = 0; i + q.length <= text.length; i++) {
    if (text.slice(i, i + q.length).toLocaleLowerCase() === q) {
      return [
        { text: text.slice(0, i), marked: false },
        { text: text.slice(i, i + q.length), marked: true },
        { text: text.slice(i + q.length), marked: false },
      ].filter((p) => p.text !== "");
    }
  }
  return [{ text, marked: false }];
}
