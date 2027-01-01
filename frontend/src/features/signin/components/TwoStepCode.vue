<!-- SPDX-License-Identifier: Apache-2.0 -->
<script setup lang="ts">
import { computed, nextTick, onBeforeUnmount, ref, useId, useTemplateRef } from "vue";
import { useI18n } from "vue-i18n";

import { ApiError, errorMessage, isRefusal, refusedField } from "@/api/http";
import StaffAvatar from "@/components/StaffAvatar.vue";
import { useLengthWords } from "@/composables/useLengthWords";
import { usePageToasts } from "@/composables/usePageToasts";
import { useAdminSessionStore, type Staff } from "@/stores/adminSession";
import { shortDay, timeOfDay } from "@/utils/dates";
import { sentences } from "@/utils/lists";
import { typedPlain } from "@/utils/numbers";

// The second step of signing in while two-step sign-in is on, as the drawing has it: who the password said is signing
// in, the code their authenticator app shows, and Verify. The field takes the code with the space the app shows in it,
// or without. Use a backup code takes one of the codes kept for a lost phone in its place, once, and says how many are
// left once in (a notice, as the page it goes to opens). Not you? Start again signs out, for the form to begin afresh.
//
// A wrong code counts towards the account's lock as a wrong password does, and says so as the sign-in page says it,
// with the lock as Settings › Staff sign-in sets it; a locked account says until when, and takes nothing more until
// then. Text that cannot be a code, or a code used already, is said under the field, and counts for nothing.
const emit = defineEmits<{ in: [me: Staff] }>();
const session = useAdminSessionStore();
const toasts = usePageToasts();
const { t } = useI18n();
const ids = { code: useId(), help: useId(), error: useId() };
const field = useTemplateRef<HTMLInputElement>("field");

// Who the password said is signing in, as the code was asked for: still said while Start again signs them out.
const me = session.me!;
const backup = ref(false);
const code = ref("");
const busy = ref(false);

type Answer =
  | { kind: "wrong"; tries: number; minutes: number }
  | { kind: "locked"; until: string; tries: number }
  | { kind: "field"; message: string }
  | { kind: "other"; message: string };
const answer = ref<Answer | null>(null);

const locked = computed(() => answer.value?.kind === "locked");
// The lock, in words, as the sign-in page says it: "After 5 wrong tries in a row, the account is locked for 15
// minutes." An answer that does not say it says nothing of it.
const lengthWords = useLengthWords("hours", { inSentence: true });
const lockWords = computed(() => {
  const a = answer.value;
  if (a?.kind === "wrong" && a.tries > 0 && a.minutes > 0) {
    return t("signIn.wrongHelp", { tries: a.tries, length: lengthWords(`${a.minutes}m`) });
  }
  return a?.kind === "locked" && a.tries > 0 ? t("twoStep.code.lockedWhy", { tries: a.tries }) : "";
});
const lockedRest = computed(() => {
  const a = answer.value;
  const time = a?.kind === "locked" ? timeOfDay(a.until) : "";
  return sentences([lockWords.value, t("signIn.lockedRest", { time })]);
});
const fieldError = computed(() => (answer.value?.kind === "field" ? answer.value.message : ""));

// Since when two-step sign-in has been on, under the form.
const footnote = computed(() => {
  const since = me.two_step.since;
  const on = since ? t("twoStep.code.since", { day: shortDay(since) }) : t("twoStep.code.on");
  return sentences([on, t("twoStep.code.lost")]);
});

// A lock lifts by itself at its time, and the form opens again then.
let unlock = 0;
function lockUntil(when: string): void {
  window.clearTimeout(unlock);
  unlock = window.setTimeout(
    () => {
      if (answer.value?.kind === "locked") {
        answer.value = null;
      }
    },
    Math.max(0, new Date(when).getTime() - Date.now()),
  );
}
onBeforeUnmount(() => window.clearTimeout(unlock));

// figure is a number the server added to its refusal under key, or 0.
function figure(e: ApiError, key: string): number {
  const value = e.details[key];
  return typeof value === "number" ? value : 0;
}

async function verify(): Promise<void> {
  busy.value = true;
  answer.value = null;
  try {
    const typed = typedPlain(code.value).trim();
    const now = backup.value ? await session.typeBackupCode(typed) : await session.typeCode(typed);
    if (backup.value) {
      const left = now.two_step.backup_codes_left;
      toasts.success(t("twoStep.code.backupUsed"), t("twoStep.code.backupLeft", { n: left }, left));
    }
    emit("in", now);
  } catch (e) {
    if (isRefusal(e, "two_step_code_wrong")) {
      code.value = "";
      answer.value = { kind: "wrong", tries: figure(e, "tries"), minutes: figure(e, "minutes") };
    } else if (isRefusal(e, "account_locked")) {
      const until = typeof e.details.until === "string" ? e.details.until : "";
      answer.value = { kind: "locked", until, tries: figure(e, "tries") };
      lockUntil(until);
    } else if (refusedField(e) === "code") {
      answer.value = { kind: "field", message: errorMessage(e) };
    } else {
      answer.value = { kind: "other", message: errorMessage(e) };
    }
  } finally {
    busy.value = false;
  }
}

// The other kind of code: the field starts empty, and takes the focus.
async function swap(): Promise<void> {
  backup.value = !backup.value;
  code.value = "";
  if (answer.value?.kind !== "locked") {
    answer.value = null;
  }
  await nextTick();
  field.value?.focus();
}

// Start again signs out; the sign-in page then begins afresh, as it does for any session that ends at the code.
async function startAgain(): Promise<void> {
  await session.signOut().catch(() => undefined);
}
</script>

<template>
  <form @submit.prevent="verify">
    <div class="d-flex align-items-center gap-2 p-2 mb-4 rounded-3 bg-body-tertiary small">
      <StaffAvatar :name="me.name" />
      <span class="min-w-0"
        ><b>{{ me.name }}</b> · {{ me.username }}</span
      >
    </div>
    <h2 class="h3 mb-1">{{ backup ? t("twoStep.code.backupTitle") : t("twoStep.code.title") }}</h2>
    <p class="small text-body-secondary mb-3">{{ backup ? t("twoStep.code.backupLead") : t("twoStep.code.lead") }}</p>
    <div v-if="answer?.kind === 'wrong'" class="alert alert-danger d-flex gap-2 align-items-start mb-3" role="alert">
      <i class="bi bi-exclamation-octagon-fill flex-none mt-1" aria-hidden="true"></i>
      <div class="flex-grow-1 min-w-0">
        <template v-if="backup">
          <b>{{ t("twoStep.code.wrongBackupLead") }}</b> {{ t("twoStep.code.wrongBackupRest") }}
        </template>
        <template v-else>
          <b>{{ t("twoStep.code.wrongLead") }}</b> {{ t("twoStep.code.wrongRest") }}
        </template>
      </div>
    </div>
    <div v-else-if="locked" class="alert alert-warning d-flex gap-2 align-items-start mb-3" role="alert">
      <i class="bi bi-exclamation-triangle-fill flex-none mt-1" aria-hidden="true"></i>
      <div class="flex-grow-1 min-w-0">
        <b>{{ t("signIn.lockedLead") }}</b> {{ lockedRest }}
      </div>
    </div>
    <div
      v-else-if="answer?.kind === 'other'"
      class="alert alert-danger d-flex gap-2 align-items-start mb-3"
      role="alert"
    >
      <i class="bi bi-exclamation-octagon-fill flex-none mt-1" aria-hidden="true"></i>
      <div class="flex-grow-1 min-w-0">{{ answer.message }}</div>
    </div>
    <div class="mb-3">
      <input
        v-if="backup"
        :id="ids.code"
        ref="field"
        v-model="code"
        class="form-control form-control-lg bc-mono fw-semibold text-center"
        :class="{ 'is-invalid': fieldError || answer?.kind === 'wrong' }"
        style="font-size: 1.5rem; letter-spacing: 0.1em"
        type="text"
        autocomplete="off"
        autocapitalize="none"
        spellcheck="false"
        maxlength="20"
        :aria-label="t('twoStep.code.backupLabel')"
        :aria-describedby="fieldError ? ids.error : answer?.kind === 'wrong' && lockWords ? ids.help : undefined"
        :disabled="locked"
        required
      />
      <input
        v-else
        :id="ids.code"
        ref="field"
        v-model="code"
        class="form-control form-control-lg bc-num fw-semibold text-center"
        :class="{ 'is-invalid': fieldError || answer?.kind === 'wrong' }"
        style="font-size: 1.5rem; letter-spacing: 0.2em"
        type="text"
        inputmode="numeric"
        autocomplete="one-time-code"
        maxlength="7"
        :aria-label="t('twoStep.code.label')"
        :aria-describedby="fieldError ? ids.error : answer?.kind === 'wrong' && lockWords ? ids.help : undefined"
        :disabled="locked"
        required
      />
      <div v-if="fieldError" :id="ids.error" class="invalid-feedback">{{ fieldError }}</div>
      <div v-else-if="answer?.kind === 'wrong' && lockWords" :id="ids.help" class="form-text">{{ lockWords }}</div>
    </div>
    <button type="submit" class="btn btn-primary w-100" :disabled="busy || locked">
      {{ t("twoStep.code.verify") }}
    </button>
    <div class="d-flex flex-wrap align-items-center justify-content-between gap-2 mt-3 small">
      <button type="button" class="btn btn-link btn-sm p-0" @click="swap">
        {{ backup ? t("twoStep.code.useApp") : t("twoStep.code.useBackup") }}
      </button>
      <span class="text-body-secondary"
        >{{ t("twoStep.code.notYou") }}
        <button type="button" class="btn btn-link p-0 align-baseline bc-small-link" @click="startAgain">
          {{ t("twoStep.code.startAgain") }}
        </button></span
      >
    </div>
    <p class="small text-body-secondary d-flex gap-2 mt-3 mb-0">
      <i class="bi bi-shield-lock flex-none mt-1" aria-hidden="true"></i><span>{{ footnote }}</span>
    </p>
  </form>
</template>
