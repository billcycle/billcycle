<!-- SPDX-License-Identifier: Apache-2.0 -->
<script setup lang="ts">
import { computed } from "vue";
import { useI18n } from "vue-i18n";
import { RouterLink } from "vue-router";

import BasePager from "@/components/BasePager.vue";
import EmptyState from "@/components/EmptyState.vue";
import type { Customer } from "@/features/customers/api";
import type { PaymentPage } from "@/features/payments/api";
import PaymentTable from "@/features/payments/components/PaymentTable.vue";
import { useAdminSessionStore } from "@/stores/adminSession";
import { money } from "@/utils/money";

// The Payments tab of a customer's page: every payment from them, the latest received first, a page at a time, under
// what this year's brought in, in their own currency and then any other, and how many there were, as the drawing's card
// has it, with how they came when every one came by autopay, or some online and some recorded by hand, and the
// processing fees they paid on top while there were some. Record a payment starts one from them, for the roles that
// record payments, unless they are archived.
const offset = defineModel<number>("offset", { required: true });
const props = defineProps<{ customer: Customer; page: PaymentPage; limit: number }>();
const { t, locale } = useI18n();
const session = useAdminSessionStore();

const canRecord = computed(() => session.can("payments.record") && !props.customer.archived_at);
const title = computed(() =>
  t("customers.paidThisYear", {
    amount: props.page.paid.map((s) => money(s.amount, s.currency, locale.value)).join(" + "),
  }),
);
const sub = computed(() => {
  const p = props.page;
  let line = t("customers.paymentsYear", { n: new Intl.NumberFormat(locale.value).format(p.this_year) }, p.this_year);
  if (p.this_year > 0 && p.this_year_autopay === p.this_year) {
    line = t("customers.paymentsAutopay", { count: line }, p.this_year);
  } else if (p.this_year_by_hand > 0 && p.this_year_by_hand < p.this_year) {
    line = t("customers.paymentsMixed", { count: line });
  }
  const fees = p.fees.filter((s) => s.amount > 0).map((s) => money(s.amount, s.currency, locale.value));
  return fees.length > 0 ? t("customers.paymentsFees", { line, fees: fees.join(" + ") }) : line;
});
</script>

<template>
  <div class="card">
    <div class="card-header">
      <div class="min-w-0">
        <h2>{{ title }}</h2>
        <p class="bc-sub">{{ sub }}</p>
      </div>
      <div v-if="canRecord" class="bc-acts">
        <RouterLink
          :to="{ name: 'admin-payment-new', query: { customer: customer.slug } }"
          class="btn btn-sm btn-outline-secondary d-inline-flex align-items-center gap-2"
        >
          <i class="bi bi-cash-coin" aria-hidden="true"></i>{{ t("customers.recordPayment") }}
        </RouterLink>
      </div>
    </div>
    <template v-if="page.total > 0">
      <PaymentTable :payments="page.items" :empty="t('customers.noPayments')" :with-customer="false" />
      <!-- The drawing's tabs end with their last row: the line under a list comes only past a page. -->
      <BasePager v-if="page.total > limit" v-model:offset="offset" :total="page.total" :limit="limit" what="payments" />
    </template>
    <div v-else class="card-body">
      <EmptyState :title="t('customers.noPayments')" :level="3">
        {{ t("customers.noPaymentsMore", { name: customer.name }) }}
      </EmptyState>
    </div>
  </div>
</template>
