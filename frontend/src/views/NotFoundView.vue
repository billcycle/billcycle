<!-- SPDX-License-Identifier: Apache-2.0 -->
<script setup lang="ts">
import { useI18n } from "vue-i18n";
import { RouterLink } from "vue-router";

import BarePage from "@/components/BarePage.vue";
import EmptyState from "@/components/EmptyState.vue";

// What anyone sees at an address that leads nowhere, drawn in the bare shell so that it works signed in or not, on the
// site's page and, given admin, on admin's. Nothing from the address is named back, because an address can be made to
// say anything. Admin's leaves out where an emailed invoice opens, which is the customer's to know, and leads to admin's
// home; the site's leads to the customer's account, and to signing in.
defineProps<{ admin?: boolean }>();
const { t } = useI18n();
</script>

<template>
  <BarePage>
    <div class="card bc-bare-card">
      <div class="card-body">
        <EmptyState :title="t('notFound.title')" :level="1">
          {{ admin ? t("notFound.bodyAdmin") : t("notFound.body") }}
          <template #actions>
            <RouterLink v-if="admin" :to="{ name: 'admin-home' }" class="btn btn-primary">
              {{ t("notFound.toAdminHome") }}
            </RouterLink>
            <template v-else>
              <RouterLink :to="{ name: 'portal-home' }" class="btn btn-primary">{{
                t("notFound.toAccount")
              }}</RouterLink>
              <RouterLink :to="{ name: 'portal-signin' }" class="btn btn-outline-secondary">
                {{ t("notFound.signIn") }}
              </RouterLink>
            </template>
          </template>
        </EmptyState>
      </div>
    </div>
  </BarePage>
</template>
