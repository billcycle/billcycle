<!-- SPDX-License-Identifier: Apache-2.0 -->
<script setup lang="ts">
import { computed } from "vue";

import { useDocumentLanguage } from "@/composables/useDocumentLanguage";
import { useCustomerWords } from "@/features/customers/composables/useCustomerWords";
import PoweredBy from "@/components/PoweredBy.vue";
import type { Billed, Business } from "@/features/invoices/api";
import SheetLogo from "@/features/invoices/components/SheetLogo.vue";
import { useInvoiceWords } from "@/features/invoices/composables/useInvoiceWords";
import { fieldWords, printed } from "@/features/invoices/sheet";
import { useQuoteWords } from "@/features/quotes/composables/useQuoteWords";
import type { SheetBilled, SheetQuote, SheetQuoteLine } from "@/features/quotes/sheet";
import { useTaxWords } from "@/features/taxes/composables/useTaxWords";
import { useBusinessStore } from "@/stores/business";
import type { SentField } from "@/utils/customFields";
import { dayAndYear, longDay, monthDay } from "@/utils/dates";
import { sentences } from "@/utils/lists";

// A quote drawn as the customer reads it, as the drawing's sheet, in the invoice sheet's frame: who it is from, under
// the logo it was sent with, with the quote's number, the day it is dated and the last day it is valid; who it is
// prepared for, by their contact, town and email, and what it is for; its lines, those billed once first and those
// billed every month after them, each under a heading when there are both, and once the quote is approved, under each,
// when the subscription bills it (billed); the totals of what is billed once, with a line for each tax on what it is
// charged on, and under them what is billed every month, before tax, and the deposit approving it invoices, set as an
// invoice's balance due is, as it is what is asked for first; the quote's note, under the totals as the PDF prints it;
// whom to ask, after the day a quote that ran out was valid until, or one was declined, with where to ask for a new
// one, as the drawing's expired and declined quotes and the PDF have it, or who approved one and on what day, as the
// drawing's approved quote has it; and at the foot, the business, the number and the page, and once the business's own
// logo heads it, Powered by BillCycle. One waiting on its customer, and one being written, which the preview shows as
// it will be sent, says how to answer it, by the link in the email or in their account at the address customers sign in
// at, and what approving it sets going first.
//
// What a line billed every month comes to is for a month ("$150.00/mo"), as its rate is. Its tax is worked out on each
// invoice its subscription makes, so the quote leaves it out of the totals; the rate column, which shows when Settings ›
// Taxes puts each line's rate on documents (showRates), says what it is taxed at all the same. A quote sent is stamped
// beside the parties with where it stands, in the kit's stamps; a draft is not, as it is not the customer's yet, and nor
// is the sheet on staff's own page of a quote (unstamped), whose heading already says it.
//
// The business's own fields that a customer is shown print as the PDF prints them: the quote's in the facts after the
// last day it is valid, and the customer's under Prepared for, a line each. One kept for staff alone is not printed.
const props = withDefaults(
  defineProps<{
    quote: SheetQuote;
    business: Business;
    customer: Billed;
    // The language the document is written in: as a sent one was, or a draft's customer's.
    language: string;
    showRates: boolean;
    unstamped?: boolean;
    billed?: SheetBilled | null;
    // What the quote holds in the business's own fields on quotes, and the customer in theirs, as a sent one kept them
    // or a draft would.
    fields?: SentField[];
    customerFields?: SentField[];
  }>(),
  { unstamped: false, billed: null, fields: () => [], customerFields: () => [] },
);
// The sheet speaks the document's language, whatever the page around it does.
const speech = useDocumentLanguage(() => ({ language: props.language, country: props.customer.country }));
const { t, locale } = speech;
const words = useInvoiceWords(speech);
const quoteWords = useQuoteWords(speech);
const customerWords = useCustomerWords(speech);
const tax = useTaxWords(speech);

const q = computed(() => props.quote);

// The note under a line of a quote approved (billed), on when the subscription bills it, as the drawing has it:
// "Monthly, from Jan 1, 2027" under a line billed every month, and under one billed once with the subscription,
// "Billed with the first invoice, Jan 1", or the next; none while the day is not known.
function billedNote(l: SheetQuoteLine): string {
  const b = props.billed;
  if (!b) {
    return "";
  }
  if (l.monthly) {
    return b.monthly ? t("quotes.sheet.monthlyFrom", { date: dayAndYear(b.monthly, locale.value) }) : "";
  }
  return b.once && q.value.one_time_as === "subscription"
    ? t(b.first ? "quotes.sheet.billedFirst" : "quotes.sheet.billedNext", { date: monthDay(b.once, locale.value) })
    : "";
}
const amount = (minor: number): string => words.amount(minor, q.value.currency);
const day = (d: string): string => words.day(d, props.business.date_format);

const facts = computed(() => [
  { label: t("quotes.sheet.number"), value: q.value.number },
  { label: t("quotes.sheet.date"), value: day(q.value.issued_on) },
  { label: t("quotes.sheet.validUntil"), value: day(q.value.valid_until) },
  ...printed(props.fields).map((f) => ({ label: f.name, value: fieldWords(f, day, locale.value) })),
]);

// Who it is prepared for, a line at a time: their contact, their town and state, their email, their Tax ID when they
// account for the tax themselves, and their own fields.
const preparedFor = computed(() =>
  [
    props.customer.contact,
    customerWords.place(props.customer),
    props.customer.email,
    words.customerNumber(props.customer.tax_id, q.value.taxes),
    ...printed(props.customerFields).map((f) =>
      t("customFields.line", { name: f.name, value: fieldWords(f, day, locale.value) }),
    ),
  ].filter(Boolean),
);

// The lines in their groups: those billed once, then those billed every month. The groups are headed only when the
// quote has both kinds.
const groups = computed(() => {
  const once = q.value.lines.filter((l) => !l.monthly);
  const monthly = q.value.lines.filter((l) => l.monthly);
  if (monthly.length === 0) {
    return [{ head: "", lines: once }];
  }
  return [
    ...(once.length > 0 ? [{ head: t("quotes.sheet.once"), lines: once }] : []),
    { head: t("quotes.sheet.monthly"), lines: monthly },
  ];
});

// The rate beside a taxable line: every tax the quote charges, together. A line that is not taxable, or a quote that
// charges none, shows a dash.
const lineRate = computed(() => (q.value.taxes.length > 0 ? words.rate(q.value.taxes) : ""));
const taxCell = (l: SheetQuoteLine): string =>
  l.kind === "item" && l.taxable && lineRate.value ? lineRate.value : t("invoices.nothing");
// A month's worth, for a line billed every month.
const forMonth = (l: SheetQuoteLine, minor: number): string =>
  l.monthly ? t("quotes.sheet.perMonth", { amount: amount(minor) }) : amount(minor);
// What a discount takes off, beside it in the rate column: "10%" for a percent; an amount says it in the amount alone.
const rateCell = (l: SheetQuoteLine): string =>
  l.kind === "discount"
    ? l.discount_percent > 0
      ? tax.percent(String(l.discount_percent / 1000))
      : ""
    : forMonth(l, l.unit_price);

// A tax on nothing (no line billed once was taxable) is not printed.
const taxes = computed(() => q.value.taxes.filter((x) => x.base !== 0));
const reverse = computed(() => words.reverseNote(taxes.value));
const columns = computed(() => (props.showRates ? 5 : 4));

// The stamp, for a quote sent unless the page says it already.
const stamp = computed(() =>
  q.value.status === "draft" || props.unstamped
    ? null
    : { status: quoteWords.stamp(q.value.status), word: quoteWords.status(q.value.status) },
);

const seller = computed(() => props.business.name);
const store = useBusinessStore();
const questions = computed(() => [props.business.email, props.business.phone].filter(Boolean).join(" · "));
// How a quote waiting can be answered, as Settings › Customer portal has it now: with the link in its email, in the
// customer's account, or else by writing to the business.
const answering = computed(() => {
  const site = store.portal.approve ? (store.facts?.site ?? "") : "";
  if (store.portal.approve_from_link) {
    return site ? t("quotes.sheet.approvingHow", { site }) : t("quotes.sheet.approvingLink");
  }
  if (site) {
    return t("quotes.sheet.approvingAccount", { site });
  }
  return props.business.email ? t("quotes.sheet.approvingAsk", { email: props.business.email }) : "";
});
// A quote waiting: "Approve or decline online with the link in your email, or in your account at billing.fjord.example.
// Approving starts the work and sends the deposit invoice."
const approving = computed(() => {
  const x = q.value;
  if (x.status !== "pending" && x.status !== "draft") {
    return "";
  }
  const starts =
    x.one_time_as === "deposit" && x.deposit > 0
      ? t("quotes.sheet.startsDeposit")
      : x.one_time_as === "invoice" && x.total > 0
        ? t("quotes.sheet.startsInvoice")
        : t("quotes.sheet.starts");
  return sentences([answering.value, starts]);
});
// A quote that ran out, or was declined: "On December 3, 2026. Ask at billing@fjord.example for a new quote."
const asked = (day: string): string => {
  const email = props.business.email;
  return email
    ? t("quotes.sheet.expiredAsk", { day: longDay(day, locale.value), email })
    : t("quotes.sheet.expiredOn", { day: longDay(day, locale.value) });
};
const declined = computed(() => {
  const d = q.value.decision;
  return q.value.status === "declined" && d ? asked(d.given_on) : "";
});
const approved = computed(() => {
  const d = q.value.decision;
  return q.value.status === "approved" && d
    ? t("quotes.sheet.approvedBy", { by: d.by, day: longDay(d.given_on, locale.value) })
    : "";
});
const ranOut = computed(() => (q.value.status === "expired" ? asked(q.value.valid_until) : ""));
</script>

<template>
  <article class="bc-sheet" :lang="locale" :aria-label="`${t('quotes.sheet.word')} ${q.number}`">
    <div class="bc-sheet-top">
      <div class="bc-sheet-from">
        <SheetLogo :logo="business.logo" :name="seller" />
        <p v-if="seller" class="bc-sheet-seller">{{ seller }}</p>
        <p v-if="business.legal_name && business.legal_name !== seller">{{ business.legal_name }}</p>
        <p v-if="business.address">{{ business.address }}</p>
        <p v-for="line in words.taxNumbers(business.tax_number, taxes)" :key="line">{{ line }}</p>
        <p v-if="business.email">{{ business.email }}</p>
      </div>
      <div class="bc-sheet-heading">
        <div class="bc-sheet-word">{{ t("quotes.sheet.word") }}</div>
        <dl class="bc-sheet-facts">
          <template v-for="(fact, i) in facts" :key="i">
            <dt>{{ fact.label }}</dt>
            <dd>{{ fact.value }}</dd>
          </template>
        </dl>
      </div>
    </div>
    <div class="bc-sheet-parties">
      <div>
        <p class="bc-sheet-label">{{ t("quotes.sheet.preparedFor") }}</p>
        <p class="bc-sheet-party">
          <b>{{ customer.name }}</b><template v-for="(line, i) in preparedFor" :key="i">{{ "\n" + line }}</template>
        </p>
      </div>
      <div v-if="q.title">
        <p class="bc-sheet-label">{{ t("invoices.sheet.for") }}</p>
        <p class="bc-sheet-party">{{ q.title }}</p>
      </div>
      <div v-if="stamp" class="bc-sheet-stamp">
        <span class="bc-stamp" :data-status="stamp.status">{{ stamp.word }}</span>
      </div>
    </div>
    <div class="bc-sheet-scroll">
      <table class="bc-lines">
        <thead>
          <tr>
            <th>{{ t("invoices.sheet.description") }}</th>
            <th class="r">{{ t("invoices.sheet.qty") }}</th>
            <th class="r rate">{{ t("invoices.sheet.rate") }}</th>
            <th v-if="showRates" class="r tax">{{ t("invoices.sheet.tax") }}</th>
            <th class="r">{{ t("invoices.sheet.amount") }}</th>
          </tr>
        </thead>
        <tbody>
          <template v-for="group in groups" :key="group.head">
            <tr v-if="group.head" class="group">
              <td :colspan="columns">{{ group.head }}</td>
            </tr>
            <tr v-for="(l, i) in group.lines" :key="`${group.head}${i}`">
              <td>
                {{ l.description }}<span v-if="l.details" class="desc">{{ l.details }}</span
                ><span v-if="billedNote(l)" class="desc">{{ billedNote(l) }}</span>
              </td>
              <td class="r">{{ l.kind === "item" ? words.quantity(l.quantity) : "" }}</td>
              <td class="r rate">{{ rateCell(l) }}</td>
              <td v-if="showRates" class="r tax">{{ taxCell(l) }}</td>
              <td class="r">{{ forMonth(l, l.amount) }}</td>
            </tr>
          </template>
        </tbody>
      </table>
    </div>
    <dl class="bc-totals">
      <dt>{{ t("invoices.sheet.subtotal") }}</dt>
      <dd>{{ amount(q.subtotal) }}</dd>
      <template v-for="(x, i) in taxes" :key="i">
        <dt>{{ t("invoices.sheet.taxOn", { tax: words.taxName(x), base: amount(x.base) }) }}</dt>
        <dd>{{ amount(x.amount) }}</dd>
      </template>
      <dt class="total">{{ t("quotes.sheet.total") }}</dt>
      <dd class="total">{{ amount(q.total) }}</dd>
      <template v-if="q.monthly_total > 0">
        <dt>{{ t("quotes.sheet.thenMonthly") }}</dt>
        <dd>{{ amount(q.monthly_total) }}</dd>
      </template>
      <template v-if="q.deposit > 0">
        <dt class="due">{{ t("quotes.sheet.deposit", { percent: q.deposit_percent }) }}</dt>
        <dd class="due">{{ amount(q.deposit) }}</dd>
      </template>
    </dl>
    <p v-if="q.note" class="bc-sheet-message">{{ q.note }}</p>
    <div v-if="questions || reverse || approving || ranOut || declined || approved" class="bc-sheet-notes">
      <div v-if="reverse">
        <b>{{ t("invoices.sheet.reverse") }}</b>{{ reverse }}
      </div>
      <div v-if="approving">
        <b>{{ t("quotes.sheet.approving") }}</b>{{ approving }}
      </div>
      <div v-if="ranOut">
        <b>{{ t("quotes.sheet.expired") }}</b>{{ ranOut }}
      </div>
      <div v-if="declined">
        <b>{{ t("quotes.sheet.declined") }}</b>{{ declined }}
      </div>
      <div v-if="approved">
        <b>{{ t("quotes.sheet.approved") }}</b>{{ approved }}
      </div>
      <div v-if="questions">
        <b>{{ t("invoices.sheet.questions") }}</b>{{ questions }}
      </div>
    </div>
    <div class="bc-sheet-foot">
      <span>{{
        seller
          ? t("quotes.sheet.foot", { seller, number: q.number, page: 1, pages: 1 })
          : t("quotes.sheet.footNoName", { number: q.number, page: 1, pages: 1 })
      }}</span>
      <PoweredBy v-if="business.logo" />
    </div>
  </article>
</template>
