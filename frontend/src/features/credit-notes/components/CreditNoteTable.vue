<!-- SPDX-License-Identifier: Apache-2.0 -->
<script setup lang="ts">
import { useI18n } from "vue-i18n";
import { RouterLink, useRouter } from "vue-router";

import OrgTile from "@/components/OrgTile.vue";
import StatusBadge from "@/components/StatusBadge.vue";
import type { Listed } from "@/features/credit-notes/api";
import { useCreditNoteWords } from "@/features/credit-notes/composables/useCreditNoteWords";
import { calendarDay } from "@/utils/dates";

// A list of credit notes, as the drawing's: each by its number, with why it was given under it, or on a phone whose it
// is; its customer; the day it was issued; where its credit went; what it credits with its tax; and where it stands. On
// a phone the list keeps the number, the amount and the status, and Where it went shows on a wide screen. A row opens
// the credit note; its number is the link to it, for the keyboard. A customer's own list leaves the customer out.
withDefaults(defineProps<{ notes: Listed[]; empty: string; customer?: boolean }>(), { customer: true });
const { t } = useI18n();
const words = useCreditNoteWords();
const router = useRouter();

const to = (n: Listed) => ({ name: "admin-credit-note", params: { number: n.number } });

// A click anywhere on a row opens it, but a click on the link in it is the link's.
function open(n: Listed, event: MouseEvent): void {
  if (!(event.target as Element).closest("a, button, input")) {
    void router.push(to(n));
  }
}
</script>

<template>
  <div class="table-responsive">
    <table class="table table-hover align-middle mb-0 bc-rows-open">
      <thead>
        <tr>
          <th scope="col">{{ t("creditNotes.number") }}</th>
          <th v-if="customer" scope="col" class="d-none d-md-table-cell">{{ t("creditNotes.customer") }}</th>
          <th scope="col" class="d-none d-md-table-cell">{{ t("creditNotes.issuedOn") }}</th>
          <th scope="col" class="d-none d-lg-table-cell">{{ t("creditNotes.where") }}</th>
          <th scope="col" class="bc-money">{{ t("creditNotes.amount") }}</th>
          <th scope="col">{{ t("creditNotes.status") }}</th>
        </tr>
      </thead>
      <tbody>
        <tr v-for="n in notes" :key="n.number" @click="open(n, $event)">
          <td>
            <RouterLink :to="to(n)" class="fw-semibold text-reset text-decoration-none"
              ><span class="text-nowrap">{{ n.number }}</span></RouterLink
            >
            <span class="bc-cell-sub"
              ><span :class="{ 'd-none d-md-inline': customer }">{{ n.reason }}</span
              ><span v-if="customer" class="d-md-none">{{ n.customer.name }}</span></span
            >
          </td>
          <td v-if="customer" class="d-none d-md-table-cell">
            <span class="d-inline-flex align-items-center gap-2">
              <OrgTile :name="n.customer.name" />
              <span class="min-w-0">{{ n.customer.name }}</span>
            </span>
          </td>
          <td class="d-none d-md-table-cell">
            <span class="bc-num">{{ calendarDay(n.issued_on) }}</span>
          </td>
          <td class="d-none d-lg-table-cell">
            {{ words.where(n).line }}<span class="bc-cell-sub">{{ words.where(n).sub }}</span>
          </td>
          <td class="bc-money">{{ words.amount(n.total, n.currency) }}</td>
          <td>
            <StatusBadge :tone="words.tone(n.status)">{{ words.status(n.status) }}</StatusBadge>
          </td>
        </tr>
        <tr v-if="notes.length === 0">
          <td :colspan="customer ? 6 : 5" class="text-center text-body-secondary py-4">{{ empty }}</td>
        </tr>
      </tbody>
    </table>
  </div>
</template>
