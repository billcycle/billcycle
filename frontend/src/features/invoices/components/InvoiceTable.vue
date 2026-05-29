<!-- SPDX-License-Identifier: Apache-2.0 -->
<script setup lang="ts">
import { computed } from "vue";
import { useI18n } from "vue-i18n";
import { RouterLink, useRouter, type RouteLocationRaw } from "vue-router";

import OrgTile from "@/components/OrgTile.vue";
import StatusBadge from "@/components/StatusBadge.vue";
import type { Listed } from "@/features/invoices/api";
import { useInvoiceWords } from "@/features/invoices/composables/useInvoiceWords";
import { partPaid, stamped } from "@/features/invoices/paid";
import { useAdminSessionStore } from "@/stores/adminSession";
import { calendarDay, daysApart, fromToday, wallTime } from "@/utils/dates";

// A list of invoices, as the drawing's: each one's number, or that a draft has none yet, with what it is for under it;
// who it is to; the days it was dated and is due; its total; what is left to pay; and where it stands. On a phone the
// list keeps the invoice, the balance and the status, and the line under the number names the customer instead. A
// customer's own list (withCustomer false) has no customer column, and its second line is always what it is for.
//
// A draft is due nothing until it is sent, so its due day is a dash; its balance is its total, as the drawing has it.
// An invoice sent owes what payments have left of it, and a balance of nothing is muted, as the drawing's paid rows
// are. An overdue invoice says under its due day how late it is; one a bank payment is clearing towards says so there
// in blue, keeping its status and its whole balance until the bank confirms it; and on a customer's own list one still
// to fall due says how soon, as the drawing's customer page has it; a void one owes nothing, so its balance is a dash.
// Each is badged with where it stands, one due that payments have paid some of as Part paid: a draft scheduled to be
// sent as scheduled, with when it goes under the badge, and one that could not be sent as scheduled says so. One that
// autopay charges, has charged or is trying is marked so beside its badge, muted, as the drawing marks the invoices its
// subscriptions issue a customer on autopay, wider than a phone; once autopay stopped charging it, it is not. A row
// opens the invoice: a sent one on its own page, and a draft in the editor, for a role that may write one, but for the
// deposit a quote holds, which is changed with the quote and opens it. The number is the link to it, for the keyboard.
//
// The list of every invoice (choosing) has the drawing's boxes for choosing several, by their IDs (chosen), with one in
// the head that chooses every one listed, or none once all are; it shows that some are when some are. A box is the box's
// own, not the row's to open. A chosen row is shaded. On a phone the boxes fold away, as the drawing has them.
const props = withDefaults(
  defineProps<{ invoices: Listed[]; empty: string; withCustomer?: boolean; today?: string; choosing?: boolean }>(),
  {
    withCustomer: true,
    today: "",
    choosing: false,
  },
);
const chosen = defineModel<number[]>("chosen", { default: () => [] });
const { t } = useI18n();
const words = useInvoiceWords();
const router = useRouter();
const session = useAdminSessionStore();

function opening(inv: Listed): RouteLocationRaw | null {
  if (inv.status !== "draft") {
    return { name: "admin-invoice", params: { number: inv.number } };
  }
  if (inv.held_by) {
    return { name: "admin-quote", params: { number: inv.held_by } };
  }
  return session.can("documents.write") ? { name: "admin-invoice-draft", params: { id: String(inv.id) } } : null;
}

// Whether autopay charges the invoice, has charged it or is trying it, for its mark.
const byAutopay = (inv: Listed): boolean => inv.autopay !== "" && inv.autopay !== "stopped";

// How many days late an overdue invoice is, counted from its due day to the business's today, which the list is sent.
// owed is what the balance column shows: a draft's total, since nothing has been paid on it, and otherwise what is left.
const owed = (inv: Listed): number => (inv.status === "draft" ? inv.total : inv.balance);
const late = (inv: Listed): number =>
  inv.status === "overdue" && props.today ? Math.max(1, daysApart(inv.due_on, props.today)) : 0;
// How soon an invoice still to fall due is due, on a customer's own list: "in 12 days".
const soon = (inv: Listed): string =>
  inv.status === "due" && !props.withCustomer && props.today ? fromToday(inv.due_on, props.today) : "";

// A click anywhere on a row opens it, but a click on the link or the box in it is theirs.
function open(inv: Listed, event: MouseEvent): void {
  const to = opening(inv);
  if (to && !(event.target as Element).closest("a, button, input")) {
    void router.push(to);
  }
}

const all = computed(() => props.invoices.length > 0 && props.invoices.every((inv) => chosen.value.includes(inv.id)));
const some = computed(() => !all.value && props.invoices.some((inv) => chosen.value.includes(inv.id)));
function chooseAll(): void {
  chosen.value = all.value ? [] : props.invoices.map((inv) => inv.id);
}
</script>

<template>
  <div class="table-responsive">
    <table class="table table-hover align-middle mb-0 bc-rows-open">
      <thead>
        <tr>
          <th v-if="choosing" scope="col" class="text-center d-none d-md-table-cell">
            <input
              class="form-check-input"
              type="checkbox"
              :checked="all"
              :indeterminate="some"
              :aria-label="t('invoices.selectAll')"
              @change="chooseAll"
            />
          </th>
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
        <tr
          v-for="inv in invoices"
          :key="inv.id"
          :class="{ 'bc-picked': chosen.includes(inv.id) }"
          @click="open(inv, $event)"
        >
          <td v-if="choosing" class="text-center d-none d-md-table-cell">
            <input
              v-model="chosen"
              class="form-check-input"
              type="checkbox"
              :value="inv.id"
              :aria-label="inv.number ? t('invoices.select', { number: inv.number }) : t('invoices.selectDraft')"
            />
          </td>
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
            <span v-if="late(inv)" class="bc-cell-sub text-danger">{{
              t("invoices.daysLate", { n: late(inv) }, late(inv))
            }}</span>
            <span v-else-if="inv.clearing > 0" class="bc-cell-sub text-primary">{{
              t("invoices.paymentClearing")
            }}</span>
            <span v-else-if="soon(inv)" class="bc-cell-sub">{{ soon(inv) }}</span>
          </td>
          <td class="bc-money d-none d-lg-table-cell">{{ words.amount(inv.total, inv.currency) }}</td>
          <td class="bc-money">
            <span v-if="inv.status === 'void'" class="text-body-secondary">{{ t("invoices.nothing") }}</span>
            <span v-else :class="{ 'text-body-secondary': owed(inv) === 0 }">{{
              words.amount(owed(inv), inv.currency)
            }}</span>
          </td>
          <td>
            <template v-if="inv.schedule && !inv.schedule.failed_at">
              <StatusBadge tone="accent">{{ words.status("scheduled") }}</StatusBadge>
              <span class="bc-cell-sub text-nowrap">{{
                t("invoices.sends", { when: wallTime(inv.schedule.local) })
              }}</span>
            </template>
            <template v-else>
              <StatusBadge :status="stamped(inv.status)">{{
                partPaid(inv) ? words.status("partial") : words.status(inv.status)
              }}</StatusBadge>
              <span
                v-if="byAutopay(inv)"
                class="text-body-secondary d-none d-md-inline ms-1"
                :title="t('invoices.byAutopay')"
                data-test="by-autopay"
                ><i class="bi bi-arrow-repeat" aria-hidden="true"></i
                ><span class="visually-hidden">{{ t("invoices.byAutopay") }}</span></span
              >
              <span v-if="inv.schedule" class="bc-cell-sub text-danger">{{ t("invoices.notSent") }}</span>
            </template>
          </td>
        </tr>
        <tr v-if="invoices.length === 0">
          <td :colspan="(withCustomer ? 7 : 6) + (choosing ? 1 : 0)" class="text-center text-body-secondary py-4">
            {{ empty }}
          </td>
        </tr>
      </tbody>
    </table>
  </div>
</template>
