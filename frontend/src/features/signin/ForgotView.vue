<!-- SPDX-License-Identifier: Apache-2.0 -->
<script setup lang="ts">
import { computed, ref, useId } from "vue";
import { useI18n } from "vue-i18n";
import { RouterLink, useRoute } from "vue-router";

import { errorMessage, refusedField } from "@/api/http";
import BarePage from "@/components/BarePage.vue";
import { useLengthWords } from "@/composables/useLengthWords";
import { requestReset } from "@/features/signin/api";
import CustomersSignIn from "@/features/signin/components/CustomersSignIn.vue";
import StaffSignInHead from "@/features/signin/components/StaffSignInHead.vue";

// Forgot your password?: a username, and a link to choose a new password emailed to the address on its account. The
// answer is the same whether there is such an account or not, and whether it could be sent or not, so that the page
// says nothing of who has an account: it says how long a link works, and offers to send it again. The username comes
// filled in from the sign-in page, when one was typed there, and goes back to it.
//
// The drawing's line under the title is the business's name, its foot the business and the version, and under the card
// a link to the customers' sign-in, as on the sign-in page. While the directory is on, what is sent also says that a
// work network password is changed where it always is, whatever was typed, so that it says nothing of who signs in how.
const route = useRoute();
const { t } = useI18n();
const ids = { username: useId(), error: useId() };

const username = ref(typeof route.query.username === "string" ? route.query.username : "");
const sent = ref<{ username: string; minutes: number; directory: boolean } | null>(null);
// How long the link sent works, in words, as Settings › Staff sign-in has it: "15 minutes", "an hour".
const lengthWords = useLengthWords("hours", { inSentence: true });
const busy = ref(false);
// What the server refused: under the field when it was the username, above the form when it was anything else, such as
// too many links asked for at once.
const problem = ref<{ field: string; message: string } | null>(null);

async function send(): Promise<void> {
  const asked = username.value.trim();
  busy.value = true;
  problem.value = null;
  try {
    const { minutes, directory } = await requestReset(asked);
    sent.value = { username: asked, minutes, directory: directory === true };
  } catch (e) {
    problem.value = { field: refusedField(e), message: errorMessage(e) };
  } finally {
    busy.value = false;
  }
}

const back = computed(() => ({
  name: "admin-sign-in",
  query: username.value.trim() ? { username: username.value.trim() } : {},
}));
</script>

<template>
  <BarePage foot="business">
    <div class="card bc-bare-card">
      <div class="card-body">
        <form @submit.prevent="send">
          <StaffSignInHead />
          <h2 class="h3 mb-1">{{ t("forgot.title") }}</h2>
          <p class="small text-body-secondary mb-3">{{ t("forgot.lead") }}</p>
          <div v-if="sent" class="alert alert-info d-flex gap-2 align-items-start mb-3" role="status">
            <i class="bi bi-envelope flex-none mt-1" aria-hidden="true"></i>
            <div class="flex-grow-1 min-w-0">
              <b>{{ t("forgot.sentLead", { username: sent.username }) }}</b>
              {{ t("forgot.sentRest", { length: lengthWords(`${sent.minutes}m`) }) }}
              <template v-if="sent.directory">{{ t("forgot.sentDirectory") }}</template>
            </div>
          </div>
          <div
            v-if="problem && problem.field !== 'username'"
            class="alert alert-danger d-flex gap-2 align-items-start mb-3"
            role="alert"
          >
            <i class="bi bi-exclamation-octagon-fill flex-none mt-1" aria-hidden="true"></i>
            <div class="flex-grow-1 min-w-0">{{ problem.message }}</div>
          </div>
          <div class="mb-3">
            <label class="form-label" :for="ids.username">{{ t("signIn.username") }}</label>
            <input
              :id="ids.username"
              v-model="username"
              class="form-control"
              :class="{ 'is-invalid': problem?.field === 'username' }"
              :placeholder="t('signIn.usernamePlaceholder')"
              autocomplete="username"
              autocapitalize="none"
              spellcheck="false"
              :aria-describedby="problem?.field === 'username' ? ids.error : undefined"
              required
            />
            <div v-if="problem?.field === 'username'" :id="ids.error" class="invalid-feedback">
              {{ problem.message }}
            </div>
          </div>
          <button type="submit" class="btn btn-primary w-100" :disabled="busy">
            {{ sent ? t("forgot.again") : t("forgot.send") }}
          </button>
          <p class="small text-center mt-3 mb-0">
            <RouterLink :to="back">{{ t("forgot.back") }}</RouterLink>
          </p>
        </form>
      </div>
    </div>
    <CustomersSignIn />
  </BarePage>
</template>
