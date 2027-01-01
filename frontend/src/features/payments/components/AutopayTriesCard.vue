<!-- SPDX-License-Identifier: Apache-2.0 -->
<script setup lang="ts">
import { computed } from "vue";
import { useI18n } from "vue-i18n";
import { RouterLink } from "vue-router";

import type { AutopayTry, InvoiceAutopay } from "@/features/payments/api";
import { usePaymentWords } from "@/features/payments/composables/usePaymentWords";
import { useTriesWords } from "@/features/payments/composables/useTriesWords";
import { expiry, wayOf } from "@/features/portal-pay/saved";
import { useAdminSessionStore } from "@/stores/adminSession";
import { calendarDay, dayAndTime } from "@/utils/dates";
import { startSentence } from "@/utils/words";

// Autopay's tries at an invoice it could not charge, as the drawing's card has them on the invoice's page (Autopay) and
// on its subscription's (Tries for the invoice): under the title, the card or bank account autopay charges now, which
// the next try charges, with its expiry, or, while there is none, the one the last try charged; then the next try,
// while autopay is retrying it, and each try made, the latest first, with what the bank said of it.
//
// Under them, on the invoice's page, what becomes of the invoice after the last try, as Settings › Autopay & retries
// says now, with Change this for a role that may change it; on the subscription's, the try after the next, when the
// next is not the last, and the same words about what comes after it. One autopay stopped trying before its next, as
// autopay turned off or paused does, says so, and offers nothing.
//
// Try now makes the next try at once, for a role that may charge, while autopay is retrying the invoice; Ask for a new
// card emails the customer for another, for a role that may turn autopay on, while the invoice is one autopay was
// declined at, or, after a try the bank wanted them to approve, asks them to pay the invoice from its link. The page
// owns both (useAutopayActions), as its notice offers Try now too: the card says which is busy, and the last one's
// error.
const props = withDefaults(
  defineProps<{
    autopay: InvoiceAutopay;
    variant?: "invoice" | "subscription";
    // then is the day of the try after the next, "" when the next is the last: the subscription's page says it.
    then?: string;
    tryBusy?: boolean;
    askBusy?: boolean;
    error?: string;
  }>(),
  { variant: "invoice", then: "", tryBusy: false, askBusy: false, error: "" },
);
const emit = defineEmits<{ try: []; ask: [] }>();
const { t } = useI18n();
const session = useAdminSessionStore();
const payWords = usePaymentWords();
const words = useTriesWords();

const a = computed(() => props.autopay);
const title = computed(() =>
  props.variant === "subscription" ? t("autopayTries.triesFor", { invoice: a.value.invoice }) : t("autopayTries.title"),
);

// The card or bank account under the title: the one autopay charges now, with its expiry, or the one the last try
// charged, which autopay paused after it no longer names.
const methodLine = computed(() => {
  const m = a.value.method;
  if (m) {
    const date = expiry(m);
    const method = payWords.how(wayOf(m));
    return date ? t("autopayTries.methodLine", { method, date }) : method;
  }
  const last = a.value.tries.at(-1);
  return last
    ? payWords.how({ method: last.method, reference: "", card: last.card, bank: last.bank, last4: last.last4 })
    : "";
});

// The next try's number: the one after the last made.
const nextTry = computed(() => (a.value.tries.at(-1)?.attempt ?? 0) + 1);
const latestFirst = computed(() => [...a.value.tries].reverse());
const tone = (tr: AutopayTry): string =>
  tr.status === "failed" ? "danger" : tr.status === "succeeded" ? "ok" : "accent";

const retrying = computed(() => a.value.state === "retrying");
// What comes after the tries: what the last one leaves, while there are tries to come; that autopay stopped.
const note = computed(() => {
  if (a.value.state === "stopped") {
    return t("autopayTries.stoppedNote");
  }
  if (!retrying.value) {
    return "";
  }
  if (props.variant === "invoice") {
    return words.after(a.value);
  }
  const after = words.afterThat(a.value);
  if (!props.then) {
    return after;
  }
  // The tries still to come after the one on props.then.
  const more = a.value.of - nextTry.value - 1;
  const then = calendarDay(props.then);
  const said = more > 0 ? t("autopayTries.thenMore", { then, n: more }, more) : t("autopayTries.thenLast", { then });
  return `${said} ${after}`;
});
const changeThis = computed(() => props.variant === "invoice" && retrying.value && session.can("settings.payments"));

const mayTry = computed(() => retrying.value && session.can("payments.charge"));
const mayAsk = computed(
  () => ["retrying", "kept_due", "uncollectible"].includes(a.value.state) && session.can("autopay.turn_on"),
);
</script>

<template>
  <div class="card" data-test="autopay-card">
    <div class="card-header">
      <div class="min-w-0">
        <h2>{{ title }}</h2>
        <p v-if="methodLine" class="bc-sub">{{ methodLine }}</p>
      </div>
    </div>
    <div class="card-body">
      <ul class="bc-tl">
        <li v-if="a.next" class="accent">
          {{ t("autopayTries.next", { n: nextTry, of: a.of }) }}<span class="when">{{ calendarDay(a.next) }}</span>
        </li>
        <li v-for="tr in latestFirst" :key="tr.attempt" :class="tone(tr)">
          {{ t("autopayTries.tried", { n: tr.attempt, of: a.of, result: words.result(tr) })
          }}<span class="when">{{ startSentence(dayAndTime(tr.at)) }}</span>
        </li>
      </ul>
      <p v-if="note" class="small text-body-secondary mt-3" :class="{ 'mb-0': !mayTry && !mayAsk && !error }">
        {{ note }}
        <RouterLink v-if="changeThis" :to="{ name: 'admin-settings-autopay' }">{{
          t("autopayTries.changeThis")
        }}</RouterLink>
      </p>
      <div v-if="mayTry || mayAsk" class="d-flex flex-wrap gap-2" :class="{ 'mt-3': !note }">
        <button v-if="mayTry" type="button" class="btn btn-primary btn-sm" :disabled="tryBusy" @click="emit('try')">
          {{ t("autopayTries.tryNow") }}
        </button>
        <button
          v-if="mayAsk"
          type="button"
          class="btn btn-outline-secondary btn-sm d-inline-flex align-items-center gap-2"
          :disabled="askBusy"
          @click="emit('ask')"
        >
          <i class="bi bi-envelope" aria-hidden="true"></i>{{ words.askFor(words.failed(a)) }}
        </button>
      </div>
      <div v-if="error" class="text-danger small mt-2" role="alert">{{ error }}</div>
    </div>
  </div>
</template>
