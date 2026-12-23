<!-- SPDX-License-Identifier: Apache-2.0 -->
<script setup lang="ts">
import { computed, onBeforeUnmount, onMounted, ref } from "vue";
import { useI18n } from "vue-i18n";
import { RouterLink, type RouteLocationRaw } from "vue-router";

import SettingsSection from "@/components/SettingsSection.vue";
import { useLoad } from "@/composables/useLoad";
import { usePageToasts } from "@/composables/usePageToasts";
import {
  getServer,
  type Health,
  type ServerDirectory,
  type ServerDirectoryStep,
  type ServerEvents,
  type ServerReport,
  type ServerWorker,
  type Value,
} from "@/features/settings/api";
import SaveBar from "@/features/settings/components/SaveBar.vue";
import SettingRow from "@/features/settings/components/SettingRow.vue";
import SettingsPage from "@/features/settings/components/SettingsPage.vue";
import { serverHost } from "@/features/settings/composables/useDirectoryWords";
import { useSettingsForm } from "@/features/settings/composables/useSettingsForm";
import { useAdminSessionStore } from "@/stores/adminSession";
import { calendarDay, clockTime, dayAndTime, daysAgo, shortDay, timeOfDay, wallHour } from "@/utils/dates";
import { startSentence } from "@/utils/words";
import { sentences } from "@/utils/lists";
import { namedZone } from "@/utils/zones";

// Settings › Server: whether BillCycle is well, the jobs that run on their own, when those that run once a day do, the
// log level, and what the server's environment set. Whoever may see settings reads it; only an Admin changes the times
// and the log level (settings.server).
//
// The report asks each part again: when the page opens, at Check now, and every minute while it is open, when the
// settings are read again too unless a change is being made. The report keeps the side nav's dots as current as
// itself. Debug logging goes back to info on its own after the time chosen, which the page says once it is saved.
//
// Workers have every worker the drawing has; admin's own address joins the environment once its listener is built
// (ADMIN_ADDR). The directory has a row while it is on. Each payment provider's row, Stripe's and PayPal's, or the
// development stand-ins', says how its events stand, and the trouble the hourly catch-up on them is in, which has no
// row of its own. Two workers have rows the drawing has not: the milestones' run, which drafts the invoices of the
// day's dated milestones, beside the subscriptions' runs; and the domain check, which checks each day that the domain
// email is from lets the mail server send for it, beside mail, leading to Sending mail when something there needs a
// look. Nor has the drawing the section that sets when the daily workers run, which is drawn as Logging is.
const CHECK_EVERY = 60_000;
const ENGINES = ["sqlite", "postgres", "mysql", "mariadb"];
const JOBS = [
  "subscriptions",
  "milestones",
  "autopay",
  "reminders",
  "mail",
  "bounces",
  "domain_check",
  "payment_events",
  "card_expiry",
  "sending",
  "cleanup",
];
const PROVIDERS = ["stripe", "paypal", "dev", "dev_paypal"];
const LEVELS = ["debug", "info", "warn", "error"];
const FORS = ["1h", "24h", "until_changed"];
// The variables that say where the database is, by engine: SQLite needs only its file.
const DATABASE_VARIABLES: Record<string, string[]> = {
  sqlite: ["DB_DRIVER", "DB_NAME"],
  postgres: ["DB_DRIVER", "DB_HOST", "DB_PORT", "DB_NAME", "DB_USER", "DB_PASSWORD", "DB_SSLMODE"],
  mysql: ["DB_DRIVER", "DB_HOST", "DB_PORT", "DB_NAME", "DB_USER", "DB_PASSWORD"],
};

const { t, locale } = useI18n();
const session = useAdminSessionStore();
const toasts = usePageToasts();
const form = useSettingsForm("server");
const { values, settings, refused } = form;
const report = useLoad(getServer);
const checking = ref(false);
let ticker: number | undefined;

async function check(): Promise<void> {
  if (checking.value) {
    return;
  }
  checking.value = true;
  try {
    await report.load();
  } finally {
    checking.value = false;
  }
}
// tick is the page's own look every minute: the report, and the settings unless a change is being made, so that debug
// is seen to end when it does.
function tick(): void {
  void report.load();
  if (form.ready.value && form.dirty.value.length === 0 && !form.busy.value) {
    void form.load();
  }
}
onMounted(() => {
  void form.load();
  void check();
  ticker = window.setInterval(tick, CHECK_EVERY);
});
onBeforeUnmount(() => window.clearInterval(ticker));

const data = computed(() => report.data.value);
const health = computed(() => data.value?.health ?? form.health.value);

// ---- Times and words
// moment is when something began: the time alone today, and the day too before then.
function moment(iso: string): string {
  return daysAgo(iso) === 0 ? timeOfDay(iso) : dayAndTime(iso);
}
const list = (items: string[]): string => new Intl.ListFormat(locale.value, { type: "conjunction" }).format(items);
const engineName = (engine: string): string => (ENGINES.includes(engine) ? t(`server.engines.${engine}`) : engine);

// problemSince is what went wrong, in the server's words, and since when: the part before the server's first colon
// leads, as the drawing has it ("Could not reach mail.example.com:587 since 9:40 AM: it did not answer in time.").
function problemSince(problem: string, since: string): string {
  const when = moment(since);
  const cut = problem.indexOf(": ");
  const lead = startSentence(cut < 0 ? problem : problem.slice(0, cut));
  let more = cut < 0 ? "" : problem.slice(cut + 2);
  if (!more) {
    return t("server.problemSinceShort", { problem: lead, when });
  }
  if (!/[.!?]$/.test(more)) {
    more += ".";
  }
  return t("server.problemSince", { problem: lead, when, more });
}

// ---- Health
interface Part {
  key: string;
  title: string;
  detail: string;
  state: Health;
}
function databaseSaid(r: ServerReport): string {
  const d = r.database;
  if (d.problem) {
    return t("server.unanswered", { where: d.where, problem: d.problem });
  }
  const took = d.took_ms < 1 ? t("server.tookUnder") : t("server.took", { n: d.took_ms });
  const said = { engine: engineName(d.engine), version: d.version, where: d.where, took };
  const answered = d.engine === "sqlite" ? t("server.answeredFile", said) : t("server.answered", said);
  const tables = d.missing.length > 0 ? t("server.missing", { missing: list(d.missing) }) : t("server.current");
  return `${answered} ${tables}`;
}
function mailSaid(r: ServerReport): string {
  const m = r.mail;
  if (m.failing_since) {
    return problemSince(m.problem, m.failing_since);
  }
  if (m.held) {
    return t("server.held");
  }
  if (r.environment.mail_sender === "log") {
    return t("server.logged");
  }
  return m.last_sent_at ? t("server.lastSent", { when: dayAndTime(m.last_sent_at) }) : t("server.nothingSent");
}
// eventsSaid is a payment provider's row, as the drawing words it ("Last payment event today, 4:02 PM. All
// processed."), with what the hourly catch-up could not do, and since when.
function eventsSaid(e: ServerEvents): string {
  const said = [
    e.last_at ? t("server.lastEvent", { when: dayAndTime(e.last_at) }) : t("server.noEvent"),
    e.failed > 0 ? t("server.eventsFailed", e.failed) : t("server.allProcessed"),
  ];
  if (e.catch_up_failing_since) {
    said.push(problemSince(e.catch_up_problem, e.catch_up_failing_since));
  }
  return sentences(said);
}
// directorySaid is the directory's row, as the drawing words it ("dc1.example.com answered in 84 ms."): each server
// that did not answer, by its name and what it said, before the one that did; and, after one refused the bind account,
// when it is asked again, which is not sooner, so that the directory does not lock the account out.
function directorySaid(d: ServerDirectory): string {
  if (d.unusable) {
    return t("server.directoryUnusable", { problem: d.unusable });
  }
  const said = d.failed.map((step) =>
    t(`server.directoryFailed.${failedKey(step)}`, { server: serverHost(step.server), detail: step.detail }),
  );
  if (d.server) {
    const took = d.took_ms < 1 ? t("server.tookUnder") : t("server.took", { n: d.took_ms });
    said.push(t("server.directoryAnswered", { server: serverHost(d.server), took }));
  }
  if (d.failed.some((step) => step.name === "bind" && step.why === "refused")) {
    said.push(t("server.directoryLeftAlone", { when: moment(d.next_at) }));
  }
  return sentences(said);
}
// failedKey is the words for a step that failed: a server not answering as it should, by why; one that answered, by
// the step.
function failedKey(step: ServerDirectoryStep): string {
  switch (step.why) {
    case "not_answering":
      return "notAnswering";
    case "not_trusted":
      return "notTrusted";
    case "not_encrypted":
      return "notEncrypted";
  }
  if (step.name === "bind") {
    return step.why === "refused" ? "bindRefused" : "bindOther";
  }
  return "base";
}
const parts = computed<Part[]>(() => {
  const r = data.value;
  if (!r) {
    return [];
  }
  return [
    {
      key: "version",
      title: t("server.version", { version: r.version }),
      detail: t("server.upSince", { when: moment(r.started_at) }),
      state: "ok",
    },
    { key: "database", title: t("server.database"), detail: databaseSaid(r), state: r.database.state },
    ...r.events.map((e) => ({
      key: `provider-${e.provider}`,
      title: PROVIDERS.includes(e.provider) ? t(`server.providers.${e.provider}`) : e.provider,
      detail: eventsSaid(e),
      state: e.state,
    })),
    { key: "mail", title: t("server.mail"), detail: mailSaid(r), state: r.mail.state },
    ...(r.directory
      ? [
          {
            key: "directory",
            title: t("server.directory"),
            detail: directorySaid(r.directory),
            state: r.directory.state,
          },
        ]
      : []),
  ];
});
const stateClass = (state: Health): string =>
  state === "ok" ? "text-body-secondary" : state === "warn" ? "text-warning" : "text-danger fw-semibold";
const failingSince = computed(() => {
  const at = data.value?.mail.state === "danger" ? data.value.mail.failing_since : null;
  return at ? moment(at) : "";
});

// ---- Workers
interface Job {
  name: string;
  title: string;
  what: string;
  state: Health;
  lastRun: string;
  result: string;
  resultClass: string;
  // Where what it did leads: the payment events waiting for a replay, on Payment events, for a role that may read
  // them, as the drawing has it, and what the domain check found worth a look, on Sending mail; null for the rest.
  to: RouteLocationRaw | null;
  // What went wrong, for a worker whose trouble Health does not already say.
  problem: string;
}
function job(w: ServerWorker, r: ServerReport): Job {
  const known = JOBS.includes(w.name);
  const out: Job = {
    name: w.name,
    title: known ? t(`server.jobs.${w.name}.name`) : w.name,
    what: known ? t(`server.jobs.${w.name}.what`, { at: w.runs_at ? wallHour(w.runs_at) : "" }) : "",
    state: w.state,
    lastRun: w.last_run_at ? dayAndTime(w.last_run_at) : "",
    result: "",
    resultClass: "text-body-secondary",
    to: null,
    problem: "",
  };
  if (w.failing_since) {
    out.result = t("server.failingSince", { when: moment(w.failing_since) });
    if (w.name === "mail" && r.mail.queued > 0) {
      out.result += ` · ${t("server.waits")}`;
    }
    out.resultClass = "text-danger fw-semibold";
    out.problem = w.name === "mail" ? "" : startSentence(w.problem);
  } else if (w.late) {
    out.result = t("server.late");
    out.resultClass = "text-warning";
  } else if (!w.last_run_at) {
    out.result = "";
  } else if (w.name === "mail") {
    out.result = r.mail.last_subject
      ? t("server.sent", { subject: r.mail.last_subject })
      : t("server.nothingSentShort");
  } else if (w.name === "reminders") {
    out.result = t("server.jobs.reminders.result", w.count);
  } else if (w.name === "subscriptions") {
    out.result = t("server.jobs.subscriptions.result", w.count);
  } else if (w.name === "milestones") {
    out.result = t("server.jobs.milestones.result", w.count);
  } else if (w.name === "autopay") {
    out.result = t("server.jobs.autopay.result", w.count);
    if (w.next_on) {
      out.result += ` · ${t("server.jobs.autopay.next", { day: calendarDay(w.next_on) })}`;
    }
  } else if (w.name === "card_expiry") {
    out.result = t("server.jobs.card_expiry.result", w.count);
  } else if (w.name === "bounces") {
    out.result = t("server.jobs.bounces.result", w.count);
    if (w.count > 0 && session.can("records.read")) {
      out.to = { name: "admin-emails", query: { status: "failed" } };
    }
  } else if (w.name === "domain_check") {
    out.result = t("server.jobs.domain_check.result", w.count);
    if (w.count > 0) {
      out.to = { name: "admin-settings-mail" };
    }
  } else if (w.name === "payment_events") {
    out.result =
      r.failed_events > 0
        ? t("server.jobs.payment_events.waiting", r.failed_events)
        : t("server.jobs.payment_events.processed");
    if (r.failed_events > 0 && session.can("records.read")) {
      out.to = { name: "admin-payment-events", query: { status: "failed" } };
    }
  } else {
    out.result = t("server.done");
  }
  return out;
}
const jobs = computed<Job[]>(() => {
  const r = data.value;
  return r ? r.workers.map((w) => job(w, r)) : [];
});

const canChange = computed(() => session.can("settings.server"));

// ---- When the daily workers run
// Each worker that runs once a day has a setting that says when, by the business's clock, called what its row above is.
// A time is chosen by that clock whatever zone times are shown in, as the day it is the time of is the business's too;
// under it is what it is in the zone shown, when that is another. What a time does that its name does not say is said
// under the name: midnight is the start of a day, and autopay leaves nothing until the next.
const TIMES = ["subscriptions_at", "milestones_at", "autopay_at", "reminders_at", "domain_check_at", "card_expiry_at"];
const TIME_HELPS: Record<string, () => string> = {
  subscriptions_at: () => t("server.times.subscriptionsHelp", { time: clockTime("00:00") }),
  autopay_at: () => t("server.times.autopayHelp"),
};
const zoneName = computed(() => {
  const zone = String(form.other("general", "time_zone")?.value ?? "UTC");
  const name = namedZone(zone);
  return name ? t(`zones.${name}`) : zone;
});
const timeRows = computed(() =>
  TIMES.flatMap((name) => {
    const setting = settings.value[name];
    if (!setting) {
      return [];
    }
    const chosen = String(values[name]);
    return {
      name,
      title: t(`server.jobs.${name.replace(/_at$/, "")}.name`),
      help: TIME_HELPS[name]?.() ?? "",
      setting,
      dirty: form.isDirty(name),
      was: clockTime(String(setting.value)),
      byDefault: clockTime(String(setting.default)),
      error: refused.setting === name ? refused.message : "",
      inZoneShown: wallHour(chosen) === clockTime(chosen) ? "" : wallHour(chosen),
    };
  }),
);

// ---- Logging
const levelChoices = computed(() => settings.value.log_level?.choices ?? []);
const forChoices = computed(() => settings.value.debug_for?.choices ?? []);
const debugging = computed(() => values.log_level === "debug");
const levelSaid = (v: Value | null | undefined): string =>
  typeof v === "string" && LEVELS.includes(v) ? t(`server.levels.${v}`) : String(v ?? "");
// said is a level in words, with how long debug lasts when it is debug: "info", "debug for 1 hour".
function said(level: Value | null | undefined, lasts: Value | null | undefined): string {
  return level === "debug" && typeof lasts === "string" && FORS.includes(lasts)
    ? t(`server.wasDebug.${lasts}`)
    : levelSaid(level);
}
// The row stands for the level and how long debug lasts, which is the level's while it is debug: changed when either
// is, by whoever last changed the level, or how long debug lasts while it is debug.
const LOGGING = ["log_level", "debug_for"];
const loggingRow = computed(() => {
  const level = settings.value.log_level;
  const lasts = settings.value.debug_for;
  const stamps = [level?.changed, level?.value === "debug" ? lasts?.changed : null];
  const changed = stamps.filter((c) => c != null).sort((a, b) => b.at.localeCompare(a.at))[0] ?? null;
  return {
    setting: level ? { ...level, changed } : null,
    dirty: LOGGING.some((n) => form.isDirty(n)),
    was: said(level?.value, lasts?.value),
    byDefault: said(level?.default, lasts?.default),
    error: LOGGING.includes(refused.setting) ? refused.message : "",
  };
});
function resetLogging(): void {
  LOGGING.forEach((n) => form.reset(n));
}
const ends = computed(() => {
  const at = form.debugEndsAt.value;
  if (!at || loggingRow.value.dirty) {
    return "";
  }
  return daysAgo(at) === 0
    ? t("server.endsToday", { time: timeOfDay(at) })
    : t("server.endsLater", { day: shortDay(at), time: timeOfDay(at) });
});
const unplaced = computed(() =>
  refused.message && ![...TIMES, ...LOGGING].includes(refused.setting) ? refused.message : "",
);

// changed is how many rows the form's Save would save, each time a row of its own.
const changed = computed(() => TIMES.filter((n) => form.isDirty(n)).length + (loggingRow.value.dirty ? 1 : 0));
async function submit(): Promise<void> {
  if (!canChange.value || form.busy.value || changed.value === 0) {
    return;
  }
  const retimed = TIMES.some((n) => form.isDirty(n));
  if (await form.save()) {
    toasts.success(t("settings.save.saved"));
    if (retimed) {
      // The workers above say when each runs.
      void report.load();
    }
  }
}

// ---- The environment
interface EnvRow {
  key: string;
  title: string;
  help: string;
  value: string;
  variables: string[];
  // Decided as this BillCycle was built, so that its variable changes nothing.
  builtIn?: boolean;
}
const envRows = computed<EnvRow[]>(() => {
  const r = data.value;
  if (!r) {
    return [];
  }
  const e = r.environment;
  const engine = r.database.engine || e.database_driver;
  return [
    { key: "addr", title: t("server.addr"), help: t("server.addrHelp"), value: e.addr, variables: ["ADDR"] },
    {
      key: "public_url",
      title: t("server.publicUrl"),
      help: t("server.publicUrlHelp"),
      value: e.public_url,
      variables: ["PUBLIC_URL"],
    },
    {
      key: "admin_url",
      title: t("server.adminUrl"),
      help: e.admin_url ? t("server.adminUrlSet", { addr: e.admin_addr }) : t("server.adminUrlHelp"),
      value: e.admin_url,
      variables: ["ADMIN_ADDR", "ADMIN_PUBLIC_URL"],
    },
    {
      key: "app_env",
      title: t("server.appEnv"),
      help: t("server.appEnvHelp"),
      value: e.app_env,
      variables: ["APP_ENV"],
      builtIn: e.app_env_built_in,
    },
    { key: "log_format", title: t("server.logFormat"), help: "", value: e.log_format, variables: ["LOG_FORMAT"] },
    {
      key: "database",
      title: t("server.database"),
      help: ENGINES.includes(engine) ? t(`server.databaseHelp.${engine}`) : "",
      value: e.database,
      variables: DATABASE_VARIABLES[e.database_driver] ?? ["DB_DRIVER"],
    },
  ];
});
const moreEnvRows = computed<EnvRow[]>(() => {
  const e = data.value?.environment;
  if (!e) {
    return [];
  }
  return [
    {
      key: "trusted_proxies",
      title: t("server.proxies"),
      help: t("server.proxiesHelp"),
      value: e.trusted_proxies.join(", "),
      variables: ["TRUSTED_PROXIES"],
    },
    {
      key: "stand_ins",
      title: t("server.standIns"),
      help: t("server.standInsHelp"),
      // Each stand-in in use, as the variable that sets it says it.
      value: [
        e.mail_sender === "log" ? "MAIL_SENDER=log" : "",
        e.billing_provider === "dev" ? "BILLING_PROVIDER=dev" : "",
      ]
        .filter(Boolean)
        .join(", "),
      variables: ["MAIL_SENDER", "BILLING_PROVIDER"],
    },
  ];
});
</script>

<template>
  <SettingsPage :title="t('settings.server')" :sub="t('server.sub')" :health="health">
    <div v-if="report.error.value && !data" class="alert alert-danger" role="alert">{{ report.error.value }}</div>
    <template v-if="data">
      <div
        v-if="failingSince"
        class="alert alert-danger d-flex gap-2 align-items-start bc-alert-acts mb-3"
        role="alert"
      >
        <i class="bi bi-exclamation-octagon-fill flex-none mt-1" aria-hidden="true"></i>
        <div class="flex-grow-1 min-w-0">
          <b>{{ t("server.alarm.title") }}</b> {{ t("server.alarm.more", { when: failingSince }) }}
        </div>
        <div class="flex-none d-flex flex-wrap gap-2 bc-alert-act">
          <RouterLink class="btn btn-outline-secondary btn-sm" :to="{ name: 'admin-settings-mail' }">
            {{ t("server.alarm.open") }}
          </RouterLink>
        </div>
      </div>

      <SettingsSection :title="t('server.health')">
        <ul class="list-group list-group-flush">
          <li v-for="p in parts" :key="p.key" class="list-group-item d-flex align-items-start gap-3 py-3">
            <span class="bc-dot" :class="p.state" aria-hidden="true"></span>
            <div class="flex-grow-1 min-w-0 bc-dotted">
              <div class="fw-semibold">{{ p.title }}</div>
              <div class="small text-body-secondary">{{ p.detail }}</div>
            </div>
            <span class="small text-nowrap" :class="stateClass(p.state)">{{ t(`server.states.${p.state}`) }}</span>
          </li>
        </ul>
        <div class="bc-set-pad py-3 border-top">
          <div class="d-flex flex-wrap align-items-center gap-2">
            <button
              type="button"
              class="btn btn-outline-secondary d-inline-flex align-items-center gap-2"
              :disabled="checking"
              @click="check"
            >
              <span v-if="checking" class="spinner-border spinner-border-sm" aria-hidden="true"></span>
              <i v-else class="bi bi-arrow-clockwise" aria-hidden="true"></i>{{ t("server.check") }}
            </button>
            <span class="small text-body-secondary">{{ t("server.checkAbout") }}</span>
          </div>
          <div v-if="report.error.value" class="alert alert-danger mt-3 mb-0" role="alert">
            {{ t("server.checkFailed", { problem: report.error.value }) }}
          </div>
        </div>
      </SettingsSection>

      <SettingsSection :title="t('server.workers')" :sub="t('server.workersAbout')">
        <ul class="list-group list-group-flush">
          <li
            v-for="j in jobs"
            :key="j.name"
            class="list-group-item py-3"
            :class="{ 'list-group-item-danger': j.state === 'danger' }"
          >
            <div class="d-flex flex-wrap gap-2 gap-md-4">
              <div class="d-flex align-items-start gap-2 flex-grow-1 min-w-0 bc-set-job">
                <span class="bc-dot" :class="j.state" aria-hidden="true"></span>
                <div class="min-w-0 bc-dotted">
                  <div class="fw-semibold">{{ j.title }}</div>
                  <div class="small text-body-secondary">{{ j.what }}</div>
                </div>
              </div>
              <div class="small bc-set-run">
                <div v-if="j.lastRun">
                  {{ t("server.lastRun") }} <b class="text-nowrap">{{ j.lastRun }}</b>
                </div>
                <div v-else>{{ t("server.notRun") }}</div>
                <div v-if="j.result" :class="j.resultClass">
                  <RouterLink v-if="j.to" :to="j.to">{{ j.result }}</RouterLink><template v-else>{{
                    j.result
                  }}</template>
                </div>
                <div v-if="j.problem" class="text-break">{{ j.problem }}</div>
              </div>
            </div>
          </li>
        </ul>
      </SettingsSection>
    </template>

    <div v-if="form.loadError.value" class="alert alert-danger" role="alert">{{ form.loadError.value }}</div>
    <form v-if="form.ready.value" novalidate @submit.prevent="submit">
      <fieldset :disabled="!canChange">
        <SettingsSection :title="t('server.times.title')" :sub="t('server.times.about', { zone: zoneName })">
          <SettingRow
            v-for="{ name, inZoneShown, ...row } in timeRows"
            :key="name"
            v-slot="c"
            v-bind="row"
            @reset="form.reset(name)"
          >
            <div class="bc-level">
              <select
                v-model="values[name]"
                class="form-select"
                :class="{ 'is-invalid': c.invalid }"
                :aria-labelledby="c.labelledby"
                :aria-describedby="c.describedby"
              >
                <option v-for="at in row.setting.choices ?? []" :key="at" :value="at">{{ clockTime(at) }}</option>
              </select>
            </div>
            <div v-if="inZoneShown" class="form-text">{{ t("server.times.inYours", { time: inZoneShown }) }}</div>
          </SettingRow>
        </SettingsSection>
        <SettingsSection :title="t('server.logging')">
          <SettingRow
            v-slot="c"
            v-bind="loggingRow"
            :title="t('server.level')"
            :help="t('server.levelHelp')"
            @reset="resetLogging"
          >
            <div class="bc-level">
              <select
                v-model="values.log_level"
                class="form-select"
                :class="{ 'is-invalid': c.invalid }"
                :aria-labelledby="c.labelledby"
                :aria-describedby="c.describedby"
              >
                <option v-for="l in levelChoices" :key="l" :value="l">{{ levelSaid(l) }}</option>
              </select>
            </div>
            <div v-if="debugging" class="bc-level mt-2">
              <select v-model="values.debug_for" class="form-select" :aria-label="t('server.forHowLong')">
                <option v-for="f in forChoices" :key="f" :value="f">
                  {{ FORS.includes(f) ? t(`server.debugFor.${f}`) : f }}
                </option>
              </select>
            </div>
            <div v-if="debugging && ends" class="form-text">{{ ends }}</div>
          </SettingRow>
          <div v-if="debugging" class="bc-set-pad pb-3">
            <div class="alert alert-warning d-flex gap-2 align-items-start mb-0" role="note">
              <i class="bi bi-exclamation-triangle-fill flex-none mt-1" aria-hidden="true"></i>
              <div class="flex-grow-1 min-w-0">{{ t("server.debugNote") }}</div>
            </div>
          </div>
          <div v-if="unplaced" class="bc-set-pad py-3 border-top">
            <div class="alert alert-danger mb-0" role="alert">{{ unplaced }}</div>
          </div>
          <SaveBar :count="changed" :busy="form.busy.value" :read-only="!canChange" @discard="form.discard" />
        </SettingsSection>
      </fieldset>
    </form>

    <SettingsSection v-if="data" :title="t('server.env')" :sub="t('server.envAbout')">
      <SettingRow
        v-for="row in envRows"
        :key="row.key"
        v-slot="c"
        :title="row.title"
        :help="row.help"
        :env="row.variables"
        :built-in="row.builtIn"
      >
        <input
          class="form-control"
          :class="{ 'font-monospace': !!row.value }"
          :value="row.value"
          :placeholder="t('server.notSet')"
          readonly
          :aria-labelledby="c.labelledby"
          :aria-describedby="c.describedby"
        />
      </SettingRow>
      <SettingRow v-slot="c" :title="t('server.secretKey')" :help="t('server.secretKeyHelp')" :env="['SECRET_KEY']">
        <div class="input-group">
          <span class="input-group-text"><i class="bi bi-lock-fill" aria-hidden="true"></i></span>
          <input
            class="form-control"
            :value="data.environment.secret_key_set ? t('server.secretKeySet') : t('server.secretKeyDevelopment')"
            readonly
            :aria-labelledby="c.labelledby"
            :aria-describedby="c.describedby"
          />
        </div>
      </SettingRow>
      <SettingRow
        v-for="row in moreEnvRows"
        :key="row.key"
        v-slot="c"
        :title="row.title"
        :help="row.help"
        :env="row.variables"
      >
        <input
          class="form-control"
          :class="{ 'font-monospace': !!row.value }"
          :value="row.value"
          :placeholder="t('server.notSet')"
          readonly
          :aria-labelledby="c.labelledby"
          :aria-describedby="c.describedby"
        />
      </SettingRow>
    </SettingsSection>
  </SettingsPage>
</template>
