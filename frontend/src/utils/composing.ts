// SPDX-License-Identifier: Apache-2.0
// Japanese, Chinese and Korean are typed in parts: letters first, then a list of characters to choose from, with Enter,
// Escape, the arrows and the space bar choosing there. Those keys are that list's. Without this, Enter on a character
// would add an address or run a test before the word was typed, and Escape would close the window it was being typed in.
//
// They are stopped on their way in, before any page or any of Bootstrap's windows hears of them. What the browser does
// with them is untouched. Safari has ended the word by the time it tells of the Enter that did so, and marks that key
// with a code of its own, 229, as every browser does.
const COMPOSING = 229;

export function keepComposing(page: EventTarget = window): void {
  page.addEventListener(
    "keydown",
    (event) => {
      const key = event as KeyboardEvent;
      if (key.isComposing || key.keyCode === COMPOSING) {
        key.stopPropagation();
      }
    },
    { capture: true },
  );
}
