<!-- SPDX-License-Identifier: Apache-2.0 -->
<script setup lang="ts">
import { computed, onBeforeUnmount, ref, useId, watch } from "vue";
import { useI18n } from "vue-i18n";
import { useRouter } from "vue-router";

import BarePage from "@/components/BarePage.vue";
import StaffAvatar from "@/components/StaffAvatar.vue";
import { useAction } from "@/composables/useAction";
import { app } from "@/content/app";
import { checkFirstPassword, type FirstPasswordCheck } from "@/features/signin/api";
import PasswordRules from "@/features/signin/components/PasswordRules.vue";
import { usePasswordRules } from "@/features/signin/composables/usePasswordRules";
import { useAdminSessionStore } from "@/stores/adminSession";

// The first page somebody signed in with a temporary password sees, and the only one that opens for them until they
// have chosen their own (router/adminGuards.ts). The rules are ticked off as it is typed, and Save waits until they are
// all met and the two copies match. Choosing it ends the temporary password and every other session, and goes on to
// admin.
//
// The drawing's foot names the business and the version, which join when there is a business and a version to name.
const session = useAdminSessionStore();
const router = useRouter();
const { t } = useI18n();
const ids = { password: useId(), again: useId(), error: useId(), mismatch: useId() };

const password = ref("");
const again = ref("");
const check = ref<FirstPasswordCheck | null>(null);
const { rules, meter, met } = usePasswordRules(password, check);

// What the server says of the password is asked once typing pauses, and only of a password long enough to be chosen. An
// answer about what was typed before is not kept: a change of the password forgets the last answer and stops the
// question in flight. An answer that does not come leaves the two rules unknown, and saving checks them all again.
const PAUSE = 300;
let pause = 0;
let asking: AbortController | null = null;
watch(password, (typed) => {
  check.value = null;
  window.clearTimeout(pause);
  asking?.abort();
  if ([...typed].length < app.minPasswordLength) {
    return;
  }
  pause = window.setTimeout(() => {
    const mine = new AbortController();
    asking = mine;
    checkFirstPassword(typed, mine.signal)
      .then((answer) => {
        if (asking === mine) {
          check.value = answer;
        }
      })
      .catch(() => undefined);
  }, PAUSE);
});
onBeforeUnmount(() => {
  window.clearTimeout(pause);
  asking?.abort();
});

const mismatch = computed(() => again.value !== "" && again.value !== password.value);

const {
  run: save,
  busy,
  error,
} = useAction(async () => {
  await session.choosePassword(password.value);
  await router.replace({ name: "admin-home" });
});

// Somebody who is not who the session says signs out, and signs in as themselves.
async function signOut(): Promise<void> {
  await session.signOut().catch(() => undefined);
  await router.replace({ name: "admin-sign-in" });
}
</script>

<template>
  <BarePage>
    <div v-if="session.me" class="card bc-bare-card">
      <div class="card-body">
        <form novalidate @submit.prevent="save">
          <h1 class="h2 mb-1">{{ t("firstPassword.title") }}</h1>
          <p class="text-body-secondary mb-3">
            {{
              session.me.temporary_set_by
                ? t("firstPassword.leadSetBy", { name: session.me.temporary_set_by })
                : t("firstPassword.leadOnServer")
            }}
          </p>
          <div class="d-flex align-items-center gap-2 p-2 mb-4 rounded-3 bg-body-tertiary small">
            <StaffAvatar :name="session.me.name" />
            <span class="min-w-0">
              <b>{{ session.me.name }}</b> · {{ session.me.username }} · {{ t(`roles.${session.me.role}`) }}
            </span>
          </div>
          <div class="mb-2">
            <label class="form-label" :for="ids.password">{{ t("firstPassword.newPassword") }}</label>
            <input
              :id="ids.password"
              v-model="password"
              type="password"
              class="form-control"
              :class="{ 'is-invalid': error }"
              autocomplete="new-password"
              :aria-describedby="error ? ids.error : undefined"
              required
            />
            <div v-if="error" :id="ids.error" class="invalid-feedback">{{ error }}</div>
          </div>
          <PasswordRules :rules="rules" :meter="meter" />
          <div class="mb-3">
            <label class="form-label" :for="ids.again">{{ t("firstPassword.again") }}</label>
            <input
              :id="ids.again"
              v-model="again"
              type="password"
              class="form-control"
              :class="{ 'is-invalid': mismatch }"
              autocomplete="new-password"
              :aria-describedby="mismatch ? ids.mismatch : undefined"
              required
            />
            <div v-if="mismatch" :id="ids.mismatch" class="invalid-feedback">{{ t("firstPassword.mismatch") }}</div>
          </div>
          <button type="submit" class="btn btn-primary w-100" :disabled="busy || !met || again !== password">
            {{ t("firstPassword.submit") }}
          </button>
          <p class="small text-body-secondary text-center mt-3 mb-0">
            {{ t("firstPassword.notYou") }}
            <button type="button" class="btn btn-link p-0 align-baseline bc-small-link" @click="signOut">
              {{ t("firstPassword.signOut") }}
            </button>
          </p>
        </form>
      </div>
    </div>
  </BarePage>
</template>
