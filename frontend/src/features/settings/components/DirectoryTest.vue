<!-- SPDX-License-Identifier: Apache-2.0 -->
<script setup lang="ts">
import { computed, ref, useId } from "vue";
import { useI18n } from "vue-i18n";

import { ApiError, errorMessage } from "@/api/http";
import { testDirectory, type Changes, type DirectoryStep, type DirectoryTest } from "@/features/settings/api";
import { groupName, serverName } from "@/features/settings/composables/useDirectoryWords";
import type { SettingsForm } from "@/features/settings/composables/useSettingsForm";
import { inRow, sentences } from "@/utils/lists";

// Test with my account, at the foot of Settings › Staff sign-in's Directory section: it signs in to the directory as
// whoever tests, with the settings as typed, before they are saved, and says how far it came, in words for each answer.
// Nothing is saved, and the password is not kept. What it says stands while the settings it tried are what is typed
// (typed, as the section counts them) and the username is the one it tried.
//
// A server's answer that would stop a sign-in would stop a save of the same settings too: the section is told (tested)
// of the setting that answer points to, and what to say under it, and holds the bar's Save while the settings stay as
// tested. What the directory said of a person holds nothing: the settings may be right, and the person wrong.
const props = defineProps<{ form: SettingsForm; names: string[]; typed: string }>();
const emit = defineEmits<{ tested: [refusal: TestRefusal | null, typed: string] }>();
const { t } = useI18n();
const ids = { username: useId(), password: useId() };

// TestRefusal is what a Test refused in the settings: the setting, the line of it where it names one, what to say
// under it, and whether a save waits for the directory to answer.
export interface TestRefusal {
  setting: string;
  line: number;
  message: string;
  blocks: boolean;
}

const username = ref("");
const password = ref("");
const busy = ref(false);

// The last test: what it tried, and what came of it, an answer or the server's refusal of what was sent.
interface Tried {
  typed: string;
  username: string;
  answer: DirectoryTest | null;
  failure: string;
}
const tried = ref<Tried | null>(null);
const standing = computed(() =>
  tried.value && tried.value.typed === props.typed && tried.value.username === username.value.trim()
    ? tried.value
    : null,
);

// sent are the directory's settings that are changed and not saved, the bind password null while the saved one is
// kept; those left out are as saved.
function sent(): Changes {
  return Object.fromEntries(Object.entries(props.form.changes.value).filter(([n]) => props.names.includes(n)));
}

async function test(): Promise<void> {
  if (busy.value) {
    return;
  }
  busy.value = true;
  const at = { typed: props.typed, username: username.value.trim() };
  try {
    const answer = await testDirectory(username.value, password.value, sent());
    tried.value = { ...at, answer, failure: "" };
    emit("tested", refusalOf(answer.stopped), at.typed);
  } catch (e) {
    tried.value = { ...at, answer: null, failure: errorMessage(e) };
    emit("tested", refusedIn(e), at.typed);
  } finally {
    busy.value = false;
  }
}

const linesOf = (v: unknown): string[] =>
  String(v ?? "")
    .split("\n")
    .map((l) => l.trim())
    .filter((l) => l !== "");
// What a directory said, as the setting it points to says it: its words without the code after them, "invalid
// credentials" of "invalid credentials (LDAP 49): 52e, the password is wrong".
const briefly = (detail: string): string => detail.replace(/ \(LDAP \d+\).*$/, "");
// A directory's words end a sentence of the Test's own.
const ended = (detail: string): string => detail.replace(/[.!?]+$/, "");
const SERVER_STEPS = ["reach", "bind", "base"];
// Why a server fails that has a sign-in go on to the next one.
const PASSED_OVER = ["not_answering", "not_trusted", "not_encrypted"];

// refusalOf is what a server's step that stopped the test refused: a server, by its line, the certificate, the bind
// account, or the base DN. A person's step refuses nothing.
function refusalOf(step: DirectoryStep | null): TestRefusal | null {
  if (!step || !SERVER_STEPS.includes(step.name)) {
    return null;
  }
  const line = linesOf(props.form.values.directory_servers).indexOf(step.server) + 1;
  const at = (setting: string, message: string, n = 0): TestRefusal => ({ setting, line: n, message, blocks: true });
  switch (true) {
    case step.why === "not_trusted":
      return at("directory_ca", t("signinSettings.test.at.notTrusted"));
    case step.name === "reach":
      return at(
        "directory_servers",
        t(step.why === "not_encrypted" ? "signinSettings.test.at.notEncrypted" : "signinSettings.test.at.notAnswering"),
        line,
      );
    case step.name === "bind":
      return at(
        step.why === "refused" ? "bind_password" : "bind_dn",
        t("signinSettings.test.at.refused", { detail: briefly(step.detail) }),
      );
    default:
      return at("base_dn", t("signinSettings.test.at.base"));
  }
}

// refusedIn is the setting that the server refused as it was sent, such as a server's address it cannot read: saving
// would be refused the same, so it is said there, and nothing waits for it.
function refusedIn(e: unknown): TestRefusal | null {
  if (!(e instanceof ApiError) || typeof e.details.setting !== "string") {
    return null;
  }
  const line = typeof e.details.line === "number" ? e.details.line : 0;
  return { setting: e.details.setting, line, message: errorMessage(e), blocks: false };
}

// The words for a step, by what stopped it.
function keyOf(step: DirectoryStep): string {
  switch (step.name) {
    case "reach":
      return { not_trusted: "notTrusted", not_encrypted: "notEncrypted" }[step.why as string] ?? "notAnswering";
    case "bind":
      return step.why === "refused" ? "bindRefused" : "bindOther";
    case "base":
      return "base";
    case "person":
      return { nobody: "nobody", several: "several" }[step.why as string] ?? "personOther";
    case "password":
      return step.why === "kept_out" ? "keptOut" : "wrongPassword";
    default:
      return step.why === "no_group" ? "noGroup" : "groupsOther";
  }
}

// How the answer reads: a lead in bold, the rest after it, its colour, and lines under it.
interface Said {
  tone: "success" | "warning" | "danger";
  lead: string;
  rest: string;
  more: string[];
}
const took = (ms: number): string => (ms < 1 ? t("server.tookUnder") : t("server.took", { n: ms }));
const and = (items: string[]): string =>
  items.length < 2
    ? (items[0] ?? "")
    : t("signinSettings.directory.and", { a: inRow(items.slice(0, -1)), b: items[items.length - 1] });
const words = (key: string, named: Record<string, unknown>) => ({
  lead: t(`signinSettings.test.${key}.lead`, named),
  rest: t(`signinSettings.test.${key}.rest`, named),
});

const said = computed<Said | null>(() => {
  const a = standing.value?.answer;
  if (!a) {
    return null;
  }
  const p = a.person;
  const typedName = p?.username || standing.value?.username || "";
  // Under it are the servers that failed besides: the first server, which a sign-in would pass over for the backup,
  // and the backup, which would fail once it is needed. Where a server stopped the test with an answer a sign-in
  // stops at, such as refusing the bind account, a sign-in never asks the backup, so what the backup said is left
  // out: it is the same refusal again.
  const stoppedAt = a.stopped;
  const stops = !!stoppedAt && SERVER_STEPS.includes(stoppedAt.name) && !PASSED_OVER.includes(stoppedAt.why);
  const isStop = (s: DirectoryStep) => !!stoppedAt && s.name === stoppedAt.name && s.server === stoppedAt.server;
  const first = a.steps[0]?.server ?? "";
  const end = stops ? a.steps.findIndex(isStop) : -1;
  const more = a.steps
    .slice(0, end < 0 ? a.steps.length : end)
    .filter((s) => s.state === "failed" && SERVER_STEPS.includes(s.name) && !isStop(s))
    .map((s) =>
      t(s.server === first ? "signinSettings.test.passedOver" : "signinSettings.test.backupFailed", {
        server: serverName(s.server),
        detail: ended(s.detail),
      }),
    );
  const step = a.stopped;
  if (step) {
    const named = { server: serverName(step.server), detail: ended(step.detail), username: typedName };
    if (step.name === "groups" && step.why === "no_group" && step.detail) {
      more.push(t("signinSettings.test.missing", { detail: ended(step.detail) }));
    }
    return { tone: "danger", ...words(keyOf(step), named), more };
  }
  if (!p) {
    return null;
  }
  if (a.local_has_username) {
    return { tone: "warning", ...words("local", { username: p.username }), more };
  }
  const who = [p.username, p.email].filter((s) => s !== "").join(", ");
  const found = { who, name: p.name, group: groupName(p.group), role: t(`signinSettings.test.as.${p.role}`) };
  return {
    tone: "success",
    lead: t("signinSettings.test.answered.lead", { took: took(a.took_ms) }),
    rest: sentences([
      t("signinSettings.test.answered.rest", {
        servers: and(a.answered.map((s) => t("signinSettings.test.fromServer", { server: serverName(s) }))),
      }),
      t(p.name ? "signinSettings.test.found" : "signinSettings.test.foundUnnamed", found),
      a.you_are_local ? t("signinSettings.test.localStays") : "",
    ]),
    more,
  };
});
const failure = computed(() => standing.value?.failure ?? "");
</script>

<template>
  <div class="bc-set-pad py-3 border-top" data-test="directory-try">
    <h3 class="h6 fw-semibold mb-1">{{ t("signinSettings.test.title") }}</h3>
    <p class="small text-body-secondary mb-3">{{ t("signinSettings.test.sub") }}</p>
    <div class="row g-2 align-items-end">
      <div class="col-md">
        <label class="form-label" :for="ids.username">{{ t("signinSettings.test.username") }}</label>
        <input
          :id="ids.username"
          v-model="username"
          class="form-control"
          autocomplete="off"
          autocapitalize="none"
          spellcheck="false"
          @keydown.enter.prevent="test"
        />
      </div>
      <div class="col-md">
        <label class="form-label" :for="ids.password">{{ t("signinSettings.test.password") }}</label>
        <input
          :id="ids.password"
          v-model="password"
          class="form-control"
          type="password"
          autocomplete="off"
          @keydown.enter.prevent="test"
        />
      </div>
      <div class="col-md-auto">
        <button
          type="button"
          class="btn btn-outline-secondary d-inline-flex align-items-center gap-2 w-100"
          :disabled="busy"
          @click="test"
        >
          <span v-if="busy" class="spinner-border spinner-border-sm" aria-hidden="true"></span>
          <i v-else class="bi bi-person-check" aria-hidden="true"></i>{{ t("signinSettings.test.button") }}
        </button>
      </div>
    </div>
  </div>
  <div v-if="said || failure" class="bc-set-pad pb-3" data-test="directory-test">
    <div
      v-if="said"
      class="alert d-flex gap-2 align-items-start mb-0"
      :class="`alert-${said.tone}`"
      :role="said.tone === 'success' ? 'status' : 'alert'"
    >
      <i
        class="bi flex-none mt-1"
        :class="{
          'bi-check-circle-fill': said.tone === 'success',
          'bi-exclamation-triangle-fill': said.tone === 'warning',
          'bi-exclamation-octagon-fill': said.tone === 'danger',
        }"
        aria-hidden="true"
      ></i>
      <div class="flex-grow-1 min-w-0">
        <b>{{ said.lead }}</b>{{ said.rest.startsWith(",") ? "" : " " }}{{ said.rest }}
        <div v-for="m in said.more" :key="m" class="mt-1">{{ m }}</div>
      </div>
    </div>
    <div v-else class="alert alert-danger d-flex gap-2 align-items-start mb-0" role="alert">
      <i class="bi bi-exclamation-octagon-fill flex-none mt-1" aria-hidden="true"></i>
      <div class="flex-grow-1 min-w-0">{{ failure }}</div>
    </div>
  </div>
</template>
