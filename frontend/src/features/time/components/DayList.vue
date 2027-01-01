<!-- SPDX-License-Identifier: Apache-2.0 -->
<script setup lang="ts">
import { useI18n } from "vue-i18n";
import { RouterLink } from "vue-router";

import StaffAvatar from "@/components/StaffAvatar.vue";
import type { Day, Listed } from "@/features/time/api";
import { useTimeWords } from "@/features/time/composables/useTimeWords";

// The Day view's list: everybody's time on the day, by whose it is, as a project's Time card lists time: who, the
// project, which leads to it, with its task or note under it, and the hours, with their total under them. Edit opens
// the time in the window it was added in, and Remove takes it off, for whoever may change it: their own time, or
// anybody's for Admins and Billing. On a phone the two stand one over the other, so the project keeps the width.
defineProps<{ day: Day; canChange: (e: Listed) => boolean; busy: number }>();
const emit = defineEmits<{ edit: [e: Listed]; remove: [e: Listed] }>();
const { t } = useI18n();
const words = useTimeWords();
</script>

<template>
  <div v-if="day.entries.length > 0" class="table-responsive">
    <table class="table align-middle mb-0">
      <thead>
        <tr>
          <th scope="col" class="d-none d-md-table-cell">{{ t("time.who") }}</th>
          <th scope="col">{{ t("time.projectAndTask") }}</th>
          <th scope="col" class="bc-money">{{ t("time.hours") }}</th>
          <th scope="col">
            <span class="visually-hidden">{{ t("time.edit") }}</span>
          </th>
        </tr>
      </thead>
      <tbody>
        <tr v-for="e in day.entries" :key="e.id">
          <td class="d-none d-md-table-cell">
            <span class="d-inline-flex align-items-center gap-2"
              ><StaffAvatar :name="e.person.name" /><span class="text-nowrap">{{ e.person.name }}</span></span
            >
          </td>
          <td>
            <span class="fw-semibold">
              <RouterLink
                v-if="e.project"
                :to="{ name: 'admin-project', params: { id: String(e.project.id) } }"
                class="link-body-emphasis"
                >{{ e.project.name }}</RouterLink><template v-else>{{ t("time.noProject") }}</template>
            </span>
            <span class="bc-cell-sub">
              <span class="d-md-none">{{ e.person.name }} · </span>{{ words.line(e, e.note, e.billable) }}
            </span>
          </td>
          <td class="bc-money">{{ words.qty(e.minutes) }}</td>
          <td class="text-end text-nowrap">
            <div v-if="canChange(e)" class="d-flex flex-column flex-sm-row justify-content-end gap-2">
              <button
                type="button"
                class="btn btn-sm btn-outline-secondary"
                :aria-label="t('time.editOne', { name: e.person.name, hours: words.hours(e.minutes) })"
                :disabled="busy === e.id"
                @click="emit('edit', e)"
              >
                {{ t("time.edit") }}
              </button>
              <button
                type="button"
                class="btn btn-sm btn-outline-danger"
                :aria-label="t('time.removeOne', { name: e.person.name, hours: words.hours(e.minutes) })"
                :disabled="busy === e.id"
                @click="emit('remove', e)"
              >
                {{ t("time.remove") }}
              </button>
            </div>
          </td>
        </tr>
      </tbody>
      <tfoot>
        <tr class="fw-semibold">
          <td class="d-none d-md-table-cell">{{ t("time.total") }}</td>
          <td>
            <span class="d-md-none">{{ t("time.total") }}</span>
          </td>
          <td class="bc-money">{{ words.qty(day.minutes) }}</td>
          <td></td>
        </tr>
      </tfoot>
    </table>
  </div>
  <div v-else class="card-body small text-body-secondary">{{ t("time.dayNone") }}</div>
</template>
