<!-- SPDX-License-Identifier: Apache-2.0 -->
<script setup lang="ts">
import { computed, onMounted } from "vue";
import { useI18n } from "vue-i18n";
import { RouterLink } from "vue-router";

import BaseChip from "@/components/BaseChip.vue";
import SettingsSection from "@/components/SettingsSection.vue";
import { useDayList } from "@/composables/useDayList";
import { useLoad } from "@/composables/useLoad";
import { getEmailTemplates, type Listed } from "@/features/email-templates/api";
import { useTemplateWords } from "@/features/email-templates/composables/useTemplateWords";
import SettingsPage from "@/features/settings/components/SettingsPage.vue";
import { dayAndTime } from "@/utils/dates";

// Settings › Email templates: every email BillCycle sends, the customers' and then staff's, in the order the server
// lists them. Each says when it goes, when one last went, and who changed its template in which language, with Edited
// beside its name while any language is changed; Edit opens its editor. Staff's emails say no Last sent, as drawn: what
// matters of them is who they go to. A template that no longer works says so, as BillCycle's own goes out in its place.
//
// The drawing's Statement waits for statements to be emailed: BillCycle sends none yet, so it has no template.
const { t } = useI18n();
const words = useTemplateWords();
const dayList = useDayList();
const list = useLoad(() => getEmailTemplates());
onMounted(() => void list.load());

// The two sections: customers' emails, with how many there are and the languages each has a version in, then staff's.
const parts = computed(() => {
  const items = list.data.value?.items ?? [];
  const customers = items.filter((l) => l.customer);
  return [
    {
      id: "customers",
      title: t("emailTemplates.customers"),
      sub: t("emailTemplates.customersAbout", {
        count: t("emailTemplates.count", { n: customers.length }, customers.length),
        languages: dayList((list.data.value?.languages ?? []).map(words.language)),
      }),
      items: customers,
    },
    { id: "staff", title: t("emailTemplates.staff"), sub: "", items: items.filter((l) => !l.customer) },
  ];
});

// line is the row's line under the email's name: when it goes, then for a customer's email when one last went, then
// who changed it in each language.
function line(l: Listed): string {
  const said = [words.when(l.kind)];
  if (l.customer) {
    said.push(
      l.last_sent ? t("emailTemplates.lastSent", { when: dayAndTime(l.last_sent) }) : t("emailTemplates.notSent"),
    );
  }
  return [...said, ...l.edited.map(words.editedBy)].filter((p) => p !== "").join(" · ");
}
const broken = (l: Listed): boolean => l.edited.some((e) => e.broken !== "");
</script>

<template>
  <SettingsPage :title="t('settings.templates')" :sub="t('emailTemplates.sub')">
    <div v-if="list.error.value && !list.data.value" class="alert alert-danger" role="alert">
      {{ list.error.value }}
    </div>
    <template v-else-if="list.data.value">
      <SettingsSection v-for="part in parts" :key="part.id" :title="part.title" :sub="part.sub">
        <ul class="list-group list-group-flush">
          <li
            v-for="l in part.items"
            :key="l.kind"
            class="list-group-item d-flex align-items-center gap-2 gap-md-3 py-3"
          >
            <div class="flex-grow-1 min-w-0">
              <div class="fw-semibold">
                {{ words.name(l.kind) }}
                <BaseChip v-if="l.edited.length > 0" tone="primary">{{ t("emailTemplates.edited") }}</BaseChip>
              </div>
              <div class="small text-body-secondary">{{ line(l) }}</div>
              <div v-if="broken(l)" class="small text-danger">{{ t("emailTemplates.broken") }}</div>
            </div>
            <RouterLink
              :to="{ name: 'admin-settings-template', params: { kind: l.kind } }"
              class="btn btn-outline-secondary btn-sm flex-none"
              :aria-label="t('emailTemplates.editKind', { name: words.name(l.kind) })"
            >
              {{ t("emailTemplates.edit") }}
            </RouterLink>
          </li>
        </ul>
      </SettingsSection>
    </template>
  </SettingsPage>
</template>
