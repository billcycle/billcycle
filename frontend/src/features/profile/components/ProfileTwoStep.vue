<!-- SPDX-License-Identifier: Apache-2.0 -->
<script setup lang="ts">
import { computed, ref } from "vue";
import { I18nT, useI18n } from "vue-i18n";
import { RouterLink } from "vue-router";

import BaseChip from "@/components/BaseChip.vue";
import ProfileBackupCodes from "@/features/profile/components/ProfileBackupCodes.vue";
import { useAdminSessionStore, type Staff } from "@/stores/adminSession";
import { shortDay } from "@/utils/dates";

// Two-step sign-in, as the drawing has it, shown while it is on for all staff: that each sign-in asks for a code from
// an authenticator app, who turned it on and when, the backup codes left, and what to do with a lost phone; with Set up
// on a new phone, in a window at an address of its own (ProfileView), and New backup codes. With none left it says so,
// as a lost phone would then lock them out until an Admin reset it.
//
// Somebody signed in since before it was turned on has not been asked to set it up: their card says so, and offers to
// set it up now, in the same window, which their next sign-in would otherwise ask for.
const props = defineProps<{ me: Staff }>();
const session = useAdminSessionStore();
const { t } = useI18n();

const two = computed(() => props.me.two_step);
const who = computed(() => (two.value.by === props.me.name ? t("profile.twoStep.you") : two.value.by));
const making = ref(false);
</script>

<template>
  <div class="card" data-test="profile-two-step">
    <div class="card-header">
      <div class="min-w-0">
        <h2>{{ t("profile.twoStep.title") }}</h2>
      </div>
      <div class="bc-acts">
        <BaseChip v-if="two.set_up" tone="success" icon="check-circle">{{ t("profile.twoStep.on") }}</BaseChip>
        <BaseChip v-else tone="warning" icon="exclamation-circle">{{ t("profile.twoStep.notSetUp") }}</BaseChip>
      </div>
    </div>
    <div class="card-body">
      <div class="d-flex align-items-start gap-3">
        <i
          class="bi flex-none fs-4"
          :class="two.set_up ? 'bi-shield-lock-fill text-success' : 'bi-shield-exclamation text-warning'"
          aria-hidden="true"
        ></i>
        <div class="min-w-0">
          <div class="fw-semibold">{{ two.set_up ? t("profile.twoStep.asks") : t("profile.twoStep.notYet") }}</div>
          <I18nT
            :keypath="two.since && two.by ? 'profile.twoStep.turnedOn' : 'profile.twoStep.isOn'"
            tag="div"
            class="small text-body-secondary"
            scope="global"
          >
            <template #who>{{ who }}</template>
            <template #day>{{ two.since ? shortDay(two.since) : "" }}</template>
            <template #page>
              <RouterLink v-if="session.can('settings.read')" :to="{ name: 'admin-settings-signin' }">{{
                t("profile.twoStep.page")
              }}</RouterLink>
              <template v-else>{{ t("profile.twoStep.page") }}</template>
            </template>
          </I18nT>
        </div>
      </div>
      <template v-if="two.set_up">
        <div class="mt-3">
          <div class="bc-row-line">
            <span class="text-body-secondary">{{ t("profile.twoStep.codesFrom") }}</span>
            <span class="text-end">{{ t("profile.twoStep.app") }}</span>
          </div>
          <div class="bc-row-line">
            <span class="text-body-secondary">{{ t("profile.twoStep.backupCodes") }}</span>
            <span class="text-end" :class="{ 'text-warning-emphasis fw-semibold': !two.backup_codes_left }">{{
              t("profile.twoStep.left", { n: two.backup_codes_left }, two.backup_codes_left)
            }}</span>
          </div>
        </div>
        <p v-if="!two.backup_codes_left" class="small text-warning-emphasis mt-3 mb-0">
          {{ t("profile.twoStep.noneLeft") }}
        </p>
        <p class="small text-body-secondary mt-3 mb-0">{{ t("profile.twoStep.lost") }}</p>
      </template>
      <p v-else class="small text-body-secondary mt-3 mb-0">{{ t("profile.twoStep.notYetHelp") }}</p>
    </div>
    <div class="card-footer bg-transparent">
      <div v-if="two.set_up" class="d-flex flex-wrap gap-2">
        <RouterLink :to="{ name: 'admin-profile-two-step' }" class="btn btn-outline-secondary btn-sm">{{
          t("profile.twoStep.newPhone")
        }}</RouterLink>
        <button type="button" class="btn btn-outline-secondary btn-sm" @click="making = true">
          {{ t("profile.twoStep.newCodes") }}
        </button>
      </div>
      <RouterLink v-else :to="{ name: 'admin-profile-two-step' }" class="btn btn-primary btn-sm">{{
        t("profile.twoStep.setUpNow")
      }}</RouterLink>
    </div>
  </div>
  <ProfileBackupCodes v-model:open="making" :me="me" />
</template>
