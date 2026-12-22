<!-- SPDX-License-Identifier: Apache-2.0 -->
<script setup lang="ts">
import { computed, onBeforeUnmount, reactive, ref, useId, watch } from "vue";
import { useI18n } from "vue-i18n";
import { RouterLink, useRoute } from "vue-router";

import { ApiError, errorMessage, isRefusal } from "@/api/http";
import BarePage from "@/components/BarePage.vue";
import { useLengthWords } from "@/composables/useLengthWords";
import { usePageRouter } from "@/composables/usePageRouter";
import CustomersSignIn from "@/features/signin/components/CustomersSignIn.vue";
import StaffSignInHead from "@/features/signin/components/StaffSignInHead.vue";
import TemporaryExpired from "@/features/signin/components/TemporaryExpired.vue";
import TwoStepCode from "@/features/signin/components/TwoStepCode.vue";
import { stepFor, useAdminSessionStore, type Staff } from "@/stores/adminSession";
import { timeOfDay } from "@/utils/dates";
import { safeNext } from "@/utils/links";
import { sentences } from "@/utils/lists";

// How staff get into admin: a username and a password. What the server answers decides what the page says: a wrong
// username or password gets one message that does not say which was wrong, and the lock wrong ones put on an account;
// a locked account says until when, and takes nothing more until then; and a temporary password that has expired says
// who can set a new one. The lock is Settings › Staff sign-in's, as the answer says it: the tries, and the minutes. Signing in
// goes to the page the link asked for, or to the step of signing in the session has still to take: choosing a password
// for a session opened with a temporary one, or setting two-step sign-in up.
//
// While two-step sign-in is on, the password leads to the code from the person's authenticator app, on this page, as
// the drawing has it (TwoStepCode); a session that comes back to the page before it has typed it is shown the same.
//
// The username comes filled in after a new password is chosen with a reset link (?username=), and goes on to Forgot
// your password? when one has been typed.
//
// Both fields are required, and the browser says so of an empty one before anything is sent: an empty password typed at
// a real username would count towards its lock.
//
// The drawing's line under the title is the business's name, its foot the business and the version, and under the
// card a link to the customers' sign-in: each joins when there is a business, a version and a portal to name.
const session = useAdminSessionStore();
const route = useRoute();
const router = usePageRouter();
const { t } = useI18n();
const ids = { username: useId(), password: useId(), help: useId() };

const form = reactive({ username: typeof route.query.username === "string" ? route.query.username : "", password: "" });
// Whether the page asks for the code: once a password typed right leaves the session at it, or for a session that comes
// back to the page before it has typed it. The page keeps this itself rather than following the session, which lets
// the session in the moment the code is typed right: the code stays on the page until the page goes on (goOn). A
// session that ends at the code, signed out by Start again or ended by the server, leaves nothing to type it for, and
// the form begins afresh (restart).
const typingCode = ref(session.me?.two_step.needs === "code");
watch(
  () => session.me,
  (me) => {
    if (!me && typingCode.value) {
      restart();
    }
  },
);
const forgot = computed(() => ({
  name: "admin-forgot",
  query: form.username.trim() ? { username: form.username.trim() } : {},
}));
const busy = ref(false);

type Answer =
  | { kind: "wrong"; tries: number; minutes: number }
  | { kind: "locked"; until: string; tries: number }
  | { kind: "expired"; setBy: string; setAt: string; email: string; lasts: number }
  | { kind: "other"; message: string };
const answer = ref<Answer | null>(null);

const locked = computed(() => answer.value?.kind === "locked");
const until = computed(() => (answer.value?.kind === "locked" ? timeOfDay(answer.value.until) : ""));
// The lock, in words: "After 5 wrong tries in a row, the account is locked for 15 minutes." An answer that does not say
// it says nothing of it.
const lengthWords = useLengthWords("hours", { inSentence: true });
const lockWords = computed(() => {
  const a = answer.value;
  if (a?.kind === "wrong" && a.tries > 0 && a.minutes > 0) {
    return t("signIn.wrongHelp", { tries: a.tries, length: lengthWords(`${a.minutes}m`) });
  }
  return a?.kind === "locked" && a.tries > 0 ? t("signIn.lockedWhy", { tries: a.tries }) : "";
});
const lockedRest = computed(() => sentences([lockWords.value, t("signIn.lockedRest", { time: until.value })]));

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

// detail is what the server added to its refusal under key, as words.
function detail(e: unknown, key: string): string {
  const value = e instanceof ApiError ? e.details[key] : undefined;
  return typeof value === "string" ? value : "";
}

// figure is a number the server added to its refusal under key, or 0.
function figure(e: unknown, key: string): number {
  const value = e instanceof ApiError ? e.details[key] : undefined;
  return typeof value === "number" ? value : 0;
}

async function signIn(): Promise<void> {
  busy.value = true;
  answer.value = null;
  try {
    const me = await session.signIn(form.username.trim(), form.password);
    form.password = "";
    typingCode.value = me.two_step.needs === "code";
    await goOn(me);
  } catch (e) {
    if (isRefusal(e, "invalid_credentials")) {
      form.password = "";
      answer.value = { kind: "wrong", tries: figure(e, "tries"), minutes: figure(e, "minutes") };
    } else if (isRefusal(e, "account_locked")) {
      answer.value = { kind: "locked", until: detail(e, "until"), tries: figure(e, "tries") };
      lockUntil(detail(e, "until"));
    } else if (isRefusal(e, "temporary_password_expired")) {
      answer.value = {
        kind: "expired",
        setBy: detail(e, "set_by"),
        setAt: detail(e, "set_at"),
        email: detail(e, "email"),
        lasts: figure(e, "minutes"),
      };
    } else {
      answer.value = { kind: "other", message: errorMessage(e) };
    }
  } finally {
    busy.value = false;
  }
}

// goOn leaves the page once signing in is done but for the steps other pages take; the code is typed here.
async function goOn(me: Staff): Promise<void> {
  const step = stepFor(me);
  if (step !== "admin-sign-in") {
    await router.replace(step ? { name: step } : safeNext(route.query.next));
  }
}

// Back from an expired temporary password, to sign in afresh.
function back(): void {
  answer.value = null;
  form.password = "";
}

// Signed out at the code, as by somebody who was not who the password said, to sign in afresh.
function restart(): void {
  typingCode.value = false;
  answer.value = null;
  form.username = "";
  form.password = "";
}
</script>

<template>
  <BarePage foot="business">
    <div class="card bc-bare-card">
      <div class="card-body">
        <template v-if="typingCode">
          <StaffSignInHead />
          <TwoStepCode @in="goOn" />
        </template>
        <TemporaryExpired
          v-else-if="answer?.kind === 'expired'"
          :username="form.username.trim()"
          :set-by="answer.setBy"
          :set-at="answer.setAt"
          :email="answer.email"
          :lasts="answer.lasts"
          @back="back"
        />
        <form v-else @submit.prevent="signIn">
          <StaffSignInHead />
          <div
            v-if="answer?.kind === 'wrong'"
            class="alert alert-danger d-flex gap-2 align-items-start mb-3"
            role="alert"
          >
            <i class="bi bi-exclamation-octagon-fill flex-none mt-1" aria-hidden="true"></i>
            <div class="flex-grow-1 min-w-0">
              <b>{{ t("signIn.wrongLead") }}</b> {{ t("signIn.wrongRest") }}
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
            <label class="form-label" :for="ids.username">{{ t("signIn.username") }}</label>
            <input
              :id="ids.username"
              v-model="form.username"
              class="form-control"
              :placeholder="t('signIn.usernamePlaceholder')"
              autocomplete="username"
              autocapitalize="none"
              spellcheck="false"
              :disabled="locked"
              required
            />
          </div>
          <div class="mb-3">
            <label class="form-label" :for="ids.password">{{ t("signIn.password") }}</label>
            <input
              :id="ids.password"
              v-model="form.password"
              type="password"
              class="form-control"
              :class="{ 'is-invalid': answer?.kind === 'wrong' }"
              autocomplete="current-password"
              :aria-describedby="answer?.kind === 'wrong' && lockWords ? ids.help : undefined"
              :disabled="locked"
              required
            />
            <div v-if="answer?.kind === 'wrong' && lockWords" :id="ids.help" class="form-text">{{ lockWords }}</div>
          </div>
          <button type="submit" class="btn btn-primary w-100" :disabled="busy || locked">
            {{ t("signIn.submit") }}
          </button>
          <p class="small text-center mt-3 mb-0">
            <RouterLink :to="forgot">{{ t("signIn.forgot") }}</RouterLink>
          </p>
        </form>
      </div>
    </div>
    <CustomersSignIn />
  </BarePage>
</template>
