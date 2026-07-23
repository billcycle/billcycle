// SPDX-License-Identifier: Apache-2.0
// Words put where a sentence starts, or inside one.

// startSentence is words written to go inside a sentence, put at the start of one or of a cell: the server's words
// after a colon, such as why an email was not sent, or a day ("today, 9:12 AM"). Its first word is put in capitals
// ("could not reach …" is "Could not reach …"), but never a host name or an address ("mail.example.com refused …" stays
// as it is).
export function startSentence(words: string): string {
  return /^[a-z][^\s.:@]*\s/.test(words) ? words.charAt(0).toUpperCase() + words.slice(1) : words;
}

// upperFirst is words written here put at the start of a sentence or of a cell: a setting's name ("time zone" is "Time
// zone"), or a day ("today" is "Today"). Unlike startSentence it is never given the server's words, so nothing in them
// is a host name to leave as it is.
export function upperFirst(words: string): string {
  return words.charAt(0).toUpperCase() + words.slice(1);
}

// inSentence is words written to stand alone, as a person's title is ("Office manager"), put inside a sentence, after a
// comma: "office manager". A word in capitals, as "CFO" or "VP" is, stays as it is.
export function inSentence(words: string): string {
  return words
    .split(" ")
    .map((w) => (w.length > 1 && w === w.toUpperCase() && w !== w.toLowerCase() ? w : w.toLowerCase()))
    .join(" ");
}
