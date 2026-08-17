<!-- SPDX-License-Identifier: Apache-2.0 -->
<script setup lang="ts">
import { computed } from "vue";
import { useI18n } from "vue-i18n";
import { RouterLink, useRouter, type RouteLocationRaw } from "vue-router";

import KpiTile from "@/components/KpiTile.vue";
import HoursUsed from "@/features/projects/components/HoursUsed.vue";
import { useProjectWords } from "@/features/projects/composables/useProjectWords";
import type { Time, TimeProject } from "@/features/reports/api";
import { useReportWords } from "@/features/reports/composables/useReportWords";
import { useAdminSessionStore } from "@/stores/adminSession";

// Time, as drawn: the hours the team logged this week and what share of them is billable, which opens the team's week
// for the roles that log time; what the billable time of projects by the hour still to invoice comes to, as the
// Projects page says it, which opens the projects; and what the invoices sent this year billed of time, in how many
// hours, and of fixed prices' milestones. Then the projects in the currency, those under way and those done this year,
// each with the hours logged on it, its budget and how much of it is used, what of its time is still to invoice and
// what its invoices billed, each opening its project; and each person's billable share of the week.
const props = defineProps<{ report: Time }>();
const { t } = useI18n();
const words = useReportWords();
const work = useProjectWords();
const router = useRouter();
const session = useAdminSessionStore();

const say = (minor: number): string => words.amount(minor, props.report.currency);

const tiles = computed(() => {
  const r = props.report;
  return [
    {
      label: t("reports.time.logged"),
      value: work.hours(r.minutes),
      sub: t("reports.time.loggedSub", { hours: work.hours(r.billable), share: words.share(r.billable, r.minutes) }),
      icon: "stopwatch",
      to: session.can("time.log") ? { name: "admin-time" } : null,
    },
    {
      label: t("reports.time.notInvoiced"),
      value: say(r.not_invoiced),
      sub: t("reports.time.notInvoicedSub", { hours: work.hours(r.unbilled) }),
      icon: "hourglass-split",
      to: { name: "admin-projects" },
    },
    {
      label: t("reports.time.fromTime"),
      value: say(r.from_time),
      sub: t("reports.time.fromTimeSub", { hours: work.hours(r.from_time_minutes) }),
      icon: "receipt",
    },
    {
      label: t("reports.time.milestones"),
      value: say(r.milestones),
      sub: t("reports.time.milestonesSub"),
      icon: "flag",
    },
  ];
});

// billed is the share of a person's week that is billable, as a whole percentage: the server lists only those who
// logged time this week.
const billed = (p: Time["people"][number]): number => Math.round((p.billable / p.minutes) * 100);

const opening = (p: TimeProject): RouteLocationRaw => ({ name: "admin-project", params: { id: String(p.id) } });

// A click anywhere on a row opens its project, but a click on the link in it is the link's own.
function open(p: TimeProject, event: MouseEvent): void {
  if (!(event.target as Element).closest("a, button")) {
    void router.push(opening(p));
  }
}
</script>

<template>
  <div class="bc-kpis">
    <KpiTile v-for="tile in tiles" :key="tile.label" v-bind="tile" />
  </div>
  <div class="row g-4 mt-0">
    <div class="col-xl-8">
      <div class="card" data-test="projects">
        <div class="card-header">
          <div class="min-w-0">
            <h2>{{ t("reports.time.projects") }}</h2>
          </div>
        </div>
        <div class="table-responsive">
          <table class="table table-hover align-middle mb-0 bc-rows-open">
            <thead>
              <tr>
                <th scope="col">{{ t("reports.time.project") }}</th>
                <th scope="col" class="bc-money">{{ t("reports.time.loggedHead") }}</th>
                <th scope="col" class="bc-money d-none d-md-table-cell">{{ t("reports.time.budget") }}</th>
                <th scope="col" class="d-none d-sm-table-cell">{{ t("reports.time.used") }}</th>
                <th scope="col" class="bc-money">{{ t("reports.time.notInvoicedHead") }}</th>
                <th scope="col" class="bc-money d-none d-lg-table-cell">{{ t("reports.time.invoiced") }}</th>
              </tr>
            </thead>
            <tbody>
              <tr v-if="report.projects.length === 0">
                <td colspan="6" class="text-body-secondary">
                  {{ t("reports.time.noProjects", { currency: report.currency }) }}
                </td>
              </tr>
              <tr v-for="p in report.projects" :key="p.id" @click="open(p, $event)">
                <td>
                  <RouterLink :to="opening(p)" class="fw-semibold text-reset text-decoration-none">{{
                    p.name
                  }}</RouterLink><span class="bc-cell-sub">{{ p.customer || t("reports.time.internal") }}</span>
                </td>
                <td class="bc-money">{{ work.hours(p.logged) }}</td>
                <td class="bc-money d-none d-md-table-cell">
                  <template v-if="p.budget !== null">{{ work.hours(p.budget) }}</template>
                  <span v-else class="text-body-secondary">{{ t("reports.none") }}</span>
                </td>
                <td class="d-none d-sm-table-cell">
                  <div v-if="p.budget !== null" class="bc-work-meter">
                    <HoursUsed :logged="p.logged" :budget="p.budget" :height="6" />
                  </div>
                  <span v-else class="text-body-secondary">{{ t("reports.none") }}</span>
                </td>
                <td class="bc-money">
                  <template v-if="p.not_invoiced !== null">{{ say(p.not_invoiced) }}</template>
                  <span v-else class="text-body-secondary">{{ t("reports.none") }}</span>
                </td>
                <td class="bc-money d-none d-lg-table-cell">
                  <template v-if="p.invoiced !== null">{{ say(p.invoiced) }}</template>
                  <span v-else class="text-body-secondary">{{ t("reports.none") }}</span>
                </td>
              </tr>
            </tbody>
          </table>
        </div>
      </div>
    </div>
    <div class="col-xl-4">
      <div class="card" data-test="share">
        <div class="card-header">
          <div class="min-w-0">
            <h2>{{ t("reports.time.share") }}</h2>
            <p class="bc-sub">{{ t("reports.time.shareSub") }}</p>
          </div>
        </div>
        <div class="card-body">
          <p v-if="report.people.length === 0" class="text-body-secondary mb-0">{{ t("reports.time.nobody") }}</p>
          <div v-else class="vstack gap-3">
            <div v-for="p in report.people" :key="p.name">
              <div class="d-flex justify-content-between gap-2 small mb-1">
                <span class="fw-semibold">{{ p.name }}</span><span class="bc-num text-body-secondary">{{
                  t("reports.time.shareOf", {
                    share: words.share(p.billable, p.minutes),
                    billable: work.qty(p.billable),
                    hours: work.hours(p.minutes),
                  })
                }}</span>
              </div>
              <div
                class="progress"
                role="progressbar"
                :aria-label="t('reports.time.shareLabel', { name: p.name })"
                :aria-valuenow="billed(p)"
                aria-valuemin="0"
                aria-valuemax="100"
                style="height: 6px"
              >
                <div class="progress-bar" :style="{ width: `${billed(p)}%` }"></div>
              </div>
            </div>
          </div>
        </div>
      </div>
    </div>
  </div>
</template>
