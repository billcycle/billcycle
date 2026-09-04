<!-- SPDX-License-Identifier: Apache-2.0 -->
<script setup lang="ts">
import { computed, onMounted, ref, useId } from "vue";
import { I18nT, useI18n } from "vue-i18n";
import { RouterLink, useRouter } from "vue-router";

import { errorMessage } from "@/api/http";
import BaseSteps from "@/components/BaseSteps.vue";
import FileDrop from "@/components/FileDrop.vue";
import SettingsSection from "@/components/SettingsSection.vue";
import { usePortalLengths } from "@/composables/usePortalLengths";
import { useRecent } from "@/composables/useRecent";
import {
  cancelImport,
  dryRun,
  getImport,
  getStanding,
  importNow,
  runningStates,
  sampleURL,
  undoImport,
  uploadImport,
  type Import,
} from "@/features/data/api";
import DryRunResult from "@/features/data/components/DryRunResult.vue";
import FoundTable from "@/features/data/components/FoundTable.vue";
import RunProgress from "@/features/data/components/RunProgress.vue";
import { useImportPoll } from "@/features/data/composables/useImportPoll";
import { about, inOrder, spoken, stageOf, STEPS, stepOf, type Stage } from "@/features/data/steps";
import { getSettings, type Health } from "@/features/settings/api";
import SettingsPage from "@/features/settings/components/SettingsPage.vue";
import { useAdminSessionStore } from "@/stores/adminSession";
import { useToastsStore } from "@/stores/toasts";
import { dayAndYear, localDay } from "@/utils/dates";

// The import's four steps, at one address, as the drawing has them: upload the file, see what was found, a dry run
// that writes nothing, then done. The step is the server's: the page reads the import under way as it opens, and
// follows it while it runs in the background, asking each second; the person moves on by asking the server for the
// next run, and back by looking again at a step before, which asks for nothing.
//
// Read and count uploads the file chosen, after the password, when it was not typed lately, as the drawing says beside
// it: the box says the file is chosen until then, and uploaded after. The server reads and counts it. What was found
// can leave kinds out, with those that need them, and the earlier links of the invoices and quotes, whose box shows only
// when the file carries some; and it can invite the people who had a login to the portal as the import ends, whose box
// shows only when someone had one. The dry run works the whole import out, and Import now writes it, after the clean
// dry run of the same choices. Done says what came across and what to do next, with Undo, which the invitations end.
//
// What the drawing does not show is drawn in its shapes: a run as the export's bar; problems as a list under a danger
// alert, with Upload another file; a run that failed, with Do a dry run again; and Import now refused on SQLite for the
// time the write would hold every other change (bound). The Export sentence of the details comes with Export. Of the
// drawing's Next items, Check the subscriptions shows only when the import brought some, and Connect Stripe and PayPal
// only while one of them is not connected. Undo's line before the import, and Done's sentence after it, say when the
// invitations go, as they end undo; and when they could not be sent, Done says so in a warning, with where to send them
// from.
const FILES = ".zip,application/zip";
// The states before an import is imported in which it can be given up, which Cancel does.
const OPEN = ["counting", "counted", "ready", "problems", "failed"];

const { t, locale } = useI18n();
const router = useRouter();
const session = useAdminSessionStore();
const toasts = useToastsStore();
const withRecent = useRecent();
const ids = {
  box: useId(),
  from: useId(),
  fromHelp: useId(),
  error: useId(),
  links: useId(),
  linksHelp: useId(),
  invite: useId(),
  inviteHelp: useId(),
};
const lengths = usePortalLengths();

const imp = ref<Import | null>(null);
const loaded = ref(false);
const loadError = ref("");
// A step before the server's, looked at again: the upload, or what was found.
const looking = ref<"upload" | "counted" | null>(null);
// The file chosen to upload, not yet uploaded.
const file = ref<File | null>(null);
const source = ref("file");
// The kinds left out, as the boxes of What was found have them, whether the earlier links are kept, and whether the
// people who had a login are invited.
const left = ref<string[]>([]);
const keepLinks = ref(true);
const invite = ref(false);
const busy = ref(false);
const error = ref("");
// Why the import could not be read again as its run goes on, until it can.
const readError = ref("");

const stage = computed<Stage>(() => looking.value ?? stageOf(imp.value));
const step = computed(() => stepOf(stage.value));
const steps = computed(() => STEPS.map((s) => t(`imports.steps.${s}`)));

// Each answer is kept unless one asked for later has been kept already, so that a slow answer to the poll never puts
// back a state the import has moved on from.
let asked = 0;
function keep(got: Import | null): void {
  asked++;
  const before = imp.value?.status;
  imp.value = got;
  if (got && got.status !== before && (got.status === "counted" || got.status === "ready")) {
    left.value = [...got.leave];
    keepLinks.value = !got.leave_links;
    invite.value = got.invite;
  }
}
async function read(): Promise<void> {
  const id = imp.value?.id;
  if (!id) {
    return;
  }
  const mine = ++asked;
  try {
    const got = await getImport(id);
    if (mine === asked) {
      const undid = imp.value?.status === "undoing" && got.status === "undone";
      readError.value = "";
      keep(got);
      if (undid) {
        toasts.success(t("imports.done.undone"));
        await router.push({ name: "admin-settings-data" });
      }
    }
  } catch (e) {
    if (mine === asked) {
      readError.value = errorMessage(e);
    }
  }
}
const poll = useImportPoll(read, () => !!imp.value && runningStates.includes(imp.value.status));

// The settings, read for the side nav's dots, which the page passes on, and for whether Stripe and PayPal are both
// connected, as Settings › Payments says it: each with its secret saved. Until both are, Done offers to connect them,
// and so it does when the settings cannot be read.
const health = ref<Record<string, Health> | null>(null);
const connected = ref(false);
async function readSettings(): Promise<void> {
  try {
    const got = await getSettings();
    health.value = got.health;
    const saved = (name: string): boolean =>
      got.sections.some((section) => section.settings.some((one) => one.name === name && one.set));
    connected.value = saved("stripe_secret_key") && saved("paypal_secret");
  } catch {
    // Only the dots are missing, and Done says what it says before the providers are connected.
  }
}

// The import under way, or the last one imported, whose Done stays to be read, and undone.
onMounted(async () => {
  void readSettings();
  try {
    const s = await getStanding();
    const last = s.last && (s.last.status === "imported" || s.last.status === "undoing") ? s.last : null;
    keep(s.current ?? last);
    left.value = [...(imp.value?.leave ?? [])];
    keepLinks.value = !imp.value?.leave_links;
    invite.value = !!imp.value?.invite;
  } catch (e) {
    loadError.value = errorMessage(e);
  }
  loaded.value = true;
  poll.follow();
});

// asksFirst says whether the password is asked for before what needs it is sent: a file is sent whole, and sent once.
function asksFirst(): boolean {
  const until = session.me?.recent_until;
  return !until || new Date(until).getTime() <= Date.now();
}

// run asks the server for the next step, and follows what it answers.
async function run(next: () => Promise<Import>): Promise<void> {
  busy.value = true;
  error.value = "";
  try {
    keep(await next());
    looking.value = null;
    poll.follow();
  } catch (e) {
    error.value = errorMessage(e);
  } finally {
    busy.value = false;
  }
}

// ---- the upload
const uploaded = computed(() =>
  imp.value && !["upload", "readProblems", "readFailed"].includes(stageOf(imp.value)) ? imp.value.file_name : "",
);
function choose(chosen: File): void {
  file.value = chosen;
  error.value = "";
}
async function readAndCount(): Promise<void> {
  const chosen = file.value;
  if (!chosen) {
    looking.value = null;
    return;
  }
  if (asksFirst() && !(await session.askForPassword())) {
    return;
  }
  await run(() => withRecent(() => uploadImport(chosen, chosen.name, source.value)));
  if (!error.value) {
    file.value = null;
    left.value = [];
    keepLinks.value = true;
    invite.value = false;
  }
}
async function cancel(): Promise<void> {
  const i = imp.value;
  if (i && OPEN.includes(i.status)) {
    busy.value = true;
    try {
      await cancelImport(i.id);
    } catch (e) {
      error.value = errorMessage(e);
      busy.value = false;
      return;
    }
    busy.value = false;
  }
  await router.push({ name: "admin-settings-data" });
}
function uploadAnother(): void {
  file.value = null;
  error.value = "";
  looking.value = "upload";
}

// ---- what was found, and the dry run
const written = computed(() => {
  const i = imp.value;
  return i?.written_at ? dayAndYear(localDay(i.written_at)) : "";
});
const bringing = computed(() => (imp.value?.found ?? []).some((f) => !left.value.includes(f.kind)));
// The kinds that carry earlier links, and the line saying what the box waits for while every one of them is left out,
// as a kind waits for what it needs: unticked, and ticked again as it was once one of them comes back.
const linking = computed(() => (imp.value?.found ?? []).filter((f) => f.linked > 0));
const linksWait = computed(() => {
  const all = linking.value.map((f) => f.kind);
  if (all.length === 0 || all.some((k) => !left.value.includes(k))) {
    return "";
  }
  return t("imports.found.needs", {
    kind: t("imports.found.earlierLinks"),
    list: new Intl.ListFormat(locale.value, { type: "conjunction" }).format(
      all.map((k) => t(`imports.found.their.${k}`)),
    ),
  });
});
// The people who had a login, whom the second box invites, and its line while the customers are left out, which it
// waits for in the same way.
const logins = computed(() => imp.value?.found.find((f) => f.kind === "customers")?.logins ?? 0);
const inviteWait = computed(() =>
  logins.value > 0 && left.value.includes("customers")
    ? t("imports.found.needs", { kind: t("imports.found.invitations"), list: t("imports.found.their.customers") })
    : "",
);
// The boxes under the table show when there is a choice to make: either box, or both.
const choosing = computed(() => linking.value.length > 0 || logins.value > 0);
const doDryRun = (): Promise<void> =>
  run(() =>
    dryRun(imp.value!.id, {
      leave: left.value,
      leave_links: !keepLinks.value,
      invite: invite.value && !inviteWait.value,
    }),
  );
const doImport = (): Promise<void> => run(() => importNow(imp.value!.id, imp.value!.dry_run_key));
function back(): void {
  error.value = "";
  looking.value = step.value === 2 ? "counted" : "upload";
}
// The line beside Import now says how long it takes, and that undo stays possible, but for an import that invites,
// whose invitations end it.
const takes = computed(() => {
  const a = about(imp.value?.dry_run_ms ?? 0);
  const inviting = (imp.value?.result?.warnings ?? []).some((w) => w.code === "invitations");
  return a
    ? t(inviting ? "imports.dryRun.takesInviting" : "imports.dryRun.takes", {
        about: t(`imports.about.${a.unit}`, { n: a.n }, a.n),
      })
    : t(inviting ? "imports.dryRun.quickInviting" : "imports.dryRun.quick");
});

// ---- done
const done = computed(() => {
  const i = imp.value;
  if (!i) {
    return { took: "", counts: "", match: "" };
  }
  const s = spoken(i.took_ms);
  const took =
    s.minutes === 0 && s.seconds === 0
      ? t("imports.took.quick")
      : [
          s.minutes > 0 ? t("imports.took.minutes", { n: s.minutes }, s.minutes) : "",
          s.seconds > 0 || s.minutes === 0 ? t("imports.took.seconds", { n: s.seconds }, s.seconds) : "",
        ]
          .filter(Boolean)
          .join(" ");
  const brought = inOrder(i.result?.brought ?? []).map((b) =>
    t(`imports.counted.${b.kind}`, { n: b.count.toLocaleString(locale.value) }, b.count),
  );
  const counts =
    brought.length > 4
      ? t("imports.done.broughtRest", { counts: brought.slice(0, 4).join(", ") })
      : brought.length > 0
        ? t("imports.done.brought", {
            counts: new Intl.ListFormat(locale.value, { type: "conjunction" }).format(brought),
          })
        : "";
  const n = i.result?.invited ?? 0;
  // The totals matching, then, when the import invited the people who had a login, how many it did.
  const invited = n > 0 ? t("imports.done.invited", { n: n.toLocaleString(locale.value) }, n) : "";
  return { took, counts, match: [t("imports.done.match"), invited].filter(Boolean).join(" ") };
});
// Invite customers to the portal opens Customers at those who never signed in, where Invite them to the portal invites
// them all at once.
const NEXT = [
  { key: "stop", icon: "power", to: "", query: {} },
  { key: "subscriptions", icon: "arrow-repeat", to: "admin-subscriptions", query: {} },
  { key: "invite", icon: "people", to: "admin-customers", query: { portal: "never" } },
  { key: "connect", icon: "credit-card", to: "admin-settings-payments", query: {} },
];
const subscribed = computed(() =>
  (imp.value?.result?.brought ?? []).some((b) => b.kind === "subscriptions" && b.count > 0),
);
const next = computed(() =>
  NEXT.filter((n) => (n.key !== "connect" || !connected.value) && (n.key !== "subscriptions" || subscribed.value)),
);
async function undo(): Promise<void> {
  if (asksFirst() && !(await session.askForPassword())) {
    return;
  }
  await run(() => withRecent(() => undoImport(imp.value!.id)));
}
</script>

<template>
  <SettingsPage :title="t('settings.data')" :sub="t('imports.sub')" :health="health">
    <div v-if="loadError" class="alert alert-danger" role="alert">{{ loadError }}</div>
    <SettingsSection v-else-if="loaded" :title="t('imports.section')" data-test="import-steps" :data-stage="stage">
      <div class="bc-set-pad pt-4">
        <BaseSteps :steps="steps" :now="step" />
      </div>

      <!-- Upload the file -->
      <template v-if="stage === 'upload'">
        <div class="bc-set-pad py-4">
          <FileDrop
            :id="ids.box"
            class="mb-3"
            :accept="FILES"
            :what="t('imports.upload.what')"
            :hint="file || uploaded ? '' : t('imports.upload.hint')"
            :busy="busy"
            :describedby="error ? ids.error : undefined"
            @choose="choose"
          >
            <template v-if="file || uploaded" #default="{ open }">
              <i class="bi bi-file-earmark-zip fs-4" aria-hidden="true"></i>
              <span>
                <I18nT :keypath="file ? 'imports.upload.chosen' : 'imports.upload.uploaded'" scope="global">
                  <template #file>
                    <b class="text-body">{{ file ? file.name : uploaded }}</b>
                  </template>
                </I18nT>
              </span>
              <span>
                <I18nT keypath="imports.upload.another" scope="global">
                  <template #choose>
                    <button type="button" class="btn btn-link p-0 align-baseline" @click="open">
                      {{ t("files.choose") }}
                    </button>
                  </template>
                </I18nT>
              </span>
            </template>
          </FileDrop>
          <div class="row g-3">
            <div class="col-md-6">
              <label class="form-label" :for="ids.from">{{ t("imports.upload.whereFrom") }}</label>
              <select :id="ids.from" v-model="source" class="form-select" :aria-describedby="ids.fromHelp">
                <option value="file">{{ t("imports.upload.fromFile") }}</option>
              </select>
              <div :id="ids.fromHelp" class="form-text">{{ t("imports.upload.whereFromHelp") }}</div>
            </div>
          </div>
          <details class="small mt-3">
            <summary class="fw-semibold">{{ t("imports.upload.howTitle") }}</summary>
            <p class="mt-2 mb-0">
              <I18nT keypath="imports.upload.how" scope="global">
                <template #sample>
                  <a :href="sampleURL()" download>{{ t("imports.overview.sample") }}</a>
                </template>
              </I18nT>
            </p>
          </details>
          <div class="alert alert-info d-flex gap-2 align-items-start mt-3 mb-0" role="note">
            <i class="bi bi-info-circle-fill flex-none mt-1" aria-hidden="true"></i>
            <div class="flex-grow-1 min-w-0">{{ t("imports.upload.note") }}</div>
          </div>
          <div v-if="error" :id="ids.error" class="alert alert-danger mt-3 mb-0" role="alert">{{ error }}</div>
        </div>
        <div class="bc-set-pad py-3 border-top d-flex flex-wrap align-items-center gap-2">
          <button
            type="button"
            class="btn btn-primary d-inline-flex align-items-center gap-2"
            :disabled="(!file && !uploaded) || busy"
            @click="readAndCount"
          >
            <i class="bi bi-list-check" aria-hidden="true"></i>{{ t("imports.upload.read") }}
          </button>
          <button type="button" class="btn btn-outline-secondary" :disabled="busy" @click="cancel">
            {{ t("imports.upload.cancel") }}
          </button>
          <span class="small text-body-secondary">{{ t("imports.upload.asks") }}</span>
        </div>
      </template>

      <!-- A run going on: reading the file, a dry run, the import or undoing it, or waiting for another -->
      <div
        v-else-if="
          imp && ['reading', 'waitingDry', 'dryRunning', 'waitingImport', 'importing', 'undoing'].includes(stage)
        "
        class="bc-set-pad py-4"
      >
        <RunProgress :imp="imp" />
        <div v-if="readError" class="alert alert-danger mt-3 mb-0" role="alert">{{ readError }}</div>
      </div>

      <!-- Problems, in the file as it was read or in the dry run -->
      <template v-else-if="imp && imp.result && (stage === 'readProblems' || stage === 'problems')">
        <DryRunResult :result="imp.result" />
        <div class="bc-set-pad py-3 border-top d-flex flex-wrap align-items-center gap-2">
          <button type="button" class="btn btn-primary d-inline-flex align-items-center gap-2" @click="uploadAnother">
            <i class="bi bi-upload" aria-hidden="true"></i>{{ t("imports.dryRun.another") }}
          </button>
          <button v-if="stage === 'problems'" type="button" class="btn btn-outline-secondary" @click="back">
            {{ t("imports.dryRun.back") }}
          </button>
        </div>
      </template>

      <!-- A run that stopped -->
      <template v-else-if="imp && (stage === 'readFailed' || stage === 'failed')">
        <div class="bc-set-pad pt-3">
          <div class="alert alert-danger d-flex gap-2 align-items-start mb-3" role="alert">
            <i class="bi bi-exclamation-octagon-fill flex-none mt-1" aria-hidden="true"></i>
            <div class="flex-grow-1 min-w-0" data-test="stopped">
              <b>{{ t("imports.dryRun.stopped") }}</b> {{ imp.problem }}
            </div>
          </div>
          <div v-if="error" class="alert alert-danger mb-3" role="alert">{{ error }}</div>
        </div>
        <div class="bc-set-pad py-3 border-top d-flex flex-wrap align-items-center gap-2">
          <button
            v-if="stage === 'readFailed'"
            type="button"
            class="btn btn-primary d-inline-flex align-items-center gap-2"
            @click="uploadAnother"
          >
            <i class="bi bi-upload" aria-hidden="true"></i>{{ t("imports.dryRun.another") }}
          </button>
          <template v-else>
            <button
              type="button"
              class="btn btn-primary d-inline-flex align-items-center gap-2"
              :disabled="busy"
              @click="doDryRun"
            >
              <i class="bi bi-play-fill" aria-hidden="true"></i>{{ t("imports.dryRun.again") }}
            </button>
            <button type="button" class="btn btn-outline-secondary" @click="back">
              {{ t("imports.dryRun.back") }}
            </button>
          </template>
        </div>
      </template>

      <!-- What was found -->
      <template v-else-if="imp && stage === 'counted'">
        <div class="bc-set-pad pt-3">
          <div class="alert alert-success d-flex gap-2 align-items-start mb-3" role="alert">
            <i class="bi bi-check-circle-fill flex-none mt-1" aria-hidden="true"></i>
            <div class="flex-grow-1 min-w-0">
              <b>{{ t("imports.found.read", { file: imp.file_name }) }}</b>
              {{ t("imports.found.written", { by: imp.written_by, date: written }) }}
            </div>
          </div>
        </div>
        <FoundTable v-model:left="left" :found="imp.found" :disabled="busy" />
        <div v-if="choosing" class="bc-set-pad py-3 border-top d-grid gap-2" data-test="choices">
          <div v-if="linking.length > 0" class="form-check" data-test="keep-links">
            <input
              :id="ids.links"
              class="form-check-input"
              type="checkbox"
              :checked="keepLinks && !linksWait"
              :disabled="busy || !!linksWait"
              :aria-describedby="ids.linksHelp"
              @change="keepLinks = ($event.target as HTMLInputElement).checked"
            />
            <label class="form-check-label" :for="ids.links">
              {{ t("imports.found.keepLinks", { length: lengths.linksFor.value }) }}
            </label>
            <div :id="ids.linksHelp" class="form-text mt-0">
              {{ linksWait || t("imports.found.keepLinksHelp") }}
            </div>
          </div>
          <div v-if="logins > 0" class="form-check" data-test="invite">
            <input
              :id="ids.invite"
              class="form-check-input"
              type="checkbox"
              :checked="invite && !inviteWait"
              :disabled="busy || !!inviteWait"
              :aria-describedby="ids.inviteHelp"
              @change="invite = ($event.target as HTMLInputElement).checked"
            />
            <label class="form-check-label" :for="ids.invite">
              {{ t("imports.found.invite", { n: logins.toLocaleString(locale) }, logins) }}
            </label>
            <div :id="ids.inviteHelp" class="form-text mt-0">
              {{ inviteWait || t("imports.found.inviteHelp") }}
            </div>
          </div>
        </div>
        <div
          class="bc-set-pad small text-body-secondary"
          :class="choosing ? 'pb-3' : 'py-3 border-top'"
          data-test="left-out"
        >
          <I18nT keypath="imports.found.leftOut" scope="global">
            <template #team>
              <RouterLink :to="{ name: 'admin-settings-team' }">{{ t("imports.found.team") }}</RouterLink>
            </template>
            <template #settings>
              <RouterLink :to="{ name: 'admin-settings' }">{{ t("imports.found.settings") }}</RouterLink>
            </template>
            <template #templates>
              <RouterLink :to="{ name: 'admin-settings-templates' }">{{ t("imports.found.templates") }}</RouterLink>
            </template>
            <template #payments>
              <RouterLink :to="{ name: 'admin-settings-payments' }">{{ t("imports.found.payments") }}</RouterLink>
            </template>
          </I18nT>
        </div>
        <div v-if="error" class="bc-set-pad pb-3">
          <div class="alert alert-danger mb-0" role="alert">{{ error }}</div>
        </div>
        <div class="bc-set-pad py-3 border-top d-flex flex-wrap align-items-center gap-2">
          <button
            type="button"
            class="btn btn-primary d-inline-flex align-items-center gap-2"
            :disabled="busy || !bringing"
            @click="doDryRun"
          >
            <i class="bi bi-play-fill" aria-hidden="true"></i>{{ t("imports.found.dryRun") }}
          </button>
          <button type="button" class="btn btn-outline-secondary" @click="back">{{ t("imports.found.back") }}</button>
          <span class="small text-body-secondary">{{ t("imports.found.dryRunAbout") }}</span>
        </div>
      </template>

      <!-- The dry run, ready -->
      <template v-else-if="imp && imp.result && stage === 'ready'">
        <DryRunResult :result="imp.result" />
        <div v-if="imp.bound || error" class="bc-set-pad pb-3">
          <div v-if="imp.bound" class="alert alert-warning d-flex gap-2 align-items-start mb-0" role="alert">
            <i class="bi bi-exclamation-triangle-fill flex-none mt-1" aria-hidden="true"></i>
            <div class="flex-grow-1 min-w-0" data-test="bound">{{ imp.bound }}</div>
          </div>
          <div v-if="error" class="alert alert-danger mb-0" :class="{ 'mt-3': imp.bound }" role="alert">
            {{ error }}
          </div>
        </div>
        <div class="bc-set-pad py-3 border-top d-flex flex-wrap align-items-center gap-2">
          <button
            type="button"
            class="btn btn-primary d-inline-flex align-items-center gap-2"
            :disabled="busy || !!imp.bound"
            @click="doImport"
          >
            <i class="bi bi-box-arrow-in-right" aria-hidden="true"></i>{{ t("imports.dryRun.importNow") }}
          </button>
          <button type="button" class="btn btn-outline-secondary" @click="back">{{ t("imports.dryRun.back") }}</button>
          <span class="small text-body-secondary">{{ takes }}</span>
        </div>
      </template>

      <!-- Done -->
      <template v-else-if="imp && stage === 'imported'">
        <div class="bc-set-pad pt-3">
          <div class="alert alert-success d-flex gap-2 align-items-start mb-3" role="alert">
            <i class="bi bi-check-circle-fill flex-none mt-1" aria-hidden="true"></i>
            <div class="flex-grow-1 min-w-0" data-test="imported">
              <b>{{ t("imports.done.imported", { took: done.took }) }}</b> {{ done.counts }}
              {{ done.match }}
            </div>
          </div>
          <div
            v-if="imp.result && imp.result.not_invited > 0"
            class="alert alert-warning d-flex gap-2 align-items-start mb-3"
            role="alert"
          >
            <i class="bi bi-exclamation-triangle-fill flex-none mt-1" aria-hidden="true"></i>
            <div class="flex-grow-1 min-w-0" data-test="not-invited">
              <I18nT keypath="imports.done.notInvited" :plural="imp.result.not_invited" scope="global">
                <template #n>{{ imp.result.not_invited.toLocaleString(locale) }}</template>
                <template #customers>
                  <RouterLink :to="{ name: 'admin-customers', query: { portal: 'never' } }">
                    {{ t("imports.done.customers") }}
                  </RouterLink>
                </template>
              </I18nT>
            </div>
          </div>
        </div>
        <div class="bc-set-pad pb-2">
          <h3 class="h6 fw-semibold">{{ t("imports.done.next") }}</h3>
          <ul class="list-group mb-3">
            <li v-for="n in next" :key="n.key" class="list-group-item d-flex align-items-center gap-3">
              <i class="bi flex-none text-body-secondary" :class="`bi-${n.icon}`" aria-hidden="true"></i>
              <div class="flex-grow-1 min-w-0">
                <div class="fw-semibold">{{ t(`imports.done.${n.key}`) }}</div>
                <div class="small text-body-secondary">{{ t(`imports.done.${n.key}About`) }}</div>
              </div>
              <RouterLink v-if="n.to" class="btn btn-outline-secondary btn-sm" :to="{ name: n.to, query: n.query }">
                {{ t("imports.done.open") }}
              </RouterLink>
            </li>
          </ul>
        </div>
        <div v-if="error" class="bc-set-pad pb-3">
          <div class="alert alert-danger mb-0" role="alert">{{ error }}</div>
        </div>
        <div class="bc-set-pad py-3 border-top d-flex flex-wrap align-items-center gap-2">
          <template v-if="!imp.refusal">
            <button
              type="button"
              class="btn btn-outline-danger d-inline-flex align-items-center gap-2"
              :disabled="busy"
              @click="undo"
            >
              <i class="bi bi-arrow-counterclockwise" aria-hidden="true"></i>{{ t("imports.done.undo") }}
            </button>
            <span class="small text-body-secondary">{{ t("imports.done.undoAbout") }}</span>
          </template>
          <span v-else class="small text-body-secondary" data-test="no-undo">
            {{ t("imports.overview.noUndo", { reason: imp.refusal }) }}
          </span>
        </div>
      </template>
    </SettingsSection>
  </SettingsPage>
</template>
