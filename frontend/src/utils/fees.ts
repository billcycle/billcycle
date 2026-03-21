// SPDX-License-Identifier: Apache-2.0
// The processing fee a payment by card costs the customer, worked out as the server works it out (payments.CardFee),
// so that what a page says is what is charged.

// cardFee is what a payment of amount, in minor units, costs more by card: percent of it in whole hundredths of a
// percent, to the nearest minor unit, a half going up, then fixed; nothing for nothing paid.
export function cardFee(percent: number, fixed: number, amount: number): number {
  if (amount <= 0 || (percent === 0 && fixed === 0)) {
    return 0;
  }
  const hundredths = Math.round(percent * 100);
  return Math.floor((amount * hundredths + 5_000) / 10_000) + fixed;
}
