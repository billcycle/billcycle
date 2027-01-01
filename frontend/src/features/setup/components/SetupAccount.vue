<!-- SPDX-License-Identifier: Apache-2.0 -->
<script setup lang="ts">
import { computed, reactive, ref, useId } from "vue";
import { I18nT, useI18n } from "vue-i18n";

import { ApiError, errorMessage } from "@/api/http";
import { usePageRouter } from "@/composables/usePageRouter";
import { checkSetupPassword } from "@/features/setup/api";
import { useDatabase } from "@/features/setup/composables/useDatabase";
import PasswordRules from "@/features/signin/components/PasswordRules.vue";
import { usePasswordCheck } from "@/features/signin/composables/usePasswordCheck";
import { usePasswordRules } from "@/features/signin/composables/usePasswordRules";
import { useAdminSessionStore, type SetupState } from "@/stores/adminSession";

// Setup's first step: the database the server's environment gave it, said to be connected, and the first account, an
// Admin, with the password they choose, its rules ticked off as it is typed. Continue makes the account and signs in as
// it, and the page goes on to the business. A refusal names the field to change. The thirty minutes running out shows
// the page that says how to open it again, and an account made meanwhile, in another browser or on the server, leads
// to signing in.
const props = defineProps<{ database: SetupState["database"] }>();
const emit = defineEmits<{ done: [] }>();
const session = useAdminSessionStore();
const router = usePageRouter();
const { t } = useI18n();
const ids = {
  name: useId(),
  username: useId(),
  usernameHelp: useId(),
  email: useId(),
  emailHelp: useId(),
  password: useId(),
  again: useId(),
  mismatch: useId(),
  error: useId(),
};

const account = reactive({ name: "", username: "", email: "" });
const password = ref("");
const again = ref("");
const check = usePasswordCheck(password, checkSetupPassword);
const { rules, meter, met } = usePasswordRules(password, check);
const mismatch = computed(() => again.value !== "" && again.value !== password.value);

const busy = ref(false);
// refused is what the server refused at the last Continue: the field it named ("" for none), and why.
const refused = reactive({ field: "", message: "" });
const errorFor = (field: string) => (refused.field === field ? refused.message : "");
// describedby is a field's help, and what was refused of it.
const describedby = (field: string, help = "") =>
  [help, errorFor(field) ? ids.error : ""].filter(Boolean).join(" ") || undefined;

// The database is named as the drawing names it: its name and its server as the environment gives them.
const { engine, variables } = useDatabase(() => props.database);

async function submit(): Promise<void> {
  busy.value = true;
  Object.assign(refused, { field: "", message: "" });
  try {
    await session.setUp({ ...account, password: password.value });
    emit("done");
  } catch (e) {
    if (e instanceof ApiError && (e.code === "setup_closed" || e.status === 404)) {
      // Asked again, how setup stands says why: closed, the page says how to open it again; set up meanwhile, there is
      // somebody to sign in as.
      const required = await session.needsSetup().catch(() => true);
      if (!required) {
        await router.replace({ name: "admin-sign-in" });
      }
      return;
    }
    const field = e instanceof ApiError && typeof e.details.field === "string" ? e.details.field : "";
    Object.assign(refused, { field, message: errorMessage(e) });
  } finally {
    busy.value = false;
  }
}
</script>

<template>
  <form novalidate @submit.prevent="submit">
    <div
      v-if="database"
      class="d-flex align-items-start gap-3 p-3 mb-4 border rounded-3 bg-body-tertiary small"
      role="status"
    >
      <i class="bi bi-database-check fs-5 text-success flex-none" aria-hidden="true"></i>
      <div class="min-w-0">
        <!-- The space is written out: one that is only a line break between two tags is dropped. -->
        <b>{{ t("setup.connected") }}</b>{{ " " }}
        <I18nT v-if="database.host" keypath="setup.databaseOn" scope="global">
          <template #engine>{{ engine }}</template>
          <template #name
            ><span class="font-monospace">{{ database.name }}</span></template
          >
          <template #host
            ><span class="font-monospace">{{ database.host }}</span></template
          >
        </I18nT>
        <I18nT v-else keypath="setup.databaseFile" scope="global">
          <template #engine>{{ engine }}</template>
          <template #name
            ><span class="font-monospace">{{ database.name }}</span></template
          >
        </I18nT>
        {{ t("setup.databaseWhy") }}
        <div class="d-flex flex-wrap gap-1 mt-2">
          <span v-for="v in variables" :key="v" class="bc-envtag">
            <i class="bi bi-lock-fill" aria-hidden="true"></i>{{ v }}
          </span>
        </div>
      </div>
    </div>

    <h2 class="h3 mb-1">{{ t("setup.account") }}</h2>
    <p class="small text-body-secondary mb-3">{{ t("setup.accountLead") }}</p>
    <div v-if="refused.message && !refused.field" class="alert alert-danger" role="alert">{{ refused.message }}</div>
    <div class="row g-3">
      <div class="col-sm-6">
        <label class="form-label" :for="ids.name">{{ t("setup.name") }}</label>
        <input
          :id="ids.name"
          v-model="account.name"
          class="form-control"
          :class="{ 'is-invalid': errorFor('name') }"
          autocomplete="name"
          :aria-describedby="describedby('name')"
          required
        />
        <div v-if="errorFor('name')" :id="ids.error" class="invalid-feedback">{{ refused.message }}</div>
      </div>
      <div class="col-sm-6">
        <label class="form-label" :for="ids.username">{{ t("setup.username") }}</label>
        <input
          :id="ids.username"
          v-model="account.username"
          class="form-control"
          :class="{ 'is-invalid': errorFor('username') }"
          autocomplete="username"
          autocapitalize="none"
          spellcheck="false"
          :aria-describedby="describedby('username', ids.usernameHelp)"
          required
        />
        <div v-if="errorFor('username')" :id="ids.error" class="invalid-feedback">{{ refused.message }}</div>
        <div :id="ids.usernameHelp" class="form-text">{{ t("setup.usernameHelp") }}</div>
      </div>
      <div class="col-12">
        <label class="form-label" :for="ids.email">{{ t("setup.email") }}</label>
        <input
          :id="ids.email"
          v-model="account.email"
          type="email"
          class="form-control"
          :class="{ 'is-invalid': errorFor('email') }"
          autocomplete="email"
          :aria-describedby="describedby('email', ids.emailHelp)"
          required
        />
        <div v-if="errorFor('email')" :id="ids.error" class="invalid-feedback">{{ refused.message }}</div>
        <div :id="ids.emailHelp" class="form-text">{{ t("setup.emailHelp") }}</div>
      </div>
    </div>
    <div class="mt-3 mb-2">
      <label class="form-label" :for="ids.password">{{ t("setup.password") }}</label>
      <input
        :id="ids.password"
        v-model="password"
        type="password"
        class="form-control"
        :class="{ 'is-invalid': errorFor('password') }"
        autocomplete="new-password"
        :aria-describedby="describedby('password')"
        required
      />
      <div v-if="errorFor('password')" :id="ids.error" class="invalid-feedback">{{ refused.message }}</div>
    </div>
    <PasswordRules :rules="rules" :meter="meter" />
    <div>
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
    <div class="d-flex flex-wrap align-items-center gap-2 mt-4 pt-3 border-top">
      <span class="ms-auto d-flex flex-wrap gap-2">
        <button type="submit" class="btn btn-primary" :disabled="busy || !met || again !== password">
          {{ t("setup.next") }}
        </button>
      </span>
    </div>
  </form>
</template>
