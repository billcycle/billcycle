<!-- SPDX-License-Identifier: Apache-2.0 -->
<script setup lang="ts">
import { computed, onBeforeUnmount, onMounted, ref, watch } from "vue";
import { useI18n } from "vue-i18n";
import { RouterLink, useRoute, useRouter, type RouteLocationRaw } from "vue-router";

import { errorMessage } from "@/api/http";
import BasePager from "@/components/BasePager.vue";
import BasePanel from "@/components/BasePanel.vue";
import EmptyState from "@/components/EmptyState.vue";
import PageHead from "@/components/PageHead.vue";
import { useAction } from "@/composables/useAction";
import { useLoad } from "@/composables/useLoad";
import {
  getEvent,
  getEvents,
  getFailed,
  markHandled,
  replay,
  type EventRecord as Detail,
  type Filter,
  type PaymentEvent,
  type Source,
  type Tab,
  type When,
} from "@/features/payment-events/api";
import EventRecord from "@/features/payment-events/components/EventRecord.vue";
import EventStatus from "@/features/payment-events/components/EventStatus.vue";
import EventTable from "@/features/payment-events/components/EventTable.vue";
import { useEventWords } from "@/features/payment-events/composables/useEventWords";
import { useAdminSessionStore } from "@/stores/adminSession";
import { useFailedEventsStore } from "@/stores/failedEvents";
import { useToastsStore } from "@/stores/toasts";
import { csv, download } from "@/utils/csv";
import { dayAndTime, localDay, localTime, shortDay } from "@/utils/dates";

// Payment events: what the payment providers, Stripe and PayPal, told BillCycle, and what BillCycle did with it, for
// whoever looks after billing. A provider's events are what record a payment it took, a decline, a refund given in its
// dashboard or a dispute; each is applied as it arrives, tried three times, and then waits for staff.
//
// Over the list, the card says where each provider sends its events, how each is checked, and how they have come: when
// the last did, and how many since the first. The development stand-ins hand their events over inside the server, with
// no address. Under it, the latest event that failed, with what waits on it until it is processed, and Open.
//
// All lists every event, Failed those that ran out of tries which nobody has dealt with, and Ignored those of a kind
// BillCycle does not use; each tab's count is the whole of it, whatever the filters, which are words found in the event
// or what it is about, the provider, and when it came, the last 30 days unless it says otherwise. Failed has no period:
// it holds every event waiting for staff, however long it has waited, as nothing else brings one back. The tab is in the
// address (?status=), and so is an event opened beside the list (/payment-events/evt_…), so that a failed event can be
// sent as a link, and Back closes it. Words to find can come in the address too (?q=), where the list starts: Home's
// line for more disputes than it lists sends "dispute". Download log gives the events the filters choose as a CSV, read a few hundred at a
// time.
//
// An event that failed is replayed from its row or its panel, once what made it fail is put right, or marked handled
// from its panel, by a role that may; a toast says what came of a replay, in the drawing's words for a dispute that is
// now on its payment, and the list is read again.
const { t, te } = useI18n();
const route = useRoute();
const router = useRouter();
const session = useAdminSessionStore();
const toasts = useToastsStore();
const words = useEventWords();

const LIMIT = 50;
// The most events the server sends at once, which is how many the log asks for each time.
const EXPORT_PAGE = 500;
const WHENS: { id: When; words: string }[] = [
  { id: "last-30-days", words: "paymentEvents.whens.last30" },
  { id: "last-7-days", words: "paymentEvents.whens.last7" },
  { id: "this-year", words: "paymentEvents.whens.thisYear" },
];

const status = computed<Tab | undefined>(() =>
  route.query.status === "failed" || route.query.status === "ignored" ? route.query.status : undefined,
);

// The filters. The words are searched for a moment after typing stops, rather than at every key, starting from any the
// address gives.
const given = typeof route.query.q === "string" ? route.query.q.trim() : "";
const typed = ref(given);
const searched = ref(given);
const provider = ref("");
const when = ref<When>("last-30-days");
let typing: ReturnType<typeof setTimeout> | undefined;
watch(typed, (now) => {
  clearTimeout(typing);
  typing = setTimeout(() => (searched.value = now.trim()), 250);
});
onBeforeUnmount(() => clearTimeout(typing));

const offset = ref(0);
function filter(): Filter {
  return {
    status: status.value,
    provider: provider.value,
    when: status.value === "failed" ? undefined : when.value,
    q: searched.value,
    limit: LIMIT,
    offset: offset.value,
  };
}
const list = useLoad(() => getEvents(filter()));
const page = computed(() => list.data.value);
// Each page read counts the events that wait for staff, as the rail does, so what it counted is the rail's too.
const failedEvents = useFailedEventsStore();
watch(page, (p) => {
  if (p) {
    failedEvents.heard(p.counts.failed);
  }
});
onMounted(() => void list.load());
// A new tab or filter starts at the first page, which is read once, whether or not the page changed.
watch([status, searched, provider, when], () => {
  if (offset.value === 0) {
    void list.load();
  } else {
    offset.value = 0;
  }
});
watch(offset, () => void list.load());

const tabs = computed(() => {
  const counts = page.value?.counts;
  return [
    { id: undefined, label: t("paymentEvents.all"), count: counts?.all, query: {} },
    { id: "failed", label: t("paymentEvents.failed"), count: counts?.failed || undefined, query: { status: "failed" } },
    {
      id: "ignored",
      label: t("paymentEvents.ignored"),
      count: counts?.ignored || undefined,
      query: { status: "ignored" },
    },
  ];
});

// The providers the filter offers: Stripe and PayPal, and those this server takes payments through, the development
// stand-ins on a development server.
const providers = computed(() => [
  ...new Set(["stripe", "paypal", ...(page.value?.sources ?? []).map((s) => s.provider)]),
]);

// How each provider's events come, over All, in one card.
const sources = computed(() => (status.value === undefined ? (page.value?.sources ?? []) : []));
function checked(s: Source): string {
  return te(`paymentEvents.checked.${s.provider}`) ? t(`paymentEvents.checked.${s.provider}`) : "";
}
function lastEvent(s: Source): string {
  if (!s.last_event_at || !s.first_event_at) {
    return t("paymentEvents.noEvent");
  }
  return t(
    "paymentEvents.lastEvent",
    { when: dayAndTime(s.last_event_at), n: s.events, first: shortDay(s.first_event_at) },
    s.events,
  );
}
// An address, copied whole. The clipboard is there only on a page served over HTTPS or from the computer it is opened
// on, so without it there is no Copy, and the address is there to select. copied is the provider whose address was
// copied, whose Copy says so for two seconds.
const canCopy = !!globalThis.navigator?.clipboard;
const copied = ref("");
async function copy(s: Source): Promise<void> {
  try {
    await navigator.clipboard.writeText(s.webhook_url);
  } catch {
    return;
  }
  copied.value = s.provider;
  window.setTimeout(() => {
    if (copied.value === s.provider) {
      copied.value = "";
    }
  }, 2000);
}

// The latest event that failed, which All warns of, read again with each page of the list while any wait.
const latest = useLoad(() => getFailed());
watch(page, (now) => {
  if (now && now.counts.failed > 0 && status.value === undefined) {
    void latest.load();
  }
});
const failures = computed(() => page.value?.counts.failed ?? 0);
const warning = computed<PaymentEvent | null>(() =>
  status.value === undefined && failures.value > 0 ? (latest.data.value?.latest ?? null) : null,
);

// The event opened beside the list, by the provider's ID for it.
const opened = computed(() => {
  const id = route.params.event;
  return typeof id === "string" && id !== "" ? id : null;
});
const opening = (e: PaymentEvent): RouteLocationRaw => ({
  name: "admin-payment-events",
  params: { event: e.event },
  query: route.query,
});
const panelOpen = ref(false);
const record = useLoad(() => getEvent(opened.value!));
watch(
  opened,
  (id) => {
    panelOpen.value = id !== null;
    if (id !== null) {
      record.data.value = null;
      void record.load();
    }
  },
  { immediate: true },
);
// Closed by its own button, Escape or a click beside it, the panel leaves the address too.
function closed(): void {
  if (opened.value !== null) {
    void router.replace({ name: "admin-payment-events", query: route.query });
  }
}

// Replaying, from a row or from the opened event, and marking the opened one handled: acting is the event being dealt
// with. What the server refuses (somebody dealt with it first, say) is said in the panel, over the event read again, or
// as a toast from a row.
const acting = ref("");
const actionError = ref("");
watch(opened, () => (actionError.value = ""));

async function replaying(id: string): Promise<void> {
  if (acting.value) {
    return;
  }
  acting.value = id;
  actionError.value = "";
  try {
    const r = await replay(id);
    if (record.data.value?.event === r.event) {
      record.data.value = r;
    }
    replayed(r);
  } catch (e) {
    if (opened.value === id) {
      actionError.value = errorMessage(e);
      void record.load();
    } else {
      toasts.error(errorMessage(e));
    }
  } finally {
    acting.value = "";
  }
  void list.load();
}

// replayOpened replays the event opened beside the list.
function replayOpened(): void {
  const r = record.data.value;
  if (r) {
    void replaying(r.event);
  }
}

// replayed says what came of a replay: what is now on the payment, or why it failed again.
function replayed(r: Detail): void {
  const done = t("paymentEvents.replayed");
  const number = r.payment?.number ?? "";
  switch (true) {
    case r.status === "failed":
      toasts.error(t("paymentEvents.failedAgain"), r.last_error);
      break;
    case r.status === "ignored":
      toasts.success(done, t("paymentEvents.replayedIgnored"));
      break;
    case r.status === "pending":
      toasts.success(done, t("paymentEvents.replayedWaiting"));
      break;
    case number !== "" && r.kind === "disputed" && r.customer !== null:
      toasts.success(done, t("paymentEvents.replayedDispute", { number, customer: r.customer?.name }));
      break;
    case number !== "" && r.kind === "refunded":
      toasts.success(done, t("paymentEvents.replayedRefund", { number }));
      break;
    case number !== "":
      toasts.success(done, t("paymentEvents.replayedPayment", { number }));
      break;
    default:
      toasts.success(done, t("paymentEvents.replayedDone"));
  }
}

async function handling(): Promise<void> {
  const r = record.data.value;
  if (!r || acting.value) {
    return;
  }
  acting.value = r.event;
  actionError.value = "";
  try {
    record.data.value = await markHandled(r.event);
    toasts.success(t("paymentEvents.marked"));
  } catch (e) {
    actionError.value = errorMessage(e);
    void record.load();
  } finally {
    acting.value = "";
  }
  void list.load();
}

// Every event the filters choose, as a CSV in the page's words. An event that comes in while the log is read moves the
// rest a place along, so one can be read twice: each is kept once.
const exporting = useAction(async () => {
  const chosen = filter();
  const all = new Map<string, PaymentEvent>();
  for (let at = 0, total = 1; at < total; at += EXPORT_PAGE) {
    const got = await getEvents({ ...chosen, limit: EXPORT_PAGE, offset: at });
    total = got.items.length > 0 ? got.total : 0;
    for (const e of got.items) {
      all.set(`${e.provider} ${e.event}`, e);
    }
  }
  const rows = [
    ["day", "time", "provider", "event", "type", "what", "about", "status"].map((c) => t(`paymentEvents.csv.${c}`)),
    ...[...all.values()].map((e) => [
      localDay(e.received_at),
      localTime(e.received_at),
      words.provider(e.provider),
      e.event,
      e.type,
      words.says(e),
      words.about(e),
      t(`paymentEvents.statuses.${e.status}`),
    ]),
  ];
  download(t("paymentEvents.csv.file", { day: localDay(new Date().toISOString()) }), csv(rows));
});
</script>

<template>
  <PageHead :title="t('paymentEvents.title')" :sub="t('paymentEvents.sub')">
    <template #actions>
      <button
        type="button"
        class="btn btn-outline-secondary d-inline-flex align-items-center gap-2"
        :disabled="exporting.busy.value"
        @click="exporting.run()"
      >
        <i class="bi bi-download" aria-hidden="true"></i>{{ t("paymentEvents.download") }}
      </button>
    </template>
  </PageHead>
  <div class="border-bottom mb-4">
    <nav class="nav nav-underline bc-tabs" :aria-label="t('paymentEvents.tabs')">
      <RouterLink
        v-for="tab in tabs"
        :key="tab.label"
        :to="{ name: 'admin-payment-events', query: tab.query }"
        class="nav-link"
        :class="{ active: tab.id === status }"
        :aria-current="tab.id === status ? 'page' : undefined"
      >
        {{ tab.label }}
        <span v-if="tab.count !== undefined" class="badge rounded-pill text-bg-secondary bg-opacity-25 text-body">{{
          tab.count
        }}</span>
      </RouterLink>
    </nav>
  </div>
  <div v-if="exporting.error.value" class="alert alert-danger" role="alert">{{ exporting.error.value }}</div>
  <div v-if="list.error.value" class="alert alert-danger" role="alert">{{ list.error.value }}</div>

  <div v-if="warning" class="alert alert-danger d-flex gap-2 align-items-start bc-alert-acts mb-3" role="status">
    <i class="bi bi-exclamation-octagon-fill flex-none mt-1" aria-hidden="true"></i>
    <div class="flex-grow-1 min-w-0">
      <b>{{ t("paymentEvents.alert") }}</b>
      {{ " " }}<span class="bc-mono">{{ warning.type }}</span>
      {{
        words.about(warning)
          ? t("paymentEvents.alertFrom", { provider: words.provider(warning.provider), about: words.about(warning) })
          : t("paymentEvents.alertFromNobody", { provider: words.provider(warning.provider) })
      }}
      {{ words.waits(warning.kind) }}
      <template v-if="failures > 1">{{ t("paymentEvents.others", failures - 1) }}</template>
    </div>
    <div class="flex-none d-flex flex-wrap gap-2 bc-alert-act">
      <RouterLink :to="opening(warning)" class="btn btn-sm btn-outline-secondary">{{
        t("paymentEvents.open")
      }}</RouterLink>
    </div>
  </div>

  <div v-if="sources.length > 0" class="card mb-4">
    <div class="card-header">
      <div class="min-w-0">
        <h2>{{ t("paymentEvents.where") }}</h2>
      </div>
      <div v-if="session.can('settings.read')" class="bc-acts">
        <RouterLink :to="{ name: 'admin-settings-payments' }" class="btn btn-sm btn-outline-secondary">
          {{ t("paymentEvents.paymentSettings") }}
        </RouterLink>
      </div>
    </div>
    <ul class="list-group list-group-flush">
      <li v-for="src in sources" :key="src.provider" class="list-group-item py-3">
        <div class="row g-3 align-items-center">
          <div class="col-lg-7">
            <div class="small text-body-secondary mb-1 d-flex align-items-center gap-2">
              <i class="bi" :class="`bi-${words.icon(src.provider)}`" aria-hidden="true"></i
              >{{
                src.webhook_url
                  ? t("paymentEvents.sendsTo", { provider: words.provider(src.provider) })
                  : words.provider(src.provider)
              }}
            </div>
            <div v-if="src.webhook_url" class="bc-code">
              <span class="user-select-all text-break">{{ src.webhook_url }}</span>
              <button
                v-if="canCopy"
                type="button"
                class="btn btn-outline-secondary btn-sm"
                :title="t('paymentEvents.copy', { provider: words.provider(src.provider) })"
                :aria-label="t('paymentEvents.copy', { provider: words.provider(src.provider) })"
                @click="copy(src)"
              >
                <i class="bi" :class="copied === src.provider ? 'bi-check-lg' : 'bi-copy'" aria-hidden="true"></i>
              </button>
            </div>
            <div v-else>{{ t("paymentEvents.standIn") }}</div>
          </div>
          <div class="col-lg-5">
            <ul class="list-unstyled small mb-0 d-grid gap-1">
              <li v-if="checked(src)">
                <i class="bi bi-shield-check text-success" aria-hidden="true"></i> {{ checked(src) }}
              </li>
              <li><i class="bi bi-clock-history text-body-secondary" aria-hidden="true"></i> {{ lastEvent(src) }}</li>
            </ul>
          </div>
        </div>
      </li>
    </ul>
  </div>

  <div class="bc-filters mb-3" role="search" :aria-label="t('paymentEvents.find')">
    <div class="bc-find">
      <div class="input-group">
        <span class="input-group-text"><i class="bi bi-search" aria-hidden="true"></i></span>
        <input
          v-model="typed"
          type="search"
          class="form-control"
          :placeholder="t('paymentEvents.find')"
          :aria-label="t('paymentEvents.find')"
        />
      </div>
    </div>
    <select v-model="provider" class="form-select" :aria-label="t('paymentEvents.provider')">
      <option value="">{{ t("paymentEvents.allProviders") }}</option>
      <option v-for="p in providers" :key="p" :value="p">{{ words.provider(p) }}</option>
    </select>
    <select v-if="status !== 'failed'" v-model="when" class="form-select" :aria-label="t('paymentEvents.when')">
      <option v-for="w in WHENS" :key="w.id" :value="w.id">{{ t(w.words) }}</option>
    </select>
  </div>
  <div v-if="page" class="card">
    <EmptyState v-if="page.counts.all === 0" :title="t('paymentEvents.none')">{{
      t("paymentEvents.noneMore")
    }}</EmptyState>
    <EmptyState v-else-if="status === 'failed' && page.counts.failed === 0" :title="t('paymentEvents.nothingFailed')">{{
      t("paymentEvents.nothingFailedMore")
    }}</EmptyState>
    <template v-else>
      <EventTable
        :events="page.items"
        :empty="t('paymentEvents.noMatch')"
        :busy="acting"
        @replay="(e) => replaying(e.event)"
      />
      <BasePager v-if="page.total > LIMIT" v-model:offset="offset" :total="page.total" :limit="LIMIT" />
    </template>
  </div>

  <BasePanel v-model:open="panelOpen" @closed="closed">
    <template #title>
      <template v-if="record.data.value">
        <span class="bc-mono min-w-0 text-break">{{ record.data.value.type }}</span>
        <EventStatus :status="record.data.value.status" />
      </template>
      <template v-else>{{ t("paymentEvents.panel.title") }}</template>
    </template>
    <div v-if="record.error.value" class="alert alert-danger" role="alert">{{ record.error.value }}</div>
    <template v-else-if="record.data.value">
      <div v-if="actionError" class="alert alert-danger" role="alert">{{ actionError }}</div>
      <EventRecord :record="record.data.value" :busy="acting !== ''" @replay="replayOpened" @handle="handling" />
    </template>
  </BasePanel>
</template>
