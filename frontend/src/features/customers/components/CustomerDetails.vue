<!-- SPDX-License-Identifier: Apache-2.0 -->
<script setup lang="ts">
import { computed } from "vue";
import { useI18n } from "vue-i18n";
import { RouterLink } from "vue-router";

import type { Customer } from "@/features/customers/api";
import { useCustomerWords } from "@/features/customers/composables/useCustomerWords";

// A customer's details, on their page: who to deal with, where they are, how they are billed, and who their invoices
// go to, with Edit for whoever may change them (canEdit). The phone and the tax ID show when there are any. Sales tax,
// reminders and the portal join as each is built; autopay, late fees and custom fields with theirs.
const props = defineProps<{ customer: Customer; canEdit: boolean }>();
const { t } = useI18n();
const words = useCustomerWords();

const address = computed(() => words.addressLines(props.customer));
</script>

<template>
  <div class="card">
    <div class="card-header">
      <div class="min-w-0">
        <h2>{{ t("customers.details") }}</h2>
      </div>
      <div v-if="canEdit" class="bc-acts">
        <RouterLink
          :to="{ name: 'admin-customer-edit', params: { slug: customer.slug } }"
          class="btn btn-sm btn-outline-secondary d-inline-flex align-items-center gap-1"
        >
          <i class="bi bi-pencil" aria-hidden="true"></i>{{ t("customers.edit") }}
        </RouterLink>
      </div>
    </div>
    <div class="card-body">
      <dl class="bc-dl">
        <dt>{{ t("customers.contact") }}</dt>
        <dd>
          <template v-if="customer.contact">{{ customer.contact }}</template>
          <span v-else class="text-body-secondary">{{ t("customers.nothing") }}</span>
        </dd>
        <template v-if="customer.phone">
          <dt>{{ t("customers.phone") }}</dt>
          <dd>{{ customer.phone }}</dd>
        </template>
        <dt>{{ t("customers.address") }}</dt>
        <dd>
          <template v-if="address.length > 0">
            <span v-for="line in address" :key="line" class="d-block">{{ line }}</span>
          </template>
          <span v-else class="text-body-secondary">{{ t("customers.nothing") }}</span>
        </dd>
        <template v-if="customer.tax_id">
          <dt>{{ t("customers.taxId") }}</dt>
          <dd>{{ customer.tax_id }}</dd>
        </template>
        <dt>{{ t("customers.terms") }}</dt>
        <dd>{{ words.terms(customer.terms_days) }}</dd>
        <dt>{{ t("customers.currency") }}</dt>
        <dd>{{ words.currency(customer.currency) }}</dd>
        <dt>{{ t("customers.language") }}</dt>
        <dd>{{ words.language(customer.language) }}</dd>
      </dl>
      <hr />
      <div class="bc-label mb-2">{{ t("customers.sendTo") }}</div>
      <div class="small">
        <span v-for="to in customer.send_to" :key="to" class="d-block text-break">{{ to }}</span>
      </div>
    </div>
  </div>
</template>
