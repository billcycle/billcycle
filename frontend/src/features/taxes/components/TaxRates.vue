<!-- SPDX-License-Identifier: Apache-2.0 -->
<script setup lang="ts">
import { useI18n } from "vue-i18n";

import BaseChip from "@/components/BaseChip.vue";
import SettingsSection from "@/components/SettingsSection.vue";
import type { Rate } from "@/features/taxes/api";
import { useTaxWords } from "@/features/taxes/composables/useTaxWords";

// Settings › Taxes' named rates, for a business that charges one rate everywhere: the default first, which every
// customer's taxable lines take, then the others by name, kept for when one is made the default. The drawing's Exempt
// rate is how BillCycle always works, a customer marked exempt paying none, so it is a fixed row with nothing to edit.
// Whoever may only look sees no Edit and no Add a rate.
//
// This year is what Reports › Tax collected counts of this year: the invoices taxed at each rate, by its name, and the
// invoices the exempt customers were sent.
defineProps<{ rates: Rate[]; canChange: boolean; exemptInvoices: number }>();
const emit = defineEmits<{ add: []; edit: [rate: Rate] }>();
const { t } = useI18n();
const words = useTaxWords();
</script>

<template>
  <SettingsSection :title="t('taxes.rates')" :sub="t('taxes.ratesAbout')">
    <div class="table-responsive">
      <table class="table align-middle mb-0">
        <thead>
          <tr>
            <th scope="col">{{ t("taxes.name") }}</th>
            <th scope="col" class="bc-money">{{ t("taxes.rate") }}</th>
            <th scope="col" class="d-none d-md-table-cell">{{ t("taxes.appliesTo") }}</th>
            <th scope="col" class="d-none d-md-table-cell">{{ t("taxes.thisYear") }}</th>
            <th scope="col">
              <span class="visually-hidden">{{ t("taxes.actions") }}</span>
            </th>
          </tr>
        </thead>
        <tbody>
          <tr v-if="rates.length === 0">
            <td colspan="5" class="text-body-secondary">{{ t("taxes.noRates") }}</td>
          </tr>
          <tr v-for="r in rates" :key="r.id">
            <td>
              <span class="fw-semibold">{{ r.name }}</span>
              <template v-if="r.default"
                >&nbsp;<BaseChip tone="primary">{{ t("taxes.default") }}</BaseChip></template
              >
            </td>
            <td class="bc-money">{{ words.percent(r.rate) }}</td>
            <td class="d-none d-md-table-cell">
              {{ r.default ? t("taxes.appliesDefault") : t("taxes.appliesOther") }}
            </td>
            <td class="d-none d-md-table-cell">{{ t("taxes.invoices", { n: r.invoices }, r.invoices) }}</td>
            <td>
              <div v-if="canChange" class="text-end">
                <button
                  type="button"
                  class="btn btn-sm btn-outline-secondary"
                  :aria-label="t('taxes.editRate', { name: r.name })"
                  @click="emit('edit', r)"
                >
                  {{ t("taxes.edit") }}
                </button>
              </div>
            </td>
          </tr>
          <tr>
            <td>
              <span class="fw-semibold">{{ t("taxes.exemptRate") }}</span>
            </td>
            <td class="bc-money">{{ words.percent("0") }}</td>
            <td class="d-none d-md-table-cell">{{ t("taxes.appliesExempt") }}</td>
            <td class="d-none d-md-table-cell">{{ t("taxes.invoices", { n: exemptInvoices }, exemptInvoices) }}</td>
            <td></td>
          </tr>
        </tbody>
      </table>
    </div>
    <div v-if="canChange" class="bc-set-pad py-3 border-top">
      <button
        type="button"
        class="btn btn-sm btn-outline-secondary d-inline-flex align-items-center gap-2"
        @click="emit('add')"
      >
        <i class="bi bi-plus-lg" aria-hidden="true"></i>{{ t("taxes.addRate") }}
      </button>
    </div>
  </SettingsSection>
</template>
