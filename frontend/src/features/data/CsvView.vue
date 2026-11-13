<!-- SPDX-License-Identifier: Apache-2.0 -->
<script setup lang="ts">
import { computed, onMounted, ref, useId, watch } from "vue";
import { useI18n } from "vue-i18n";
import { RouterLink, useRoute } from "vue-router";

import { errorMessage } from "@/api/http";
import BaseSteps from "@/components/BaseSteps.vue";
import FileDrop from "@/components/FileDrop.vue";
import SettingsSection from "@/components/SettingsSection.vue";
import { usePageRouter } from "@/composables/usePageRouter";
import { usePageToasts } from "@/composables/usePageToasts";
import { useRecent } from "@/composables/useRecent";
import { useWhyNot } from "@/composables/useWhyNot";
import {
  csvKinds,
  dryRun,
  existingUpdate,
  getImport,
  getStanding,
  importNow,
  runningStates,
  undoImport,
  uploadImport,
  type CsvKind,
  type Import,
} from "@/features/data/api";
import CsvColumns from "@/features/data/components/CsvColumns.vue";
import DryRunResult from "@/features/data/components/DryRunResult.vue";
import RunProgress from "@/features/data/components/RunProgress.vue";
import { useImportPoll } from "@/features/data/composables/useImportPoll";
import { about, CSV_STEPS, spoken, stageOf, stepOf, type Stage } from "@/features/data/steps";
import SettingsPage from "@/features/settings/components/SettingsPage.vue";
import { useAdminSessionStore } from "@/stores/adminSession";

// Import a CSV file: one kind of record, customers, invoices, payments or products, brought in beside the records
// BillCycle holds, in four steps at one address, as the drawing has them: choose the file, match its columns, then the
// import's own dry run and Done, with Undo.
//
// Choosing the file uploads it, after the password when it was not typed lately, saying what it holds; the server reads
// its columns and matches each to BillCycle's fields by its name, in the background. The drawing's state is the second
// step: what the file holds, the file with its rows and Choose another, then the matching table, and for customers what
// a row whose email is already a customer's does. Products are matched by their SKU, else their name, and choose the
// same way; invoices and payments are always added, and have no such choice. Changing what the file holds reads the
// file again as that kind, or asks for it again once the page has forgotten it. The dry run works the whole file out
// and writes nothing; Import now writes it, after the clean dry run of the same choices; and Undo removes what it added
// and puts back what it changed, while none of it has changed since.
//
// The step is the server's: the page reads the CSV file under way as it opens, or the last imported, whose Done stays
// to be read and undone, and follows a run as it goes on in the background, asking each second. Opened with a kind
// (?holds=products), as Products' Import CSV and Done's next steps open it, the page begins again at the first step,
// with that kind chosen.
//
// What the drawing does not show is drawn in its shapes: the first step, as the second's file row with nothing chosen
// yet; the matching table and its choice for the other kinds; a run as the import's bar; problems as the import's; and
// the dry run and Done as the import's, saying what the file adds and changes in place of totals, which a CSV file has
// none of, with Next steps of their own.
const FILES = ".csv,text/csv";

const { t, locale } = useI18n();
const route = useRoute();
const router = usePageRouter();
const session = useAdminSessionStore();
const toasts = usePageToasts();
const whyNot = useWhyNot();
const withRecent = useRecent();
const ids = { holds: useId(), existing: useId(), error: useId() };

const imp = ref<Import | null>(null);
const loaded = ref(false);
const loadError = ref("");
// A step before the server's, looked at again: the first, to choose a file afresh, or the matching, from the dry run.
const looking = ref<"choose" | "counted" | null>(null);
// What the file holds, as the select says it, and the file chosen on this page, kept to read again as another kind.
const kind = ref<CsvKind>("customers");
const file = ref<File | null>(null);
// Where each column goes, as the table's selects say, and what a row whose record BillCycle holds does.
const to = ref<string[]>([]);
const existing = ref("");
const busy = ref(false);
const error = ref("");
// Why the import could not be read again as its run goes on, until it can.
const readError = ref("");

const stage = computed<Stage>(() => (looking.value === "choose" ? "upload" : (looking.value ?? stageOf(imp.value))));
const step = computed(() => stepOf(stage.value));
const steps = computed(() => CSV_STEPS.map((s) => t(`imports.csv.steps.${s}`)));

const asKind = (k: unknown): CsvKind | null => (csvKinds.includes(k as CsvKind) ? (k as CsvKind) : null);

// Each answer is kept unless one asked for later has been kept already, so that a slow answer to the poll never puts
// back a state the import has moved on from. Once read, or once its dry run ends, the table says where its last dry
// run sent each column, or where their names matched them.
let asked = 0;
function keep(got: Import | null): void {
  asked++;
  const before = imp.value?.status;
  imp.value = got;
  if (!got) {
    return;
  }
  kind.value = asKind(got.holds) ?? kind.value;
  if (got.status !== before && ["counted", "ready", "problems"].includes(got.status)) {
    to.value = got.matched.length === got.columns.length ? [...got.matched] : got.columns.map((c) => c.to);
    existing.value = got.existing;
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
      }
    }
  } catch (e) {
    if (mine === asked) {
      readError.value = errorMessage(e);
    }
  }
}
const poll = useImportPoll(read, () => !!imp.value && runningStates.includes(imp.value.status));

// A kind asked for in the address begins again at the first step, with it chosen.
function begin(k: CsvKind): void {
  kind.value = k;
  file.value = null;
  error.value = "";
  looking.value = "choose";
}
watch(
  () => route.query.holds,
  (holds) => {
    const k = asKind(holds);
    if (k) {
      begin(k);
    }
  },
);

// The CSV file under way, or the last one imported, whose Done stays to be read, and undone.
onMounted(async () => {
  try {
    const s = await getStanding("csv");
    const last = s.last && (s.last.status === "imported" || s.last.status === "undoing") ? s.last : null;
    keep(s.current ?? last);
  } catch (e) {
    loadError.value = errorMessage(e);
  }
  const k = asKind(route.query.holds);
  if (k) {
    begin(k);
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
async function run(next: () => Promise<Import>): Promise<boolean> {
  busy.value = true;
  error.value = "";
  try {
    keep(await next());
    looking.value = null;
    poll.follow();
    return true;
  } catch (e) {
    error.value = whyNot(e);
    return false;
  } finally {
    busy.value = false;
  }
}

// ---- the file
// upload sends chosen as a file of the kind chosen, which the server reads next. The kind asked for in the address has
// been taken, so the address loses it, and a next step that asks for a kind again is followed.
async function upload(chosen: File): Promise<void> {
  if (asksFirst() && !(await session.askForPassword())) {
    return;
  }
  const holds = kind.value;
  if (await run(() => withRecent(() => uploadImport(chosen, chosen.name, "csv", holds)))) {
    file.value = chosen;
    if (route.query.holds !== undefined) {
      await router.replace({ query: {} });
    }
  }
}
function choose(chosen: File): void {
  void upload(chosen);
}
// Another kind reads the file again as it, when the page still has it; otherwise the first step asks for it again.
function changeKind(k: string): void {
  const next = asKind(k);
  if (!next || next === kind.value) {
    return;
  }
  kind.value = next;
  error.value = "";
  if (stage.value === "upload") {
    return;
  }
  if (file.value) {
    void upload(file.value);
  } else {
    looking.value = "choose";
  }
}
const fileName = computed(() => (stage.value === "upload" ? "" : (imp.value?.file_name ?? "")));
const rows = computed(() => (stage.value === "counted" ? (imp.value?.found[0]?.count ?? 0) : 0));

// ---- the matching, and the dry run
const matched = computed(() => (imp.value?.columns ?? []).filter((c) => c.to).length);
const choosing = computed(() => kind.value === "customers" || kind.value === "products");
const doDryRun = (): Promise<boolean> =>
  run(() => dryRun(imp.value!.id, { columns: to.value, existing: choosing.value ? existing.value : "" }));
const doImport = (): Promise<boolean> => run(() => importNow(imp.value!.id, imp.value!.dry_run_key));
// Back goes from the matching to the overview, as drawn, and from the dry run to the matching.
async function back(): Promise<void> {
  error.value = "";
  if (step.value >= 2) {
    looking.value = "counted";
    return;
  }
  await router.push({ name: "admin-settings-data" });
}
const takes = computed(() => {
  const a = about(imp.value?.dry_run_ms ?? 0);
  return a ? t("imports.csv.takes", { about: t(`imports.about.${a.unit}`, { n: a.n }, a.n) }) : t("imports.csv.quick");
});

// ---- done
const done = computed(() => {
  const i = imp.value;
  if (!i) {
    return { took: "", counts: "" };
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
  const r = i.result;
  const added = r?.brought.find((b) => b.kind === i.holds)?.count ?? 0;
  const whole = (n: number): string => n.toLocaleString(locale.value);
  const parts = [
    t(`imports.csv.added.${i.holds}`, { n: whole(added) }, added),
    ...(["updated", "unchanged", "skipped"] as const)
      .filter((k) => (r?.[k] ?? 0) > 0)
      .map((k) => t(`imports.csv.${k}`, { n: whole(r![k]) })),
  ];
  return {
    took,
    counts: t("imports.done.brought", {
      counts: new Intl.ListFormat(locale.value, { type: "conjunction" }).format(parts),
    }),
  };
});
// Next: the list the records are on, then the kind that names them, which comes next, and another file.
const LISTS: Record<CsvKind, { icon: string; to: string }> = {
  customers: { icon: "people", to: "admin-customers" },
  invoices: { icon: "receipt", to: "admin-invoices" },
  payments: { icon: "credit-card", to: "admin-payments" },
  products: { icon: "box-seam", to: "admin-products" },
};
const next = computed(() => {
  const k = asKind(imp.value?.holds) ?? kind.value;
  const csv = (holds: CsvKind) => ({ name: "admin-settings-data-csv", query: { holds } });
  return [
    { key: k, icon: LISTS[k].icon, to: { name: LISTS[k].to } },
    ...(k === "customers" ? [{ key: "thenInvoices", icon: "filetype-csv", to: csv("invoices") }] : []),
    ...(k === "invoices" ? [{ key: "thenPayments", icon: "filetype-csv", to: csv("payments") }] : []),
    { key: "another", icon: "filetype-csv", to: csv(k) },
  ];
});
async function undo(): Promise<void> {
  if (asksFirst() && !(await session.askForPassword())) {
    return;
  }
  await run(() => withRecent(() => undoImport(imp.value!.id)));
}
</script>

<template>
  <SettingsPage :title="t('settings.data')" :sub="t('imports.sub')">
    <div v-if="loadError" class="alert alert-danger" role="alert">{{ loadError }}</div>
    <SettingsSection v-else-if="loaded" :title="t('imports.csv.title')" data-test="csv-steps" :data-stage="stage">
      <div class="bc-set-pad pt-4">
        <BaseSteps :steps="steps" :now="step" />
      </div>

      <!-- The file: what it holds, and the file itself, chosen or not yet -->
      <div v-if="step <= 1" class="bc-set-pad pt-4" data-test="csv-file">
        <div class="row g-3 align-items-end">
          <div class="col-md-5">
            <label class="form-label" :for="ids.holds">{{ t("imports.csv.holds") }}</label>
            <select
              :id="ids.holds"
              class="form-select"
              :value="kind"
              :disabled="busy"
              @change="changeKind(($event.target as HTMLSelectElement).value)"
            >
              <option v-for="k in csvKinds" :key="k" :value="k">{{ t(`imports.csv.kinds.${k}`) }}</option>
            </select>
          </div>
          <div class="col-md-7">
            <div class="d-flex flex-wrap align-items-center gap-2 border rounded-3 px-3 py-2">
              <i class="bi bi-filetype-csv fs-5 text-body-secondary flex-none" aria-hidden="true"></i>
              <div class="flex-grow-1 min-w-0" style="flex-basis: 9rem">
                <template v-if="fileName">
                  <div class="fw-semibold text-truncate" data-test="file-name">{{ fileName }}</div>
                  <div v-if="rows > 0" class="small text-body-secondary">
                    {{ t("imports.csv.rows", { n: rows.toLocaleString(locale) }, rows) }}
                  </div>
                </template>
                <template v-else>
                  <div class="fw-semibold text-truncate">{{ t("imports.csv.none") }}</div>
                  <div class="small text-body-secondary">{{ t("imports.csv.noneAbout") }}</div>
                </template>
              </div>
              <FileDrop
                class="text-nowrap"
                :accept="FILES"
                :button="fileName ? t('imports.csv.another') : t('imports.csv.choose')"
                :busy="busy"
                :describedby="error ? ids.error : undefined"
                @choose="choose"
              />
            </div>
          </div>
        </div>
        <div v-if="error && stage !== 'counted'" :id="ids.error" class="alert alert-danger mt-3 mb-0" role="alert">
          {{ error }}
        </div>
      </div>

      <!-- The first step: nothing chosen yet -->
      <div v-if="stage === 'upload'" class="bc-set-pad py-3 mt-4 border-top d-flex flex-wrap align-items-center gap-2">
        <button type="button" class="btn btn-outline-secondary" @click="back">{{ t("imports.csv.back") }}</button>
        <span class="small text-body-secondary">{{ t("imports.csv.asks") }}</span>
      </div>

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
        <DryRunResult :result="imp.result" :holds="imp.holds" />
        <div class="bc-set-pad py-3 border-top d-flex flex-wrap align-items-center gap-2">
          <button type="button" class="btn btn-outline-secondary" @click="back">{{ t("imports.csv.back") }}</button>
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
          <div v-if="error && stage === 'failed'" class="alert alert-danger mb-3" role="alert">{{ error }}</div>
        </div>
        <div class="bc-set-pad py-3 border-top d-flex flex-wrap align-items-center gap-2">
          <button
            v-if="stage === 'failed'"
            type="button"
            class="btn btn-primary d-inline-flex align-items-center gap-2"
            :disabled="busy"
            @click="doDryRun"
          >
            <i class="bi bi-play-fill" aria-hidden="true"></i>{{ t("imports.dryRun.again") }}
          </button>
          <button type="button" class="btn btn-outline-secondary" @click="back">{{ t("imports.csv.back") }}</button>
        </div>
      </template>

      <!-- Match the columns -->
      <template v-else-if="imp && stage === 'counted'">
        <div class="bc-set-pad pt-4 pb-2">
          <h3 class="h6 fw-semibold mb-1">{{ t("imports.csv.match") }}</h3>
          <p class="small text-body-secondary mb-0" data-test="matched">
            {{ t("imports.csv.matched", { matched, n: imp.columns.length }, imp.columns.length) }}
          </p>
        </div>
        <CsvColumns
          v-model:to="to"
          :holds="imp.holds"
          :columns="imp.columns"
          :targets="imp.targets"
          :fields="imp.fields"
          :disabled="busy"
        />
        <div v-if="choosing" class="bc-set-pad py-3 border-top" data-test="existing">
          <div :id="`${ids.existing}-title`" class="fw-semibold mb-2">{{ t(`imports.csv.existing.${kind}`) }}</div>
          <div class="d-grid gap-2" role="radiogroup" :aria-labelledby="`${ids.existing}-title`">
            <div class="form-check">
              <input
                :id="`${ids.existing}-skip`"
                v-model="existing"
                class="form-check-input"
                type="radio"
                :name="ids.existing"
                value=""
                :disabled="busy"
              />
              <label class="form-check-label" :for="`${ids.existing}-skip`">{{ t(`imports.csv.skip.${kind}`) }}</label>
            </div>
            <div class="form-check">
              <input
                :id="`${ids.existing}-update`"
                v-model="existing"
                class="form-check-input"
                type="radio"
                :name="ids.existing"
                :value="existingUpdate"
                :disabled="busy"
                :aria-describedby="`${ids.existing}-help`"
              />
              <label class="form-check-label" :for="`${ids.existing}-update`">
                {{ t(`imports.csv.update.${kind}`) }}
              </label>
              <div :id="`${ids.existing}-help`" class="form-text mt-0">{{ t("imports.csv.updateHelp") }}</div>
            </div>
          </div>
        </div>
        <div v-if="error" class="bc-set-pad pb-3" :class="{ 'pt-3': !choosing }">
          <div :id="ids.error" class="alert alert-danger mb-0" role="alert">{{ error }}</div>
        </div>
        <div class="bc-set-pad py-3 border-top d-flex flex-wrap align-items-center gap-2">
          <button
            type="button"
            class="btn btn-primary d-inline-flex align-items-center gap-2"
            :disabled="busy"
            @click="doDryRun"
          >
            <i class="bi bi-play-fill" aria-hidden="true"></i>{{ t("imports.csv.dryRun") }}
          </button>
          <button type="button" class="btn btn-outline-secondary" @click="back">{{ t("imports.csv.back") }}</button>
          <span class="small text-body-secondary">{{ t("imports.csv.dryRunAbout") }}</span>
        </div>
      </template>

      <!-- The dry run, ready -->
      <template v-else-if="imp && imp.result && stage === 'ready'">
        <DryRunResult :result="imp.result" :holds="imp.holds" />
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
          <button type="button" class="btn btn-outline-secondary" @click="back">{{ t("imports.csv.back") }}</button>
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
            </div>
          </div>
        </div>
        <div class="bc-set-pad pb-2">
          <h3 class="h6 fw-semibold">{{ t("imports.done.next") }}</h3>
          <ul class="list-group mb-3">
            <li v-for="n in next" :key="n.key" class="list-group-item d-flex align-items-center gap-3">
              <i class="bi flex-none text-body-secondary" :class="`bi-${n.icon}`" aria-hidden="true"></i>
              <div class="flex-grow-1 min-w-0">
                <div class="fw-semibold">{{ t(`imports.csv.next.${n.key}`) }}</div>
                <div class="small text-body-secondary">{{ t(`imports.csv.next.${n.key}About`) }}</div>
              </div>
              <RouterLink class="btn btn-outline-secondary btn-sm" :to="n.to">{{ t("imports.done.open") }}</RouterLink>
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
            <span class="small text-body-secondary">{{ t("imports.csv.undoAbout") }}</span>
          </template>
          <span v-else class="small text-body-secondary" data-test="no-undo">
            {{ t("imports.overview.noUndo", { reason: imp.refusal }) }}
          </span>
        </div>
      </template>
    </SettingsSection>
  </SettingsPage>
</template>
