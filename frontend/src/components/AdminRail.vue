<!-- SPDX-License-Identifier: Apache-2.0 -->
<script setup lang="ts">
import { computed } from "vue";
import { useI18n } from "vue-i18n";
import { RouterLink, useRoute } from "vue-router";

import BaseLogo from "@/components/BaseLogo.vue";
import { useAdminSessionStore } from "@/stores/adminSession";

// Admin's ink rail: the logo, the places, and at its foot Settings. It is ink in either mode, so what is drawn on it
// takes the dark scheme's colours (data-bs-theme on its inner part). The same rail is the panel the menu button opens on
// a phone (AdminLayout).
//
// A place is here once its page is built, and only for a role that may open it: the drawing's Billing, Work and Records
// join as their pages do. The place one is on is marked for a screen reader (aria-current) and drawn with the mark's
// pulse beside it.
const session = useAdminSessionStore();
const route = useRoute();
const { t } = useI18n();

const inSettings = computed(() => route.path === "/settings" || route.path.startsWith("/settings/"));
</script>

<template>
  <aside class="bc-rail">
    <div class="bc-rail-in" data-bs-theme="dark">
      <RouterLink to="/" class="bc-rail-logo" :aria-label="t('admin.home')"><BaseLogo variant="small" /></RouterLink>
      <div class="bc-rail-foot">
        <RouterLink
          v-if="session.can('settings.read')"
          v-slot="{ href, navigate }"
          :to="{ name: 'admin-settings' }"
          custom
        >
          <a :href="href" class="bc-rail-link" :aria-current="inSettings ? 'page' : undefined" @click="navigate">
            <i class="bi bi-gear" aria-hidden="true"></i><span>{{ t("admin.settings") }}</span>
          </a>
        </RouterLink>
      </div>
    </div>
  </aside>
</template>
