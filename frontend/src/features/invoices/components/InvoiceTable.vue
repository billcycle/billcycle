<!-- SPDX-License-Identifier: Apache-2.0 -->
<script setup lang="ts">
import { useI18n } from "vue-i18n";
import { RouterLink, useRouter, type RouteLocationRaw } from "vue-router";

import OrgTile from "@/components/OrgTile.vue";
import StatusBadge from "@/components/StatusBadge.vue";
import type { Listed } from "@/features/invoices/api";
import { useInvoiceWords } from "@/features/invoices/composables/useInvoiceWords";
import { useAdminSessionStore } from "@/stores/adminSession";
import { calendarDay } from "@/utils/dates";

// A list of invoices, as the drawing's: each one's number, or that a draft has none yet, with what it is for under it;
// who it is to; the days it was dated and is due; its total; what is left to pay; and where it stands. On a phone the
// list keeps the invoice, the balance and the status, and the line under the number names the customer instead. A
// customer's own list (withCustomer false) has no customer column, and its second line is always what it is for.
//
// A draft is due nothing until it is sent, so its due day is a dash; its balance is its total, as the drawing has it,
// and so is an invoice sent's until payments are taken. A row opens the invoice, a draft in the editor, for a role
// that may write one: the number is the link to it, for the keyboard. An invoice sent opens on its own page, which
// joins with sending. The drawing's boxes for choosing several join with what can be done to several.
withDefaults(defineProps<{ invoices: Listed[]; empty: string; withCustomer?: boolean }>(), { withCustomer: true });
const { t } = useI18n();
const words = useInvoiceWords();
const router = useRouter();
const session = useAdminSessionStore();

const opening = (inv: Listed): RouteLocationRaw | null =>
  inv.status === "draft" && session.can("documents.write")
    ? { name: "admin-invoice-draft", params: { id: String(inv.id) } }
    : null;

// A click anywhere on a row opens it, but a click on the link in it is the link's own.
function open(inv: Listed, event: MouseEvent): void {
  const to = opening(inv);
  if (to && !(event.target as Element).closest("a, button")) {
    void router.push(to);
  }
}
</script>

<template>
  <div class="table-responsive">
    <table class="table table-hover align-middle mb-0 bc-rows-open">
      <thead>
        <tr>
          <th scope="col">{{ t("invoices.invoice") }}</th>
          <th v-if="withCustomer" scope="col" class="d-none d-md-table-cell">{{ t("invoices.customer") }}</th>
          <th scope="col" class="d-none d-md-table-cell">{{ t("invoices.issued") }}</th>
          <th scope="col" class="d-none d-md-table-cell">{{ t("invoices.due") }}</th>
          <th scope="col" class="bc-money d-none d-lg-table-cell">{{ t("invoices.total") }}</th>
          <th scope="col" class="bc-money">{{ t("invoices.balance") }}</th>
          <th scope="col">{{ t("invoices.status") }}</th>
        </tr>
      </thead>
      <tbody>
        <tr v-for="inv in invoices" :key="inv.id" @click="open(inv, $event)">
          <td>
            <component
              :is="opening(inv) ? RouterLink : 'span'"
              :to="opening(inv) ?? undefined"
              class="fw-semibold text-reset text-decoration-none"
            >
              <span v-if="inv.number" class="text-nowrap">{{ inv.number }}</span>
              <span v-else class="text-body-secondary">{{ t("invoices.noNumber") }}</span>
            </component>
            <span v-if="!withCustomer" class="bc-cell-sub">{{ inv.title }}</span>
            <span v-else class="bc-cell-sub"
              ><span class="d-none d-md-inline">{{ inv.title }}</span
              ><span class="d-md-none">{{ inv.customer.name }}</span></span
            >
          </td>
          <td v-if="withCustomer" class="d-none d-md-table-cell">
            <span class="d-inline-flex align-items-center gap-2">
              <OrgTile :name="inv.customer.name" />
              <span class="min-w-0">{{ inv.customer.name }}</span>
            </span>
          </td>
          <td class="d-none d-md-table-cell">
            <span class="bc-num">{{ calendarDay(inv.issued_on) }}</span>
          </td>
          <td class="d-none d-md-table-cell">
            <span class="bc-num">{{ inv.status === "draft" ? t("invoices.nothing") : calendarDay(inv.due_on) }}</span>
          </td>
          <td class="bc-money d-none d-lg-table-cell">{{ words.amount(inv.total, inv.currency) }}</td>
          <td class="bc-money">{{ words.amount(inv.total, inv.currency) }}</td>
          <td>
            <StatusBadge>{{ words.status(inv.status) }}</StatusBadge>
          </td>
        </tr>
        <tr v-if="invoices.length === 0">
          <td :colspan="withCustomer ? 7 : 6" class="text-center text-body-secondary py-4">{{ empty }}</td>
        </tr>
      </tbody>
    </table>
  </div>
</template>
