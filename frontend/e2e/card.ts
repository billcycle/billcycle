// SPDX-License-Identifier: Apache-2.0
import { expect, type Locator, type Page } from "@playwright/test";

// typeCard types a test card into the development stand-in's card field (DevCardField.vue), as Stripe's would take
// one: the card numbered number, good until the end of 2030 unless expiry says otherwise, with its security code and
// ZIP code.
//
// Typing can go astray in a window that is still opening. Playwright puts the focus in a field and then types into
// whatever has the focus, and as Bootstrap finishes opening a window it takes the focus to the window itself: what was
// meant for the field goes nowhere, or into another field, and the card is refused for it, its security code
// incomplete, say, as a loaded browser can make it. So each field is typed until it holds all that was meant for it,
// and every field is checked once all of them have been typed, as one field's typing can land in another.
export async function typeCard(on: Page | Locator, number: string, expiry = "12 / 30"): Promise<void> {
  const fields: [string, string][] = [
    ["Card number", number],
    ["Expiry", expiry],
    ["Security code", "123"],
    ["ZIP code", "04101"],
  ];
  await expect(async () => {
    for (const [label, value] of fields) {
      const field = on.getByLabel(label);
      if ((await field.inputValue()) !== value) {
        await field.fill(value);
      }
    }
    for (const [label, value] of fields) {
      await expect(on.getByLabel(label), `the card's ${label}`).toHaveValue(value, { timeout: 1_000 });
    }
  }).toPass({ timeout: 20_000 });
}
