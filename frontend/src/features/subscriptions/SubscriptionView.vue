<!-- SPDX-License-Identifier: Apache-2.0 -->
<script setup lang="ts">
import { computed, ref, watch } from "vue";
import { I18nT, useI18n } from "vue-i18n";
import { RouterLink, useRoute, useRouter } from "vue-router";

import { errorMessage, isRefusal } from "@/api/http";
import PageHead from "@/components/PageHead.vue";
import StatusBadge from "@/components/StatusBadge.vue";
import { usePageCrumb } from "@/composables/usePageCrumb";
import { usePageTitle } from "@/composables/usePageTitle";
import { getCustomer, type Customer } from "@/features/customers/api";
import { useViewAsCustomer } from "@/features/customers/composables/useViewAsCustomer";
import { useInvoiceWords } from "@/features/invoices/composables/useInvoiceWords";
import { getAutopay, getInvoiceTries, type InvoiceAutopay } from "@/features/payments/api";
import AutopayTriesCard from "@/features/payments/components/AutopayTriesCard.vue";
import { useAutopayActions } from "@/features/payments/composables/useAutopayActions";
import { useAutopayWords } from "@/features/payments/composables/useAutopayWords";
import { usePaymentWords } from "@/features/payments/composables/usePaymentWords";
import { useTriesWords } from "@/features/payments/composables/useTriesWords";
import {
  getSubscription,
  resumeSubscription,
  type HistoryEntry,
  type Issued,
  type SubscriptionPage,
  type Told,
  type Unit,
} from "@/features/subscriptions/api";
import EndModal from "@/features/subscriptions/components/EndModal.vue";
import KeepGoingModal from "@/features/subscriptions/components/KeepGoingModal.vue";
import PauseModal from "@/features/subscriptions/components/PauseModal.vue";
import RunNowModal from "@/features/subscriptions/components/RunNowModal.vue";
import SkipModal from "@/features/subscriptions/components/SkipModal.vue";
import SubscriptionInvoices from "@/features/subscriptions/components/SubscriptionInvoices.vue";
import { owedMonth, standing, useSubscriptionWords } from "@/features/subscriptions/composables/useSubscriptionWords";
import { useAdminSessionStore } from "@/stores/adminSession";
import { useToastsStore } from "@/stores/toasts";
import { addDays, calendarDay, dayAndTime, dayAndYear, fromToday, localDay, longDay, monthName } from "@/utils/dates";
import { callName } from "@/utils/names";
import { startSentence, upperFirst } from "@/utils/words";

// One subscription, at /subscriptions/{id}: what happens next, the invoices it issued, its details, and its history,
// the latest first, its runs among it. What happens next is its next run, the day and what it does, with the two after;
// one that runs no more says so, and one whose run waits, its customer archived or paying in another currency now,
// says why over it all. Who each invoice is emailed to is read from the customer, as their page has it; while it
// cannot be, the page names the customer instead. One that charges itself says so in the head, What happens next and
// Details, with the card or bank account autopay charges and the day; one that does not says why in Details: autopay is
// off, or turned off for it alone.
//
// What staff do to it is for the roles that send invoices, until it has ended: in the head, Run now and Pause while it
// runs, Resume while it is paused, and Start now while it is scheduled, each with Edit and End; Skip it on What happens
// next, while its next run can be skipped; and Resume now on the notice over a paused one. Run now, Start now, Pause,
// Skip and End ask first, in a window; Resume does it at once. Each answers with the page as it left it, and says what
// it did.
//
// One its customer cancelled in the portal is drawn apart: the notice over it says who cancelled it, when and why, and
// that it runs to the end of the period already invoiced; What happens next, the day it ends and the invoice it leaves
// owed; Before it ends offers Keep it going, as the customer asks staff to, and End it now; and The cancellation card
// has who, when and why, with the emails that told the customer and staff, each opening as it was sent. Its head offers
// View as customer only, as drawn, for the roles that may, and Details no Edit: it changes no more until it is kept.
//
// One autopay is failing for, with an invoice of its autopay is retrying, is badged Retrying, as drawn: the notice over
// it says when that invoice was issued, how often the bank declined it and why, and when the next try is, with Try now
// for a role that may charge; and the Tries card, before the invoices, has each try and the next, the one after it, and
// Try now and Ask for a new card. Its history has each try the bank declined, in red, and a run autopay paid says so.
//
// One autopay paused after its last try at an invoice has no day it runs again from (not drawn): the notice over it
// says so, and that it starts again once the customer chooses another card or bank account for autopay, or PayPal
// account while they can save one, with Resume now; What happens next says no run comes until then.
const { t, locale } = useI18n();
const route = useRoute();
const router = useRouter();
const session = useAdminSessionStore();
const toasts = useToastsStore();
const words = useSubscriptionWords();
const invoiceWords = useInvoiceWords();
const autopayWords = useAutopayWords();
const paymentWords = usePaymentWords();
const triesWords = useTriesWords();
const viewing = useViewAsCustomer();

const id = computed(() => Number(route.params.id));
const sub = ref<SubscriptionPage | null>(null);
const customer = ref<Customer | null>(null);
const loadError = ref("");

const heading = computed(() => sub.value?.name ?? "");
usePageTitle(heading);
usePageCrumb(() => sub.value?.customer.name ?? "");

// cancelled is its customer's cancellation, while it runs to its day.
const cancelled = computed(() => (sub.value && standing(sub.value) === "cancelled" ? sub.value.cancelled : null));
const sends = computed(() => session.can("invoices.send") && sub.value !== null && sub.value.status !== "ended");
const canEdit = computed(() => sends.value && !cancelled.value);
// Running, pausing, resuming, skipping and ending it are for the same roles, until it has ended; one cancelled is kept
// going or ended now, from Before it ends.
const canAct = canEdit;
const canViewAs = computed(() => session.can("customers.view_as"));
const canReadEmails = computed(() => session.can("records.read"));
const editTo = computed(() => ({ name: "admin-subscription-edit", params: { id: String(id.value) } }));

const and = (items: string[]): string => new Intl.ListFormat(locale.value, { type: "conjunction" }).format(items);

// charged is how autopay charges it, while it charges itself with a method: the card or bank account, and the day,
// the customer's choice unless an Admin fixed it.
const charged = computed(() => {
  const ch = sub.value?.charges;
  return ch?.method
    ? {
        method: autopayWords.method(ch.method),
        day: autopayWords.day(ch.charge_on, ch.fixed, autopayWords.theCustomers()),
      }
    : null;
});
// What the notice over one yet to start says after the day it starts: the approval that made it, when a quote's did,
// as drawn, then how its first invoice goes, and why it is emailed to pay while the customer's autopay is off.
const startsLine = computed(() => {
  const s = sub.value;
  if (!s) {
    return "";
  }
  const emailed = s.autopay === "off" ? "subscriptions.view.startsAutopayOff" : "subscriptions.view.startsEmailed";
  const first = charged.value
    ? t("subscriptions.view.startsCharged", charged.value)
    : s.send_itself
      ? t(emailed)
      : t("subscriptions.view.startsDraft");
  return s.made
    ? `${t("subscriptions.view.madeWhen", { by: s.made.by, number: s.made.number, day: calendarDay(s.made.on) })} ${first}`
    : first;
});
// How each invoice goes, as the head says it; for one cancelled, the day it ends.
const how = computed(() => {
  if (cancelled.value) {
    return t("subscriptions.view.endsDay", { day: calendarDay(cancelled.value.ends_on) });
  }
  if (charged.value) {
    return t("subscriptions.view.autopayWith", { method: charged.value.method });
  }
  return sub.value?.send_itself ? t("subscriptions.view.emailedToPay") : t("subscriptions.view.madeAsDraft");
});
// How its newest paid invoice was paid, unless account credit paid it: what the customer pays it with while nothing
// charges it.
const lastPaidWith = computed(() => sub.value?.invoices.find((i) => i.paid_with && !i.paid_with.credit)?.paid_with);
// Whether it charges itself, as Details says it; with autopay off for a customer who pays its invoices with PayPal, that
// they do, as the drawing says it, since PayPal is then how its invoices are paid.
const chargesItself = computed(() => {
  const s = sub.value!;
  if (charged.value) {
    return t("subscriptions.view.chargesYes", charged.value);
  }
  if (s.charges) {
    return t("subscriptions.view.chargesPaused");
  }
  if (s.autopay !== "off") {
    return t("subscriptions.view.chargesTurnedOff");
  }
  return lastPaidWith.value?.method === "paypal"
    ? t("subscriptions.view.paysWithPayPal")
    : t("subscriptions.view.autopayOff");
});
// Who each invoice is emailed to: the first address, and how many more.
const to = computed(() => {
  const all = customer.value?.send_to ?? [];
  if (all.length === 0) {
    return sub.value?.customer.name ?? "";
  }
  const more = all.length - 1;
  return more === 0 ? all[0]! : t("subscriptions.view.toMore", { first: all[0], n: more }, more);
});

// ---- what happens next
const next = computed(() => sub.value?.next[0] ?? null);
const nextLabel = computed(() => {
  switch (sub.value?.status) {
    case "scheduled":
      return t("subscriptions.view.firstRun");
    case "paused":
      return t("subscriptions.view.whenResumes");
    default:
      return t("subscriptions.view.nextRun");
  }
});
const nextHow = computed(() => {
  const s = sub.value;
  if (!s || !next.value) {
    return "";
  }
  const when = upperFirst(fromToday(next.value.on, s.today));
  if (charged.value) {
    return s.send_itself
      ? t("subscriptions.view.howCharged", { when, ...charged.value })
      : t("subscriptions.view.howChargedDraft", { when, ...charged.value });
  }
  return s.send_itself
    ? t("subscriptions.view.howEmailed", { when, to: to.value })
    : t("subscriptions.view.howDraft", { when });
});
// The runs after the next, with what each bills: the same for each, said once, or each its own, as a line that
// starts at a later run makes them.
const then = computed(() => {
  const s = sub.value;
  const rest = s?.next.slice(1) ?? [];
  if (!s || rest.length === 0) {
    return "";
  }
  const amount = words.amount(rest[0]!.amount, s.currency);
  if (rest.length === 1) {
    return t("subscriptions.view.thenOne", { day: calendarDay(rest[0]!.on), amount });
  }
  if (rest.some((r) => r.amount !== rest[0]!.amount)) {
    return t("subscriptions.view.thenApart", {
      runs: and(
        rest.map((r) =>
          t("subscriptions.view.thenRun", { day: calendarDay(r.on), amount: words.amount(r.amount, s.currency) }),
        ),
      ),
    });
  }
  return t("subscriptions.view.then", { days: and(rest.map((r) => calendarDay(r.on))), amount });
});

// ---- what staff do to it
// Who each invoice of it is emailed to, as the windows that ask first say: its customer's contact, or the customer.
const contact = computed(() => customer.value?.contact || sub.value?.customer.name || "");
const running = ref(false);
const pausing = ref(false);
const skipping = ref(false);
const ending = ref(false);
const resuming = ref(false);

// acted shows the page as an action left it, and says what it did. An action on one whose address has been left since
// is said too, but the page is another's by then.
function acted(page: SubscriptionPage, said: string): void {
  if (page.id === id.value) {
    sub.value = page;
  }
  toasts.success(said);
}
function ranNow(page: SubscriptionPage): void {
  const made = page.invoices[0];
  acted(
    page,
    sub.value?.status === "scheduled" || !made
      ? t("subscriptions.view.startedNow")
      : t("subscriptions.view.ranNow", { month: monthName(made.run_on) }),
  );
}
function paused(page: SubscriptionPage): void {
  acted(page, t("subscriptions.view.paused", { date: longDay(page.paused_until ?? page.today) }));
}
function skipped(page: SubscriptionPage): void {
  const day = sub.value?.next_run_on ?? page.today;
  const next = page.next_run_on ?? page.today;
  acted(page, t("subscriptions.view.skipped", { day: calendarDay(day), next: calendarDay(next) }));
}
function ended(page: SubscriptionPage): void {
  acted(
    page,
    page.status === "ended"
      ? t("subscriptions.view.ended")
      : t("subscriptions.view.endsOn", { date: longDay(page.ends_on ?? page.today) }),
  );
}
async function resume(): Promise<void> {
  const s = sub.value;
  if (!s || resuming.value) {
    return;
  }
  resuming.value = true;
  try {
    const page = await resumeSubscription(s.id);
    acted(
      page,
      page.next_run_on
        ? t("subscriptions.view.resumed", { day: calendarDay(page.next_run_on) })
        : t("subscriptions.view.resumedEnded"),
    );
  } catch (e) {
    toasts.error(errorMessage(e));
  } finally {
    resuming.value = false;
  }
}

// ---- one cancelled
// The notice over the page, the day it ends with what it leaves owed, and Before it ends' words.
const keeping = ref(false);
const endingNow = ref(false);
const staffTold = computed(() => sub.value?.told.filter((m) => m.staff) ?? []);
const customerTold = computed(() => sub.value?.told.filter((m) => !m.staff) ?? []);
const cancelledNotice = computed(() => {
  const s = sub.value;
  const x = cancelled.value;
  if (!s || !x) {
    return "";
  }
  const date = longDay(localDay(x.at));
  const said = !x.reason
    ? t("subscriptions.view.cancelledInQuiet", { date })
    : /[.!?…]$/.test(x.reason)
      ? t("subscriptions.view.cancelledInStopped", { date, reason: x.reason })
      : t("subscriptions.view.cancelledIn", { date, reason: x.reason });
  return [
    said,
    t("subscriptions.view.cancelledRuns", { ends: longDay(x.ends_on), period: words.period(s) }),
    staffTold.value.length > 0 ? t("subscriptions.view.cancelledNoMore") : t("subscriptions.view.cancelledNoMoreQuiet"),
  ].join(" ");
});
const endsHow = computed(() => {
  const s = sub.value;
  const x = cancelled.value;
  return s && x ? t("subscriptions.view.endsHow", { when: upperFirst(fromToday(x.ends_on, s.today)) }) : "";
});
// How the invoice it leaves owed is paid, as it was before: the way its newest paid invoice was paid, unless that was
// account credit.
const paidBefore = computed(() => (lastPaidWith.value ? paymentWords.how(lastPaidWith.value) : ""));
const staysOwed = computed(() => {
  const s = sub.value;
  if (!s) {
    return "";
  }
  const period = words.period(s);
  if (!s.owed) {
    return t("subscriptions.view.paidUp", { period });
  }
  const month = owedMonth(s);
  const what = month ? t("subscriptions.owedMonth", { month }) : s.owed.number;
  return paidBefore.value
    ? t("subscriptions.view.staysOwedWith", { what: upperFirst(what), method: paidBefore.value, period })
    : t("subscriptions.view.staysOwed", { what: upperFirst(what), period });
});
// The run it makes again once kept going: the day after the one it runs to.
const keptRun = computed(() => (cancelled.value ? addDays(cancelled.value.ends_on, 1) : ""));
function kept(page: SubscriptionPage): void {
  acted(page, t("subscriptions.view.kept", { day: calendarDay(page.next_run_on ?? keptRun.value) }));
}
// Who cancelled it, as The cancellation card says it: the account owner when it was the customer's contact.
const byOwner = computed(() => {
  const x = cancelled.value;
  return x !== null && customer.value !== null && customer.value.contact !== "" && x.by === customer.value.contact;
});
const toMessage = (m: Told) => ({ name: "admin-email-message", params: { id: String(m.id) } });

// ---- autopay waiting for another method
// While autopay paused it for want of a method, the customer's autopay is read for the ways they can save one, which
// name a PayPal account only while they can save one; not read yet, or not at all, the ways are the card and the bank
// account. A read of a customer the page no longer waits on is let go.
const waitsOn = computed(() =>
  sub.value?.status === "paused" && !sub.value.paused_until ? sub.value.customer.slug : "",
);
const payPalToo = ref(false);
watch(
  waitsOn,
  async (slug) => {
    payPalToo.value = false;
    if (!slug) {
      return;
    }
    try {
      const a = await getAutopay(slug);
      if (waitsOn.value === slug) {
        payPalToo.value = a.kinds.includes("paypal");
      }
    } catch {
      // The card and the bank account are named, as they always can be saved.
    }
  },
  { immediate: true },
);

// ---- autopay failing for it
// The tries at the invoice autopay is retrying for it are read with it; not read, there is no card, and the notice says
// what the page itself does. A read overtaken by another, or of an invoice the page no longer names, is let go. While
// autopay retries, What happens next offers no Skip it, as the drawing has Skip it only on the active page.
const retrying = computed(() => sub.value?.retrying ?? null);
const retryingOf = computed(() => retrying.value?.invoice ?? "");
const autopay = ref<InvoiceAutopay | null>(null);
let triesReads = 0;
async function readTries(): Promise<void> {
  const read = ++triesReads;
  const of = retryingOf.value;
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
  retryingOf,
  () => {
    autopay.value = null;
    void readTries();
  },
  { immediate: true },
);
const tried = computed(() => (autopay.value?.invoice === retryingOf.value ? autopay.value : null));
// A try counts whichever way it goes, so the page and the tries are read again after either, as they are after the
// customer was asked for a new card.
async function reread(): Promise<void> {
  const asked = id.value;
  const s = await getSubscription(asked);
  if (id.value === asked) {
    sub.value = s;
  }
  await readTries();
}
const { trying, asking } = useAutopayActions(() => retryingOf.value, reread);
const canCharge = computed(() => session.can("payments.charge"));
const askForCard = (): Promise<boolean> =>
  asking.run(tried.value?.contact || sub.value?.customer.name || "", triesWords.failed(tried.value));
// The notice's words, as drawn: "The Dec 1 invoice was declined twice: Your card has insufficient funds. The next try
// is December 9, 2026, and Dana Whitlock has been asked to update the card." The bank's words and whether the customer
// was asked come with the tries.
const failingNotice = computed(() => {
  const r = retrying.value;
  if (!r) {
    return null;
  }
  const a = tried.value;
  const last = a ? triesWords.lastDeclined(a) : undefined;
  const contact = a ? a.contact || a.customer.name : "";
  const comes = !r.next
    ? t("autopayTries.noneLeft")
    : a?.asked
      ? t("autopayTries.nextIsAsked", { next: longDay(r.next), contact, what: triesWords.what(triesWords.failed(a)) })
      : t("autopayTries.nextIs", { next: longDay(r.next) });
  return {
    lead: t("autopayTries.the", { issued: calendarDay(r.issued_on), times: triesWords.times(r.tries) }),
    rest: [last ? triesWords.reason(last) : "", comes].filter(Boolean).join(" "),
  };
});

// ---- details
const ends = computed(() => {
  const s = sub.value;
  if (s?.ends === "on" && s.ends_on) {
    return dayAndYear(s.ends_on);
  }
  if (s?.ends === "after" && s.ends_after) {
    return t("subscriptions.view.endsAfter", { n: s.ends_after }, s.ends_after);
  }
  return t("subscriptions.view.never");
});

// ---- why its run waits
// The customer's currency, as their page has it, which a subscription whose run waits on it names; while it cannot be
// read the notice says only that it changed.
const waits = computed(() => {
  const s = sub.value;
  if (!s?.waits) {
    return "";
  }
  if (s.waits === "archived") {
    return t("subscriptions.view.waitsArchived", { customer: s.customer.name });
  }
  const now = customer.value?.currency;
  return now
    ? t("subscriptions.view.waitsCurrency", { customer: s.customer.name, now, was: s.currency })
    : t("subscriptions.view.waitsCurrencyChanged", { customer: s.customer.name, was: s.currency });
});

// ---- history
// Each entry as the history says it: who made it, changed it or ended it, and what it billed then, kept with the entry;
// autopay's tries at the invoices it issued, each the bank declined in red, as drawn, and autopay giving up after the
// last; its customer's autopay turned on or off, and their people invited to the portal; and its newest runs, by the
// invoice each made, at the moment it made it, in green once that invoice is paid: with what autopay charged when it
// paid it, as drawn, and saying an invoice autopay does not charge was emailed to pay. Entries of what is not built yet
// are left out until it is.
interface Said {
  keypath: string;
  who: string;
  amount: string;
  before: string;
  number: string;
  day: string;
  text: string;
  at: string;
  when: string;
  tone: string;
}
function said(h: HistoryEntry): Said | null {
  const d = h.details;
  const currency = typeof d.currency === "string" ? d.currency : (sub.value?.currency ?? "");
  const minor = typeof d.amount === "number" ? d.amount : 0;
  const schedule = {
    every_count: typeof d.every_count === "number" ? d.every_count : 1,
    every_unit: (typeof d.every_unit === "string" ? d.every_unit : "months") as Unit,
    on_day: 0,
  };
  const base = {
    who: h.actor_name,
    amount: words.amountPer(minor, currency, schedule),
    before: typeof d.amount_before === "number" ? words.amount(d.amount_before, currency) : "",
    number: "",
    day: "",
    text: "",
    at: h.occurred_at,
    when: startSentence(dayAndTime(h.occurred_at)),
    tone: "",
  };
  const text = (v: unknown): string => (typeof v === "string" ? v : "");
  switch (h.action) {
    case "subscriptions.made":
      // One a quote's approval made says so, as drawn, in green.
      return typeof d.quote === "string"
        ? { ...base, keypath: "subscriptions.view.historyMadeByQuote", number: d.quote, tone: "ok" }
        : { ...base, keypath: "subscriptions.view.historyStarted" };
    case "subscriptions.changed":
      return {
        ...base,
        keypath: base.before ? "subscriptions.view.historyChangedAmount" : "subscriptions.view.historyChanged",
      };
    case "subscriptions.ended":
      return {
        ...base,
        keypath:
          h.actor_kind !== "system"
            ? "subscriptions.view.historyEnded"
            : d.cancelled === true
              ? "subscriptions.view.historyEndedCancelled"
              : "subscriptions.view.historyEndedItself",
      };
    // Its customer cancelling it in the portal, in amber as drawn, with the reason they gave; keeping it going, in the
    // portal or by staff as the customer asked, with how; and a change the customer asked for, by its kind.
    case "subscriptions.cancelled":
      return text(d.reason)
        ? { ...base, keypath: "subscriptions.view.historyCancelled", text: text(d.reason), tone: "warn" }
        : { ...base, keypath: "subscriptions.view.historyCancelledQuiet", tone: "warn" };
    case "subscriptions.kept":
      return text(d.how)
        ? { ...base, keypath: "subscriptions.view.historyKeptHow", text: text(d.how) }
        : { ...base, keypath: "subscriptions.view.historyKept" };
    case "subscriptions.change_asked":
      return {
        ...base,
        keypath: "subscriptions.view.historyChangeAsked",
        text: CHANGES.includes(text(d.what)) ? t(`subscriptions.changeKinds.${text(d.what)}`) : "",
      };
    // What staff did to it, by the day each names: the run made now, the day a pause lasted until, the run skipped and
    // the last day an end set for later lets it run on. A pause is amber, as drawn, and so are a skip and an end set
    // for later, which hold back invoices as a pause does.
    case "subscriptions.ran_now":
      return { ...base, keypath: "subscriptions.view.historyRanNow", day: dayOf(d.run_on) };
    case "subscriptions.started_now":
      return { ...base, keypath: "subscriptions.view.historyStartedNow" };
    // A pause autopay made after its last try at an invoice has no day it ends, and names the invoice instead.
    case "subscriptions.paused":
      return text(d.autopay)
        ? { ...base, keypath: "subscriptions.view.historyPausedAutopay", number: text(d.autopay), tone: "warn" }
        : { ...base, keypath: "subscriptions.view.historyPaused", day: dayOf(d.until), tone: "warn" };
    case "subscriptions.resumed":
      return {
        ...base,
        keypath:
          h.actor_kind === "system" ? "subscriptions.view.historyResumedItself" : "subscriptions.view.historyResumed",
      };
    case "subscriptions.skipped":
      return { ...base, keypath: "subscriptions.view.historySkipped", day: dayOf(d.skipped), tone: "warn" };
    case "subscriptions.end_set":
      return { ...base, keypath: "subscriptions.view.historyEndSet", day: dayOf(d.ends_on), tone: "warn" };
    case "subscriptions.start_moved":
      return {
        ...base,
        keypath: "subscriptions.view.historyStartMoved",
        number: text(d.number),
        day: dayOf(d.starts_on),
      };
    // Autopay's try at an invoice it issued, by its number there, in the bank's words, and who tried it now when staff
    // did; and autopay giving up after the last try, unless it paused the subscription too, which that entry says.
    case "payments.autopay_declined": {
      const reason = text(d.reason);
      const by = d.charged === true ? "By" : "";
      return {
        ...base,
        keypath: `subscriptions.view.historyTry${by}${reason ? "" : "Bare"}`,
        number: typeof d.attempt === "number" ? String(d.attempt) : "",
        text: reason,
        tone: "danger",
      };
    }
    case "payments.autopay_gave_up":
      return text(d.subscription)
        ? null
        : { ...base, keypath: "subscriptions.view.historyGaveUp", number: text(d.number), tone: "danger" };
    // Its customer's news from its making until it ended, as drawn: autopay turned on, by the method it charges, in
    // green, and off, in amber, which start and stop its charging itself; and one of their people invited to the
    // portal, where they see it, by name, or by address for one known only by it, in blue.
    case "payments.autopay_on":
      return {
        ...base,
        keypath: "subscriptions.view.historyAutopayOn",
        text: paymentWords.how({
          method: text(d.method),
          reference: "",
          card: text(d.card),
          bank: text(d.bank),
          last4: text(d.last4),
        }),
        tone: "ok",
      };
    case "payments.autopay_off":
      return { ...base, keypath: "subscriptions.view.historyAutopayOff", tone: "warn" };
    case "portal.invited":
      return {
        ...base,
        keypath: "subscriptions.view.historyInvited",
        text: text(d.contact) || text(d.person) || text(d.to),
        tone: "accent",
      };
    default:
      return null;
  }
}
// The kinds of change a customer asks for.
const CHANGES = ["add", "remove", "pause", "other"];
// dayOf is a day an entry kept, as the history writes it: "Jan 1".
const dayOf = (v: unknown): string => (typeof v === "string" && /^\d{4}-\d{2}-\d{2}$/.test(v) ? calendarDay(v) : "");
function ran(inv: Issued): Said {
  const charged = inv.standing === "paid" && inv.paid_with?.autopay === true ? inv.paid_with.charged : null;
  return {
    keypath:
      inv.number === null
        ? "subscriptions.view.historyRanDraft"
        : charged !== null
          ? "subscriptions.view.historyRanAutopay"
          : inv.autopay === ""
            ? "subscriptions.view.historyRanEmailed"
            : "subscriptions.view.historyRan",
    who: "",
    amount: words.amount(charged ?? inv.total, sub.value?.currency ?? ""),
    before: "",
    number: inv.number ?? "",
    day: "",
    text: "",
    at: inv.created_at,
    when: startSentence(dayAndTime(inv.created_at)),
    tone: inv.standing === "paid" ? "ok" : "",
  };
}
// paid is the payment that paid a run's invoice, as the drawing's history tells of it, at the moment it paid it:
// "INV-2026-0382 paid with PayPal". One autopay paid says so in its run's own entry, and account credit is no payment
// to name.
function paid(inv: Issued): Said | null {
  const w = inv.paid_with;
  if (inv.standing !== "paid" || inv.number === null || !w || w.autopay || w.credit || !w.paid_at) {
    return null;
  }
  return {
    keypath: "subscriptions.view.historyPaidWith",
    who: "",
    amount: "",
    before: "",
    number: inv.number,
    day: "",
    text: paymentWords.how(w),
    at: w.paid_at,
    when: startSentence(dayAndTime(w.paid_at)),
    tone: "ok",
  };
}
// RUNS_TOLD is how many runs the history tells of, the newest, with the payment that paid each, as the drawing's has
// them among what staff did: the invoices card lists them all.
const RUNS_TOLD = 2;
// The email that told staff of a cancellation, as drawn: one entry, for the first of them.
function staffEmailed(m: Told): Said {
  return {
    keypath: "subscriptions.view.historyStaffEmailed",
    who: "",
    amount: "",
    before: "",
    number: "",
    day: "",
    text: m.subject,
    at: m.at,
    when: startSentence(dayAndTime(m.at)),
    tone: "",
  };
}
const history = computed(() =>
  [
    ...(sub.value?.history ?? []).map(said).filter((s): s is Said => s !== null),
    ...(sub.value?.invoices ?? []).slice(0, RUNS_TOLD).map(ran),
    ...(sub.value?.invoices ?? [])
      .slice(0, RUNS_TOLD)
      .map(paid)
      .filter((s): s is Said => s !== null),
    ...staffTold.value.slice(0, 1).map(staffEmailed),
  ].sort((a, b) => Date.parse(b.at) - Date.parse(a.at)),
);

// ---- reading it
watch(
  id,
  async (now) => {
    sub.value = null;
    customer.value = null;
    loadError.value = "";
    // A window left open belongs to the one whose address has been left: it would open again by itself over this one.
    for (const open of [running, pausing, skipping, ending, keeping, endingNow]) {
      open.value = false;
    }
    try {
      const s = await getSubscription(now);
      if (id.value !== now) {
        return;
      }
      sub.value = s;
      void readCustomer(s.customer.slug, now);
    } catch (e) {
      // What became of one whose address has been left is not said of the one here now.
      if (id.value !== now) {
        return;
      }
      if (!isRefusal(e, "not_found")) {
        loadError.value = errorMessage(e);
        return;
      }
      // A subscription nobody has is the not-found page, at the address asked for.
      await router.replace({
        name: "admin-not-found",
        params: { pathMatch: route.path.slice(1).split("/") },
        query: route.query,
        hash: route.hash,
      });
    }
  },
  { immediate: true },
);

// readCustomer reads who each invoice goes to. A customer that cannot be read leaves the page naming them instead, as
// what it is about is the subscription.
async function readCustomer(slug: string, asked: number): Promise<void> {
  try {
    const c = await getCustomer(slug);
    if (id.value === asked) {
      customer.value = c;
    }
  } catch {
    // The page names the customer in place of their addresses.
  }
}
</script>

<template>
  <PageHead :title="heading">
    <template #title>
      <span>{{ heading }}</span>
      <StatusBadge v-if="sub && retrying" tone="warn">{{ t("autopayTries.retrying") }}</StatusBadge>
      <StatusBadge v-else-if="sub" :tone="words.tone(standing(sub))">{{ words.status(standing(sub)) }}</StatusBadge>
    </template>
    <template #sub>
      <I18nT v-if="sub" keypath="subscriptions.view.sub" scope="global">
        <template #customer>
          <RouterLink
            :to="{ name: 'admin-customer', params: { slug: sub.customer.slug } }"
            class="fw-semibold link-body-emphasis"
            >{{ sub.customer.name }}</RouterLink
          >
        </template>
        <template #amount>{{ words.amountPer(sub.amount, sub.currency, sub) }}</template>
        <template #how>{{ how }}</template>
      </I18nT>
    </template>
    <template #actions>
      <button
        v-if="sub && cancelled && canViewAs"
        type="button"
        class="btn btn-outline-secondary d-inline-flex align-items-center gap-2"
        :disabled="viewing.busy.value"
        @click="viewing.open(sub.customer.slug, `/subscriptions/${sub.id}`)"
      >
        <i class="bi bi-eye" aria-hidden="true"></i>{{ t("subscriptions.view.viewAs") }}
      </button>
      <template v-if="sub && canAct">
        <button
          v-if="sub.status === 'paused'"
          type="button"
          class="btn btn-primary d-inline-flex align-items-center gap-2"
          :disabled="resuming"
          @click="resume"
        >
          <i class="bi bi-play-fill" aria-hidden="true"></i>{{ t("subscriptions.view.resume") }}
        </button>
        <button
          v-else-if="sub.status === 'scheduled'"
          type="button"
          class="btn btn-outline-secondary d-inline-flex align-items-center gap-2"
          @click="running = true"
        >
          <i class="bi bi-play-fill" aria-hidden="true"></i>{{ t("subscriptions.view.startNow") }}
        </button>
        <template v-else>
          <button
            type="button"
            class="btn btn-outline-secondary d-inline-flex align-items-center gap-2"
            @click="running = true"
          >
            <i class="bi bi-play-fill" aria-hidden="true"></i>{{ t("subscriptions.view.runNow") }}
          </button>
          <button
            type="button"
            class="btn btn-outline-secondary d-inline-flex align-items-center gap-2"
            @click="pausing = true"
          >
            <i class="bi bi-pause-fill" aria-hidden="true"></i>{{ t("subscriptions.view.pause") }}
          </button>
        </template>
      </template>
      <RouterLink v-if="canEdit" :to="editTo" class="btn btn-outline-secondary d-inline-flex align-items-center gap-2">
        <i class="bi bi-pencil" aria-hidden="true"></i>{{ t("subscriptions.view.edit") }}
      </RouterLink>
      <button
        v-if="canAct"
        type="button"
        class="btn btn-outline-secondary d-inline-flex align-items-center gap-2"
        @click="ending = true"
      >
        <i class="bi bi-stop-circle" aria-hidden="true"></i>{{ t("subscriptions.view.end") }}
      </button>
    </template>
  </PageHead>

  <div v-if="loadError" class="alert alert-danger" role="alert">{{ loadError }}</div>

  <template v-if="sub">
    <div
      v-if="failingNotice"
      class="alert alert-danger d-flex gap-2 align-items-start"
      :class="{ 'bc-alert-acts': canCharge }"
      role="alert"
      data-test="failing-notice"
    >
      <i class="bi bi-exclamation-octagon-fill flex-none mt-1" aria-hidden="true"></i>
      <div class="flex-grow-1 min-w-0">
        <b>{{ failingNotice.lead }}:</b> {{ failingNotice.rest }}
      </div>
      <div v-if="canCharge" class="flex-none d-flex flex-wrap gap-2 bc-alert-act">
        <button
          type="button"
          class="btn btn-sm btn-outline-secondary"
          :disabled="trying.busy.value"
          @click="trying.run()"
        >
          {{ t("autopayTries.tryNow") }}
        </button>
      </div>
    </div>
    <div v-if="waits" class="alert alert-warning d-flex gap-2 align-items-start" role="status">
      <i class="bi bi-exclamation-triangle-fill flex-none mt-1" aria-hidden="true"></i>
      <div class="flex-grow-1 min-w-0">
        <b>{{ t("subscriptions.view.waitsHead") }}</b>
        {{ waits }}
      </div>
    </div>
    <div
      v-if="sub.status === 'paused'"
      class="alert alert-warning d-flex gap-2 align-items-start"
      :class="{ 'bc-alert-acts': canAct }"
      role="status"
      data-test="paused-notice"
    >
      <i class="bi bi-exclamation-triangle-fill flex-none mt-1" aria-hidden="true"></i>
      <div v-if="sub.paused_until" class="flex-grow-1 min-w-0">
        <b>{{ t("subscriptions.view.pausedHead", { date: longDay(sub.paused_until) }) }}</b>
        {{ t("subscriptions.view.pausedBody", { who: sub.paused_by, day: next ? calendarDay(next.on) : "" }) }}
      </div>
      <div v-else class="flex-grow-1 min-w-0">
        <b>{{ t("subscriptions.view.pausedAutopayHead") }}</b>
        {{
          payPalToo
            ? t("subscriptions.view.pausedAutopayBodyPayPal", { who: sub.paused_by, customer: sub.customer.name })
            : t("subscriptions.view.pausedAutopayBody", { who: sub.paused_by, customer: sub.customer.name })
        }}
      </div>
      <div v-if="canAct" class="flex-none d-flex flex-wrap gap-2 bc-alert-act">
        <button type="button" class="btn btn-sm btn-outline-secondary" :disabled="resuming" @click="resume">
          {{ t("subscriptions.view.resumeNow") }}
        </button>
      </div>
    </div>
    <div v-if="cancelled" class="alert alert-warning d-flex gap-2 align-items-start" role="status">
      <i class="bi bi-exclamation-triangle-fill flex-none mt-1" aria-hidden="true"></i>
      <div class="flex-grow-1 min-w-0">
        <b>{{ t("subscriptions.view.cancelledHead", { who: cancelled.by }) }}</b>
        {{ cancelledNotice }}
      </div>
    </div>
    <div v-if="sub.status === 'scheduled'" class="alert alert-info d-flex gap-2 align-items-start" role="status">
      <i class="bi bi-info-circle-fill flex-none mt-1" aria-hidden="true"></i>
      <div class="flex-grow-1 min-w-0">
        <b>{{ t("subscriptions.view.startsHead", { date: longDay(sub.starts_on) }) }}</b>
        {{ startsLine }}
      </div>
    </div>

    <div class="row g-4">
      <div class="col-xl-8 d-grid gap-4 align-content-start">
        <div class="card">
          <div class="card-header">
            <div class="min-w-0">
              <h2>{{ t("subscriptions.view.next") }}</h2>
            </div>
            <div v-if="canAct && sub.skip_to && !retrying" class="bc-acts">
              <button
                type="button"
                class="btn btn-sm btn-outline-secondary d-inline-flex align-items-center gap-2"
                @click="skipping = true"
              >
                <i class="bi bi-skip-forward" aria-hidden="true"></i>{{ t("subscriptions.view.skipIt") }}
              </button>
            </div>
          </div>
          <div class="card-body">
            <template v-if="cancelled">
              <div class="d-flex flex-wrap align-items-center gap-3">
                <span class="bc-org lg" aria-hidden="true">{{ Number(cancelled.ends_on.slice(8, 10)) }}</span>
                <div class="flex-grow-1 min-w-0" style="flex-basis: 200px">
                  <div class="bc-label">{{ t("subscriptions.view.itEnds") }}</div>
                  <div class="fs-5 fw-bold">{{ longDay(cancelled.ends_on) }}</div>
                  <div class="small text-body-secondary">{{ endsHow }}</div>
                </div>
                <div v-if="sub.owed" class="text-sm-end">
                  <div class="bc-label">{{ t("subscriptions.view.stillToPay") }}</div>
                  <div class="fs-5 fw-bold bc-money">{{ words.amount(sub.owed.payable, sub.currency) }}</div>
                  <div class="small text-body-secondary">
                    {{
                      t("subscriptions.view.owedLine", { number: sub.owed.number, day: calendarDay(sub.owed.due_on) })
                    }}
                  </div>
                </div>
              </div>
              <hr />
              <div class="small text-body-secondary">{{ staysOwed }}</div>
            </template>
            <template v-else-if="next">
              <div class="d-flex flex-wrap align-items-center gap-3">
                <span class="bc-org lg" aria-hidden="true">{{ Number(next.on.slice(8, 10)) }}</span>
                <div class="flex-grow-1 min-w-0" style="flex-basis: 200px">
                  <div class="bc-label">{{ nextLabel }}</div>
                  <div class="fs-5 fw-bold">{{ longDay(next.on) }}</div>
                  <div class="small text-body-secondary">{{ nextHow }}</div>
                </div>
                <div class="text-sm-end">
                  <div class="bc-label">{{ t("subscriptions.view.amount") }}</div>
                  <div class="fs-5 fw-bold bc-money">{{ words.amount(next.amount, sub.currency) }}</div>
                  <div v-if="next.once > 0" class="small text-body-secondary">
                    {{ t("subscriptions.view.amountSetup", { setup: words.amount(next.once, sub.currency) }) }}
                  </div>
                </div>
              </div>
              <template v-if="then">
                <hr />
                <div class="small text-body-secondary">{{ then }}</div>
              </template>
            </template>
            <template v-else-if="sub.status === 'paused'">
              <div class="fw-semibold">{{ t("subscriptions.view.noRunPaused") }}</div>
              <div class="small text-body-secondary">
                {{
                  payPalToo
                    ? t("subscriptions.view.noRunPausedSubPayPal", { customer: sub.customer.name })
                    : t("subscriptions.view.noRunPausedSub", { customer: sub.customer.name })
                }}
              </div>
            </template>
            <template v-else>
              <div class="fw-semibold">{{ t("subscriptions.view.noMore") }}</div>
              <div class="small text-body-secondary">{{ t("subscriptions.view.noMoreSub") }}</div>
            </template>
          </div>
        </div>

        <div v-if="cancelled && sends" class="card">
          <div class="card-header">
            <div class="min-w-0">
              <h2>{{ t("subscriptions.view.beforeEnds") }}</h2>
            </div>
          </div>
          <div class="card-body">
            <div class="d-grid gap-3">
              <div class="d-flex flex-wrap align-items-start gap-3">
                <div class="flex-grow-1 min-w-0" style="flex-basis: 200px">
                  <div class="fw-semibold">{{ t("subscriptions.view.keepGoing") }}</div>
                  <div class="small text-body-secondary">
                    {{
                      t("subscriptions.view.keepGoingBody", {
                        who: callName(cancelled.by),
                        month: monthName(keptRun),
                        day: calendarDay(keptRun),
                      })
                    }}
                  </div>
                </div>
                <button
                  type="button"
                  class="btn btn-sm btn-outline-secondary d-inline-flex align-items-center gap-2"
                  @click="keeping = true"
                >
                  <i class="bi bi-arrow-counterclockwise" aria-hidden="true"></i>{{ t("subscriptions.view.keepGoing") }}
                </button>
              </div>
              <div class="d-flex flex-wrap align-items-start gap-3 border-top pt-3">
                <div class="flex-grow-1 min-w-0" style="flex-basis: 200px">
                  <div class="fw-semibold">{{ t("subscriptions.view.endItNow") }}</div>
                  <!-- The number is kept whole, as drawn: a narrow window would break it at a hyphen. -->
                  <I18nT
                    v-if="sub.owed"
                    keypath="subscriptions.view.endItNowBody"
                    tag="div"
                    class="small text-body-secondary"
                    scope="global"
                  >
                    <template #day>{{ calendarDay(cancelled.ends_on) }}</template>
                    <template #number
                      ><span class="text-nowrap">{{ sub.owed.number }}</span></template
                    >
                  </I18nT>
                  <div v-else class="small text-body-secondary">
                    {{ t("subscriptions.view.endItNowBodyPaid", { day: calendarDay(cancelled.ends_on) }) }}
                  </div>
                </div>
                <button
                  type="button"
                  class="btn btn-sm btn-outline-danger d-inline-flex align-items-center gap-2"
                  @click="endingNow = true"
                >
                  <i class="bi bi-stop-circle" aria-hidden="true"></i>{{ t("subscriptions.view.endItNow") }}
                </button>
              </div>
            </div>
          </div>
        </div>

        <AutopayTriesCard
          v-if="tried && retrying"
          :autopay="tried"
          variant="subscription"
          :then="retrying.then"
          :try-busy="trying.busy.value"
          :ask-busy="asking.busy.value"
          :error="trying.error.value || asking.error.value"
          @try="trying.run()"
          @ask="askForCard"
        />
        <SubscriptionInvoices :sub="sub" />
      </div>

      <div class="col-xl-4 d-grid gap-4 align-content-start">
        <div v-if="cancelled" class="card">
          <div class="card-header">
            <div class="min-w-0">
              <h2>{{ t("subscriptions.view.cancellation") }}</h2>
            </div>
          </div>
          <div class="card-body">
            <dl class="bc-dl">
              <dt>{{ t("subscriptions.view.cancelledBy") }}</dt>
              <dd>
                {{ cancelled.by }}
                <span v-if="byOwner" class="d-block small text-body-secondary">{{
                  t("subscriptions.view.accountOwner")
                }}</span>
              </dd>
              <dt>{{ t("subscriptions.view.when") }}</dt>
              <dd>{{ startSentence(dayAndTime(cancelled.at)) }}</dd>
              <dt>{{ t("subscriptions.view.from") }}</dt>
              <dd>{{ t("subscriptions.view.thePortal") }}</dd>
              <dt>{{ t("subscriptions.view.theirReason") }}</dt>
              <dd>
                {{
                  cancelled.reason
                    ? t("subscriptions.view.quoted", { text: cancelled.reason })
                    : t("subscriptions.view.noReason")
                }}
              </dd>
              <dt>{{ t("subscriptions.view.emailedToThem") }}</dt>
              <dd>
                <template v-if="customerTold.length === 0">{{ t("subscriptions.view.notEmailed") }}</template>
                <template v-for="m in customerTold" v-else :key="m.id">
                  <RouterLink v-if="canReadEmails" :to="toMessage(m)" class="d-block">{{
                    t("subscriptions.view.quoted", { text: m.subject })
                  }}</RouterLink>
                  <span v-else class="d-block">{{ t("subscriptions.view.quoted", { text: m.subject }) }}</span>
                </template>
              </dd>
              <dt>{{ t("subscriptions.view.emailedToStaff") }}</dt>
              <dd>
                <template v-if="staffTold.length === 0">{{ t("subscriptions.view.notEmailed") }}</template>
                <template v-for="m in staffTold" v-else :key="m.id">
                  <RouterLink v-if="canReadEmails" :to="toMessage(m)" class="d-block text-break">{{ m.to }}</RouterLink>
                  <span v-else class="d-block text-break">{{ m.to }}</span>
                </template>
              </dd>
            </dl>
          </div>
        </div>

        <div class="card">
          <div class="card-header">
            <div class="min-w-0">
              <h2>{{ t("subscriptions.view.details") }}</h2>
            </div>
            <div v-if="canEdit" class="bc-acts">
              <RouterLink :to="editTo" class="btn btn-sm btn-outline-secondary d-inline-flex align-items-center gap-2">
                <i class="bi bi-pencil" aria-hidden="true"></i>{{ t("subscriptions.view.edit") }}
              </RouterLink>
            </div>
          </div>
          <div class="card-body">
            <dl class="bc-dl">
              <dt>{{ t("subscriptions.view.customer") }}</dt>
              <dd>
                <RouterLink
                  :to="{ name: 'admin-customer', params: { slug: sub.customer.slug } }"
                  class="fw-semibold link-body-emphasis text-decoration-none"
                  >{{ sub.customer.name }}</RouterLink
                >
              </dd>
              <dt>{{ t("subscriptions.view.bills") }}</dt>
              <dd>
                {{
                  t("subscriptions.view.billsValue", { name: sub.name, amount: words.amount(sub.amount, sub.currency) })
                }}
              </dd>
              <dt>{{ t("subscriptions.view.every") }}</dt>
              <dd>{{ words.detailsEvery(sub) }}</dd>
              <dt>{{ t("subscriptions.view.terms") }}</dt>
              <dd>{{ invoiceWords.terms(sub.terms_days) }}</dd>
              <dt>
                {{ sub.status === "scheduled" ? t("subscriptions.view.starts") : t("subscriptions.view.started") }}
              </dt>
              <dd>{{ dayAndYear(sub.starts_on) }}</dd>
              <dt>{{ t("subscriptions.view.ends") }}</dt>
              <dd v-if="cancelled">
                {{ dayAndYear(cancelled.ends_on) }}
                <span class="d-block small text-body-secondary">{{ t("subscriptions.view.cancelledByCustomer") }}</span>
              </dd>
              <dd v-else>{{ ends }}</dd>
              <dt>{{ t("subscriptions.view.sendsItself") }}</dt>
              <dd v-if="cancelled">{{ t("subscriptions.view.noMoreInvoices") }}</dd>
              <dd v-else>{{ sub.send_itself ? t("subscriptions.view.yes") : t("subscriptions.view.asDrafts") }}</dd>
              <dt>{{ t("subscriptions.view.chargesItself") }}</dt>
              <dd>{{ chargesItself }}</dd>
            </dl>
          </div>
        </div>

        <div v-if="history.length > 0" class="card">
          <div class="card-header">
            <div class="min-w-0">
              <h2>{{ t("subscriptions.view.history") }}</h2>
            </div>
          </div>
          <div class="card-body">
            <ul class="bc-tl">
              <li v-for="(h, i) in history" :key="i" :class="h.tone">
                <I18nT :keypath="h.keypath" scope="global">
                  <template #who
                    ><b>{{ h.who }}</b></template
                  >
                  <template #amount>{{ h.amount }}</template>
                  <template #before>{{ h.before }}</template>
                  <template #number>{{ h.number }}</template>
                  <template #day>{{ h.day }}</template>
                  <template #text>{{ h.text }}</template> </I18nT
                ><span class="when">{{ h.when }}</span>
              </li>
            </ul>
          </div>
        </div>
      </div>
    </div>

    <template v-if="canAct">
      <RunNowModal v-model:open="running" :sub="sub" :to="to" @done="ranNow" />
      <PauseModal v-model:open="pausing" :sub="sub" @done="paused" />
      <SkipModal v-if="sub.skip_to" v-model:open="skipping" :sub="sub" :contact="contact" @done="skipped" />
      <EndModal v-model:open="ending" :sub="sub" :contact="contact" @done="ended" />
    </template>
    <template v-if="cancelled && sends">
      <KeepGoingModal v-model:open="keeping" :sub="sub" :day="keptRun" @done="kept" />
      <EndModal v-model:open="endingNow" :sub="sub" :contact="contact" now-only @done="ended" />
    </template>
  </template>
</template>
