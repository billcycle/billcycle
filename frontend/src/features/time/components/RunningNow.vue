<!-- SPDX-License-Identifier: Apache-2.0 -->
<script setup lang="ts">
import { useI18n } from "vue-i18n";
import { RouterLink } from "vue-router";

import StaffAvatar from "@/components/StaffAvatar.vue";
import type { Running } from "@/features/time/api";
import { useTimeWords } from "@/features/time/composables/useTimeWords";
import { elapsed } from "@/features/time/hours";
import { timeOfDay } from "@/utils/dates";

// Running now: each timer running, the longest running first, as drawn: whose it is, larger; the project, which leads
// to it, and the task or milestone, or No project; who, the note, when it started and whether its time is billable; and
// its clock, as it runs, with Stop for whoever may stop it, which logs its time. now is the clock's moment, which the
// page moves on each second.
defineProps<{ running: Running[]; now: number; canStop: (r: Running) => boolean; stopping: number }>();
const emit = defineEmits<{ stop: [r: Running] }>();
const { t } = useI18n();
const words = useTimeWords();

// line is who, the note, when it started and whether it is billable: "Priya Nair · Insurance card upload · started
// 7:30 AM · billable".
function line(r: Running): string {
  return [
    r.person.name,
    r.note,
    t("time.started", { time: timeOfDay(r.started_at) }),
    r.billable ? t("time.billable") : t("time.notBillable"),
  ]
    .filter(Boolean)
    .join(" · ");
}
</script>

<template>
  <div class="card" data-test="running">
    <div class="card-header">
      <div class="min-w-0">
        <h2>{{ t("time.running") }}</h2>
        <p class="bc-sub">{{ t("time.runningSub") }}</p>
      </div>
    </div>
    <div class="card-body">
      <div
        v-for="(r, i) in running"
        :key="r.id"
        class="d-flex flex-wrap align-items-center gap-3"
        :class="{ 'border-top pt-3 mt-3': i > 0 }"
      >
        <StaffAvatar :name="r.person.name" size="lg" />
        <div class="flex-grow-1 min-w-0">
          <div class="fw-semibold">
            <RouterLink
              v-if="r.project"
              :to="{ name: 'admin-project', params: { id: String(r.project.id) } }"
              class="link-body-emphasis"
              >{{ r.project.name }}</RouterLink><template v-else>{{ t("time.noProject") }}</template
            ><template v-if="words.part(r)"> › {{ words.part(r) }}</template>
          </div>
          <div class="small text-body-secondary">{{ line(r) }}</div>
        </div>
        <div class="d-flex align-items-center gap-3">
          <span
            class="bc-timer text-primary"
            role="timer"
            :aria-label="t('time.runningFor', { time: elapsed(r.started_at, now) })"
            >{{ elapsed(r.started_at, now) }}</span
          >
          <button
            v-if="canStop(r)"
            type="button"
            class="btn btn-outline-secondary d-inline-flex align-items-center gap-2"
            :disabled="stopping === r.id"
            @click="emit('stop', r)"
          >
            <i class="bi bi-stop-fill" aria-hidden="true"></i>{{ t("time.stop") }}
          </button>
        </div>
      </div>
    </div>
  </div>
</template>
