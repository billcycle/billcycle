<!-- SPDX-License-Identifier: Apache-2.0 -->
<script setup lang="ts">
import { computed, onBeforeUnmount, onMounted, reactive, ref, watch } from "vue";
import { useI18n } from "vue-i18n";

import { refusedField } from "@/api/http";
import SettingsSection from "@/components/SettingsSection.vue";
import { useLoad } from "@/composables/useLoad";
import { useRecent } from "@/composables/useRecent";
import { useWhyNot } from "@/composables/useWhyNot";
import {
  exportEverything,
  exportFileURL,
  exportPeriod,
  getExports,
  type Export,
  type ExportKind,
} from "@/features/data/api";
import ExportProgress from "@/features/data/components/ExportProgress.vue";
import { useImportPoll } from "@/features/data/composables/useImportPoll";
import SettingRow from "@/features/settings/components/SettingRow.vue";
import { useAdminSessionStore } from "@/stores/adminSession";
import {
  calendarDay,
  dayAndYear,
  daysApart,
  fromToday,
  localDay,
  monthAndYear,
  monthName,
  timeOfDay,
} from "@/utils/dates";

// Settings › Import & export's Export, as the drawing has it: Everything, with Export everything; For your accountant,
// a period's invoices, payments, credit notes and refunds, this year's so far where the business is unless it is
// changed; and Earlier exports. Each is made in the background. While one is, its row shows its bar in place of its
// button, and the page follows it, asking each second; whoever starts another of its kind meanwhile is shown the one
// being made, under the server's refusal, which names who started it.
//
// Earlier exports lists the rest, the latest first: one kept says until when, with Download beside it, which the
// drawing does not show, and loses it as its day ends, though the page asks nothing of the server meanwhile; one expired
// says so, as drawn; one that failed says why, in words that say to start it again. The server lists every export being
// made, however many were made since, so that its bar stays until it is made. A read that fails is said above the rows,
// which stay as they were last read, until one goes well.
//
// Export everything asks for the password first, as the drawing's chip says, when it was not typed lately: it is
// everything BillCycle holds.
const { t, locale } = useI18n();
const session = useAdminSessionStore();
const withRecent = useRecent();
const whyNot = useWhyNot();
const exports = useLoad(getExports);
const list = computed(() => exports.data.value?.items ?? []);

const being = (kind: ExportKind): Export | null =>
  list.value.find((e) => e.kind === kind && e.status === "making") ?? null;
const everything = computed(() => being("everything"));
const accountant = computed(() => being("accountant"));
const earlier = computed(() => list.value.filter((e) => e.status !== "making"));

// The time of the last answer, which how long ago one being made was started is counted to, and whether one made is
// still kept.
const now = ref(Date.now());
async function load(): Promise<void> {
  await exports.load();
  now.value = Date.now();
}
const poll = useImportPoll(load, () => !!everything.value || !!accountant.value);

// kept is whether an export's file can still be downloaded: made, and its day not over.
const kept = (e: Export): boolean =>
  e.status === "made" && !!e.expires_at && new Date(e.expires_at).getTime() > now.value;

// As the first of the kept exports' days ends, the time is taken again, which takes its Download away, and the list is
// read again, which then says it expired.
let ending: ReturnType<typeof setTimeout> | undefined;
watch(
  [list, now],
  () => {
    clearTimeout(ending);
    const next = Math.min(...list.value.filter(kept).map((e) => new Date(e.expires_at!).getTime()));
    if (Number.isFinite(next)) {
      ending = setTimeout(
        () => {
          now.value = Date.now();
          void load();
        },
        Math.max(0, next - Date.now()),
      );
    }
  },
  { immediate: true },
);
onBeforeUnmount(() => clearTimeout(ending));

// The period is this year's so far, where the business is, until it is changed.
const period = reactive({ from: "", until: "" });
watch(
  () => exports.data.value?.today ?? "",
  (today) => {
    if (today && !period.until) {
      period.from = `${today.slice(0, 4)}-01-01`;
      period.until = today;
    }
  },
);

onMounted(async () => {
  await load();
  poll.follow();
});

// Export everything: the password first, when it was not typed lately, then the export, which the page follows.
const everythingError = ref("");
const startingEverything = ref(false);
async function startEverything(): Promise<void> {
  everythingError.value = "";
  const until = session.me?.recent_until;
  if ((!until || new Date(until).getTime() <= Date.now()) && !(await session.askForPassword())) {
    return;
  }
  startingEverything.value = true;
  try {
    await withRecent(() => exportEverything());
  } catch (e) {
    everythingError.value = whyNot(e);
  } finally {
    startingEverything.value = false;
  }
  await load();
  poll.follow();
}

// Export the period. A day refused is said under its box; any other refusal under the button, or under the bar of the
// export for the accountant being made.
const periodError = ref("");
const periodField = ref("");
const startingPeriod = ref(false);
const fieldError = (field: "from" | "until"): string => (periodField.value === field ? periodError.value : "");
async function startPeriod(): Promise<void> {
  periodError.value = "";
  periodField.value = "";
  startingPeriod.value = true;
  try {
    await exportPeriod(period.from, period.until);
  } catch (e) {
    periodError.value = whyNot(e);
    periodField.value = refusedField(e);
  } finally {
    startingPeriod.value = false;
  }
  await load();
  poll.follow();
}

// A refusal for another being made is said no more once it is made.
watch(everything, (e, was) => {
  if (!e && was) {
    everythingError.value = "";
  }
});
watch(accountant, (e, was) => {
  if (!e && was && !periodField.value) {
    periodError.value = "";
  }
});

// startedBy is who started one being made, and how long ago: "Started by Alex Rivera just now", "… 3 minutes ago".
function startedBy(e: Export): string {
  const seconds = Math.floor((now.value - new Date(e.created_at).getTime()) / 1000);
  const say = new Intl.RelativeTimeFormat(locale.value, { numeric: "auto" });
  let when = t("exports.justNow");
  if (seconds >= 3600) {
    when = say.format(-Math.floor(seconds / 3600), "hour");
  } else if (seconds >= 60) {
    when = say.format(-Math.floor(seconds / 60), "minute");
  }
  return t("exports.startedBy", { who: e.started_by, when });
}

// named is what an earlier export is of: everything, or the accountant's period.
function named(e: Export): string {
  return e.kind === "accountant"
    ? t("exports.named.accountant", { period: periodName(e.from_on, e.until_on) })
    : t("exports.named.everything");
}

// periodName is a period as the list names it: a whole month by its name, with its year when it is not this year where
// the business is ("November", "November 2025"); a whole year by its number; any other by its first and last days ("Jan 1
// to Dec 23").
function periodName(from: string, until: string): string {
  const [year, month] = from.split("-").map(Number);
  const last = new Date(year!, month!, 0).getDate();
  if (from.endsWith("-01") && until === `${from.slice(0, 8)}${String(last).padStart(2, "0")}`) {
    const thisYear = exports.data.value?.today.startsWith(from.slice(0, 4));
    return thisYear ? monthName(from) : monthAndYear(from, "long");
  }
  if (from.endsWith("-01-01") && until === `${year}-12-31`) {
    return String(year);
  }
  return t("exports.named.period", { from: calendarDay(from), until: calendarDay(until) });
}

// listed is the line under an earlier export: the day it was asked for, by whom, and how it stands.
function listed(e: Export): string {
  return t("exports.listed", { day: dayAndYear(localDay(e.created_at)), who: e.started_by, state: standing(e) });
}
function standing(e: Export): string {
  if (kept(e)) {
    return keptUntil(e.expires_at!);
  }
  return e.status === "failed" ? t("exports.failed") : t("exports.expired");
}

// keptUntil is when a kept export's file goes: the time alone when that is today, and with its day otherwise, "until
// tomorrow, 3:15 PM", as it is kept a day.
function keptUntil(iso: string): string {
  const today = localDay(new Date(now.value).toISOString());
  const day = localDay(iso);
  return daysApart(today, day) === 0
    ? t("exports.keptUntil", { time: timeOfDay(iso) })
    : t("exports.keptUntilDay", { day: fromToday(day, today), time: timeOfDay(iso) });
}
</script>

<template>
  <SettingsSection :title="t('exports.section')" :sub="t('exports.sectionAbout')">
    <div v-if="exports.error.value" class="bc-set-pad py-3">
      <div class="alert alert-danger mb-0" role="alert">{{ exports.error.value }}</div>
    </div>
    <template v-if="exports.data.value">
      <SettingRow
        :title="t('exports.everything')"
        :help="t('exports.everythingAbout')"
        recent
        data-test="export-everything"
      >
        <ExportProgress v-if="everything" :made="everything" />
        <button
          v-else
          type="button"
          class="btn btn-outline-secondary d-inline-flex align-items-center gap-2"
          :disabled="startingEverything"
          @click="startEverything"
        >
          <span v-if="startingEverything" class="spinner-border spinner-border-sm" aria-hidden="true"></span>
          <i v-else class="bi bi-file-earmark-zip" aria-hidden="true"></i>{{ t("exports.exportEverything") }}
        </button>
        <div v-if="everythingError" class="alert alert-danger mt-3 mb-0" role="alert">{{ everythingError }}</div>
        <template #source>
          <span>{{ everything ? startedBy(everything) : t("exports.onlyAdmins") }}</span>
        </template>
      </SettingRow>

      <SettingRow :title="t('exports.accountant')" :help="t('exports.accountantAbout')" data-test="export-accountant">
        <ExportProgress v-if="accountant" :made="accountant" />
        <template v-else>
          <div class="row g-2 mb-2">
            <div class="col-6">
              <input
                v-model="period.from"
                type="date"
                class="form-control"
                :class="{ 'is-invalid': fieldError('from') }"
                :aria-label="t('exports.from')"
              />
              <div v-if="fieldError('from')" class="invalid-feedback">{{ fieldError("from") }}</div>
            </div>
            <div class="col-6">
              <input
                v-model="period.until"
                type="date"
                class="form-control"
                :class="{ 'is-invalid': fieldError('until') }"
                :aria-label="t('exports.until')"
              />
              <div v-if="fieldError('until')" class="invalid-feedback">{{ fieldError("until") }}</div>
            </div>
          </div>
          <button
            type="button"
            class="btn btn-outline-secondary btn-sm d-inline-flex align-items-center gap-2"
            :disabled="startingPeriod"
            @click="startPeriod"
          >
            <span v-if="startingPeriod" class="spinner-border spinner-border-sm" aria-hidden="true"></span>
            <i v-else class="bi bi-filetype-csv" aria-hidden="true"></i>{{ t("exports.exportPeriod") }}
          </button>
        </template>
        <div v-if="periodError && !periodField" class="alert alert-danger mt-3 mb-0" role="alert">
          {{ periodError }}
        </div>
        <template #source>
          <span>{{ accountant ? startedBy(accountant) : t("exports.thisYear") }}</span>
        </template>
      </SettingRow>

      <SettingRow :title="t('exports.earlier')" data-test="earlier-exports">
        <ul v-if="earlier.length > 0" class="list-unstyled mb-0 d-grid gap-2 small">
          <li v-for="e in earlier" :key="e.id" class="d-flex align-items-start gap-2" :data-test="`export-${e.id}`">
            <i
              class="bi flex-none text-body-secondary mt-1"
              :class="e.kind === 'accountant' ? 'bi-filetype-csv' : 'bi-file-earmark-zip'"
              aria-hidden="true"
            ></i>
            <div class="min-w-0">
              <div>{{ named(e) }}</div>
              <div class="text-body-secondary">{{ listed(e) }}</div>
              <div v-if="e.status === 'failed' && e.problem" class="text-danger">{{ e.problem }}</div>
            </div>
            <a
              v-if="kept(e)"
              class="btn btn-outline-secondary btn-sm d-inline-flex align-items-center gap-2 flex-none ms-auto"
              :href="exportFileURL(e.id)"
              download
            >
              <i class="bi bi-download" aria-hidden="true"></i>{{ t("exports.download") }}
            </a>
          </li>
        </ul>
        <div v-else>{{ t("exports.none") }}</div>
        <template #source>
          <span>{{ t("exports.logged") }}</span>
        </template>
      </SettingRow>
    </template>
  </SettingsSection>
</template>
