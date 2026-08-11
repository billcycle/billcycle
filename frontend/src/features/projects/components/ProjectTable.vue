<!-- SPDX-License-Identifier: Apache-2.0 -->
<script setup lang="ts">
import { useI18n } from "vue-i18n";
import { RouterLink, useRouter } from "vue-router";

import OrgTile from "@/components/OrgTile.vue";
import StaffAvatar from "@/components/StaffAvatar.vue";
import StatusBadge from "@/components/StatusBadge.vue";
import type { Project } from "@/features/projects/api";
import HoursUsed from "@/features/projects/components/HoursUsed.vue";
import { useProjectWords } from "@/features/projects/composables/useProjectWords";
import { calendarDay } from "@/utils/dates";

// A list of projects, as the drawing's: the project, with its customer's tile and name under it, or the house's for
// the business's own; how it is billed; the hours logged of its budget, over a bar of them, amber once past it, or the
// hours alone for a project with no budget; what a fixed price's milestones still have to invoice, and in how many; the
// day it is due; who leads it; and where it stands. On a phone the list keeps the project, what is left to invoice and
// the status, and says under the customer that one is done; the billing, the hours and the lead fold away from
// narrower screens, as drawn. A row opens the project's page; its name is the link to it, for the keyboard.
//
// What the time of a project by the hour has still to invoice waits for time to be invoiced: until then such a project
// has a dash to invoice, as an internal one has.
defineProps<{ projects: Project[]; empty: string }>();
const { t } = useI18n();
const words = useProjectWords();
const router = useRouter();

const to = (p: Project) => ({ name: "admin-project", params: { id: String(p.id) } });

// A click anywhere on a row opens it, but a click on the link in it is the link's.
function open(p: Project, event: MouseEvent): void {
  if (!(event.target as Element).closest("a, button, input")) {
    void router.push(to(p));
  }
}
</script>

<template>
  <div class="table-responsive">
    <table class="table table-hover align-middle mb-0 bc-rows-open">
      <thead>
        <tr>
          <th scope="col">{{ t("projects.project") }}</th>
          <th scope="col" class="d-none d-lg-table-cell">{{ t("projects.billing") }}</th>
          <th scope="col" class="d-none d-md-table-cell">{{ t("projects.hoursColumn") }}</th>
          <th scope="col" class="bc-money">{{ t("projects.toInvoiceColumn") }}</th>
          <th scope="col" class="d-none d-sm-table-cell">{{ t("projects.due") }}</th>
          <th scope="col" class="d-none d-xl-table-cell">{{ t("projects.lead") }}</th>
          <th scope="col" class="d-none d-sm-table-cell">{{ t("projects.status") }}</th>
        </tr>
      </thead>
      <tbody>
        <tr v-for="p in projects" :key="p.id" @click="open(p, $event)">
          <td>
            <span class="d-inline-flex align-items-center gap-2">
              <span class="d-none d-sm-inline-flex">
                <OrgTile v-if="p.customer" :name="p.customer.name" />
                <span v-else class="bc-org" aria-hidden="true"><i class="bi bi-house-gear"></i></span>
              </span>
              <span class="min-w-0">
                <RouterLink :to="to(p)" class="fw-semibold text-reset text-decoration-none">{{ p.name }}</RouterLink>
                <span class="bc-cell-sub"
                  >{{ p.customer ? p.customer.name : t("projects.internal") }}
                  <span v-if="p.status === 'done'" class="d-sm-none">{{ t("projects.isDone") }}</span></span
                >
              </span>
            </span>
          </td>
          <td class="d-none d-lg-table-cell">
            <span class="small">{{ words.billing(p) }}</span>
          </td>
          <td class="d-none d-md-table-cell">
            <div v-if="p.budget_minutes" class="bc-work-meter">
              <div class="small bc-num mb-1">
                {{
                  t("projects.hoursOf", { logged: words.qty(p.logged_minutes), budget: words.hours(p.budget_minutes) })
                }}
                <span v-if="p.logged_minutes > p.budget_minutes" class="text-warning-emphasis">{{
                  t("projects.over", { hours: words.hours(p.logged_minutes - p.budget_minutes) })
                }}</span>
              </div>
              <HoursUsed :logged="p.logged_minutes" :budget="p.budget_minutes" :height="6" />
            </div>
            <template v-else>
              <span class="small bc-num">{{ words.hours(p.logged_minutes) }}</span><span class="bc-cell-sub">{{
                t("projects.noBudget")
              }}</span>
            </template>
          </td>
          <td v-if="p.billing === 'fixed'" class="bc-money">
            {{ words.amount(p.to_invoice, p.currency)
            }}<span class="bc-cell-sub">{{
              t("projects.milestonesLeft", { n: p.milestones_left }, p.milestones_left)
            }}</span>
          </td>
          <td v-else class="bc-money">
            <span class="text-body-secondary">{{ t("projects.nothing") }}</span>
          </td>
          <td class="d-none d-sm-table-cell">
            <span v-if="p.due_on" class="bc-num text-nowrap">{{ calendarDay(p.due_on) }}</span>
            <span v-else class="text-body-secondary">{{ t("projects.nothing") }}</span>
          </td>
          <td class="d-none d-xl-table-cell">
            <span v-if="p.lead" class="d-inline-flex align-items-center gap-2"
              ><StaffAvatar :name="p.lead.name" /><span class="text-nowrap">{{ p.lead.name }}</span></span
            >
            <span v-else class="text-body-secondary">{{ t("projects.nothing") }}</span>
          </td>
          <td class="d-none d-sm-table-cell">
            <StatusBadge :tone="words.tone(p.status)">{{ words.status(p.status) }}</StatusBadge>
          </td>
        </tr>
        <tr v-if="projects.length === 0">
          <td colspan="7" class="text-center text-body-secondary py-4">{{ empty }}</td>
        </tr>
      </tbody>
    </table>
  </div>
</template>
