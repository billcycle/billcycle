<!-- SPDX-License-Identifier: Apache-2.0 -->
<script setup lang="ts">
import { computed, onMounted, ref, useId, watch, type WritableComputedRef } from "vue";
import { I18nT, useI18n } from "vue-i18n";
import { RouterLink } from "vue-router";

import SettingsSection from "@/components/SettingsSection.vue";
import { useLengthWords } from "@/composables/useLengthWords";
import { useLoad } from "@/composables/useLoad";
import { usePageToasts } from "@/composables/usePageToasts";
import { useStaffLengths } from "@/composables/useStaffLengths";
import { getSignInFacts, type Setting, type Value } from "@/features/settings/api";
import DirectorySection from "@/features/settings/components/DirectorySection.vue";
import SaveBar from "@/features/settings/components/SaveBar.vue";
import SettingRow from "@/features/settings/components/SettingRow.vue";
import SettingsPage from "@/features/settings/components/SettingsPage.vue";
import { useDirectoryWords } from "@/features/settings/composables/useDirectoryWords";
import { useSettingsForm } from "@/features/settings/composables/useSettingsForm";
import { useAdminSessionStore } from "@/stores/adminSession";

// Settings › Staff sign-in: how staff sign in to admin. The directory is Active Directory, or another LDAP directory,
// whose people sign in with its passwords, their groups giving their role (DirectorySection). Local accounts are the
// passwords BillCycle keeps: the fewest characters a new one may have, whether a common one is refused, the lock wrong
// ones put on an account, and how long a reset link works; they always work, so admin can be reached when the directory
// is down. Two-step sign-in asks every member of staff, or none, for a code from an authenticator app after the
// password, with how many have set it up, counted from the team. Sessions are how long a sign-in lasts, unused and at
// the most. Every setting asks for the password typed lately, which each section says once, beside its title, as
// drawn. Admins change them (settings.team), as they change who is on the team; the other roles that may see settings
// see them.
//
// While the directory is on, saving a change to it tries the directory first, and saves only when it answers, which
// the bar says.
//
// The rows of how BillCycle always works are words, as drawn: one form for everyone, a password reset by an emailed link,
// temporary passwords, and the password asked for again before a sensitive change. How long a temporary password works
// and how long a typed password counts are the server's (the session's rules), as on every page that says them.
//
// Each figure is a text box with a numeric keypad, as every number typed in BillCycle is, holding what is typed: what
// does not read as a whole number is sent as typed, for the server to say what is wrong with it beside its row. The
// lengths are chosen from those the server offers, said in hours at the most, as drawn ("24 hours"). Wrong passwords is
// one row of two settings, the tries and the minutes, changed when either is.
//
// The drawing's links to the sign-in form, under Usernames and Ask for a code, are left out: they would lead whoever
// follows them, signed in, straight back to Home.
//
// What the page says beside its settings is read apart, once, and again when a save changes the directory's
// certificate or its groups (facts): the Directory section's certificate and who signed in with each group's role, and
// Two-step sign-in's count.
const LOCK = ["lock_tries", "lock_minutes"];
// The directory's settings, which a save tries the directory with while it is on. The bind account is one row, and so
// is where people are.
const DIRECTORY = [
  "directory",
  "directory_servers",
  "directory_ca",
  "bind_dn",
  "bind_password",
  "base_dn",
  "user_filter",
  "directory_groups",
];
const ONE_ROW: Record<string, string> = {
  lock_minutes: "lock_tries",
  bind_password: "bind_dn",
  user_filter: "base_dn",
};
// The settings with a row here; a refusal that names another is said above the bar.
const ROWS = [
  ...DIRECTORY,
  "password_length",
  "refuse_common",
  ...LOCK,
  "reset_link_lasts",
  "two_step",
  "idle_after",
  "session_lasts",
];

type Get = (name: string) => Value | null | undefined;

const { t } = useI18n();
const session = useAdminSessionStore();
const toasts = usePageToasts();
const form = useSettingsForm("signin");
const { values, settings, refused } = form;
const ids = { common: useId(), local: useId(), twoStep: useId() };
onMounted(() => void form.load());

const canChange = computed(() => session.can("settings.team"));
const { serversNamed } = useDirectoryWords();
const lengthWords = useLengthWords("hours");
const minutesSaid = (n: number): string => lengthWords(`${n}m`);

const refuseCommon = computed({
  get: () => values.refuse_common === true,
  set: (on: boolean) => (values.refuse_common = on),
});
const twoStep = computed({
  get: () => values.two_step === true,
  set: (on: boolean) => (values.two_step = on),
});

const facts = useLoad(() => getSignInFacts());
watch(
  () => [settings.value.directory_ca?.value, settings.value.directory_groups?.value],
  () => void facts.load(),
  { immediate: true },
);
// The staff who can sign in, and how many of them have set two-step sign-in up: nothing until the facts are read.
const twoStepCount = computed(() => facts.data.value?.two_step ?? null);
// lengthOf is a length's setting as its select holds it.
function lengthOf(name: string): WritableComputedRef<string> {
  return computed({
    get: () => String(values[name] ?? ""),
    set: (v: string) => (values[name] = v),
  });
}
const resetLinks = lengthOf("reset_link_lasts");
const idle = lengthOf("idle_after");
const longest = lengthOf("session_lasts");
const choicesOf = (name: string): string[] => settings.value[name]?.choices ?? [];

// boxOf is a figure's box: it holds what is typed, and the setting what that reads as, or the text itself when it reads
// as no whole number. What changes the setting otherwise fills the box afresh, and so does a save.
const wholeTyped = (v: Value | null | undefined): string => String(Number(v ?? 0));
const wholeRead = (s: string): number | null => (/^\d+$/.test(s.trim()) ? Number(s.trim()) : null);
const refills: (() => void)[] = [];
function boxOf(name: string): WritableComputedRef<string> {
  const box = ref("");
  refills.push(() => (box.value = wholeTyped(values[name])));
  watch(
    () => values[name],
    (v) => {
      if (wholeRead(box.value) !== v) {
        box.value = wholeTyped(v);
      }
    },
    { immediate: true },
  );
  return computed({
    get: () => box.value,
    set: (s: string) => {
      box.value = s;
      values[name] = wholeRead(s) ?? s;
    },
  });
}
const length = boxOf("password_length");
const tries = boxOf("lock_tries");
const minutes = boxOf("lock_minutes");

// The settings in words, as the source lines say them: "12 characters", "on", "lock for 15 minutes after 5",
// "1 hour".
const whole = (v: Value | null | undefined): number => Number(v ?? 0);
const charactersSaid = (v: Value | null | undefined): string =>
  t("signinSettings.charactersSaid", { n: whole(v) }, whole(v));
const onOff = (v: Value | null | undefined): string => (v === true ? t("signinSettings.on") : t("signinSettings.off"));
const lockSaid = (v: Get): string =>
  t("signinSettings.lockSaid", { length: minutesSaid(whole(v("lock_minutes"))), tries: whole(v("lock_tries")) });
const lengthSaid = (v: Value | null | undefined): string => lengthWords(String(v ?? ""));

// rowOf is what a row shows of its settings: where their values came from, whether one is changed and not saved, and
// what the server refused in them. A row of two settings is changed when either is, and set by whoever last changed
// one of them; said puts the row's settings in words, as saved and as by default.
function rowOf(names: string[], said: (v: Get) => string) {
  const all = names.map((n) => settings.value[n]).filter((s): s is Setting => !!s);
  const first = settings.value[names[0] ?? ""];
  const changed =
    all
      .map((s) => s.changed)
      .filter((c) => c !== null)
      .sort((a, b) => b.at.localeCompare(a.at))[0] ?? null;
  return {
    setting: first ? { ...first, changed, pinned: all.find((s) => s.pinned)?.pinned ?? "" } : null,
    dirty: names.some((n) => form.isDirty(n)),
    was: said((n) => settings.value[n]?.value),
    byDefault: said((n) => settings.value[n]?.default),
    error: names.includes(refused.setting) ? refused.message : "",
  };
}
const lengthRow = computed(() => rowOf(["password_length"], (v) => charactersSaid(v("password_length"))));
const commonRow = computed(() => rowOf(["refuse_common"], (v) => onOff(v("refuse_common"))));
const twoStepRow = computed(() => rowOf(["two_step"], (v) => onOff(v("two_step"))));
const lockRow = computed(() => rowOf(LOCK, lockSaid));
const lengthsRow = (name: string) => computed(() => rowOf([name], (v) => lengthSaid(v(name))));
const resetLinksRow = lengthsRow("reset_link_lasts");
const idleRow = lengthsRow("idle_after");
const longestRow = lengthsRow("session_lasts");
const resetAll = (names: string[]): void => names.forEach((n) => form.reset(n));

// How long a temporary password works, and a typed password counts, as the server says.
const { temporaryFor, recentFor } = useStaffLengths();

// What the bar counts is rows, as the person changed them: the lock's tries and minutes are one change.
const changes = computed(() => new Set(form.dirty.value.map((n) => ONE_ROW[n] ?? n)).size);
const unplaced = computed(() => (refused.message && !ROWS.includes(refused.setting) ? refused.message : ""));
// While the directory is on, the bar says that saving tries it first; turning it off saves at once.
const directoryOn = computed(() => values.directory === true);
const directoryTried = computed(() => directoryOn.value && DIRECTORY.some((n) => form.isDirty(n)));
// A Test that a server did not answer as a sign-in needs holds Save while the settings stay as tested.
const directoryBlocked = ref(false);

async function submit(): Promise<void> {
  if (!canChange.value || form.busy.value || changes.value === 0 || directoryBlocked.value) {
    return;
  }
  if (await form.save()) {
    refills.forEach((r) => r());
    const answered = form.answered.value;
    toasts.success(
      answered.length
        ? t("signinSettings.savedAnswered", { servers: serversNamed(answered) })
        : t("settings.save.saved"),
    );
    // The pages that say the rules take them from the session, which is read again to have them as saved.
    void session.reread().catch(() => undefined);
  }
}
</script>

<template>
  <SettingsPage :title="t('settings.signin')" :sub="t('signinSettings.sub')" :health="form.health.value">
    <div v-if="form.loadError.value" class="alert alert-danger" role="alert">{{ form.loadError.value }}</div>
    <form v-if="form.ready.value" novalidate @submit.prevent="submit">
      <fieldset :disabled="!canChange">
        <DirectorySection v-model:blocked="directoryBlocked" :form="form" :facts="facts.data.value" />
        <SettingsSection :title="t('signinSettings.local')" :sub="t('signinSettings.localSub')" recent>
          <SettingRow :title="t('signinSettings.usernames')" :help="t('signinSettings.usernamesHelp')">
            <span class="d-inline-flex align-items-center gap-2">
              <i class="bi bi-check-circle-fill text-success" aria-hidden="true"></i>{{ t("signinSettings.oneForm") }}
            </span>
            <template #source>
              <span>{{ t("signinSettings.always") }}</span>
            </template>
          </SettingRow>
          <SettingRow :title="t('signinSettings.allowLocal')">
            <div class="form-check form-switch">
              <input :id="ids.local" class="form-check-input" type="checkbox" role="switch" checked disabled />
              <label class="form-check-label" :for="ids.local">{{ t("signinSettings.localSwitch") }}</label>
            </div>
            <template #source>
              <span>{{ t("signinSettings.localAlways") }}</span>
            </template>
          </SettingRow>
          <SettingRow
            v-slot="c"
            v-bind="lengthRow"
            :title="t('signinSettings.length')"
            @reset="form.reset('password_length')"
          >
            <div class="bc-signin-length">
              <div class="input-group">
                <input
                  v-model="length"
                  class="form-control text-end"
                  :class="{ 'is-invalid': c.invalid }"
                  inputmode="numeric"
                  autocomplete="off"
                  :aria-label="t('signinSettings.lengthLabel')"
                  :aria-describedby="c.describedby"
                />
                <span class="input-group-text">{{ t("signinSettings.characters") }}</span>
              </div>
            </div>
          </SettingRow>
          <SettingRow
            v-slot="c"
            v-bind="commonRow"
            :title="t('signinSettings.common')"
            :help="t('signinSettings.commonHelp')"
            @reset="form.reset('refuse_common')"
          >
            <div class="form-check form-switch">
              <input
                :id="ids.common"
                v-model="refuseCommon"
                class="form-check-input"
                type="checkbox"
                role="switch"
                :aria-describedby="c.describedby"
              />
              <label class="form-check-label" :for="ids.common">{{ t("signinSettings.commonSwitch") }}</label>
            </div>
          </SettingRow>
          <SettingRow
            v-slot="c"
            v-bind="lockRow"
            :title="t('signinSettings.wrong')"
            :help="t('signinSettings.wrongHelp')"
            @reset="resetAll(LOCK)"
          >
            <div class="row g-2">
              <div class="col-6">
                <div class="input-group">
                  <span class="input-group-text">{{ t("signinSettings.after") }}</span>
                  <input
                    v-model="tries"
                    class="form-control text-end"
                    :class="{ 'is-invalid': refused.setting === 'lock_tries' }"
                    inputmode="numeric"
                    autocomplete="off"
                    :aria-label="t('signinSettings.triesLabel')"
                    :aria-describedby="c.describedby"
                  />
                  <span class="input-group-text">{{ t("signinSettings.tries") }}</span>
                </div>
              </div>
              <div class="col-6">
                <div class="input-group">
                  <span class="input-group-text">{{ t("signinSettings.lock") }}</span>
                  <input
                    v-model="minutes"
                    class="form-control text-end"
                    :class="{ 'is-invalid': refused.setting === 'lock_minutes' }"
                    inputmode="numeric"
                    autocomplete="off"
                    :aria-label="t('signinSettings.minutesLabel')"
                    :aria-describedby="c.describedby"
                  />
                  <span class="input-group-text">{{ t("signinSettings.minutes") }}</span>
                </div>
              </div>
            </div>
          </SettingRow>
          <SettingRow
            v-slot="c"
            v-bind="resetLinksRow"
            :title="t('signinSettings.resetLinks')"
            :help="t('signinSettings.resetLinksHelp')"
            @reset="form.reset('reset_link_lasts')"
          >
            <div class="bc-signin-select">
              <select
                v-model="resetLinks"
                class="form-select"
                :class="{ 'is-invalid': c.invalid }"
                :aria-label="t('signinSettings.resetLinks')"
                :aria-describedby="c.describedby"
              >
                <option v-for="l in choicesOf('reset_link_lasts')" :key="l" :value="l">{{ lengthWords(l) }}</option>
              </select>
            </div>
          </SettingRow>
          <SettingRow :title="t('signinSettings.resetting')">
            <template #help>
              <I18nT keypath="signinSettings.resettingHelp" scope="global">
                <template #team>
                  <RouterLink :to="{ name: 'admin-settings-team' }">{{ t("signinSettings.team") }}</RouterLink>
                </template>
              </I18nT>
            </template>
            <span class="d-inline-flex align-items-center gap-2">
              <i class="bi bi-check-circle-fill text-success" aria-hidden="true"></i
              >{{ t("signinSettings.emailedLink") }}
            </span>
            <template #source>
              <span>{{ t("signinSettings.always") }}</span>
            </template>
          </SettingRow>
          <SettingRow :title="t('signinSettings.temporary')">
            <template #help>
              <I18nT keypath="signinSettings.temporaryHelp" scope="global">
                <template #team>
                  <RouterLink :to="{ name: 'admin-settings-team' }">{{ t("signinSettings.team") }}</RouterLink>
                </template>
                <template #length>{{ temporaryFor }}</template>
              </I18nT>
            </template>
            <span class="d-inline-flex align-items-center gap-2">
              <i class="bi bi-check-circle-fill text-success" aria-hidden="true"></i>{{ t("signinSettings.alwaysOn") }}
            </span>
            <template #source>
              <span>{{ t("signinSettings.alwaysSource") }}</span>
            </template>
          </SettingRow>
        </SettingsSection>

        <SettingsSection :title="t('signinSettings.twoStep.title')" :sub="t('signinSettings.twoStep.sub')" recent>
          <SettingRow
            v-slot="c"
            v-bind="twoStepRow"
            :title="t('signinSettings.twoStep.ask')"
            :help="t('signinSettings.twoStep.askHelp')"
            @reset="form.reset('two_step')"
          >
            <div class="form-check form-switch">
              <input
                :id="ids.twoStep"
                v-model="twoStep"
                class="form-check-input"
                type="checkbox"
                role="switch"
                :aria-describedby="c.describedby"
              />
              <label class="form-check-label" :for="ids.twoStep">{{ t("signinSettings.twoStep.switch") }}</label>
            </div>
          </SettingRow>
          <SettingRow :title="t('signinSettings.twoStep.setUp')">
            <template #help>
              <I18nT keypath="signinSettings.twoStep.setUpHelp" scope="global">
                <template #profile>
                  <RouterLink :to="{ name: 'admin-profile' }">{{ t("signinSettings.twoStep.profile") }}</RouterLink>
                </template>
              </I18nT>
            </template>
            <span v-if="twoStepCount">
              <I18nT keypath="signinSettings.twoStep.count" scope="global">
                <template #counted>
                  <span class="fw-semibold">{{
                    t("signinSettings.twoStep.counted", { setUp: twoStepCount.set_up, of: twoStepCount.of })
                  }}</span>
                </template>
              </I18nT>
              <span class="text-body-secondary">
                ·
                <RouterLink :to="{ name: 'admin-settings-team' }">{{ t("signinSettings.team") }}</RouterLink>
              </span>
            </span>
            <template #source>
              <span>{{ t("signinSettings.twoStep.countedFrom") }}</span>
            </template>
          </SettingRow>
          <SettingRow :title="t('signinSettings.twoStep.lost')" :help="t('signinSettings.twoStep.lostHelp')">
            <span class="d-inline-flex align-items-center gap-2">
              <i class="bi bi-check-circle-fill text-success" aria-hidden="true"></i
              >{{ t("signinSettings.twoStep.byAdmin") }}
            </span>
            <template #source>
              <span>{{ t("signinSettings.always") }}</span>
            </template>
          </SettingRow>
        </SettingsSection>

        <SettingsSection :title="t('signinSettings.sessions')" recent>
          <SettingRow v-slot="c" v-bind="idleRow" :title="t('signinSettings.idle')" @reset="form.reset('idle_after')">
            <div class="bc-signin-select">
              <select
                v-model="idle"
                class="form-select"
                :class="{ 'is-invalid': c.invalid }"
                :aria-label="t('signinSettings.idle')"
                :aria-describedby="c.describedby"
              >
                <option v-for="l in choicesOf('idle_after')" :key="l" :value="l">{{ lengthWords(l) }}</option>
              </select>
            </div>
          </SettingRow>
          <SettingRow
            v-slot="c"
            v-bind="longestRow"
            :title="t('signinSettings.longest')"
            @reset="form.reset('session_lasts')"
          >
            <div class="bc-signin-select">
              <select
                v-model="longest"
                class="form-select"
                :class="{ 'is-invalid': c.invalid }"
                :aria-label="t('signinSettings.longest')"
                :aria-describedby="c.describedby"
              >
                <option v-for="l in choicesOf('session_lasts')" :key="l" :value="l">{{ lengthWords(l) }}</option>
              </select>
            </div>
          </SettingRow>
          <SettingRow
            :title="t('signinSettings.sensitive')"
            :help="t('signinSettings.sensitiveHelp', { length: recentFor })"
          >
            <span class="d-inline-flex align-items-center gap-2">
              <i class="bi bi-check-circle-fill text-success" aria-hidden="true"></i>{{ t("signinSettings.alwaysOn") }}
            </span>
            <template #source>
              <span>{{ t("signinSettings.alwaysSource") }}</span>
            </template>
          </SettingRow>
          <div v-if="unplaced" class="bc-set-pad py-3 border-top">
            <div class="alert alert-danger mb-0" role="alert">{{ unplaced }}</div>
          </div>
          <SaveBar
            :count="changes"
            :busy="form.busy.value"
            :read-only="!canChange"
            :idle="directoryOn ? t('signinSettings.directoryIdle') : ''"
            :why="directoryTried ? t('signinSettings.directoryTried') : ''"
            :blocked="directoryBlocked ? t('signinSettings.directoryMustAnswer') : ''"
            @discard="form.discard"
          />
        </SettingsSection>
      </fieldset>
    </form>
  </SettingsPage>
</template>

<style scoped>
.bc-signin-length {
  max-width: 12rem;
}
.bc-signin-select {
  max-width: 14rem;
}
</style>
