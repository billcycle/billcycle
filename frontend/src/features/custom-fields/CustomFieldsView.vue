<!-- SPDX-License-Identifier: Apache-2.0 -->
<script setup lang="ts">
import { computed, onMounted, ref } from "vue";
import { useI18n } from "vue-i18n";
import { RouterLink } from "vue-router";

import EmptyState from "@/components/EmptyState.vue";
import SettingsSection from "@/components/SettingsSection.vue";
import { useLoad } from "@/composables/useLoad";
import { usePageToasts } from "@/composables/usePageToasts";
import { getCustomFields, type CustomField } from "@/features/custom-fields/api";
import CustomFieldModal from "@/features/custom-fields/components/CustomFieldModal.vue";
import SettingsPage from "@/features/settings/components/SettingsPage.vue";
import { useAdminSessionStore } from "@/stores/adminSession";
import { RECORDS, kindWords, showsWords } from "@/utils/customFields";
import { shortDay } from "@/utils/dates";

// Settings › Custom fields: the business's own fields, one table for every record so that the columns line up from one
// record to the next, each record's under a row of its own. A field's cell says its type, when it is required, and who
// added it; its variable, which an email template puts it in by, has a column of its own on a wide screen and goes under
// the rest on a narrower one. Admins and Billing add, change and remove fields (settings.billing); the other roles that
// may see settings see the list without Add a field or Edit. With no field yet, the page says what one is for rather
// than show an empty table, and offers Add a field to those who may add one, and the import from another system to
// those who may import (Admins), whose sentence alone says that an import brings fields.
const { t } = useI18n();
const session = useAdminSessionStore();
const toasts = usePageToasts();
const list = useLoad(() => getCustomFields());
onMounted(() => void list.load());

const canChange = computed(() => session.can("settings.billing"));
const canImport = computed(() => session.can("settings.server"));
const fields = computed(() => list.data.value ?? []);
const none = computed(() => list.data.value !== null && fields.value.length === 0);
const groups = computed(() =>
  RECORDS.map((on) => ({ on, fields: fields.value.filter((f) => f.on === on) })).filter((g) => g.fields.length > 0),
);

const variable = (f: CustomField): string => `{{${f.on}.${f.var}}}`;

// note is when a field is required, under its type: always, or while the customer's yes-or-no field is yes, named as it
// is now.
function note(f: CustomField): string {
  if (!f.required) {
    return "";
  }
  if (!f.required_when) {
    return t("customFields.required");
  }
  const by = fields.value.find((x) => x.on === "customer" && x.var === f.required_when);
  return t("customFields.requiredWhen", { name: by?.name ?? f.required_when });
}

const editing = ref(false);
const field = ref<CustomField | null>(null);

function openField(f: CustomField | null): void {
  field.value = f;
  editing.value = true;
}
function saved(answer: CustomField[], said: string): void {
  list.data.value = answer;
  toasts.success(said);
}
</script>

<template>
  <SettingsPage :title="t('settings.custom_fields')" :sub="t('customFields.sub')">
    <template v-if="canChange && list.data.value && !none" #actions>
      <button type="button" class="btn btn-primary d-inline-flex align-items-center gap-2" @click="openField(null)">
        <i class="bi bi-plus-lg" aria-hidden="true"></i>{{ t("customFields.add") }}
      </button>
    </template>
    <div v-if="list.error.value && !list.data.value" class="alert alert-danger" role="alert">
      {{ list.error.value }}
    </div>
    <div v-else-if="none" class="card">
      <EmptyState :title="t('customFields.none')" :level="3">
        {{ canImport ? t("customFields.noneImport") : t("customFields.noneAbout") }}
        <template v-if="canChange || canImport" #actions>
          <button
            v-if="canChange"
            type="button"
            class="btn btn-primary d-inline-flex align-items-center gap-2"
            @click="openField(null)"
          >
            <i class="bi bi-plus-lg" aria-hidden="true"></i>{{ t("customFields.add") }}
          </button>
          <RouterLink v-if="canImport" :to="{ name: 'admin-settings-data-import' }" class="btn btn-outline-secondary">
            {{ t("customFields.importElsewhere") }}
          </RouterLink>
        </template>
      </EmptyState>
    </div>
    <SettingsSection
      v-else-if="list.data.value"
      :title="t('customFields.count', { n: fields.length }, fields.length)"
      :sub="t('customFields.countAbout')"
    >
      <div class="table-responsive">
        <table class="table align-middle mb-0 bc-set-fields">
          <thead>
            <tr>
              <th scope="col">{{ t("customFields.field") }}</th>
              <th scope="col" class="d-none d-md-table-cell">{{ t("customFields.shows") }}</th>
              <th scope="col" class="d-none d-lg-table-cell">{{ t("customFields.inEmails") }}</th>
              <th scope="col">
                <span class="visually-hidden">{{ t("customFields.change") }}</span>
              </th>
            </tr>
          </thead>
          <tbody>
            <template v-for="g in groups" :key="g.on">
              <tr>
                <th scope="rowgroup" colspan="4" class="bg-body-tertiary small">
                  {{ t(`customFields.on.${g.on}`) }}
                </th>
              </tr>
              <tr v-for="f in g.fields" :key="f.id">
                <td>
                  <span class="fw-semibold">{{ f.name }}</span>
                  <span class="bc-cell-sub">{{ kindWords(f) }}</span>
                  <span v-if="note(f)" class="bc-cell-sub">{{ note(f) }}</span>
                  <span class="bc-cell-sub">
                    {{ t("customFields.addedBy", { who: f.added_by, when: shortDay(f.added_at) }) }}
                  </span>
                  <span class="bc-cell-sub d-lg-none"
                    ><code>{{ variable(f) }}</code></span
                  >
                </td>
                <td class="d-none d-md-table-cell small">{{ showsWords(f) }}</td>
                <td class="d-none d-lg-table-cell">
                  <code class="small">{{ variable(f) }}</code>
                </td>
                <td class="text-end">
                  <button
                    v-if="canChange"
                    type="button"
                    class="btn btn-outline-secondary btn-sm"
                    :aria-label="t('customFields.editField', { name: f.name })"
                    @click="openField(f)"
                  >
                    {{ t("customFields.edit") }}
                  </button>
                </td>
              </tr>
            </template>
          </tbody>
        </table>
      </div>
    </SettingsSection>
    <CustomFieldModal v-model:open="editing" :field="field" :fields="fields" @saved="saved" />
  </SettingsPage>
</template>
