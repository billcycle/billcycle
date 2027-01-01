// SPDX-License-Identifier: Apache-2.0
// A payment's receipt: its number, and which payments have one.
import type { PaymentStatus } from "@/features/payments/api";

// receiptNumber is the number a payment's receipt has, which shares the payment's (models.Payment.Receipt): RCT in place
// of the PAY it starts with, and RCT- before a number of another form. The server says each payment's own; this says
// the one a number not given yet would have, as Settings shows the next.
export function receiptNumber(payment: string): string {
  return payment.startsWith("PAY") ? `RCT${payment.slice(3)}` : `RCT-${payment}`;
}

// receipted reports whether a payment in this state has a receipt: one whose money came in, though some or all of it
// went back since. A payment still clearing has none until it clears, and one that failed brought nothing.
export function receipted(status: PaymentStatus): boolean {
  return status !== "pending" && status !== "failed";
}
