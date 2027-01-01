<!-- SPDX-License-Identifier: Apache-2.0 -->
<script setup lang="ts">
import { useI18n } from "vue-i18n";
import { RouterLink } from "vue-router";

import StaffAvatar from "@/components/StaffAvatar.vue";
import type { Row, Week } from "@/features/time/api";
import { useTimeWords } from "@/features/time/composables/useTimeWords";
import { elapsed } from "@/features/time/hours";
import { weekColumn } from "@/utils/dates";

// The week as drawn: a row for each person, project and task, the hours each day, today's column marked, and the totals
// by row, by day and for the week; each person's rows under their name, with their hours and those billable. A row
// names its project, which leads to it, or No project, and under it its task or milestone, or its note, saying when its
// time is not billable. A timer running shows in today's cell of its row, with how long it has run, and counts in no
// total until it is stopped. On a phone the week scrolls sideways inside its card. now is the clock's moment.
const props = defineProps<{ week: Week; now: number }>();
const { t } = useI18n();
const words = useTimeWords();

const today = (i: number): boolean => props.week.days[i] === props.week.today;
const running = (r: Row): string | null => {
  const timer = r.running === null ? null : props.week.running.find((x) => x.id === r.running);
  return timer ? elapsed(timer.started_at, props.now, false) : null;
};
</script>

<template>
  <div class="bc-week-scroll overflow-auto">
    <div class="bc-week bc-work-week">
      <div class="h">{{ t("time.projectAndTask") }}</div>
      <div v-for="(d, i) in week.days" :key="d" class="h text-end" :class="{ today: today(i) }">
        {{ weekColumn(d) }}
      </div>
      <div class="h text-end">{{ t("time.total") }}</div>
      <template v-for="p in week.people" :key="p.person.id">
        <div class="bc-work-span">
          <StaffAvatar :name="p.person.name" /><b>{{ p.person.name }}</b
          ><span class="small text-body-secondary">{{
            t("time.personSub", { logged: words.hours(p.minutes), billable: words.hours(p.billable) })
          }}</span>
        </div>
        <template v-for="(r, n) in p.rows" :key="n">
          <div>
            <div class="min-w-0">
              <div class="fw-semibold text-truncate">
                <RouterLink
                  v-if="r.project"
                  :to="{ name: 'admin-project', params: { id: String(r.project.id) } }"
                  class="link-body-emphasis"
                  >{{ r.project.name }}</RouterLink><template v-else>{{ t("time.noProject") }}</template>
              </div>
              <div class="small text-body-secondary text-truncate">{{ words.line(r, r.note, r.billable) }}</div>
            </div>
          </div>
          <div v-for="(m, i) in r.days" :key="i" class="text-end" :class="{ today: today(i) }">
            <template v-if="today(i) && running(r)">
              <template v-if="m > 0">{{ words.qty(m) }} </template><span
                class="text-primary fw-semibold text-nowrap"
                :title="t('time.timerRunning')"
                ><i class="bi bi-stopwatch" aria-hidden="true"></i> {{ running(r) }}</span
              >
            </template>
            <template v-else-if="m > 0">{{ words.qty(m) }}</template>
            <span v-else class="text-body-secondary">{{ t("time.nothing") }}</span>
          </div>
          <div class="text-end">
            <b v-if="r.minutes > 0">{{ words.qty(r.minutes) }}</b>
            <span v-else class="text-body-secondary">{{ t("time.nothing") }}</span>
          </div>
        </template>
      </template>
      <div>
        <b>{{ t("time.total") }}</b>
      </div>
      <div v-for="(m, i) in week.by_day" :key="i" class="text-end" :class="{ today: today(i) }">
        <b v-if="m > 0">{{ words.qty(m) }}</b>
        <span v-else class="text-body-secondary">{{ t("time.nothing") }}</span>
      </div>
      <div class="text-end">
        <b>{{ words.qty(week.minutes) }}</b>
      </div>
    </div>
  </div>
</template>
