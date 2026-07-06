<!-- SPDX-License-Identifier: Apache-2.0 -->
<script setup lang="ts">
import { computed } from "vue";
import { useI18n } from "vue-i18n";

import CustomFieldList from "@/components/CustomFieldList.vue";
import type { SentField } from "@/features/invoices/api";

// The business's own fields a document kept for staff alone, which its sheet does not print, in a card beside the
// sheet on its page: each name beside what it held, as a customer's Details card lists theirs. The page draws it while
// there are any.
const props = defineProps<{ fields: SentField[] }>();
const { t } = useI18n();

// The list takes fields by their variables, which a document kept does not: each is known by its place instead.
const listed = computed(() => props.fields.map((f, i) => ({ var: `f${i}`, name: f.name, kind: f.kind })));
const values = computed(() => Object.fromEntries(props.fields.map((f, i) => [`f${i}`, f.value])));
</script>

<template>
  <div class="card" data-test="staff-fields">
    <div class="card-header">
      <div class="min-w-0">
        <h2>{{ t("customFields.card") }}</h2>
        <p class="bc-sub">{{ t("customFields.staffSub") }}</p>
      </div>
    </div>
    <div class="card-body">
      <CustomFieldList :fields="listed" :values="values" />
    </div>
  </div>
</template>
