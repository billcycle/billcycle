<!-- SPDX-License-Identifier: Apache-2.0 -->
<script setup lang="ts">
import { computed, reactive, ref, useId, watch } from "vue";
import { useI18n } from "vue-i18n";

import { refusedField } from "@/api/http";
import { usePageToasts } from "@/composables/usePageToasts";
import { useRecent } from "@/composables/useRecent";
import { useWhyNot } from "@/composables/useWhyNot";
import { updateProfile } from "@/features/profile/api";
import { languageName, LANGUAGES } from "@/i18n/languages";
import { useAdminSessionStore, type Staff } from "@/stores/adminSession";
import { useBusinessStore } from "@/stores/business";
import { useLanguageStore } from "@/stores/language";
import { keepTyped } from "@/utils/typed";
import { NAMED_ZONES, namedZone, otherZones } from "@/utils/zones";

// Your name and email, which you change here, the username you sign in with, which is shown and not changed, the
// language admin is shown in, and the time zone it shows you its times in: your browser's language and the business's
// zone, unless you choose others. Save waits for a change, and the page turns to a new language as it is saved. What the
// server refuses is said under the field it names.
//
// Password resets go to the email, so another one may ask for the password again (useRecent), and is saved once it is
// typed. A new name, or another language or time zone, alone never does.
//
// A directory account's name and email are the directory's, brought here at each sign-in: they are shown, and not
// changed, here. The language and the time zone are BillCycle's to keep, so they are chosen here like anybody's.
const props = defineProps<{ me: Staff }>();
const session = useAdminSessionStore();
const business = useBusinessStore();
const { withRecent } = useRecent();
const toasts = usePageToasts();
const whyNot = useWhyNot();
const { t } = useI18n();
const ids = {
  name: useId(),
  nameHelp: useId(),
  username: useId(),
  usernameHelp: useId(),
  email: useId(),
  emailHelp: useId(),
  language: useId(),
  languageHelp: useId(),
  zone: useId(),
};

// What is typed and chosen here stays until it is saved, whatever else about you changes meanwhile, as your password
// may in its own card, and what is typed while a save is on its way stays too (keepTyped). Typing the password again
// brings the same person anew, which changes none of the four.
const form = reactive({
  name: props.me.name,
  email: props.me.email,
  language: props.me.language,
  zone: props.me.time_zone,
});
let take = keepTyped(form);
watch(
  [() => props.me.name, () => props.me.email, () => props.me.language, () => props.me.time_zone],
  ([name, email, language, zone]) => take({ name, email, language, zone }),
);
const directory = computed(() => props.me.source === "directory");
const dirty = computed(
  () =>
    form.language !== props.me.language ||
    form.zone !== props.me.time_zone ||
    (!directory.value && (form.name.trim() !== props.me.name || form.email.trim() !== props.me.email)),
);

// The first choice of language is the browser's, named when BillCycle writes in one the browser asks for.
const reading = useLanguageStore();
const browsersSaid = computed(() =>
  reading.browsers
    ? t("profile.browsersLanguageNamed", { language: languageName(reading.browsers) })
    : t("profile.browsersLanguage"),
);

// The zones offered: the business's, whichever it moves to, then those with an everyday name, then the rest. The one it
// keeps now is not offered a second time by its own name, unless that is the one saved, or was chosen before the page
// knew whose it is.
const businessZone = computed(() => business.facts?.time_zone ?? "");
const businessZoneSaid = computed(() => {
  const name = namedZone(businessZone.value);
  return businessZone.value === ""
    ? t("profile.businessZone")
    : t("profile.businessZoneNamed", { zone: name ? t(`zones.${name}`) : businessZone.value });
});
const offered = (zone: string): boolean =>
  zone !== businessZone.value || zone === props.me.time_zone || zone === form.zone;
const named = computed(() => NAMED_ZONES.filter((z) => offered(z.zone)));
const others = computed(() => otherZones([props.me.time_zone]).filter(offered));

const busy = ref(false);
const error = reactive({ field: "", message: "" });

async function save(): Promise<void> {
  busy.value = true;
  Object.assign(error, { field: "", message: "" });
  // What is sent counts as typed no more, unless it is refused.
  const before = take;
  take = keepTyped(form);
  try {
    const saved = await withRecent(() => updateProfile(form.name.trim(), form.email.trim(), form.zone, form.language));
    session.changed({
      name: saved.name,
      email: saved.email,
      time_zone: saved.time_zone,
      language: saved.language,
    });
    // Admin turns to the language saved as the session is changed: the notice waits for its words, to be said in them.
    await reading.settled();
    toasts.success(t("profile.saved"));
  } catch (e) {
    take = before;
    Object.assign(error, { field: refusedField(e), message: whyNot(e) });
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
        <div class="col-md-6">
          <label class="form-label" :for="ids.language">{{ t("profile.language") }}</label>
          <select
            :id="ids.language"
            v-model="form.language"
            class="form-select"
            :class="{ 'is-invalid': error.field === 'language' }"
            :aria-describedby="ids.languageHelp"
          >
            <option value="">{{ browsersSaid }}</option>
            <option v-for="(name, code) in LANGUAGES" :key="code" :value="code" :lang="code">{{ name }}</option>
          </select>
          <div v-if="error.field === 'language'" class="invalid-feedback">{{ error.message }}</div>
          <div :id="ids.languageHelp" class="form-text">{{ t("profile.languageHelp") }}</div>
        </div>
        <div class="col-md-8">
          <label class="form-label" :for="ids.zone">{{ t("profile.timeZone") }}</label>
          <select
            :id="ids.zone"
            v-model="form.zone"
            class="form-select"
            :class="{ 'is-invalid': error.field === 'time_zone' }"
          >
            <option value="">{{ businessZoneSaid }}</option>
            <option v-for="z in named" :key="z.zone" :value="z.zone">{{ t(`zones.${z.name}`) }}</option>
            <optgroup :label="t('general.otherZones')">
              <option v-for="z in others" :key="z" :value="z">{{ z }}</option>
            </optgroup>
          </select>
          <div v-if="error.field === 'time_zone'" class="invalid-feedback">{{ error.message }}</div>
        </div>
      </div>
      <p v-if="directory" class="small text-body-secondary mt-3 mb-0">{{ t("profile.setInDirectory") }}</p>
      <div
        v-if="error.message && !['name', 'email', 'language', 'time_zone'].includes(error.field)"
        class="alert alert-danger mt-3 mb-0"
        role="alert"
      >
        {{ error.message }}
      </div>
    </div>
  </form>
</template>
