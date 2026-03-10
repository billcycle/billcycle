<!-- SPDX-License-Identifier: Apache-2.0 -->
<script setup lang="ts">
import { computed, onMounted } from "vue";
import { useI18n } from "vue-i18n";
import { RouterLink, type RouteLocationRaw } from "vue-router";

import EmptyState from "@/components/EmptyState.vue";
import { useLoad } from "@/composables/useLoad";
import { getEmails } from "@/features/emails/api";
import { useEmailWords } from "@/features/emails/composables/useEmailWords";
import type { Attention } from "@/features/home/api";
import { useAdminSessionStore } from "@/stores/adminSession";
import { useFailedEmailsStore } from "@/stores/failedEmails";
import { money } from "@/utils/money";

// What needs somebody today, as the drawing lists it: a row for each thing with what it is, a line on it, and the one
// button that deals with it, under a red badge with how many there are. As far as BillCycle goes yet, that is an
// invoice more than 30 days overdue, the longest overdue first, with the reminders it has had; a scheduled send that
// could not be made, which the drawing does not show, as the nearest of its failures; and an email that failed which
// nobody has dealt with, for a role that may read the emails. Each kind lists five, then a row for the rest, leading to
// their list. Failed charges, late fees, cancelled subscriptions, bank payments clearing and payment events join as
// BillCycle comes to them.
//
// The emails are asked for here, as the home page's own answer carries only what every role may see; what they count
// is the rail's count too. With nothing to show, the card says what was looked at.
const props = defineProps<{ attention: Attention }>();
const { t, locale } = useI18n();
const session = useAdminSessionStore();
const words = useEmailWords();
const failedEmails = useFailedEmailsStore();

// The kinds the server lists in full are cut to this many, as it cuts the overdue invoices.
const LISTED = 5;

interface Row {
  key: string;
  tone: string;
  icon: string;
  what: string;
  detail: string;
  label: string;
  to: RouteLocationRaw;
}

const mayReadEmails = computed(() => session.can("records.read"));
const emails = useLoad(() => getEmails({ status: "failed", limit: LISTED }));
onMounted(async () => {
  if (mayReadEmails.value) {
    await emails.load();
    if (emails.data.value) {
      failedEmails.heard(emails.data.value.counts.failed);
    }
  }
});

// The icon and colour of each kind of row, and of the row for the rest of it.
const OVERDUE = { tone: "text-danger", icon: "exclamation-octagon" };
const NOT_SENT = { tone: "text-danger", icon: "send-exclamation" };
const EMAIL = { tone: "text-warning", icon: "envelope-exclamation" };

const rows = computed<Row[]>(() => {
  const a = props.attention;
  const out: Row[] = a.overdue.map((inv) => ({
    key: `overdue-${inv.number}`,
    ...OVERDUE,
    what: t("home.farOverdue", { customer: inv.customer.name, days: inv.days }),
    detail: t("home.farOverdueDetail", {
      number: inv.number,
      amount: money(inv.total, inv.currency, locale.value),
      reminders: t("home.reminders", inv.reminders),
    }),
    label: t("home.open"),
    to: { name: "admin-invoice", params: { number: inv.number } },
  }));
  if (a.more_overdue > 0) {
    out.push(
      rest("overdue", OVERDUE, t("home.moreOverdue", a.more_overdue), {
        name: "admin-invoices",
        query: { status: "overdue" },
      }),
    );
  }
  for (const n of a.not_sent.slice(0, LISTED)) {
    out.push({
      key: `not-sent-${n.invoice_id}`,
      ...NOT_SENT,
      what: t("home.notSent", { customer: n.customer.name }),
      detail: n.problem,
      label: t("home.open"),
      to: { name: "admin-invoice-draft", params: { id: String(n.invoice_id) } },
    });
  }
  if (a.not_sent.length > LISTED) {
    out.push(
      rest("not-sent", NOT_SENT, t("home.moreNotSent", a.not_sent.length - LISTED), {
        name: "admin-invoices",
        query: { status: "draft" },
      }),
    );
  }
  const page = emails.data.value;
  for (const e of page?.items ?? []) {
    out.push({
      key: `email-${e.id}`,
      ...EMAIL,
      what: t("home.emailFailed", { kind: words.kind(e.template) }),
      detail: [e.customer?.name ?? e.to_name, e.to_address, e.last_error].filter(Boolean).join(" · "),
      label: t("home.fix"),
      to: { name: "admin-emails", query: { status: "failed", email: String(e.id) } },
    });
  }
  if (page && page.counts.failed > page.items.length) {
    out.push(
      rest("emails", EMAIL, t("home.moreEmails", page.counts.failed - page.items.length), {
        name: "admin-emails",
        query: { status: "failed" },
      }),
    );
  }
  return out;
});

// rest is the row for the rest of a kind, leading to the list that holds them all.
function rest(kind: string, look: { tone: string; icon: string }, what: string, to: RouteLocationRaw): Row {
  return { key: `rest-${kind}`, ...look, what, detail: "", label: t("home.seeAll"), to };
}

// How many things need somebody, the rest of each kind counted in.
const count = computed(() => {
  const a = props.attention;
  return a.overdue.length + a.more_overdue + a.not_sent.length + (emails.data.value?.counts.failed ?? 0);
});
// Nothing to show is said once the emails have been asked, so that the card does not say all is well and then list a
// failure; and it says every email was delivered only when the emails were read.
const settled = computed(() => !mayReadEmails.value || emails.data.value !== null || emails.error.value !== "");
const clearWords = computed(() => (emails.data.value ? t("home.attentionClearAll") : t("home.attentionClearInvoices")));
</script>

<template>
  <div class="card">
    <div class="card-header">
      <div class="min-w-0">
        <h2>
          {{ t("home.attention")
          }}<span v-if="count > 0" class="badge rounded-pill text-bg-danger ms-1">{{ count }}</span>
        </h2>
      </div>
    </div>
    <ul v-if="rows.length > 0" class="list-group list-group-flush">
      <li v-for="row in rows" :key="row.key" class="list-group-item d-flex align-items-start gap-3 py-3">
        <i :class="['bi', `bi-${row.icon}`, 'flex-none', 'mt-1', row.tone]" aria-hidden="true"></i>
        <div class="flex-grow-1 min-w-0">
          <div class="fw-semibold">{{ row.what }}</div>
          <div v-if="row.detail" class="small text-body-secondary">{{ row.detail }}</div>
        </div>
        <RouterLink :to="row.to" class="btn btn-outline-secondary btn-sm">{{ row.label }}</RouterLink>
      </li>
    </ul>
    <EmptyState v-else-if="settled" :title="t('home.attentionClear')" :level="3">{{ clearWords }}</EmptyState>
  </div>
</template>
