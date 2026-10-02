<!-- SPDX-License-Identifier: Apache-2.0 -->
<script setup lang="ts">
import { computed, onMounted, ref, watch } from "vue";
import { useI18n } from "vue-i18n";
import { useRoute, useRouter } from "vue-router";

import { errorMessage } from "@/api/http";
import PageHead from "@/components/PageHead.vue";
import { useLoad } from "@/composables/useLoad";
import { endOtherSessions, endSession, getSessions } from "@/features/profile/api";
import ProfileDetails from "@/features/profile/components/ProfileDetails.vue";
import ProfileIdentity from "@/features/profile/components/ProfileIdentity.vue";
import ProfileNotices from "@/features/profile/components/ProfileNotices.vue";
import ProfilePassword from "@/features/profile/components/ProfilePassword.vue";
import ProfileSessions from "@/features/profile/components/ProfileSessions.vue";
import ProfileTwoStep from "@/features/profile/components/ProfileTwoStep.vue";
import ProfileTwoStepSetUp from "@/features/profile/components/ProfileTwoStepSetUp.vue";
import { useAdminSessionStore } from "@/stores/adminSession";
import { useToastsStore } from "@/stores/toasts";

// Your own account: who you are signed in as, your details, your password, two-step sign-in while it is on, where you
// are signed in, and, for Admins and Billing, who are the staff BillCycle emails about what customers and autopay do,
// which of those emails come to you. It is reached from the account menu in the bar, and has no place in the rail.
//
// Setting two-step sign-in up, on a new phone or now, is a window over the page at an address of its own
// (/profile/two-step), as the drawing has it: the address opens it, and closing it goes back to the profile's. While
// two-step sign-in is off there is nothing to set up, and the address is the profile's.
//
// The drawing's language and time zone join with the choice of them.
const session = useAdminSessionStore();
const toasts = useToastsStore();
const route = useRoute();
const router = useRouter();
const { t } = useI18n();

const twoStepOn = computed(() => !!session.me?.two_step.on);
const settingUp = computed({
  get: () => route.name === "admin-profile-two-step" && twoStepOn.value,
  set: (open: boolean) => {
    if (!open && route.name === "admin-profile-two-step") {
      void router.push({ name: "admin-profile" });
    }
  },
});
watch(
  () => route.name === "admin-profile-two-step" && !twoStepOn.value,
  (nothing) => {
    if (nothing) {
      void router.replace({ name: "admin-profile" });
    }
  },
  { immediate: true },
);

// Only Admins and Billing are emailed what Emails to you turns off, so only they are shown it.
const told = computed(() => session.me?.role === "admin" || session.me?.role === "billing");

const sessions = useLoad(() => getSessions());
onMounted(sessions.load);

// Signing out somewhere else says what went wrong in a notice, as a row of the team does. The list is read again
// either way: a session that could not be found had ended already, and the list should stop showing it.
const ending = ref(false);
async function signOutOf(end: () => Promise<unknown>): Promise<void> {
  ending.value = true;
  try {
    await end();
  } catch (e) {
    toasts.error(errorMessage(e));
  } finally {
    ending.value = false;
  }
  await sessions.load();
}
</script>

<template>
  <PageHead
    :title="t('profile.title')"
    :sub="session.me?.source === 'directory' ? t('profile.subDirectory') : t('profile.sub')"
  />
  <div v-if="session.me" class="row g-4">
    <div class="col-xl-7 d-grid gap-4 align-content-start">
      <ProfileIdentity :me="session.me" />
      <ProfileDetails :me="session.me" />
      <ProfilePassword :me="session.me" @changed="sessions.load" />
    </div>
    <div class="col-xl-5 d-grid gap-4 align-content-start">
      <ProfileTwoStep v-if="twoStepOn" :me="session.me" />
      <div v-if="sessions.error.value" class="alert alert-danger mb-0" role="alert">{{ sessions.error.value }}</div>
      <ProfileSessions
        v-if="sessions.data.value"
        :sessions="sessions.data.value"
        :busy="ending"
        @end="(id) => signOutOf(() => endSession(id))"
        @end-others="signOutOf(endOtherSessions)"
      />
      <ProfileNotices v-if="told" />
    </div>
  </div>
  <ProfileTwoStepSetUp v-if="session.me" v-model:open="settingUp" :me="session.me" />
</template>
