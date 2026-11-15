<!-- SPDX-License-Identifier: Apache-2.0 -->
<script setup lang="ts">
import { reactive, ref, useId, useTemplateRef, watch } from "vue";
import { I18nT, useI18n } from "vue-i18n";
import { RouterLink } from "vue-router";

import { refusedField } from "@/api/http";
import BaseModal from "@/components/BaseModal.vue";
import { useHandOn } from "@/composables/useHandOn";
import { useLateEmit } from "@/composables/useLateEmit";
import { useRecent } from "@/composables/useRecent";
import { useWhyNot } from "@/composables/useWhyNot";
import { addMember, type WithTemporary } from "@/features/team/api";
import { roles, useAdminSessionStore, type Role } from "@/stores/adminSession";

// Adding a person: their name, the username they sign in with, their email and their role. They get a temporary
// password to sign in with, which the page shows once (added). Only an Admin can choose Admin, which the server holds to
// as well. A field the server refuses is marked, with why.
//
// While the directory is on, the window first asks how they sign in: a local account, as above, or the directory.
// Nobody is added for the directory, whose people join at their first sign-in once they are in a group mapped on Staff
// sign-in, so choosing it puts a note of that where the fields were, and there is nothing to add.
const props = withDefaults(defineProps<{ directory?: boolean }>(), { directory: false });
const open = defineModel<boolean>("open", { required: true });
const emit = defineEmits<{ added: [given: WithTemporary] }>();
// The person added is said once this window has gone, so that the window with their temporary password does not open
// while this one is still closing: Bootstrap's windows are one at a time.
const { handOn, closed } = useHandOn(open, useLateEmit(emit));
const whyNot = useWhyNot(open);
const session = useAdminSessionStore();
const { withRecent } = useRecent();
const { t } = useI18n();
const ids = {
  name: useId(),
  username: useId(),
  usernameHelp: useId(),
  email: useId(),
  role: useId(),
  roleHelp: useId(),
  via: useId(),
  localHelp: useId(),
  directoryHelp: useId(),
};
const via = ref<"local" | "directory">("local");
const first = useTemplateRef<HTMLInputElement>("first");

const empty = (): { name: string; username: string; email: string; role: Role } => ({
  name: "",
  username: "",
  email: "",
  role: "staff",
});
const form = reactive(empty());
const busy = ref(false);
const error = reactive({ field: "", message: "" });

// Each time it opens, it starts afresh.
watch(open, (now) => {
  if (now) {
    via.value = "local";
    Object.assign(form, empty());
    Object.assign(error, { field: "", message: "" });
  }
});

async function add(): Promise<void> {
  if (props.directory && via.value === "directory") {
    return;
  }
  busy.value = true;
  Object.assign(error, { field: "", message: "" });
  try {
    handOn(
      "added",
      await withRecent(() =>
        addMember({
          name: form.name.trim(),
          username: form.username.trim(),
          email: form.email.trim(),
          role: form.role,
        }),
      ),
    );
  } catch (e) {
    Object.assign(error, { field: refusedField(e), message: whyNot(e) });
  } finally {
    busy.value = false;
  }
}
</script>

<template>
  <BaseModal v-model:open="open" :title="t('team.addTitle')" @submit="add" @shown="first?.focus()" @closed="closed">
    <div class="row g-3">
      <fieldset v-if="directory" class="col-12">
        <legend class="form-label">{{ t("team.signsInWith") }}</legend>
        <div class="d-grid gap-2">
          <div v-for="w in ['local', 'directory'] as const" :key="w" class="form-check">
            <input
              :id="`${ids.via}-${w}`"
              v-model="via"
              class="form-check-input"
              type="radio"
              :name="ids.via"
              :value="w"
              :aria-describedby="w === 'local' ? ids.localHelp : ids.directoryHelp"
            />
            <label class="form-check-label" :for="`${ids.via}-${w}`">{{ t(`team.via.${w}`) }}</label>
            <div :id="w === 'local' ? ids.localHelp : ids.directoryHelp" class="form-text mt-0">
              {{ t(`team.via.${w}Help`) }}
            </div>
          </div>
        </div>
      </fieldset>
      <div v-if="directory && via === 'directory'" class="col-12">
        <div class="alert alert-info d-flex gap-2 align-items-start mb-0" role="note">
          <i class="bi bi-info-circle-fill flex-none mt-1" aria-hidden="true"></i>
          <div class="flex-grow-1 min-w-0">
            <I18nT keypath="team.viaDirectory" scope="global">
              <template #signin>
                <RouterLink :to="{ name: 'admin-settings-signin' }" @click="open = false">{{
                  t("team.signin")
                }}</RouterLink>
              </template>
            </I18nT>
          </div>
        </div>
      </div>
      <template v-else>
        <div class="col-sm-6">
          <label class="form-label" :for="ids.name">{{ t("team.name") }}</label>
          <input
            :id="ids.name"
            ref="first"
            v-model="form.name"
            class="form-control"
            :class="{ 'is-invalid': error.field === 'name' }"
            :placeholder="t('team.namePlaceholder')"
            autocomplete="off"
            required
          />
          <div v-if="error.field === 'name'" class="invalid-feedback">{{ error.message }}</div>
        </div>
        <div class="col-sm-6">
          <label class="form-label" :for="ids.username">{{ t("team.username") }}</label>
          <input
            :id="ids.username"
            v-model="form.username"
            class="form-control font-monospace"
            :class="{ 'is-invalid': error.field === 'username' }"
            :placeholder="t('team.usernamePlaceholder')"
            autocomplete="off"
            autocapitalize="none"
            spellcheck="false"
            :aria-describedby="ids.usernameHelp"
            required
          />
          <div v-if="error.field === 'username'" class="invalid-feedback">{{ error.message }}</div>
          <div :id="ids.usernameHelp" class="form-text">{{ t("team.usernameHelp") }}</div>
        </div>
        <div class="col-12">
          <label class="form-label" :for="ids.email">{{ t("team.email") }}</label>
          <input
            :id="ids.email"
            v-model="form.email"
            type="email"
            class="form-control"
            :class="{ 'is-invalid': error.field === 'email' }"
            :placeholder="t('team.emailPlaceholder')"
            autocomplete="off"
            required
          />
          <div v-if="error.field === 'email'" class="invalid-feedback">{{ error.message }}</div>
        </div>
        <div class="col-12">
          <label class="form-label" :for="ids.role">{{ t("team.role") }}</label>
          <select
            :id="ids.role"
            v-model="form.role"
            class="form-select"
            :class="{ 'is-invalid': error.field === 'role' }"
            :aria-describedby="ids.roleHelp"
          >
            <option
              v-for="r in roles"
              :key="r"
              :value="r"
              :disabled="r === 'admin' && !session.can('staff.make_admins')"
            >
              {{ t(`team.roleOptions.${r}`) }}
            </option>
          </select>
          <div v-if="error.field === 'role'" class="invalid-feedback">{{ error.message }}</div>
          <div :id="ids.roleHelp" class="form-text">
            {{ t("team.roleHelp") }}
            <RouterLink :to="{ name: 'admin-settings-roles' }" @click="open = false">{{
              t("team.roleHelpLink")
            }}</RouterLink>
          </div>
        </div>
      </template>
    </div>
    <div
      v-if="error.message && !['name', 'username', 'email', 'role'].includes(error.field)"
      class="alert alert-danger mt-3 mb-0"
      role="alert"
    >
      {{ error.message }}
    </div>
    <template #footer>
      <button type="button" class="btn btn-outline-secondary" data-bs-dismiss="modal">{{ t("modal.cancel") }}</button>
      <button v-if="!directory || via === 'local'" type="submit" class="btn btn-primary" :disabled="busy">
        {{ t("team.addSubmit") }}
      </button>
    </template>
  </BaseModal>
</template>
