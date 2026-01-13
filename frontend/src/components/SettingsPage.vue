<!-- SPDX-License-Identifier: Apache-2.0 -->
<script setup lang="ts">
import { useI18n } from "vue-i18n";
import { RouterLink } from "vue-router";

import PageHead from "@/components/PageHead.vue";

// A settings section, beside the settings' own sections: the page's head says Settings, the sections are listed down the
// side (across the top, below 992px), and the section's own head and body are beside them.
//
// A section is listed once its page is built: the rest of the drawing's Business group, its Billing and Customers
// groups, and the rest of System, join as their pages do. Every section listed here needs only settings.read, which the
// page itself needs.
withDefaults(defineProps<{ title: string; sub?: string }>(), { sub: "" });
const { t } = useI18n();
</script>

<template>
  <PageHead :title="t('settings.title')" />
  <div class="bc-side">
    <nav class="bc-sidenav" :aria-label="t('settings.title')">
      <h6>{{ t("settings.groups.business") }}</h6>
      <RouterLink :to="{ name: 'admin-settings-general' }">
        <i class="bi bi-building" aria-hidden="true"></i><span>{{ t("settings.general") }}</span>
      </RouterLink>
      <h6>{{ t("settings.groups.system") }}</h6>
      <RouterLink :to="{ name: 'admin-settings-team' }">
        <i class="bi bi-people" aria-hidden="true"></i><span>{{ t("settings.team") }}</span>
      </RouterLink>
      <RouterLink :to="{ name: 'admin-settings-roles' }">
        <i class="bi bi-person-badge" aria-hidden="true"></i><span>{{ t("settings.roles") }}</span>
      </RouterLink>
    </nav>
    <div class="min-w-0">
      <PageHead section :title="title" :sub="sub">
        <template v-if="$slots.actions" #actions><slot name="actions" /></template>
      </PageHead>
      <slot />
    </div>
  </div>
</template>
