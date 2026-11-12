<!-- SPDX-License-Identifier: Apache-2.0 -->
<script setup lang="ts">
import { computed, onMounted, ref, useId } from "vue";
import { useI18n } from "vue-i18n";
import { RouterLink } from "vue-router";

import { ApiError, errorMessage } from "@/api/http";
import SettingsSection from "@/components/SettingsSection.vue";
import { useLoad } from "@/composables/useLoad";
import { usePageToasts } from "@/composables/usePageToasts";
import { getEmails } from "@/features/emails/api";
import { testMail, type MailTest, type Value } from "@/features/settings/api";
import DomainCheck from "@/features/settings/components/DomainCheck.vue";
import SaveBar from "@/features/settings/components/SaveBar.vue";
import SecretField from "@/features/settings/components/SecretField.vue";
import SettingRow from "@/features/settings/components/SettingRow.vue";
import SettingsPage from "@/features/settings/components/SettingsPage.vue";
import { useSettingsForm } from "@/features/settings/composables/useSettingsForm";
import { useAdminSessionStore } from "@/stores/adminSession";
import { shortDay } from "@/utils/dates";
import { duration, seconds } from "@/utils/durations";
import { startSentence } from "@/utils/words";

// Settings › Sending mail: who BillCycle's email is from, the server it goes through, and how long an email the server
// will not take is tried again. Admins change it (settings.providers): where mail goes decides where a password reset
// link goes. The other roles see it.
//
// Send a test sends one through the server as typed, before anything is saved, and says what the server answered. A
// change to anything the server takes or refuses mail by is saved only once a test of it has gone through, so a typo in
// the server or the password cannot stop every email until somebody notices. The server and the password ask for the
// person's password again (recent) when saved; the server's own test does not, as it goes only where a save could send.
//
// Your domain, under Delivery, is whether the domain email is from lets the server send for it (SPF, DKIM and DMARC),
// as the server last checked it as saved (DomainCheck). The selector DKIM signs with, which the check looks for DKIM's
// key under, is typed in its row and saved with the rest of the page.
const { t, locale } = useI18n();
const session = useAdminSessionStore();
const toasts = usePageToasts();
const form = useSettingsForm("mail");
const { values, settings, refused } = form;
const outbox = useLoad(() => getEmails({ limit: 1 }));
const canCount = computed(() => session.can("records.read"));
onMounted(() => {
  void form.load();
  if (canCount.value) {
    void outbox.load();
  }
});

const canChange = computed(() => session.can("settings.providers"));

// text is a setting's value in the form as text, for a control that takes text.
const text = (name: string): string => {
  const v = values[name];
  return typeof v === "string" ? v : "";
};
const choicesOf = (name: string): string[] => settings.value[name]?.choices ?? [];
const businessName = computed(() => String(form.other("general", "business_name")?.value ?? ""));
const billingEmail = computed(() => String(form.other("general", "billing_email")?.value ?? ""));

// Lengths of time in words: the seconds to wait, as the person types them, and how long to keep trying.
const number = (n: number): string => new Intl.NumberFormat(locale.value, { maximumFractionDigits: 1 }).format(n);
const secondsSaid = (n: number): string => t("mail.seconds", { s: number(n) }, n === 1 ? 1 : 2);
function keptFor(value: string): string {
  const s = seconds(value);
  if (Number.isNaN(s)) {
    return value;
  }
  const hours = s / 3600;
  return hours > 24 && hours % 24 === 0 ? t("mail.days", hours / 24) : t("mail.hours", hours);
}
const security = (choice: string): string => t(`mail.securities.${choice}`);

// said is a value in words, as the source line says it: "Default: the business name", "· was nobody".
function said(name: string, value: Value | null | undefined): string {
  const v = typeof value === "string" ? value.trim() : String(value ?? "");
  switch (name) {
    case "from_name":
      return v || t("mail.fromNameDefault");
    case "from_address":
      return v || t("mail.fromAddressDefault");
    case "reply_to":
      return v || t("mail.replyToDefault");
    case "copy_to":
      return v || t("mail.nobodyDefault");
    case "smtp_username":
      return v || t("mail.none");
    case "smtp_security":
      return security(v);
    case "smtp_timeout":
      return Number.isNaN(seconds(v)) ? v : secondsSaid(seconds(v));
    case "keep_trying":
      return keptFor(v);
    case "dkim_selector":
      return v || t("mail.none");
    default:
      return v;
  }
}

// The seconds to wait, typed as a whole number and kept as the API writes a duration ("15s", "1m30s"). Anything else
// typed is kept as it is, for the server to refuse in words.
const timeout = computed({
  get: () => {
    const v = text("smtp_timeout");
    return Number.isNaN(seconds(v)) ? v : String(seconds(v));
  },
  set: (typed: string) => {
    values.smtp_timeout = /^\d+$/.test(typed.trim()) ? duration(Number(typed.trim())) : typed;
  },
});

// The password: null while the one sealed is kept, text while it is replaced.
const password = computed({
  get: () => (typeof values.smtp_password === "string" ? values.smtp_password : null),
  set: (typed: string | null) => (values.smtp_password = typed),
});

// ---- Send a test
// The settings a mail server takes or refuses mail by. A test is of these as typed, and a change to any of them is
// saved once a test of it has gone through.
const TRIED = [
  "smtp_host",
  "smtp_port",
  "smtp_security",
  "smtp_username",
  "smtp_password",
  "smtp_timeout",
  "from_address",
];
const typed = computed(() => JSON.stringify(TRIED.map((n) => values[n] ?? null)));
const to = ref(session.me?.email ?? "");
const toErrorId = useId();

// The last test: what was typed, where it went, and what came of it, a result or a refusal of what was typed. What it
// says stands while what it tried is what is typed.
interface Tried {
  typed: string;
  to: string;
  host: string;
  result: MailTest | null;
  refused: { setting: string; message: string };
}
const tried = ref<Tried | null>(null);
const testing = ref(false);
const answer = computed(() =>
  tried.value && tried.value.typed === typed.value && tried.value.to === to.value ? tried.value : null,
);
const passed = computed(() => tried.value?.typed === typed.value && tried.value.result?.sent === true);

async function test(): Promise<void> {
  if (!canChange.value || testing.value) {
    return;
  }
  const at = { typed: typed.value, to: to.value, host: text("smtp_host").trim() };
  testing.value = true;
  try {
    const result = await testMail(to.value, form.changes.value);
    tried.value = { ...at, result, refused: { setting: "", message: "" } };
  } catch (e) {
    const setting = e instanceof ApiError && typeof e.details.setting === "string" ? e.details.setting : "";
    tried.value = { ...at, result: null, refused: { setting, message: errorMessage(e) } };
  } finally {
    testing.value = false;
  }
}

// What a failed test says: the server's own words, the part before the first colon in bold, what to look at, and that
// nothing was saved.
const failure = computed(() => {
  const r = answer.value?.result;
  if (!r || r.sent) {
    return null;
  }
  const cut = r.problem.indexOf(": ");
  const lead = startSentence(cut < 0 ? r.problem : r.problem.slice(0, cut + 1));
  let rest = cut < 0 ? "" : r.problem.slice(cut + 2);
  if (rest && !/[.!?]$/.test(rest)) {
    rest += ".";
  }
  return { lead, rest, hint: hint(r.setting) };
});
function hint(setting: string): string {
  switch (setting) {
    case "smtp_host":
      return t("mail.test.hints.smtp_host");
    case "smtp_security":
      return t("mail.test.hints.smtp_security");
    case "smtp_password":
      return t("mail.test.hints.smtp_password");
    case "from_address":
      return t("mail.test.hints.from_address");
    case "to":
      return t("mail.test.hints.to");
    default:
      return "";
  }
}
const tookIn = (ms: number): string => secondsSaid(Math.round(ms / 100) / 10);

// errorFor is what to say under a setting: what the server refused in it at the last save, what it refused in the last
// test's settings, or that the last test failed at it.
function errorFor(name: string): string {
  if (refused.setting === name) {
    return refused.message;
  }
  const a = answer.value;
  if (a?.refused.setting === name) {
    return a.refused.message;
  }
  if (a?.result && !a.result.sent && a.result.setting === name) {
    switch (name) {
      case "smtp_host":
        return t("mail.test.unreachable");
      case "smtp_security":
        return t("mail.test.security");
      default:
        return t("mail.test.refused");
    }
  }
  return "";
}
const toError = computed(() => errorFor("to"));

// row is what a row shows of its setting: where its value came from, whether it is changed and not saved, and what is
// wrong with it.
function row(name: string) {
  const s = settings.value[name];
  return {
    setting: s ?? null,
    dirty: form.isDirty(name),
    was: said(name, s?.value),
    byDefault: said(name, s?.default),
    error: errorFor(name),
  };
}

// The server's row stands for the server and its port: changed when either is, set by whoever last changed one.
const SERVER = ["smtp_host", "smtp_port"];
function serverSaid(host: Value | null | undefined, port: Value | null | undefined): string {
  const h = typeof host === "string" ? host.trim() : "";
  const p = String(port ?? "");
  return h ? t("mail.serverIs", { host: h, port: p }) : t("mail.serverNone", { port: p });
}
const serverRow = computed(() => {
  const host = settings.value.smtp_host;
  const port = settings.value.smtp_port;
  const changed =
    [host?.changed, port?.changed].filter((c) => c != null).sort((a, b) => b.at.localeCompare(a.at))[0] ?? null;
  return {
    setting: host ? { ...host, changed, pinned: host.pinned || port?.pinned || "" } : null,
    dirty: SERVER.some((n) => form.isDirty(n)),
    was: serverSaid(host?.value, port?.value),
    byDefault: serverSaid(host?.default, port?.default),
    error: errorFor("smtp_host") || errorFor("smtp_port"),
  };
});
function resetServer(): void {
  SERVER.forEach((n) => form.reset(n));
}

// ---- Your domain
// What the domain check is of, as saved: the address email is from, the server and how it is reached, and the selector.
// The row reads the check again whenever any of them is saved.
const savedFrom = computed(() => String(settings.value.from_address?.value ?? "").trim() || billingEmail.value);
const checks = computed(() =>
  JSON.stringify([
    savedFrom.value,
    ...["smtp_host", "smtp_security", "dkim_selector"].map((n) => settings.value[n]?.value),
  ]),
);
const selector = computed({
  get: () => text("dkim_selector"),
  set: (typed: string) => (values.dkim_selector = typed),
});

// What the line under the password says: whether one is sealed, and what a save would do to it.
const passwordSource = computed(() => {
  const s = settings.value.smtp_password;
  const typedNow = password.value;
  if (!s) {
    return null;
  }
  if (typedNow === null) {
    if (form.isDirty("smtp_host")) {
      return { notSaved: true, text: t("mail.goesWithServer") };
    }
    const by = s.changed;
    return { notSaved: false, text: by ? t("mail.sealedBy", { who: by.by, when: shortDay(by.at) }) : t("mail.sealed") };
  }
  if (typedNow === "") {
    return s.set
      ? { notSaved: true, text: t("mail.removesSealed") }
      : { notSaved: false, text: t("settings.source.default", { value: t("mail.none") }) };
  }
  return { notSaved: true, text: t("settings.source.was", { value: s.set ? t("mail.wasSealed") : t("mail.none") }) };
});

// With no server saved, email waits in the outbox, which the section says, unless email is written to the log.
const noServer = computed(() => !String(settings.value.smtp_host?.value ?? "") && form.health.value?.mail === "warn");
const cleared = computed(() => form.cleared.value.includes("smtp_password"));

// The outbox's counts, from Emails, for whoever may read it.
const counts = computed(() => outbox.data.value?.counts ?? null);

// What the bar counts is rows, as the person changed them: the server and its port are one change.
const changes = computed(() => new Set(form.dirty.value.map((n) => (n === "smtp_port" ? "smtp_host" : n))).size);
const blocked = computed(() => {
  const server = TRIED.some((n) => form.isDirty(n)) && text("smtp_host").trim() !== "";
  return server && !passed.value ? t("mail.blocked") : "";
});
const why = computed(() => {
  const server = form.isDirty("smtp_host");
  const pass = form.isDirty("smtp_password");
  if (server && pass) {
    return t("mail.whyBoth");
  }
  if (server) {
    return t("mail.whyServer");
  }
  return pass ? t("mail.whyPassword") : "";
});
// A refusal the server named no row for is said above the bar.
const ROWS = ["from_name", "from_address", "reply_to", "copy_to", ...TRIED, "keep_trying", "dkim_selector"];
const unplaced = computed(() => (refused.message && !ROWS.includes(refused.setting) ? refused.message : ""));
// So is a test's refusal of nothing in particular, such as a role that may not send one.
const testUnplaced = computed(() => {
  const r = answer.value?.refused;
  return r?.message && r.setting !== "to" && !ROWS.includes(r.setting) ? r.message : "";
});

async function submit(): Promise<void> {
  if (!canChange.value || form.busy.value || changes.value === 0 || blocked.value) {
    return;
  }
  if (await form.save()) {
    toasts.success(t("settings.save.saved"));
  }
}
</script>

<template>
  <SettingsPage :title="t('settings.mail')" :sub="t('mail.sub')" :health="form.health.value">
    <div v-if="form.loadError.value" class="alert alert-danger" role="alert">{{ form.loadError.value }}</div>
    <form v-if="form.ready.value" novalidate @submit.prevent="submit">
      <fieldset :disabled="!canChange">
        <SettingsSection :title="t('mail.from')">
          <SettingRow
            v-slot="c"
            v-bind="row('from_name')"
            :title="t('mail.fromName')"
            resettable
            @reset="form.reset('from_name')"
          >
            <input
              v-model="values.from_name"
              class="form-control"
              :class="{ 'is-invalid': c.invalid }"
              :placeholder="businessName"
              :aria-labelledby="c.labelledby"
              :aria-describedby="c.describedby"
              autocomplete="off"
            />
          </SettingRow>
          <SettingRow
            v-slot="c"
            v-bind="row('from_address')"
            :title="t('mail.fromAddress')"
            :help="t('mail.fromAddressHelp')"
            resettable
            @reset="form.reset('from_address')"
          >
            <input
              v-model="values.from_address"
              type="email"
              class="form-control"
              :class="{ 'is-invalid': c.invalid }"
              :placeholder="billingEmail"
              :aria-labelledby="c.labelledby"
              :aria-describedby="c.describedby"
              autocomplete="off"
            />
          </SettingRow>
          <SettingRow
            v-slot="c"
            v-bind="row('reply_to')"
            :title="t('mail.replyTo')"
            resettable
            @reset="form.reset('reply_to')"
          >
            <input
              v-model="values.reply_to"
              type="email"
              class="form-control"
              :class="{ 'is-invalid': c.invalid }"
              :placeholder="text('from_address').trim() || billingEmail"
              :aria-label="t('mail.replyToLabel')"
              :aria-describedby="c.describedby"
              autocomplete="off"
            />
          </SettingRow>
          <SettingRow
            v-slot="c"
            v-bind="row('copy_to')"
            :title="t('mail.copyTo')"
            :help="t('mail.copyToHelp')"
            resettable
            @reset="form.reset('copy_to')"
          >
            <input
              v-model="values.copy_to"
              type="email"
              class="form-control"
              :class="{ 'is-invalid': c.invalid }"
              :placeholder="t('mail.nobody')"
              :aria-label="t('mail.copyToLabel')"
              :aria-describedby="c.describedby"
              autocomplete="off"
            />
          </SettingRow>
        </SettingsSection>

        <SettingsSection :title="t('mail.server')" :sub="noServer ? t('mail.noServer') : ''">
          <div v-if="cleared" class="bc-set-pad pt-3">
            <div class="alert alert-warning d-flex gap-2 align-items-start mb-0" role="status">
              <i class="bi bi-exclamation-triangle-fill flex-none mt-1" aria-hidden="true"></i>
              <div class="flex-grow-1 min-w-0">{{ t("mail.cleared") }}</div>
            </div>
          </div>
          <div v-if="answer?.result?.sent" class="bc-set-pad pt-3">
            <div class="alert alert-success d-flex gap-2 align-items-start mb-0" role="status">
              <i class="bi bi-check-circle-fill flex-none mt-1" aria-hidden="true"></i>
              <div v-if="answer.result.log" class="flex-grow-1 min-w-0">
                <b>{{ t("mail.test.logged") }}</b> {{ t("mail.test.loggedMore") }}
              </div>
              <div v-else class="flex-grow-1 min-w-0">
                <b>{{ t("mail.test.sent") }}</b>
                {{
                  t("mail.test.sentMore", {
                    host: answer.host,
                    took: tookIn(answer.result.took_ms),
                    reply: answer.result.reply,
                    to: answer.to.trim(),
                  })
                }}
              </div>
            </div>
          </div>
          <div v-else-if="failure" class="bc-set-pad pt-3">
            <div class="alert alert-danger d-flex gap-2 align-items-start mb-0" role="alert">
              <i class="bi bi-exclamation-octagon-fill flex-none mt-1" aria-hidden="true"></i>
              <div class="flex-grow-1 min-w-0">
                <b>{{ failure.lead }}</b>
                {{ [failure.rest, failure.hint, t("mail.test.nothingSaved")].filter(Boolean).join(" ") }}
              </div>
            </div>
          </div>
          <SettingRow
            v-slot="c"
            v-bind="serverRow"
            :title="t('mail.serverRow')"
            :recent="settings.smtp_host?.recent"
            resettable
            @reset="resetServer"
          >
            <div class="row g-2">
              <div class="col-8">
                <input
                  v-model="values.smtp_host"
                  class="form-control"
                  :class="{ 'is-invalid': c.invalid && !!errorFor('smtp_host') }"
                  :placeholder="t('mail.serverPlaceholder')"
                  :aria-label="t('mail.serverRow')"
                  :aria-describedby="c.describedby"
                  autocomplete="off"
                  autocapitalize="none"
                  spellcheck="false"
                />
              </div>
              <div class="col-4">
                <input
                  v-model.number="values.smtp_port"
                  class="form-control text-end"
                  :class="{ 'is-invalid': c.invalid && !!errorFor('smtp_port') }"
                  inputmode="numeric"
                  :aria-label="t('mail.port')"
                  :aria-describedby="c.describedby"
                  autocomplete="off"
                />
              </div>
            </div>
          </SettingRow>
          <SettingRow
            v-slot="c"
            v-bind="row('smtp_security')"
            :title="t('mail.security')"
            @reset="form.reset('smtp_security')"
          >
            <div class="bc-mail-choice">
              <select
                v-model="values.smtp_security"
                class="form-select"
                :class="{ 'is-invalid': c.invalid }"
                :aria-labelledby="c.labelledby"
                :aria-describedby="c.describedby"
              >
                <option v-for="s in choicesOf('smtp_security')" :key="s" :value="s">{{ security(s) }}</option>
              </select>
            </div>
          </SettingRow>
          <SettingRow
            v-slot="c"
            v-bind="row('smtp_username')"
            :title="t('mail.username')"
            resettable
            @reset="form.reset('smtp_username')"
          >
            <input
              v-model="values.smtp_username"
              class="form-control"
              :class="{ 'is-invalid': c.invalid }"
              :aria-labelledby="c.labelledby"
              :aria-describedby="c.describedby"
              autocomplete="off"
              autocapitalize="none"
              spellcheck="false"
            />
          </SettingRow>
          <SettingRow
            v-bind="row('smtp_password')"
            :title="t('mail.password')"
            :help="t('mail.passwordHelp')"
            :recent="settings.smtp_password?.recent"
          >
            <template #default="c">
              <SecretField
                v-model="password"
                :set="!!settings.smtp_password?.set"
                :placeholder="t('mail.passwordPlaceholder')"
                :invalid="c.invalid"
                :labelledby="c.labelledby"
                :describedby="c.describedby"
              />
            </template>
            <template v-if="passwordSource && !settings.smtp_password?.pinned" #source>
              <template v-if="passwordSource.notSaved">
                <span class="text-primary fw-semibold">{{ t("settings.source.notSaved") }}</span>
                <span>{{ passwordSource.text }}</span>
              </template>
              <span v-else>{{ passwordSource.text }}</span>
            </template>
          </SettingRow>
          <SettingRow
            v-slot="c"
            v-bind="row('smtp_timeout')"
            :title="t('mail.timeout')"
            :help="t('mail.timeoutHelp')"
            @reset="form.reset('smtp_timeout')"
          >
            <div class="bc-mail-seconds">
              <div class="input-group" :class="{ 'has-validation': c.invalid }">
                <input
                  v-model="timeout"
                  class="form-control text-end"
                  :class="{ 'is-invalid': c.invalid }"
                  inputmode="numeric"
                  :aria-label="t('mail.timeoutLabel')"
                  :aria-describedby="c.describedby"
                  autocomplete="off"
                />
                <span class="input-group-text">{{ t("mail.secondsUnit") }}</span>
              </div>
            </div>
          </SettingRow>
          <div class="bc-set-pad py-3 border-top">
            <div class="d-flex flex-wrap align-items-center gap-2">
              <div class="bc-mail-to flex-grow-1">
                <div class="input-group" :class="{ 'has-validation': !!toError }">
                  <span class="input-group-text">{{ t("mail.test.to") }}</span>
                  <input
                    v-model="to"
                    type="email"
                    class="form-control"
                    :class="{ 'is-invalid': !!toError }"
                    :aria-label="t('mail.test.toLabel')"
                    :aria-describedby="toError ? toErrorId : undefined"
                    autocomplete="off"
                    @keydown.enter.prevent="test"
                  />
                  <div v-if="toError" :id="toErrorId" class="invalid-feedback">{{ toError }}</div>
                </div>
              </div>
              <button
                type="button"
                class="btn d-inline-flex align-items-center gap-2"
                :class="text('smtp_host').trim() ? 'btn-outline-primary' : 'btn-outline-secondary'"
                :disabled="testing"
                @click="test"
              >
                <span v-if="testing" class="spinner-border spinner-border-sm" aria-hidden="true"></span>
                <i v-else class="bi bi-send" aria-hidden="true"></i>{{ t("mail.test.send") }}
              </button>
              <span class="small text-body-secondary">{{ t("mail.test.about") }}</span>
            </div>
            <div v-if="testUnplaced" class="alert alert-danger mt-3 mb-0" role="alert">{{ testUnplaced }}</div>
          </div>
        </SettingsSection>

        <SettingsSection :title="t('mail.delivery')">
          <SettingRow
            v-slot="c"
            v-bind="row('keep_trying')"
            :title="t('mail.down')"
            :help="t('mail.downHelp')"
            @reset="form.reset('keep_trying')"
          >
            <div class="bc-mail-choice">
              <select
                v-model="values.keep_trying"
                class="form-select"
                :class="{ 'is-invalid': c.invalid }"
                :aria-label="t('mail.keepTrying')"
                :aria-describedby="c.describedby"
              >
                <option v-for="k in choicesOf('keep_trying')" :key="k" :value="k">
                  {{ t("mail.keepTryingFor", { time: keptFor(k) }) }}
                </option>
              </select>
            </div>
          </SettingRow>
          <SettingRow v-if="canCount" :title="t('mail.outbox')">
            <span v-if="outbox.error.value" class="text-body-secondary">{{ outbox.error.value }}</span>
            <template v-else-if="counts">
              <span v-if="counts.all === 0" class="text-body-secondary">{{ t("mail.nothingSent") }}</span>
              <template v-else>
                <div>
                  {{ t("mail.waiting", counts.queued)
                  }}<template v-if="counts.failed > 0"> · {{ t("mail.failed", { n: counts.failed }) }}</template>
                </div>
                <div class="small mt-1">
                  <RouterLink :to="{ name: 'admin-emails' }">{{ t("admin.emails") }}</RouterLink>
                </div>
              </template>
            </template>
            <template #source>
              <span>{{ t("mail.counted") }}</span>
            </template>
          </SettingRow>
          <DomainCheck
            v-model:selector="selector"
            :from="savedFrom"
            :subject="checks"
            :dirty="form.isDirty('dkim_selector')"
            :was="said('dkim_selector', settings.dkim_selector?.value)"
            :error="errorFor('dkim_selector')"
          />
          <div v-if="unplaced" class="bc-set-pad py-3 border-top">
            <div class="alert alert-danger mb-0" role="alert">{{ unplaced }}</div>
          </div>
          <SaveBar
            :count="changes"
            :why="why"
            :blocked="blocked"
            :busy="form.busy.value"
            :read-only="!canChange"
            @discard="form.discard"
          />
        </SettingsSection>
      </fieldset>
    </form>
  </SettingsPage>
</template>
