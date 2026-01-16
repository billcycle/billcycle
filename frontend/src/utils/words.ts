// SPDX-License-Identifier: Apache-2.0
// Words put where a sentence starts.

// startSentence is words written to go inside a sentence, put at the start of one or of a cell: the server's words
// after a colon, such as why an email was not sent, or a day ("today, 9:12 AM"). Its first word is put in capitals
// ("could not reach …" is "Could not reach …"), but never a host name or an address ("mail.example.com refused …" stays
// as it is).
export function startSentence(words: string): string {
  return /^[a-z][^\s.:@]*\s/.test(words) ? words.charAt(0).toUpperCase() + words.slice(1) : words;
}
