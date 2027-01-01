<!-- SPDX-License-Identifier: Apache-2.0 -->
<script setup lang="ts">
import { computed, ref, useId, watch } from "vue";
import { useI18n } from "vue-i18n";

import { ApiError, errorMessage } from "@/api/http";
import SettingsSection from "@/components/SettingsSection.vue";
import { testBounces, type BouncesTest, type Changes, type Value } from "@/features/settings/api";
import SecretField from "@/features/settings/components/SecretField.vue";
import SettingRow from "@/features/settings/components/SettingRow.vue";
import { problemSaid, useMailServer, type Row } from "@/features/settings/composables/useMailServer";
import type { SettingsForm } from "@/features/settings/composables/useSettingsForm";
import { readUnits } from "@/utils/numbers";
import { sentences } from "@/utils/lists";

// Bounced email, on Settings › Sending mail: where other mail servers write when they cannot deliver an email they
// took, and the mailbox those notices come to, which BillCycle reads so that an email that came back is marked failed,
// as one the mail server refused is. While it is not read the section is two rows, the address and the switch; while
// it is, the mailbox's follow.
//
// The address is one the mail server takes or refuses mail by, so the page's own test is of it too, and what that
// refused in it is the page's to say (addressError). The mailbox is tried here, as it is typed and before anything is
// saved: a change to it is saved only once a try of it has got in, which the page's Save waits for (blocked), so that a
// typo cannot leave every bounce unread until somebody notices.
const props = defineProps<{
  form: SettingsForm;
  // The address email is from, as typed or else as it stands, which bounces go to unless another is typed.
  from: string;
  addressError: string;
}>();
const blocked = defineModel<boolean>("blocked", { default: false });
const { t, locale } = useI18n();
const { values, settings, refused } = props.form;
const ids = { read: useId() };
const MAILBOX = ["imap_host", "imap_port", "imap_security", "imap_username", "imap_password", "imap_folder"];

const text = (name: string): string => String(values[name] ?? "").trim();
const choicesOf = (name: string): string[] => settings.value[name]?.choices ?? [];
const security = (choice: string): string => t(`mail.bounces.securities.${choice}`);
const on = computed({
  get: () => values.bounces === true,
  set: (v: boolean) => (values.bounces = v),
});
// The mailbox's port: a whole number, or else what was typed, for the server to refuse in words.
const port = computed({
  get: () => text("imap_port"),
  set: (typed: string) => (values.imap_port = readUnits(typed, 0, locale.value) ?? typed),
});
const addressHelp = computed(() => {
  const at = props.from.lastIndexOf("@");
  return at < 0
    ? t("mail.bounces.addressHelpNoFrom")
    : t("mail.bounces.addressHelp", { domain: props.from.slice(at + 1).toLowerCase() });
});

// ---- Try the mailbox
// The last try: what was typed, and what came of it, an answer or a refusal of what was typed. What it says stands
// while what it tried is what is typed.
const typed = computed(() => JSON.stringify(MAILBOX.map((n) => values[n] ?? null)));
interface Tried {
  typed: string;
  host: string;
  result: BouncesTest | null;
  refused: { setting: string; message: string };
}
const tried = ref<Tried | null>(null);
const trying = ref(false);
const answer = computed(() => (tried.value?.typed === typed.value ? tried.value : null));

// sent are the mailbox's settings that are changed and not saved, its password null while the saved one is kept: what
// is typed elsewhere on the page is none of the mailbox's.
function sent(): Changes {
  return Object.fromEntries(Object.entries(props.form.changes.value).filter(([n]) => MAILBOX.includes(n)));
}
async function tryIt(): Promise<void> {
  if (trying.value) {
    return;
  }
  const at = { typed: typed.value, host: text("imap_host") };
  trying.value = true;
  try {
    tried.value = { ...at, result: await testBounces(sent()), refused: { setting: "", message: "" } };
  } catch (e) {
    const setting = e instanceof ApiError && typeof e.details.setting === "string" ? e.details.setting : "";
    tried.value = { ...at, result: null, refused: { setting, message: errorMessage(e) } };
  } finally {
    trying.value = false;
  }
}
watch(
  () =>
    on.value && ["bounces", ...MAILBOX].some((n) => props.form.isDirty(n)) && answer.value?.result?.signed_in !== true,
  (b) => (blocked.value = b),
  { immediate: true },
);

const took = (ms: number): string => {
  const s = Math.round(ms / 100) / 10;
  return t(
    "mail.seconds",
    { s: new Intl.NumberFormat(locale.value, { maximumFractionDigits: 1 }).format(s) },
    s === 1 ? 1 : 2,
  );
};
const failure = computed(() => {
  const r = answer.value?.result;
  return r && !r.signed_in ? { ...problemSaid(r.problem), hint: hint(r.setting) } : null;
});
function hint(setting: string): string {
  switch (setting) {
    case "imap_host":
      return t("mail.test.hints.smtp_host");
    case "imap_security":
      return t("mail.test.hints.smtp_security");
    case "imap_password":
      return t("mail.test.hints.smtp_password");
    case "imap_folder":
      return t("mail.bounces.folderHint");
    default:
      return "";
  }
}
// A refusal of what was typed that names none of the mailbox's rows is said under the button.
const unplaced = computed(() => {
  const r = answer.value?.refused;
  return r?.message && !MAILBOX.includes(r.setting) ? r.message : "";
});

// errorFor is what to say under a setting: what the server refused in it at the last save or in the last try, or that
// the last try failed at it.
function errorFor(name: string): string {
  if (refused.setting === name) {
    return refused.message;
  }
  const a = answer.value;
  if (a?.refused.setting === name) {
    return a.refused.message;
  }
  if (a?.result && !a.result.signed_in && a.result.setting === name) {
    switch (name) {
      case "imap_host":
        return t("mail.test.unreachable");
      case "imap_security":
        return t("mail.test.security");
      case "imap_folder":
        return t("mail.bounces.noFolder");
      default:
        return t("mail.test.refused");
    }
  }
  return "";
}

const {
  row: serverRow,
  reset: resetServer,
  ...mailbox
} = useMailServer(props.form, { host: "imap_host", port: "imap_port", password: "imap_password" }, errorFor);
const { password, passwordSource, cleared } = mailbox;

// said is a value in words, as the source line says it: "Default: the from address", "· was off".
function said(name: string, value: Value | null | undefined): string {
  switch (name) {
    case "bounces":
      return t(value === true ? "mail.bounces.on" : "mail.bounces.off");
    case "bounce_address":
      return String(value ?? "").trim() || t("mail.bounces.addressDefault");
    case "imap_security":
      return security(String(value));
    default:
      return String(value ?? "").trim() || t("mail.none");
  }
}
function row(name: string): Row {
  const s = settings.value[name];
  return {
    setting: s ?? null,
    dirty: props.form.isDirty(name),
    was: said(name, s?.value),
    byDefault: said(name, s?.default),
    error: name === "bounce_address" ? props.addressError : errorFor(name),
  };
}
</script>

<template>
  <SettingsSection :title="t('mail.bounces.title')" :sub="t('mail.bounces.sub')">
    <div v-if="cleared" class="bc-set-pad pt-3">
      <div class="alert alert-warning d-flex gap-2 align-items-start mb-0" role="status">
        <i class="bi bi-exclamation-triangle-fill flex-none mt-1" aria-hidden="true"></i>
        <div class="flex-grow-1 min-w-0">{{ t("mail.cleared") }}</div>
      </div>
    </div>
    <SettingRow
      v-slot="c"
      v-bind="row('bounce_address')"
      :title="t('mail.bounces.address')"
      :help="addressHelp"
      resettable
      @reset="props.form.reset('bounce_address')"
    >
      <input
        v-model="values.bounce_address"
        type="email"
        class="form-control"
        :class="{ 'is-invalid': c.invalid }"
        :placeholder="from"
        :aria-labelledby="c.labelledby"
        :aria-describedby="c.describedby"
        autocomplete="off"
      />
    </SettingRow>
    <SettingRow
      v-slot="c"
      v-bind="row('bounces')"
      :title="t('mail.bounces.read')"
      :help="t('mail.bounces.readHelp')"
      @reset="props.form.reset('bounces')"
    >
      <div class="form-check form-switch">
        <input
          :id="ids.read"
          v-model="on"
          class="form-check-input"
          type="checkbox"
          role="switch"
          :aria-describedby="c.describedby"
        />
        <label class="form-check-label" :for="ids.read">{{ t("mail.bounces.readSwitch") }}</label>
      </div>
    </SettingRow>
    <template v-if="on">
      <SettingRow
        v-slot="c"
        v-bind="serverRow"
        :title="t('mail.bounces.server')"
        :help="t('mail.bounces.serverHelp')"
        :recent="settings.imap_host?.recent"
        resettable
        @reset="resetServer"
      >
        <div class="row g-2">
          <div class="col-8">
            <input
              v-model="values.imap_host"
              class="form-control"
              :class="{ 'is-invalid': !!errorFor('imap_host') }"
              :placeholder="t('mail.bounces.serverPlaceholder')"
              :aria-label="t('mail.bounces.server')"
              :aria-describedby="c.describedby"
              autocomplete="off"
              autocapitalize="none"
              spellcheck="false"
            />
          </div>
          <div class="col-4">
            <input
              v-model="port"
              class="form-control text-end"
              :class="{ 'is-invalid': !!errorFor('imap_port') }"
              inputmode="numeric"
              :aria-label="t('mail.bounces.port')"
              :aria-describedby="c.describedby"
              autocomplete="off"
            />
          </div>
        </div>
      </SettingRow>
      <SettingRow
        v-slot="c"
        v-bind="row('imap_security')"
        :title="t('mail.security')"
        @reset="props.form.reset('imap_security')"
      >
        <div class="bc-mail-choice">
          <select
            v-model="values.imap_security"
            class="form-select"
            :class="{ 'is-invalid': c.invalid }"
            :aria-label="t('mail.bounces.security')"
            :aria-describedby="c.describedby"
          >
            <option v-for="s in choicesOf('imap_security')" :key="s" :value="s">{{ security(s) }}</option>
          </select>
        </div>
      </SettingRow>
      <SettingRow
        v-slot="c"
        v-bind="row('imap_username')"
        :title="t('mail.username')"
        resettable
        @reset="props.form.reset('imap_username')"
      >
        <input
          v-model="values.imap_username"
          class="form-control"
          :class="{ 'is-invalid': c.invalid }"
          :aria-label="t('mail.bounces.username')"
          :aria-describedby="c.describedby"
          autocomplete="off"
          autocapitalize="none"
          spellcheck="false"
        />
      </SettingRow>
      <SettingRow
        v-bind="row('imap_password')"
        :title="t('mail.password')"
        :help="t('mail.bounces.passwordHelp')"
        :recent="settings.imap_password?.recent"
      >
        <template #default="c">
          <SecretField
            v-model="password"
            :set="!!settings.imap_password?.set"
            :placeholder="t('mail.bounces.password')"
            :invalid="c.invalid"
            :labelledby="c.labelledby"
            :describedby="c.describedby"
          />
        </template>
        <template v-if="passwordSource && !settings.imap_password?.pinned" #source>
          <span v-if="passwordSource.notSaved" class="text-primary fw-semibold">{{
            t("settings.source.notSaved")
          }}</span>
          <span>{{ passwordSource.text }}</span>
        </template>
      </SettingRow>
      <SettingRow
        v-slot="c"
        v-bind="row('imap_folder')"
        :title="t('mail.bounces.folder')"
        :help="t('mail.bounces.folderHelp')"
        @reset="props.form.reset('imap_folder')"
      >
        <input
          v-model="values.imap_folder"
          class="form-control"
          :class="{ 'is-invalid': c.invalid }"
          :aria-labelledby="c.labelledby"
          :aria-describedby="c.describedby"
          autocomplete="off"
          autocapitalize="none"
          spellcheck="false"
        />
      </SettingRow>
      <div class="bc-set-pad py-3 border-top" data-test="mailbox-try">
        <div class="d-flex flex-wrap align-items-center gap-2">
          <button
            type="button"
            class="btn d-inline-flex align-items-center gap-2"
            :class="text('imap_host') ? 'btn-outline-primary' : 'btn-outline-secondary'"
            :disabled="trying"
            @click="tryIt"
          >
            <span v-if="trying" class="spinner-border spinner-border-sm" aria-hidden="true"></span>
            <i v-else class="bi bi-inbox" aria-hidden="true"></i>{{ t("mail.bounces.try") }}
          </button>
          <span class="small text-body-secondary">{{ t("mail.bounces.about") }}</span>
        </div>
        <div
          v-if="answer?.result?.signed_in"
          class="alert alert-success d-flex gap-2 align-items-start mt-3 mb-0"
          role="status"
        >
          <i class="bi bi-check-circle-fill flex-none mt-1" aria-hidden="true"></i>
          <div class="flex-grow-1 min-w-0">
            <b>{{ t("mail.bounces.signedIn") }}</b>
            {{
              t(
                "mail.bounces.signedInMore",
                { host: answer.host, took: took(answer.result.took_ms), folder: answer.result.folder },
                answer.result.messages,
              )
            }}
          </div>
        </div>
        <div v-else-if="failure" class="alert alert-danger d-flex gap-2 align-items-start mt-3 mb-0" role="alert">
          <i class="bi bi-exclamation-octagon-fill flex-none mt-1" aria-hidden="true"></i>
          <div class="flex-grow-1 min-w-0">
            <b>{{ failure.lead }}</b>
            {{ sentences([failure.rest, failure.hint, t("mail.test.nothingSaved")]) }}
          </div>
        </div>
        <div v-else-if="unplaced" class="alert alert-danger mt-3 mb-0" role="alert">{{ unplaced }}</div>
      </div>
    </template>
  </SettingsSection>
</template>
