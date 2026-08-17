<!-- SPDX-License-Identifier: Apache-2.0 -->
<script setup lang="ts">
import { computed, onBeforeUnmount, onMounted, ref, watch, type Ref } from "vue";
import { useI18n } from "vue-i18n";
import { RouterLink, useRoute, useRouter, type LocationQuery } from "vue-router";

import BasePager from "@/components/BasePager.vue";
import KpiTile from "@/components/KpiTile.vue";
import PageHead from "@/components/PageHead.vue";
import { useAction } from "@/composables/useAction";
import { useLoad } from "@/composables/useLoad";
import {
  byHand,
  getFailedTries,
  getPayments,
  getRefunds,
  listedMethods,
  periods,
  type ListedMethod,
  type Sum,
  type When,
} from "@/features/payments/api";
import FailedTryTable from "@/features/payments/components/FailedTryTable.vue";
import GiveBackTable from "@/features/payments/components/GiveBackTable.vue";
import PaymentTable from "@/features/payments/components/PaymentTable.vue";
import RefundTable from "@/features/payments/components/RefundTable.vue";
import { usePaymentCsv } from "@/features/payments/composables/usePaymentCsv";
import { usePaymentWords } from "@/features/payments/composables/usePaymentWords";
import { useTriesWords } from "@/features/payments/composables/useTriesWords";
import { useAdminSessionStore } from "@/stores/adminSession";
import { csv, download } from "@/utils/csv";
import { longDay } from "@/utils/dates";
import { everyPage } from "@/utils/everyPage";
import { money } from "@/utils/money";

// Payments: every payment that came in, the latest received first, a page at a time, as the drawing's All. A search
// finds words in the number, the reference, Stripe's or PayPal's IDs for a payment online or the customer's name, or a
// payment by its amount typed as one; Method narrows the list to one way they came, online or recorded by hand;
// Provider to the payments that came through one of this server's payment providers, named as the payment's page names
// them (on a development server, the stand-ins), or to those recorded by hand; and When to the payments received in a
// period, this year until another is chosen. The line under the title counts the year's, whatever the filters, and says
// what came in over the last 30 days, in each currency, the business's first; the first figure over the list says the
// same with how many payments it was. The second says the processing fees customers paid on top this year, and what of
// them was on cards and on PayPal; the third what the payment providers kept of this year's payments as their own
// fees, and what each kept, in the currency each kept it in, as a fee is never converted. The filters are in the
// address (?method=check&provider=by-hand&when=any-time&q=3134), so that coming back from a payment finds the list as it
// was left. Record a payment is for a role that may record them.
//
// Failed (?show=failed) lists autopay's tries the bank declined, the latest first, each opening its own page, under the
// drawing's alert, on the first page, about the latest one autopay is still retrying: whose it is and how many times the
// bank declined it, the card and the invoice, the next try and its place among them, and that a failed try moves no
// money, with Open the invoice. A try's number is the same at every invoice, so each names its invoice under it. The tab
// counts them all beside All.
//
// Clearing (?show=pending) lists the bank payments the bank has yet to confirm, however long ago each started, under
// the drawing's alert, which says how many there are, what they are for, and what clearing means for their invoices.
// The tab counts them beside All, and so does the Clearing figure, in the drawing's fourth place, which opens it.
// Refunds (?show=refunds) lists every refund, the latest given back first, under what this year's came to, as the
// drawing's tab has it. Over them, in a card of its own, is the money marked to give back as payments were recorded,
// which the drawing's Record a payment says is listed under Refunds until it is returned: what it comes to, and each
// payment it is part of, the one waiting longest first, every one of them on every page of refunds, as each is
// something still to do. The tab counts them all, refunds and money to give back. Like the drawing's, neither tab has
// the figures or the filters, which are about every payment and stay in the address for coming back to All.
//
// Export gives the tab as it stands, every page of it, as a CSV of its columns, read a few hundred at a time: All's
// payments with its search and filters, those clearing, autopay's failed tries, or the refunds, without the money
// still to give back, which is something to do rather than something done.
const { t, te, locale } = useI18n();
const route = useRoute();
const router = useRouter();
const session = useAdminSessionStore();
const words = usePaymentWords();
const triesWords = useTriesWords();

const LIMIT = 50;
// The tabs but All, by the show each is at in the address.
const TABS = ["failed", "pending", "refunds"] as const;
type Tab = (typeof TABS)[number];
const showing = computed<Tab | "all">(() => TABS.find((tab) => tab === route.query.show) ?? "all");
const method = computed<ListedMethod | "">(() =>
  listedMethods.includes(route.query.method as ListedMethod) ? (route.query.method as ListedMethod) : "",
);
// The provider is by-hand, or one whose name the words know, whether or not this server has it, as the server lists
// what came through any provider BillCycle knows.
const providerName = (name: string): string =>
  te(`payments.view.providers.${name}`) ? t(`payments.view.providers.${name}`) : name;
const provider = computed(() => {
  const q = route.query.provider;
  return typeof q === "string" && (q === byHand || te(`payments.view.providers.${q}`)) ? q : "";
});
const when = computed<When>(() =>
  periods.includes(route.query.when as When) ? (route.query.when as When) : "this-year",
);
const searched = computed(() => (typeof route.query.q === "string" ? route.query.q.trim() : ""));
const canRecord = computed(() => session.can("payments.record"));

// The words typed go into the address a moment after typing stops, rather than at every key, and the list follows the
// address.
const typed = ref(searched.value);
let typing: ReturnType<typeof setTimeout> | undefined;
watch(typed, (now) => {
  clearTimeout(typing);
  typing = setTimeout(() => changeQuery({ q: now.trim() || undefined }), 250);
});
onBeforeUnmount(() => clearTimeout(typing));
// Back to an address with other words in it puts them in the box.
watch(searched, (q) => {
  if (q !== typed.value.trim()) {
    typed.value = q;
  }
});

function changeQuery(change: Record<string, string | undefined>): void {
  const query: LocationQuery = { ...route.query };
  for (const [key, value] of Object.entries(change)) {
    if (value === undefined) {
      delete query[key];
    } else {
      query[key] = value;
    }
  }
  void router.replace({ query });
}

const offset = ref(0);
const list = useLoad(() =>
  getPayments({
    q: searched.value,
    method: method.value || undefined,
    provider: provider.value || undefined,
    when: when.value === "this-year" ? undefined : when.value,
    limit: LIMIT,
    offset: offset.value,
  }),
);
const page = computed(() => list.data.value);
onMounted(() => void list.load());
// A new search, method, provider or period starts at the first page, which is read once, whether or not the page
// changed.
watch([method, provider, when, searched], () => {
  if (offset.value === 0) {
    void list.load();
  } else {
    offset.value = 0;
  }
});
watch(offset, () => void list.load());

// Autopay's failed tries, the payments clearing and the refunds are each read when their tab is shown, from its first
// page each time it is: at once when it is there already, or by going back to it, which reads it.
const failedOffset = ref(0);
const failedList = useLoad(() => getFailedTries({ limit: LIMIT, offset: failedOffset.value }));
const failed = computed(() => failedList.data.value);
const clearingOffset = ref(0);
const clearingList = useLoad(() => getPayments({ show: "pending", limit: LIMIT, offset: clearingOffset.value }));
const clearing = computed(() => clearingList.data.value);
const refundOffset = ref(0);
const refundList = useLoad(() => getRefunds({ limit: LIMIT, offset: refundOffset.value }));
const refunds = computed(() => refundList.data.value);
function firstPage(offset: Ref<number>, load: () => Promise<void>): void {
  if (offset.value === 0) {
    void load();
  } else {
    offset.value = 0;
  }
}
watch(
  showing,
  (now) => {
    if (now === "failed") {
      firstPage(failedOffset, failedList.load);
    } else if (now === "pending") {
      firstPage(clearingOffset, clearingList.load);
    } else if (now === "refunds") {
      firstPage(refundOffset, refundList.load);
    }
  },
  { immediate: true },
);
watch(failedOffset, () => void failedList.load());
watch(clearingOffset, () => void clearingList.load());
watch(refundOffset, () => void refundList.load());
// The tabs keep the filters in the address, so that All comes back to the list as it was left.
const tabQuery = (show: Tab | undefined): LocationQuery => {
  const query: LocationQuery = { ...route.query };
  delete query.show;
  return show ? { ...query, show } : query;
};
const sums = (list: Sum[]): string => list.map((s) => money(s.amount, s.currency, locale.value)).join(" + ");
const refundedThisYear = computed(() =>
  t("payments.refundList.thisYear", { amount: sums(refunds.value?.this_year ?? []) }),
);
const toGiveBack = computed(() => t("payments.giveBackList.title", { amount: sums(refunds.value?.give_back ?? []) }));

const count = (n: number): string => new Intl.NumberFormat(locale.value).format(n);
// What came in over the last 30 days, in each currency, the business's first, which is there even at nothing:
// "$2,500.00 + CA$300.00".
const collected = computed(() => (page.value?.collected ?? []).map((s) => money(s.amount, s.currency, locale.value)));
const sub = computed(() => {
  const p = page.value;
  if (!p) {
    return "";
  }
  const year = t("payments.count", { n: count(p.this_year) }, p.this_year);
  const last =
    p.collected_count > 0
      ? t("payments.collectedSub", { amount: collected.value.join(" + ") })
      : t("payments.nothingCollected");
  return `${year} · ${last}`;
});
const tile = computed(() => {
  const p = page.value;
  return {
    label: t("payments.collected"),
    icon: "cash-coin",
    value: collected.value[0] ?? "",
    sub: t("payments.collectedCount", { n: count(p?.collected_count ?? 0) }, p?.collected_count ?? 0),
    extra: collected.value.slice(1).map((amount) => `+ ${amount}`),
  };
});
// The processing fees customers paid this year, in each currency, the business's first, and on what: "This year:
// $3,584.25 on cards, $293.09 on PayPal".
const fees = computed(() => (page.value?.fees ?? []).map((s) => money(s.amount, s.currency, locale.value)));
const feesTile = computed(() => {
  const on = (page.value?.fees_by ?? []).map((m) => t(`payments.feesOn.${m.method}`, { amount: sums(m.sums) }));
  return {
    label: t("payments.fees"),
    icon: "credit-card",
    value: fees.value[0] ?? "",
    sub: on.length ? t("payments.thisYear", { parts: on.join(", ") }) : "",
    extra: fees.value.slice(1).map((amount) => `+ ${amount}`),
  };
});
// What the payment providers kept of this year's payments, in each currency they kept it in, the business's first, and
// what each kept, by its name: "This year: Stripe $4,151.11, PayPal $309.33".
const kept = computed(() => (page.value?.kept ?? []).map((s) => money(s.amount, s.currency, locale.value)));
const keptTile = computed(() => {
  const by = (page.value?.kept_by ?? []).map((k) =>
    t("payments.keptBy", { provider: providerName(k.provider), amount: sums(k.sums) }),
  );
  return {
    label: t("payments.kept"),
    icon: "bank",
    value: kept.value[0] ?? "",
    sub: by.length ? t("payments.thisYear", { parts: by.join(", ") }) : "",
    extra: kept.value.slice(1).map((amount) => `+ ${amount}`),
  };
});
// The Provider filter offers this server's providers, and the one the address names when this server has no such
// provider, so that the filter says what the list is narrowed to.
const providers = computed(() => {
  const have = page.value?.providers ?? [];
  return provider.value && provider.value !== byHand && !have.includes(provider.value)
    ? [...have, provider.value]
    : have;
});
// What the bank payments clearing are for, in each currency, the business's first, as the tile and the tab's alert say
// it.
const clearingSums = computed(() => (page.value?.clearing ?? []).map((s) => money(s.amount, s.currency, locale.value)));
const clearingTile = computed(() => {
  const n = page.value?.clearing_count ?? 0;
  return {
    label: t("payments.clearing"),
    icon: "hourglass-split",
    value: clearingSums.value[0] ?? "",
    sub: t("payments.clearingCount", { n: count(n) }, n),
    extra: clearingSums.value.slice(1).map((amount) => `+ ${amount}`),
    to: { query: tabQuery("pending") },
  };
});
// The Clearing tab's alert says what its own page was sent with, so that it and the list under it agree, leaving out a
// currency with nothing clearing in it.
const clearingTitle = computed(() => {
  const p = clearing.value;
  const n = p?.clearing_count ?? 0;
  const amount = (p?.clearing ?? [])
    .filter((s) => s.amount > 0)
    .map((s) => money(s.amount, s.currency, locale.value))
    .join(" + ");
  return t("payments.clearingList.title", { n: count(n), amount }, n);
});

// The Failed tab's alert is about the latest try autopay is still retrying, which only the first page can say is the
// latest: the tries come the latest first, and only the latest at an invoice it retries has a next try.
const retrying = computed(() => (failedOffset.value === 0 ? failed.value?.items.find((tr) => tr.next) : undefined));
const retryingLine = computed(() => {
  const tr = retrying.value;
  if (!tr) {
    return null;
  }
  const way = { method: tr.method, reference: "", card: tr.card, bank: tr.bank, last4: tr.last4 };
  return {
    title: t("payments.failedList.title", { customer: tr.customer.name, times: triesWords.times(tr.attempt) }),
    line: t("payments.failedList.line", {
      method: words.how(way),
      invoice: tr.invoice,
      next: longDay(tr.next),
      nth: triesWords.nth(tr.attempt + 1),
      of: tr.of,
    }),
  };
});

// The tab as it stands, every page of it, as a CSV. What comes in while it reads moves the rest a place along, so a
// payment or a try can be read twice: each is kept once. A refund has nothing of its own to tell two apart by, so each
// is kept as it comes.
const files = usePaymentCsv();
const exporting = useAction(async () => {
  const tab = showing.value;
  let rows: string[][];
  if (tab === "failed") {
    rows = files.failed(
      await everyPage(
        (limit, at) => getFailedTries({ limit, offset: at }),
        (tr) => `${tr.invoice}:${tr.attempt}`,
      ),
    );
  } else if (tab === "refunds") {
    rows = files.refunds(await everyPage((limit, at) => getRefunds({ limit, offset: at })));
  } else {
    const chosen =
      tab === "pending"
        ? { show: "pending" as const }
        : {
            q: searched.value,
            method: method.value || undefined,
            provider: provider.value || undefined,
            when: when.value === "this-year" ? undefined : when.value,
          };
    rows = files.payments(
      await everyPage(
        (limit, at) => getPayments({ ...chosen, limit, offset: at }),
        (p) => p.number,
      ),
    );
  }
  download(files.file(tab), csv(rows));
});

const filtered = computed(() =>
  Boolean(searched.value || method.value || provider.value || when.value !== "this-year"),
);
const matched = computed(() => {
  const p = page.value;
  if (!p || !searched.value) {
    return "";
  }
  return t("payments.matched", { n: count(p.total), q: searched.value }, p.total);
});
</script>

<template>
  <PageHead :title="t('payments.title')" :sub="sub">
    <template #actions>
      <button
        type="button"
        class="btn btn-outline-secondary d-inline-flex align-items-center gap-2"
        :disabled="exporting.busy.value"
        @click="exporting.run()"
      >
        <i class="bi bi-download" aria-hidden="true"></i>{{ t("payments.export") }}
      </button>
      <RouterLink
        v-if="canRecord"
        :to="{ name: 'admin-payment-new' }"
        class="btn btn-primary d-inline-flex align-items-center gap-2"
      >
        <i class="bi bi-cash-coin" aria-hidden="true"></i>{{ t("payments.record") }}
      </RouterLink>
    </template>
  </PageHead>
  <div v-if="list.error.value" class="alert alert-danger" role="alert">{{ list.error.value }}</div>
  <div v-if="exporting.error.value" class="alert alert-danger" role="alert">{{ exporting.error.value }}</div>

  <div class="border-bottom mb-4">
    <nav class="nav nav-underline bc-tabs" :aria-label="t('payments.tabs')">
      <RouterLink
        :to="{ query: tabQuery(undefined) }"
        class="nav-link"
        :class="{ active: showing === 'all' }"
        :aria-current="showing === 'all' ? 'page' : undefined"
      >
        {{ t("payments.all") }}
        <span v-if="page" class="badge rounded-pill text-bg-secondary bg-opacity-25 text-body">{{
          count(page.total)
        }}</span>
      </RouterLink>
      <RouterLink
        :to="{ query: tabQuery('failed') }"
        class="nav-link"
        :class="{ active: showing === 'failed' }"
        :aria-current="showing === 'failed' ? 'page' : undefined"
      >
        {{ t("payments.failed") }}
        <span v-if="page" class="badge rounded-pill text-bg-secondary bg-opacity-25 text-body">{{
          count(page.failed)
        }}</span>
      </RouterLink>
      <RouterLink
        :to="{ query: tabQuery('pending') }"
        class="nav-link"
        :class="{ active: showing === 'pending' }"
        :aria-current="showing === 'pending' ? 'page' : undefined"
      >
        {{ t("payments.clearing") }}
        <span v-if="page" class="badge rounded-pill text-bg-secondary bg-opacity-25 text-body">{{
          count(page.clearing_count)
        }}</span>
      </RouterLink>
      <RouterLink
        :to="{ query: tabQuery('refunds') }"
        class="nav-link"
        :class="{ active: showing === 'refunds' }"
        :aria-current="showing === 'refunds' ? 'page' : undefined"
      >
        {{ t("payments.refunds") }}
        <span v-if="page" class="badge rounded-pill text-bg-secondary bg-opacity-25 text-body">{{
          count(page.refunds)
        }}</span>
      </RouterLink>
    </nav>
  </div>
  <template v-if="showing === 'failed'">
    <div v-if="failedList.error.value" class="alert alert-danger" role="alert">{{ failedList.error.value }}</div>
    <template v-if="failed">
      <div
        v-if="retrying && retryingLine"
        class="alert alert-danger d-flex gap-2 align-items-start bc-alert-acts mb-3"
        role="status"
        data-test="failed-notice"
      >
        <i class="bi bi-exclamation-octagon-fill flex-none mt-1" aria-hidden="true"></i>
        <div class="flex-grow-1 min-w-0">
          <b>{{ retryingLine.title }}</b> {{ retryingLine.line }}
        </div>
        <div class="flex-none d-flex flex-wrap gap-2 bc-alert-act">
          <RouterLink
            :to="{ name: 'admin-invoice', params: { number: retrying.invoice } }"
            class="btn btn-outline-secondary btn-sm"
            >{{ t("payments.failedList.open") }}</RouterLink
          >
        </div>
      </div>
      <div class="card">
        <FailedTryTable :tries="failed.items" :empty="t('payments.failedList.none')" />
        <BasePager v-if="failed.total > LIMIT" v-model:offset="failedOffset" :total="failed.total" :limit="LIMIT" />
      </div>
    </template>
  </template>
  <template v-else-if="showing === 'pending'">
    <div v-if="clearingList.error.value" class="alert alert-danger" role="alert">{{ clearingList.error.value }}</div>
    <template v-if="clearing">
      <div
        v-if="clearing.clearing_count > 0"
        class="alert alert-info d-flex gap-2 align-items-start mb-3"
        role="status"
      >
        <i class="bi bi-hourglass-split flex-none mt-1" aria-hidden="true"></i>
        <div class="flex-grow-1 min-w-0">
          <b>{{ clearingTitle }}</b> {{ t("payments.clearingList.line") }}
        </div>
      </div>
      <div class="card">
        <PaymentTable :payments="clearing.items" :empty="t('payments.clearingList.none')" />
        <BasePager
          v-if="clearing.total > LIMIT"
          v-model:offset="clearingOffset"
          :total="clearing.total"
          :limit="LIMIT"
        />
      </div>
    </template>
  </template>
  <template v-else-if="showing === 'refunds'">
    <div v-if="refundList.error.value" class="alert alert-danger" role="alert">{{ refundList.error.value }}</div>
    <div v-if="refunds?.to_give_back.length" class="card mb-4">
      <div class="card-header">
        <div class="min-w-0">
          <h2>{{ toGiveBack }}</h2>
          <p class="bc-sub">{{ t("payments.giveBackList.line") }}</p>
        </div>
      </div>
      <GiveBackTable :marked="refunds.to_give_back" />
    </div>
    <div v-if="refunds" class="card">
      <div class="card-header">
        <div class="min-w-0">
          <h2>{{ refundedThisYear }}</h2>
          <p class="bc-sub">{{ t("payments.refundList.line") }}</p>
        </div>
      </div>
      <RefundTable :refunds="refunds.items" :empty="t('payments.refundList.none')" />
      <BasePager v-if="refunds.total > LIMIT" v-model:offset="refundOffset" :total="refunds.total" :limit="LIMIT" />
    </div>
  </template>
  <template v-else>
    <div class="row g-3 mb-4">
      <div class="col-sm-6 col-lg-3">
        <KpiTile v-bind="tile" />
      </div>
      <div class="col-sm-6 col-lg-3" data-test="fees">
        <KpiTile v-bind="feesTile" />
      </div>
      <div class="col-sm-6 col-lg-3" data-test="kept">
        <KpiTile v-bind="keptTile" />
      </div>
      <div class="col-sm-6 col-lg-3">
        <KpiTile v-bind="clearingTile" />
      </div>
    </div>
    <div class="bc-filters mb-3">
      <div class="bc-find">
        <div class="input-group">
          <span class="input-group-text"><i class="bi bi-search" aria-hidden="true"></i></span>
          <input
            v-model="typed"
            type="search"
            class="form-control"
            :placeholder="t('payments.find')"
            :aria-label="t('payments.find')"
          />
        </div>
      </div>
      <select
        :value="method"
        class="form-select"
        :aria-label="t('payments.method')"
        @change="changeQuery({ method: ($event.target as HTMLSelectElement).value || undefined })"
      >
        <option value="">{{ t("payments.anyMethod") }}</option>
        <option v-for="m in listedMethods" :key="m" :value="m">{{ words.methodName(m) }}</option>
      </select>
      <select
        :value="provider"
        class="form-select"
        :aria-label="t('payments.provider')"
        @change="changeQuery({ provider: ($event.target as HTMLSelectElement).value || undefined })"
      >
        <option value="">{{ t("payments.anyProvider") }}</option>
        <option v-for="name in providers" :key="name" :value="name">{{ providerName(name) }}</option>
        <option :value="byHand">{{ t("payments.byHand") }}</option>
      </select>
      <select
        :value="when"
        class="form-select"
        :aria-label="t('payments.when')"
        @change="
          changeQuery({
            when:
              ($event.target as HTMLSelectElement).value === 'this-year'
                ? undefined
                : ($event.target as HTMLSelectElement).value,
          })
        "
      >
        <option v-for="p in periods" :key="p" :value="p">{{ t(`payments.periods.${p}`) }}</option>
      </select>
    </div>
    <div v-if="page" class="card">
      <PaymentTable :payments="page.items" :empty="filtered ? t('payments.noMatch') : t('payments.noneThisYear')" />
      <BasePager v-if="page.total > LIMIT" v-model:offset="offset" :total="page.total" :limit="LIMIT" />
      <div v-else-if="matched" class="px-3 py-2 border-top small text-body-secondary">{{ matched }}</div>
    </div>
  </template>
</template>
