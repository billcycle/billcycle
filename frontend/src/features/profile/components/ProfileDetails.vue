<!-- SPDX-License-Identifier: Apache-2.0 -->
<script setup lang="ts">
import { computed, reactive, ref, useId, watch } from "vue";
import { useI18n } from "vue-i18n";

import { errorMessage, refusedField } from "@/api/http";
import { useRecent } from "@/composables/useRecent";
import { updateProfile } from "@/features/profile/api";
import { useAdminSessionStore, type Staff } from "@/stores/adminSession";
import { useToastsStore } from "@/stores/toasts";

// Your name and email, which you change here, and the username you sign in with, which is shown and not changed. Save
// waits for a change. What the server refuses is said under the field it names.
//
// Password resets go to the email, so another one may ask for the password again (useRecent), and is saved once it is
// typed. A new name alone never does.
//
// A directory account's name and email are the directory's, brought here at each sign-in: they are shown, and not
// changed, here.
//
// The drawing's language and time zone join when the interface has more than one of each to offer.
const props = defineProps<{ me: Staff }>();
const session = useAdminSessionStore();
const toasts = useToastsStore();
const withRecent = useRecent();
const { t } = useI18n();
const ids = {
  name: useId(),
  nameHelp: useId(),
  username: useId(),
  usernameHelp: useId(),
  email: useId(),
  emailHelp: useId(),
};

// The fields go by who is signed in as that changes. Each is watched on its own, as typing the password again brings the
// same person anew, which leaves what is typed here as it is.
const form = reactive({ name: props.me.name, email: props.me.email });
watch([() => props.me.name, () => props.me.email], ([name, email]) => Object.assign(form, { name, email }));
const directory = computed(() => props.me.source === "directory");
const dirty = computed(
  () => !directory.value && (form.name.trim() !== props.me.name || form.email.trim() !== props.me.email),
);

const busy = ref(false);
const error = reactive({ field: "", message: "" });

async function save(): Promise<void> {
  busy.value = true;
  Object.assign(error, { field: "", message: "" });
  try {
    const saved = await withRecent(() => updateProfile(form.name.trim(), form.email.trim()));
    session.changed({ name: saved.name, email: saved.email });
    toasts.success(t("profile.saved"));
  } catch (e) {
    Object.assign(error, { field: refusedField(e), message: errorMessage(e) });
  } finally {
    busy.value = false;
  }
}
</script>

<template>
  <form class="card" novalidate @submit.prevent="save">
    <div class="card-header">
      <div class="min-w-0">
        <h2>{{ t("profile.details") }}</h2>
      </div>
      <div class="bc-acts">
        <button type="submit" class="btn btn-primary btn-sm" :disabled="busy || !dirty">{{ t("profile.save") }}</button>
      </div>
    </div>
    <div class="card-body">
      <div class="row g-3">
        <div class="col-md-6">
          <label class="form-label" :for="ids.name">{{ t("profile.name") }}</label>
          <input
            :id="ids.name"
            v-model="form.name"
            class="form-control"
            :class="{ 'is-invalid': error.field === 'name', 'bg-body-tertiary': directory }"
            autocomplete="name"
            :readonly="directory"
            :aria-describedby="directory ? ids.nameHelp : undefined"
            required
          />
          <div v-if="error.field === 'name'" class="invalid-feedback">{{ error.message }}</div>
          <div v-if="directory" :id="ids.nameHelp" class="form-text">{{ t("profile.fromDirectory") }}</div>
        </div>
        <div class="col-md-6">
          <label class="form-label" :for="ids.username">{{ t("profile.username") }}</label>
          <input
            :id="ids.username"
            :value="me.username"
            class="form-control bg-body-tertiary bc-mono"
            readonly
            :aria-describedby="ids.usernameHelp"
          />
          <div :id="ids.usernameHelp" class="form-text">
            {{ directory ? t("profile.usernameHelpDirectory") : t("profile.usernameHelp") }}
          </div>
        </div>
        <div class="col-md-6">
          <label class="form-label" :for="ids.email">{{ t("profile.email") }}</label>
          <input
            :id="ids.email"
            v-model="form.email"
            type="email"
            class="form-control"
            :class="{ 'is-invalid': error.field === 'email', 'bg-body-tertiary': directory }"
            autocomplete="email"
            :readonly="directory"
            :aria-describedby="ids.emailHelp"
            required
          />
          <div v-if="error.field === 'email'" class="invalid-feedback">{{ error.message }}</div>
          <div :id="ids.emailHelp" class="form-text">
            {{ directory ? t("profile.fromDirectory") : t("profile.emailHelp") }}
          </div>
        </div>
      </div>
      <p v-if="directory" class="small text-body-secondary mt-3 mb-0">{{ t("profile.setInDirectory") }}</p>
      <div
        v-if="error.message && !['name', 'email'].includes(error.field)"
        class="alert alert-danger mt-3 mb-0"
        role="alert"
      >
        {{ error.message }}
      </div>
    </div>
  </form>
</template>
