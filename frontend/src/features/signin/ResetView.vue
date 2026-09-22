<!-- SPDX-License-Identifier: Apache-2.0 -->
<script setup lang="ts">
import { computed, onMounted, ref, useId, watch } from "vue";
import { useI18n } from "vue-i18n";
import { RouterLink, useRoute } from "vue-router";

import { errorMessage, isRefusal } from "@/api/http";
import BarePage from "@/components/BarePage.vue";
import EntryHead from "@/components/EntryHead.vue";
import StaffAvatar from "@/components/StaffAvatar.vue";
import { app } from "@/content/app";
import { checkReset, confirmReset, type ResetCheck } from "@/features/signin/api";
import PasswordRules from "@/features/signin/components/PasswordRules.vue";
import { usePasswordCheck } from "@/features/signin/composables/usePasswordCheck";
import { usePasswordRules } from "@/features/signin/composables/usePasswordRules";
import { timeOfDay } from "@/utils/dates";

// The page a reset link opens: whose password it chooses, and a new password for them, held to the rules as it is
// typed, as a first password is. The link's token is after the "#" in its address, which a browser never sends to a
// server, so it is in no log on the way; the page sends it with each check, and with the password. Saving spends the
// link and signs the account out everywhere, and the page then offers the sign-in page with the username filled in.
//
// A link that no longer works says so, whether it was used, ran out or was overtaken by a change of the password, and
// offers a new one. The page does not say which, as the server does not.
const route = useRoute();
const { t } = useI18n();
const ids = { password: useId(), again: useId(), error: useId(), mismatch: useId() };

// A newer link pasted over the one open changes only what is after the "#", which a browser does not load the page again
// for: the page reads the new link itself, and starts again.
const token = computed(() => route.hash.slice(1));
type State =
  | { kind: "reading" }
  | { kind: "choosing"; link: ResetCheck }
  | { kind: "expired" }
  | { kind: "unread"; message: string }
  | { kind: "done"; username: string };
const state = ref<State>(token.value ? { kind: "reading" } : { kind: "expired" });

const password = ref("");
const again = ref("");
const busy = ref(false);
const error = ref("");

// A link that stops working while the page is open, used elsewhere or run out, says so at the next check or the save.
function spent(e: unknown): boolean {
  if (isRefusal(e, "reset_link_expired")) {
    state.value = { kind: "expired" };
    return true;
  }
  return false;
}

// read asks whose password the link chooses. An answer that comes after another link has taken its place is not this
// link's, and is dropped.
async function read(): Promise<void> {
  const reading = token.value;
  password.value = "";
  again.value = "";
  error.value = "";
  if (!reading) {
    state.value = { kind: "expired" };
    return;
  }
  state.value = { kind: "reading" };
  try {
    const link = await checkReset(reading, "");
    if (token.value === reading) {
      state.value = { kind: "choosing", link };
    }
  } catch (e) {
    if (token.value === reading && !spent(e)) {
      state.value = { kind: "unread", message: errorMessage(e) };
    }
  }
}
onMounted(read);
watch(token, read);

const check = usePasswordCheck(password, (typed, signal) =>
  checkReset(token.value, typed, signal).catch((e: unknown) => {
    spent(e);
    throw e;
  }),
);
// The rules are Settings › Staff sign-in's, as the link's first read said them.
const link = computed(() => (state.value.kind === "choosing" ? state.value.link : null));
const { rules, meter, met } = usePasswordRules(password, check, {
  least: () => link.value?.password_length ?? app.minPasswordLength,
  common: () => link.value?.refuse_common ?? true,
});
const mismatch = computed(() => again.value !== "" && again.value !== password.value);

async function save(): Promise<void> {
  busy.value = true;
  error.value = "";
  try {
    const { username } = await confirmReset(token.value, password.value);
    state.value = { kind: "done", username };
  } catch (e) {
    if (!spent(e)) {
      error.value = errorMessage(e);
    }
  } finally {
    busy.value = false;
  }
}
</script>

<template>
  <BarePage foot="business">
    <div v-if="state.kind !== 'reading'" class="card bc-bare-card">
      <div class="card-body">
        <form v-if="state.kind === 'choosing'" novalidate @submit.prevent="save">
          <h1 class="h2 mb-1">{{ t("reset.title") }}</h1>
          <p class="text-body-secondary mb-3">{{ t("reset.lead") }}</p>
          <div class="d-flex align-items-center gap-2 p-2 mb-4 rounded-3 bg-body-tertiary small">
            <StaffAvatar :name="state.link.name" />
            <span class="min-w-0">
              <b>{{ state.link.name }}</b> · {{ state.link.username }} · {{ t(`roles.${state.link.role}`) }}
            </span>
          </div>
          <!-- The username, for a password manager to save the new password against. -->
          <input type="text" class="d-none" :value="state.link.username" autocomplete="username" readonly />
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
            {{ t("reset.submit") }}
          </button>
          <p class="small text-body-secondary text-center mt-3 mb-0">
            {{ t("reset.until", { time: timeOfDay(state.link.expires_at) }) }}
          </p>
        </form>

        <template v-else-if="state.kind === 'done'">
          <EntryHead icon="check-lg" tone="success" :title="t('reset.doneTitle')" />
          <p class="mb-4">{{ t("reset.doneMore") }}</p>
          <div class="d-grid">
            <RouterLink :to="{ name: 'admin-sign-in', query: { username: state.username } }" class="btn btn-primary">
              {{ t("reset.signIn") }}
            </RouterLink>
          </div>
        </template>

        <template v-else-if="state.kind === 'expired'">
          <EntryHead icon="hourglass-bottom" tone="warning" :title="t('reset.expiredTitle')" />
          <p class="mb-4">{{ t("reset.expiredMore") }}</p>
          <div class="d-grid gap-2">
            <RouterLink :to="{ name: 'admin-forgot' }" class="btn btn-primary">{{ t("reset.newLink") }}</RouterLink>
            <RouterLink :to="{ name: 'admin-sign-in' }" class="btn btn-outline-secondary">
              {{ t("forgot.back") }}
            </RouterLink>
          </div>
        </template>

        <template v-else>
          <div class="alert alert-danger d-flex gap-2 align-items-start mb-3" role="alert">
            <i class="bi bi-exclamation-octagon-fill flex-none mt-1" aria-hidden="true"></i>
            <div class="flex-grow-1 min-w-0">{{ state.message }}</div>
          </div>
          <p class="small text-center mb-0">
            <RouterLink :to="{ name: 'admin-sign-in' }">{{ t("forgot.back") }}</RouterLink>
          </p>
        </template>
      </div>
    </div>
  </BarePage>
</template>
