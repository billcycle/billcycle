<!-- SPDX-License-Identifier: Apache-2.0 -->
<script setup lang="ts">
import { computed, onMounted, ref } from "vue";
import { useI18n } from "vue-i18n";
import { RouterLink, useRoute, useRouter, type LocationQuery } from "vue-router";

import EmptyState from "@/components/EmptyState.vue";
import PageHead from "@/components/PageHead.vue";
import PortalInvoiceTable from "@/components/PortalInvoiceTable.vue";
import PortalTurnedOff from "@/components/PortalTurnedOff.vue";
import { useLoad } from "@/composables/useLoad";
import { getInvoices, statementPDF } from "@/features/portal-invoices/api";
import PaidInvoiceTable from "@/features/portal-invoices/components/PaidInvoiceTable.vue";
import { useBusinessStore } from "@/stores/business";
import { usePortalAccountStore } from "@/stores/portalAccount";
import { usePortalSessionStore } from "@/stores/portalSession";
import { longDay } from "@/utils/dates";
import { money, moneyNumber, moneyTyped, unsigned } from "@/utils/money";
import { readPlain } from "@/utils/numbers";

// The customer's invoices in the portal, as the drawing's portal-invoices lists them: under the head, what they owe and
// when the next is due, or since when they are late, with the statement of their account a click away; a search, Show
// and When; the invoices to pay, the soonest due first; and the paid ones, the latest paid first, each with when and how
// it was paid and its PDF. Each row opens its invoice. A customer who has not been sent an invoice yet is told their
// invoices will show here, or once a subscription's first invoice is coming, when and what it bills, with the setup
// from their quote, and Pay it automatically, which opens Turning autopay on, while autopay is off and the person's role
// manages it; one who owes nothing is told that all is paid.
//
// The invoices to pay are the overview's, which the frame asks for once, so this list and the card beside it always
// agree; the paid ones are asked for here, every one, as the Payments page asks for every payment, and narrowed to a
// year in the page. Once something owed can be paid online, Pay all opens the Pay page with every open invoice ticked,
// saying what they come to, and Pay on a row with only that one.
//
// Show chooses between the two lists, and When narrows the paid ones to the year they were paid in: this year, the
// business's, unless another is chosen, or any time. Both are kept in the address, left out while they are the page's
// own, as Activity's filters are. An invoice to pay is to pay whenever it was sent, so When has nothing to narrow while
// only those are shown. The search narrows both lists. By autopay, and the month a subscription's invoice is for, wait
// for subscriptions.
const account = usePortalAccountStore();
const session = usePortalSessionStore();
const business = useBusinessStore();
const route = useRoute();
const router = useRouter();
const { t, locale } = useI18n();

const overview = computed(() => account.overview);
const query = ref("");

// first is the subscription the first invoice comes from, while none was sent: when it comes, what it comes to, and
// whether it bills the setup from a quote.
const first = computed(() => (overview.value?.invoiced === false ? account.coming : null));
const firstSaid = computed(() => {
  const s = first.value;
  if (!s) {
    return "";
  }
  const said = { day: longDay(s.next!.on), amount: money(s.next!.total, s.currency, locale.value), name: s.name };
  return (s.next!.lines ?? []).some((l) => l.once) ? t("portal.firstComesSetup", said) : t("portal.firstComes", said);
});
// A subscription charges itself only while autopay is on (charge_itself), so while it is off, any may be paid by it;
// turning it on is offered while Settings › Customer portal lets customers do it.
const offersAutopay = computed(
  () => first.value !== null && account.autopay?.status === "off" && session.can("methods") && business.portal.autopay,
);
// payOff is whether To pay says whom to write to, as Settings › Customer portal has paying turned off: for a person
// whose role pays, while something is owed.
const payOff = computed(() => !business.portal.pay && session.can("pay") && (overview.value?.open.length ?? 0) > 0);

const paid = useLoad(() => getInvoices());
onMounted(paid.load);

type Show = "all" | "to-pay" | "paid";
const one = (value: LocationQuery[string] | undefined): string => (typeof value === "string" ? value : "");
const show = computed<Show>(() => {
  const s = one(route.query.show);
  return s === "to-pay" || s === "paid" ? s : "all";
});
const thisYear = computed(() => (overview.value?.today ?? "").slice(0, 4));
const when = computed(() => {
  const w = one(route.query.when);
  return w === "any" || /^\d{4}$/.test(w) ? w : thisYear.value;
});

// choose puts a filter in the address, or takes it out when it is back to the page's own (own), in the place of the
// address the page was at, so that Back leaves the page rather than going through every choice.
function choose(key: "show" | "when", value: string, own: string): void {
  const query: LocationQuery = { ...route.query };
  if (value === own) {
    delete query[key];
  } else {
    query[key] = value;
  }
  void router.replace({ query });
}
const chosenShow = computed({ get: () => show.value, set: (value: string) => choose("show", value, "all") });
const chosenWhen = computed({ get: () => when.value, set: (value: string) => choose("when", value, thisYear.value) });

// The years When offers, the latest first: this year, every year an invoice was paid in, and one the address chose.
const years = computed(() => {
  const all = new Set([thisYear.value, ...(paid.data.value?.paid ?? []).map((inv) => inv.paid_on.slice(0, 4))]);
  if (when.value !== "any") {
    all.add(when.value);
  }
  return [...all].filter(Boolean).sort().reverse();
});

// Joined amounts, one in each currency, the customer's own first: "$2,337.30 + €800.00".
function joined(sums: { currency: string; total: number }[]): string {
  return sums.map((s) => money(s.total, s.currency, locale.value)).join(" + ");
}

// What is owed, in each currency it is owed in, the customer's own first.
const owed = computed(() => joined(overview.value?.owed ?? []));

const sub = computed(() => {
  const o = overview.value;
  if (!o?.invoiced) {
    return "";
  }
  if (o.open.length === 0) {
    return t("portalInvoices.allPaid");
  }
  return o.overdue_since
    ? t("portalInvoices.subOverdue", { amount: owed.value, day: longDay(o.overdue_since) })
    : t("portalInvoices.sub", { amount: owed.value, day: longDay(o.next_due) });
});

const count = computed(() => {
  const n = overview.value?.open.length ?? 0;
  return t("portalInvoices.count", { n, amount: owed.value }, n);
});

// What the search finds: an invoice whose number or title has what was typed in it, or whose amount, as its list shows
// it (what is left to pay, or what a paid one came to), begins with the figure typed, with or without its sign and its
// thousands marked ("2,337", "$2337.30"), as the page writes amounts or in another language's way that can be read only
// one way ("2337,30").
function finds(inv: { number: string; title: string; currency: string }, amount: number, typed: string): boolean {
  const words = typed.trim().toLowerCase();
  if (inv.number.toLowerCase().includes(words) || inv.title.toLowerCase().includes(words)) {
    return true;
  }
  const bare = (s: string): string => unsigned(s, inv.currency, locale.value).trim();
  const figure = bare(typed);
  const read = readPlain(figure, 2, locale.value);
  return (
    /^\d/.test(figure) &&
    ([money, moneyTyped].some((write) => bare(write(amount, inv.currency, locale.value)).startsWith(figure)) ||
      (read !== null && moneyNumber(amount, inv.currency).startsWith(read)))
  );
}

const found = computed(() => (overview.value?.open ?? []).filter((inv) => finds(inv, inv.balance, query.value)));

// What Pay all pays: everything owed that can be paid online, in the customer's currency.
const payAll = computed(() => {
  const o = account.offer;
  return account.payable && o
    ? t("portalInvoices.payAll", { amount: money(account.owed, o.currency, locale.value) })
    : "";
});

// The paid invoices of the year When chose, or of any time, and of those, what the search finds.
const paidThen = computed(() => {
  const list = paid.data.value?.paid ?? [];
  return when.value === "any" ? list : list.filter((inv) => inv.paid_on.startsWith(`${when.value}-`));
});
const foundPaid = computed(() => paidThen.value.filter((inv) => finds(inv, inv.total, query.value)));

// What the paid invoices of the year came to: "12 invoices this year · $11,400.00".
const paidSub = computed(() => {
  const n = paidThen.value.length;
  if (n === 0) {
    return "";
  }
  const own = overview.value?.currency ?? "";
  const sums = new Map<string, number>();
  for (const inv of paidThen.value) {
    sums.set(inv.currency, (sums.get(inv.currency) ?? 0) + inv.total);
  }
  const amount = joined(
    [...sums]
      .map(([currency, total]) => ({ currency, total }))
      .sort((a, b) => Number(b.currency === own) - Number(a.currency === own) || a.currency.localeCompare(b.currency)),
  );
  if (when.value === "any") {
    return t("portalInvoices.paidAny", { n, amount }, n);
  }
  return when.value === thisYear.value
    ? t("portalInvoices.paidThisYear", { n, amount }, n)
    : t("portalInvoices.paidIn", { n, amount, year: when.value }, n);
});

// What the Paid card says when it lists nothing: that the search found none of the year's, or that none were paid then.
const paidEmpty = computed(() => {
  const typed = query.value.trim();
  if (typed && paidThen.value.length > 0) {
    return t("portalInvoices.paidNoMatch", { query: typed });
  }
  if (when.value === "any") {
    return t("portalInvoices.paidNone");
  }
  return when.value === thisYear.value
    ? t("portalInvoices.paidNoneThisYear")
    : t("portalInvoices.paidNoneIn", { year: when.value });
});
</script>

<template>
  <PageHead :title="t('portalInvoices.title')" :sub="sub">
    <template v-if="overview?.invoiced" #actions>
      <a
        :href="statementPDF()"
        target="_blank"
        rel="noopener"
        class="btn btn-outline-secondary d-inline-flex align-items-center gap-2"
      >
        <i class="bi bi-file-earmark-pdf" aria-hidden="true"></i>{{ t("portalInvoices.statement") }}
      </a>
    </template>
  </PageHead>
  <div v-if="account.problem && !overview" class="alert alert-danger d-flex gap-2 align-items-start" role="alert">
    <i class="bi bi-exclamation-octagon-fill flex-none mt-1" aria-hidden="true"></i>
    <div class="flex-grow-1 min-w-0">{{ account.problem }}</div>
    <button type="button" class="btn btn-sm btn-outline-danger flex-none" @click="account.load()">
      {{ t("portal.tryAgain") }}
    </button>
  </div>
  <template v-else-if="overview?.invoiced">
    <div class="bc-filters mb-3">
      <div class="bc-find">
        <div class="input-group">
          <span class="input-group-text"><i class="bi bi-search" aria-hidden="true"></i></span>
          <input
            v-model="query"
            type="search"
            class="form-control"
            :placeholder="t('portalInvoices.find')"
            :aria-label="t('portalInvoices.find')"
          />
        </div>
      </div>
      <select v-model="chosenShow" class="form-select" :aria-label="t('portalInvoices.show')">
        <option value="all">{{ t("portalInvoices.openAndPaid") }}</option>
        <option value="to-pay">{{ t("portalInvoices.toPay") }}</option>
        <option value="paid">{{ t("portalInvoices.paid") }}</option>
      </select>
      <select
        v-model="chosenWhen"
        class="form-select"
        :aria-label="t('portalInvoices.when')"
        :disabled="show === 'to-pay'"
      >
        <option v-for="year in years" :key="year" :value="year">{{ year }}</option>
        <option value="any">{{ t("portalInvoices.anyTime") }}</option>
      </select>
    </div>
    <div class="vstack gap-4">
      <div v-if="show !== 'paid'" class="card">
        <div class="card-header">
          <div class="min-w-0">
            <h2>{{ t("portalInvoices.toPay") }}</h2>
            <p v-if="overview.open.length > 0" class="bc-sub">{{ count }}</p>
          </div>
          <div v-if="payAll" class="bc-acts">
            <RouterLink :to="{ name: 'portal-pay' }" class="btn btn-sm btn-primary">{{ payAll }}</RouterLink>
          </div>
        </div>
        <PortalInvoiceTable
          v-if="overview.open.length > 0"
          :invoices="found"
          :today="overview.today"
          :empty="t('portalInvoices.noMatch', { query: query.trim() })"
          :payable="account.payableInvoice"
        />
        <p v-else class="text-body-secondary m-0 p-3">{{ t("portalInvoices.noneToPay") }}</p>
        <PortalTurnedOff v-if="payOff" what="pay" class="border-top p-3" />
      </div>
      <div v-if="show !== 'to-pay' && (paid.data.value || paid.error.value)" class="card">
        <div class="card-header">
          <div class="min-w-0">
            <h2>{{ t("portalInvoices.paid") }}</h2>
            <p v-if="paidSub" class="bc-sub">{{ paidSub }}</p>
          </div>
        </div>
        <PaidInvoiceTable v-if="paid.data.value" :invoices="foundPaid" :empty="paidEmpty" />
        <div v-else class="card-body">
          <div class="alert alert-danger d-flex gap-2 align-items-start mb-0" role="alert">
            <i class="bi bi-exclamation-octagon-fill flex-none mt-1" aria-hidden="true"></i>
            <div class="flex-grow-1 min-w-0">{{ paid.error.value }}</div>
            <button type="button" class="btn btn-sm btn-outline-danger flex-none" @click="paid.load()">
              {{ t("portal.tryAgain") }}
            </button>
          </div>
        </div>
      </div>
    </div>
  </template>
  <div v-else-if="overview" class="card">
    <div class="card-body">
      <EmptyState :title="t('portal.noInvoices')" :level="2">
        {{
          firstSaid ||
          (business.facts?.name
            ? t("portal.noInvoicesBody", { business: business.facts.name })
            : t("portal.noInvoicesBodyNoName"))
        }}
        <template v-if="offersAutopay" #actions>
          <RouterLink
            :to="{ name: 'portal-subscription', params: { id: first!.id }, query: { autopay: 'on' } }"
            class="btn btn-primary d-inline-flex align-items-center gap-2"
            data-test="pay-automatically"
            ><i class="bi bi-arrow-repeat" aria-hidden="true"></i>{{ t("portal.payItAutomatically") }}</RouterLink
          >
        </template>
      </EmptyState>
    </div>
  </div>
</template>
