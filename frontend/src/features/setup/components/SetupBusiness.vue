<!-- SPDX-License-Identifier: Apache-2.0 -->
<script setup lang="ts">
import { computed, onMounted, ref, useId } from "vue";
import { useI18n } from "vue-i18n";

import { errorMessage } from "@/api/http";
import FileDrop from "@/components/FileDrop.vue";
import { saveSection, uploadBrandingFile } from "@/features/settings/api";
import { useSettingsForm } from "@/features/settings/composables/useSettingsForm";
import { useAdminSessionStore } from "@/stores/adminSession";
import { useLanguageStore } from "@/stores/language";
import { rasterize, type Picture } from "@/utils/rasterize";
import { NAMED_ZONES, otherZones } from "@/utils/zones";

// Setup's second step: who the invoices are from, saved to Settings › General as its Save would save it, and refused
// by the same rules. The billing email starts as the Admin's own and the time zone as the browser's, each for them to
// change: the first Admin is most likely at the business, and in its zone. The language new customers are written to in
// starts as the one setup is read in, which the browser asked for, and is saved with the rest. The account is made by
// now, so there is no going back to it; it is changed on the profile.
//
// The logo is Settings › Branding's, uploaded as its page uploads one, an SVG drawn as a PNG first, by the Admin just
// signed in, and shown from the page's own copy; Continue saves it to the branding, as its Save would. Until then the
// file is not kept.
const emit = defineEmits<{ done: [] }>();
const session = useAdminSessionStore();
const reading = useLanguageStore();
const { t } = useI18n();
const form = useSettingsForm("general");
const { values } = form;
const ids = {
  name: useId(),
  legal: useId(),
  address: useId(),
  email: useId(),
  phone: useId(),
  zone: useId(),
  currency: useId(),
  currencyHelp: useId(),
  logo: useId(),
  logoError: useId(),
  error: useId(),
};

const text = (name: string) => String(values[name] ?? "");
// A textarea's value is text alone.
const address = computed({ get: () => text("address"), set: (lines: string) => (values.address = lines) });
const zones = computed(() => otherZones([text("time_zone")]));
const currencies = computed(() => form.settings.value.currency?.choices ?? []);

// The logo chosen, and the one the branding has saved, each by the file kept for it (0 for none, BillCycle's).
const logo = ref({ id: 0, url: "" });
const savedLogo = ref(0);
const uploading = ref(false);
const logoError = ref("");

async function chooseLogo(file: File): Promise<void> {
  uploading.value = true;
  logoError.value = "";
  try {
    let picture: Picture;
    try {
      picture = await rasterize(file, "logo");
    } catch (e) {
      logoError.value = e instanceof Error ? e.message : t("files.unreadable");
      return;
    }
    const kept = await uploadBrandingFile("logo", picture.blob, picture.name);
    logo.value = { id: kept.id, url: picture.url };
  } catch (e) {
    logoError.value = errorMessage(e);
  } finally {
    uploading.value = false;
  }
}

const errorFor = (name: string) => (form.refused.setting === name ? form.refused.message : "");
const describedby = (name: string, help = "") =>
  [help, errorFor(name) ? ids.error : ""].filter(Boolean).join(" ") || undefined;

onMounted(async () => {
  await form.load();
  // A logo saved already, as when the person comes back to this step.
  const saved = Number(form.other("branding", "logo")?.value ?? 0);
  if (saved > 0 && form.pictures.value?.logo) {
    logo.value = { id: saved, url: form.pictures.value.logo };
    savedLogo.value = saved;
  }
  const s = form.settings.value;
  if (s.billing_email && !s.billing_email.value && session.me?.email) {
    values.billing_email = session.me.email;
  }
  const here = Intl.DateTimeFormat().resolvedOptions().timeZone;
  if (s.time_zone && !s.time_zone.changed && here) {
    values.time_zone = here;
  }
  if (s.language && !s.language.changed && !s.language.pinned) {
    values.language = reading.language;
  }
});

// Continue saves what changed, and goes on. The business's name is the one answer the step cannot go on without, and a
// save sends only what changed, so the server never hears of a name left empty: it is asked for here.
async function submit(): Promise<void> {
  if (text("business_name").trim() === "") {
    Object.assign(form.refused, { setting: "business_name", message: t("setup.businessNameNeeded") });
    return;
  }
  if (form.dirty.value.length > 0 && !(await form.save())) {
    return;
  }
  if (logo.value.id !== savedLogo.value) {
    try {
      await saveSection("branding", { logo: logo.value.id });
      savedLogo.value = logo.value.id;
    } catch (e) {
      logoError.value = errorMessage(e);
      return;
    }
  }
  emit("done");
}
</script>

<template>
  <form novalidate @submit.prevent="submit">
    <h2 class="h3 mb-1">{{ t("setup.business") }}</h2>
    <p class="small text-body-secondary mb-3">{{ t("setup.businessLead") }}</p>
    <div v-if="form.loadError.value" class="alert alert-danger" role="alert">{{ form.loadError.value }}</div>
    <div v-else-if="form.refused.message && !form.refused.setting" class="alert alert-danger" role="alert">
      {{ form.refused.message }}
    </div>
    <div v-if="form.ready.value" class="row g-3">
      <div class="col-sm-6">
        <label class="form-label" :for="ids.name">
          {{ t("setup.businessName") }} <span class="text-danger" aria-hidden="true">*</span>
        </label>
        <input
          :id="ids.name"
          v-model="values.business_name"
          class="form-control"
          :class="{ 'is-invalid': errorFor('business_name') }"
          autocomplete="organization"
          :aria-describedby="describedby('business_name')"
          required
        />
        <div v-if="errorFor('business_name')" :id="ids.error" class="invalid-feedback">{{ form.refused.message }}</div>
      </div>
      <div class="col-sm-6">
        <label class="form-label" :for="ids.legal">
          {{ t("setup.legalName") }} <span class="fw-normal text-body-secondary">{{ t("setup.optional") }}</span>
        </label>
        <input
          :id="ids.legal"
          v-model="values.legal_name"
          class="form-control"
          :class="{ 'is-invalid': errorFor('legal_name') }"
          :aria-describedby="describedby('legal_name')"
        />
        <div v-if="errorFor('legal_name')" :id="ids.error" class="invalid-feedback">{{ form.refused.message }}</div>
      </div>
      <div class="col-12">
        <label class="form-label" :for="ids.address">{{ t("setup.address") }}</label>
        <textarea
          :id="ids.address"
          v-model="address"
          class="form-control"
          :class="{ 'is-invalid': errorFor('address') }"
          rows="2"
          autocomplete="street-address"
          :aria-describedby="describedby('address')"
        ></textarea>
        <div v-if="errorFor('address')" :id="ids.error" class="invalid-feedback">{{ form.refused.message }}</div>
      </div>
      <div class="col-sm-6">
        <label class="form-label" :for="ids.email">{{ t("setup.billingEmail") }}</label>
        <input
          :id="ids.email"
          v-model="values.billing_email"
          type="email"
          class="form-control"
          :class="{ 'is-invalid': errorFor('billing_email') }"
          autocomplete="email"
          :aria-describedby="describedby('billing_email')"
        />
        <div v-if="errorFor('billing_email')" :id="ids.error" class="invalid-feedback">{{ form.refused.message }}</div>
      </div>
      <div class="col-sm-6">
        <label class="form-label" :for="ids.phone">{{ t("setup.phone") }}</label>
        <input
          :id="ids.phone"
          v-model="values.phone"
          type="tel"
          class="form-control"
          :class="{ 'is-invalid': errorFor('phone') }"
          autocomplete="tel"
          :aria-describedby="describedby('phone')"
        />
        <div v-if="errorFor('phone')" :id="ids.error" class="invalid-feedback">{{ form.refused.message }}</div>
      </div>
      <div class="col-sm-6">
        <label class="form-label" :for="ids.zone">{{ t("setup.timeZone") }}</label>
        <select
          :id="ids.zone"
          v-model="values.time_zone"
          class="form-select"
          :class="{ 'is-invalid': errorFor('time_zone') }"
          :aria-describedby="describedby('time_zone')"
        >
          <option v-for="z in NAMED_ZONES" :key="z.zone" :value="z.zone">
            {{ t("general.zoneNamed", { name: t(`zones.${z.name}`), zone: z.zone }) }}
          </option>
          <optgroup :label="t('general.otherZones')">
            <option v-for="z in zones" :key="z" :value="z">{{ z }}</option>
          </optgroup>
        </select>
        <div v-if="errorFor('time_zone')" :id="ids.error" class="invalid-feedback">{{ form.refused.message }}</div>
      </div>
      <div class="col-sm-6">
        <label class="form-label" :for="ids.currency">{{ t("setup.currency") }}</label>
        <select
          :id="ids.currency"
          v-model="values.currency"
          class="form-select"
          :class="{ 'is-invalid': errorFor('currency') }"
          :aria-describedby="describedby('currency', ids.currencyHelp)"
        >
          <option v-for="code in currencies" :key="code" :value="code">
            {{ t("setup.currencyNamed", { name: t(`currencies.${code}`, 1), code }) }}
          </option>
        </select>
        <div v-if="errorFor('currency')" :id="ids.error" class="invalid-feedback">{{ form.refused.message }}</div>
        <div :id="ids.currencyHelp" class="form-text">{{ t("setup.currencyHelp") }}</div>
      </div>
      <div class="col-12">
        <div :id="ids.logo" class="form-label">
          {{ t("setup.logo") }} <span class="fw-normal text-body-secondary">{{ t("setup.optional") }}</span>
        </div>
        <div v-if="logo.url" class="border rounded-3 p-3 bg-body text-body mb-2" data-bs-theme="light">
          <img :src="logo.url" class="bc-brand-logo" :alt="t('setup.logoAlt')" />
        </div>
        <FileDrop
          accept="image/png,image/svg+xml,.png,.svg"
          :busy="uploading"
          :labelledby="ids.logo"
          :describedby="logoError ? ids.logoError : undefined"
          @choose="chooseLogo"
        >
          <template #default="{ open }">
            <i class="bi bi-upload fs-4" aria-hidden="true"></i>
            <span>
              {{ t("files.drop", { what: t("setup.yourLogo") }) }}
              <button type="button" class="btn btn-link p-0 align-baseline" @click="open">
                {{ t("files.choose") }}</button>.
              <span class="d-block">{{ t("setup.logoHint") }}</span>
            </span>
          </template>
        </FileDrop>
        <div v-if="logoError" :id="ids.logoError" class="invalid-feedback d-block">{{ logoError }}</div>
      </div>
    </div>
    <div class="d-flex flex-wrap align-items-center gap-2 mt-4 pt-3 border-top">
      <span class="ms-auto d-flex flex-wrap gap-2">
        <button type="submit" class="btn btn-primary" :disabled="!form.ready.value || form.busy.value">
          {{ t("setup.next") }}
        </button>
      </span>
    </div>
  </form>
</template>
