<!-- SPDX-License-Identifier: Apache-2.0 -->
<script setup lang="ts">
import { computed } from "vue";
import { useI18n } from "vue-i18n";

import { useBusinessStore } from "@/stores/business";

// The heading of staff's way in, on signing in and on Forgot your password, as the drawing has it: Staff sign-in, and
// under it whose billing this is. The line keeps its room while the business's facts are being asked for, which the
// page's foot has asked (BarePage), so that the form does not jump down when they come; it goes only for a business
// with no name yet.
const { t } = useI18n();
const business = useBusinessStore();
const name = computed(() => business.facts?.name ?? "");
const shown = computed(() => business.facts === null || name.value !== "");
</script>

<template>
  <h1 class="h2" :class="shown ? 'mb-1' : 'mb-4'">{{ t("signIn.title") }}</h1>
  <p v-if="shown" class="bc-whose text-body-secondary mb-4">{{ name ? t("signIn.whose", { name }) : "" }}</p>
</template>
