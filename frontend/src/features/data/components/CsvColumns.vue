<!-- SPDX-License-Identifier: Apache-2.0 -->
<script setup lang="ts">
import { useI18n } from "vue-i18n";

import type { Column, Field } from "@/features/data/api";

// Where each column of a CSV file goes, as the drawing's matching table has it: the column's name, what its first row
// holds, and a small select of BillCycle's fields for the kind the file holds, Don't bring first and each custom field
// on its records after them. The server matched each column by its name, and says which fields there are (targets) and
// in what order; the words for them are here. What the select says is the page's (to), one key a column, "" for none.
const props = defineProps<{
  holds: string;
  columns: Column[];
  targets: string[];
  fields: Field[];
  to: string[];
  disabled?: boolean;
}>();
const emit = defineEmits<{ "update:to": [to: string[]] }>();
const { t, te } = useI18n();

// A field the words do not name yet is shown by its key, rather than left out.
const label = (key: string): string =>
  te(`imports.csv.to.${props.holds}.${key}`) ? t(`imports.csv.to.${props.holds}.${key}`) : key;

function send(i: number, key: string): void {
  const to = [...props.to];
  to[i] = key;
  emit("update:to", to);
}
</script>

<template>
  <div class="table-responsive">
    <table class="table align-middle mb-0" data-test="csv-columns">
      <thead>
        <tr>
          <th scope="col">{{ t("imports.csv.inFile") }}</th>
          <th scope="col">{{ t("imports.csv.goesTo") }}</th>
        </tr>
      </thead>
      <tbody>
        <tr v-for="(c, i) in columns" :key="i">
          <td>
            <div class="fw-semibold">{{ c.name }}</div>
            <div class="small text-body-secondary text-truncate bc-set-csv-first">
              {{ c.first || t("imports.csv.empty") }}
            </div>
          </td>
          <td>
            <div class="bc-set-csv-to">
              <select
                class="form-select form-select-sm"
                :aria-label="t('imports.csv.where', { column: c.name })"
                :value="to[i] ?? ''"
                :disabled="disabled"
                @change="send(i, ($event.target as HTMLSelectElement).value)"
              >
                <option value="">{{ t("imports.csv.dontBring") }}</option>
                <option v-for="key in targets" :key="key" :value="key">{{ label(key) }}</option>
                <option v-for="f in fields" :key="f.key" :value="f.key">
                  {{ t("imports.csv.field", { name: f.name }) }}
                </option>
              </select>
            </div>
          </td>
        </tr>
      </tbody>
    </table>
  </div>
</template>
