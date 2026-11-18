<!-- SPDX-License-Identifier: Apache-2.0 -->
<script setup lang="ts">
import { computed, onMounted } from "vue";
import { useI18n } from "vue-i18n";

import BarePage from "@/components/BarePage.vue";
import RecentPasswordModal from "@/components/RecentPasswordModal.vue";
import StaffAvatar from "@/components/StaffAvatar.vue";
import { usePageRouter } from "@/composables/usePageRouter";
import { usePageToasts } from "@/composables/usePageToasts";
import TwoStepSteps from "@/features/two-step/components/TwoStepSteps.vue";
import { useTwoStepSetUp } from "@/features/two-step/composables/useTwoStepSetUp";
import { stepFor, useAdminSessionStore } from "@/stores/adminSession";

// Setting two-step sign-in up at the first sign-in after an Admin turned it on for all staff, Admins among them: the
// last step of signing in, after the password, and after a password of their own in place of a temporary one, and the
// only page that opens until it is taken (router/adminGuards.ts). It is drawn as choosing a first password is, on a
// card of its own, wide enough for the steps of the profile's window for a new phone, which it shows. Finishing lets
// the session in, and goes on to admin.
//
// The key is made as the page opens, and asks for the password again if it was not typed lately: somebody who signed in
// and left the page for a while is asked for it in a window here, as on any other page. Somebody who is not who the
// session says signs out, and signs in as themselves.
const session = useAdminSessionStore();
const toasts = usePageToasts();
const router = usePageRouter();
const { t } = useI18n();
const setUp = useTwoStepSetUp();
const { begun, code, error, failed, ended, busy } = setUp;
onMounted(setUp.begin);

const lead = computed(() => {
  const by = session.me?.two_step.by;
  return by ? t("twoStep.setUp.leadBy", { name: by }) : t("twoStep.setUp.lead");
});

async function finish(): Promise<void> {
  const me = await setUp.finish();
  if (me) {
    toasts.success(t("twoStep.setUp.done"));
    await router.replace({ name: stepFor(me) ?? "admin-home" });
  }
}

async function signOut(): Promise<void> {
  await session.signOut().catch(() => undefined);
  await router.replace({ name: "admin-sign-in" });
}
</script>

<template>
  <BarePage foot="business">
    <div v-if="session.me" class="card bc-bare-card wide">
      <div class="card-body">
        <form novalidate @submit.prevent="finish">
          <h1 class="h2 mb-1">{{ t("twoStep.setUp.title") }}</h1>
          <p class="text-body-secondary mb-3">{{ lead }}</p>
          <div class="d-flex align-items-center gap-2 p-2 mb-4 rounded-3 bg-body-tertiary small">
            <StaffAvatar :name="session.me.name" />
            <span class="min-w-0">
              <b>{{ session.me.name }}</b> · {{ session.me.username }} · {{ t(`roles.${session.me.role}`) }}
            </span>
          </div>
          <div v-if="failed" class="alert alert-danger d-flex gap-2 align-items-start" role="alert">
            <i class="bi bi-exclamation-octagon-fill flex-none mt-1" aria-hidden="true"></i>
            <div class="flex-grow-1 min-w-0">
              {{ failed }}
              <button
                v-if="ended || !begun"
                type="button"
                class="btn btn-link p-0 align-baseline bc-small-link"
                :disabled="busy"
                @click="setUp.begin"
              >
                {{ t("twoStep.setUp.startAgain") }}
              </button>
            </div>
          </div>
          <TwoStepSteps
            v-if="begun && !ended"
            v-model:code="code"
            :begun="begun"
            :username="session.me.username"
            :error="error"
          />
          <p v-else-if="busy" class="text-body-secondary d-flex align-items-center gap-2 mb-0" role="status">
            <span class="spinner-border spinner-border-sm" aria-hidden="true"></span>{{ t("twoStep.setUp.reading") }}
          </p>
          <button v-if="begun && !ended" type="submit" class="btn btn-primary w-100 mt-4" :disabled="busy">
            {{ t("twoStep.setUp.finish") }}
          </button>
          <p class="small text-body-secondary text-center mt-3 mb-0">
            {{ t("twoStep.setUp.notYou") }}
            <button type="button" class="btn btn-link p-0 align-baseline bc-small-link" @click="signOut">
              {{ t("twoStep.setUp.signOut") }}
            </button>
          </p>
        </form>
      </div>
    </div>
    <RecentPasswordModal />
  </BarePage>
</template>
