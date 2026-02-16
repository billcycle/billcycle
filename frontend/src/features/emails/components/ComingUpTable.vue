<!-- SPDX-License-Identifier: Apache-2.0 -->
<script setup lang="ts">
import { computed } from "vue";
import { useI18n } from "vue-i18n";
import { RouterLink, useRouter, type RouteLocationRaw } from "vue-router";

import type { ComingUp } from "@/features/emails/api";
import { useAdminSessionStore } from "@/stores/adminSession";
import { wallTime } from "@/utils/dates";
import { money } from "@/utils/money";

// What BillCycle will send in the next 14 days, as the drawing's Coming up lists it: when each goes, what it is, who
// it is to and what for, and how many emails it sends. So far that is the invoices scheduled to be sent, each at a day
// and a time where the business is. A scheduled invoice opens its draft in the editor, for a role that may write one;
// what it is is the link to it, for the keyboard. On a phone who it is to moves under what it is, and the count goes.
defineProps<{ items: ComingUp[] }>();
const { t, locale } = useI18n();
const router = useRouter();
const session = useAdminSessionStore();

const opens = computed(() => session.can("documents.write"));
const opening = (c: ComingUp): RouteLocationRaw | null =>
  opens.value ? { name: "admin-invoice-draft", params: { id: String(c.draft_id) } } : null;

// Who and what a scheduled invoice is: "Kestrel Law, Website redesign, $2,274.12".
function who(c: ComingUp): string {
  const total = money(c.total, c.currency, locale.value);
  return c.title
    ? t("emails.comingInvoice", { customer: c.customer.name, title: c.title, total })
    : t("emails.comingInvoiceUntitled", { customer: c.customer.name, total });
}

// A click anywhere on a row opens it, but a click on the link in it is the link's own.
function open(c: ComingUp, event: MouseEvent): void {
  const to = opening(c);
  if (to && !(event.target as Element).closest("a, button")) {
    void router.push(to);
  }
}
</script>

<template>
  <div class="table-responsive">
    <table class="table table-hover align-middle mb-0" :class="{ 'bc-rows-open': opens }">
      <thead>
        <tr>
          <th scope="col">{{ t("emails.comingWhen") }}</th>
          <th scope="col">{{ t("emails.comingWhat") }}</th>
          <th scope="col" class="d-none d-md-table-cell">{{ t("emails.comingWho") }}</th>
          <th scope="col" class="bc-money d-none d-sm-table-cell">{{ t("emails.comingEmails") }}</th>
        </tr>
      </thead>
      <tbody>
        <tr v-for="c in items" :key="`${c.kind}-${c.draft_id}`" @click="open(c, $event)">
          <td>
            <span class="bc-num text-nowrap">{{ wallTime(c.local) }}</span>
          </td>
          <td>
            <component
              :is="opening(c) ? RouterLink : 'span'"
              :to="opening(c) ?? undefined"
              class="fw-semibold text-reset text-decoration-none"
              >{{ t(`emails.coming.${c.kind}`) }}</component
            >
            <span class="bc-cell-sub d-md-none">{{ who(c) }}</span>
          </td>
          <td class="d-none d-md-table-cell">{{ who(c) }}</td>
          <td class="bc-money d-none d-sm-table-cell">{{ t("emails.comingCount", { n: c.emails }, c.emails) }}</td>
        </tr>
      </tbody>
    </table>
  </div>
</template>
