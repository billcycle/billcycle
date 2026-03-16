<!-- SPDX-License-Identifier: Apache-2.0 -->
<script setup lang="ts">
import { computed, watch } from "vue";
import { I18nT, useI18n } from "vue-i18n";
import { RouterLink, useRoute, useRouter } from "vue-router";

import { isRefusal } from "@/api/http";
import PageHead from "@/components/PageHead.vue";
import StatusBadge from "@/components/StatusBadge.vue";
import { useLoad } from "@/composables/useLoad";
import { useOpened } from "@/composables/useOpened";
import { usePageTitle } from "@/composables/usePageTitle";
import { getPayment, receiptPDF, type ReceiptEmail, type TrailEntry } from "@/features/payments/api";
import MethodLine from "@/features/payments/components/MethodLine.vue";
import { usePaymentWords } from "@/features/payments/composables/usePaymentWords";
import { receipted } from "@/features/payments/receipt";
import { useBusinessStore } from "@/stores/business";
import { dayAndTime, dayAndYear, longDay } from "@/utils/dates";
import { startSentence } from "@/utils/words";

// One payment, at /payments/{number}, as the drawing's: its number and where it stands, who it came from, the day and
// how it came. On the left the money (how it came, the figure, what went to invoices, the fees and what the business
// keeps), what it paid (each invoice and how much went to it, each a link to the invoice), and refunds; on the right
// its details and its trail, the latest first. On a phone the cards stack, the money first.
//
// A payment recorded by hand has no fees, and is given back outside BillCycle, which the Refunds card says. Its receipt,
// which shares its number, opens as a PDF from the head's Receipt and from its number in the details, once its money
// has come in. The details say where the receipt was emailed, as the drawing says it ("emailed to … and 2 others"), or
// that it is on its way while an email waits to go; an email that failed, which nobody has dealt with, is said in its
// place, with Fix it, which opens it on Emails. Once emailed, the trail says so, at the time it went. The drawing's
// Refund button and the provider's own fee and reference join with refunds and payments through a provider. A number
// nobody has is the not-found page, at the address asked for. A payment read is one opened lately, for the search box
// to list.
const { t, locale } = useI18n();
const route = useRoute();
const router = useRouter();
const words = usePaymentWords();
const business = useBusinessStore();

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

const amount = (minor: number): string => words.amount(minor, p.value?.currency ?? "USD");
const how = computed(() => (p.value ? t("payments.recordedBy", { who: p.value.recorded_by }) : ""));
const label = computed(() => (p.value ? words.method(p.value.method, p.value.reference) : ""));
// The reference has a row of its own when the way it came does not name it already, as a check's number is named.
const reference = computed(() =>
  p.value?.reference && !label.value.includes(p.value.reference) ? p.value.reference : "",
);
const keeps = computed(() =>
  business.facts?.name ? t("payments.view.keeps", { business: business.facts.name }) : t("payments.view.keepsUnnamed"),
);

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
// them, each number kept whole where the line breaks; an entry it has no words for yet is left out. The receipt's
// emails join it once they have gone, at the time the last of them went, among the entries by time, the latest first.
const shown = (e: TrailEntry): boolean => e.action === "payments.recorded";
type TrailItem = { at: string; entry: TrailEntry } | { at: string; to: string };
const items = computed<TrailItem[]>(() => {
  const list: TrailItem[] = (p.value?.trail ?? []).filter(shown).map((e) => ({ at: e.occurred_at, entry: e }));
  const times = gone.value.map((e) => e.sent_at).filter((at): at is string => at !== null);
  if (times.length) {
    const last = times.reduce((a, b) => (Date.parse(b) > Date.parse(a) ? b : a));
    list.push({ at: last, to: words.toWhom(gone.value.map((e) => e.to)) });
  }
  return list.sort((a, b) => Date.parse(b.at) - Date.parse(a.at));
});
function invoicesOf(e: TrailEntry): { value: string; number: boolean }[] {
  const list = Array.isArray(e.details.invoices) ? e.details.invoices : [];
  const numbers = list
    .map((x) => (typeof x === "object" && x !== null ? (x as Record<string, unknown>).number : null))
    .filter((n): n is string => typeof n === "string");
  return new Intl.ListFormat(locale.value, { type: "conjunction" })
    .formatToParts(numbers)
    .map((part) => ({ value: part.value, number: part.type === "element" }));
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
      <template v-if="receipted(p.status)" #actions>
        <a
          :href="receiptPDF(p.number)"
          target="_blank"
          rel="noopener"
          class="btn btn-outline-secondary d-inline-flex align-items-center gap-2"
        >
          <i class="bi bi-receipt" aria-hidden="true"></i>{{ t("payments.view.receipt") }}
        </a>
      </template>
    </PageHead>

    <div class="row g-4">
      <div class="col-lg-7 d-grid gap-4 align-content-start">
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
                  >{{ amount(p.amount) }}</span
                >
              </div>
              <div class="bc-row-line">
                <span class="text-body-secondary">{{ t("payments.view.fees") }}</span><span
                  class="text-end text-body-secondary"
                  >{{ t("payments.view.noFees") }}</span
                >
              </div>
              <div class="bc-row-line">
                <b class="text-body">{{ keeps }}</b><b class="text-end bc-money">{{ amount(p.amount) }}</b>
              </div>
            </div>
          </div>
        </div>
        <div class="card">
          <div class="card-header">
            <div class="min-w-0">
              <h2>{{ t("payments.view.whatItPaid") }}</h2>
            </div>
          </div>
          <div class="table-responsive">
            <table class="table table-hover align-middle mb-0">
              <thead>
                <tr>
                  <th scope="col">{{ t("payments.view.invoice") }}</th>
                  <th scope="col" class="d-none d-md-table-cell">{{ t("payments.view.for") }}</th>
                  <th scope="col" class="bc-money">{{ t("payments.view.applied") }}</th>
                </tr>
              </thead>
              <tbody>
                <tr v-for="x in p.paid" :key="x.number">
                  <td>
                    <RouterLink
                      :to="{ name: 'admin-invoice', params: { number: x.number } }"
                      class="fw-semibold text-reset text-decoration-none text-nowrap"
                      >{{ x.number }}</RouterLink
                    >
                  </td>
                  <td class="d-none d-md-table-cell">{{ x.title }}</td>
                  <td class="bc-money">{{ amount(x.amount) }}</td>
                </tr>
              </tbody>
            </table>
          </div>
        </div>
        <div class="card">
          <div class="card-header">
            <div class="min-w-0">
              <h2>{{ t("payments.view.refunds") }}</h2>
            </div>
          </div>
          <p class="small text-body-secondary m-0 p-3">{{ t("payments.view.byHandRefunds") }}</p>
        </div>
      </div>
      <div class="col-lg-5 d-grid gap-4 align-content-start">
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
              <dd><MethodLine :method="p.method" :reference="p.reference" /></dd>
              <template v-if="reference">
                <dt>{{ t("payments.view.reference") }}</dt>
                <dd class="text-break">{{ reference }}</dd>
              </template>
              <dt>{{ t("payments.view.when") }}</dt>
              <dd>{{ dayAndYear(p.received_on) }}</dd>
              <dt>{{ t("payments.view.how") }}</dt>
              <dd>{{ how }}</dd>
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
            </dl>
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
              <template v-for="(item, i) in items" :key="i">
                <li v-if="'to' in item" class="ok">
                  {{ t("payments.view.receiptSent", { receipt: p.receipt, to: item.to })
                  }}<span class="when">{{ startSentence(dayAndTime(item.at)) }}</span>
                </li>
                <li v-else class="ok">
                  <I18nT keypath="payments.view.recorded" scope="global">
                    <template #who
                      ><b>{{ item.entry.actor_name }}</b></template
                    >
                    <template #how>{{ label }}</template>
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
  </template>
</template>
