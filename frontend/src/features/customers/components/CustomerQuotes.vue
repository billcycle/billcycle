<!-- SPDX-License-Identifier: Apache-2.0 -->
<script setup lang="ts">
import { computed } from "vue";
import { useI18n } from "vue-i18n";
import { RouterLink } from "vue-router";

import BasePager from "@/components/BasePager.vue";
import EmptyState from "@/components/EmptyState.vue";
import type { Customer } from "@/features/customers/api";
import type { QuotePage } from "@/features/quotes/api";
import QuoteTable from "@/features/quotes/components/QuoteTable.vue";
import { useAdminSessionStore } from "@/stores/adminSession";

// The Quotes tab of a customer's page: every quote written to them, whenever it is dated, the latest first, a page at a
// time, under how many there are and how many of them were approved and wait on the customer, as the drawing's card
// has it. New quote starts one to them, for the roles that write quotes, unless they are archived, as New invoice does.
const offset = defineModel<number>("offset", { required: true });
const props = defineProps<{ customer: Customer; page: QuotePage; limit: number }>();
const { t, locale } = useI18n();
const session = useAdminSessionStore();

const canWrite = computed(() => session.can("documents.write") && !props.customer.archived_at);
const count = (n: number): string => new Intl.NumberFormat(locale.value).format(n);
</script>

<template>
  <div class="card">
    <div class="card-header">
      <div class="min-w-0">
        <template v-if="page.total > 0">
          <h2>{{ t("customers.quotesCount", { n: count(page.total) }, page.total) }}</h2>
          <p class="bc-sub">
            {{
              t("customers.quotesSub", { approved: count(page.counts.approved), waiting: count(page.counts.pending) })
            }}
          </p>
        </template>
        <h2 v-else>{{ t("customers.quotes") }}</h2>
      </div>
      <div v-if="canWrite" class="bc-acts">
        <RouterLink
          :to="{ name: 'admin-quote-new', query: { customer: customer.slug } }"
          class="btn btn-sm btn-outline-secondary d-inline-flex align-items-center gap-2"
        >
          <i class="bi bi-plus-lg" aria-hidden="true"></i>{{ t("customers.newQuote") }}
        </RouterLink>
      </div>
    </div>
    <template v-if="page.total > 0">
      <QuoteTable :quotes="page.items" :empty="t('customers.noQuotes')" :with-customer="false" :today="page.today" />
      <!-- The drawing's tabs end with their last row: the line under a list comes only past a page. -->
      <BasePager v-if="page.total > limit" v-model:offset="offset" :total="page.total" :limit="limit" what="quotes" />
    </template>
    <div v-else class="card-body">
      <EmptyState :title="t('customers.noQuotes')" :level="3">
        {{ t("customers.noQuotesMore", { name: customer.name }) }}
      </EmptyState>
    </div>
  </div>
</template>
