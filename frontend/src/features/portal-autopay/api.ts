// SPDX-License-Identifier: Apache-2.0
import { call } from "@/api/http";
import type { PayWay, SavedMethod } from "@/features/portal-pay/api";

// The states a customer's autopay is in: on, off, or paused, waiting for another method once the one it charged went or
// its last try at an invoice was declined.
export type AutopayStatus = "on" | "paused" | "off";

// LeftOut is what keeps autopay from the method the customer chose, which stays saved, while that pauses it
// (payments.Autopay.LeftOut): its kind, which the business's settings leave out, or that it can't pay the currency they
// are billed in; and "" while nothing does.
export type LeftOut = "" | "bank_account" | "paypal" | "currency";

// The days autopay charges an invoice on: the day it is issued, or its due date.
export type ChargeOn = "issued" | "due";

// Agreement is what the customer agreed to (agreementResponse): the words, word for word, paragraphs separated by a
// blank line; the method as it was shown; the day; who agreed, how, and when.
export interface Agreement {
  words: string;
  method: string;
  charge_on: ChargeOn;
  agreed_by: string;
  how: "portal" | "support_code";
  agreed_at: string;
}

// Autopay is the customer's autopay (autopayResponse): its status; the method it charges, null while off or paused,
// as any pause clears it; the day it charges, and whether Settings fixes it for everyone; the agreement in force; the
// saved methods it may charge; what a new one is saved with, as Payment methods saves one, with the ways one can be
// saved for autopay, PayPal's among them while a PayPal account can be saved, the fee of a card and of a PayPal account,
// and whether the customer's processing fees are waived (fees_off), when nothing is said of fees, not even that a way
// has none; and the words the customer agrees to, by the method (a saved one's ID, or card, bank_account, paypal or
// either for one being saved) and the day. How autopay works, as Settings has it now: how many days before each charge
// the customer is emailed (email_before, 0 while they are not), the days after a declined first try that it is tried
// again (retries, none for one try), and whether they are emailed when a try is declined (email_failed). While it is
// paused, gave_up is the number of the invoice whose last try was declined, when that paused it, and left_out what keeps
// autopay from the method it charged, when that does; both are "" when the method was taken away, as they are while
// autopay is on or off.
export interface Autopay {
  status: AutopayStatus;
  method: SavedMethod | null;
  charge_on: ChargeOn;
  fixed: boolean;
  agreement: Agreement | null;
  methods: SavedMethod[];
  ready: boolean;
  provider: string;
  publishable_key: string;
  currency: string;
  kinds: PayWay[];
  card_fee: { percent: number; fixed: number };
  paypal_fee: { percent: number; fixed: number };
  fees_off: boolean;
  words: Record<string, Partial<Record<ChargeOn, string>>>;
  email_before: number;
  retries: number[];
  email_failed: boolean;
  gave_up: string;
  left_out: LeftOut;
}

// Agreeing is what the customer agrees to (autopayRequest): the day it charges, not asked while Settings fixes one,
// and the words they were shown. Words that are no longer the business's are refused as words_changed, whose details
// carry the words as they are now (words).
export interface Agreeing {
  charge_on: ChargeOn;
  words: string;
}

// getAutopay is the signed-in customer's autopay.
export function getAutopay(signal?: AbortSignal): Promise<Autopay> {
  return call<Autopay>("GET", "/portal/autopay", undefined, signal);
}

// agreeAutopay turns autopay on with the saved method with id, moves it there, or changes the day it charges, as the
// customer agreed, and answers their autopay as it is then.
export function agreeAutopay(id: number, agreeing: Agreeing): Promise<Autopay> {
  return call<Autopay>("PUT", "/portal/autopay", { method_id: id, ...agreeing });
}

// turnOffAutopay turns autopay off, and answers it as it is then. The methods stay saved.
export function turnOffAutopay(): Promise<Autopay> {
  return call<Autopay>("DELETE", "/portal/autopay");
}
