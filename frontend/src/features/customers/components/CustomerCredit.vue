<!-- SPDX-License-Identifier: Apache-2.0 -->
<script setup lang="ts">
import { computed } from "vue";
import { useI18n } from "vue-i18n";
import { RouterLink } from "vue-router";

import BasePager from "@/components/BasePager.vue";
import EmptyState from "@/components/EmptyState.vue";
import type { CreditNoteList } from "@/features/credit-notes/api";
import CreditNoteTable from "@/features/credit-notes/components/CreditNoteTable.vue";
import type { Customer } from "@/features/customers/api";
import type { Credit, CreditFrom } from "@/features/payments/api";
import { useAdminSessionStore } from "@/stores/adminSession";
import { calendarDay } from "@/utils/dates";
import { money } from "@/utils/money";

// A customer's Credit tab: their account credit, in a card of its own, and the credit notes issued to them, in another
// while there are any. With credit, each payment or credit note that holds some, the oldest first, the order it is
// spent in, by its number, which leads to it, with why a credit note was given under it; the day its money came in or it
// was issued, under the number on a phone; and how much of it is left; and what they come to, in the foot. Without any,
// the drawing's empty state, which says where credit comes from, and that they have no credit notes while they have
// none. Their credit notes follow, the latest first, a page at a time. New credit note starts one to them, for the
// roles that issue them, unless they are archived: in the empty state, as drawn, or in the Credit card's head.
const offset = defineModel<number>("offset", { required: true });
const props = defineProps<{ customer: Customer; credit: Credit; notes: CreditNoteList; limit: number }>();
const { t, locale } = useI18n();
const session = useAdminSessionStore();

const canIssue = computed(() => session.can("invoices.void") && !props.customer.archived_at);
const issue = computed(() => ({ name: "admin-credit-note-new", query: { customer: props.customer.slug } }));

const to = (f: CreditFrom) =>
  f.credit_note
    ? { name: "admin-credit-note", params: { number: f.number } }
    : { name: "admin-payment", params: { number: f.number } };
const day = (f: CreditFrom): string => calendarDay(f.credit_note ? f.issued_on : f.received_on);
</script>

<template>
  <div class="d-grid gap-4">
    <div class="card">
      <div class="card-header">
        <div class="min-w-0">
          <h2>{{ t("customers.accountCredit.title") }}</h2>
          <p v-if="credit.amount > 0" class="bc-sub">{{ t("customers.accountCredit.sub") }}</p>
        </div>
        <div v-if="credit.amount > 0 && canIssue" class="bc-acts">
          <RouterLink :to="issue" class="btn btn-sm btn-outline-secondary d-inline-flex align-items-center gap-2">
            <i class="bi bi-plus-lg" aria-hidden="true"></i>{{ t("creditNotes.new") }}
          </RouterLink>
        </div>
      </div>
      <div v-if="credit.amount > 0" class="table-responsive">
        <table class="table table-hover align-middle mb-0">
          <thead>
            <tr>
              <th scope="col">{{ t("customers.accountCredit.from") }}</th>
              <th scope="col" class="d-none d-md-table-cell">{{ t("customers.accountCredit.on") }}</th>
              <th scope="col" class="bc-money">{{ t("customers.accountCredit.credit") }}</th>
            </tr>
          </thead>
          <tbody>
            <tr v-for="f in credit.from" :key="f.number">
              <td>
                <RouterLink :to="to(f)" class="fw-semibold text-reset text-decoration-none text-nowrap">{{
                  f.number
                }}</RouterLink>
                <span v-if="f.credit_note" class="bc-cell-sub"
                  ><span class="d-md-none">{{ day(f) }} · </span>{{ f.reason }}</span
                >
                <span v-else class="bc-cell-sub d-md-none">{{ day(f) }}</span>
              </td>
              <td class="d-none d-md-table-cell">
                <span class="bc-num">{{ day(f) }}</span>
              </td>
              <td class="bc-money">{{ money(f.amount, credit.currency, locale) }}</td>
            </tr>
          </tbody>
          <tfoot class="bc-admin-foot">
            <tr>
              <td>{{ t("customers.accountCredit.total") }}</td>
              <td class="d-none d-md-table-cell"></td>
              <td class="bc-money fw-bold">{{ money(credit.amount, credit.currency, locale) }}</td>
            </tr>
          </tfoot>
        </table>
      </div>
      <div v-else class="card-body">
        <EmptyState :title="t('customers.accountCredit.none')" :level="3">
          {{
            t(notes.total > 0 ? "customers.accountCredit.noneButNotes" : "customers.accountCredit.noneMore", {
              name: customer.name,
            })
          }}
          <template v-if="canIssue" #actions>
            <RouterLink :to="issue" class="btn btn-outline-secondary d-inline-flex align-items-center gap-2">
              <i class="bi bi-plus-lg" aria-hidden="true"></i>{{ t("creditNotes.new") }}
            </RouterLink>
          </template>
        </EmptyState>
      </div>
    </div>

    <div v-if="notes.total > 0" class="card">
      <div class="card-header">
        <h2>{{ t("creditNotes.title") }}</h2>
      </div>
      <CreditNoteTable :notes="notes.items" :empty="t('creditNotes.none')" :customer="false" />
      <!-- The drawing's tabs end with their last row: the line under a list comes only past a page. -->
      <BasePager
        v-if="notes.total > limit"
        v-model:offset="offset"
        :total="notes.total"
        :limit="limit"
        what="creditNotes"
      />
    </div>
  </div>
</template>
