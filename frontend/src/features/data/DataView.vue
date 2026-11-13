<!-- SPDX-License-Identifier: Apache-2.0 -->
<script setup lang="ts">
import { computed, onMounted, ref, watch } from "vue";
import { useI18n } from "vue-i18n";
import { RouterLink } from "vue-router";

import SettingsSection from "@/components/SettingsSection.vue";
import { useLoad } from "@/composables/useLoad";
import { usePageToasts } from "@/composables/usePageToasts";
import { useRecent } from "@/composables/useRecent";
import { useWhyNot } from "@/composables/useWhyNot";
import { csvKinds, getStanding, sampleURL, undoImport, type Import, type Open } from "@/features/data/api";
import ExportSection from "@/features/data/components/ExportSection.vue";
import RunProgress from "@/features/data/components/RunProgress.vue";
import { useImportPoll } from "@/features/data/composables/useImportPoll";
import { inOrder, spoken } from "@/features/data/steps";
import SettingRow from "@/features/settings/components/SettingRow.vue";
import SettingsPage from "@/features/settings/components/SettingsPage.vue";
import { useAdminSessionStore } from "@/stores/adminSession";
import { dayAndYear, localDay } from "@/utils/dates";
import { money } from "@/utils/money";

// Settings › Import & export: where importing stands, as the drawing's overview has it, in its three states. Before an
// import, what comes across as the last dry run counted it, and that dry run; once imported, what came across and when,
// with Undo while nothing new has been added, or why it is no longer possible; once undone, that it was, and the import
// can be started again. Start the import leads to the steps, with a sample file to download beside it.
//
// Only Admins see the page (settings.server). Undo asks for the password first, as the drawing's chip says, when it was
// not typed lately; the undo runs in the background, and the page follows it, asking each second.
//
// Under it, the drawing's section for a CSV file of one kind of record, which goes beside what BillCycle holds: Import a
// CSV file leads to its page, with a sample of each kind to download beside it. Last, the drawing's section for taking
// everything back out (ExportSection).
const { t, locale } = useI18n();
const session = useAdminSessionStore();
const toasts = usePageToasts();
const whyNot = useWhyNot();
const withRecent = useRecent();
const standing = useLoad(getStanding);
const data = computed(() => standing.data.value);

const last = computed(() => data.value?.last ?? null);
const dryRun = computed(() => data.value?.dry_run ?? null);
const imported = computed(() => last.value?.status === "imported" || last.value?.status === "undoing");
const undone = computed(() => (last.value?.status === "undone" ? last.value : null));
const undoing = computed(() => last.value?.status === "undoing");

const poll = useImportPoll(
  () => standing.load(),
  () => undoing.value,
);
onMounted(async () => {
  await standing.load();
  poll.follow();
});

const day = (iso: string | null): string => (iso ? dayAndYear(localDay(iso)) : "");
const name = (kind: string): string => t(`imports.kinds.${kind}`);
const whole = (n: number): string => n.toLocaleString(locale.value);

// What comes across, kind by kind: what the import brought once it is imported, and before, what the last dry run
// counted in the file.
const list = computed(() => {
  if (imported.value) {
    return inOrder(last.value?.result?.brought ?? []).map((b) => ({ kind: b.kind, count: b.count }));
  }
  if (undone.value) {
    return [];
  }
  return (dryRun.value?.found ?? []).map((f) => ({ kind: f.kind, count: f.count }));
});
const source = computed(() => {
  if (imported.value) {
    return t("imports.overview.importedBy", { date: day(last.value!.imported_at), who: last.value!.imported_by });
  }
  if (undone.value) {
    return t("imports.overview.undoneBy", { date: day(undone.value.undone_at), who: undone.value.undone_by });
  }
  return dryRun.value ? t("imports.overview.countedLast") : t("imports.overview.countedFirst");
});

// The last dry run: when and by whom, and how it went.
const dryRunLine = computed(() => {
  const d = dryRun.value;
  if (!d) {
    return "";
  }
  const at = { date: day(d.dry_run_at), who: d.dry_run_by };
  const problems = (d.result?.problems.length ?? 0) + (d.result?.more_problems ?? 0);
  return problems > 0
    ? t("imports.overview.problems", { ...at, n: whole(problems) }, problems)
    : t("imports.overview.clean", at);
});
const wouldCome = computed(() => {
  const d = dryRun.value;
  if (!d || !d.result || d.result.problems.length > 0 || d.result.more_problems > 0) {
    return "";
  }
  const n = d.result.brought.find((b) => b.kind === "invoices")?.count ?? 0;
  return t("imports.overview.wouldCome", { n: whole(n) }, n);
});

// Once imported: when, by whom and how long it took, and the totals it matched.
const importedLine = computed(() => {
  const l = last.value;
  if (!l) {
    return "";
  }
  return t("imports.overview.importedWhen", { date: day(l.imported_at), who: l.imported_by, took: took(l.took_ms) });
});
function took(ms: number): string {
  const s = spoken(ms);
  if (s.minutes === 0 && s.seconds === 0) {
    return t("imports.took.quick");
  }
  const minutes = s.minutes > 0 ? t("imports.took.minutes", { n: s.minutes }, s.minutes) : "";
  const seconds = s.seconds > 0 || s.minutes === 0 ? t("imports.took.seconds", { n: s.seconds }, s.seconds) : "";
  return [minutes, seconds].filter(Boolean).join(" ");
}
const matched = computed(() => {
  const open = last.value?.result?.open ?? [];
  return open.length === 0
    ? t("imports.overview.matchedNothing")
    : t("imports.overview.matched", { list: outstanding(open) });
});
function outstanding(open: Open[]): string {
  const parts = open.map((o, i) =>
    i === 0
      ? t("imports.dryRun.outstanding", { amount: money(o.outstanding, o.currency, locale.value), n: o.count }, o.count)
      : t("imports.dryRun.outstandingMore", { amount: money(o.outstanding, o.currency, locale.value), n: o.count }),
  );
  return new Intl.ListFormat(locale.value, { type: "conjunction" }).format(parts);
}

// Undo: the password first, when it was not typed lately, then the undo, which the page follows to its end.
const undoError = ref("");
const asking = ref(false);
let following = false;
async function undo(imp: Import): Promise<void> {
  undoError.value = "";
  const until = session.me?.recent_until;
  if ((!until || new Date(until).getTime() <= Date.now()) && !(await session.askForPassword())) {
    return;
  }
  asking.value = true;
  try {
    await withRecent(() => undoImport(imp.id));
    following = true;
    await standing.load();
    poll.follow();
  } catch (e) {
    undoError.value = whyNot(e);
  } finally {
    asking.value = false;
  }
}

// The undo this page began says so once it ends.
watch(undone, (now) => {
  if (now && following) {
    following = false;
    toasts.success(t("imports.done.undone"));
  }
});
</script>

<template>
  <SettingsPage :title="t('settings.data')" :sub="t('imports.sub')">
    <div v-if="standing.error.value && !data" class="alert alert-danger" role="alert">{{ standing.error.value }}</div>
    <SettingsSection v-if="data" :title="t('imports.section')" :sub="t('imports.sectionAbout')">
      <SettingRow :title="imported || undone ? t('imports.overview.came') : t('imports.overview.comes')">
        <div class="small" data-test="comes">
          <template v-if="list.length > 0">
            <template v-for="(k, i) in list" :key="k.kind">
              <template v-if="i > 0">{{ " · " }}</template>{{ name(k.kind) }}
              <b class="bc-num">{{ whole(k.count) }}</b>
            </template>
          </template>
          <template v-else-if="undone">{{ t("imports.overview.undone", { date: day(undone.imported_at) }) }}</template>
          <template v-else>{{ t("imports.overview.nothingYet") }}</template>
        </div>
        <template #source>
          <span>{{ source }}</span>
        </template>
      </SettingRow>

      <SettingRow
        v-if="imported && last"
        :title="t('imports.overview.imported')"
        :recent="!last.refusal && !undoing"
        data-test="imported"
      >
        <div>{{ importedLine }}</div>
        <div class="small text-body-secondary">{{ matched }}</div>
        <div v-if="undoing" class="mt-3">
          <RunProgress :imp="last" />
        </div>
        <div v-else-if="!last.refusal" class="mt-3">
          <button
            type="button"
            class="btn btn-outline-danger d-inline-flex align-items-center gap-2"
            :disabled="asking"
            @click="undo(last)"
          >
            <span v-if="asking" class="spinner-border spinner-border-sm" aria-hidden="true"></span>
            <i v-else class="bi bi-arrow-counterclockwise" aria-hidden="true"></i>{{ t("imports.done.undo") }}
          </button>
          <div v-if="undoError" class="alert alert-danger mt-3 mb-0" role="alert">{{ undoError }}</div>
        </div>
        <div v-else class="small text-body-secondary mt-2" data-test="no-undo">
          {{ t("imports.overview.noUndo", { reason: last.refusal }) }}
        </div>
        <template v-if="!last.refusal && !undoing" #source>
          <span>{{ t("imports.overview.undoAbout") }}</span>
        </template>
      </SettingRow>
      <SettingRow v-else :title="t('imports.overview.lastDryRun')" data-test="last-dry-run">
        <template v-if="dryRun">
          <div>{{ dryRunLine }}</div>
          <div v-if="wouldCome" class="small text-body-secondary">{{ wouldCome }}</div>
        </template>
        <div v-else>{{ t("imports.overview.none") }}</div>
        <template #source>
          <span>{{ dryRun ? t("imports.overview.kept") : t("imports.overview.noneAbout") }}</span>
        </template>
      </SettingRow>

      <div class="bc-set-pad py-3 border-top d-flex flex-wrap align-items-center gap-2">
        <span v-if="imported" class="small text-body-secondary">{{ t("imports.overview.onlyEmpty") }}</span>
        <template v-else>
          <RouterLink
            class="btn btn-primary d-inline-flex align-items-center gap-2"
            :to="{ name: 'admin-settings-data-import' }"
          >
            <i class="bi bi-box-arrow-in-right" aria-hidden="true"></i>{{ t("imports.overview.start") }}
          </RouterLink>
          <span class="small text-body-secondary">
            {{ t("imports.overview.startAbout") }}
            <a class="d-block" :href="sampleURL()" download>{{ t("imports.overview.sample") }}</a>
          </span>
        </template>
      </div>
    </SettingsSection>

    <SettingsSection v-if="data" :title="t('imports.csv.section')" :sub="t('imports.csv.sectionAbout')">
      <SettingRow :title="t('imports.csv.row')" :help="t('imports.csv.rowAbout')" data-test="csv">
        <RouterLink
          class="btn btn-outline-secondary d-inline-flex align-items-center gap-2"
          :to="{ name: 'admin-settings-data-csv' }"
        >
          <i class="bi bi-filetype-csv" aria-hidden="true"></i>{{ t("imports.csv.start") }}
        </RouterLink>
        <div class="d-flex flex-wrap align-items-center column-gap-2 mt-2 small">
          <span class="text-body-secondary">
            <i class="bi bi-download" aria-hidden="true"></i> {{ t("imports.csv.samples") }}
          </span>
          <a
            v-for="kind in csvKinds"
            :key="kind"
            class="btn btn-link btn-sm p-0"
            :href="sampleURL(`${kind}.csv`)"
            download
          >
            {{ t(`imports.csv.sample.${kind}`) }}
          </a>
        </div>
        <template #source>
          <span>{{ t("imports.csv.firstDryRun") }}</span>
        </template>
      </SettingRow>
    </SettingsSection>

    <ExportSection v-if="data" />
  </SettingsPage>
</template>
