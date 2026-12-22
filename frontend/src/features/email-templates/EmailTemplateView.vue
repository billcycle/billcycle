<!-- SPDX-License-Identifier: Apache-2.0 -->
<script setup lang="ts">
import { computed, nextTick, onBeforeUnmount, onMounted, reactive, ref, useId, useTemplateRef } from "vue";
import { I18nT, useI18n } from "vue-i18n";
import { RouterLink, useRoute } from "vue-router";

import { errorMessage, isRefusal, refusedField } from "@/api/http";
import MailFrame from "@/components/MailFrame.vue";
import SettingsSection from "@/components/SettingsSection.vue";
import { useDayList } from "@/composables/useDayList";
import { usePageCrumb } from "@/composables/usePageCrumb";
import { usePageTitle } from "@/composables/usePageTitle";
import { usePageToasts } from "@/composables/usePageToasts";
import { useRecent } from "@/composables/useRecent";
import { useWhyNot } from "@/composables/useWhyNot";
import {
  getEmailTemplate,
  getEmailTemplates,
  getSamples,
  previewTemplate,
  resetTemplate,
  saveTemplate,
  testTemplate,
  type Draft,
  type Preview,
  type Sample,
  type Template,
  type Templates,
  type Variable,
} from "@/features/email-templates/api";
import { useTemplateWords } from "@/features/email-templates/composables/useTemplateWords";
import { getSettings, type Settings, type Value } from "@/features/settings/api";
import SaveBar from "@/features/settings/components/SaveBar.vue";
import SettingsPage from "@/features/settings/components/SettingsPage.vue";
import { useAdminSessionStore } from "@/stores/adminSession";
import { dayAndTime, shortDay } from "@/utils/dates";
import { sentences } from "@/utils/lists";

// A kind of email's template, in a language, as drawn: the subject and the whole HTML, typed in full, with the
// variables it can write as buttons that put one where the cursor is; beside it a live preview, filled in from one of
// the kind's last sendings, which Preview with chooses; then Send a test to me, Reset to BillCycle's and the save bar.
//
// The preview is written by the server as the template is typed, a moment after the typing stops, and checked as a save
// is: a template the server refuses says why under the subject or the HTML, naming the line, and the last preview that
// could be written stays. A kind never sent has nothing to fill it in from, and shows each variable by its name.
//
// A test sends the template as it stands, unsaved, to the address of whoever sends it, filled in as the preview is.
// Somebody with no address of their own is told where to add one. Reset to BillCycle's takes the saved template away,
// so that BillCycle's own goes out again; while BillCycle's own is what goes, there is nothing to reset.
//
// Each language has a version of its own, opened by name from a row of buttons, or from a list once there are more
// than five of them, and marked once staff have changed it. Another is opened only with nothing typed waiting to be
// saved, which opening it would lose. Admins and Billing change templates; the other roles that may see settings read them and preview them. The password reset's takes more,
// as its link lets whoever has it in to a staff account: an Admin alone changes it or tests it, and types their password
// again first unless they lately have.
const { t } = useI18n();
const route = useRoute();
const session = useAdminSessionStore();
const { withRecent } = useRecent();
const words = useTemplateWords();
const dayList = useDayList();

const kind = String(route.params.kind);
const name = words.name(kind);
const toasts = usePageToasts(name);
const whyNot = useWhyNot();
usePageTitle(name);
usePageCrumb(() => t("settings.templates"));

const email = computed(() => session.me?.email ?? "");

const language = ref("en");
const template = ref<Template | null>(null);
const canChange = computed(() => template.value !== null && session.can(template.value.permission));
const loadError = ref("");
const subject = ref("");
const html = ref("");
const samples = ref<Sample[]>([]);
const sample = ref(0);
const settings = ref<Settings | null>(null);
const listed = ref<Templates | null>(null);
// The versions opened or saved here, and whether each was one staff changed, which says more than the list, read once,
// after a save or a reset.
const opened = reactive<Record<string, boolean>>({});

// A save, a reset or a language that failed for any reason but the template's own is said above the bar.
const failure = ref("");

const draft = (): Draft => ({ subject: subject.value, html: html.value });
const changes = computed(() =>
  template.value ? Number(subject.value !== template.value.subject) + Number(html.value !== template.value.html) : 0,
);

// What the server refused of the template, by the part it names ("subject" or "html"), from a preview, a save or a test.
const refused = ref<{ field: string; message: string } | null>(null);
const PARTS = ["subject", "html"];
function refusedPart(e: unknown): boolean {
  if (!isRefusal(e, "validation_failed") || !PARTS.includes(refusedField(e))) {
    return false;
  }
  refused.value = { field: refusedField(e), message: errorMessage(e) };
  return true;
}
const ids = { subject: useId(), html: useId(), subjectError: useId(), htmlError: useId(), htmlHelp: useId() };

// show puts a template as the server answered it in the editor, in place of whatever was typed.
function show(got: Template): void {
  template.value = got;
  language.value = got.language;
  opened[got.language] = got.edited !== null;
  subject.value = got.subject;
  html.value = got.html;
  refused.value = null;
}

async function open(): Promise<void> {
  try {
    const [got, sent] = await Promise.all([getEmailTemplate(kind, language.value), getSamples(kind)]);
    samples.value = sent;
    sample.value = sent[0]?.id ?? 0;
    show(got);
    void refresh();
  } catch (e) {
    loadError.value = errorMessage(e);
  }
}
onMounted(() => {
  void open();
  // The settings say the days a reminder goes on, and how the side nav's sections stand; the list, which languages there
  // are and which of them have been changed. Without them the page still works, says when the email goes as the list
  // does, and offers the language open.
  getSettings().then(
    (got) => (settings.value = got),
    () => undefined,
  );
  getEmailTemplates().then(
    (got) => (listed.value = got),
    () => undefined,
  );
});

async function choose(code: string): Promise<void> {
  if (code === language.value) {
    return;
  }
  try {
    show(await getEmailTemplate(kind, code));
    failure.value = "";
    void refresh();
  } catch (e) {
    failure.value = errorMessage(e);
  }
}

// pick opens the language chosen in the list, which is put back to the one open when the other cannot be.
async function pick(event: Event): Promise<void> {
  const select = event.target as HTMLSelectElement;
  await choose(select.value);
  select.value = language.value;
}

// The preview: the answer that counts is the one to the last asked for, as the typing goes on.
const preview = ref<Preview | null>(null);
const previewError = ref("");
let asked = 0;
let timer = 0;
async function refresh(): Promise<void> {
  window.clearTimeout(timer);
  const mine = ++asked;
  try {
    const got = await previewTemplate(kind, language.value, draft(), sample.value);
    if (mine === asked) {
      preview.value = got;
      previewError.value = "";
      refused.value = null;
    }
  } catch (e) {
    if (mine === asked && !refusedPart(e)) {
      previewError.value = errorMessage(e);
    }
  }
}
// How long after the typing stops the preview is written again.
const SETTLE = 400;
function typed(): void {
  window.clearTimeout(timer);
  timer = window.setTimeout(() => void refresh(), SETTLE);
}
onBeforeUnmount(() => window.clearTimeout(timer));

const chosen = computed(() => samples.value.find((s) => s.id === sample.value) ?? null);
// A sending is offered by the number it was about and its customer, as drawn, with its day when two read alike; one
// about no number, such as an invitation, by its customer, or whom it went to, and when.
function offered(s: Sample): string {
  if (!s.number) {
    return [s.customer || s.to.join(", "), dayAndTime(s.at)].join(" · ");
  }
  const said = [s.number, s.customer].filter((p) => p !== "").join(" · ");
  const twice = samples.value.filter((o) => o.number === s.number && o.customer === s.customer).length > 1;
  return twice ? `${said} · ${shortDay(s.at)}` : said;
}
// from is what fills the template in, as the test's line and notice say it.
const from = computed(() => {
  const s = chosen.value;
  if (!s) {
    return t("emailTemplates.fromNames");
  }
  return s.number
    ? t("emailTemplates.from", { from: s.number })
    : t("emailTemplates.fromSent", { when: dayAndTime(s.at) });
});

// The variables: one is put where the cursor last was, in the subject or the HTML, in place of what is selected; a list
// is put in as its section, around what is selected, with the cursor inside it.
const subjectField = useTemplateRef<HTMLInputElement>("subjectField");
const htmlField = useTemplateRef<HTMLTextAreaElement>("htmlField");
const into = ref<"subject" | "html">("html");
const token = (v: Variable): string => (v.list ? `{{#${v.name}}}` : `{{${v.name}}}`);
function insert(v: Variable): void {
  const field = into.value === "subject" ? subjectField.value : htmlField.value;
  const text = into.value === "subject" ? subject : html;
  const start = field?.selectionStart ?? text.value.length;
  const end = field?.selectionEnd ?? text.value.length;
  const opening = token(v);
  const [inside, closing] = v.list ? [text.value.slice(start, end), `{{/${v.name}}}`] : ["", ""];
  text.value = text.value.slice(0, start) + opening + inside + closing + text.value.slice(end);
  const caret = start + opening.length + inside.length;
  void nextTick(() => {
    field?.focus();
    field?.setSelectionRange(caret, caret);
  });
  typed();
}

// The section's line: for a kind whose days are set under Late fees or Autopay & retries, the days, leading there;
// for any other, when it goes, as the list says it.
const late = { route: "admin-settings-late-fees", page: "settings.late_fees" };
const autopay = { route: "admin-settings-autopay", page: "settings.autopay" };
function setting(section: string, named: string): Value | null | undefined {
  return settings.value?.sections.find((s) => s.name === section)?.settings.find((s) => s.name === named)?.value;
}
const setBy = computed(() => {
  if (!settings.value) {
    return null;
  }
  const said = (key: string, days: string[], where: typeof late) => ({
    key,
    days: dayList(days),
    n: days.length === 1 && days[0] === "1" ? 1 : 2,
    ...where,
  });
  const none = (key: string, where: typeof late) => ({ key, days: "", n: 0, ...where });
  const on = (section: string, name: string): boolean => setting(section, name) === true;
  const days = (section: string, name: string): string[] =>
    String(setting(section, name) ?? "")
      .split(",")
      .map((d) => d.trim())
      .filter((d) => d !== "" && d !== "0");
  switch (kind) {
    case "overdue": {
      const after = days("late_fees", "remind_after");
      return after.length > 0 ? said("emailTemplates.after", after, late) : none("emailTemplates.afterNone", late);
    }
    case "reminder":
      return on("late_fees", "remind_before")
        ? said("emailTemplates.before", days("late_fees", "remind_before_days"), late)
        : none("emailTemplates.beforeNone", late);
    case "autopay_before":
      return on("autopay", "email_before")
        ? said("emailTemplates.beforeCharge", days("autopay", "email_before_days"), autopay)
        : none("emailTemplates.beforeChargeNone", autopay);
    case "card_expiring": {
      const before = days("autopay", "expiry_reminder");
      return before.length > 0
        ? said("emailTemplates.expiring", before, autopay)
        : none("emailTemplates.expiringNone", autopay);
    }
  }
  return null;
});

// The languages there are, the one open alone until they are read. Above five they are a list, which does not wrap over
// lines as buttons would.
const languages = computed(() => (listed.value?.languages.length ? listed.value.languages : [language.value]));
const isEdited = (code: string): boolean =>
  opened[code] ?? listed.value?.items.find((l) => l.kind === kind)?.edited.some((e) => e.language === code) ?? false;
const versionName = (code: string): string =>
  isEdited(code) ? t("emailTemplates.editedOption", { language: words.language(code) }) : words.language(code);

// What the HTML must hold, as Save refuses it without: the kind's link, or its support code. Powered by, which every
// customer's email must hold, is BillCycle's own block, and the refusal names it should it go.
const MUST: Record<string, string> = {
  "invoice.pay_url": "pay",
  "payment.receipt_url": "receipt",
  "support.code": "code",
  "autopay.url": "autopay",
  "quote.review_url": "quote",
  "portal.signin_url": "signIn",
  "reset.url": "reset",
};
const help = computed(() => {
  const must = (template.value?.required ?? [])
    .filter((v) => v in MUST)
    .map((v) => t(`emailTemplates.must.${MUST[v]}`));
  return must.length > 0 ? t("emailTemplates.htmlHelpMust", { must: dayList(must) }) : t("emailTemplates.htmlHelp");
});

// Under the languages: who saved the template that goes in this one, or that BillCycle's own does, and once there are
// others, that they send BillCycle's own until they are changed.
const languageHelp = computed(() => {
  const e = template.value?.edited;
  const which = words.language(language.value);
  return sentences([
    e
      ? t("emailTemplates.languageEdited", { language: which, who: e.by, when: shortDay(e.at) })
      : t("emailTemplates.languageOwn", { language: which }),
    languages.value.length > 1 ? t("emailTemplates.otherLanguages") : "",
    languages.value.length > 1 && changes.value > 0 ? t("emailTemplates.saveToSwitch") : "",
  ]);
});

// The head's line ends with who saved the template that goes now, and when.
const edited = computed(() => {
  const e = template.value?.edited;
  return e ? t("emailTemplates.editedHead", { who: e.by, when: shortDay(e.at) }) : "";
});

// What the bar says with nothing to save: once a template is saved, what it goes out with; before, how saving works.
const idle = computed(() =>
  template.value?.edited
    ? t("emailTemplates.savedIdle", { next: words.next(kind), language: words.language(language.value) })
    : "",
);

const busy = ref(false);
async function submit(): Promise<void> {
  if (!canChange.value || busy.value || changes.value === 0) {
    return;
  }
  busy.value = true;
  failure.value = "";
  try {
    show(await withRecent(() => saveTemplate(kind, language.value, draft())));
    toasts.success(t("settings.save.saved"));
    void refresh();
  } catch (e) {
    const message = whyNot(e);
    if (!refusedPart(e)) {
      failure.value = message;
    }
  } finally {
    busy.value = false;
  }
}

function discard(): void {
  if (template.value) {
    show(template.value);
    void refresh();
  }
}

const resetting = ref(false);
async function reset(): Promise<void> {
  resetting.value = true;
  failure.value = "";
  try {
    show(await withRecent(() => resetTemplate(kind, language.value)));
    toasts.success(t("emailTemplates.resetDone"));
    void refresh();
  } catch (e) {
    failure.value = whyNot(e);
  } finally {
    resetting.value = false;
  }
}

const testing = ref(false);
async function test(): Promise<void> {
  testing.value = true;
  try {
    const tried = await withRecent(() => testTemplate(kind, language.value, draft(), sample.value));
    if (tried.sent) {
      const said = { email: tried.to, from: from.value, language: words.language(language.value) };
      toasts.success(t("emailTemplates.tested", said), undefined, "send-check");
    } else {
      toasts.error(t("emailTemplates.notTested", { problem: tried.problem }));
    }
  } catch (e) {
    if (!refusedPart(e)) {
      toasts.error(errorMessage(e));
    }
  } finally {
    testing.value = false;
  }
}
</script>

<template>
  <SettingsPage :title="t('settings.templates')" :health="settings ? settings.health : null" wide>
    <template #sub>
      <RouterLink :to="{ name: 'admin-settings-templates' }">{{ t("emailTemplates.allTemplates") }}</RouterLink>
      · {{ name }}<template v-if="edited"> · {{ edited }}</template>
    </template>
    <div v-if="loadError" class="alert alert-danger" role="alert">{{ loadError }}</div>
    <form v-else-if="template" novalidate @submit.prevent="submit">
      <SettingsSection :title="name">
        <template #sub>
          <I18nT v-if="setBy" :keypath="setBy.key" :plural="setBy.n" scope="global">
            <template #days>{{ setBy.days }}</template>
            <template #settings>
              <RouterLink :to="{ name: setBy.route }">{{ t(setBy.page) }}</RouterLink>
            </template>
          </I18nT>
          <template v-else>{{ words.when(kind) }}</template>
        </template>
        <div class="bc-set-pad pt-4">
          <div class="d-flex flex-wrap align-items-center gap-2 mb-1">
            <select
              v-if="languages.length > 5"
              class="form-select form-select-sm w-auto"
              :aria-label="t('emailTemplates.language')"
              :value="language"
              :disabled="changes > 0"
              @change="pick"
            >
              <option v-for="code in languages" :key="code" :value="code" :lang="isEdited(code) ? undefined : code">
                {{ versionName(code) }}
              </option>
            </select>
            <div v-else class="btn-group btn-group-sm" role="group" :aria-label="t('emailTemplates.language')">
              <button
                v-for="code in languages"
                :key="code"
                type="button"
                class="btn btn-outline-secondary"
                :class="{ active: code === language }"
                :aria-pressed="code === language"
                :disabled="changes > 0"
                @click="choose(code)"
              >
                {{ versionName(code) }}
              </button>
            </div>
          </div>
          <div class="form-text mb-3">
            {{ languageHelp }}
            <span v-if="template.edited?.broken" class="text-danger">{{ t("emailTemplates.broken") }}</span>
          </div>
          <fieldset :disabled="!canChange">
            <div class="mb-3">
              <label class="form-label" :for="ids.subject">{{ t("emailTemplates.subject") }}</label>
              <input
                :id="ids.subject"
                ref="subjectField"
                v-model="subject"
                type="text"
                class="form-control font-monospace"
                :class="{ 'is-invalid': refused?.field === 'subject' }"
                :aria-describedby="refused?.field === 'subject' ? ids.subjectError : undefined"
                autocomplete="off"
                spellcheck="false"
                @input="typed"
                @focus="into = 'subject'"
              />
              <div v-if="refused?.field === 'subject'" :id="ids.subjectError" class="invalid-feedback">
                {{ refused.message }}
              </div>
            </div>
            <div class="mb-3">
              <label class="form-label" :for="ids.html">{{ t("emailTemplates.html") }}</label>
              <textarea
                :id="ids.html"
                ref="htmlField"
                v-model="html"
                class="form-control font-monospace small"
                :class="{ 'is-invalid': refused?.field === 'html' }"
                rows="18"
                spellcheck="false"
                :aria-describedby="refused?.field === 'html' ? `${ids.htmlError} ${ids.htmlHelp}` : ids.htmlHelp"
                @input="typed"
                @focus="into = 'html'"
              ></textarea>
              <div v-if="refused?.field === 'html'" :id="ids.htmlError" class="invalid-feedback">
                {{ refused.message }}
              </div>
              <div :id="ids.htmlHelp" class="form-text">{{ help }}</div>
            </div>
            <div class="form-label">{{ t("emailTemplates.variables") }}</div>
            <div class="d-flex flex-wrap gap-1 mb-1">
              <button
                v-for="v in template.variables"
                :key="v.name"
                type="button"
                class="btn btn-sm btn-outline-secondary font-monospace"
                :title="v.about"
                @click="insert(v)"
              >
                {{ token(v) }}
              </button>
            </div>
            <div class="form-text">{{ t("emailTemplates.variablesHelp") }}</div>
          </fieldset>
        </div>
        <div class="bc-set-pad py-4">
          <div class="d-flex flex-wrap align-items-center justify-content-between gap-2 mb-2">
            <span class="form-label mb-0">{{ t("emailTemplates.livePreview") }}</span>
            <div style="min-width: 16rem">
              <select
                v-model.number="sample"
                class="form-select form-select-sm"
                :aria-label="t('emailTemplates.previewWith')"
                :disabled="samples.length === 0"
                @change="refresh"
              >
                <option v-if="samples.length === 0" :value="0">{{ t("emailTemplates.byName") }}</option>
                <option v-for="s in samples" :key="s.id" :value="s.id">{{ offered(s) }}</option>
              </select>
            </div>
          </div>
          <div v-if="previewError" class="alert alert-danger" role="alert">{{ previewError }}</div>
          <template v-if="preview">
            <dl class="bc-mail-head mb-0">
              <template v-if="chosen">
                <dt>{{ t("emailTemplates.to") }}</dt>
                <dd>{{ chosen.to.join(", ") }}</dd>
              </template>
              <dt>{{ t("emailTemplates.previewSubject") }}</dt>
              <dd class="subj">{{ preview.subject }}</dd>
            </dl>
            <MailFrame :html="preview.html" :title="preview.subject" />
          </template>
        </div>
        <div class="bc-set-pad py-3 border-top d-flex flex-wrap align-items-center gap-2">
          <button
            type="button"
            class="btn btn-outline-secondary d-inline-flex align-items-center gap-2"
            :disabled="!canChange || email === '' || testing"
            @click="test"
          >
            <span v-if="testing" class="spinner-border spinner-border-sm" aria-hidden="true"></span>
            <i v-else class="bi bi-send" aria-hidden="true"></i>{{ t("emailTemplates.sendTest") }}
          </button>
          <button
            type="button"
            class="btn btn-outline-secondary d-inline-flex align-items-center gap-2"
            :disabled="!canChange || !template.edited || resetting"
            @click="reset"
          >
            <i class="bi bi-arrow-counterclockwise" aria-hidden="true"></i>{{ t("emailTemplates.reset") }}
          </button>
          <span class="small text-body-secondary">
            <I18nT v-if="email === ''" keypath="emailTemplates.noAddress" scope="global">
              <template #profile>
                <RouterLink :to="{ name: 'admin-profile' }">{{ t("emailTemplates.profile") }}</RouterLink>
              </template>
            </I18nT>
            <template v-else>{{
              t("emailTemplates.sendsTo", { email, from, language: words.language(language) })
            }}</template>
          </span>
        </div>
        <div v-if="failure" class="bc-set-pad py-3 border-top">
          <div class="alert alert-danger mb-0" role="alert">{{ failure }}</div>
        </div>
        <SaveBar :count="changes" :busy="busy" :read-only="!canChange" :idle="idle" @discard="discard" />
      </SettingsSection>
    </form>
  </SettingsPage>
</template>
