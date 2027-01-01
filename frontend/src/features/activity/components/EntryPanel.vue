<!-- SPDX-License-Identifier: Apache-2.0 -->
<script setup lang="ts">
import { computed } from "vue";
import { useI18n } from "vue-i18n";
import { RouterLink } from "vue-router";

import type { Entry } from "@/features/activity/api";
import ActorPicture from "@/features/activity/components/ActorPicture.vue";
import { useEntryWords } from "@/features/activity/composables/useEntryWords";
import { fullDay, timeOfDay } from "@/utils/dates";

// One entry, opened beside the list: who did it, with their role as it is now; when, written out; the page it was done
// on, a link for whoever may open it; the address it came from, and whether whoever did it signed in with the
// directory; and, for a change, each value before and after, the after in bold, and what the change did where the entry
// says enough to tell. Under them, what else the entry says, and that no entry is ever changed.
const props = defineProps<{ entry: Entry }>();
const { t, te } = useI18n();
const words = useEntryWords();

const when = computed(() => `${fullDay(props.entry.occurred_at)}, ${timeOfDay(props.entry.occurred_at)}`);
const role = computed(() => {
  const r = props.entry.actor_role;
  return r && te(`roles.${r}`) ? t(`roles.${r}`) : r;
});
const where = computed(() => words.where(props.entry));
const from = computed(() => words.from(props.entry));
const changes = computed(() => words.changes(props.entry));
const did = computed(() => words.did(props.entry));
// What the Where row says, as the line under a settings change does, is not said twice.
const detail = computed(() => {
  const said = words.detail(props.entry);
  return said === where.value?.label ? "" : said;
});
</script>

<template>
  <dl class="bc-dl">
    <dt>{{ t("activity.panel.who") }}</dt>
    <dd>
      <span class="d-inline-flex align-items-center gap-2">
        <ActorPicture :entry="entry" />
        <span class="text-nowrap">{{ entry.actor_name }}</span>
      </span>
      <span v-if="role" class="text-body-secondary"> · {{ role }}</span>
    </dd>
    <dt>{{ t("activity.panel.when") }}</dt>
    <dd>{{ when }}</dd>
    <template v-if="where">
      <dt>{{ t("activity.panel.where") }}</dt>
      <dd>
        <RouterLink v-if="where.to" :to="where.to">{{ where.label }}</RouterLink>
        <template v-else>{{ where.label }}</template>
      </dd>
    </template>
    <template v-if="from">
      <dt>{{ t("activity.panel.from") }}</dt>
      <dd>
        <span v-if="entry.ip_address" class="bc-mono">{{ from }}</span>
        <template v-else>{{ from }}</template>
        <template v-if="entry.details.via === 'directory'"> · {{ t("activity.panel.withDirectory") }}</template>
      </dd>
    </template>
  </dl>

  <template v-if="changes.length > 0">
    <h3 class="h6 fw-semibold mt-4 mb-2">{{ t("activity.panel.change") }}</h3>
    <div class="border rounded">
      <div class="table-responsive">
        <table class="table align-middle mb-0 table-sm">
          <thead>
            <tr>
              <th scope="col">
                {{ entry.action === "settings.changed" ? t("activity.panel.setting") : t("activity.panel.what") }}
              </th>
              <th scope="col">{{ t("activity.panel.before") }}</th>
              <th scope="col">{{ t("activity.panel.after") }}</th>
            </tr>
          </thead>
          <tbody>
            <tr v-for="(c, i) in changes" :key="i">
              <td>{{ c.what }}</td>
              <td v-if="c.secret" colspan="2">
                <b>{{ c.secret }}</b>
              </td>
              <template v-else>
                <td class="text-break">{{ c.before }}</td>
                <td class="text-break">
                  <b>{{ c.after }}</b>
                </td>
              </template>
            </tr>
          </tbody>
        </table>
      </div>
    </div>
  </template>

  <p v-if="did" class="small text-body-secondary mt-3 mb-0">{{ did }}</p>
  <p v-if="detail" class="small text-body-secondary text-break mt-3 mb-0">{{ detail }}</p>
  <hr class="my-4" />
  <p class="small text-body-secondary mb-0">
    <i class="bi bi-lock-fill" aria-hidden="true"></i> {{ t("activity.panel.locked") }}
  </p>
</template>
