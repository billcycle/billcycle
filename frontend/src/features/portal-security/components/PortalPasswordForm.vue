<!-- SPDX-License-Identifier: Apache-2.0 -->
<script setup lang="ts">
import { computed, ref, useId } from "vue";
import { useI18n } from "vue-i18n";

import { useAction } from "@/composables/useAction";
import { useLateEmit } from "@/composables/useLateEmit";
import { checkPassword, setPassword, type SigningIn } from "@/features/portal-security/api";
import PasswordRules from "@/features/signin/components/PasswordRules.vue";
import { usePasswordCheck } from "@/features/signin/composables/usePasswordCheck";
import { usePasswordRules } from "@/features/signin/composables/usePasswordRules";

// The form that adds a password, or changes the one there is (changing): the new password, with its rules ticked off as
// it is typed (the length, not a common one, and not the email address it signs in with), then again. Save waits until
// the rules are met and the copies match; the server checks them again, and a refusal is said under the password.
// Nothing asks for the password there is: the person is signed in, and an emailed link opens the account all the same.
const props = defineProps<{ email: string; changing: boolean }>();
const emit = defineEmits<{ saved: [signingIn: SigningIn]; cancel: [] }>();
const tell = useLateEmit(emit);
const { t } = useI18n();
const ids = { password: useId(), again: useId(), error: useId(), mismatch: useId() };

const password = ref("");
const again = ref("");
const check = usePasswordCheck(password, checkPassword);
const { rules, meter, met } = usePasswordRules(password, check, { email: props.email });
const mismatch = computed(() => again.value !== "" && again.value !== password.value);

const {
  run: save,
  busy,
  error,
} = useAction(async () => {
  tell("saved", await setPassword(password.value));
});
</script>

<template>
  <form class="bc-short-form" novalidate @submit.prevent="save">
    <h3 class="h4 fw-semibold mb-3">{{ changing ? t("portalSecurity.changing") : t("portalSecurity.adding") }}</h3>
    <!-- The address it signs in with, for a password manager to file the password under; nobody sees it. -->
    <input type="text" class="d-none" :value="email" autocomplete="username" tabindex="-1" aria-hidden="true" />
    <div class="mb-2">
      <label class="form-label" :for="ids.password">{{ t("portalSecurity.newPassword") }}</label>
      <input
        :id="ids.password"
        v-model="password"
        type="password"
        class="form-control"
        :class="{ 'is-invalid': error, 'is-valid': met && !error }"
        autocomplete="new-password"
        :aria-describedby="error ? ids.error : undefined"
        required
      />
      <div v-if="error" :id="ids.error" class="invalid-feedback">{{ error }}</div>
    </div>
    <PasswordRules :rules="rules" :meter="meter" />
    <div class="mb-3">
      <label class="form-label" :for="ids.again">{{ t("portalSecurity.again") }}</label>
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
      <div v-if="mismatch" :id="ids.mismatch" class="invalid-feedback">{{ t("portalSecurity.mismatch") }}</div>
    </div>
    <div class="d-flex flex-wrap gap-2">
      <button type="submit" class="btn btn-primary" :disabled="busy || !met || again !== password">
        {{ t("portalSecurity.save") }}
      </button>
      <button type="button" class="btn btn-outline-secondary" :disabled="busy" @click="emit('cancel')">
        {{ t("portalSecurity.cancel") }}
      </button>
    </div>
  </form>
</template>
