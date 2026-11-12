<!-- SPDX-License-Identifier: Apache-2.0 -->
<script setup lang="ts">
import { computed, onBeforeUnmount, onMounted, ref, watch } from "vue";
import { useI18n } from "vue-i18n";
import { RouterLink, useRoute, useRouter, type LocationQuery } from "vue-router";

import { errorMessage } from "@/api/http";
import EmptyState from "@/components/EmptyState.vue";
import HBars from "@/components/HBars.vue";
import PageHead from "@/components/PageHead.vue";
import { useLoad } from "@/composables/useLoad";
import { usePageCrumb } from "@/composables/usePageCrumb";
import { usePageTitle } from "@/composables/usePageTitle";
import { usePageToasts } from "@/composables/usePageToasts";
import { getDay, getWeek, removeTime, stopTimer, type Entry, type Listed, type Running } from "@/features/time/api";
import DayList from "@/features/time/components/DayList.vue";
import ReadyCard from "@/features/time/components/ReadyCard.vue";
import RunningNow from "@/features/time/components/RunningNow.vue";
import TimeModal from "@/features/time/components/TimeModal.vue";
import WeekGrid from "@/features/time/components/WeekGrid.vue";
import { useTimeWords } from "@/features/time/composables/useTimeWords";
import { useAdminSessionStore } from "@/stores/adminSession";
import { addDays, monthDay, weekColumn, weekdayAndDay } from "@/utils/dates";

// Time: the team's week, as drawn. Everybody who logs time sees everybody's: the timers running, each with its clock
// and Stop; the week, a row for each person, project and task with the hours each day; the week's hours by project,
// billable or not; and what is ready to invoice. A week with nothing logged says so, with the ways to log some.
// What is ready to invoice is not the week's: while anything is, Ready to invoice stays under the empty week, in the
// column it has beside the hours by project (not drawn, as the drawing's empty week has nothing ready either), so that
// a Monday morning, before anybody has logged time, does not hide last week's time not invoiced and its drafts.
//
// The week is this one unless the address names another by one of its days (?week=2026-11-23), which the arrows move
// through: Next week goes no further than this one, and Last week no further back than the first week anybody logged
// time in. Day shows one day of the week instead of the week (?day=2026-12-03): everybody's time on it, each with Edit
// and Remove for whoever may change it, and the week's other days to choose from, those to come not yet.
//
// Add time opens its window over the page, at an address of its own (?add=1), with a project chosen when the address
// names one (&project=12), as a project's Log time does; Start timer opens the same window without a person, a day or
// hours, as a timer is its starter's and runs from now, and waits while the person's own is running. What any of them
// changes is said, and the page is read again.
const { t } = useI18n();
const route = useRoute();
const router = useRouter();
const session = useAdminSessionStore();
const toasts = usePageToasts();
const words = useTimeWords();

const DAY = /^\d{4}-\d{2}-\d{2}$/;
const asDay = (value: unknown): string => (typeof value === "string" && DAY.test(value) ? value : "");
const day = computed(() => asDay(route.query.day));
const asked = computed(() => asDay(route.query.week));
const project = computed(() => {
  const n = Number(route.query.project);
  return Number.isInteger(n) && n > 0 ? n : null;
});

const week = useLoad(() => getWeek(day.value || asked.value));
const dayLoad = useLoad(() => getDay(day.value));
function reload(): void {
  void week.load();
  if (day.value) {
    void dayLoad.load();
  }
}
onMounted(reload);
watch([day, asked], reload);

const shown = computed(() => week.data.value);
const thisWeek = computed(() => shown.value !== null && shown.value.start === shown.value.this);
// Nothing logged in the week, and no timer running in it: the week has nobody in it.
const none = computed(() => shown.value !== null && shown.value.people.length === 0);
// The day the Day view shows, once it has been read; the last one read while the next is on its way.
const theDay = computed(() => (day.value ? dayLoad.data.value : null));

const sub = computed(() => {
  const w = shown.value;
  if (!w) {
    return "";
  }
  const from = monthDay(w.start);
  const to = monthDay(w.end);
  return none.value && thisWeek.value
    ? t("time.weekOfNone", { from, to })
    : t("time.weekOf", { from, to, year: w.end.slice(0, 4) });
});
const weekSub = computed(() => {
  const w = shown.value!;
  return t("time.weekSub", {
    logged: words.hours(w.minutes),
    billable: words.hours(w.billable),
    pct: words.pct(w.billable, w.minutes),
  });
});
const bars = computed(() =>
  (shown.value?.projects ?? []).map((b) => ({
    label: b.project?.name ?? t("time.noProject"),
    value: b.minutes,
    shown: words.hours(b.minutes),
    color: b.billable ? "var(--bc-accent)" : "var(--bc-accent-track)",
  })),
);

// The week's address, by its first day, and none for this week.
function weekQuery(start: string): LocationQuery {
  return start === shown.value?.this ? {} : { week: start };
}

// toWeek shows the week that starts on the day; the Day view stays the Day view, on the same day of that week, or today
// where that is to come.
function toWeek(start: string): void {
  const w = shown.value!;
  if (!day.value) {
    void router.push({ query: weekQuery(start) });
    return;
  }
  const same = addDays(start, Math.max(0, w.days.indexOf(day.value)));
  void router.push({ query: { day: same > w.today ? w.today : same } });
}

// The Day view opens on today in this week, and on the first day of any other.
function showDay(): void {
  const w = shown.value!;
  void router.push({ query: { day: thisWeek.value ? w.today : w.start } });
}
function showWeek(): void {
  void router.push({ query: weekQuery(shown.value!.start) });
}

// ---- who may do what
const me = computed(() => session.me?.id ?? 0);
const others = computed(() => session.can("time.edit_others"));
const canChange = (e: Listed): boolean => e.staff_id === me.value || others.value;
const canStop = (r: Running): boolean => r.staff_id === me.value || others.value;
const mine = computed(() => (shown.value?.running ?? []).some((r) => r.staff_id === me.value));

// ---- the clock, which moves on each second while a timer runs
const now = ref(Date.now());
let tick: ReturnType<typeof setInterval> | undefined;
watch(
  () => (shown.value?.running.length ?? 0) > 0,
  (running) => {
    clearInterval(tick);
    tick = undefined;
    if (running) {
      now.value = Date.now();
      tick = setInterval(() => (now.value = Date.now()), 1000);
    }
  },
  { immediate: true },
);
onBeforeUnmount(() => clearInterval(tick));

// The timer being stopped, and the time being removed, whose buttons wait meanwhile.
const stopping = ref(0);
async function stop(r: Running): Promise<void> {
  stopping.value = r.id;
  try {
    const logged = await stopTimer(r.id);
    toasts.success(t("time.timerStopped", { hours: words.hours(logged.minutes), name: r.person.name }));
  } catch (e) {
    toasts.error(errorMessage(e));
  } finally {
    stopping.value = 0;
    reload();
  }
}

const removing = ref(0);
async function remove(e: Listed): Promise<void> {
  removing.value = e.id;
  try {
    await removeTime(e.id);
    toasts.success(t("time.removed", { name: e.person.name, hours: words.hours(e.minutes) }));
  } catch (err) {
    toasts.error(errorMessage(err));
  } finally {
    removing.value = 0;
    reload();
  }
}

// ---- the window
const mode = ref<"add" | "edit" | "timer">("add");
const editing = ref<Listed | null>(null);
const windowOpen = ref(false);
const adding = computed(() => route.query.add === "1");
watch(
  adding,
  (now) => {
    if (now) {
      mode.value = "add";
      editing.value = null;
      windowOpen.value = true;
    } else if (mode.value === "add") {
      windowOpen.value = false;
    }
  },
  { immediate: true },
);
const addQuery = computed<LocationQuery>(() => ({ ...route.query, add: "1" }));

function startTimer(): void {
  mode.value = "timer";
  editing.value = null;
  windowOpen.value = true;
}
function edit(e: Listed): void {
  mode.value = "edit";
  editing.value = e;
  windowOpen.value = true;
}

// The window closed, whichever way, takes Add time out of the address, where it was.
function closed(): void {
  if (adding.value) {
    const query: LocationQuery = { ...route.query };
    delete query.add;
    delete query.project;
    void router.push({ query });
  }
}

function saved(entry: Entry, name: string, another: boolean): void {
  const hours = words.hours(entry.minutes);
  if (mode.value === "edit") {
    toasts.success(t("time.saved", { name, hours }));
  } else if (entry.staff_id === me.value) {
    toasts.success(t("time.logged", { hours }));
  } else {
    toasts.success(t("time.loggedFor", { hours, name }));
  }
  if (!another) {
    windowOpen.value = false;
  }
  reload();
}

function started(): void {
  toasts.success(t("time.timerStarted"));
  windowOpen.value = false;
  reload();
}

// The tab names the window while Add time is open; the bar behind it still says Time.
usePageTitle(() => (adding.value ? t("time.addTime") : ""));
usePageCrumb(() => t("time.title"));
</script>

<template>
  <PageHead :title="t('time.title')" :sub="sub">
    <template #actions>
      <div class="btn-group" role="group" :aria-label="t('time.weeks')">
        <button
          type="button"
          class="btn btn-outline-secondary d-inline-flex align-items-center gap-2"
          :title="t('time.lastWeek')"
          :aria-label="t('time.lastWeek')"
          :disabled="!shown || shown.start <= shown.first"
          @click="toWeek(addDays(shown!.start, -7))"
        >
          <i class="bi bi-chevron-left" aria-hidden="true"></i>
        </button>
        <button type="button" class="btn btn-outline-secondary" :disabled="!shown" @click="toWeek(shown!.this)">
          {{ t("time.thisWeek") }}
        </button>
        <button
          type="button"
          class="btn btn-outline-secondary d-inline-flex align-items-center gap-2"
          :title="t('time.nextWeek')"
          :aria-label="t('time.nextWeek')"
          :disabled="!shown || shown.start >= shown.this"
          @click="toWeek(addDays(shown!.start, 7))"
        >
          <i class="bi bi-chevron-right" aria-hidden="true"></i>
        </button>
      </div>
      <RouterLink :to="{ query: addQuery }" class="btn btn-outline-secondary d-inline-flex align-items-center gap-2">
        <i class="bi bi-plus-lg" aria-hidden="true"></i>{{ t("time.addTime") }}
      </RouterLink>
      <button
        type="button"
        class="btn btn-primary d-inline-flex align-items-center gap-2"
        :disabled="mine"
        :title="mine ? t('time.yoursRuns') : undefined"
        @click="startTimer"
      >
        <i class="bi bi-play-fill" aria-hidden="true"></i>{{ t("time.startTimer") }}
      </button>
    </template>
  </PageHead>
  <div v-if="week.error.value" class="alert alert-danger" role="alert">{{ week.error.value }}</div>
  <div v-if="day && dayLoad.error.value" class="alert alert-danger" role="alert">{{ dayLoad.error.value }}</div>

  <template v-if="shown">
    <RunningNow
      v-if="shown.running.length > 0"
      :running="shown.running"
      :now="now"
      :can-stop="canStop"
      :stopping="stopping"
      @stop="stop"
    />

    <div v-if="none" class="card" :class="{ 'mt-4': shown.running.length > 0 }" data-test="nothing-logged">
      <div class="card-header">
        <div class="min-w-0">
          <h2>{{ t("time.week") }}</h2>
        </div>
      </div>
      <div class="card-body">
        <EmptyState :title="thisWeek ? t('time.none') : t('time.noneThen')" :level="3">
          {{ t("time.noneMore") }}
          <template #actions>
            <button
              type="button"
              class="btn btn-primary d-inline-flex align-items-center gap-2"
              :disabled="mine"
              :title="mine ? t('time.yoursRuns') : undefined"
              @click="startTimer"
            >
              <i class="bi bi-play-fill" aria-hidden="true"></i>{{ t("time.startTimer") }}
            </button>
            <RouterLink
              :to="{ query: addQuery }"
              class="btn btn-outline-secondary d-inline-flex align-items-center gap-2"
            >
              <i class="bi bi-plus-lg" aria-hidden="true"></i>{{ t("time.addTime") }}
            </RouterLink>
          </template>
        </EmptyState>
      </div>
    </div>
    <div v-if="none && shown.ready.length > 0" class="row g-4 mt-0">
      <div class="col-xl-5">
        <ReadyCard :ready="shown.ready" />
      </div>
    </div>

    <template v-if="!none">
      <div :class="{ 'mt-4': shown.running.length > 0 }">
        <div v-if="day && theDay" class="card" data-test="day">
          <div class="card-header">
            <div class="min-w-0">
              <h2>{{ weekdayAndDay(theDay.day) }}</h2>
              <p class="bc-sub">
                {{ t("time.daySub", { logged: words.hours(theDay.minutes), billable: words.hours(theDay.billable) }) }}
              </p>
            </div>
            <div class="bc-acts">
              <div class="btn-group btn-group-sm" role="group" :aria-label="t('time.show')">
                <button type="button" class="btn btn-outline-secondary" aria-pressed="false" @click="showWeek">
                  {{ t("time.weekView") }}
                </button>
                <button type="button" class="btn btn-outline-secondary active" aria-pressed="true">
                  {{ t("time.dayView") }}
                </button>
              </div>
            </div>
          </div>
          <div class="card-body border-bottom py-2 overflow-auto">
            <div class="btn-group btn-group-sm" role="group" :aria-label="t('time.days')">
              <button
                v-for="d in theDay.days"
                :key="d"
                type="button"
                class="btn btn-outline-secondary text-nowrap"
                :class="{ active: d === theDay.day }"
                :aria-pressed="d === theDay.day"
                :disabled="d > theDay.today"
                @click="router.push({ query: { day: d } })"
              >
                {{ weekColumn(d) }}
              </button>
            </div>
          </div>
          <DayList :day="theDay" :can-change="canChange" :busy="removing" @edit="edit" @remove="remove" />
        </div>
        <div v-else-if="!day" class="card" data-test="week">
          <div class="card-header">
            <div class="min-w-0">
              <h2>{{ t("time.week") }}</h2>
              <p class="bc-sub">{{ weekSub }}</p>
            </div>
            <div class="bc-acts">
              <div class="btn-group btn-group-sm" role="group" :aria-label="t('time.show')">
                <button type="button" class="btn btn-outline-secondary active" aria-pressed="true">
                  {{ t("time.weekView") }}
                </button>
                <button type="button" class="btn btn-outline-secondary" aria-pressed="false" @click="showDay">
                  {{ t("time.dayView") }}
                </button>
              </div>
            </div>
          </div>
          <WeekGrid :week="shown" :now="now" />
        </div>
      </div>
      <div class="row g-4 mt-0">
        <div class="col-xl-7">
          <div class="card" data-test="by-project">
            <div class="card-header">
              <div class="min-w-0">
                <h2>{{ thisWeek ? t("time.byProject") : t("time.byProjectThen") }}</h2>
              </div>
            </div>
            <div class="card-body">
              <div class="bc-work-bars"><HBars :rows="bars" /></div>
              <div class="mt-3">
                <div class="bc-legend">
                  <span><i style="--c: var(--bc-accent)"></i>{{ t("time.billableKey") }}</span>
                  <span><i style="--c: var(--bc-accent-track)"></i>{{ t("time.notBillableKey") }}</span>
                </div>
              </div>
            </div>
          </div>
        </div>
        <div class="col-xl-5">
          <ReadyCard :ready="shown.ready" />
        </div>
      </div>
    </template>
  </template>

  <TimeModal
    v-model:open="windowOpen"
    :mode="mode"
    :entry="editing"
    :project="mode === 'add' ? project : null"
    :day="day"
    @saved="saved"
    @started="started"
    @closed="closed"
  />
</template>
