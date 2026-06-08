<!-- SPDX-License-Identifier: Apache-2.0 -->
<script setup lang="ts">
import { onMounted } from "vue";
import { useI18n } from "vue-i18n";

import { useLoad } from "@/composables/useLoad";
import type { OpenedQuote } from "@/features/links/api";
import { getQuote, quotePDFShown } from "@/features/portal-quotes/api";
import type { MadeBy } from "@/features/portal-subscriptions/api";
import { dayAndYear, longDay, monthDay } from "@/utils/dates";
import { money } from "@/utils/money";

// What's in it, on the page of a subscription a quote's approval made, as the drawing's Turning autopay on has it: the
// quote's lines, each with what it comes to, a month for one billed every month, and under it when the subscription
// bills it, as the quote's own page says it ("Billed with the first invoice, Jan 1", "Monthly, from Jan 1, 2027");
// then which quote it was, who approved it and when, with the quote's PDF beside the heading. The quote is read as its
// page in the portal reads it; one that cannot be read leaves the card out, as the subscription is what the page is
// about.
const props = defineProps<{ quote: MadeBy }>();
const { t, locale } = useI18n();

const read = useLoad(() => getQuote(props.quote.number));
onMounted(read.load);

type Line = OpenedQuote["lines"][number];

const amount = (q: OpenedQuote, l: Line): string => {
  const said = money(l.amount, q.currency, locale.value);
  return l.monthly ? t("portalSubscriptions.aMonth", { amount: said }) : said;
};

// note is when the subscription bills a line: the monthly lines from the first run billing them, and a one-time part
// billed with the subscription on the run billing it, the first of one the quote made; none while the day is not known.
function note(q: OpenedQuote, l: Line): string {
  const b = q.billed_from;
  if (l.monthly) {
    return b.monthly ? t("quotes.sheet.monthlyFrom", { date: dayAndYear(b.monthly) }) : "";
  }
  return b.once && q.one_time_as === "subscription"
    ? t(q.subscription?.made ? "quotes.sheet.billedFirst" : "quotes.sheet.billedNext", { date: monthDay(b.once) })
    : "";
}

const from = (): string =>
  props.quote.approved_on
    ? t("portalSubscriptions.fromQuoteBy", {
        number: props.quote.number,
        name: props.quote.approved_by,
        day: longDay(props.quote.approved_on),
      })
    : t("portalSubscriptions.fromQuoteNumber", { number: props.quote.number });
</script>

<template>
  <div v-if="read.data.value" class="card" data-test="whats-in">
    <div class="card-header">
      <div class="min-w-0">
        <h2>{{ t("portalSubscriptions.whatsIn") }}</h2>
      </div>
      <div class="bc-acts">
        <a
          :href="quotePDFShown(quote.number)"
          target="_blank"
          rel="noopener"
          class="btn btn-sm btn-outline-secondary d-inline-flex align-items-center gap-2"
          ><i class="bi bi-file-earmark-pdf" aria-hidden="true"></i>{{ t("portalSubscriptions.quotePDF")
          }}<span class="visually-hidden">{{ " " + quote.number }}</span></a
        >
      </div>
    </div>
    <div class="card-body">
      <div v-for="(l, i) in read.data.value.lines" :key="i" class="bc-row-line">
        <span class="text-body-secondary"
          >{{ l.description
          }}<span v-if="note(read.data.value, l)" class="d-block small">{{ note(read.data.value, l) }}</span></span
        ><span class="text-end"
          ><span class="bc-money">{{ amount(read.data.value, l) }}</span></span
        >
      </div>
      <p class="small text-body-secondary mt-2 mb-0">{{ from() }}</p>
    </div>
  </div>
</template>
