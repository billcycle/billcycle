<!-- SPDX-License-Identifier: Apache-2.0 -->
<script setup lang="ts">
import { computed, ref, shallowRef, watch } from "vue";
import { I18nT, useI18n } from "vue-i18n";
import { RouterLink, useRoute, useRouter, type RouteLocationRaw } from "vue-router";

import { errorMessage, isRefusal } from "@/api/http";
import EmptyState from "@/components/EmptyState.vue";
import PageHead from "@/components/PageHead.vue";
import PortalTurnedOff from "@/components/PortalTurnedOff.vue";
import StatusBadge from "@/components/StatusBadge.vue";
import { useLoad } from "@/composables/useLoad";
import { usePageTitle } from "@/composables/usePageTitle";
import { useInvoiceWords } from "@/features/invoices/composables/useInvoiceWords";
import { partPaid, stamped } from "@/features/invoices/paid";
import { usePaymentWords } from "@/features/payments/composables/usePaymentWords";
import { getAutopay, type Autopay } from "@/features/portal-autopay/api";
import AutopayCard from "@/features/portal-autopay/components/AutopayCard.vue";
import { useAutopayWords } from "@/features/portal-autopay/composables/useAutopayWords";
import type { PayPalBack } from "@/features/portal-methods/composables/useSavePayPal";
import {
  getSubscription,
  keepSubscription,
  type SubscriptionInvoice,
  type SubscriptionPage,
} from "@/features/portal-subscriptions/api";
import CancelModal from "@/features/portal-subscriptions/components/CancelModal.vue";
import ChangeModal from "@/features/portal-subscriptions/components/ChangeModal.vue";
import WaitingQuote from "@/features/portal-subscriptions/components/WaitingQuote.vue";
import WhatsInIt from "@/features/portal-subscriptions/components/WhatsInIt.vue";
import { usePortalSubscriptionWords } from "@/features/portal-subscriptions/composables/usePortalSubscriptionWords";
import {
  standing as standingOf,
  useSubscriptionWords,
} from "@/features/subscriptions/composables/useSubscriptionWords";
import { useBusinessStore } from "@/stores/business";
import { usePortalAccountStore } from "@/stores/portalAccount";
import { usePortalSessionStore } from "@/stores/portalSession";
import { useToastsStore } from "@/stores/toasts";
import {
  calendarDay,
  daysApart,
  fromToday,
  localDay,
  longDay,
  monthAndYear,
  monthName,
  timeOfDay,
} from "@/utils/dates";

// One of the customer's subscriptions in the portal, as the drawing's portal-subscription has it in layout B: back to
// the subscriptions; its name with where it stands, and what it bills before tax and how often, since when; the
// invoice its next run will make, its first until it starts: the day, how far off, what it will come to, and its lines
// with what each comes to, and each tax, as the run will make it today; then the invoices it sent, the newest first,
// each with the month it bills, when it was paid and how, or where it stands while it is not, and what it came to, with
// how many it sent this year and All invoices. A row opens the invoice, and its number is the link to it, for the
// keyboard. Before its first invoice the card says when that comes, and how often after.
//
// One that has ended has no more invoices, and names the last it sent. One whose runs wait (its customer paying in
// another currency now) has none for now. A line a quote bills once with the run, its setup, says it is from the quote,
// and a subscription a quote's approval made says what is in it (WhatsInIt) above its invoices. An address asking for
// autopay to be turned on (?autopay=on, from the overview's steps and the invoices page) opens Turning autopay on. One
// PayPal sends the customer back to, from saving a PayPal account for autopay there (?saving=, with cancelled=1 when
// they gave up on PayPal's page), is put back to the subscription's own, and Turning autopay on asks after the saving.
//
// Beside the next invoice is the customer's autopay (AutopayCard), and under the next invoice what autopay will charge
// for it, to which method and when, with the card fee a card adds.
//
// Ask for a change, in the head, sends staff a change asked for, in a window, while it runs or is paused. Cancel at any
// time, under the invoices while it runs, cancels it once its window has asked: it then runs to the end of the period
// billed for and ends; while Settings › Customer portal has cancelling turned off, its button is left out, and the card
// says whom to write to instead. Once cancelled, the page says so over it all, with Keep my subscription until that day; its next
// invoice card says there are no more, by the last it sent and the one it does not; and autopay has nothing more to pay.
// While autopay is still to charge an invoice it sent (not drawn), which stays owed and is paid as usual, the notice
// and Cancel at any time say that autopay charges only what is owed rather than nothing more, and the Autopay card says
// the charge. Staff viewing the portal as the customer see each button off.
//
// Another customer's subscription, or an address with no number in it, is the not-found page, at the address asked
// for.
//
// A person whose role at the customer does not change its subscriptions, as a bookkeeper's does not, sees the page
// without Ask for a change, Keep my subscription or Cancel at any time; one whose role does not manage autopay sees the
// Autopay card without its buttons; and one whose role does not answer quotes sees neither a quote waiting to change it
// nor the quote that made it (services/portal/roles.go).
const { t } = useI18n();
const route = useRoute();
const router = useRouter();
const words = usePortalSubscriptionWords();
const subWords = useSubscriptionWords();
const toasts = useToastsStore();
const invoiceWords = useInvoiceWords();
const paymentWords = usePaymentWords();
const autopayWords = useAutopayWords();
const business = useBusinessStore();
const session = usePortalSessionStore();
const viewing = computed(() => session.me?.viewing != null);

const id = computed(() => String(route.params.id ?? ""));

// payPalBack is the customer back from PayPal's page, until autopay changes: then it has been asked after, and a card
// made again later does not ask again.
const saving = route.query.saving;
const payPalBack = shallowRef<PayPalBack | null>(
  typeof saving === "string" && saving !== "" ? { saving, left: route.query.cancelled === "1" } : null,
);
if (payPalBack.value) {
  void router.replace({ query: {} });
}

async function notFound(): Promise<null> {
  await router.replace({
    name: "not-found",
    params: { pathMatch: route.path.slice(1).split("/") },
    query: route.query,
    hash: route.hash,
  });
  return null;
}

const page = useLoad(async () => {
  if (!/^\d+$/.test(id.value)) {
    return notFound();
  }
  try {
    const [one, autopay] = await Promise.all([getSubscription(Number(id.value)), getAutopay()]);
    return { one, autopay };
  } catch (e) {
    if (!isRefusal(e, "not_found")) {
      throw e;
    }
    return notFound();
  }
});
const sub = computed(() => page.data.value?.one ?? null);
// autopay is the customer's, as it was read with the page, or as a change to it answered since, which the account card
// beside the page is told of.
const changed = ref<Autopay | null>(null);
const autopay = computed(() => changed.value ?? page.data.value?.autopay ?? null);
watch(page.data, () => (changed.value = null));
const account = usePortalAccountStore();
function change(a: Autopay): void {
  changed.value = a;
  payPalBack.value = null;
  void account.loadAutopay();
  // Turning autopay on or off also sets which of the customer's subscriptions charge themselves, so the page is read
  // again. Until it answers the page shows the change as it was answered; if it fails, the page keeps what it has.
  void page.load();
}

// charges is what autopay will charge for the next invoice, to which method and when, with the card fee a card adds,
// or PayPal's a PayPal account does: "Autopay will charge $978.50 to Visa ••4242 the day it is issued, with the 3% card
// fee.", or "on Jan 16, its due date".
const charges = computed(() => {
  const a = autopay.value;
  const one = sub.value;
  const next = one?.next;
  if (!a || !one || !next || a.status !== "on" || !a.method || one.status === "ended" || !one.charge_itself) {
    return "";
  }
  const { fee, terms, paypal } = autopayWords.feeOn(a, a.method, next.total, one.currency);
  const said = {
    amount: amount(next.total + fee),
    method: autopayWords.method(a.method),
    fee: terms,
    day: calendarDay(next.due_on, new Date(Number(one.today.slice(0, 4)), 0, 1)),
  };
  if (fee <= 0) {
    return t(`portalAutopay.willCharge.${a.charge_on}`, said);
  }
  return paypal
    ? t(`portalAutopay.willChargePayPalFee.${a.charge_on}`, said)
    : t(`portalAutopay.willChargeFee.${a.charge_on}`, said);
});
watch(
  id,
  (now) => {
    if (now) {
      void page.load();
    }
  },
  { immediate: true },
);
usePageTitle(() => sub.value?.name ?? "");

const amount = (minor: number): string => words.amount(minor, sub.value!.currency);

// The last invoice an ended one sent, which its card names.
const last = computed(() => sub.value?.invoices[0] ?? null);

// ---- cancelling, and keeping it
const businessName = computed(() => business.facts?.name ?? "");
const cancelled = computed(() => (sub.value && standingOf(sub.value) === "cancelled" ? sub.value.cancelled : null));
// paid is whether its last invoice is paid, which makes the period it runs to the one paid for, as drawn, rather than
// the one billed for.
const paid = computed(() => last.value?.standing === "paid");
const period = computed(() => (sub.value ? subWords.period(sub.value) : ""));
// owed is whether autopay is still to charge an invoice it sent, which cancelling leaves owed and charged.
const owed = computed(() =>
  sub.value ? autopayWords.owed(autopay.value, sub.value, sub.value.today) !== null : false,
);
const cancelling = ref(false);
const changing = ref(false);
const keeping = ref(false);
// cancelledNotice is what the notice over a cancelled one says: when it was cancelled, by the day as the person's own
// clock has it; the day it runs to; and that nothing more comes, with the business told.
const cancelledNotice = computed(() => {
  const x = cancelled.value;
  if (!x) {
    return { head: "", body: "" };
  }
  const time = timeOfDay(x.at);
  const ago = daysApart(localDay(x.at), localDay(new Date().toISOString()));
  const head =
    ago === 0
      ? t("portalSubscriptions.cancelledToday", { time })
      : ago === 1
        ? t("portalSubscriptions.cancelledYesterday", { time })
        : t("portalSubscriptions.cancelledOn", { day: calendarDay(localDay(x.at)), time });
  const runs = { ends: longDay(x.ends_on), period: period.value };
  const told = owed.value ? "portalSubscriptions.toldOwed" : "portalSubscriptions.told";
  return {
    head,
    body: [
      paid.value ? t("portalSubscriptions.runsPaid", runs) : t("portalSubscriptions.runsBilled", runs),
      businessName.value ? t(told, { business: businessName.value }) : t(`${told}NoName`),
    ].join(" "),
  };
});
// cancelAny is what Cancel at any time says cancelling now does.
const cancelAny = computed(() => {
  const s = sub.value;
  if (!s?.cancel_ends) {
    return "";
  }
  const said = { ends: longDay(s.cancel_ends), period: period.value };
  const key = paid.value ? "portalSubscriptions.cancelAnyPaid" : "portalSubscriptions.cancelAnyBilled";
  return t(owed.value ? `${key}Owed` : key, said);
});
// The next invoice card of a cancelled one: the last it sent, paid or when it is due, and the one it does not send.
// lastMonth is the month the last invoice bills, which the line under No more invoices names with its number.
const lastMonth = computed(() => (last.value ? monthAndYear(last.value.run_on || last.value.issued_on, "long") : ""));
const notSent = computed(() => {
  const f = sub.value?.forgone;
  return f ? t("portalSubscriptions.notSent", { month: monthName(f.on), amount: amount(f.total) }) : "";
});
// shown puts the page as an action left it, and tells the account card beside it, whose next charge it changes.
function shown(one: SubscriptionPage, said: string): void {
  if (page.data.value) {
    page.data.value = { ...page.data.value, one };
  }
  void account.loadAutopay();
  toasts.success(said);
}
async function keep(): Promise<void> {
  const s = sub.value;
  if (!s || keeping.value) {
    return;
  }
  keeping.value = true;
  try {
    shown(await keepSubscription(s.id), t("portalSubscriptions.kept"));
  } catch (e) {
    toasts.error(errorMessage(e));
  } finally {
    keeping.value = false;
  }
}
function changeSent(): void {
  toasts.success(
    businessName.value
      ? t("portalSubscriptions.changeSent", { business: businessName.value })
      : t("portalSubscriptions.changeSentNoName"),
  );
}

// count is the line under Invoices: the last so many of how many this year, as the drawing has it, while it sent more
// this year than are listed, or how many it sent this year; nothing before its first this year.
const count = computed(() => {
  const s = sub.value!;
  if (s.this_year > s.invoices.length) {
    return t("portalSubscriptions.lastOf", { shown: s.invoices.length, n: s.this_year });
  }
  return s.this_year > 0 ? t("portalSubscriptions.thisYear", { n: s.this_year }) : "";
});

const opening = (inv: SubscriptionInvoice): RouteLocationRaw => ({
  name: "portal-invoice",
  params: { number: inv.number },
});

// A click anywhere on a row opens it, but a click on the link in it is the link's own.
function open(inv: SubscriptionInvoice, event: MouseEvent): void {
  if (!(event.target as Element).closest("a, button")) {
    void router.push(opening(inv));
  }
}

// how is how a paid invoice was paid, under the day: by autopay, as drawn, or the card or the way it came, as the
// Payments page names it, or the customer's account credit.
function how(inv: SubscriptionInvoice): string {
  const w = inv.paid_with;
  if (!w) {
    return "";
  }
  if (w.credit) {
    return t("portalInvoices.fromCredit");
  }
  return w.autopay ? t("portalInvoices.byAutopay") : paymentWords.how(w);
}

// standing is where an invoice not paid yet stands, as its badge says it, part paid among them.
const standing = (inv: SubscriptionInvoice): string =>
  partPaid({ status: inv.standing, total: inv.total, balance: inv.balance }) ? "partial" : inv.standing;
</script>

<template>
  <div class="mb-2">
    <RouterLink
      :to="{ name: 'portal-subscriptions' }"
      class="small fw-semibold link-secondary text-decoration-none d-inline-flex align-items-center gap-1"
    >
      <i class="bi bi-arrow-left" aria-hidden="true"></i>{{ t("portalSubscriptions.back") }}
    </RouterLink>
  </div>
  <div v-if="page.error.value && !sub" class="alert alert-danger d-flex gap-2 align-items-start" role="alert">
    <i class="bi bi-exclamation-octagon-fill flex-none mt-1" aria-hidden="true"></i>
    <div class="flex-grow-1 min-w-0">{{ page.error.value }}</div>
    <button type="button" class="btn btn-sm btn-outline-danger flex-none" @click="page.load()">
      {{ t("portal.tryAgain") }}
    </button>
  </div>
  <template v-if="sub">
    <PageHead :title="sub.name" :sub="words.line(sub)">
      <template #title>
        <span>{{ sub.name }}</span>
        <StatusBadge :tone="words.tone(standingOf(sub))">{{ words.status(standingOf(sub)) }}</StatusBadge>
      </template>
      <template
        v-if="!cancelled && (sub.status === 'active' || sub.status === 'paused') && session.can('account')"
        #actions
      >
        <button
          type="button"
          class="btn btn-outline-secondary d-inline-flex align-items-center gap-2"
          :disabled="viewing"
          @click="changing = true"
        >
          <i class="bi bi-chat-left-text" aria-hidden="true"></i>{{ t("portalSubscriptions.askChange") }}
        </button>
      </template>
    </PageHead>
    <div v-if="cancelled" class="alert alert-warning d-flex gap-2 align-items-start bc-alert-acts mb-4" role="status">
      <i class="bi bi-calendar-x flex-none mt-1" aria-hidden="true"></i>
      <div class="flex-grow-1 min-w-0">
        <b>{{ cancelledNotice.head }}</b>
        {{ cancelledNotice.body }}
      </div>
      <div v-if="session.can('account')" class="flex-none d-flex flex-wrap gap-2 bc-alert-act">
        <button type="button" class="btn btn-sm btn-primary" :disabled="viewing || keeping" @click="keep">
          {{ t("portalSubscriptions.keep") }}
        </button>
      </div>
    </div>
    <div class="vstack gap-4">
      <div class="row g-4">
        <div class="col-md-6">
          <div class="card" data-test="next">
            <div class="card-header">
              <div class="min-w-0">
                <h2>{{ words.nextTitle(sub) }}</h2>
              </div>
            </div>
            <div class="card-body">
              <template v-if="cancelled">
                <div class="bc-label">{{ t("portalSubscriptions.endsOn", { day: longDay(cancelled.ends_on) }) }}</div>
                <div class="h3 mb-0">{{ t("portalSubscriptions.noMore") }}</div>
                <!-- The number is kept whole, as drawn: a phone would break it at a hyphen. -->
                <p v-if="last" class="small text-body-secondary mt-2 mb-0">
                  <I18nT
                    :keypath="last.paid_on ? 'portalSubscriptions.lastPaid' : 'portalSubscriptions.lastDue'"
                    tag="span"
                    scope="global"
                  >
                    <template #month>{{ lastMonth }}</template>
                    <template #day>{{ calendarDay(last.paid_on || last.due_on) }}</template>
                    <template #number
                      ><span class="text-nowrap">{{ last.number }}</span></template
                    >
                  </I18nT>
                  {{ notSent }}
                </p>
                <p v-else-if="notSent" class="small text-body-secondary mt-2 mb-0">{{ notSent }}</p>
              </template>
              <template v-else-if="sub.next">
                <div class="bc-label">
                  {{
                    t("portalSubscriptions.nextOn", {
                      day: longDay(sub.next.on),
                      when: fromToday(sub.next.on, sub.today),
                    })
                  }}
                </div>
                <div class="bc-figure-plain">{{ amount(sub.next.total) }}</div>
                <div class="mt-3">
                  <div v-for="(l, i) in sub.next.lines" :key="`line-${i}`" class="bc-row-line">
                    <span class="text-body-secondary">{{
                      l.once ? t("portalSubscriptions.fromQuote", { line: l.description }) : l.description
                    }}</span><span class="text-end"
                      ><span class="bc-money">{{ amount(l.amount) }}</span></span
                    >
                  </div>
                  <div v-for="(x, i) in sub.next.taxes" :key="`tax-${i}`" class="bc-row-line">
                    <span class="text-body-secondary">{{ invoiceWords.taxName(x) }}</span><span class="text-end"
                      ><span class="bc-money">{{ amount(x.amount) }}</span></span
                    >
                  </div>
                </div>
                <p v-if="charges" class="small text-body-secondary mt-3 mb-0" data-test="charges">{{ charges }}</p>
              </template>
              <template v-else>
                <div class="h3 mb-0">
                  {{ sub.status === "ended" ? t("portalSubscriptions.noMore") : t("portalSubscriptions.noneForNow") }}
                </div>
                <p v-if="sub.status === 'ended' && last" class="small text-body-secondary mt-2 mb-0">
                  {{
                    t("portalSubscriptions.theLast", {
                      number: last.number,
                      month: monthAndYear(last.run_on || last.issued_on, "long"),
                    })
                  }}
                </p>
              </template>
            </div>
          </div>
        </div>
        <div v-if="autopay && (autopay.status !== 'off' || sub.status !== 'ended')" class="col-md-6">
          <AutopayCard
            :autopay="autopay"
            :sub="sub"
            :viewing="viewing"
            :turn-on="route.query.autopay === 'on'"
            :pay-pal-back="payPalBack"
            :business="business.facts?.name ?? ''"
            :manage="session.can('methods')"
            @changed="change"
          />
        </div>
      </div>
      <template v-if="session.can('quotes')">
        <WaitingQuote
          v-for="q in sub.waiting"
          :key="q.number"
          :quote="q"
          :amount="sub.amount"
          :currency="sub.currency"
        />
        <WhatsInIt v-if="sub.quote" :quote="sub.quote" />
      </template>
      <div class="card" data-test="invoices">
        <div class="card-header">
          <div class="min-w-0">
            <h2>{{ t("portalSubscriptions.invoices") }}</h2>
            <p v-if="count" class="bc-sub">{{ count }}</p>
          </div>
          <div v-if="sub.invoices.length > 0" class="bc-acts">
            <RouterLink :to="{ name: 'portal-invoices' }" class="btn btn-outline-secondary btn-sm">{{
              t("portalSubscriptions.allInvoices")
            }}</RouterLink>
          </div>
        </div>
        <div v-if="sub.invoices.length > 0" class="table-responsive">
          <table class="table table-hover align-middle mb-0 bc-rows-open">
            <thead>
              <tr>
                <th scope="col">{{ t("portalSubscriptions.invoice") }}</th>
                <th scope="col" class="d-none d-md-table-cell">{{ t("portalSubscriptions.month") }}</th>
                <th scope="col">{{ t("portalSubscriptions.paid") }}</th>
                <th scope="col" class="bc-money">{{ t("portalSubscriptions.amount") }}</th>
              </tr>
            </thead>
            <tbody>
              <tr v-for="inv in sub.invoices" :key="inv.number" @click="open(inv, $event)">
                <td>
                  <RouterLink :to="opening(inv)" class="fw-semibold text-nowrap text-reset text-decoration-none">{{
                    inv.number
                  }}</RouterLink>
                </td>
                <td class="d-none d-md-table-cell">{{ monthAndYear(inv.run_on || inv.issued_on, "long") }}</td>
                <td>
                  <template v-if="inv.paid_on">
                    <span class="text-nowrap">{{ calendarDay(inv.paid_on) }}</span>
                    <span v-if="how(inv)" class="bc-cell-sub">{{ how(inv) }}</span>
                  </template>
                  <StatusBadge v-else :status="stamped(inv.standing)">{{
                    invoiceWords.status(standing(inv))
                  }}</StatusBadge>
                </td>
                <td class="bc-money">{{ amount(inv.total) }}</td>
              </tr>
            </tbody>
          </table>
        </div>
        <div v-else class="card-body">
          <EmptyState :title="t('portalSubscriptions.noInvoices')" :level="3">
            <template v-if="sub.next">
              {{ t("portalSubscriptions.firstComes", { day: longDay(sub.next.on), every: words.everyAfter(sub) }) }}
            </template>
          </EmptyState>
        </div>
      </div>
      <div v-if="sub.cancel_ends && !cancelled && session.can('account')" class="card" data-test="cancel">
        <div class="card-body">
          <div class="d-flex flex-wrap align-items-center gap-3">
            <div class="flex-grow-1 min-w-0" style="flex-basis: 16rem">
              <div class="fw-semibold">{{ t("portalSubscriptions.cancelAny") }}</div>
              <div class="small text-body-secondary">{{ cancelAny }}</div>
            </div>
            <button
              v-if="business.portal.cancel"
              type="button"
              class="btn btn-sm btn-outline-danger"
              :disabled="viewing"
              @click="cancelling = true"
            >
              {{ t("portalSubscriptions.cancel") }}
            </button>
          </div>
          <PortalTurnedOff v-if="!business.portal.cancel" what="cancel" class="mt-2" />
        </div>
      </div>
    </div>
    <template v-if="!viewing && session.can('account')">
      <CancelModal
        v-if="sub.cancel_ends && !cancelled && business.portal.cancel"
        v-model:open="cancelling"
        :sub="sub"
        :autopay="autopay"
        :business="businessName"
        :paid="paid"
        @done="(one) => shown(one, t('portalSubscriptions.cancelled'))"
      />
      <ChangeModal
        v-if="!cancelled && (sub.status === 'active' || sub.status === 'paused')"
        v-model:open="changing"
        :sub="sub"
        :business="businessName"
        @done="changeSent"
      />
    </template>
  </template>
</template>
