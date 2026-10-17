<!-- SPDX-License-Identifier: Apache-2.0 -->
<script setup lang="ts">
import { computed, ref, watch } from "vue";
import { I18nT, useI18n } from "vue-i18n";
import { RouterLink, useRoute, useRouter } from "vue-router";

import { isRefusal } from "@/api/http";
import PageHead from "@/components/PageHead.vue";
import StatusBadge from "@/components/StatusBadge.vue";
import { useAction } from "@/composables/useAction";
import { useDayList } from "@/composables/useDayList";
import { useLoad } from "@/composables/useLoad";
import { useOpened } from "@/composables/useOpened";
import { usePageTitle } from "@/composables/usePageTitle";
import {
  getInvoice,
  getInvoiceEmail,
  invoicePDF,
  makeLink,
  remind,
  sendAgain,
  type Outgoing,
  type Sent,
} from "@/features/invoices/api";
import { usePortalLengths } from "@/composables/usePortalLengths";
import InvoiceHistory from "@/features/invoices/components/InvoiceHistory.vue";
import InvoicePayments from "@/features/invoices/components/InvoicePayments.vue";
import InvoiceSheet from "@/features/invoices/components/InvoiceSheet.vue";
import RemoveLateFeeModal from "@/features/invoices/components/RemoveLateFeeModal.vue";
import SendModal from "@/features/invoices/components/SendModal.vue";
import StaffFieldsCard from "@/features/invoices/components/StaffFieldsCard.vue";
import VoidModal from "@/features/invoices/components/VoidModal.vue";
import { useViewAsCustomer } from "@/features/customers/composables/useViewAsCustomer";
import { useInvoiceWords } from "@/features/invoices/composables/useInvoiceWords";
import { partPaid, stamped } from "@/features/invoices/paid";
import { staffOnly } from "@/features/invoices/sheet";
import {
  type Applied,
  type Charged,
  type Credit,
  getCredit,
  getInvoiceTries,
  getKept,
  type InvoiceAutopay,
  type Kept,
  type KeptMethod,
  type Payment,
  receiptPDF,
} from "@/features/payments/api";
import ApplyCreditModal from "@/features/payments/components/ApplyCreditModal.vue";
import AutopayTriesCard from "@/features/payments/components/AutopayTriesCard.vue";
import ChargeModal from "@/features/payments/components/ChargeModal.vue";
import RecordPaymentModal from "@/features/payments/components/RecordPaymentModal.vue";
import RefundModal from "@/features/payments/components/RefundModal.vue";
import { useAutopayActions } from "@/features/payments/composables/useAutopayActions";
import { usePaymentWords } from "@/features/payments/composables/usePaymentWords";
import { APPROVE, useTriesWords } from "@/features/payments/composables/useTriesWords";
import { expired, kindsOf, wayOf } from "@/features/portal-pay/saved";
import { useAdminSessionStore } from "@/stores/adminSession";
import { useOverdueStore } from "@/stores/overdue";
import { useToastsStore } from "@/stores/toasts";
import { calendarDay, daysApart, fromToday, localDay, longDay } from "@/utils/dates";

// An invoice sent, at /invoices/{number}, as the drawing's: on the left the sheet the customer sees, stamped with where
// it stands and printed as it was sent; on the right staff's side of it: what is owed and when, the link that opens it
// for the customer, and what has happened to it. On a phone staff's side comes first.
//
// Send emails it again, with a link of its own for each address, for a role that may send invoices; PDF opens it as its
// PDF prints, in a tab of its own, for everybody who sees it; More holds Void, for a role that may void them. A void
// invoice is said to be so over everything else, with why, and is sent no more. Send a reminder, under what is owed,
// sends an open invoice the reminder that fits the day now, for a role that may send invoices: a person chose it, so it
// goes even to an invoice or customer left out of reminders, though not to the customer's people who turned their own
// reminders off, and History says who sent it.
// The link is the one staff copy, which opens it as the customer's does; once every link has run out (they last 90
// days), a role that may send invoices makes a new one. An invoice nobody has is the not-found page, at the address
// asked for. View as customer opens the invoice in the customer's portal as their contact sees it, for a role that may,
// unless it is void, which the portal keeps out of sight.
//
// Record a payment, the first of what is owed's buttons, records a check, a transfer or cash towards it in a window over
// it, for a role that may record payments; the invoice is then read again, owing what is left. The Payments card lists
// what has paid it. Paid in full, it says so over everything else, with when, how and who recorded it, and its box says
// what it came to and when it was paid. A paid invoice is not sent again (there is nothing to ask for), and one any
// payment's money is still on is not voided: the server refuses it until that money has been refunded, so More is not
// offered; what credit notes paid of it is no bar, as voiding gives it back to them. Its box offers the receipt of the payment that paid the last of it, to download, and Refund, for a role that
// may give money back, when one payment paid it. Under Record a payment, the customer's saved card or bank account is
// offered to charge, with their agreement, for a role that may (charging). One autopay paid says so where it says how
// it was paid.
//
// An invoice autopay was declined at shows autopay's tries on a card of its own, after what is owed, as the drawing's,
// under a notice over the page while it is owed: how often the bank declined and why, and when autopay tries again,
// with Try now for a role that may charge; or, after the last try, what became of the invoice and of the customer's
// autopay.
//
// The customer's account credit, what their payments left over, is on a card of its own while the invoice is owed, as
// the drawing's, and is applied to it in a window over it for a role that may record payments.
//
// An overdue invoice with a late fee standing says so over the page, as the drawing's: how late it is, the fee and the
// day it was added, and the days after the due date its reminders went out, with Remove the fee for a role that may
// give money back, which removes the latest fee standing once a window has asked.
//
// The business's own fields it was sent with that a customer is shown print on the sheet, as the PDF prints them;
// those kept for staff alone are on a card of their own, before History.
const { t, locale } = useI18n();
const lengths = usePortalLengths();
const route = useRoute();
const router = useRouter();
const session = useAdminSessionStore();
const toasts = useToastsStore();
const overdue = useOverdueStore();
const words = useInvoiceWords();
const payWords = usePaymentWords();
const triesWords = useTriesWords();

const number = computed(() => String(route.params.number ?? ""));
const canSend = computed(() => session.can("invoices.send"));
const canVoid = computed(() => session.can("invoices.void"));
const canViewAs = computed(() => session.can("customers.view_as"));
const canRecord = computed(() => session.can("payments.record"));
const mayRefund = computed(() => session.can("payments.refund"));
const canCharge = computed(() => session.can("payments.charge"));
const viewing = useViewAsCustomer();

// One read is among what the search box lists as opened lately, by its ID, as the drafts the editor opens are.
const recent = useOpened();
const invoice = useLoad(async () => {
  try {
    const read = await getInvoice(number.value);
    recent.note(`invoice:${read.id}`);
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
const inv = computed(() => invoice.data.value);
const staffFields = computed(() => staffOnly(inv.value?.sent_as.fields ?? []));
// What credit notes paid of it, which voiding gives back to them: only money paid stands in the way of Void, as it must
// be refunded first.
const fromNotes = computed(() =>
  (inv.value?.payments ?? []).filter((p) => p.credit_note).reduce((sum, p) => sum + p.amount, 0),
);
// The invoice is read again when the address names another, and not at all once it names none, as it does for the
// moment the not-found page takes this one's place.
watch(
  number,
  (now) => {
    if (now) {
      void invoice.load();
    }
  },
  { immediate: true },
);
usePageTitle(() => inv.value?.number ?? "");

const voided = computed(() => inv.value?.status === "void");
const paid = computed(() => inv.value?.status === "paid");
// The payment that paid the last of it as it came in, the latest of those that did, whose receipt says so: what account
// credit paid later is on no receipt.
const lastPayment = computed(() => inv.value?.payments.filter((p) => !p.from_credit).at(-1) ?? null);
// Open is owed: due, or overdue.
const open = computed(() => inv.value?.status === "due" || inv.value?.status === "overdue");
const amount = (minor: number): string => words.amount(minor, inv.value?.currency ?? "USD");

// Under the figure: when it is due and how far off that is, how late it is, when it was paid and how, or when it was
// voided and by whom.
const late = computed(() =>
  inv.value?.status === "overdue" ? Math.max(1, daysApart(inv.value.due_on, inv.value.today)) : 0,
);
const dueLine = computed(() => {
  const x = inv.value;
  if (!x) {
    return "";
  }
  if (x.status === "void") {
    return t("invoices.view.voidedLine", {
      date: x.voided_at ? calendarDay(localDay(x.voided_at)) : "",
      who: x.voided_by,
    });
  }
  if (x.status === "paid") {
    const date = x.paid_on ? calendarDay(x.paid_on) : "";
    const only = x.payments.length === 1 ? x.payments[0]! : null;
    if (only?.from_credit) {
      return t("invoices.view.paidLineCredit", { date });
    }
    if (only?.autopay) {
      return t("invoices.view.paidLineAutopay", { date });
    }
    return only
      ? t("invoices.view.paidLine", { date, how: payWords.how(only) })
      : t("invoices.view.paidLineSeveral", { date, n: x.payments.length }, x.payments.length);
  }
  const date = calendarDay(x.due_on);
  return late.value
    ? t("invoices.view.lateLine", { date, n: late.value }, late.value)
    : t("invoices.view.dueLine", { date, when: fromToday(x.due_on, x.today) });
});

// The link as the drawing shows it: without its scheme, which a browser adds by itself, and free to break after the
// site's address, so that a long one breaks where it reads well. Under it, what it opens: as drawn, to view, download
// and pay, while the invoice says it can be paid online (its sheet's note on paying), and otherwise that it opens
// without signing in.
const shownLink = computed(() => {
  const bare = (inv.value?.staff_link ?? "").replace(/^https?:\/\//, "");
  const cut = bare.indexOf("/") + 1 || bare.length;
  return { site: bare.slice(0, cut), rest: bare.slice(cut) };
});

// The link, copied, all of it: the clipboard is there only on a page served over HTTPS or from the computer it is
// opened on, so without it there is no Copy, and the link is there to select, with one click. Copied says so on the
// button for a moment.
const canCopy = !!globalThis.navigator?.clipboard;
const copied = ref(false);
async function copy(): Promise<void> {
  if (!inv.value?.staff_link) {
    return;
  }
  try {
    await navigator.clipboard.writeText(inv.value.staff_link);
  } catch {
    // The browser said no: the link is still there to select.
    return;
  }
  copied.value = true;
  window.setTimeout(() => (copied.value = false), 2000);
}

const linking = useAction(async () => {
  invoice.data.value = await makeLink(number.value);
  toasts.success(t("invoices.view.linkMade"));
});

// ---- sending again and voiding
const sending = ref(false);
const loadEmail = () => getInvoiceEmail(number.value);
const send = (o: Outgoing): Promise<Sent> => sendAgain(number.value, o);
const and = (items: string[]): string => new Intl.ListFormat(locale.value, { type: "conjunction" }).format(items);
// Days are listed as drawn, "3, 7 and 14".
const dayList = useDayList();
function sentAgain(s: Sent): void {
  invoice.data.value = s;
  toasts.success(t("invoices.sending.sent", { number: s.number, to: and(s.send_to) }));
}

const reminding = useAction(async () => {
  const s = await remind(number.value);
  invoice.data.value = s;
  toasts.success(t("invoices.view.reminded", { number: s.number, to: and(s.reminder_to) }));
});

// ---- recording a payment
const recording = ref(false);
async function recorded(p: Payment): Promise<void> {
  toasts.success(
    t("payments.dialog.recorded", {
      number: p.number,
      amount: payWords.amount(p.amount, p.currency),
      invoice: number.value,
    }),
  );
  void overdue.load();
  await invoice.load();
}

// ---- charging a saved card, bank account or PayPal account
// For a role that may charge them, the customer's saved cards, bank accounts and PayPal account are read with an open
// invoice. Those Settings › Payments offers, a card not expired, are offered under Record a payment while the payment
// provider that keeps them takes payments, by name when there is one ("Charge Visa ••4242", "Charge PayPal"), and
// charged in a window over the invoice for what it still asks for: its balance, less what bank payments still clearing
// bring it, which is not asked for again. The ways a saved one may be charged by include PayPal only while PayPal takes
// payments. Not read, nothing is offered, and a payment can be recorded all the same. A read overtaken by another, for
// another invoice, is let go.
const kept = ref<Kept | null>(null);
let reads = 0;
watch(
  () => (canCharge.value && open.value && inv.value ? inv.value.customer.slug : ""),
  async (slug) => {
    const read = ++reads;
    kept.value = null;
    if (!slug) {
      return;
    }
    try {
      const got = await getKept(slug);
      if (read === reads) {
        kept.value = got;
      }
    } catch {
      // Nothing is offered: the invoice is there to record a payment towards.
    }
  },
  { immediate: true },
);
const payable = computed(() => Math.max((inv.value?.balance ?? 0) - (inv.value?.clearing ?? 0), 0));
const chargeable = computed<KeptMethod[]>(() => {
  const k = kept.value;
  return k && payable.value > 0
    ? k.saved.filter((m) => (k.ready || m.method === "paypal") && k.methods.some((w) => w === m.method) && !expired(m))
    : [];
});
const onlyChargeable = computed(() => (chargeable.value.length === 1 ? chargeable.value[0]! : null));
const chargeKinds = computed(() => kindsOf(chargeable.value));
// The button's icon: a bank's or PayPal's for those alone, a card's for the rest.
const chargeIcon = computed(() =>
  chargeKinds.value === "bank_account" ? "bi-bank" : chargeKinds.value === "paypal" ? "bi-paypal" : "bi-credit-card",
);
const chargeButton = computed(() =>
  onlyChargeable.value
    ? t("invoices.view.chargeWith", { method: payWords.how(wayOf(onlyChargeable.value)) })
    : t(`invoices.view.chargeSaved.${chargeKinds.value}`),
);
// The Payments card's offer while nothing has paid it: "charge the saved card", or with several, "charge a saved card".
const chargeLink = computed(() =>
  chargeable.value.length === 0
    ? ""
    : onlyChargeable.value
      ? t(`invoices.view.chargeOne.${onlyChargeable.value.method}`)
      : t(`invoices.view.chargeSome.${chargeKinds.value}`),
);
const charging = ref(false);
async function charged(c: Charged, m: KeptMethod): Promise<void> {
  const method = payWords.how(wayOf(m));
  const p = c.payment;
  if (!p) {
    toasts.success(t("payments.charge.processing", { method }));
  } else {
    const said = { number: p.number, amount: payWords.amount(p.amount + p.fee, p.currency), method };
    toasts.success(t(p.status === "pending" ? "payments.charge.started" : "payments.charge.charged", said));
  }
  void overdue.load();
  await invoice.load();
}

// ---- account credit
// The customer's account credit is read with an open invoice, and shown on its own card when they have some in the
// invoice's currency (nothing is ever converted), with the payments and credit notes it came from, a credit note alone
// with why it was given, as drawn; a role that may record payments applies it to the invoice, while the invoice can
// still be paid something, in a window over it, and the invoice and the credit are then read again. Not read, nothing is
// shown: the invoice is there to be paid otherwise. A read overtaken by another is let go.
const credit = ref<Credit | null>(null);
const crediting = ref(false);
let creditReads = 0;
const creditOf = computed(() => (open.value && inv.value ? inv.value.customer.slug : ""));
async function readCredit(): Promise<void> {
  const read = ++creditReads;
  const slug = creditOf.value;
  let got: Credit | null = null;
  if (slug) {
    try {
      got = await getCredit(slug);
    } catch {
      got = null;
    }
  }
  if (read === creditReads) {
    credit.value = got;
  }
}
watch(
  creditOf,
  () => {
    credit.value = null;
    void readCredit();
  },
  { immediate: true },
);
const hasCredit = computed(
  () => !!credit.value && credit.value.amount > 0 && credit.value.currency === inv.value?.currency,
);
const creditFrom = computed(() => {
  const from = credit.value?.from ?? [];
  const only = from.length === 1 ? from[0]! : null;
  return only?.credit_note
    ? t("invoices.view.creditFromNote", { number: only.number, reason: only.reason.replace(/\.$/, "") })
    : t("invoices.view.creditFrom", {
        from: new Intl.ListFormat(locale.value, { type: "conjunction" }).format(from.map((p) => p.number)),
      });
});
const mayApply = computed(() => canRecord.value && hasCredit.value && payable.value > 0);
// The Account credit list's Apply leads here with ?apply=credit: the window opens once the credit is read, after it is
// drawn, so that it starts afresh as it does when opened here, and the address loses the ask, so that coming back to it
// does not open it again.
watch(
  [mayApply, () => route.query.apply],
  ([may, ask]) => {
    if (may && ask === "credit") {
      crediting.value = true;
      const rest = { ...route.query };
      delete rest.apply;
      void router.replace({ query: rest, hash: route.hash });
    }
  },
  { flush: "post" },
);
async function applied(a: Applied, applied: number): Promise<void> {
  toasts.success(t("payments.credit.applied", { amount: amount(applied), number: a.number }));
  void overdue.load();
  await invoice.load();
  await readCredit();
}

// ---- autopay's tries
// An invoice autopay tried and could not charge has its tries read with it: while autopay retries it, once the last try
// was declined, keeping it due or marking it uncollectible, and once autopay stopped before its next. Not read, there is
// no card, and the invoice is there all the same. A read overtaken by another, for another invoice, is let go, and so
// is one of an invoice the page no longer shows.
const TRIED = ["retrying", "kept_due", "uncollectible", "stopped"];
const autopay = ref<InvoiceAutopay | null>(null);
let triesReads = 0;
const triedOf = computed(() => (inv.value && TRIED.includes(inv.value.autopay) ? inv.value.number : ""));
async function readTries(): Promise<void> {
  const read = ++triesReads;
  const of = triedOf.value;
  let got: InvoiceAutopay | null = null;
  if (of) {
    try {
      got = await getInvoiceTries(of);
    } catch {
      got = null;
    }
  }
  if (read === triesReads) {
    autopay.value = got;
  }
}
watch(
  triedOf,
  () => {
    autopay.value = null;
    void readTries();
  },
  { immediate: true },
);
// The card is there once a try was made: autopay stopped before its first leaves nothing to show.
const tried = computed(() => {
  const a = autopay.value;
  return a && a.invoice === triedOf.value && a.tries.length > 0 ? a : null;
});
// A try counts whichever way it goes, so the invoice and its tries are read again after either, as they are after the
// customer was asked for a new card, which History says.
const autopayActions = useAutopayActions(
  () => number.value,
  async () => {
    void overdue.load();
    await invoice.load();
    await readTries();
  },
);
const trying = autopayActions.trying;
const asking = autopayActions.asking;
const askForCard = (): Promise<boolean> =>
  asking.run(tried.value?.contact || inv.value?.customer.name || "", triesWords.failed(tried.value));

// The notice over an invoice autopay was declined at, while it is owed: how often the bank declined, and why, by the
// latest it declined; then when autopay tries again, and whether the customer was emailed to update the card, the bank
// account or the PayPal account it declined, as Settings › Autopay & retries says now; or what the last try left: the
// invoice kept due or marked uncollectible, and the customer's autopay paused, while it still is; or, after a try the
// bank wanted the customer to approve, that autopay tries no more, and the invoice stays due for them to pay.
const autopayNotice = computed(() => {
  const a = tried.value;
  const declined = a?.tries.filter((tr) => tr.status === "failed") ?? [];
  const last = declined.at(-1);
  if (!a || !open.value || !last) {
    return null;
  }
  let comes: string;
  const failed = triesWords.failed(a);
  if (a.state === "kept_due" && last.code === APPROVE) {
    comes = triesWords.approveLeft(a.contact || a.customer.name, a.asked);
  } else if (a.state === "retrying") {
    const next = a.next ? longDay(a.next) : "";
    comes = !next
      ? t("autopayTries.noneLeft")
      : a.asked
        ? t("autopayTries.againEmailed", { next, contact: a.contact || a.customer.name, what: triesWords.what(failed) })
        : t("autopayTries.again", { next });
  } else if (a.state === "kept_due" || a.state === "uncollectible") {
    comes = triesWords.gaveUp(a.state, a.paused, a.customer.name, failed);
  } else {
    return null;
  }
  return {
    lead: t("autopayTries.invoice", { times: triesWords.times(declined.length) }),
    rest: [triesWords.reason(last), comes].filter(Boolean).join(" "),
    retrying: a.state === "retrying",
  };
});

// ---- money that went back
// The notice over an owed invoice whose money went back while autopay was still to charge it: autopay no longer
// charges it, as charging it again would take what was just given back, and the invoice stays due for the customer to
// pay from its link, or for staff to charge. A refund marks in its entry each invoice it stopped autopay at, and the
// notice says what the latest of them gave back, of which payment, in the payment's currency, and whether it was the
// payment's lost dispute that took it back.
const wentBack = computed(() => {
  const x = inv.value;
  if (!x || !open.value || x.autopay !== "stopped") {
    return null;
  }
  for (const e of x.history) {
    const shares: unknown[] =
      e.action === "payments.refunded" && Array.isArray(e.details.invoices) ? e.details.invoices : [];
    const mine = shares.find(
      (s): s is { amount: number } =>
        typeof s === "object" &&
        s !== null &&
        "number" in s &&
        s.number === x.number &&
        "autopay" in s &&
        s.autopay === "stopped" &&
        "amount" in s &&
        typeof s.amount === "number",
    );
    if (mine) {
      const currency = typeof e.details.currency === "string" && e.details.currency ? e.details.currency : x.currency;
      const payment = typeof e.details.number === "string" ? e.details.number : "";
      return {
        lead: t("invoices.wentBack.lead"),
        rest: [
          t(e.details.reason === "dispute_lost" ? "invoices.wentBack.disputeLost" : "invoices.wentBack.refund", {
            amount: payWords.amount(mine.amount, currency),
            payment,
          }),
          t("invoices.wentBack.rest", { customer: x.customer.name }),
        ].join(" "),
      };
    }
  }
  return null;
});

// ---- late fees
// The notice over an overdue invoice with a late fee standing: "22 days overdue. A late fee of $25.00 was added on Nov
// 28. Reminders went out 3, 7 and 14 days after the due date." Several fees are said together, by how many, what they
// come to, and when the latest was added. The reminders are those its history says went out after the due date, each
// day once, whoever sent them; with none, the notice says nothing of reminders. Each fee is said before any tax on it,
// as the sheet prints it. It comes under autopay's notice when both stand, as when autopay gave up and kept the
// invoice due and a fee followed: the drawing has one notice at a time, but the fee must still be there to remove.
const fees = computed(() => inv.value?.late_fees ?? []);
const latestFee = computed(() => fees.value.at(-1) ?? null);
const removingFee = ref(false);
const feeNotice = computed(() => {
  const x = inv.value;
  const last = latestFee.value;
  if (!x || x.status !== "overdue" || !last) {
    return null;
  }
  const day = calendarDay(last.added_on);
  const fee =
    fees.value.length === 1
      ? t("invoices.lateFee.one", { fee: amount(last.amount), day })
      : t("invoices.lateFee.several", {
          n: fees.value.length,
          fees: amount(fees.value.reduce((sum, f) => sum + f.amount, 0)),
          day,
        });
  const after = [
    ...new Set(
      x.history
        .filter((e) => e.action === "invoices.reminded" && e.details.step === "after")
        .map((e) => e.details.days)
        .filter((n): n is number => typeof n === "number" && Number.isInteger(n) && n > 0),
    ),
  ].sort((a, b) => a - b);
  const reminders =
    after.length === 0
      ? ""
      : after.length === 1
        ? t("invoices.lateFee.reminder", { n: after[0] }, after[0]!)
        : t("invoices.lateFee.reminders", { list: dayList(after.map(String)) });
  return {
    lead: t("invoices.lateFee.late", { n: late.value }, late.value),
    rest: [fee, reminders].filter(Boolean).join(" "),
  };
});
function feeRemoved(s: Sent): void {
  invoice.data.value = s;
  void overdue.load();
}

// ---- giving money back
// An invoice paid in full by one payment offers Refund beside its receipt, as the drawing's paid box does: it comes off
// this invoice first, and no more than was paid of it goes back from here, with the card fee the payment carried when
// it paid this invoice alone, none of which can have gone back while the invoice is paid. One paid by several is
// refunded from each payment's page, which says what comes off which, and so is one account credit paid, whose payment
// came on another day, for another reason.
const refunding = ref(false);
const refundable = computed(() => {
  const x = inv.value;
  const only = x?.status === "paid" && x.payments.length === 1 ? x.payments[0]! : null;
  return only && !only.from_credit && (only.status === "succeeded" || only.status === "part_refunded") ? only : null;
});
async function refunded(p: Payment): Promise<void> {
  const back = p.refunds.at(-1);
  toasts.success(
    t("payments.refund.done", { amount: payWords.amount(back?.amount ?? 0, p.currency), number: p.number }),
  );
  void overdue.load();
  await invoice.load();
}

// The alert over an invoice paid in full: by the one payment that paid it, how, when, how much and who recorded it, or,
// for one paid online, the card fee on top of it, when it was this invoice's alone, and the card it was charged to,
// which for one autopay charged says where the receipt went, as the drawing's; or that several did. One paid with PayPal
// says so where the card's would say "Paid online", and its fee is PayPal's: PayPal has no card to name, and "to PayPal"
// would read as if the money went to PayPal. One staff charged says who, as a card's does.
const paidAlert = computed(() => {
  const x = inv.value;
  if (!x || x.status !== "paid") {
    return null;
  }
  const date = x.paid_on ? longDay(x.paid_on) : "";
  const only = x.payments.length === 1 ? x.payments[0]! : null;
  if (only?.from_credit) {
    return {
      keypath: "invoices.view.paidAlertCredit",
      paid: t("invoices.view.paidFromCredit"),
      date,
      amount: amount(only.amount),
      fee: "",
      who: only.applied_by,
      card: "",
      n: 1,
    };
  }
  if (only?.autopay) {
    // A PayPal account autopay charged has no card to name, and its fee is PayPal's.
    const pal = only.method === "paypal" ? "PayPal" : "";
    return {
      keypath: only.fee > 0 ? `invoices.view.paidAlertAutopay${pal}Fee` : `invoices.view.paidAlertAutopay${pal}`,
      paid: t("invoices.view.paidByAutopay"),
      date,
      amount: amount(only.amount),
      fee: amount(only.fee),
      who: "",
      card: payWords.how(only),
      n: 1,
    };
  }
  if (only?.provider && only.method === "paypal") {
    return {
      keypath: only.fee > 0 ? "invoices.view.paidAlertPayPalFee" : "invoices.view.paidAlertPayPal",
      paid: only.recorded_by
        ? t("invoices.view.chargedBy", { who: only.recorded_by })
        : t("invoices.view.paidOnlineWithPayPal"),
      date,
      amount: amount(only.amount),
      fee: amount(only.fee),
      who: "",
      card: "",
      n: 1,
    };
  }
  if (only?.provider) {
    return {
      keypath: only.fee > 0 ? "invoices.view.paidAlertOnlineFee" : "invoices.view.paidAlertOnline",
      // Charged by staff, with the customer's agreement, it says by whom.
      paid: only.recorded_by ? t("invoices.view.chargedBy", { who: only.recorded_by }) : t("invoices.view.paidOnline"),
      date,
      amount: amount(only.amount),
      fee: amount(only.fee),
      who: "",
      card: payWords.how(only),
      n: 1,
    };
  }
  return only
    ? {
        keypath: "invoices.view.paidAlert",
        paid: t("invoices.view.paidBy", { how: payWords.method(only.method, only.reference) }),
        date,
        amount: amount(only.amount),
        fee: "",
        who: only.recorded_by,
        card: "",
        n: 1,
      }
    : {
        keypath: "invoices.view.paidAlertSeveral",
        paid: t("invoices.view.paidWord"),
        date,
        amount: amount(x.total),
        fee: "",
        who: "",
        card: "",
        n: x.payments.length,
      };
});

// Where the receipt of one autopay paid went: every address the customer's invoices go to, by the first and how many
// others.
const receiptTo = computed(() => {
  const all = inv.value?.receipt_to ?? [];
  return all.length > 1
    ? t("invoices.history.toMore", { first: all[0], n: all.length - 1 }, all.length - 1)
    : (all[0] ?? "");
});

const voiding = ref(false);
function wasVoided(s: Sent): void {
  invoice.data.value = s;
  toasts.success(t("invoices.voiding.voided", { number: s.number }));
  void overdue.load();
}
</script>

<template>
  <div v-if="invoice.error.value" class="alert alert-danger" role="alert">{{ invoice.error.value }}</div>
  <template v-if="inv">
    <PageHead :title="inv.number">
      <template #title>
        <span>{{ inv.number }}</span>
        <StatusBadge :status="stamped(inv.status)">{{
          partPaid(inv) ? words.status("partial") : words.status(inv.status)
        }}</StatusBadge>
      </template>
      <template #sub>
        <I18nT :keypath="inv.title ? 'invoices.view.sub' : 'invoices.view.subUntitled'" scope="global">
          <template #customer>
            <RouterLink
              :to="{ name: 'admin-customer', params: { slug: inv.customer.slug } }"
              class="fw-semibold link-body-emphasis"
              >{{ inv.customer.name }}</RouterLink
            >
          </template>
          <template #title>{{ inv.title }}</template>
        </I18nT>
      </template>
      <template #actions>
        <button
          v-if="canSend && !voided && !paid"
          type="button"
          class="btn btn-outline-secondary d-inline-flex align-items-center gap-2"
          @click="sending = true"
        >
          <i class="bi bi-send" aria-hidden="true"></i>{{ t("invoices.view.send") }}
        </button>
        <a
          :href="invoicePDF(inv.number)"
          target="_blank"
          rel="noopener"
          class="btn btn-outline-secondary d-inline-flex align-items-center gap-2"
        >
          <i class="bi bi-file-earmark-pdf" aria-hidden="true"></i>{{ t("invoices.view.pdf") }}
        </a>
        <button
          v-if="canViewAs && !voided"
          type="button"
          class="btn btn-outline-secondary d-inline-flex align-items-center gap-2"
          :disabled="viewing.busy.value"
          @click="viewing.open(inv.customer.slug, `/invoices/${encodeURIComponent(inv.number)}`)"
        >
          <i class="bi bi-eye" aria-hidden="true"></i>{{ t("invoices.view.viewAs") }}
        </button>
        <div v-if="canVoid && !voided && inv.amount_paid - fromNotes === 0" class="dropdown">
          <button
            type="button"
            class="btn btn-outline-secondary"
            data-bs-toggle="dropdown"
            aria-expanded="false"
            :title="t('invoices.view.more')"
            :aria-label="t('invoices.view.more')"
          >
            <i class="bi bi-three-dots" aria-hidden="true"></i>
          </button>
          <ul class="dropdown-menu dropdown-menu-end">
            <li>
              <button
                type="button"
                class="dropdown-item d-flex align-items-center gap-2 text-danger"
                @click="voiding = true"
              >
                <i class="bi bi-x-circle" aria-hidden="true"></i>{{ t("invoices.view.void") }}
              </button>
            </li>
          </ul>
        </div>
      </template>
    </PageHead>

    <div v-if="voided" class="alert alert-secondary d-flex gap-2 align-items-start" role="status">
      <i class="bi bi-info-circle flex-none mt-1" aria-hidden="true"></i>
      <I18nT keypath="invoices.view.voidAlert" tag="div" class="flex-grow-1 min-w-0" scope="global">
        <template #void
          ><b>{{ t("invoices.view.voidWord") }}</b></template
        >
        <template #why>{{ inv.void_reason }}</template>
        <template #number>{{ inv.number }}</template>
      </I18nT>
    </div>
    <div
      v-if="autopayNotice"
      class="alert alert-danger d-flex gap-2 align-items-start bc-alert-acts"
      role="alert"
      data-test="autopay-notice"
    >
      <i class="bi bi-exclamation-octagon-fill flex-none mt-1" aria-hidden="true"></i>
      <div class="flex-grow-1 min-w-0">
        <b>{{ autopayNotice.lead }}:</b> {{ autopayNotice.rest }}
      </div>
      <div v-if="autopayNotice.retrying && canCharge" class="flex-none d-flex flex-wrap gap-2 bc-alert-act">
        <button
          type="button"
          class="btn btn-outline-secondary btn-sm"
          :disabled="trying.busy.value"
          @click="trying.run()"
        >
          {{ t("autopayTries.tryNow") }}
        </button>
      </div>
    </div>
    <div
      v-if="wentBack"
      class="alert alert-warning d-flex gap-2 align-items-start"
      role="status"
      data-test="went-back-notice"
    >
      <i class="bi bi-arrow-counterclockwise flex-none mt-1" aria-hidden="true"></i>
      <div class="flex-grow-1 min-w-0">
        <b>{{ wentBack.lead }}:</b> {{ wentBack.rest }}
      </div>
    </div>
    <div
      v-if="feeNotice"
      class="alert alert-warning d-flex gap-2 align-items-start"
      :class="{ 'bc-alert-acts': mayRefund }"
      role="alert"
      data-test="late-fee-notice"
    >
      <i class="bi bi-exclamation-triangle-fill flex-none mt-1" aria-hidden="true"></i>
      <div class="flex-grow-1 min-w-0">
        <b>{{ feeNotice.lead }}</b> {{ feeNotice.rest }}
      </div>
      <div v-if="mayRefund" class="flex-none d-flex flex-wrap gap-2 bc-alert-act">
        <button type="button" class="btn btn-outline-secondary btn-sm" @click="removingFee = true">
          {{ t("invoices.lateFee.remove") }}
        </button>
      </div>
    </div>
    <div v-if="paidAlert" class="alert alert-success d-flex gap-2 align-items-start" role="status">
      <i class="bi bi-check-circle-fill flex-none mt-1" aria-hidden="true"></i>
      <I18nT :keypath="paidAlert.keypath" tag="div" class="flex-grow-1 min-w-0" scope="global" :plural="paidAlert.n">
        <template #paid
          ><b>{{ paidAlert.paid }}</b></template
        >
        <template #date>{{ paidAlert.date }}</template>
        <template #amount>{{ paidAlert.amount }}</template>
        <template #fee>{{ paidAlert.fee }}</template>
        <template #who>{{ paidAlert.who }}</template>
        <template #card>{{ paidAlert.card }}</template>
        <template #n>{{ paidAlert.n }}</template>
        <template #to>{{ receiptTo }}</template>
      </I18nT>
    </div>

    <div class="row g-4">
      <div class="col-xl-8 order-2 order-xl-1">
        <InvoiceSheet
          :invoice="inv"
          :business="inv.sent_as.business"
          :customer="inv.sent_as.customer"
          :show-rates="inv.sent_as.show_rates"
          :foot-note="inv.sent_as.foot_note"
          :paying="inv.sent_as.paying"
          :fields="inv.sent_as.fields"
          :customer-fields="inv.sent_as.customer_fields"
        />
      </div>
      <div class="col-xl-4 order-1 order-xl-2 d-grid gap-4 align-content-start">
        <div class="card">
          <div class="card-body">
            <div class="bc-label">
              {{
                voided
                  ? t("invoices.view.nothingOwed")
                  : paid
                    ? t("invoices.view.paidInFull")
                    : t("invoices.view.balanceDue")
              }}
            </div>
            <div class="bc-figure">{{ amount(paid ? inv.total : inv.balance) }}</div>
            <p class="small mt-1 mb-3" :class="late ? 'text-danger fw-semibold' : 'text-body-secondary'">
              {{ dueLine }}
            </p>
            <div v-if="open && (canRecord || canSend)" class="d-grid gap-2">
              <button
                v-if="canRecord"
                type="button"
                class="btn btn-primary d-inline-flex align-items-center gap-2"
                @click="recording = true"
              >
                <i class="bi bi-cash-coin" aria-hidden="true"></i>{{ t("invoices.view.record") }}
              </button>
              <button
                v-if="chargeable.length > 0"
                type="button"
                class="btn btn-outline-secondary d-inline-flex align-items-center gap-2"
                @click="charging = true"
              >
                <i class="bi" :class="chargeIcon" aria-hidden="true"></i>{{ chargeButton }}
              </button>
              <button
                v-if="canSend"
                type="button"
                class="btn btn-outline-secondary d-inline-flex align-items-center gap-2"
                :disabled="reminding.busy.value"
                @click="reminding.run()"
              >
                <i class="bi bi-envelope" aria-hidden="true"></i>{{ t("invoices.view.remind") }}
              </button>
              <div v-if="canSend && reminding.error.value" class="text-danger small" role="alert">
                {{ reminding.error.value }}
              </div>
            </div>
            <div v-if="paid && lastPayment" class="d-grid gap-2">
              <a
                :href="receiptPDF(lastPayment.number, true)"
                class="btn btn-outline-secondary d-inline-flex align-items-center gap-2"
              >
                <i class="bi bi-download" aria-hidden="true"></i>{{ t("invoices.view.downloadReceipt") }}
              </a>
              <button
                v-if="mayRefund && refundable"
                type="button"
                class="btn btn-outline-secondary d-inline-flex align-items-center gap-2"
                @click="refunding = true"
              >
                <i class="bi bi-arrow-counterclockwise" aria-hidden="true"></i>{{ t("invoices.view.refund") }}
              </button>
            </div>
            <hr />
            <div class="small text-body-secondary mb-1">{{ t("invoices.view.theLink") }}</div>
            <template v-if="inv.staff_link">
              <div class="bc-code">
                <span class="user-select-all">{{ shownLink.site }}<wbr />{{ shownLink.rest }}</span>
                <button
                  v-if="canCopy"
                  type="button"
                  class="btn btn-outline-secondary btn-sm d-inline-flex align-items-center gap-2"
                  :title="t('invoices.view.copy')"
                  :aria-label="t('invoices.view.copy')"
                  @click="copy"
                >
                  <i class="bi" :class="copied ? 'bi-check-lg' : 'bi-copy'" aria-hidden="true"></i>
                  <span v-if="copied">{{ t("invoices.view.copied") }}</span>
                </button>
              </div>
              <p class="small text-body-secondary mt-2 mb-0">
                {{ inv.sent_as.paying ? t("invoices.view.linkAboutPay") : t("invoices.view.linkAbout") }}
              </p>
            </template>
            <template v-else>
              <p class="small text-body-secondary" :class="canSend ? 'mb-2' : 'mb-0'">
                {{
                  inv.linked
                    ? t("invoices.view.noLink", { length: lengths.linksFor.value })
                    : t("invoices.view.neverLinked")
                }}
              </p>
              <button
                v-if="canSend"
                type="button"
                class="btn btn-sm btn-outline-secondary"
                :disabled="linking.busy.value"
                @click="linking.run()"
              >
                {{ t("invoices.view.makeLink") }}
              </button>
              <div v-if="linking.error.value" class="text-danger small mt-2" role="alert">
                {{ linking.error.value }}
              </div>
            </template>
          </div>
        </div>
        <AutopayTriesCard
          v-if="tried"
          :autopay="tried"
          :try-busy="trying.busy.value"
          :ask-busy="asking.busy.value"
          :error="trying.error.value || asking.error.value"
          @try="trying.run()"
          @ask="askForCard"
        />
        <div v-if="hasCredit && credit" class="card">
          <div class="card-header">
            <div class="min-w-0">
              <h2>{{ t("invoices.view.credit") }}</h2>
            </div>
          </div>
          <div class="card-body">
            <div class="d-flex align-items-center justify-content-between">
              <span>{{ t("invoices.view.accountCredit") }}</span><b class="bc-money">{{ amount(credit.amount) }}</b>
            </div>
            <p class="small text-body-secondary mt-2" :class="mayApply ? 'mb-3' : 'mb-0'">
              {{ creditFrom }}
            </p>
            <button
              v-if="mayApply"
              type="button"
              class="btn btn-sm btn-outline-secondary d-inline-flex align-items-center gap-2"
              @click="crediting = true"
            >
              <i class="bi bi-wallet2" aria-hidden="true"></i>{{ t("invoices.view.applyCredit") }}
            </button>
          </div>
        </div>
        <div class="card">
          <div class="card-header">
            <div class="min-w-0">
              <h2>{{ t("invoices.view.payments") }}</h2>
            </div>
          </div>
          <InvoicePayments
            :payments="inv.payments"
            :currency="inv.currency"
            :recording="canRecord && open"
            :charging="chargeLink"
            @record="recording = true"
            @charge="charging = true"
          />
        </div>
        <StaffFieldsCard v-if="staffFields.length > 0" :fields="staffFields" />
        <div class="card">
          <div class="card-header">
            <div class="min-w-0">
              <h2>{{ t("invoices.view.history") }}</h2>
            </div>
          </div>
          <div class="card-body">
            <InvoiceHistory :entries="inv.history" :number="inv.number" :currency="inv.currency" />
          </div>
        </div>
      </div>
    </div>

    <SendModal
      v-if="canSend && !voided"
      v-model:open="sending"
      again
      :customer="inv.customer.name"
      :load="loadEmail"
      :send="send"
      @sent="sentAgain"
    />
    <VoidModal v-if="canVoid" v-model:open="voiding" :number="inv.number" @voided="wasVoided" />
    <RecordPaymentModal
      v-if="canRecord && open"
      v-model:open="recording"
      :number="inv.number"
      :customer="inv.customer"
      :balance="inv.balance"
      :currency="inv.currency"
      :today="inv.today"
      :receipt-to="inv.receipt_to"
      :methods="inv.hand_methods"
      :fields="inv.payment_fields"
      @recorded="recorded"
    />
    <ChargeModal
      v-if="kept && chargeable.length > 0"
      v-model:open="charging"
      :number="inv.number"
      :customer="inv.customer.name"
      :payable="payable"
      :currency="inv.currency"
      :kept="kept"
      :methods="chargeable"
      @charged="charged"
    />
    <ApplyCreditModal
      v-if="mayApply && credit"
      v-model:open="crediting"
      :number="inv.number"
      :customer="inv.customer.name"
      :credit="credit"
      :balance="inv.balance"
      :clearing="inv.clearing"
      :payable="payable"
      :currency="inv.currency"
      @applied="applied"
    />
    <RemoveLateFeeModal
      v-if="mayRefund && feeNotice && latestFee"
      v-model:open="removingFee"
      :invoice="inv"
      :fee="latestFee"
      @done="feeRemoved"
    />
    <RefundModal
      v-if="mayRefund && refundable"
      v-model:open="refunding"
      :number="refundable.number"
      :paid="refundable.amount"
      :fee="refundable.fee"
      :refundable="inv.amount_paid + refundable.fee"
      :refundable-fee="refundable.fee"
      :currency="inv.currency"
      :received-on="refundable.received_on"
      :way="refundable"
      :provider="refundable.provider"
      :payer="refundable.payer_email"
      :invoices="1"
      :invoice="inv.number"
      @refunded="refunded"
    />
  </template>
</template>
