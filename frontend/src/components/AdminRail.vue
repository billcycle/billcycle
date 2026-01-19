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
// A place is here once its page is built, and only for a role that may open it: Home, above every group, for every
// role; the drawing's Billing and Work, and the rest of Records, join as their pages do, and Emails' count of failures
// with Home's Needs attention. The place one is on is marked for a screen reader (aria-current) and drawn with the
// mark's pulse beside it.
const session = useAdminSessionStore();
const route = useRoute();
const { t } = useI18n();

const inSettings = computed(() => route.path === "/settings" || route.path.startsWith("/settings/"));
</script>

<template>
  <aside class="bc-rail">
    <div class="bc-rail-in" data-bs-theme="dark">
      <RouterLink to="/" class="bc-rail-logo" :aria-label="t('admin.home')"><BaseLogo variant="small" /></RouterLink>
      <nav :aria-label="t('admin.nav')">
        <RouterLink v-slot="{ href, navigate }" :to="{ name: 'admin-home' }" custom>
          <a
            :href="href"
            class="bc-rail-link"
            :aria-current="route.name === 'admin-home' ? 'page' : undefined"
            @click="navigate"
          >
            <i class="bi bi-house" aria-hidden="true"></i><span>{{ t("admin.homePage") }}</span>
          </a>
        </RouterLink>
        <template v-if="session.can('records.read')">
          <div class="bc-rail-group">{{ t("admin.records") }}</div>
          <RouterLink v-slot="{ href, navigate }" :to="{ name: 'admin-emails' }" custom>
            <a
              :href="href"
              class="bc-rail-link"
              :aria-current="route.name === 'admin-emails' ? 'page' : undefined"
              @click="navigate"
            >
              <i class="bi bi-envelope" aria-hidden="true"></i><span>{{ t("admin.emails") }}</span>
            </a>
          </RouterLink>
        </template>
      </nav>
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
