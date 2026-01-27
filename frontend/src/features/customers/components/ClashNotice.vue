<!-- SPDX-License-Identifier: Apache-2.0 -->
<script setup lang="ts">
import { computed } from "vue";
import { useI18n } from "vue-i18n";
import { RouterLink } from "vue-router";

import type { Clash } from "@/features/customers/api";
import { shortDay } from "@/utils/dates";

// A customer who already has the name or the email typed, over the form: who has it, who added them and when, and the
// way to them instead. clashes are one customer's, for the name, the email or both.
const props = defineProps<{ clashes: Clash[] }>();
const { t } = useI18n();

const first = computed(() => props.clashes[0]!);
const same = computed(() => {
  const fields = new Set(props.clashes.map((c) => c.field));
  return fields.size > 1 ? "both" : first.value.field;
});
const more = computed(() =>
  t(`customers.alreadyMore.${same.value}`, { who: first.value.added_by, date: shortDay(first.value.added_at) }),
);
</script>

<template>
  <div class="alert alert-warning d-flex gap-2 align-items-start bc-alert-acts mb-3" role="alert">
    <i class="bi bi-exclamation-triangle-fill flex-none mt-1" aria-hidden="true"></i>
    <div class="flex-grow-1 min-w-0">
      <b>{{ t("customers.already", { name: first.name }) }}</b> {{ more }}
    </div>
    <div class="flex-none d-flex flex-wrap gap-2 bc-alert-act">
      <RouterLink
        :to="{ name: 'admin-customer', params: { slug: first.slug } }"
        class="btn btn-sm btn-outline-secondary"
      >
        {{ t("customers.openIt") }}
      </RouterLink>
    </div>
  </div>
</template>
