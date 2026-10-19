<!-- SPDX-License-Identifier: Apache-2.0 -->
<script setup lang="ts">
import { computed, ref, watch } from "vue";
import { I18nT, useI18n } from "vue-i18n";
import { RouterLink, useRoute, useRouter } from "vue-router";

import { errorMessage, isRefusal } from "@/api/http";
import CustomFieldList from "@/components/CustomFieldList.vue";
import PageHead from "@/components/PageHead.vue";
import StatusBadge from "@/components/StatusBadge.vue";
import { useLoad } from "@/composables/useLoad";
import { useOpened } from "@/composables/useOpened";
import { usePageTitle } from "@/composables/usePageTitle";
import { useEventWords } from "@/features/payment-events/composables/useEventWords";
import {
  getPayment,
  keepAsCredit,
  receiptPDF,
  saidReasons,
  type BankEmail,
  type Payment,
  type ProviderEvent,
  type ReceiptEmail,
  type TrailEntry,
} from "@/features/payments/api";
import MethodLine from "@/features/payments/components/MethodLine.vue";
import RefundModal from "@/features/payments/components/RefundModal.vue";
import { usePaymentWords } from "@/features/payments/composables/usePaymentWords";
import { receipted } from "@/features/payments/receipt";
import { expiry } from "@/features/portal-pay/saved";
import { useAdminSessionStore } from "@/stores/adminSession";
import { useBusinessStore } from "@/stores/business";
import { useToastsStore } from "@/stores/toasts";
import { calendarDay, dayAndTime, dayAndYear, dayYearAndTime, longDay, shortDay } from "@/utils/dates";
import { feeName } from "@/utils/fees";
import { startSentence } from "@/utils/words";

// One payment, at /payments/{number}, as the drawing's: its number and where it stands, who it came from, the day and
// how it came. On the left the money (how it came, the figure, what went to invoices, the fees and what the business
// keeps), what it paid (each invoice and how much went to it, each row opening the invoice, and anything kept as the
// customer's account credit, as the drawing's notes say, once a bank payment clears, or marked to give back, until a
// refund takes it), and refunds; on the right its details and its trail, the latest first, which starts with each
// invoice it paid that a subscription's run sent. Until the page is 1200 pixels wide the cards stack, the money first.
//
// A payment recorded by hand has no fees, and is given back outside BillCycle, which the Refunds card says until any of
// it has gone back, of a check as the drawing has it. The head's Refund, for those who may give money back, opens the
// refund window while some of it can still go back; once it has, the money says what went back and what the business
// keeps, an alert over the page says the last refund and why, the Refunds card lists each (how much, the day, who gave
// it back and why, «Refunded») and what can still go back, and the trail says who gave back how much. Its receipt,
// which shares its number, opens as a PDF from the head's Receipt and from its number in the details, once its money
// has come in. The details say where the receipt was emailed, as the drawing says it ("emailed to … and 2 others"), or
// that it is on its way while an email waits to go; an email that failed, which nobody has dealt with, is said in its
// place, with Fix it, which opens it on Emails. Once emailed, the trail says so, at the time it went. A number nobody
// has is the not-found page, at the address asked for. A payment read is one opened lately, for the search box to list.
//
// A payment paid online came through a payment provider, which charged a card: the head says it was paid online; the
// money says what card it was charged to, and the card fee on top, named by its terms as they were when it was paid,
// which the business keeps with the rest; the details give the moment it was paid and the provider's own ID for it,
// with Copy; and the trail says who paid which invoices with the card. It goes back to the card through the provider:
// until any of it has, the Refunds card says it can, all or part and the card fee too, with Refund all or part opening
// the refund window, and what the provider keeps of its own either way; each refund names the card it went to, and the
// alert over the page says when the card fee was kept. Once the provider has said what it kept of it as its own fee, the
// money says that too, by the provider's name ("What Stripe kept"), and what the business keeps after it; and once a
// dispute cost the business, what the provider kept for it, in the same words ("What Stripe kept for the dispute"),
// as the drawing has no words of its own for it. A fee kept in another currency than the payment's, as Stripe keeps
// its fees in the currency it pays the business in, is said in its own, as a fee is never converted, and what the
// business keeps is then left unsaid, as the two cannot be added up.
// What the provider said of it joins the trail, each event by its name, as the drawing has it, leading to the event on
// Payment events for a role that may read them: in green the event that says the payment went through, and in red one
// BillCycle could not apply, which waits for staff.
//
// One paid with PayPal is the drawing's PayPal: the head and the details say it was paid online with PayPal; the money
// says it was paid with PayPal, and PayPal's processing fee on top; the method names the PayPal account it came from;
// and the details give PayPal's capture, by which PayPal's own pages and receipts name it, with Copy, in place of the
// order it began as. PayPal's word that the capture went through is the event the trail says confirmed it. It goes back
// through PayPal: the head's Refund through PayPal opens the refund window, worded for PayPal, and until any of it has
// gone back the Refunds card says a refund, all or part and the PayPal fee too, goes back through PayPal to the
// account it came from, and what PayPal keeps either way. One its payer disputed with PayPal says so over the page as
// a card's does, in PayPal's words, with Open in PayPal where PayPal has a page for it.
//
// One autopay charged is the drawing's Card, by autopay: the head says Autopay; the details say it was charged on its
// own, or tried now by whom; and the trail says autopay charged the card for its invoices, or, tried now, who charged
// it.
//
// One the card holder's bank disputed, which the drawing never shows, says so over the page as the drawing says a
// payment's other states, in red: what a dispute means, that none of it can be refunded meanwhile, and where it is
// answered, with Open in Stripe leading to the payment there, as Home's row for it leads here; the Refunds card says
// nothing can be refunded rather than offering it. A dispute lost takes the money back as a refund. Once the bank decides
// for the business after all and the money comes back, the Refunds card still lists the loss, with the day the money came
// back and «Reversed» in green in place of «Refunded»; nothing else counts it as gone: neither the money, nor the alert
// over the page, nor what can still go back.
//
// A bank payment is the drawing's Bank, clearing while its bank has yet to confirm it: an alert over the page says how
// long clearing takes, the day it should clear about, the invoices that show it as clearing, and who is emailed if the
// bank returns it; the money says the bank it is coming from, that bank payments carry no fee, and what the business
// gets once it clears; the Refunds card says it can be refunded once it has; its receipt is sent when it clears; and
// the trail starts with the day it is expected to clear, over who paid which invoices from which bank. One the bank
// returned, which the drawing never shows, is said as its failed try is: in red over the page, the bank's reason and
// the invoices due again, the money tried on the bank and moving nothing, what it was for, no Refunds card and no
// receipt; the trail says the bank returned it, and why. One that cleared says the day it did.
//
// Under its details, the business's own fields on payments, every one, each beside what the payment holds in it, or
// "Not set", as a customer's Details card lists theirs; with no such fields, nothing is said of them.
const { t, te, locale } = useI18n();
const route = useRoute();
const router = useRouter();
const words = usePaymentWords();
const eventWords = useEventWords();
const business = useBusinessStore();
const session = useAdminSessionStore();
const toasts = useToastsStore();

const number = computed(() => String(route.params.number ?? ""));
const recent = useOpened();
const payment = useLoad(async () => {
  try {
    const read = await getPayment(number.value);
    recent.note(`payment:${read.number}`);
    return read;
  } catch (e) {
    if (!isRefusal(e, "not_found")) {
      throw e;
    }
    await router.replace({
      name: "admin-not-found",
      params: { pathMatch: route.path.slice(1).split("/") },
      query: route.query,
      hash: route.hash,
    });
    return null;
  }
});
const p = computed(() => payment.data.value);
// The payment is read again when the address names another, and not at all once it names none, as it does for the
// moment the not-found page takes this one's place.
watch(
  number,
  (now) => {
    if (now) {
      void payment.load();
    }
  },
  { immediate: true },
);
usePageTitle(() => p.value?.number ?? "");

// The list takes fields by their variables, which a payment's are not sent with: each is known by its place instead.
const fieldsListed = computed(() =>
  (p.value?.fields ?? []).map((f, i) => ({ var: `f${i}`, name: f.name, kind: f.kind })),
);
const fieldValues = computed(() => Object.fromEntries((p.value?.fields ?? []).map((f, i) => [`f${i}`, f.value])));

const amount = (minor: number): string => words.amount(minor, p.value?.currency ?? "USD");
const online = computed(() => !!p.value?.provider);
// A bank payment, still clearing or returned by the bank; every failed payment is one the bank returned.
const bank = computed(() => p.value?.method === "bank_account");
const paypal = computed(() => p.value?.method === "paypal");
const clearing = computed(() => p.value?.status === "pending");
const returned = computed(() => p.value?.status === "failed");
// What of it went to invoices as it came in, and what the invoices did not take, which was kept as account credit, or
// marked to give back when staff said so as they recorded it: the money's lines, which add up to what the business
// keeps whatever has gone back since. What of that credit paid invoices later is listed under What it paid, apart, and
// so is what is still to give back.
const asItCame = computed(() => (p.value?.paid ?? []).filter((x) => !x.from_credit));
const towardInvoices = computed(() => asItCame.value.reduce((sum, x) => sum + x.amount, 0));
const keptAsCredit = computed(() => Math.max((p.value?.amount ?? 0) - towardInvoices.value, 0));
const markedToGiveBack = computed(() => p.value?.left_over === "give_back");
const how = computed(() => {
  if (!p.value) {
    return "";
  }
  if (p.value.autopay) {
    return t("payments.byAutopay");
  }
  // One staff charged to the customer's saved card or bank account names who charged it, and one paid with PayPal says
  // so, as the drawing's head does.
  if (online.value) {
    if (p.value.recorded_by) {
      return t("payments.chargedBy", { who: p.value.recorded_by });
    }
    return paypal.value ? t("payments.view.paidOnlineWithPayPal") : t("payments.view.paidOnline");
  }
  return t("payments.recordedBy", { who: p.value.recorded_by });
});
// The details say how one autopay charged came in full: by itself, or tried now by whom, as the drawing's do.
const howInFull = computed(() => {
  if (!p.value?.autopay) {
    return how.value;
  }
  return p.value.recorded_by
    ? t("payments.view.autopayNow", { who: p.value.recorded_by })
    : t("payments.view.autopayOwn");
});
// The PayPal account a payment came from, while autopay charges it, says since when, and who agreed: "Saved for autopay
// since, by Martha Quinn in the portal, Dec 3".
// The card's expiry, as it is saved now, under it, as drawn: "Expires 08/28".
const expires = computed(() => (p.value?.saved ? expiry(p.value.saved) : ""));
// A row of What it paid opens its invoice, as drawn; a click on its link is the link's own.
function openInvoice(number: string, event: MouseEvent): void {
  if (!(event.target as Element).closest("a, button, input")) {
    void router.push({ name: "admin-invoice", params: { number } });
  }
}
const autopaySince = computed(() => {
  const a = p.value?.autopay_since;
  if (!a) {
    return "";
  }
  const said = { who: a.agreed_by, day: shortDay(a.agreed_at) };
  return a.how === "support_code" ? t("payments.view.autopaySinceCode", said) : t("payments.view.autopaySince", said);
});
const label = computed(() => {
  if (!p.value) {
    return "";
  }
  if (bank.value) {
    const key = clearing.value ? "comingFrom" : returned.value ? "triedOn" : "paidFrom";
    return t(`payments.view.${key}`, { bank: words.how(p.value) });
  }
  if (paypal.value) {
    return t("payments.view.paidWithPayPal");
  }
  return online.value
    ? t("payments.view.chargedTo", { card: words.how(p.value) })
    : words.method(p.value.method, p.value.reference);
});
// The fee on top, named for the way it was paid and by its terms as they were then: a card's, or PayPal's; by its name
// alone when it kept none (feeName).
const feeLine = computed(() =>
  p.value
    ? feeName(
        paypal.value ? "payments.view.payPalFee" : "payments.view.cardFee",
        p.value.fee_percent,
        p.value.fee_fixed,
        p.value.currency,
        locale.value,
      )
    : "",
);
const when = computed(() => {
  if (!p.value) {
    return "";
  }
  return online.value ? dayYearAndTime(p.value.created_at) : dayAndYear(p.value.received_on);
});

// The provider's own ID for a payment paid online, by the provider's name, copied whole: for one paid with PayPal,
// PayPal's capture, "PayPal capture", by which PayPal's own pages and receipts name it, while there is one. The
// clipboard is there only on a page served over HTTPS or from the computer it is opened on, so without it there is no
// Copy, and the ID is there to select.
const providerName = computed(() => {
  const name = p.value?.provider ?? "";
  return te(`payments.view.providers.${name}`) ? t(`payments.view.providers.${name}`) : name;
});
const providerID = computed(() => {
  if (paypal.value && p.value?.provider_charge) {
    return { label: t("payments.view.captureOf", { provider: providerName.value }), id: p.value.provider_charge };
  }
  return { label: providerName.value, id: p.value?.provider_payment ?? "" };
});
const canCopy = !!globalThis.navigator?.clipboard;
const copied = ref(false);
async function copy(): Promise<void> {
  try {
    await navigator.clipboard.writeText(providerID.value.id);
  } catch {
    return;
  }
  copied.value = true;
  window.setTimeout(() => (copied.value = false), 2000);
}
// The reference has a row of its own when the way it came does not name it already, as a check's number is named.
const reference = computed(() =>
  p.value?.reference && !label.value.includes(p.value.reference) ? p.value.reference : "",
);
// What the business keeps of it, by its name, or of a bank payment still clearing, what it gets once it clears.
const keeps = computed(() => {
  const name = business.facts?.name;
  if (clearing.value) {
    return name ? t("payments.view.gets", { business: name }) : t("payments.view.getsUnnamed");
  }
  return name ? t("payments.view.keeps", { business: name }) : t("payments.view.keepsUnnamed");
});
// What the payment provider kept of it as its own fee, as the provider said it, in the currency it kept it in, and
// whether that is the payment's, in which it comes off what the business keeps; null until the provider says, and for a
// bank payment the bank returned, which moved no money.
const kept = computed(() => {
  const fee = p.value?.provider_fee;
  if (!p.value || fee === null || fee === undefined || returned.value) {
    return null;
  }
  return keptAs(p.value, fee, p.value.provider_fee_currency, "kept", "keptUnnamed");
});
// What the payment provider kept besides for its disputes, said as what it kept of it is, under it: "What Stripe kept
// for the dispute −$15.00"; null for a payment never disputed at a cost.
const disputes = computed(() => {
  const fee = p.value?.dispute_fee;
  if (!p.value || fee === null || fee === undefined) {
    return null;
  }
  return keptAs(p.value, fee, p.value.dispute_fee_currency, "keptForDisputes", "keptForDisputesUnnamed");
});
// keptAs is a fee the payment provider kept of payment, in currency (the payment's when it says none), as the money
// card lists it: by the provider's name under key, or by unnamed's words for a provider the words do not know, taken
// off; and the fee again when it is in the payment's currency, in which it comes off what the business keeps, or null
// when not.
function keptAs(payment: Payment, fee: number, currency: string, key: string, unnamed: string) {
  const cur = currency || payment.currency;
  const named = `payments.view.${key}.${payment.provider}`;
  return {
    label: te(named) ? t(named) : t(`payments.view.${unnamed}`),
    amount: words.amount(fee === 0 ? 0 : -fee, cur),
    fee: cur === payment.currency ? fee : null,
  };
}
// The invoices a bank payment is for, as its alert names them, and who is emailed if the bank returns it: the
// customer's contact, by name, or the customer.
const forInvoices = computed(() => listParts(asItCame.value.map((x) => x.number)));
// How many invoices it paid, each once, however it paid them, for a refund to say what it comes off.
const invoicesPaid = computed(() => new Set((p.value?.paid ?? []).map((x) => x.number)).size);
const told = computed(() => p.value?.contact || t("payments.view.theCustomer"));
// The bank's reason for returning one, as the alert's sentence ends it; "" when the bank gave none.
const reasonOf = (said: string): string => said.trim().replace(/[.!]+$/, "");
const returnedWhy = computed(() => reasonOf(p.value?.failure ?? ""));

// What went back of it, and why: a refund's note when staff wrote one, or the reason it was given for, a dispute lost
// among them; nothing for a trail's entry that wrote down neither, rather than a key with no words. The money of a lost
// dispute that came back is in the Refunds card alone (refunds); what stands given back (standing) leaves it out.
const refunds = computed(() => p.value?.refunds ?? []);
const standing = computed(() => refunds.value.filter((r) => !r.reversed_on));
const refunded = computed(() => standing.value.reduce((sum, r) => sum + r.amount, 0));
const last = computed(() => standing.value.at(-1) ?? null);
const why = (r: { reason: string; note: string }): string =>
  r.note || (saidReasons.includes(r.reason) ? t(`payments.refund.reasons.${r.reason}`) : "");
const canRefund = computed(() => session.can("payments.refund") && (p.value?.refundable ?? 0) > 0);
// What the payment provider keeps of its own on a refund, in its words, for one the words know; and whether the last
// refund of a payment that carried a card fee kept all of it.
const keepsOwn = computed(() => {
  const key = `payments.view.keepsOwn.${p.value?.provider ?? ""}`;
  return te(key) ? t(key) : "";
});
const feeKept = computed(() => online.value && (p.value?.fee ?? 0) > 0 && last.value?.fee === 0);
const refundedOnKeypath = computed(() => {
  if (!feeKept.value) {
    return "payments.view.refundedOn";
  }
  return paypal.value ? "payments.view.refundedOnPayPalFeeKept" : "payments.view.refundedOnFeeKept";
});
// Where a refund of one paid with PayPal goes: through PayPal to the account it came from, when PayPal said which.
const throughPayPal = computed(() =>
  p.value?.payer_email
    ? t("payments.view.throughPayPalTo", { email: p.value.payer_email })
    : t("payments.view.throughPayPal"),
);
// Where a dispute is answered, by the provider that took the payment, for one the words know.
const answered = computed(() => {
  const key = `payments.view.answered.${p.value?.provider ?? ""}`;
  return te(key) ? t(key) : "";
});
const refunding = ref(false);
// The amount the refund window starts at: all of what can go back from the head's Refund, or the money marked to give
// back from the alert that says it is waiting.
const refundStart = ref(0);
function refund(start: number): void {
  refundStart.value = start;
  refunding.value = true;
}
function given(read: Payment): void {
  const back = read.refunds.at(-1);
  toasts.success(t("payments.refund.done", { amount: amount(back?.amount ?? 0), number: read.number }));
  payment.data.value = read;
}

// Money marked to give back as the payment was recorded, which no refund has taken yet: an alert over the page says how
// much, that it is listed under Refunds, and what to do, with Refund it, which opens the refund window at that amount,
// for those who may give money back, and Keep as account credit, for those who record payments, which keeps it as the
// customer's credit after all, as when it was marked by mistake.
const giveBack = computed(() => (returned.value ? 0 : (p.value?.give_back ?? 0)));
const canKeep = computed(() => session.can("payments.record"));
const keeping = ref(false);
async function keep(): Promise<void> {
  const number = p.value?.number;
  if (keeping.value || !number) {
    return;
  }
  keeping.value = true;
  const kept = giveBack.value;
  try {
    const read = await keepAsCredit(number);
    toasts.success(t("payments.view.keptAsCredit", { amount: amount(kept), customer: read.customer.name }));
    payment.data.value = read;
  } catch (e) {
    toasts.error(errorMessage(e));
  } finally {
    keeping.value = false;
  }
}

// Where the receipt went: an email that failed, which nobody has dealt with, first; else the addresses it is on its way
// to while any waits to go, or those it went to once each has gone; nothing for a receipt never emailed, or one whose
// every email failed and was dealt with.
type ReceiptSaid = { kind: "failed"; email: ReceiptEmail } | { kind: "queued" | "sent"; to: string } | { kind: "none" };
const emails = computed(() => p.value?.receipt_emails ?? []);
const gone = computed(() => emails.value.filter((e) => e.status === "sent"));
const receiptSaid = computed<ReceiptSaid>(() => {
  const failed = emails.value.find((e) => e.error !== "");
  if (failed) {
    return { kind: "failed", email: failed };
  }
  const going = emails.value.filter((e) => e.status !== "failed");
  if (going.some((e) => e.status === "queued")) {
    return { kind: "queued", to: words.toWhom(going.map((e) => e.to)) };
  }
  return gone.value.length ? { kind: "sent", to: words.toWhom(gone.value.map((e) => e.to)) } : { kind: "none" };
});

// The trail says who recorded the payment, in bold, how it came and the invoices it went to, as the entry recorded
// them, each number kept whole where the line breaks, or, for one paid online, who paid them with which card, in blue
// as the drawing has it; who gave back how much of it, and why, in amber, a dispute lost among them; who kept money
// marked to give back as account credit after all, and the provider's word that a dispute was won, that an inquiry
// closed with no dispute, or that a lost dispute was reversed, its money back, in green, or in amber when that money
// is left to record by hand; and the provider's word that a dispute was lost for more than was left of the payment,
// with what was recorded lost and that the provider usually gives back what was refunded before, or in another
// currency, which BillCycle took no more off, in red; an entry it has no words for yet is left out. The
// receipt's emails join it once
// they have gone, at the time the last of them went, among the entries by time, the latest first; and so, for a bank
// payment, do the emails that told the customer it started, as the drawing has them, and that the bank returned it,
// each naming who they went to.
const ACTIONS = [
  "payments.recorded",
  "payments.paid_online",
  "payments.bank_started",
  "payments.cleared",
  "payments.returned",
  "payments.refunded",
  "payments.kept_as_credit",
  "payments.dispute_won",
  "payments.inquiry_closed",
  "payments.dispute_reversed",
  "payments.dispute_over",
  "payments.dispute_currency",
];
// disputeAmount is what an entry about a dispute's end says of money, by the name it gave it, in the currency it
// names, which the payment's is but for a dispute lost in another.
const disputeAmount = (e: TrailEntry, name: string): string =>
  words.amount(Number(e.details[name] ?? 0), String(e.details.currency || (p.value?.currency ?? "USD")));
const shown = (e: TrailEntry): boolean => ACTIONS.includes(e.action);
type TrailItem =
  | { at: string; entry: TrailEntry }
  | { at: string; to: string }
  | { at: string; event: ProviderEvent }
  | { at: string; told: BankEmail["template"]; who: string }
  | { at: string; issued: string };
const items = computed<TrailItem[]>(() => {
  const list: TrailItem[] = (p.value?.trail ?? []).filter(shown).map((e) => ({ at: e.occurred_at, entry: e }));
  // An invoice a subscription's run sent, which the payment paid, starts the trail, as drawn: "INV-2026-0395 issued by
  // its subscription", at the moment the run sent it.
  const issued = new Set<string>();
  for (const x of p.value?.paid ?? []) {
    if (x.run_sent && !issued.has(x.number)) {
      issued.add(x.number);
      list.push({ at: x.run_sent, issued: x.number });
    }
  }
  for (const e of p.value?.events ?? []) {
    list.push({ at: e.received_at, event: e });
  }
  const times = gone.value.map((e) => e.sent_at).filter((at): at is string => at !== null);
  if (times.length) {
    const last = times.reduce((a, b) => (Date.parse(b) > Date.parse(a) ? b : a));
    list.push({ at: last, to: words.toWhom(gone.value.map((e) => e.to)) });
  }
  // The return is put first so that, should both go at once, as when mail was held up, the trail still reads latest
  // first.
  for (const told of ["bank_returned", "bank_started"] as const) {
    const went = (p.value?.bank_emails ?? []).filter((e) => e.template === told && e.status === "sent" && e.sent_at);
    if (went.length) {
      const last = went.map((e) => e.sent_at!).reduce((a, b) => (Date.parse(b) > Date.parse(a) ? b : a));
      list.push({ at: last, told, who: words.toWhom(went.map((e) => e.name || e.to)) });
    }
  }
  return list.sort((a, b) => Date.parse(b.at) - Date.parse(a.at));
});
// The events that say a payment went through, which the trail says confirmed it: Stripe's payment, and PayPal's
// capture.
const CONFIRMING = ["payment_intent.succeeded", "PAYMENT.CAPTURE.COMPLETED"];
function eventLine(e: ProviderEvent): { keypath: string; tone: string } {
  if (e.status === "failed" && !e.handled) {
    return { keypath: "payments.view.eventFailed", tone: "danger" };
  }
  if (e.status === "processed" && CONFIRMING.includes(e.type)) {
    return { keypath: "payments.view.eventConfirmed", tone: "ok" };
  }
  return { keypath: "payments.view.eventSaid", tone: "" };
}
const entryWhy = (e: TrailEntry): string =>
  why({ reason: String(e.details.reason ?? ""), note: String(e.details.note ?? "") });
// The card or bank account an entry paid with, as the entry wrote it down: "Visa ••4242", "Ledyard Bank ••3307".
const wayOf = (e: TrailEntry): string =>
  words.how({
    method: String(e.details.method ?? ""),
    reference: "",
    card: String(e.details.card ?? ""),
    bank: String(e.details.bank ?? ""),
    last4: String(e.details.last4 ?? ""),
  });
// The words of one paid online by who paid it: what they paid, with which card, or from which bank, and where from; of
// one staff charged: what they charged, and for what; or of one autopay charged by itself, as the drawing's: what it
// charged, and for what.
function paidKeypath(e: TrailEntry): string {
  // Staff charged the customer's saved card or bank account with it, with their agreement, or tried autopay now.
  if (e.details.charged === true) {
    return invoicesOf(e).length ? "payments.view.chargedEntry" : "payments.view.chargedNothing";
  }
  if (e.details.autopay === true) {
    return invoicesOf(e).length ? "payments.view.autopayEntry" : "payments.view.autopayNothing";
  }
  const started = e.action === "payments.bank_started";
  const some = invoicesOf(e).length > 0;
  // One paid from an invoice's emailed link says so, as the drawing's does; one paid in the portal, or before the
  // trail kept where it was paid from, says it was paid in the portal.
  if (e.details.through === "link") {
    if (started) {
      return some ? "payments.view.bankStartedLinkEntry" : "payments.view.bankStartedLinkNothing";
    }
    return some ? "payments.view.paidOnlineLinkEntry" : "payments.view.paidOnlineLinkNothing";
  }
  if (some) {
    return started ? "payments.view.bankStartedEntry" : "payments.view.paidOnlineEntry";
  }
  return started ? "payments.view.bankStartedNothing" : "payments.view.paidOnlineNothing";
}
// The words of one staff recorded: how it came and the invoices it went to, with what was kept as account credit beside
// them, or marked to give back, or that all of it was; an entry that wrote down neither says only how it came.
function recordedKeypath(e: TrailEntry): string {
  const back = Number(e.details.give_back ?? 0) > 0;
  const credit = back || Number(e.details.credit ?? 0) > 0;
  const kept = back ? "GiveBack" : "Credit";
  if (!invoicesOf(e).length) {
    return credit ? `payments.view.recordedAs${kept}` : "payments.view.recordedNothing";
  }
  return credit ? `payments.view.recorded${kept}` : "payments.view.recorded";
}
// listParts is numbers as a sentence lists them, "INV-2026-0401 and INV-2026-0402", each number marked so that it is
// kept whole where the line breaks.
function listParts(numbers: string[]): { value: string; number: boolean }[] {
  return new Intl.ListFormat(locale.value, { type: "conjunction" })
    .formatToParts(numbers)
    .map((part) => ({ value: part.value, number: part.type === "element" }));
}
function invoicesOf(e: TrailEntry): { value: string; number: boolean }[] {
  const list = Array.isArray(e.details.invoices) ? e.details.invoices : [];
  return listParts(
    list
      .map((x) => (typeof x === "object" && x !== null ? (x as Record<string, unknown>).number : null))
      .filter((n): n is string => typeof n === "string"),
  );
}
</script>

<template>
  <div v-if="payment.error.value" class="alert alert-danger" role="alert">{{ payment.error.value }}</div>
  <template v-if="p">
    <PageHead :title="p.number">
      <template #title>
        <span>{{ p.number }}</span>
        <StatusBadge v-bind="words.badge(p.status)">{{ words.status(p.status) }}</StatusBadge>
      </template>
      <template #sub>
        <I18nT keypath="payments.view.sub" scope="global">
          <template #customer>
            <RouterLink
              :to="{ name: 'admin-customer', params: { slug: p.customer.slug } }"
              class="fw-semibold link-body-emphasis"
              >{{ p.customer.name }}</RouterLink
            >
          </template>
          <template #date>{{ longDay(p.received_on) }}</template>
          <template #how>{{ how }}</template>
        </I18nT>
      </template>
      <template v-if="receipted(p.status) || canRefund" #actions>
        <a
          v-if="receipted(p.status)"
          :href="receiptPDF(p.number)"
          target="_blank"
          rel="noopener"
          class="btn btn-outline-secondary d-inline-flex align-items-center gap-2"
        >
          <i class="bi bi-receipt" aria-hidden="true"></i>{{ t("payments.view.receipt") }}
        </a>
        <button
          v-if="canRefund"
          type="button"
          class="btn btn-outline-secondary d-inline-flex align-items-center gap-2"
          @click="refund(0)"
        >
          <i class="bi bi-arrow-counterclockwise" aria-hidden="true"></i
          >{{ paypal ? t("payments.view.refundThroughPayPal") : t("payments.view.refund") }}
        </button>
      </template>
    </PageHead>

    <div
      v-if="p.status === 'disputed'"
      class="alert alert-danger d-flex gap-2 align-items-start"
      :class="{ 'bc-alert-acts': p.dashboard_url }"
      role="note"
    >
      <i class="bi bi-exclamation-octagon-fill flex-none mt-1" aria-hidden="true"></i>
      <I18nT
        :keypath="paypal ? 'payments.view.disputedPayPal' : 'payments.view.disputed'"
        tag="div"
        class="flex-grow-1 min-w-0"
        scope="global"
      >
        <template #disputed
          ><b>{{ t("payments.view.disputedHead") }}</b></template
        >
        <template #answer>{{ answered }}</template>
      </I18nT>
      <div v-if="p.dashboard_url" class="flex-none d-flex flex-wrap gap-2 bc-alert-act">
        <a
          :href="p.dashboard_url"
          target="_blank"
          rel="noopener"
          class="btn btn-sm btn-outline-secondary d-inline-flex align-items-center gap-2"
        >
          <i class="bi bi-box-arrow-up-right" aria-hidden="true"></i
          >{{ t("payments.view.openIn", { provider: providerName }) }}
        </a>
      </div>
    </div>
    <div v-if="clearing && p.clears_on" class="alert alert-info d-flex gap-2 align-items-start" role="status">
      <i class="bi bi-hourglass-split flex-none mt-1" aria-hidden="true"></i>
      <div class="flex-grow-1 min-w-0">
        <b>{{ t("payments.view.clearingHead") }}</b>
        {{ t("payments.view.clearingLine", { day: longDay(p.clears_on) }) }}
        <I18nT v-if="p.paid.length" keypath="payments.view.clearingInvoices" :plural="p.paid.length" scope="global">
          <template #invoices
            ><template v-for="(part, j) in forInvoices" :key="j"
              ><span v-if="part.number" class="text-nowrap">{{ part.value }}</span
              ><template v-else>{{ part.value }}</template></template
            ></template
          >
          <template #who>{{ told }}</template>
        </I18nT>
      </div>
    </div>
    <div v-if="bank && returned" class="alert alert-danger d-flex gap-2 align-items-start" role="note">
      <i class="bi bi-exclamation-octagon-fill flex-none mt-1" aria-hidden="true"></i>
      <div class="flex-grow-1 min-w-0">
        <b>{{ t("payments.view.returnedHead") }}</b>
        {{ returnedWhy ? t("payments.view.returnedWhy", { why: returnedWhy }) : t("payments.view.returnedNoWhy") }}
        <I18nT v-if="p.paid.length" keypath="payments.view.returnedInvoices" :plural="p.paid.length" scope="global">
          <template #invoices
            ><template v-for="(part, j) in forInvoices" :key="j"
              ><span v-if="part.number" class="text-nowrap">{{ part.value }}</span
              ><template v-else>{{ part.value }}</template></template
            ></template
          >
          <template #who>{{ told }}</template>
        </I18nT>
      </div>
    </div>
    <div
      v-if="giveBack > 0"
      class="alert alert-warning d-flex gap-2 align-items-start"
      :class="{ 'bc-alert-acts': canRefund || canKeep }"
      role="status"
    >
      <i class="bi bi-arrow-counterclockwise flex-none mt-1" aria-hidden="true"></i>
      <I18nT keypath="payments.view.toGiveBack" tag="div" class="flex-grow-1 min-w-0" scope="global">
        <template #amount
          ><b>{{ t("payments.view.toGiveBackAmount", { amount: amount(giveBack) }) }}</b></template
        >
      </I18nT>
      <div v-if="canRefund || canKeep" class="flex-none d-flex flex-wrap gap-2 bc-alert-act">
        <button v-if="canRefund" type="button" class="btn btn-sm btn-outline-secondary" @click="refund(giveBack)">
          {{ t("payments.view.refundIt", { amount: amount(giveBack) }) }}
        </button>
        <button v-if="canKeep" type="button" class="btn btn-sm btn-outline-secondary" :disabled="keeping" @click="keep">
          {{ t("payments.view.keepAsCredit") }}
        </button>
      </div>
    </div>
    <div v-if="last" class="alert alert-secondary d-flex gap-2 align-items-start" role="status">
      <i class="bi bi-info-circle flex-none mt-1" aria-hidden="true"></i>
      <I18nT :keypath="refundedOnKeypath" tag="div" class="flex-grow-1 min-w-0" scope="global">
        <template #refunded
          ><b>{{ t("payments.view.refundedAmount", { amount: amount(last.amount) }) }}</b></template
        >
        <template #date>{{ longDay(last.refunded_on) }}</template>
        <template #why>{{ why(last) }}</template>
      </I18nT>
    </div>

    <div class="row g-4">
      <div class="col-xl-7 d-grid gap-4 align-content-start">
        <div class="card">
          <div class="card-header">
            <div class="min-w-0">
              <h2>{{ t("payments.view.money") }}</h2>
            </div>
          </div>
          <div class="card-body">
            <div class="bc-label">{{ label }}</div>
            <div class="bc-figure">{{ amount(p.amount + p.fee) }}</div>
            <div class="mt-3">
              <div class="bc-row-line">
                <span class="text-body-secondary">{{ t("payments.view.towardInvoices") }}</span><span
                  class="text-end bc-money"
                  >{{ amount(towardInvoices) }}</span
                >
              </div>
              <div v-if="keptAsCredit > 0 && !returned" class="bc-row-line">
                <span class="text-body-secondary">{{
                  markedToGiveBack ? t("payments.view.giveBack") : t("payments.view.credit")
                }}</span><span class="text-end bc-money">{{ amount(keptAsCredit) }}</span>
              </div>
              <div v-if="p.fee > 0" class="bc-row-line">
                <span class="text-body-secondary">{{ feeLine }}</span><span class="text-end bc-money">{{
                  amount(p.fee)
                }}</span>
              </div>
              <div v-else class="bc-row-line">
                <span class="text-body-secondary">{{
                  bank ? t("payments.view.processingFee") : t("payments.view.fees")
                }}</span><span class="text-end text-body-secondary">{{
                  bank ? t("payments.view.noFeeBank") : t("payments.view.noFees")
                }}</span>
              </div>
              <div v-for="(r, i) in standing" :key="i" class="bc-row-line">
                <span class="text-body-secondary">{{
                  t("payments.view.refunded", { day: calendarDay(r.refunded_on) })
                }}</span><span class="text-end bc-money">{{ amount(-r.amount) }}</span>
              </div>
              <div v-if="kept" class="bc-row-line" data-test="provider-kept">
                <span class="text-body-secondary">{{ kept.label }}</span><span class="text-end bc-money">{{
                  kept.amount
                }}</span>
              </div>
              <div v-if="disputes" class="bc-row-line" data-test="dispute-kept">
                <span class="text-body-secondary">{{ disputes.label }}</span><span class="text-end bc-money">{{
                  disputes.amount
                }}</span>
              </div>
              <div v-if="(!kept || kept.fee !== null) && (!disputes || disputes.fee !== null)" class="bc-row-line">
                <b class="text-body">{{ returned ? t("payments.view.moved") : keeps }}</b><b
                  class="text-end bc-money"
                  >{{ amount(returned ? 0 : p.amount + p.fee - refunded - (kept?.fee ?? 0) - (disputes?.fee ?? 0)) }}</b
                >
              </div>
            </div>
          </div>
        </div>
        <div class="card">
          <div class="card-header">
            <div class="min-w-0">
              <h2>{{ returned ? t("payments.view.whatItWasFor") : t("payments.view.whatItPaid") }}</h2>
            </div>
          </div>
          <div class="table-responsive">
            <table class="table table-hover align-middle mb-0">
              <thead>
                <tr>
                  <th scope="col">{{ t("payments.view.invoice") }}</th>
                  <th scope="col" class="d-none d-md-table-cell">{{ t("payments.view.for") }}</th>
                  <th scope="col" class="bc-money">
                    {{ returned ? t("payments.view.tried") : t("payments.view.applied") }}
                  </th>
                </tr>
              </thead>
              <tbody>
                <tr
                  v-for="(x, i) in p.paid"
                  :key="`${x.number}:${i}`"
                  class="bc-row-open"
                  @click="openInvoice(x.number, $event)"
                >
                  <td>
                    <RouterLink
                      :to="{ name: 'admin-invoice', params: { number: x.number } }"
                      class="fw-semibold text-reset text-decoration-none text-nowrap"
                      >{{ x.number }}</RouterLink
                    >
                    <span v-if="x.from_credit" class="bc-cell-sub">{{
                      t("payments.view.creditApplied", { day: calendarDay(x.applied_on), who: x.applied_by })
                    }}</span>
                  </td>
                  <td class="d-none d-md-table-cell">{{ x.title }}</td>
                  <td class="bc-money">{{ amount(x.amount) }}</td>
                </tr>
                <tr v-if="!returned && p.credit > 0">
                  <td>
                    <span class="fw-semibold text-nowrap">{{ t("payments.view.credit") }}</span>
                    <span class="bc-cell-sub d-md-none">{{
                      clearing ? t("payments.view.creditOnceCleared") : t("payments.view.creditKept")
                    }}</span>
                  </td>
                  <td class="d-none d-md-table-cell">
                    {{ clearing ? t("payments.view.creditOnceCleared") : t("payments.view.creditKept") }}
                  </td>
                  <td class="bc-money">{{ amount(p.credit) }}</td>
                </tr>
                <tr v-if="!returned && p.give_back > 0">
                  <td>
                    <span class="fw-semibold text-nowrap">{{ t("payments.view.giveBack") }}</span>
                    <span class="bc-cell-sub d-md-none">{{ t("payments.view.giveBackListed") }}</span>
                  </td>
                  <td class="d-none d-md-table-cell">{{ t("payments.view.giveBackListed") }}</td>
                  <td class="bc-money">{{ amount(p.give_back) }}</td>
                </tr>
              </tbody>
            </table>
          </div>
        </div>
        <div v-if="!returned" class="card">
          <div class="card-header">
            <div class="min-w-0">
              <h2>{{ t("payments.view.refunds") }}</h2>
            </div>
          </div>
          <template v-if="refunds.length">
            <ul class="list-group list-group-flush">
              <li v-for="(r, i) in refunds" :key="i" class="list-group-item d-flex flex-wrap align-items-center gap-3">
                <i class="bi bi-arrow-counterclockwise text-body-secondary" aria-hidden="true"></i>
                <div class="flex-grow-1 min-w-0 bc-refund-line">
                  <div class="fw-semibold bc-money">{{ amount(r.amount) }}</div>
                  <div class="small text-body-secondary">
                    {{
                      online
                        ? t("payments.view.refundLineTo", {
                            date: dayAndYear(r.refunded_on),
                            card: words.how(p),
                            who: r.refunded_by,
                            why: why(r),
                          })
                        : t("payments.view.refundLine", {
                            date: dayAndYear(r.refunded_on),
                            who: r.refunded_by,
                            why: why(r),
                          })
                    }}
                  </div>
                  <div v-if="r.reversed_on" class="small text-body-secondary" data-test="refund-reversed">
                    {{ t("payments.view.reversedLine", { date: dayAndYear(r.reversed_on) }) }}
                  </div>
                </div>
                <StatusBadge v-if="r.reversed_on" tone="ok">{{ t("payments.view.reversed") }}</StatusBadge>
                <StatusBadge v-else v-bind="words.badge('refunded')">{{ words.status("refunded") }}</StatusBadge>
              </li>
            </ul>
            <p v-if="p.refundable > 0" class="small text-body-secondary m-0 px-3 py-2 border-top">
              {{ t("payments.view.stillRefundable", { amount: amount(p.refundable) }) }}
            </p>
          </template>
          <p v-else-if="p.status === 'disputed'" class="small text-body-secondary m-0 p-3">
            {{ t("payments.view.nothingRefundedDisputed") }}
          </p>
          <p v-else-if="clearing" class="small text-body-secondary m-0 p-3">
            {{ t("payments.view.refundableOnceCleared") }}
          </p>
          <p v-else-if="paypal && online" class="small text-body-secondary m-0 p-3">
            {{
              t(p.fee > 0 ? "payments.view.nothingRefundedPayPal" : "payments.view.nothingRefundedPayPalNoFee", {
                through: throughPayPal,
                keeps: startSentence(keepsOwn),
              })
            }}
          </p>
          <I18nT
            v-else-if="online"
            :keypath="p.fee > 0 ? 'payments.view.nothingRefunded' : 'payments.view.nothingRefundedNoFee'"
            tag="p"
            class="small text-body-secondary m-0 p-3"
            scope="global"
          >
            <template #refund
              ><button
                v-if="canRefund"
                type="button"
                class="btn btn-link p-0 align-baseline bc-small-link"
                @click="refunding = true"
              >
                {{ t("payments.view.refundAllOrPart") }}</button
              ><template v-else>{{ t("payments.view.refundAllOrPart") }}</template></template
            >
            <template #keeps>{{ keepsOwn }}</template>
          </I18nT>
          <p v-else class="small text-body-secondary m-0 p-3">
            {{ p.method === "check" ? t("payments.view.checkRefunds") : t("payments.view.byHandRefunds") }}
          </p>
        </div>
      </div>
      <div class="col-xl-5 d-grid gap-4 align-content-start">
        <div class="card">
          <div class="card-header">
            <div class="min-w-0">
              <h2>{{ t("payments.view.details") }}</h2>
            </div>
          </div>
          <div class="card-body">
            <dl class="bc-dl">
              <dt>{{ t("payments.view.customer") }}</dt>
              <dd>
                <RouterLink
                  :to="{ name: 'admin-customer', params: { slug: p.customer.slug } }"
                  class="fw-semibold link-body-emphasis text-decoration-none"
                  >{{ p.customer.name }}</RouterLink
                >
              </dd>
              <dt>{{ t("payments.view.method") }}</dt>
              <dd>
                <MethodLine :way="p" /><span v-if="expires" class="d-block small text-body-secondary">{{
                  t("payments.view.expires", { date: expires })
                }}</span
                ><span v-if="p.payer_email" class="d-block small text-body-secondary text-break">{{
                  t("payments.view.paidFromAccount", { email: p.payer_email })
                }}</span
                ><span v-if="autopaySince" class="d-block small text-body-secondary" data-test="autopay-since">{{
                  autopaySince
                }}</span>
              </dd>
              <template v-if="reference">
                <dt>{{ t("payments.view.reference") }}</dt>
                <dd class="text-break">{{ reference }}</dd>
              </template>
              <dt>{{ t("payments.view.when") }}</dt>
              <dd>{{ when }}</dd>
              <template v-if="p.cleared_on">
                <dt>{{ t("payments.view.cleared") }}</dt>
                <dd>{{ dayAndYear(p.cleared_on) }}</dd>
              </template>
              <dt>{{ t("payments.view.how") }}</dt>
              <dd>{{ howInFull }}</dd>
              <template v-if="providerID.id">
                <dt>{{ providerID.label }}</dt>
                <dd>
                  <div class="bc-code">
                    <span class="text-break user-select-all">{{ providerID.id }}</span>
                    <button
                      v-if="canCopy"
                      type="button"
                      class="btn btn-outline-secondary btn-sm"
                      :title="t('payments.view.copy')"
                      :aria-label="t('payments.view.copy')"
                      @click="copy"
                    >
                      <i class="bi" :class="copied ? 'bi-check-lg' : 'bi-copy'" aria-hidden="true"></i>
                    </button>
                  </div>
                </dd>
              </template>
              <template v-if="receipted(p.status)">
                <dt>{{ t("payments.view.receipt") }}</dt>
                <dd>
                  <I18nT v-if="receiptSaid.kind === 'failed'" keypath="payments.view.receiptFailed" scope="global">
                    <template #failure
                      ><span class="text-warning-emphasis text-break">{{
                        t("payments.view.receiptNotSent", { to: receiptSaid.email.to, why: receiptSaid.email.error })
                      }}</span></template
                    >
                    <template #fix
                      ><RouterLink
                        :to="{
                          name: 'admin-emails',
                          query: { status: 'failed', email: String(receiptSaid.email.id) },
                        }"
                        >{{ t("payments.view.fixIt") }}</RouterLink
                      ></template
                    >
                  </I18nT>
                  <I18nT
                    v-else-if="receiptSaid.kind !== 'none'"
                    :keypath="
                      receiptSaid.kind === 'queued' ? 'payments.view.receiptOnItsWay' : 'payments.view.receiptEmailed'
                    "
                    scope="global"
                  >
                    <template #receipt
                      ><a :href="receiptPDF(p.number)" target="_blank" rel="noopener" class="text-nowrap">{{
                        p.receipt
                      }}</a></template
                    >
                    <template #to
                      ><span class="text-break">{{ receiptSaid.to }}</span></template
                    >
                  </I18nT>
                  <a v-else :href="receiptPDF(p.number)" target="_blank" rel="noopener" class="text-nowrap">{{
                    p.receipt
                  }}</a>
                </dd>
              </template>
              <template v-else>
                <dt>{{ t("payments.view.receipt") }}</dt>
                <dd>{{ clearing ? t("payments.view.receiptWhenCleared") : t("payments.view.noReceipt") }}</dd>
              </template>
            </dl>
            <template v-if="fieldsListed.length > 0">
              <hr />
              <div class="bc-label mb-2">{{ t("customFields.card") }}</div>
              <CustomFieldList :fields="fieldsListed" :values="fieldValues" data-test="custom-fields" />
            </template>
          </div>
        </div>
        <div class="card">
          <div class="card-header">
            <div class="min-w-0">
              <h2>{{ t("payments.view.trail") }}</h2>
            </div>
          </div>
          <div class="card-body">
            <ul class="bc-tl">
              <li v-if="p.clears_on" class="accent">
                {{ t("payments.view.expected") }}<span class="when">{{ calendarDay(p.clears_on) }}</span>
              </li>
              <template v-for="(item, i) in items" :key="i">
                <li v-if="'to' in item" class="ok">
                  {{ t("payments.view.receiptSent", { receipt: p.receipt, to: item.to })
                  }}<span class="when">{{ startSentence(dayAndTime(item.at)) }}</span>
                </li>
                <li v-else-if="'told' in item">
                  {{ t(`payments.view.told.${item.told}`, { who: item.who })
                  }}<span class="when">{{ startSentence(dayAndTime(item.at)) }}</span>
                </li>
                <li v-else-if="'issued' in item">
                  {{ t("payments.view.issuedByRun", { number: item.issued })
                  }}<span class="when">{{ startSentence(dayAndTime(item.at)) }}</span>
                </li>
                <li v-else-if="'event' in item" :class="eventLine(item.event).tone">
                  <I18nT :keypath="eventLine(item.event).keypath" scope="global">
                    <template #provider>{{ eventWords.provider(item.event.provider) }}</template>
                    <template #type
                      ><RouterLink
                        v-if="session.can('records.read')"
                        :to="{ name: 'admin-payment-events', params: { event: item.event.event } }"
                        >{{ item.event.type }}</RouterLink
                      ><template v-else>{{ item.event.type }}</template></template
                    > </I18nT
                  ><span class="when">{{ startSentence(dayAndTime(item.at)) }}</span>
                </li>
                <li v-else-if="item.entry.action === 'payments.refunded'" class="warn">
                  <I18nT keypath="payments.view.refundedEntry" scope="global">
                    <template #who
                      ><b>{{ item.entry.actor_name }}</b></template
                    >
                    <template #amount>{{ amount(Number(item.entry.details.amount ?? 0)) }}</template>
                    <template #why>{{ entryWhy(item.entry) }}</template> </I18nT
                  ><span class="when">{{ startSentence(dayAndTime(item.at)) }}</span>
                </li>
                <li v-else-if="item.entry.action === 'payments.kept_as_credit'" class="ok">
                  <I18nT keypath="payments.view.keptEntry" scope="global">
                    <template #who
                      ><b>{{ item.entry.actor_name }}</b></template
                    >
                    <template #amount>{{ amount(Number(item.entry.details.amount ?? 0)) }}</template> </I18nT
                  ><span class="when">{{ startSentence(dayAndTime(item.at)) }}</span>
                </li>
                <li v-else-if="item.entry.action === 'payments.dispute_won'" class="ok">
                  <I18nT keypath="payments.view.disputeWonEntry" scope="global">
                    <template #who
                      ><b>{{ item.entry.actor_name }}</b></template
                    > </I18nT
                  ><span class="when">{{ startSentence(dayAndTime(item.at)) }}</span>
                </li>
                <li v-else-if="item.entry.action === 'payments.inquiry_closed'" class="ok">
                  <I18nT keypath="payments.view.inquiryClosedEntry" scope="global">
                    <template #who
                      ><b>{{ item.entry.actor_name }}</b></template
                    > </I18nT
                  ><span class="when">{{ startSentence(dayAndTime(item.at)) }}</span>
                </li>
                <li
                  v-else-if="item.entry.action === 'payments.dispute_reversed'"
                  :class="item.entry.details.settled === false ? 'warn' : 'ok'"
                >
                  <I18nT
                    :keypath="
                      item.entry.details.settled === false
                        ? 'payments.view.disputeReversedByHandEntry'
                        : 'payments.view.disputeReversedEntry'
                    "
                    scope="global"
                  >
                    <template #who
                      ><b>{{ item.entry.actor_name }}</b></template
                    >
                    <template #amount>{{ disputeAmount(item.entry, "amount") }}</template> </I18nT
                  ><span class="when">{{ startSentence(dayAndTime(item.at)) }}</span>
                </li>
                <li v-else-if="item.entry.action === 'payments.dispute_over'" class="danger">
                  <I18nT keypath="payments.view.disputeOverEntry" scope="global">
                    <template #who
                      ><b>{{ item.entry.actor_name }}</b></template
                    >
                    <template #amount>{{ disputeAmount(item.entry, "amount") }}</template>
                    <template #left>{{ disputeAmount(item.entry, "left") }}</template>
                    <template #provider>{{ item.entry.actor_name }}</template> </I18nT
                  ><span class="when">{{ startSentence(dayAndTime(item.at)) }}</span>
                </li>
                <li v-else-if="item.entry.action === 'payments.dispute_currency'" class="danger">
                  <I18nT keypath="payments.view.disputeCurrencyEntry" scope="global">
                    <template #who
                      ><b>{{ item.entry.actor_name }}</b></template
                    >
                    <template #amount>{{ disputeAmount(item.entry, "amount") }}</template> </I18nT
                  ><span class="when">{{ startSentence(dayAndTime(item.at)) }}</span>
                </li>
                <li v-else-if="item.entry.action === 'payments.cleared'" class="ok">
                  {{ t("payments.view.clearedEntry")
                  }}<span class="when">{{ startSentence(dayAndTime(item.at)) }}</span>
                </li>
                <li v-else-if="item.entry.action === 'payments.returned'" class="danger">
                  {{
                    reasonOf(String(item.entry.details.reason ?? ""))
                      ? t("payments.view.returnedEntry", { why: reasonOf(String(item.entry.details.reason ?? "")) })
                      : t("payments.view.returnedEntryNoWhy")
                  }}<span class="when">{{ startSentence(dayAndTime(item.at)) }}</span>
                </li>
                <li
                  v-else-if="
                    item.entry.action === 'payments.paid_online' || item.entry.action === 'payments.bank_started'
                  "
                  class="accent"
                >
                  <I18nT :keypath="paidKeypath(item.entry)" scope="global">
                    <template #who>{{ item.entry.actor_name }}</template>
                    <template #card>{{ wayOf(item.entry) }}</template>
                    <template #bank>{{ wayOf(item.entry) }}</template>
                    <template #amount>{{ amount(Number(item.entry.details.amount ?? 0)) }}</template>
                    <template #invoices
                      ><template v-for="(part, j) in invoicesOf(item.entry)" :key="j"
                        ><span v-if="part.number" class="text-nowrap">{{ part.value }}</span
                        ><template v-else>{{ part.value }}</template></template
                      ></template
                    > </I18nT
                  ><span class="when">{{ startSentence(dayAndTime(item.at)) }}</span>
                </li>
                <li v-else class="ok">
                  <I18nT :keypath="recordedKeypath(item.entry)" scope="global">
                    <template #who
                      ><b>{{ item.entry.actor_name }}</b></template
                    >
                    <template #how>{{ label }}</template>
                    <template #credit>{{
                      amount(Number(item.entry.details.give_back ?? item.entry.details.credit ?? 0))
                    }}</template>
                    <template #invoices
                      ><template v-for="(part, j) in invoicesOf(item.entry)" :key="j"
                        ><span v-if="part.number" class="text-nowrap">{{ part.value }}</span
                        ><template v-else>{{ part.value }}</template></template
                      ></template
                    > </I18nT
                  ><span class="when">{{ startSentence(dayAndTime(item.at)) }}</span>
                </li>
              </template>
            </ul>
          </div>
        </div>
      </div>
    </div>
    <RefundModal
      v-if="session.can('payments.refund')"
      v-model:open="refunding"
      :number="p.number"
      :paid="p.amount"
      :fee="p.fee"
      :refundable="p.refundable"
      :refundable-fee="p.refundable_fee"
      :currency="p.currency"
      :received-on="p.received_on"
      :way="p"
      :provider="p.provider"
      :payer="p.payer_email"
      :invoices="invoicesPaid"
      :unapplied="p.credit + p.give_back"
      :start="refundStart"
      @refunded="given"
    />
  </template>
</template>
