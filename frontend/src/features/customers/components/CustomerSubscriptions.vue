<!-- SPDX-License-Identifier: Apache-2.0 -->
<script setup lang="ts">
import { computed } from "vue";
import { useI18n } from "vue-i18n";
import { RouterLink } from "vue-router";

import EmptyState from "@/components/EmptyState.vue";
import StatusBadge from "@/components/StatusBadge.vue";
import type { Customer } from "@/features/customers/api";
import type { InvoicePage } from "@/features/invoices/api";
import InvoiceTable from "@/features/invoices/components/InvoiceTable.vue";
import { useAutopayWords } from "@/features/payments/composables/useAutopayWords";
import type { Listed, SubscriptionList } from "@/features/subscriptions/api";
import { useSubscriptionWords } from "@/features/subscriptions/composables/useSubscriptionWords";
import { useAdminSessionStore } from "@/stores/adminSession";
import { longDay } from "@/utils/dates";

// A customer's Subscriptions tab: each subscription of theirs, the next to run first, with what it bills, how often
// and when next, how many invoices it issued this year, once it has started, and how each invoice goes, with Open and
// Edit: charged to the method autopay charges, on its day, for one that charges itself, then emailed or made as a
// draft. New subscription, over them, starts one for the customer. A customer has a handful, so they are all on one
// card, with no pager.
//
// Under them, the latest few invoices their subscriptions issued (lately, null until it has been read), as the
// customer's Invoices tab lists them, on a card of their own that is left out until one has issued something. For a
// customer with one subscription, All of them opens its page, where every invoice it issued is; a customer with more
// finds each one's under its Open.
//
// New subscription and Edit are for the roles that send invoices. An archived customer is billed by nobody until they
// are brought back, so they have no New subscription, and one that has ended is kept as it ended, so it has no Edit.
const props = withDefaults(defineProps<{ customer: Customer; list: SubscriptionList; lately?: InvoicePage | null }>(), {
  lately: null,
});
const { t } = useI18n();
const session = useAdminSessionStore();
const words = useSubscriptionWords();
const autopay = useAutopayWords();

const canWrite = computed(() => session.can("invoices.send"));
const only = computed(() => (props.list.total === 1 ? (props.list.items[0] ?? null) : null));
const canAdd = computed(() => canWrite.value && !props.customer.archived_at);
const newTo = computed(() => ({ name: "admin-subscription-new", query: { customer: props.customer.slug } }));

// line is what one bills, how often and when next, and how many invoices it issued this year, as the drawing has it:
// "$950.00 a month, on the 1st · next January 1, 2027 · 12 invoices this year". One yet to start has issued none,
// which goes unsaid.
function line(s: Listed): string {
  const onDay =
    (s.every_unit === "months" || s.every_unit === "years") && s.on_day > 0
      ? t("subscriptions.customerTab.onDay", { day: words.ordinal(s.on_day) })
      : "";
  const amount = words.amountPer(s.amount, s.currency, s);
  const said = s.next_run_on
    ? t("subscriptions.customerTab.line", { amount, onDay, date: longDay(s.next_run_on) })
    : t("subscriptions.customerTab.lineEnded", { amount, onDay });
  return s.status === "scheduled" ? said : `${said} · ${t("subscriptions.customerTab.thisYear", s.this_year)}`;
}

// charged is how autopay pays one that charges itself, and how each of its invoices goes.
function charged(s: Listed): string {
  const ch = s.charges!;
  if (!ch.method) {
    return s.send_itself
      ? t("subscriptions.customerTab.waits", { to: to.value })
      : t("subscriptions.customerTab.waitsDrafts");
  }
  const said = {
    method: autopay.method(ch.method),
    day: autopay.day(ch.charge_on, ch.fixed, autopay.theCustomers()),
    to: to.value,
  };
  return s.send_itself
    ? t("subscriptions.customerTab.charged", said)
    : t("subscriptions.customerTab.chargedDrafts", said);
}

// Who each invoice is emailed to: the first address, and how many more.
const to = computed(() => {
  const all = props.customer.send_to;
  if (all.length === 0) {
    return props.customer.name;
  }
  const more = all.length - 1;
  return more === 0 ? all[0]! : t("subscriptions.view.toMore", { first: all[0], n: more }, more);
});
</script>

<template>
  <div class="d-grid gap-4">
    <div class="card">
      <div class="card-header">
        <div class="min-w-0">
          <h2>{{ t("subscriptions.customerTab.title") }}</h2>
        </div>
        <div v-if="canAdd" class="bc-acts">
          <RouterLink :to="newTo" class="btn btn-sm btn-outline-secondary d-inline-flex align-items-center gap-2">
            <i class="bi bi-plus-lg" aria-hidden="true"></i>{{ t("subscriptions.new") }}
          </RouterLink>
        </div>
      </div>
      <div class="card-body">
        <div
          v-for="(s, i) in list.items"
          :key="s.id"
          class="d-flex flex-wrap align-items-start gap-3"
          :class="{ 'border-top pt-3 mt-3': i > 0 }"
        >
          <span class="bc-org" aria-hidden="true"><i class="bi bi-arrow-repeat"></i></span>
          <div class="flex-grow-1 min-w-0" style="flex-basis: 200px">
            <div class="d-flex flex-wrap align-items-center gap-2">
              <span class="fw-semibold">{{ s.name }}</span>
              <StatusBadge :tone="words.tone(s.status)">{{ words.status(s.status) }}</StatusBadge>
            </div>
            <div class="small text-body-secondary">{{ line(s) }}</div>
            <div v-if="s.status !== 'ended'" class="small mt-2 d-flex align-items-start gap-2">
              <template v-if="s.charges">
                <i
                  class="bi flex-none mt-1"
                  :class="s.charges.method ? 'bi-check-circle-fill text-success' : 'bi-pause-circle text-warning'"
                  aria-hidden="true"
                ></i>
                <span>{{ charged(s) }}</span>
              </template>
              <template v-else-if="s.send_itself">
                <i class="bi bi-check-circle-fill text-success flex-none mt-1" aria-hidden="true"></i>
                <span>{{ t("subscriptions.customerTab.emailed", { to }) }}</span>
              </template>
              <template v-else>
                <i class="bi bi-info-circle text-body-secondary flex-none mt-1" aria-hidden="true"></i>
                <span>{{ t("subscriptions.customerTab.drafts") }}</span>
              </template>
            </div>
          </div>
          <div class="d-flex flex-wrap gap-2">
            <RouterLink
              :to="{ name: 'admin-subscription', params: { id: String(s.id) } }"
              class="btn btn-sm btn-outline-secondary"
              :aria-label="`${t('subscriptions.customerTab.open')}: ${s.name}`"
            >
              {{ t("subscriptions.customerTab.open") }}
            </RouterLink>
            <RouterLink
              v-if="canWrite && s.status !== 'ended'"
              :to="{ name: 'admin-subscription-edit', params: { id: String(s.id) } }"
              class="btn btn-sm btn-outline-secondary d-inline-flex align-items-center gap-2"
              :aria-label="`${t('subscriptions.customerTab.edit')}: ${s.name}`"
            >
              <i class="bi bi-pencil" aria-hidden="true"></i>{{ t("subscriptions.customerTab.edit") }}
            </RouterLink>
          </div>
        </div>
        <EmptyState v-if="list.items.length === 0" :title="t('subscriptions.customerTab.none')" :level="3">
          {{ t("subscriptions.customerTab.noneMore", { name: customer.name }) }}
        </EmptyState>
      </div>
    </div>
    <div v-if="lately && lately.items.length > 0" class="card" data-test="subscriptions-lately">
      <div class="card-header">
        <div class="min-w-0">
          <h2>{{ t("subscriptions.customerTab.lately", list.total) }}</h2>
        </div>
        <div v-if="only" class="bc-acts">
          <RouterLink
            :to="{ name: 'admin-subscription', params: { id: String(only.id) } }"
            class="btn btn-sm btn-outline-secondary"
          >
            {{ t("subscriptions.customerTab.allOfThem") }}
          </RouterLink>
        </div>
      </div>
      <InvoiceTable
        :invoices="lately.items"
        :empty="t('customers.noInvoices')"
        :with-customer="false"
        :today="lately.today"
      />
    </div>
  </div>
</template>
