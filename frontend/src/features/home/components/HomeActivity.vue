<!-- SPDX-License-Identifier: Apache-2.0 -->
<script setup lang="ts">
import { onMounted } from "vue";
import { I18nT, useI18n } from "vue-i18n";
import { RouterLink } from "vue-router";

import { useLoad } from "@/composables/useLoad";
import { getActivity } from "@/features/activity/api";
import { entryTone, useEntryWords } from "@/features/activity/composables/useEntryWords";
import { dayAndTime } from "@/utils/dates";
import { startSentence } from "@/utils/words";

// The latest six entries on Activity, as a timeline with when under each: who did it, in bold, and what they did in
// Activity's own words, with its quiet line after it, and a dot coloured as every timeline of entries colours it. All
// activity opens the page. The home page shows it only to a role that may read Activity.
const { t } = useI18n();
const words = useEntryWords();
const LATEST = 6;
const entries = useLoad(() => getActivity({ limit: LATEST }));
onMounted(entries.load);
</script>

<template>
  <div class="card">
    <div class="card-header">
      <div class="min-w-0">
        <h2>{{ t("home.activity") }}</h2>
      </div>
      <div class="bc-acts">
        <RouterLink :to="{ name: 'admin-activity' }" class="btn btn-outline-secondary btn-sm">
          {{ t("home.allActivity") }}
        </RouterLink>
      </div>
    </div>
    <div class="card-body">
      <p v-if="entries.error.value" class="text-danger small mb-0">{{ entries.error.value }}</p>
      <template v-else-if="entries.data.value">
        <ul v-if="entries.data.value.items.length > 0" class="bc-tl">
          <li v-for="e in entries.data.value.items" :key="e.id" :class="entryTone(e)">
            <I18nT keypath="activity.line" scope="global">
              <template #who>
                <b>{{ e.actor_name }}</b>
              </template>
              <template #what>{{ words.what(e) }}</template>
            </I18nT>
            <span v-if="words.detail(e)" class="text-body-secondary"> · {{ words.detail(e) }}</span>
            <span class="when">{{ startSentence(dayAndTime(e.occurred_at)) }}</span>
          </li>
        </ul>
        <p v-else class="text-body-secondary small mb-0">{{ t("home.activityNone") }}</p>
      </template>
    </div>
  </div>
</template>
