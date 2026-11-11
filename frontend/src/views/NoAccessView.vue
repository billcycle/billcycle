<!-- SPDX-License-Identifier: Apache-2.0 -->
<script setup lang="ts">
import { Translation, useI18n } from "vue-i18n";
import { RouterLink } from "vue-router";

import BarePage from "@/components/BarePage.vue";
import EntryHead from "@/components/EntryHead.vue";
import { usePageRouter } from "@/composables/usePageRouter";
import { useAdminSessionStore } from "@/stores/adminSession";

// What somebody signed in to admin sees at a page their role does not open, at the address they asked for, drawn in
// the bare shell as every system page is: who is signed in, what their role allows, and who can change it. The
// portal's page names what a customer's sign-in allows and who decides that; admin's names the role, which only an
// Admin changes. The ways on are the home page, which every role opens, and signing out, for somebody at a shared
// computer who meant to be somebody else.
const session = useAdminSessionStore();
const router = usePageRouter();
const { t } = useI18n();

// Signing out forgets the session even when the server cannot be told, as the account menu does, and goes to sign-in.
async function signOut(): Promise<void> {
  await session.signOut().catch(() => undefined);
  await router.replace({ name: "admin-sign-in" });
}
</script>

<template>
  <BarePage>
    <div class="card bc-bare-card">
      <div class="card-body">
        <EntryHead icon="shield-lock" tone="danger" :title="t('noAccess.title')" />
        <Translation v-if="session.me" keypath="noAccess.signedInAs" tag="p">
          <template #name>
            <b>{{ session.me.name }}</b>
          </template>
          <template #role>{{ t(`noAccess.roles.${session.me.role}`) }}</template>
        </Translation>
        <p class="mb-4">{{ t("noAccess.askAnAdmin") }}</p>
        <div class="d-grid gap-2">
          <RouterLink :to="{ name: 'admin-home' }" class="btn btn-primary">{{ t("notFound.toAdminHome") }}</RouterLink>
          <button type="button" class="btn btn-outline-secondary" @click="signOut">{{ t("admin.signOut") }}</button>
        </div>
      </div>
    </div>
  </BarePage>
</template>
