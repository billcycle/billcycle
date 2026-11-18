<!-- SPDX-License-Identifier: Apache-2.0 -->
<script setup lang="ts">
import { computed, onBeforeUnmount, ref, useId, watch } from "vue";
import { Translation, useI18n } from "vue-i18n";
import { useRoute } from "vue-router";

import { ApiError, errorMessage, isRefusal, refusedField } from "@/api/http";
import BarePage from "@/components/BarePage.vue";
import EntryHead from "@/components/EntryHead.vue";
import { useLengthWords } from "@/composables/useLengthWords";
import { usePageRouter } from "@/composables/usePageRouter";
import { usePageToasts } from "@/composables/usePageToasts";
import { usePortalLengths } from "@/composables/usePortalLengths";
import { askLink } from "@/features/portal-signin/api";
import { noteAsked } from "@/features/portal-signin/asked";
import { useBusinessStore } from "@/stores/business";
import { usePortalSessionStore } from "@/stores/portalSession";
import { timeOfDay } from "@/utils/dates";
import { safeNext } from "@/utils/links";

// How a customer's contact signs in to the portal: with a link emailed to them, which works once within as long as
// Settings › Customer portal says, and needs nothing remembered, or with a password, if they chose one. The page has
// three states, as the drawing does, at one address: the email to send a link to, the email and a password, and Link
// sent.
//
// Link sent never says whether the address has an account, as the server does not: the page cannot be used to find out
// who is a customer. Send it again asks again for the same address, which the server bounds as it bounds any ask. Each
// ask leaves a mark in the browser, so that the link signs in at once when it is opened here (asked.ts).
//
// A link that no longer works opens this page as /sign-in?link=expired, with the address it went to, when the server
// said it, in the history entry rather than the address bar (PortalLinkView): the warning says so, and the address is
// filled in, so that a new link is one click away. An invitation that has run out is said to be one, with the week it
// works for, since the contact did not ask for it and may not know what a sign-in link is.
//
// A wrong password gets one message that does not say which of the two was wrong; five in a row lock the password, and
// the page says until when, and takes no password until then, while an emailed link still works; an archived customer is
// told the account is closed, which the server says only to somebody who typed the right password. None of these is
// drawn: they are drawn as staff's sign-in draws its own. Signing in with a password goes to the page the link asked for
// (?next=), or to the overview.
//
// The line under the title says "to see and pay your invoices", as drawn, while customers can pay online: a way to pay
// goes through a provider that takes payments, and Settings › Customer portal lets them pay (can_pay). While they
// cannot, it says only "to see your invoices".
//
// "Keep me signed in on this device", which the drawing has not, goes above the button in both ways in: ticked, the
// device the link opens, or the one the password is typed on, stays signed in as long as Settings › Customer portal
// keeps one; unticked, until the browser closes, or a working day at the most. Send it again asks as the first ask did.
//
// While Settings › Customer portal takes no passwords, the page leaves the way in with one out, and the emailed link is
// the only way in; a password typed on a page opened before is refused, and the page then says why, as the server does,
// and asks for the settings again.
const route = useRoute();
const router = usePageRouter();
const session = usePortalSessionStore();
const business = useBusinessStore();
const toasts = usePageToasts();
const { t } = useI18n();
const lengthWords = useLengthWords();
const lengths = usePortalLengths();
const ids = { email: useId(), password: useId(), emailError: useId(), remember: useId() };

const name = computed(() => business.facts?.name ?? "");
// lead is the line under the title: nothing until the server has said, whose invoices once the business has a name,
// and paying them while customers can.
const lead = computed(() => {
  if (business.facts === null) {
    return "";
  }
  if (business.facts.can_pay) {
    return name.value ? t("portalSignIn.leadPay", { business: name.value }) : t("portalSignIn.leadPayNoName");
  }
  return name.value ? t("portalSignIn.lead", { business: name.value }) : t("portalSignIn.leadNoName");
});
const passwords = computed(() => business.portal.passwords);
watch(passwords, (on) => {
  if (!on && mode.value === "password") {
    mode.value = "email";
  }
});

type Mode = "email" | "password" | "sent";
const mode = ref<Mode>("email");
// expired is set while the page says the link that opened it had run out, until a new one is asked for.
const expired = ref(route.query.link === "expired");
const remembered = router.options.history.state.email;
const email = ref(expired.value && typeof remembered === "string" ? remembered : "");
const invitation = expired.value && router.options.history.state.invited === true;
const password = ref("");
const remember = ref(false);
const busy = ref(false);
// sent is the address a link was last asked for, how long it works, and whether it keeps the device it opens on signed
// in.
const sent = ref<{ email: string; minutes: number; remember: boolean } | null>(null);

type Problem =
  | { kind: "wrong" }
  | { kind: "locked"; until: string }
  | { kind: "closed" }
  | { kind: "field"; message: string }
  | { kind: "other"; message: string };
const problem = ref<Problem | null>(null);

const locked = computed(() => problem.value?.kind === "locked");
const until = computed(() => (problem.value?.kind === "locked" ? timeOfDay(problem.value.until) : ""));

// A lock lifts by itself at its time, and the password is taken again then.
let unlock = 0;
function lockUntil(when: string): void {
  window.clearTimeout(unlock);
  unlock = window.setTimeout(
    () => {
      if (problem.value?.kind === "locked") {
        problem.value = null;
      }
    },
    Math.max(0, new Date(when).getTime() - Date.now()),
  );
}
onBeforeUnmount(() => window.clearTimeout(unlock));

// The address bar loses ?link=expired once the page no longer says so, and keeps where signing in goes.
function forgetExpired(): void {
  if (expired.value) {
    expired.value = false;
    const query = { ...route.query };
    delete query.link;
    void router.replace({ query });
  }
}

// sendLink asks for a link to the address typed, from the first state, or from the password's two ways to a link.
async function sendLink(): Promise<void> {
  busy.value = true;
  problem.value = null;
  const to = email.value.trim();
  try {
    const asked = await askLink(to, remember.value);
    noteAsked(to, asked.minutes);
    sent.value = { email: to, minutes: asked.minutes, remember: remember.value };
    mode.value = "sent";
    password.value = "";
    forgetExpired();
  } catch (e) {
    problem.value =
      refusedField(e) === "email"
        ? { kind: "field", message: errorMessage(e) }
        : { kind: "other", message: errorMessage(e) };
  } finally {
    busy.value = false;
  }
}

async function sendAgain(): Promise<void> {
  if (!sent.value) {
    return;
  }
  busy.value = true;
  problem.value = null;
  try {
    const asked = await askLink(sent.value.email, sent.value.remember);
    noteAsked(sent.value.email, asked.minutes);
    toasts.success(t("portalSignIn.sentAgain"));
  } catch (e) {
    problem.value = { kind: "other", message: errorMessage(e) };
  } finally {
    busy.value = false;
  }
}

// detail is what the server added to its refusal under key, as words.
function detail(e: unknown, key: string): string {
  const value = e instanceof ApiError ? e.details[key] : undefined;
  return typeof value === "string" ? value : "";
}

async function signIn(): Promise<void> {
  busy.value = true;
  problem.value = null;
  try {
    const { choose } = await session.signInWithPassword(email.value.trim(), password.value, remember.value);
    // Somebody who signs in for several customers chooses which to open first, and goes on to the page asked for
    // after, when they keep the one opened.
    const next = safeNext(route.query.next);
    await router.replace(choose ? { name: "portal-accounts", query: next === "/" ? {} : { next } } : next);
  } catch (e) {
    if (isRefusal(e, "invalid_credentials")) {
      password.value = "";
      problem.value = { kind: "wrong" };
    } else if (isRefusal(e, "account_locked")) {
      problem.value = { kind: "locked", until: detail(e, "until") };
      lockUntil(detail(e, "until"));
    } else if (isRefusal(e, "forbidden")) {
      problem.value = { kind: "closed" };
    } else if (isRefusal(e, "turned_off")) {
      password.value = "";
      problem.value = { kind: "other", message: errorMessage(e) };
      await business.refresh();
    } else {
      problem.value = { kind: "other", message: errorMessage(e) };
    }
  } finally {
    busy.value = false;
  }
}

function submit(): void {
  void (mode.value === "password" ? signIn() : sendLink());
}

function usePassword(): void {
  mode.value = "password";
  problem.value = null;
  forgetExpired();
}

// Use a different email starts afresh.
function otherEmail(): void {
  mode.value = "email";
  email.value = "";
  sent.value = null;
  problem.value = null;
}
</script>

<template>
  <BarePage>
    <div class="card bc-bare-card">
      <div class="card-body">
        <template v-if="mode === 'sent' && sent">
          <EntryHead icon="envelope-check" tone="primary" :title="t('portalSignIn.sentTitle')" />
          <Translation :keypath="name ? 'portalSignIn.sentBody' : 'portalSignIn.sentBodyNoName'" tag="p" scope="global">
            <template #email>
              <b class="text-break">{{ sent.email }}</b>
            </template>
            <template #business>{{ name }}</template>
            <template #length>{{ lengthWords(`${sent.minutes}m`) }}</template>
          </Translation>
          <p class="small text-body-secondary">{{ t("portalSignIn.sentMore") }}</p>
          <div v-if="problem" class="alert alert-danger d-flex gap-2 align-items-start mb-3" role="alert">
            <i class="bi bi-exclamation-octagon-fill flex-none mt-1" aria-hidden="true"></i>
            <div class="flex-grow-1 min-w-0">{{ problem.kind === "other" ? problem.message : "" }}</div>
          </div>
          <div class="d-grid gap-2">
            <button type="button" class="btn btn-outline-secondary" :disabled="busy" @click="sendAgain">
              {{ t("portalSignIn.sendAgain") }}
            </button>
            <button type="button" class="btn btn-link" @click="otherEmail">{{ t("portalSignIn.otherEmail") }}</button>
          </div>
        </template>
        <form v-else novalidate @submit.prevent="submit">
          <h1 class="h2 mb-1">{{ t("portalSignIn.title") }}</h1>
          <p class="bc-whose text-body-secondary mb-4">{{ lead }}</p>
          <div v-if="expired" class="alert alert-warning d-flex gap-2 align-items-start mb-3" role="alert">
            <i class="bi bi-exclamation-triangle-fill flex-none mt-1" aria-hidden="true"></i>
            <div class="flex-grow-1 min-w-0">
              <template v-if="invitation">
                <b>{{ t("portalSignIn.invitationExpiredLead") }}</b> {{ t("portalSignIn.invitationExpiredRest") }}
              </template>
              <template v-else>
                <b>{{ t("portalSignIn.expiredLead") }}</b>
                {{ t("portalSignIn.expiredRest", { length: lengths.linkFor.value }) }}
              </template>
            </div>
          </div>
          <div
            v-if="problem?.kind === 'wrong' || problem?.kind === 'closed'"
            class="alert alert-danger d-flex gap-2 align-items-start mb-3"
            role="alert"
          >
            <i class="bi bi-exclamation-octagon-fill flex-none mt-1" aria-hidden="true"></i>
            <div class="flex-grow-1 min-w-0">
              <template v-if="problem.kind === 'wrong'">
                <b>{{ t("portalSignIn.wrongLead") }}</b> {{ t("portalSignIn.wrongRest") }}
              </template>
              <template v-else>
                <b>{{ t("portalSignIn.closedLead") }}</b> {{ t("portalSignIn.closedRest") }}
              </template>
            </div>
          </div>
          <div v-else-if="locked" class="alert alert-warning d-flex gap-2 align-items-start mb-3" role="alert">
            <i class="bi bi-exclamation-triangle-fill flex-none mt-1" aria-hidden="true"></i>
            <div class="flex-grow-1 min-w-0">
              <b>{{ t("portalSignIn.lockedLead") }}</b> {{ t("portalSignIn.lockedRest", { time: until }) }}
            </div>
          </div>
          <div
            v-else-if="problem?.kind === 'other'"
            class="alert alert-danger d-flex gap-2 align-items-start mb-3"
            role="alert"
          >
            <i class="bi bi-exclamation-octagon-fill flex-none mt-1" aria-hidden="true"></i>
            <div class="flex-grow-1 min-w-0">{{ problem.message }}</div>
          </div>
          <div class="mb-3">
            <label class="form-label" :for="ids.email">{{ t("portalSignIn.email") }}</label>
            <input
              :id="ids.email"
              v-model="email"
              type="email"
              class="form-control"
              :class="{ 'is-invalid': problem?.kind === 'field' }"
              :placeholder="t('portalSignIn.emailPlaceholder')"
              :autocomplete="mode === 'password' ? 'username' : 'email'"
              autocapitalize="none"
              spellcheck="false"
              :aria-describedby="problem?.kind === 'field' ? ids.emailError : undefined"
            />
            <div v-if="problem?.kind === 'field'" :id="ids.emailError" class="invalid-feedback">
              {{ problem.message }}
            </div>
          </div>
          <template v-if="mode === 'password'">
            <div class="mb-2">
              <label class="form-label" :for="ids.password">{{ t("portalSignIn.password") }}</label>
              <input
                :id="ids.password"
                v-model="password"
                type="password"
                class="form-control"
                :class="{ 'is-invalid': problem?.kind === 'wrong' }"
                autocomplete="current-password"
                :disabled="locked"
              />
            </div>
            <p class="small mb-3">
              <button
                type="button"
                class="btn btn-link btn-sm p-0 border-0 align-baseline"
                :disabled="busy"
                @click="sendLink"
              >
                {{ t("portalSignIn.forgot") }}
              </button>
            </p>
            <div class="form-check mb-3">
              <input :id="ids.remember" v-model="remember" class="form-check-input" type="checkbox" />
              <label class="form-check-label" :for="ids.remember">{{ t("portalSignIn.remember") }}</label>
            </div>
            <button type="submit" class="btn btn-primary w-100" :disabled="busy || locked">
              {{ t("portalSignIn.submit") }}
            </button>
            <div class="d-flex align-items-center gap-3 my-3 small text-body-secondary" aria-hidden="true">
              <hr class="flex-grow-1 m-0" />
              <span>{{ t("portalSignIn.or") }}</span>
              <hr class="flex-grow-1 m-0" />
            </div>
            <button type="button" class="btn btn-outline-secondary w-100" :disabled="busy" @click="sendLink">
              {{ t("portalSignIn.linkInstead") }}
            </button>
          </template>
          <template v-else>
            <div class="form-check mb-3">
              <input :id="ids.remember" v-model="remember" class="form-check-input" type="checkbox" />
              <label class="form-check-label" :for="ids.remember">{{ t("portalSignIn.remember") }}</label>
            </div>
            <button type="submit" class="btn btn-primary w-100" :disabled="busy">
              {{ expired ? t("portalSignIn.sendNewLink") : t("portalSignIn.sendLink") }}
            </button>
            <template v-if="passwords">
              <div class="d-flex align-items-center gap-3 my-3 small text-body-secondary" aria-hidden="true">
                <hr class="flex-grow-1 m-0" />
                <span>{{ t("portalSignIn.or") }}</span>
                <hr class="flex-grow-1 m-0" />
              </div>
              <button type="button" class="btn btn-outline-secondary w-100" @click="usePassword">
                {{ t("portalSignIn.withPassword") }}
              </button>
            </template>
            <p class="small text-body-secondary d-flex gap-2 mt-4 mb-0">
              <i class="bi bi-info-circle flex-none mt-1" aria-hidden="true"></i>
              <span>{{ t("portalSignIn.fromEmail") }}</span>
            </p>
          </template>
        </form>
      </div>
    </div>
  </BarePage>
</template>
