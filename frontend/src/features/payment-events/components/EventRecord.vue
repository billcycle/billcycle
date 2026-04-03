<!-- SPDX-License-Identifier: Apache-2.0 -->
<script setup lang="ts">
import { computed } from "vue";
import { useI18n } from "vue-i18n";
import { RouterLink } from "vue-router";

import BaseChip from "@/components/BaseChip.vue";
import type { EventRecord, Try } from "@/features/payment-events/api";
import { useEventWords } from "@/features/payment-events/composables/useEventWords";
import { useAdminSessionStore } from "@/stores/adminSession";
import { dayAndTime, shortDay, timeOfDay } from "@/utils/dates";
import { startSentence } from "@/utils/words";

// A payment event as its panel shows it, as the drawing has it. One that ran out of tries, which nobody has dealt with,
// opens with what can be done about it: Replay, once what made it fail is put right, and Mark as handled, for one dealt
// with some other way, each for a role that may (replay and handle, which the page answers while busy); and Open in
// Stripe, its page in the provider's dashboard, when it has one. Then why its last try failed, and the facts: what it
// means, where it came from, the payment or the invoices it is about, whose it is, when it came, its tries, who
// replayed it or dealt with it, and the provider's ID for it.
//
// What happened is the event's story, newest first: what waits, each try, and how it came. A first try made as it
// arrived, as the worker makes one, shares its line, as the drawing has it. Of tries that failed the same way, the
// newest says why, at the top, and those before it only that they failed, as the drawing has it; and the last of an
// event out of tries says there are no more. Under it is the event as the provider sent it, laid out.
const props = defineProps<{ record: EventRecord; busy?: boolean }>();
const emit = defineEmits<{ replay: []; handle: [] }>();
const { t } = useI18n();
const words = useEventWords();
const session = useAdminSessionStore();

const when = (iso: string): string => startSentence(dayAndTime(iso));
const canAct = computed(() => props.record.replayable && session.can("records.resend"));
const provider = computed(() => words.provider(props.record.provider));
const named = computed(() => words.named(props.record.provider));

// The payment it is about, as the drawing writes it: its number, a link as any record's is, then the money and how it
// was paid, as far as they are known. The customer's name is the bold link the drawing gives a customer.
const paymentLine = computed(() => [words.money(props.record), words.how(props.record)].filter(Boolean).join(" · "));

// "3, the last at 1:32 PM", or on the day it was when that was not today.
const triesLine = computed(() => {
  const tries = props.record.tries;
  const last = tries[tries.length - 1];
  if (!last) {
    return "";
  }
  const today = new Date().toDateString() === new Date(last.tried_at).toDateString();
  const n = tries.length;
  return today
    ? t("paymentEvents.panel.triesAt", { n, time: timeOfDay(last.tried_at) }, n)
    : t("paymentEvents.panel.triesOn", { n, day: shortDay(last.tried_at), time: timeOfDay(last.tried_at) }, n);
});

const by = (who: string, at: string): string => t("paymentEvents.panel.by", { who, when: dayAndTime(at) });

// A try's name: "Second try", and past the drawing's three, "Try 4".
const ORDINALS = ["first", "second", "third"];
const nth = (i: number): string =>
  i < ORDINALS.length ? t(`paymentEvents.happened.${ORDINALS[i]}`) : t("paymentEvents.happened.nth", { n: i + 1 });

// A first try made within a minute of the event's arrival, by the worker, is told on the arrival's line.
const SAME_MOMENT = 60_000;

interface Line {
  at: string;
  says: string;
  tone: "" | "ok" | "warn" | "danger" | "accent";
}

// said is what came of try i, the next try, if there is one, being after.
function said(i: number, after: Try | undefined): Pick<Line, "says" | "tone"> {
  const one = props.record.tries[i]!;
  const h = (key: string, more: Record<string, unknown> = {}): string => t(`paymentEvents.happened.${key}`, more);
  if (one.tried_by) {
    switch (one.outcome) {
      case "processed":
        return { says: h("replayProcessed", { who: one.tried_by }), tone: "ok" };
      case "ignored":
        return { says: h("replayIgnored", { who: one.tried_by }), tone: "" };
      default:
        return { says: h("replayFailed", { who: one.tried_by, problem: one.problem }), tone: "danger" };
    }
  }
  switch (one.outcome) {
    case "processed":
      return { says: h("processed", { try: nth(i) }), tone: "ok" };
    case "ignored":
      return { says: h("ignored", { try: nth(i) }), tone: "" };
    default:
      // The next try failed the same way, and its line, above this one, says why.
      if (after?.outcome === "failed" && after.problem === one.problem) {
        return { says: h(i === 0 ? "failedTold" : "failedAgain", { try: nth(i) }), tone: "warn" };
      }
      return { says: h("failed", { try: nth(i), problem: one.problem }), tone: "warn" };
  }
}

const lines = computed<Line[]>(() => {
  const r = props.record;
  const out: Line[] = [];
  const came = r.caught_up
    ? t("paymentEvents.happened.found", { provider: named.value })
    : t("paymentEvents.happened.received", { provider: named.value });
  const first = r.tries[0];
  const together =
    first !== undefined &&
    !first.tried_by &&
    new Date(first.tried_at).getTime() - new Date(r.received_at).getTime() < SAME_MOMENT;
  out.push({ at: r.received_at, says: came, tone: "" });
  r.tries.forEach((_, i) => {
    const line = said(i, r.tries[i + 1]);
    if (i === 0 && together) {
      out[0] = { at: r.received_at, says: `${came} ${startSentence(line.says)}`, tone: line.tone };
    } else {
      out.push({ at: r.tries[i]!.tried_at, ...line });
    }
  });
  // The last line of an event out of tries says there are no more, in red, until somebody deals with it.
  if (r.status === "failed" && !r.handled_at && r.tries.length > 0) {
    const last = out[out.length - 1]!;
    out[out.length - 1] = { ...last, says: `${last.says} ${t("paymentEvents.happened.noMore")}`, tone: "danger" };
  }
  if (r.status === "pending") {
    out.push(
      r.tries.length === 0
        ? { at: r.next_attempt_at ?? r.received_at, says: t("paymentEvents.happened.waiting"), tone: "accent" }
        : { at: r.next_attempt_at ?? r.received_at, says: t("paymentEvents.happened.next"), tone: "accent" },
    );
  }
  if (r.handled_at) {
    out.push({ at: r.handled_at, says: t("paymentEvents.happened.marked", { who: r.handled_by }), tone: "" });
  }
  return out.reverse();
});

// The event as the provider sent it, laid out; as it came when it is not JSON.
const payload = computed(() => {
  try {
    return JSON.stringify(JSON.parse(props.record.payload), null, 2);
  } catch {
    return props.record.payload;
  }
});
</script>

<template>
  <div v-if="canAct || record.dashboard_url" class="d-flex flex-wrap gap-2 mb-4">
    <template v-if="canAct">
      <button
        type="button"
        class="btn btn-primary btn-sm d-inline-flex align-items-center gap-2"
        :disabled="busy"
        @click="emit('replay')"
      >
        <i class="bi bi-arrow-clockwise" aria-hidden="true"></i>{{ t("paymentEvents.replay") }}
      </button>
      <button type="button" class="btn btn-outline-secondary btn-sm" :disabled="busy" @click="emit('handle')">
        {{ t("paymentEvents.panel.markHandled") }}
      </button>
    </template>
    <a
      v-if="record.dashboard_url"
      :href="record.dashboard_url"
      target="_blank"
      rel="noopener"
      class="btn btn-outline-secondary btn-sm d-inline-flex align-items-center gap-2"
    >
      <i class="bi bi-box-arrow-up-right" aria-hidden="true"></i>{{ t("paymentEvents.panel.openIn", { provider }) }}
    </a>
  </div>
  <div
    v-if="record.status === 'failed' && record.last_error"
    class="alert alert-danger d-flex gap-2 align-items-start mb-3"
    role="note"
  >
    <i class="bi bi-exclamation-octagon-fill flex-none mt-1" aria-hidden="true"></i>
    <div class="flex-grow-1 min-w-0">{{ record.last_error }}</div>
  </div>
  <dl class="bc-dl">
    <template v-if="words.says(record)">
      <dt>{{ t("paymentEvents.panel.what") }}</dt>
      <dd>
        {{ words.says(record) }}
        <span v-if="record.status === 'ignored'" class="d-block small text-body-secondary">{{
          startSentence(t("paymentEvents.notUsed"))
        }}</span>
      </dd>
    </template>
    <dt>{{ t("paymentEvents.panel.from") }}</dt>
    <dd>
      <BaseChip :icon="words.icon(record.provider)">{{ provider }}</BaseChip>
    </dd>
    <template v-if="record.payment">
      <dt>{{ t("paymentEvents.panel.payment") }}</dt>
      <dd>
        <RouterLink :to="{ name: 'admin-payment', params: { number: record.payment.number } }">{{
          record.payment.number
        }}</RouterLink><template v-if="paymentLine"> · {{ paymentLine }}</template>
      </dd>
    </template>
    <template v-else-if="record.invoices.length > 0">
      <dt>{{ t("paymentEvents.panel.invoices") }}</dt>
      <dd>
        <template v-for="(number, i) in record.invoices" :key="number"
          ><template v-if="i > 0">, </template
          ><RouterLink :to="{ name: 'admin-invoice', params: { number } }">{{ number }}</RouterLink></template
        ><template v-if="paymentLine"> · {{ paymentLine }}</template>
      </dd>
    </template>
    <template v-if="record.customer">
      <dt>{{ t("paymentEvents.panel.customer") }}</dt>
      <dd>
        <RouterLink
          :to="{ name: 'admin-customer', params: { slug: record.customer.slug } }"
          class="fw-semibold link-body-emphasis"
          >{{ record.customer.name }}</RouterLink
        >
      </dd>
    </template>
    <dt>{{ t("paymentEvents.panel.received") }}</dt>
    <dd>
      {{ when(record.received_at) }}
      <span v-if="record.caught_up" class="d-block small text-body-secondary">{{
        t("paymentEvents.panel.caughtUp")
      }}</span>
    </dd>
    <template v-if="triesLine">
      <dt>{{ t("paymentEvents.panel.tries") }}</dt>
      <dd>{{ triesLine }}</dd>
    </template>
    <template v-if="record.status === 'pending' && record.next_attempt_at">
      <dt>{{ t("paymentEvents.panel.nextTry") }}</dt>
      <dd>{{ when(record.next_attempt_at) }}</dd>
    </template>
    <template v-if="record.replayed_at">
      <dt>{{ t("paymentEvents.panel.replayed") }}</dt>
      <dd>{{ by(record.replayed_by, record.replayed_at) }}</dd>
    </template>
    <template v-if="record.handled_at">
      <dt>{{ t("paymentEvents.panel.handled") }}</dt>
      <dd>{{ by(record.handled_by, record.handled_at) }}</dd>
    </template>
    <dt>{{ t("paymentEvents.panel.event") }}</dt>
    <dd class="bc-mono text-break">{{ record.event }}</dd>
  </dl>
  <h3 class="h6 fw-semibold mt-4 mb-3">{{ t("paymentEvents.panel.happened") }}</h3>
  <ul class="bc-tl">
    <li v-for="(line, i) in lines" :key="i" :class="line.tone">
      {{ line.says }}
      <span class="when">{{ when(line.at) }}</span>
    </li>
  </ul>
  <h3 class="h6 fw-semibold mt-4 mb-2">{{ t("paymentEvents.panel.sentIt", { provider: named }) }}</h3>
  <pre class="bc-mono bg-body-tertiary border rounded p-3 mb-0 overflow-auto">{{ payload }}</pre>
</template>
