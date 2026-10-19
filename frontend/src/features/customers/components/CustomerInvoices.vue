<!-- SPDX-License-Identifier: Apache-2.0 -->
<script setup lang="ts">
import { computed } from "vue";
import { useI18n } from "vue-i18n";
import { RouterLink } from "vue-router";

import BasePager from "@/components/BasePager.vue";
import EmptyState from "@/components/EmptyState.vue";
import { customerStatement, type Account, type Customer, type Owed } from "@/features/customers/api";
import type { InvoicePage } from "@/features/invoices/api";
import InvoiceTable from "@/features/invoices/components/InvoiceTable.vue";
import { useAdminSessionStore } from "@/stores/adminSession";
import { money } from "@/utils/money";

// The Invoices tab of a customer's page: every invoice written to them, the latest dated first, a page at a time, under
// how many are dated this year (year, null until it has been counted), as the drawing's card has it, and under that
// what they were billed this year and what is open now (from account, null until it has been read), each in their own
// currency and then any other. Statement opens their statement, from the start of last month, as its PDF in a tab of
// its own, for everybody who sees them; New invoice starts one to them, for the roles that write invoices, unless they
// are archived, since an archived customer is invoiced no more.
const offset = defineModel<number>("offset", { required: true });
const props = defineProps<{
  customer: Customer;
  page: InvoicePage;
  year: number | null;
  account: Account | null;
  limit: number;
}>();
const { t, locale } = useI18n();
const session = useAdminSessionStore();

const canWrite = computed(() => session.can("documents.write") && !props.customer.archived_at);
const title = computed(() =>
  props.year === null
    ? t("customers.invoices")
    : t("customers.invoicesYear", { n: new Intl.NumberFormat(locale.value).format(props.year) }, props.year),
);
// Nothing is written in another currency than the customer's own, as nothing is converted.
const amounts = (owed: Owed[]): string =>
  owed.length > 0
    ? owed.map((o) => money(o.total, o.currency, locale.value)).join(" + ")
    : money(0, props.customer.currency, locale.value);
const sub = computed(() => {
  const a = props.account;
  return a ? t("customers.billedAndOpen", { billed: amounts(a.billed), open: amounts(a.owed) }) : "";
});
</script>

<template>
  <div class="card">
    <div class="card-header">
      <div class="min-w-0">
        <h2>{{ title }}</h2>
        <p v-if="sub" class="bc-sub">{{ sub }}</p>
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
      <!-- The drawing's tabs end with their last row: the line under a list comes only past a page. -->
      <BasePager v-if="page.total > limit" v-model:offset="offset" :total="page.total" :limit="limit" what="invoices" />
    </template>
    <div v-else class="card-body">
      <EmptyState :title="t('customers.noInvoices')" :level="3">
        {{ t("customers.noInvoicesMore", { name: customer.name }) }}
      </EmptyState>
    </div>
  </div>
</template>
