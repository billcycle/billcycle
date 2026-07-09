<!-- SPDX-License-Identifier: Apache-2.0 -->
<script setup lang="ts">
import { computed, onMounted, reactive } from "vue";
import { I18nT, useI18n } from "vue-i18n";

import { errorMessage } from "@/api/http";
import BaseChip from "@/components/BaseChip.vue";
import BaseLogo from "@/components/BaseLogo.vue";
import FileDrop from "@/components/FileDrop.vue";
import SettingsSection from "@/components/SettingsSection.vue";
import { uploadBrandingFile, type Value } from "@/features/settings/api";
import SaveBar from "@/features/settings/components/SaveBar.vue";
import SettingRow from "@/features/settings/components/SettingRow.vue";
import SettingsPage from "@/features/settings/components/SettingsPage.vue";
import { useSettingsForm } from "@/features/settings/composables/useSettingsForm";
import { useAdminSessionStore } from "@/stores/adminSession";
import { useToastsStore } from "@/stores/toasts";
import {
  DARK_SURFACE,
  INK,
  LEAST,
  SIGNAL_BLUE,
  SURFACE,
  partners,
  passing,
  ratio,
  ratioText,
  valid,
} from "@/utils/contrast";
import { money } from "@/utils/money";
import { rasterize, type Picture, type PictureFor } from "@/utils/rasterize";

// Settings › Branding: how the business looks to its customers. Its logo for light grounds, a light version of it for
// the portal in dark mode, and its icon are pictures uploaded here, which a setting names by the file kept for it (0 for
// BillCycle's); the accent colour is what customers press and follow in the portal, on emailed links and in emails.
// Admin keeps BillCycle's colours. Admins and Billing change it; the other roles see it.
//
// A picture chosen is uploaded at once, an SVG drawn as a PNG first (utils/rasterize), and shown from the page's own copy
// until it is saved: the server serves a picture only once a saved setting keeps it.
//
// The contrast check works out, as the colour is typed, how far it stands from light and dark pages (utils/contrast,
// the server's sums), and shows a button and a link in it on each. A colour too faint for white to be read on it holds
// Save, and the shade nearest it that passes is offered; on dark pages a lighter shade is used where it is needed, so
// that check never holds Save.
const { t, locale } = useI18n();
const session = useAdminSessionStore();
const toasts = useToastsStore();
const form = useSettingsForm("branding");
const { values, settings, refused } = form;
onMounted(() => void form.load());

const canChange = computed(() => session.can("settings.billing"));

// What the chooser offers for a picture; anything else the server refuses in words of its own.
const ACCEPT = "image/png,image/svg+xml,.png,.svg";
const PICTURES: PictureFor[] = ["logo", "logo_dark", "icon"];
const THEMES = ["light", "dark"] as const;

// The pictures uploaded here and not saved yet, by file, as the page shows them; whether each picture is on its way, and
// why one could not be uploaded.
const fresh = reactive(new Map<number, string>());
const uploading = reactive<Record<PictureFor, boolean>>({ logo: false, logo_dark: false, icon: false });
const failed = reactive<Record<PictureFor, string>>({ logo: "", logo_dark: "", icon: "" });

const fileOf = (name: PictureFor): number => {
  const v = values[name];
  return typeof v === "number" ? v : 0;
};
// shown is where the picture the form names is shown from: the page's copy of one just uploaded, or where the server
// serves the one saved; "" for BillCycle's, or none.
function shown(name: PictureFor): string {
  const id = fileOf(name);
  if (id <= 0) {
    return "";
  }
  const own = fresh.get(id);
  if (own) {
    return own;
  }
  return settings.value[name]?.value === id ? (form.pictures.value?.[name] ?? "") : "";
}
const ownLogo = computed(() => shown("logo") !== "");

// choose uploads a picture chosen, and names it in the form, as a change to save.
async function choose(name: PictureFor, file: File): Promise<void> {
  uploading[name] = true;
  failed[name] = "";
  try {
    let picture: Picture;
    try {
      picture = await rasterize(file, name);
    } catch (e) {
      failed[name] = e instanceof Error ? e.message : t("files.unreadable");
      return;
    }
    const kept = await uploadBrandingFile(name, picture.blob, picture.name);
    fresh.set(kept.id, picture.url);
    values[name] = kept.id;
  } catch (e) {
    failed[name] = errorMessage(e);
  } finally {
    uploading[name] = false;
  }
}

// The accent as typed, as the server keeps it: without the spaces at its ends, in capitals.
const accent = computed(() => (typeof values.accent === "string" ? values.accent.trim().toUpperCase() : ""));
const readable = computed(() => valid(accent.value));
// The colours the previews draw in: the accent typed, or while it cannot be read the one saved.
const shades = computed(() => {
  const saved = String(settings.value.accent?.value ?? "");
  return partners(readable.value ? accent.value : valid(saved) ? saved : SIGNAL_BLUE);
});
const onLight = computed(() => ratio(accent.value, SURFACE));
const onDark = computed(() => ratio(shades.value.dark, DARK_SURFACE));
const faint = computed(() => readable.value && onLight.value < LEAST);
const nearest = computed(() => passing(accent.value, SURFACE, INK).hex);
// A button and a link in the accent, on each ground, as the portal draws them.
function look(theme: "light" | "dark") {
  const a = shades.value;
  const [ground, on] = theme === "light" ? [a.light, a.on_light] : [a.dark, a.on_dark];
  return {
    button: {
      "--bs-btn-bg": ground,
      "--bs-btn-border-color": ground,
      "--bs-btn-color": on,
      "--bs-btn-hover-bg": ground,
      "--bs-btn-hover-border-color": ground,
      "--bs-btn-hover-color": on,
    },
    link: { color: ground },
  };
}
// The previews' amount, in the business's currency.
const amount = computed(() => money(233730, String(form.other("general", "currency")?.value || "USD"), locale.value));
// tidy writes the accent as the server keeps it, once the person leaves the field.
function tidy(): void {
  if (typeof values.accent === "string") {
    values.accent = accent.value;
  }
}

// said is a value in words, as the source line says it: "Default: BillCycle's logo", "· was your logo". A picture
// setting that names no upload is BillCycle's picture, or for the light version none.
const NO_UPLOAD: Record<string, string> = {
  logo: "branding.said.billcycleLogo",
  logo_dark: "branding.said.none",
  icon: "branding.said.billcycleIcon",
};
function said(name: string, value: Value | null | undefined): string {
  if (name === "accent") {
    const hex = String(value ?? "").toUpperCase();
    return hex === SIGNAL_BLUE ? t("branding.said.signalBlue", { hex }) : hex;
  }
  if (typeof value === "number" && value > 0) {
    return t(`branding.said.${name}`);
  }
  return t(NO_UPLOAD[name] ?? "branding.said.none");
}

// row is what a row shows of its setting: where its value came from, whether it is changed and not saved, and what the
// server, or the upload, refused in it.
function row(name: string) {
  const s = settings.value[name];
  return {
    setting: s ?? null,
    dirty: form.isDirty(name),
    was: said(name, s?.value),
    byDefault: said(name, s?.default),
    error: (refused.setting === name ? refused.message : "") || failed[name as PictureFor] || "",
  };
}

const business = computed(() => String(form.other("general", "business_name")?.value ?? ""));
const email = computed(() => String(form.other("general", "billing_email")?.value ?? ""));

// Save waits for a colour that can be read, and that passes on light pages.
const blocked = computed(() => {
  if (!readable.value) {
    return t("branding.unreadableWhy");
  }
  return faint.value ? t("branding.faintWhy") : "";
});
// A refusal the server named no row for is said above the bar.
const ROWS = [...PICTURES, "accent"];
const unplaced = computed(() => (refused.message && !ROWS.includes(refused.setting) ? refused.message : ""));

function discard(): void {
  form.discard();
  Object.assign(failed, { logo: "", logo_dark: "", icon: "" });
}
async function save(): Promise<void> {
  if (!canChange.value || form.busy.value || form.dirty.value.length === 0 || blocked.value) {
    return;
  }
  if (await form.save()) {
    toasts.success(t("settings.save.saved"));
  }
}
</script>

<template>
  <SettingsPage
    :title="t('settings.branding')"
    :sub="business ? t('branding.sub', { name: business }) : ''"
    :health="form.health.value"
  >
    <div v-if="form.loadError.value" class="alert alert-danger" role="alert">{{ form.loadError.value }}</div>
    <form v-if="form.ready.value" novalidate @submit.prevent="save">
      <fieldset :disabled="!canChange">
        <SettingsSection :title="t('branding.logoSection')" :sub="t('branding.logoAbout')">
          <SettingRow
            v-slot="c"
            v-bind="row('logo')"
            :title="t('branding.logo')"
            :help="t('branding.logoHelp')"
            @reset="form.reset('logo')"
          >
            <template v-if="ownLogo">
              <div class="border rounded-3 p-3 bg-body text-body mb-2" data-bs-theme="light">
                <img :src="shown('logo')" class="bc-brand-logo" :alt="t('branding.alt.logo')" />
              </div>
              <div class="d-flex flex-wrap gap-2">
                <FileDrop
                  :accept="ACCEPT"
                  :button="t('branding.replace')"
                  :busy="uploading.logo"
                  :disabled="!canChange"
                  :labelledby="c.labelledby"
                  :describedby="c.describedby"
                  @choose="choose('logo', $event)"
                />
                <button type="button" class="btn btn-link btn-sm" @click="values.logo = 0">
                  {{ t("branding.useBillCycle") }}
                </button>
              </div>
            </template>
            <template v-else>
              <div class="d-flex align-items-center gap-3 mb-2">
                <BaseLogo variant="small" />
                <span class="small text-body-secondary">{{ t("branding.logoNow") }}</span>
              </div>
              <FileDrop
                :accept="ACCEPT"
                :what="t('branding.yourLogo')"
                :hint="t('branding.hint')"
                :busy="uploading.logo"
                :disabled="!canChange"
                :labelledby="c.labelledby"
                :describedby="c.describedby"
                @choose="choose('logo', $event)"
              />
            </template>
          </SettingRow>
          <SettingRow
            v-slot="c"
            v-bind="row('logo_dark')"
            :title="t('branding.logoDark')"
            :help="t('branding.logoDarkHelp')"
            @reset="form.reset('logo_dark')"
          >
            <template v-if="shown('logo_dark')">
              <div class="border rounded-3 p-3 bg-body text-body mb-2" data-bs-theme="dark">
                <img :src="shown('logo_dark')" class="bc-brand-logo" :alt="t('branding.alt.logo_dark')" />
              </div>
              <div class="d-flex flex-wrap gap-2">
                <FileDrop
                  :accept="ACCEPT"
                  :button="t('branding.replace')"
                  :busy="uploading.logo_dark"
                  :disabled="!canChange"
                  :labelledby="c.labelledby"
                  :describedby="c.describedby"
                  @choose="choose('logo_dark', $event)"
                />
              </div>
            </template>
            <FileDrop
              v-else
              :accept="ACCEPT"
              :what="t('branding.aLightVersion')"
              :hint="t('branding.hint')"
              :busy="uploading.logo_dark"
              :disabled="!canChange"
              :labelledby="c.labelledby"
              :describedby="c.describedby"
              @choose="choose('logo_dark', $event)"
            />
          </SettingRow>
          <SettingRow
            v-slot="c"
            v-bind="row('icon')"
            :title="t('branding.icon')"
            :help="t('branding.iconHelp')"
            @reset="form.reset('icon')"
          >
            <div class="d-flex align-items-center gap-3">
              <img v-if="shown('icon')" :src="shown('icon')" class="bc-brand-icon" :alt="t('branding.alt.icon')" />
              <BaseLogo v-else variant="icon" />
              <FileDrop
                :accept="ACCEPT"
                :button="shown('icon') ? t('branding.replace') : t('branding.addIcon')"
                :icon="shown('icon') ? '' : 'upload'"
                :busy="uploading.icon"
                :disabled="!canChange"
                :labelledby="c.labelledby"
                :describedby="c.describedby"
                @choose="choose('icon', $event)"
              />
            </div>
          </SettingRow>
        </SettingsSection>

        <SettingsSection :title="t('branding.colour')" :sub="t('branding.colourAbout')">
          <SettingRow
            v-slot="c"
            v-bind="row('accent')"
            :title="t('branding.accent')"
            :help="accent === SIGNAL_BLUE ? t('branding.accentSignal') : t('branding.accentTyped')"
            @reset="form.reset('accent')"
          >
            <div class="input-group" :class="{ 'has-validation': c.invalid }">
              <span class="input-group-text">
                <span class="bc-swatch sm" :style="{ '--c': readable ? accent : 'transparent' }"></span>
              </span>
              <input
                v-model="values.accent"
                class="form-control font-monospace"
                :class="{ 'is-invalid': c.invalid || faint || !readable }"
                :aria-labelledby="c.labelledby"
                :aria-describedby="c.describedby"
                autocomplete="off"
                autocapitalize="characters"
                spellcheck="false"
                @change="tidy"
              />
            </div>
          </SettingRow>
          <SettingRow :title="t('branding.contrast')" :help="t('branding.contrastHelp')">
            <template #default>
              <ul v-if="readable" class="list-unstyled mb-3 d-grid gap-2 small" data-test="contrast">
                <li class="d-flex flex-wrap align-items-center justify-content-between gap-2">
                  <span>{{ t("branding.onLight", { hex: accent }) }}</span>
                  <span class="d-inline-flex align-items-center gap-2">
                    <b class="bc-num">{{ ratioText(onLight) }}</b>
                    <BaseChip v-if="!faint" tone="success" icon="check-lg">{{ t("branding.passes") }}</BaseChip>
                    <BaseChip v-else tone="danger" icon="x-lg">{{ t("branding.tooFaint") }}</BaseChip>
                  </span>
                </li>
                <li class="d-flex flex-wrap align-items-center justify-content-between gap-2">
                  <span>{{
                    shades.dark === accent
                      ? t("branding.onDark", { hex: shades.dark })
                      : t("branding.onDarkLighter", { hex: shades.dark })
                  }}</span>
                  <span class="d-inline-flex align-items-center gap-2">
                    <b class="bc-num">{{ ratioText(onDark) }}</b>
                    <BaseChip v-if="onDark >= LEAST" tone="success" icon="check-lg">{{
                      t("branding.passes")
                    }}</BaseChip>
                    <BaseChip v-else tone="danger" icon="x-lg">{{ t("branding.tooFaint") }}</BaseChip>
                  </span>
                </li>
              </ul>
              <p v-else class="small mb-3" data-test="contrast">{{ t("branding.unreadable") }}</p>
              <!-- The previews are pictures of the portal: nothing in them is pressed or followed. -->
              <div class="row g-2" inert>
                <div v-for="theme in THEMES" :key="theme" class="col-sm-6">
                  <div class="border rounded-3 p-3 bg-body text-body h-100" :data-bs-theme="theme">
                    <div class="small text-body-secondary mb-2">
                      {{ theme === "light" ? t("branding.lightPages") : t("branding.darkPages") }}
                    </div>
                    <div class="d-flex flex-wrap align-items-center gap-3">
                      <button type="button" class="btn btn-primary btn-sm" :style="look(theme).button">
                        {{ t("branding.pay", { amount }) }}
                      </button>
                      <a href="#" :style="look(theme).link">{{ t("branding.seeInvoices") }}</a>
                    </div>
                  </div>
                </div>
              </div>
            </template>
            <template #source>
              <span>{{ t("branding.workedOut") }}</span>
            </template>
          </SettingRow>
          <div v-if="faint" class="bc-set-pad pb-3">
            <div class="alert alert-danger d-flex gap-2 align-items-start bc-alert-acts mb-0" role="alert">
              <i class="bi bi-exclamation-octagon-fill flex-none mt-1" aria-hidden="true"></i>
              <div class="flex-grow-1 min-w-0">
                <b>{{ t("branding.faint") }}</b>
                {{ " " }}
                <I18nT keypath="branding.faintMore" scope="global">
                  <template #hex>{{ accent }}</template>
                  <template #ratio>{{ ratioText(onLight) }}</template>
                  <template #shade>
                    <span class="d-inline-flex align-items-center gap-1 align-middle">
                      <span class="bc-swatch xs" :style="{ '--c': nearest }"></span>
                      <b class="font-monospace">{{ nearest }}</b>
                    </span>
                  </template>
                  <template #passing>{{ ratioText(ratio(nearest, SURFACE)) }}</template>
                </I18nT>
              </div>
              <div class="flex-none d-flex flex-wrap gap-2 bc-alert-act">
                <button type="button" class="btn btn-outline-secondary btn-sm" @click="values.accent = nearest">
                  {{ t("branding.use", { hex: nearest }) }}
                </button>
              </div>
            </div>
          </div>
        </SettingsSection>

        <SettingsSection :title="t('branding.powered')">
          <SettingRow :title="t('branding.foot')" :help="ownLogo ? t('branding.footOwn') : t('branding.footDefault')">
            <template #default>
              <div
                class="border rounded-3 px-3 py-2 d-flex flex-wrap align-items-center justify-content-between gap-2 small text-body-secondary"
              >
                <span>{{ t("branding.footBusiness", { name: business, email }) }}</span>
                <BaseLogo v-if="ownLogo" variant="powered-by" :title="t('branding.powered')" />
                <span v-else>{{ t("branding.notShown") }}</span>
              </div>
            </template>
            <template #source>
              <span>{{ t("branding.always") }}</span>
            </template>
          </SettingRow>
          <div v-if="unplaced" class="bc-set-pad py-3 border-top">
            <div class="alert alert-danger mb-0" role="alert">{{ unplaced }}</div>
          </div>
          <SaveBar
            :count="form.dirty.value.length"
            :blocked="blocked"
            :busy="form.busy.value"
            :read-only="!canChange"
            @discard="discard"
          />
        </SettingsSection>
      </fieldset>
    </form>
  </SettingsPage>
</template>
