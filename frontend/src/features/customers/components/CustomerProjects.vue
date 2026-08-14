<!-- SPDX-License-Identifier: Apache-2.0 -->
<script setup lang="ts">
import { useI18n } from "vue-i18n";
import { RouterLink } from "vue-router";

import EmptyState from "@/components/EmptyState.vue";
import StatusBadge from "@/components/StatusBadge.vue";
import type { Customer } from "@/features/customers/api";
import type { Project } from "@/features/projects/api";
import HoursUsed from "@/features/projects/components/HoursUsed.vue";
import { useProjectWords } from "@/features/projects/composables/useProjectWords";
import { useAdminSessionStore } from "@/stores/adminSession";
import { calendarDay } from "@/utils/dates";

// A customer's Projects tab: each project of theirs, those under way first, with where it stands, how it is billed,
// who leads it and when it is due, its name the way to its page, and under it the hours logged of its budget, over a
// bar of them, or the hours alone for a project with no budget, and beside them, for a project by the hour, its hours
// invoiced and those not yet. All projects opens the Projects page. A customer has a handful, so they are all on one
// card.
//
// A project by the hour with time on no invoice has Invoice unbilled time, for the roles that invoice time, which opens
// the project's window for it. The drawing has it beside a project with nothing left to invoice too; with nothing to
// choose, it is left out.
defineProps<{ customer: Customer; projects: Project[] }>();
const { t } = useI18n();
const words = useProjectWords();
const session = useAdminSessionStore();
const canInvoice = (p: Project): boolean =>
  session.can("time.invoice") && p.billing === "hourly" && p.unbilled_minutes > p.drafted_minutes;

// line is how one is billed, who leads it and when it is due, as the drawing has it: "By the hour at $125.00 · led by
// Priya Nair · due Feb 26". Nobody leading it, or no day, goes unsaid.
function line(p: Project): string {
  const billed =
    p.billing === "fixed"
      ? t("projects.customerTab.fixed", { price: words.amount(p.price, p.currency) })
      : t("projects.customerTab.hourly", { rate: words.amount(p.rate, p.currency) });
  return [
    billed,
    p.lead ? t("projects.customerTab.ledBy", { name: p.lead.name }) : "",
    p.due_on ? t("projects.customerTab.due", { day: calendarDay(p.due_on) }) : "",
  ]
    .filter(Boolean)
    .join(" · ");
}
</script>

<template>
  <div class="card">
    <div class="card-header">
      <div class="min-w-0">
        <h2>{{ t("projects.customerTab.title") }}</h2>
      </div>
      <div class="bc-acts">
        <RouterLink :to="{ name: 'admin-projects' }" class="btn btn-sm btn-outline-secondary">
          {{ t("projects.customerTab.all") }}
        </RouterLink>
      </div>
    </div>
    <div class="card-body">
      <div v-for="(p, i) in projects" :key="p.id" :class="{ 'border-top pt-3 mt-3': i > 0 }">
        <div class="d-flex flex-wrap align-items-start gap-3">
          <span class="bc-org" aria-hidden="true"><i class="bi bi-kanban"></i></span>
          <div class="flex-grow-1 min-w-0" style="flex-basis: 200px">
            <div class="d-flex flex-wrap align-items-center gap-2">
              <RouterLink :to="{ name: 'admin-project', params: { id: String(p.id) } }" class="fw-semibold">{{
                p.name
              }}</RouterLink>
              <StatusBadge :tone="words.tone(p.status)">{{ words.status(p.status) }}</StatusBadge>
            </div>
            <div class="small text-body-secondary">{{ line(p) }}</div>
          </div>
          <RouterLink
            v-if="canInvoice(p)"
            :to="{ name: 'admin-project', params: { id: String(p.id) }, query: { invoice: '1' } }"
            class="btn btn-sm btn-outline-secondary"
            >{{ t("projects.customerTab.invoiceTime") }}</RouterLink
          >
        </div>
        <div class="mt-3" data-test="hours">
          <HoursUsed v-if="p.budget_minutes" :logged="p.logged_minutes" :budget="p.budget_minutes" />
          <div
            class="d-flex flex-wrap justify-content-between gap-2 small text-body-secondary"
            :class="{ 'mt-2': p.budget_minutes }"
          >
            <span>{{
              p.budget_minutes
                ? t("projects.customerTab.loggedOf", {
                    logged: words.hours(p.logged_minutes),
                    budget: words.hours(p.budget_minutes),
                  })
                : t("projects.customerTab.loggedNone", { logged: words.hours(p.logged_minutes) })
            }}</span>
            <span v-if="p.billing === 'hourly'" data-test="invoiced">{{
              t("projects.customerTab.invoiced", {
                invoiced: words.hours(p.invoiced_minutes),
                notYet: words.hours(p.unbilled_minutes),
              })
            }}</span>
          </div>
        </div>
      </div>
      <EmptyState v-if="projects.length === 0" :title="t('projects.customerTab.none')" :level="3">
        {{ t("projects.customerTab.noneMore", { name: customer.name }) }}
      </EmptyState>
    </div>
  </div>
</template>
