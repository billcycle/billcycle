<!-- SPDX-License-Identifier: Apache-2.0 -->
<script setup lang="ts">
import { computed, ref } from "vue";
import { useI18n } from "vue-i18n";
import { RouterLink } from "vue-router";

import BaseFigure from "@/components/BaseFigure.vue";
import StepsChart from "@/components/StepsChart.vue";
import { customerStatement, type Account, type Owed, type SentStatement } from "@/features/customers/api";
import SendStatementModal from "@/features/customers/components/SendStatementModal.vue";
import { calendarDay } from "@/utils/dates";
import { money } from "@/utils/money";

// The Overview's first card, as the drawing's: what the customer owes, the page's one large figure, in their own
// currency, with a line for each other currency they owe in, as nothing is converted; how many invoices are open, when
// the next falls due and what is overdue; Record a payment, which starts one from them, for the roles that record
// payments while they are not archived (record); and Send a statement, which emails them theirs from a window, for the
// roles that send invoices (send), saying so once it has gone (sent). Any other role opens it instead, from the start
// of last month as its PDF, as the Invoices tab's Statement does. Beside it, their balance over the last twelve months,
// drawn as the portal draws it, with the drawing's words under it.
const props = defineProps<{ slug: string; name: string; account: Account; record: boolean; send: boolean }>();
defineEmits<{ sent: [statement: SentStatement] }>();
const { t, locale } = useI18n();
const sending = ref(false);

const amount = (o: Owed): string => money(o.total, o.currency, locale.value);
const figure = computed(() => amount(props.account.owed[0] ?? { currency: props.account.currency, total: 0 }));
const others = computed(() => props.account.owed.slice(1).map(amount));
const line = computed(() => {
  const a = props.account;
  const parts = [t("customers.openInvoices", { n: a.open.length }, a.open.length)];
  if (a.next_due) {
    parts.push(t("customers.nextDue", { day: calendarDay(a.next_due) }));
  }
  parts.push(
    a.late.length > 0
      ? t("customers.overdueLine", { amount: a.late.map(amount).join(" + ") })
      : t("customers.nothingLate"),
  );
  return parts.join(" · ");
});
</script>

<template>
  <div class="card">
    <div class="card-body">
      <div class="row g-4 align-items-center">
        <div class="col-md-7">
          <div class="bc-label">{{ t("customers.balanceDue") }}</div>
          <BaseFigure :said="figure" />
          <div v-for="other in others" :key="other" class="small text-body-secondary">
            {{ t("customers.plus", { amount: other }) }}
          </div>
          <p class="small text-body-secondary mt-1 mb-3">{{ line }}</p>
          <div class="d-flex flex-wrap gap-2">
            <RouterLink
              v-if="record"
              :to="{ name: 'admin-payment-new', query: { customer: slug } }"
              class="btn btn-sm btn-primary d-inline-flex align-items-center gap-2"
            >
              <i class="bi bi-cash-coin" aria-hidden="true"></i>{{ t("customers.recordPayment") }}
            </RouterLink>
            <button
              v-if="send"
              type="button"
              class="btn btn-sm btn-outline-secondary d-inline-flex align-items-center gap-2"
              @click="sending = true"
            >
              <i class="bi bi-file-earmark-text" aria-hidden="true"></i>{{ t("customers.statements.button") }}
            </button>
            <a
              v-else
              :href="customerStatement(slug)"
              target="_blank"
              rel="noopener"
              class="btn btn-sm btn-outline-secondary d-inline-flex align-items-center gap-2"
            >
              <i class="bi bi-file-earmark-text" aria-hidden="true"></i>{{ t("customers.statement") }}
            </a>
          </div>
        </div>
        <div class="col-md-5">
          <StepsChart
            :history="account.history"
            :currency="account.currency"
            :label="t('customers.balanceChart')"
            :height="120"
          />
          <p class="small text-body-secondary mb-0 mt-1">{{ t("customers.balanceCaption") }}</p>
        </div>
      </div>
    </div>
    <SendStatementModal
      v-if="send"
      v-model:open="sending"
      :slug="slug"
      :customer="name"
      @sent="$emit('sent', $event)"
    />
  </div>
</template>
