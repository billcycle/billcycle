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
import { useInvoiceWords } from "@/features/invoices/composables/useInvoiceWords";
import {
  getSubscription,
  type HistoryEntry,
  type Issued,
  type SubscriptionPage,
  type Unit,
} from "@/features/subscriptions/api";
import SubscriptionInvoices from "@/features/subscriptions/components/SubscriptionInvoices.vue";
import { useSubscriptionWords } from "@/features/subscriptions/composables/useSubscriptionWords";
import { useAdminSessionStore } from "@/stores/adminSession";
import { calendarDay, dayAndTime, dayAndYear, fromToday, longDay } from "@/utils/dates";
import { startSentence, upperFirst } from "@/utils/words";

// One subscription, at /subscriptions/{id}: what happens next, the invoices it issued, its details, and its history,
// the latest first, its runs among it. What happens next is its next run, the day and what it does, with the two after;
// one that runs no more says so, and one whose run waits, its customer archived or paying in another currency now,
// says why over it all. Who each invoice is emailed to is read from the customer, as their page has it; while it
// cannot be, the page names the customer instead.
//
// Edit, in the head and on Details, is for the roles that send invoices, until it has ended. The drawing's Run now,
// Pause, Skip, Start now, Resume and End join as they are built.
const { t, locale } = useI18n();
const route = useRoute();
const router = useRouter();
const session = useAdminSessionStore();
const words = useSubscriptionWords();
const invoiceWords = useInvoiceWords();

const id = computed(() => Number(route.params.id));
const sub = ref<SubscriptionPage | null>(null);
const customer = ref<Customer | null>(null);
const loadError = ref("");

const heading = computed(() => sub.value?.name ?? "");
usePageTitle(heading);
usePageCrumb(() => sub.value?.customer.name ?? "");

const canEdit = computed(() => session.can("invoices.send") && sub.value !== null && sub.value.status !== "ended");
const editTo = computed(() => ({ name: "admin-subscription-edit", params: { id: String(id.value) } }));

const and = (items: string[]): string => new Intl.ListFormat(locale.value, { type: "conjunction" }).format(items);

// How each invoice goes, as the head says it.
const how = computed(() =>
  sub.value?.send_itself ? t("subscriptions.view.emailedToPay") : t("subscriptions.view.madeAsDraft"),
);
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
  return s.send_itself
    ? t("subscriptions.view.howEmailed", { when, to: to.value })
    : t("subscriptions.view.howDraft", { when });
});
// The runs after the next, with what each bills.
const then = computed(() => {
  const s = sub.value;
  const rest = s?.next.slice(1) ?? [];
  if (!s || rest.length === 0) {
    return "";
  }
  const amount = words.amount(s.amount, s.currency);
  return rest.length === 1
    ? t("subscriptions.view.thenOne", { day: calendarDay(rest[0]!.on), amount })
    : t("subscriptions.view.then", { days: and(rest.map((r) => calendarDay(r.on))), amount });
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
// and its newest runs, by the invoice each made, at the moment it made it, in green once that invoice is paid. Entries of
// what is not built yet are left out until it is.
interface Said {
  keypath: string;
  who: string;
  amount: string;
  before: string;
  number: string;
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
    at: h.occurred_at,
    when: startSentence(dayAndTime(h.occurred_at)),
    tone: "",
  };
  switch (h.action) {
    case "subscriptions.made":
      return { ...base, keypath: "subscriptions.view.historyStarted" };
    case "subscriptions.changed":
      return {
        ...base,
        keypath: base.before ? "subscriptions.view.historyChangedAmount" : "subscriptions.view.historyChanged",
      };
    case "subscriptions.ended":
      return {
        ...base,
        keypath:
          h.actor_kind === "system" ? "subscriptions.view.historyEndedItself" : "subscriptions.view.historyEnded",
      };
    default:
      return null;
  }
}
function ran(inv: Issued): Said {
  return {
    keypath: inv.number === null ? "subscriptions.view.historyRanDraft" : "subscriptions.view.historyRan",
    who: "",
    amount: words.amount(inv.total, sub.value?.currency ?? ""),
    before: "",
    number: inv.number ?? "",
    at: inv.created_at,
    when: startSentence(dayAndTime(inv.created_at)),
    tone: inv.standing === "paid" ? "ok" : "",
  };
}
// RUNS_TOLD is how many runs the history tells of, the newest, as the drawing's has them among what staff did: the
// invoices card lists them all.
const RUNS_TOLD = 2;
const history = computed(() =>
  [
    ...(sub.value?.history ?? []).map(said).filter((s): s is Said => s !== null),
    ...(sub.value?.invoices ?? []).slice(0, RUNS_TOLD).map(ran),
  ].sort((a, b) => Date.parse(b.at) - Date.parse(a.at)),
);

// ---- reading it
watch(
  id,
  async (now) => {
    sub.value = null;
    customer.value = null;
    loadError.value = "";
    try {
      const s = await getSubscription(now);
      if (id.value !== now) {
        return;
      }
      sub.value = s;
      void readCustomer(s.customer.slug, now);
    } catch (e) {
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
      <StatusBadge v-if="sub" :tone="words.tone(sub.status)">{{ words.status(sub.status) }}</StatusBadge>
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
      <RouterLink v-if="canEdit" :to="editTo" class="btn btn-outline-secondary d-inline-flex align-items-center gap-2">
        <i class="bi bi-pencil" aria-hidden="true"></i>{{ t("subscriptions.view.edit") }}
      </RouterLink>
    </template>
  </PageHead>

  <div v-if="loadError" class="alert alert-danger" role="alert">{{ loadError }}</div>

  <template v-if="sub">
    <div v-if="waits" class="alert alert-warning d-flex gap-2 align-items-start" role="status">
      <i class="bi bi-exclamation-triangle-fill flex-none mt-1" aria-hidden="true"></i>
      <div class="flex-grow-1 min-w-0">
        <b>{{ t("subscriptions.view.waitsHead") }}</b>
        {{ waits }}
      </div>
    </div>
    <div v-if="sub.status === 'scheduled'" class="alert alert-info d-flex gap-2 align-items-start" role="status">
      <i class="bi bi-info-circle-fill flex-none mt-1" aria-hidden="true"></i>
      <div class="flex-grow-1 min-w-0">
        <b>{{ t("subscriptions.view.startsHead", { date: longDay(sub.starts_on) }) }}</b>
        {{ sub.send_itself ? t("subscriptions.view.startsEmailed") : t("subscriptions.view.startsDraft") }}
      </div>
    </div>

    <div class="row g-4">
      <div class="col-xl-8 d-grid gap-4 align-content-start">
        <div class="card">
          <div class="card-header">
            <div class="min-w-0">
              <h2>{{ t("subscriptions.view.next") }}</h2>
            </div>
          </div>
          <div class="card-body">
            <template v-if="next">
              <div class="d-flex flex-wrap align-items-center gap-3">
                <span class="bc-org lg" aria-hidden="true">{{ Number(next.on.slice(8, 10)) }}</span>
                <div class="flex-grow-1 min-w-0" style="flex-basis: 200px">
                  <div class="bc-label">{{ nextLabel }}</div>
                  <div class="fs-5 fw-bold">{{ longDay(next.on) }}</div>
                  <div class="small text-body-secondary">{{ nextHow }}</div>
                </div>
                <div class="text-sm-end">
                  <div class="bc-label">{{ t("subscriptions.view.amount") }}</div>
                  <div class="fs-5 fw-bold bc-money">{{ words.amount(sub.amount, sub.currency) }}</div>
                </div>
              </div>
              <template v-if="then">
                <hr />
                <div class="small text-body-secondary">{{ then }}</div>
              </template>
            </template>
            <template v-else>
              <div class="fw-semibold">{{ t("subscriptions.view.noMore") }}</div>
              <div class="small text-body-secondary">{{ t("subscriptions.view.noMoreSub") }}</div>
            </template>
          </div>
        </div>

        <SubscriptionInvoices :sub="sub" />
      </div>

      <div class="col-xl-4 d-grid gap-4 align-content-start">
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
              <dd>{{ ends }}</dd>
              <dt>{{ t("subscriptions.view.sendsItself") }}</dt>
              <dd>{{ sub.send_itself ? t("subscriptions.view.yes") : t("subscriptions.view.asDrafts") }}</dd>
              <dt>{{ t("subscriptions.view.chargesItself") }}</dt>
              <dd>{{ t("subscriptions.view.autopayOff") }}</dd>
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
                  <template #number>{{ h.number }}</template> </I18nT
                ><span class="when">{{ h.when }}</span>
              </li>
            </ul>
          </div>
        </div>
      </div>
    </div>
  </template>
</template>
