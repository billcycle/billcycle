// SPDX-License-Identifier: Apache-2.0
import { afterEach, expect, it, vi } from "vitest";

import { keepComposing } from "@/utils/composing";

afterEach(() => {
  document.body.innerHTML = "";
});

// What a field and the window it is in hear of a key pressed in the field.
function heard(init: KeyboardEventInit): { heard: number; prevented: boolean } {
  document.body.innerHTML = '<div class="modal"><input /></div>';
  const inField = vi.fn();
  const inWindow = vi.fn();
  const field = document.querySelector("input")!;
  field.addEventListener("keydown", inField);
  document.querySelector(".modal")!.addEventListener("keydown", inWindow);
  const event = new KeyboardEvent("keydown", { bubbles: true, cancelable: true, ...init });
  field.dispatchEvent(event);
  return { heard: inField.mock.calls.length + inWindow.mock.calls.length, prevented: event.defaultPrevented };
}

it("leaves the keys of a word being composed to it, and passes on every other", () => {
  keepComposing();
  for (const key of ["Enter", "Escape", "ArrowDown", " "]) {
    expect(heard({ key, isComposing: true })).toEqual({ heard: 0, prevented: false });
    expect(heard({ key, keyCode: 229 })).toEqual({ heard: 0, prevented: false });
    expect(heard({ key })).toEqual({ heard: 2, prevented: false });
  }
});
