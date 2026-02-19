<!-- SPDX-License-Identifier: Apache-2.0 -->
<script setup lang="ts">
import { computed } from "vue";
import { useI18n } from "vue-i18n";
import { RouterLink } from "vue-router";

import BasePager from "@/components/BasePager.vue";
import EmptyState from "@/components/EmptyState.vue";
import { customerStatement, type Customer } from "@/features/customers/api";
import type { InvoicePage } from "@/features/invoices/api";
import InvoiceTable from "@/features/invoices/components/InvoiceTable.vue";
import { useAdminSessionStore } from "@/stores/adminSession";

// The Invoices tab of a customer's page: every invoice written to them, the latest dated first, a page at a time, under
// how many are dated this year (year, null until it has been counted), as the drawing's card has it. Statement opens
// their statement, from the start of last month, as its PDF in a tab of its own, for everybody who sees them; New
// invoice starts one to them, for the roles that write invoices, unless they are archived, since an archived customer is
// invoiced no more. The drawing's line under the title, of what was billed and what is open, joins as invoices are sent
// and paid.
const offset = defineModel<number>("offset", { required: true });
const props = defineProps<{ customer: Customer; page: InvoicePage; year: number | null; limit: number }>();
const { t, locale } = useI18n();
const session = useAdminSessionStore();

const canWrite = computed(() => session.can("documents.write") && !props.customer.archived_at);
const title = computed(() =>
  props.year === null
    ? t("customers.invoices")
    : t("customers.invoicesYear", { n: new Intl.NumberFormat(locale.value).format(props.year) }, props.year),
);
</script>

<template>
  <div class="card">
    <div class="card-header">
      <div class="min-w-0">
        <h2>{{ title }}</h2>
      </div>
      <div class="bc-acts">
        <a
          :href="customerStatement(customer.slug)"
          target="_blank"
          rel="noopener"
          class="btn btn-sm btn-outline-secondary d-inline-flex align-items-center gap-2"
        >
          <i class="bi bi-file-earmark-text" aria-hidden="true"></i>{{ t("customers.statement") }}
        </a>
        <RouterLink
          v-if="canWrite"
          :to="{ name: 'admin-invoice-new', query: { customer: customer.slug } }"
          class="btn btn-sm btn-primary d-inline-flex align-items-center gap-2"
        >
          <i class="bi bi-plus-lg" aria-hidden="true"></i>{{ t("customers.newInvoice") }}
        </RouterLink>
      </div>
    </div>
    <template v-if="page.total > 0">
      <InvoiceTable
        :invoices="page.items"
        :empty="t('customers.noInvoices')"
        :with-customer="false"
        :today="page.today"
      />
      <BasePager v-if="page.total > limit" v-model:offset="offset" :total="page.total" :limit="limit" />
    </template>
    <div v-else class="card-body">
      <EmptyState :title="t('customers.noInvoices')" :level="3">
        {{ t("customers.noInvoicesMore", { name: customer.name }) }}
      </EmptyState>
    </div>
  </div>
</template>
