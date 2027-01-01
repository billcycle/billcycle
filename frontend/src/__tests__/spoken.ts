// SPDX-License-Identifier: Apache-2.0
// What a part of a page says, as a screen reader reads it out.

// spoken is the words of an element without what is drawn for the eye alone (aria-hidden), each run of spaces as one.
export function spoken(el: Element): string {
  const copy = el.cloneNode(true) as Element;
  copy.querySelectorAll('[aria-hidden="true"]').forEach((hidden) => hidden.remove());
  return copy.textContent!.replace(/\s+/g, " ").trim();
}
