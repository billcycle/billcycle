<!-- SPDX-License-Identifier: Apache-2.0 -->
<script setup lang="ts">
import { computed } from "vue";
import { useI18n } from "vue-i18n";
import { RouterLink } from "vue-router";

import type { Overdue } from "@/features/projects/api";
import { money } from "@/utils/money";

// What a project's customer owes past due, as drawn over a fixed price's page, before more of their work is invoiced:
// how much, on which invoice and how late, or on how many with the oldest of them, and that it is worth settling
// before the next milestone, or more time, is invoiced. On the page, Open leads to the invoice longest overdue; in
// Invoice unbilled time, which a link would leave, it is said without one.
const props = withDefaults(
  defineProps<{
    customer: string;
    overdue: Overdue;
    currency: string;
    // What is about to be invoiced: a fixed price's milestones, or time.
    of: "milestone" | "time";
    open?: boolean;
  }>(),
  { open: false },
);
const { t, locale } = useI18n();

const on = computed(() => {
  const o = props.overdue;
  return o.count > 1
    ? t("projects.overdue.onMany", { invoices: o.count, number: o.number, days: o.days }, o.days)
    : t("projects.overdue.on", { number: o.number, days: o.days }, o.days);
});
</script>

<template>
  <div
    class="alert alert-warning d-flex gap-2 align-items-start mb-3"
    :class="{ 'bc-alert-acts': open }"
    role="alert"
    data-test="overdue"
  >
    <i class="bi bi-exclamation-triangle-fill flex-none mt-1" aria-hidden="true"></i>
    <div class="flex-grow-1 min-w-0">
      <b>{{ t("projects.overdue.lead", { customer, amount: money(overdue.amount, currency, locale) }) }}</b>
      {{ on }}
      {{ of === "milestone" ? t("projects.overdue.beforeMilestone") : t("projects.overdue.beforeTime") }}
    </div>
    <div v-if="open" class="flex-none d-flex flex-wrap gap-2 bc-alert-act">
      <RouterLink
        :to="{ name: 'admin-invoice', params: { number: overdue.number } }"
        class="btn btn-sm btn-outline-secondary"
        >{{ t("projects.overdue.open") }}</RouterLink
      >
    </div>
  </div>
</template>
