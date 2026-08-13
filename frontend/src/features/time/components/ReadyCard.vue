<!-- SPDX-License-Identifier: Apache-2.0 -->
<script setup lang="ts">
import { useI18n } from "vue-i18n";
import { RouterLink } from "vue-router";

import OrgTile from "@/components/OrgTile.vue";
import { useProjectWords } from "@/features/projects/composables/useProjectWords";
import type { Ready } from "@/features/time/api";
import { useAdminSessionStore } from "@/stores/adminSession";
import { calendarDay } from "@/utils/dates";

// Ready to invoice, as drawn: each project by the hour with billable time on no invoice, its hours and what they come
// to at its rate, with Invoice, which opens the project's Invoice unbilled time; then each with time on a draft, its
// hours and what the drafts come to, with Open draft, which opens the newest of them; and each fixed price's next
// milestone with a day, its amount and Open, which leads to the project. A role that may not invoice time, or write
// the draft, has Open in place of Invoice or Open draft. Projects leads to the list of them.
defineProps<{ ready: Ready[] }>();
const { t } = useI18n();
const words = useProjectWords();
const session = useAdminSessionStore();

const project = (r: Ready) => ({ name: "admin-project", params: { id: String(r.project.id) } });
// next is a row's button: where it leads, and what it says.
function next(r: Ready) {
  if (r.draft !== null && session.can("documents.write")) {
    return { to: { name: "admin-invoice-draft", params: { id: String(r.draft) } }, label: t("time.openDraft") };
  }
  if (!r.milestone && r.draft === null && session.can("time.invoice")) {
    return { to: { ...project(r), query: { invoice: "1" } }, label: t("time.invoice") };
  }
  return { to: project(r), label: t("time.open") };
}

// sub is the line under a project: "Kestrel Law · 9.25 h not invoiced"; "Copperline Logistics · Design milestone, Dec
// 15".
function sub(r: Ready): string {
  const customer = r.project.customer?.name ?? t("time.window.internal");
  if (r.milestone) {
    return t("time.milestoneOn", { customer, milestone: r.milestone.name, day: calendarDay(r.milestone.due_on) });
  }
  return r.draft !== null
    ? t("time.onDraft", { customer, hours: words.hours(r.minutes) })
    : t("time.notInvoiced", { customer, hours: words.hours(r.minutes) });
}
</script>

<template>
  <div class="card" data-test="ready">
    <div class="card-header">
      <div class="min-w-0">
        <h2>{{ t("time.ready") }}</h2>
        <p class="bc-sub">{{ t("time.readySub") }}</p>
      </div>
      <div class="bc-acts">
        <RouterLink :to="{ name: 'admin-projects' }" class="btn btn-sm btn-outline-secondary">{{
          t("time.projects")
        }}</RouterLink>
      </div>
    </div>
    <ul v-if="ready.length > 0" class="list-group list-group-flush">
      <li
        v-for="r in ready"
        :key="`${r.project.id}-${r.milestone?.id ?? 0}-${r.draft ?? 0}`"
        class="list-group-item d-flex align-items-center gap-3"
      >
        <OrgTile v-if="r.project.customer" :name="r.project.customer.name" />
        <span v-else class="bc-org" aria-hidden="true"><i class="bi bi-house-gear"></i></span>
        <div class="flex-grow-1 min-w-0">
          <div class="fw-semibold text-break">{{ r.project.name }}</div>
          <div class="small text-body-secondary">{{ sub(r) }}</div>
        </div>
        <div class="text-end flex-none">
          <div class="bc-money fw-semibold">{{ words.amount(r.amount, r.project.currency) }}</div>
          <div class="mt-1 text-nowrap">
            <RouterLink :to="next(r).to" class="btn btn-sm btn-outline-secondary">{{ next(r).label }}</RouterLink>
          </div>
        </div>
      </li>
    </ul>
    <div v-else class="card-body small text-body-secondary">{{ t("time.nothingReady") }}</div>
  </div>
</template>
