<!-- SPDX-License-Identifier: Apache-2.0 -->
<script setup lang="ts">
import { computed, reactive, ref, useId } from "vue";
import { I18nT, useI18n } from "vue-i18n";
import { RouterLink } from "vue-router";

import { refusedField } from "@/api/http";
import { usePageToasts } from "@/composables/usePageToasts";
import { useWhyNot } from "@/composables/useWhyNot";
import { changePassword, type Session } from "@/features/profile/api";
import { useAdminSessionStore, type Staff } from "@/stores/adminSession";
import { shortDay } from "@/utils/dates";

// Your password: the current one, then the new one twice. Changing it signs you out everywhere else, and the notice
// says where. A wrong current password counts towards the account's lock, as at sign-in. The three fields are required,
// and the browser says so of an empty one before anything is sent.
//
// The new password's help says the rules as Settings › Staff sign-in sets them, and leads there for whoever may open it.
// A directory account has no password here: the card says that the directory keeps it, and where it is changed.
const props = defineProps<{ me: Staff }>();
const emit = defineEmits<{ changed: [signedOut: Session[]] }>();
const session = useAdminSessionStore();
const toasts = usePageToasts();
const whyNot = useWhyNot();
const { t } = useI18n();
const ids = { current: useId(), next: useId(), nextHelp: useId(), again: useId() };

const form = reactive({ current: "", next: "", again: "" });
const busy = ref(false);
const error = reactive({ field: "", message: "" });
const justNow = ref(false);

const changedLine = computed(() => {
  if (justNow.value) {
    return t("profile.changedJustNow");
  }
  return props.me.password_changed_at ? t("profile.changedOn", { day: shortDay(props.me.password_changed_at) }) : "";
});
const mismatch = computed(() => form.again !== "" && form.again !== form.next);

// Where the notice says you were signed out: the one other browser by its kind, or how many.
function signedOutWords(ended: Session[]): string {
  if (ended.length === 1) {
    return t("profile.signedOutOne", { device: t(`yourDevice.${ended[0]!.device}`) });
  }
  return ended.length > 1 ? t("profile.signedOutMany", { n: ended.length }) : "";
}

async function change(): Promise<void> {
  Object.assign(error, { field: "", message: "" });
  // Two copies that do not match are not sent, which is said under the second for as long as they do not.
  if (form.next !== form.again) {
    return;
  }
  busy.value = true;
  try {
    const ended = await changePassword(form.current, form.next);
    Object.assign(form, { current: "", next: "", again: "" });
    justNow.value = true;
    session.changed({ password_changed_at: new Date().toISOString() });
    toasts.success(t("profile.changed"), signedOutWords(ended) || undefined);
    emit("changed", ended);
  } catch (e) {
    const field = refusedField(e);
    Object.assign(error, {
      field: field === "current_password" ? "current" : field === "new_password" ? "next" : "",
      message: whyNot(e),
    });
  } finally {
    busy.value = false;
  }
}
</script>

<template>
  <div v-if="me.source === 'directory'" class="card">
    <div class="card-header">
      <div class="min-w-0">
        <h2>{{ t("profile.password") }}</h2>
      </div>
    </div>
    <div class="card-body">
      <div class="alert alert-info d-flex gap-2 align-items-start mb-0" role="note">
        <i class="bi bi-info-circle-fill flex-none mt-1" aria-hidden="true"></i>
        <div class="flex-grow-1 min-w-0">
          <b>{{ t("profile.directoryPassword.lead") }}</b> {{ t("profile.directoryPassword.rest") }}
        </div>
      </div>
    </div>
  </div>
  <form v-else class="card" @submit.prevent="change">
    <div class="card-header">
      <div class="min-w-0">
        <h2>{{ t("profile.password") }}</h2>
        <p v-if="changedLine" class="bc-sub">{{ changedLine }}</p>
      </div>
    </div>
    <div class="card-body">
      <!-- The username, for a password manager to file the new password under; nobody sees it. -->
      <input type="text" class="d-none" :value="me.username" autocomplete="username" tabindex="-1" aria-hidden="true" />
      <div class="mb-3">
        <label class="form-label" :for="ids.current">{{ t("profile.current") }}</label>
        <input
          :id="ids.current"
          v-model="form.current"
          type="password"
          class="form-control"
          :class="{ 'is-invalid': error.field === 'current' }"
          autocomplete="current-password"
          required
        />
        <div v-if="error.field === 'current'" class="invalid-feedback">{{ error.message }}</div>
      </div>
      <div class="mb-3">
        <label class="form-label" :for="ids.next">{{ t("profile.newPassword") }}</label>
        <input
          :id="ids.next"
          v-model="form.next"
          type="password"
          class="form-control"
          :class="{ 'is-invalid': error.field === 'next' }"
          autocomplete="new-password"
          :aria-describedby="ids.nextHelp"
          required
        />
        <div v-if="error.field === 'next'" class="invalid-feedback">{{ error.message }}</div>
        <div :id="ids.nextHelp" class="form-text">
          <I18nT
            :keypath="session.rules.refuse_common ? 'profile.newHelp' : 'profile.newHelpCommonAllowed'"
            scope="global"
          >
            <template #n>{{ session.rules.password_length }}</template>
            <template #page>
              <RouterLink v-if="session.can('settings.read')" :to="{ name: 'admin-settings-signin' }">{{
                t("profile.rulesPage")
              }}</RouterLink>
              <template v-else>{{ t("profile.rulesPage") }}</template>
            </template>
          </I18nT>
        </div>
      </div>
      <div class="mb-3">
        <label class="form-label" :for="ids.again">{{ t("profile.again") }}</label>
        <input
          :id="ids.again"
          v-model="form.again"
          type="password"
          class="form-control"
          :class="{ 'is-invalid': mismatch }"
          autocomplete="new-password"
          required
        />
        <div v-if="mismatch" class="invalid-feedback">{{ t("profile.mismatch") }}</div>
      </div>
      <div v-if="error.message && !error.field" class="alert alert-danger" role="alert">{{ error.message }}</div>
      <div class="d-flex flex-wrap align-items-center gap-3">
        <button type="submit" class="btn btn-primary" :disabled="busy">
          {{ t("profile.change") }}
        </button>
        <span class="small text-body-secondary">{{ t("profile.changeNote") }}</span>
      </div>
    </div>
  </form>
</template>
