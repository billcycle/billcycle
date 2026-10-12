<!-- SPDX-License-Identifier: Apache-2.0 -->
<script setup lang="ts">
import { computed, onBeforeUnmount, onMounted, ref, watch } from "vue";
import { useI18n } from "vue-i18n";
import { RouterLink, useRoute, useRouter } from "vue-router";

import { errorMessage } from "@/api/http";
import BasePager from "@/components/BasePager.vue";
import BasePanel from "@/components/BasePanel.vue";
import EmptyState from "@/components/EmptyState.vue";
import PageHead from "@/components/PageHead.vue";
import { useLoad } from "@/composables/useLoad";
import {
  getComingUp,
  getEmail,
  getEmails,
  markHandled,
  type Email,
  type EmailRecord as EmailDetail,
  type EmailStatus as Status,
  type Filter,
} from "@/features/emails/api";
import ComingUpTable from "@/features/emails/components/ComingUpTable.vue";
import EmailRecord from "@/features/emails/components/EmailRecord.vue";
import EmailStatus from "@/features/emails/components/EmailStatus.vue";
import EmailTable from "@/features/emails/components/EmailTable.vue";
import ResendModal from "@/features/emails/components/ResendModal.vue";
import { useAdminSessionStore } from "@/stores/adminSession";
import { useFailedEmailsStore } from "@/stores/failedEmails";
import { useToastsStore } from "@/stores/toasts";
import { shortDay } from "@/utils/dates";

// Emails: everything BillCycle sends, and what became of it, so that staff can answer "did they get it?" and fix the
// ones that failed. Sent is every email; Outbox is what waits for the mail server, normally nothing; Failed is what the
// server would not take, or what was given up on, until somebody deals with it. Each tab's count is the outbox's whole,
// whatever the filters, which only Sent has: words in the subject, the address or the customer's name, a kind, and how
// far back. The tab is in the address (?status=), and so is an email opened beside the list (?email=).
//
// Sent warns of the latest failure nobody has dealt with, with Open. A failure is dealt with from its record, as the
// drawing has it: Resend, for an invoice's email, in a window that sends the invoice to the same address or another
// (also offered on each row of Failed), Change the address, on the customer's form, and Mark as handled. Each changes
// the list, which is read again; the record shows who dealt with it. Under the record is the message, as it was sent,
// on a page of its own.
//
// Outbox also lists what is coming up: what BillCycle will send in the next 14 days, as things stand, read each time the
// tab is opened. So far that is the invoices scheduled to be sent; what the subscriptions and reminders will send joins
// with them.
const { t, te } = useI18n();
const route = useRoute();
const router = useRouter();
const session = useAdminSessionStore();
const toasts = useToastsStore();

const LIMIT = 50;
// The kinds of email BillCycle sends, as the Kind filter offers them, in the drawing's order, each with the templates it
// lists: the invoices include the email carrying a credit note, and the reminders are those before the due date and
// after it, with the email saying a late fee was added, neither of which the drawn filter has a kind of its own for;
// the receipts include the emails saying a bank payment started, whose receipt follows once it clears, or that the bank
// returned it; autopay's are those saying it is on, carrying a link to turn it on, or asking for the new card before a
// saved one runs out, with those of its charges: before one, after a try the bank declined, and asking for another
// card, and the one saying it paused as a PayPal account was removed at PayPal, and the one asking for a payment method
// that staff send from a customer's page; the subscriptions are a run skipped, an end, a cancellation and a new amount; the quotes include their reminders
// and signed copies; support codes are a kind of their own, as drawn; the sign-in links include the portal's
// invitations, which are one too; and the staff notices are every email to staff: a cancellation, a change a customer
// asked for, autopay stopped, a quote's answer, a project's budget 80% used, and a password reset, which the drawn filter
// has no kind of its own for.
const KINDS: Record<string, string[]> = {
  invoice: ["invoice", "credit_note"],
  reminders: ["reminder", "overdue", "late_fee"],
  receipts: ["receipt", "bank_started", "bank_returned"],
  autopay: [
    "autopay_on",
    "autopay_link",
    "card_expiring",
    "autopay_before",
    "autopay_failed",
    "autopay_new_card",
    "autopay_removed",
    "method_request",
  ],
  subscriptions: ["subscription_skipped", "subscription_ended", "subscription_cancelled", "subscription_amount"],
  quotes: ["quote", "quote_reminder", "quote_approved"],
  support_codes: ["support_code"],
  signin_links: ["signin_link", "portal_invite"],
  staff_notices: [
    "subscription_cancelled_staff",
    "subscription_change",
    "autopay_stopped",
    "quote_decided",
    "project_budget",
    "password_reset",
  ],
};

const status = computed<Status | undefined>(() =>
  route.query.status === "queued" || route.query.status === "failed" ? route.query.status : undefined,
);

// The Sent tab's filters. The words are searched for a moment after typing stops, rather than at every key.
type When = "last30" | "last7" | "thisYear" | "anyTime";
const WHENS: When[] = ["last30", "last7", "thisYear", "anyTime"];
const words = ref("");
const searched = ref("");
const kind = ref("");
const when = ref<When>("last30");
let typing: ReturnType<typeof setTimeout> | undefined;
watch(words, (typed) => {
  clearTimeout(typing);
  typing = setTimeout(() => (searched.value = typed.trim()), 250);
});
onBeforeUnmount(() => clearTimeout(typing));

function since(w: When, now = new Date()): string | undefined {
  const day = 86_400_000;
  switch (w) {
    case "last30":
      return new Date(now.getTime() - 30 * day).toISOString();
    case "last7":
      return new Date(now.getTime() - 7 * day).toISOString();
    case "thisYear":
      return new Date(now.getFullYear(), 0, 1).toISOString();
    default:
      return undefined;
  }
}

// Sent's count is of the period When chooses, on every tab, as the list under it is: the period is sent for the count
// whichever tab is read, and bounds the list on Sent alone.
const offset = ref(0);
function filter(): Filter {
  const sent = status.value === undefined;
  const period = since(when.value);
  return {
    status: status.value,
    q: sent ? searched.value : undefined,
    templates: sent ? KINDS[kind.value] : undefined,
    since: sent ? period : undefined,
    sent_since: period,
    limit: LIMIT,
    offset: offset.value,
  };
}
const list = useLoad(() => getEmails(filter()));
const page = computed(() => list.data.value);
// Each page read counts the failures nobody has dealt with, as the rail does, so what it counted is the rail's too: a
// failure sent again or marked handled leaves the rail as it leaves Failed.
const failedEmails = useFailedEmailsStore();
watch(page, (p) => {
  if (p) {
    failedEmails.heard(p.counts.failed);
  }
});
onMounted(() => void list.load());
// A new tab or filter starts at the first page, which is read once, whether or not the page changed.
watch([status, searched, kind, when], () => {
  if (offset.value === 0) {
    void list.load();
  } else {
    offset.value = 0;
  }
});
watch(offset, () => void list.load());

// What is coming up, read each time Outbox is opened.
const comingUp = useLoad(() => getComingUp());
watch(
  status,
  (now) => {
    if (now === "queued") {
      void comingUp.load();
    }
  },
  { immediate: true },
);

const tabs = computed(() => {
  const counts = page.value?.counts;
  return [
    { id: undefined, label: t("emails.sent"), count: counts?.all, query: {} },
    { id: "queued", label: t("emails.outbox"), count: counts?.queued || undefined, query: { status: "queued" } },
    { id: "failed", label: t("emails.failed"), count: counts?.failed || undefined, query: { status: "failed" } },
  ];
});

// The email opened beside the list.
const opened = computed(() => {
  const id = Number(route.query.email);
  return Number.isInteger(id) && id > 0 ? id : null;
});
const panelOpen = ref(false);
const record = useLoad(() => getEmail(opened.value!));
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
    const query = { ...route.query };
    delete query.email;
    void router.replace({ query });
  }
}

// The latest failure nobody has dealt with, which Sent warns of, read again with each page of the list while there is
// one.
const latest = useLoad(() => getEmails({ status: "failed", limit: 1 }));
const failures = computed(() => page.value?.counts.failed ?? 0);
// Failed's warning says who does not know the email failed: the customer, as drawn, when the one that failed went to a
// customer, and whoever it went to otherwise. A notice to staff about a customer names the customer it is about, and
// went to staff all the same.
const toCustomer = (e: Email): boolean => !!e.customer && !(KINDS.staff_notices ?? []).includes(e.template);
const notKnown = computed(() => {
  const only = page.value?.total === 1 ? page.value.items[0] : undefined;
  return only && toCustomer(only) ? t("emails.couldNotCustomer") : t("emails.couldNotMore");
});
watch(page, (now) => {
  if (now && now.counts.failed > 0 && status.value === undefined) {
    void latest.load();
  }
});
const warning = computed<Email | null>(() =>
  status.value === undefined && failures.value > 0 ? (latest.data.value?.items[0] ?? null) : null,
);
const warningTitle = (e: Email): string =>
  te(`emails.failedKinds.${e.template}`) ? t(`emails.failedKinds.${e.template}`) : t("emails.failedKind");

// Marking the opened failure handled. What the server refuses (somebody dealt with it first, say) is said in the panel,
// over the record read again.
const acting = ref(false);
const actionError = ref("");
watch(opened, () => (actionError.value = ""));
async function handle(): Promise<void> {
  const r = record.data.value;
  if (!r || acting.value) {
    return;
  }
  acting.value = true;
  actionError.value = "";
  try {
    record.data.value = await markHandled(r.id);
    toasts.success(t("emails.record.marked"));
  } catch (e) {
    actionError.value = errorMessage(e);
    void record.load();
  } finally {
    acting.value = false;
  }
  void list.load();
}

// Resending, from the opened record or from a row of Failed, whose record is read for the window: whether the address
// is one the customer's invoices go to is the record's alone.
const resending = ref<EmailDetail | null>(null);
const resendOpen = ref(false);
function resendOpened(): void {
  resending.value = record.data.value;
  resendOpen.value = true;
}
async function resendRow(e: Email): Promise<void> {
  try {
    resending.value = await getEmail(e.id);
    resendOpen.value = true;
  } catch (err) {
    toasts.error(errorMessage(err));
  }
}
function resent(r: EmailDetail, to: string): void {
  if (record.data.value?.id === r.id) {
    record.data.value = r;
    actionError.value = "";
  }
  toasts.success(t("emails.resending.sent", { number: r.invoice?.number ?? "", to }));
  void list.load();
}
</script>

<template>
  <PageHead :title="t('emails.title')" :sub="t('emails.sub')">
    <template v-if="session.can('settings.read')" #actions>
      <RouterLink
        :to="{ name: 'admin-settings-templates' }"
        class="btn btn-outline-secondary d-inline-flex align-items-center gap-2"
      >
        <i class="bi bi-envelope-paper" aria-hidden="true"></i>{{ t("settings.templates") }}
      </RouterLink>
      <RouterLink
        :to="{ name: 'admin-settings-mail' }"
        class="btn btn-outline-secondary d-inline-flex align-items-center gap-2"
      >
        <i class="bi bi-send" aria-hidden="true"></i>{{ t("settings.mail") }}
      </RouterLink>
    </template>
  </PageHead>
  <div class="border-bottom mb-4">
    <nav class="nav nav-underline bc-tabs" :aria-label="t('emails.tabs')">
      <RouterLink
        v-for="tab in tabs"
        :key="tab.label"
        :to="{ query: tab.query }"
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

  <div v-if="page?.held" class="alert alert-warning d-flex gap-2 align-items-start bc-alert-acts mb-3" role="status">
    <i class="bi bi-exclamation-triangle-fill flex-none mt-1" aria-hidden="true"></i>
    <div class="flex-grow-1 min-w-0">
      <b>{{ t("emails.held") }}</b> {{ t("emails.heldMore") }}
    </div>
    <div v-if="session.can('settings.read')" class="flex-none d-flex flex-wrap gap-2 bc-alert-act">
      <RouterLink :to="{ name: 'admin-settings-mail' }" class="btn btn-sm btn-outline-secondary">
        {{ t("settings.mail") }}
      </RouterLink>
    </div>
  </div>
  <div v-if="list.error.value" class="alert alert-danger" role="alert">{{ list.error.value }}</div>

  <template v-if="status === undefined">
    <div v-if="warning" class="alert alert-warning d-flex gap-2 align-items-start bc-alert-acts mb-3" role="status">
      <i class="bi bi-exclamation-triangle-fill flex-none mt-1" aria-hidden="true"></i>
      <div class="flex-grow-1 min-w-0">
        <b>{{ warningTitle(warning) }}</b>
        {{ t("emails.failedMore", { address: warning.to_address, day: shortDay(warning.created_at) }) }}
        <template v-if="failures > 1">{{ t("emails.failedOthers", failures - 1) }}</template>
      </div>
      <div class="flex-none d-flex flex-wrap gap-2 bc-alert-act">
        <RouterLink
          :to="{ query: { ...route.query, email: String(warning.id) } }"
          class="btn btn-sm btn-outline-secondary"
        >
          {{ t("emails.open") }}
        </RouterLink>
      </div>
    </div>
    <div class="bc-filters mb-3">
      <div class="bc-find">
        <div class="input-group">
          <span class="input-group-text"><i class="bi bi-search" aria-hidden="true"></i></span>
          <input
            v-model="words"
            type="search"
            class="form-control"
            :placeholder="t('emails.find')"
            :aria-label="t('emails.find')"
          />
        </div>
      </div>
      <select v-model="kind" class="form-select" :aria-label="t('emails.kind')">
        <option value="">{{ t("emails.everyKind") }}</option>
        <option v-for="k in Object.keys(KINDS)" :key="k" :value="k">{{ t(`emails.kindsOffered.${k}`) }}</option>
      </select>
      <select v-model="when" class="form-select" :aria-label="t('emails.when')">
        <option v-for="w in WHENS" :key="w" :value="w">{{ t(`emails.${w}`) }}</option>
      </select>
    </div>
    <div v-if="page" class="card">
      <EmptyState v-if="page.counts.all === 0" :title="t('emails.none')">{{ t("emails.noneMore") }}</EmptyState>
      <template v-else>
        <EmailTable :emails="page.items" :held="page.held" :empty="t('emails.noMatch')" />
        <BasePager v-if="page.total > LIMIT" v-model:offset="offset" :total="page.total" :limit="LIMIT" />
      </template>
    </div>
  </template>

  <template v-else-if="status === 'queued' && page">
    <div class="card">
      <div class="card-header">
        <div class="min-w-0">
          <h2>{{ t("emails.waiting") }}</h2>
          <p v-if="page.total > 0" class="bc-sub">{{ t("emails.waitingAbout") }}</p>
        </div>
      </div>
      <div v-if="page.total === 0" class="card-body">
        <div class="d-flex align-items-start gap-3">
          <i class="bi bi-check-circle-fill flex-none mt-1 text-success" aria-hidden="true"></i>
          <div>
            <div class="fw-semibold">{{ t("emails.nothingWaiting") }}</div>
            <div class="small text-body-secondary">{{ t("emails.nothingWaitingMore") }}</div>
          </div>
        </div>
      </div>
      <template v-else>
        <EmailTable :emails="page.items" :held="page.held" :empty="t('emails.noMatch')" />
        <BasePager v-if="page.total > LIMIT" v-model:offset="offset" :total="page.total" :limit="LIMIT" />
      </template>
    </div>
    <div class="card mt-4">
      <div class="card-header">
        <div class="min-w-0">
          <h2>{{ t("emails.comingUp") }}</h2>
          <p class="bc-sub">{{ t("emails.comingUpAbout") }}</p>
        </div>
      </div>
      <div v-if="comingUp.error.value" class="card-body">
        <div class="alert alert-danger mb-0" role="alert">{{ comingUp.error.value }}</div>
      </div>
      <div v-else-if="comingUp.data.value?.items.length === 0" class="card-body">
        <div class="d-flex align-items-start gap-3">
          <i class="bi bi-calendar3 flex-none mt-1 text-body-secondary" aria-hidden="true"></i>
          <div>
            <div class="fw-semibold">{{ t("emails.nothingComing") }}</div>
            <div class="small text-body-secondary">{{ t("emails.nothingComingMore") }}</div>
          </div>
        </div>
      </div>
      <ComingUpTable v-else-if="comingUp.data.value" :items="comingUp.data.value.items" />
    </div>
  </template>

  <template v-else-if="status === 'failed' && page">
    <div v-if="page.total > 0" class="alert alert-danger d-flex gap-2 align-items-start mb-3" role="note">
      <i class="bi bi-exclamation-octagon-fill flex-none mt-1" aria-hidden="true"></i>
      <div class="flex-grow-1 min-w-0">
        <b>{{ t("emails.couldNot", page.total) }}</b> {{ notKnown }}
      </div>
    </div>
    <div class="card">
      <div v-if="page.total === 0" class="card-body">
        <div class="d-flex align-items-start gap-3">
          <i class="bi bi-check-circle-fill flex-none mt-1 text-success" aria-hidden="true"></i>
          <div>
            <div class="fw-semibold">{{ t("emails.nothingFailed") }}</div>
            <div class="small text-body-secondary">{{ t("emails.nothingFailedMore") }}</div>
          </div>
        </div>
      </div>
      <template v-else>
        <EmailTable :emails="page.items" :held="page.held" :empty="t('emails.noMatch')" resends @resend="resendRow" />
        <BasePager v-if="page.total > LIMIT" v-model:offset="offset" :total="page.total" :limit="LIMIT" />
      </template>
    </div>
    <div class="card mt-4">
      <div class="card-header">
        <div class="min-w-0">
          <h2>{{ t("emails.handled") }}</h2>
        </div>
      </div>
      <div class="card-body">
        <ul class="mb-0 ps-3 small">
          <li class="mb-2">
            <b>{{ t("emails.handledDown") }}</b> {{ t("emails.handledDownMore") }}
          </li>
          <li class="mb-2">
            <b>{{ t("emails.handledRefused") }}</b> {{ t("emails.handledRefusedMore") }}
          </li>
          <li>
            <b>{{ t("emails.handledLink") }}</b> {{ t("emails.handledLinkMore") }}
          </li>
        </ul>
      </div>
    </div>
  </template>

  <BasePanel v-model:open="panelOpen" @closed="closed">
    <template #title>
      <template v-if="record.data.value">
        <span class="min-w-0">{{ record.data.value.subject }}</span>
        <EmailStatus :status="record.data.value.status" />
      </template>
      <template v-else>{{ t("emails.email") }}</template>
    </template>
    <div v-if="record.error.value" class="alert alert-danger" role="alert">{{ record.error.value }}</div>
    <template v-else-if="record.data.value">
      <div v-if="actionError" class="alert alert-danger" role="alert">{{ actionError }}</div>
      <EmailRecord
        :record="record.data.value"
        :held="!!page?.held"
        :busy="acting"
        @resend="resendOpened"
        @handle="handle"
      />
    </template>
  </BasePanel>
  <ResendModal v-if="resending" v-model:open="resendOpen" :record="resending" @resent="resent" />
</template>
