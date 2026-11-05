<!-- SPDX-License-Identifier: Apache-2.0 -->
<script setup lang="ts">
import "bootstrap/js/dist/dropdown";
import { computed, nextTick, reactive, ref, useId, useTemplateRef, watch } from "vue";
import { useI18n } from "vue-i18n";

import { errorMessage, isRefusal, refusedField } from "@/api/http";
import BaseModal from "@/components/BaseModal.vue";
import RecipientsField from "@/features/customers/components/RecipientsField.vue";
import type { Draft, Email, Later, Outgoing, Sent } from "@/features/invoices/api";
import { addDays, wallTime, weekday } from "@/utils/dates";
import { either, wayNames } from "@/utils/ways";
import { namedZone } from "@/utils/zones";

// The send window, as the drawing's: who the email goes to, its subject and its message, each as the customer's
// template writes them until they are changed here, and what sending does. The editor opens it to send a draft, which
// sending numbers (again false), and an invoice's page to send one again (again true), with a link of its own for each
// address. The email is asked for each time the window opens (load), so that it says what the invoice says as it was
// last kept; send sends it.
//
// What the server refuses is said under the field it names until that field is changed, and anything else under the
// fields. Once sent, the window closes, and only then says so (sent), so that a page that moves on when it hears does
// not take the window away half closed. Attach the PDF says whether the email carries the invoice's PDF, as Settings ›
// Invoices & quotes says until it is changed here.
//
// Send later, for a draft (later), sends the email at a time to come instead: tomorrow morning or Monday morning, at
// eight where the business is, from its menu, or a day and a time chosen in the window, which Schedule keeps. A time is
// a day and a time where the business is, as the server takes it, so that eight in the morning is eight there wherever
// the window is opened: the line under the fields says whose time they are, while a time written out, in the menu or a
// note, is in the zone times are shown in. The menu offers no time after the invoice falls due, which the server would
// refuse, and Send later is left out once the invoice is due already; a time from the menu the server refuses anyway is
// put in the day and time fields, with why, to choose another. Once kept, the window closes, then says so (scheduled).
// A draft scheduled already says when it goes, and the window sends it now or schedules it again.
//
// A draft's number is the next one when the window opens, and its email is written for it; but another invoice may be
// sent first, or the count raised, while the window is open. The server then refuses the draft rather than email a
// number it will not have, and names the one sending gives now: the window writes that one in where the email named the
// old, and says so above Send, so that the email is checked before it goes.
const open = defineModel<boolean>("open", { required: true });
const props = defineProps<{
  // Who the invoice is to, as the title names them.
  customer: string;
  again?: boolean;
  load: () => Promise<Email>;
  send: (email: Outgoing) => Promise<Sent>;
  // Sending later: the business's today and its time zone, the day the invoice falls due, when a send scheduled
  // already goes (a day and a time where the business is, or ""), and what schedules it.
  later?: {
    today: string;
    timeZone: string;
    dueOn: string;
    sendsAt: string;
    schedule: (later: Later) => Promise<Draft>;
  };
}>();
const emit = defineEmits<{ sent: [invoice: Sent]; scheduled: [draft: Draft] }>();
const { t } = useI18n();
const ids = {
  to: useId(),
  toHelp: useId(),
  subject: useId(),
  message: useId(),
  day: useId(),
  time: useId(),
  zone: useId(),
  attach: useId(),
};

const form = reactive({ to: [] as string[], subject: "", message: "", attach: true });
const email = ref<Email | null>(null);
const loadError = ref("");
const busy = ref(false);
const refusal = ref<{ field: string; message: string; seen: string } | null>(null);
const moved = ref<{ was: string; now: string } | null>(null);
// The day and time chosen to send it, while they are being chosen.
const choosing = ref(false);
const at = reactive({ day: "", time: "" });
const dayField = useTemplateRef<HTMLInputElement>("dayField");
let done: { sent: Sent } | { scheduled: Draft } | null = null;

// held is what a field holds, as a refusal of it saw it.
function held(field: string): string {
  switch (field) {
    case "to":
      return JSON.stringify(form.to);
    case "subject":
      return form.subject;
    case "message":
      return form.message;
    case "at":
      return `${at.day}T${at.time}`;
    default:
      return "";
  }
}
const FIELDS = new Set(["to", "subject", "message", "at"]);
const standing = computed(() => {
  const r = refusal.value;
  return r && held(r.field) === r.seen ? r : null;
});
const fieldError = (field: string): string => (standing.value?.field === field ? standing.value.message : "");
const formError = computed(() => (standing.value && !FIELDS.has(standing.value.field) ? standing.value.message : ""));

// Each time it opens, the window starts again from the email as the template writes it.
watch(
  open,
  async (now) => {
    if (!now) {
      return;
    }
    done = null;
    email.value = null;
    loadError.value = "";
    refusal.value = null;
    moved.value = null;
    choosing.value = false;
    try {
      const e = await props.load();
      if (open.value) {
        // A copy, the window's own, as it may write another number in.
        email.value = { ...e };
        Object.assign(form, { to: [...e.to], subject: e.subject, message: e.message, attach: e.attach_pdf });
      }
    } catch (e) {
      loadError.value = errorMessage(e);
    }
  },
  { immediate: true },
);

// What sending does, under the fields: the number it gives a draft, or that each address gets a link of its own, and
// what the email's button opens, which pays the invoice, by the ways named, while it can be paid online.
const note = computed(() => {
  const number = email.value?.number;
  const ways = either(wayNames(email.value?.paying ?? []));
  if (props.again) {
    return ways ? t("invoices.sending.againNotePay", { ways }) : t("invoices.sending.againNote");
  }
  if (choosing.value) {
    return t("invoices.sending.laterNote", { number });
  }
  if (props.later?.sendsAt) {
    return t("invoices.sending.scheduledNote", { when: wallTime(props.later.sendsAt), number });
  }
  return ways ? t("invoices.sending.numberNotePay", { number, ways }) : t("invoices.sending.numberNote", { number });
});

// ---- sending later
// Send later is offered for a draft until the day it falls due: after that, any time to come is after it is due.
const laterOffered = computed(
  () => !props.again && props.later !== undefined && props.later.today <= props.later.dueOn,
);
// The menu's times: tomorrow morning, and the next Monday morning when that is not tomorrow, each while the invoice is
// not due by then.
const offered = computed(() => {
  const l = props.later;
  if (!l) {
    return [];
  }
  const tomorrow = addDays(l.today, 1);
  const monday = addDays(l.today, (1 - weekday(l.today) + 7) % 7 || 7);
  const times = [{ label: t("invoices.sending.tomorrow"), at: `${tomorrow}T08:00` }];
  if (monday !== tomorrow) {
    times.push({ label: t("invoices.sending.monday"), at: `${monday}T08:00` });
  }
  return times.filter((x) => x.at.slice(0, 10) <= l.dueOn);
});
// Under the day and time, the zone they are in: by its everyday name when it has one.
const zoneHelp = computed(() => {
  const zone = props.later?.timeZone ?? "UTC";
  const name = namedZone(zone);
  return name
    ? t("invoices.sending.zoneHelp", { zone: t(`zones.${name}`) })
    : t("invoices.sending.zoneHelpOther", { zone });
});

// choose opens the day and time fields, at the time the draft is scheduled for already, or else at the menu's first,
// or this morning when the invoice is due today.
function choose(): void {
  const l = props.later!;
  const from = l.sendsAt || offered.value[0]?.at || `${l.today}T08:00`;
  Object.assign(at, { day: from.slice(0, 10), time: from.slice(11, 16) });
  refusal.value = null;
  choosing.value = true;
  void nextTick(() => dayField.value?.focus());
}
// sendNow puts the fields away, and with them what was said of the time in them.
function sendNow(): void {
  choosing.value = false;
  if (refusal.value?.field === "at") {
    refusal.value = null;
  }
}

async function scheduleAt(when: string): Promise<void> {
  const shown = email.value;
  const l = props.later;
  if (busy.value || !shown || !l) {
    return;
  }
  busy.value = true;
  refusal.value = null;
  moved.value = null;
  try {
    const draft = await l.schedule({
      to: form.to,
      subject: form.subject,
      message: form.message,
      attach_pdf: form.attach,
      number: shown.number,
      at: when,
    });
    done = { scheduled: draft };
    away();
  } catch (e) {
    const field = refusedField(e);
    if (field === "at" && !choosing.value) {
      Object.assign(at, { day: when.slice(0, 10), time: when.slice(11, 16) });
      choosing.value = true;
    }
    refusal.value = { field, message: errorMessage(e), seen: held(field) };
  } finally {
    busy.value = false;
  }
}

// numberNow is the number a refusal says sending gives the draft now, when it refused an email written for another.
function numberNow(e: unknown): string {
  return isRefusal(e, "number_changed") && typeof e.details.number === "string" ? e.details.number : "";
}

// swapped is text with was, where it is named as a whole rather than as part of a longer number or word, written now.
function swapped(text: string, was: string, now: string): string {
  const name = was.replace(/[.*+?^${}()|[\]\\]/g, "\\$&");
  return text.replace(new RegExp(`(?<![\\p{L}\\p{N}])${name}(?![\\p{L}\\p{N}])`, "gu"), () => now);
}

async function submit(): Promise<void> {
  if (choosing.value) {
    return scheduleAt(`${at.day}T${at.time}`);
  }
  const shown = email.value;
  if (busy.value || !shown) {
    return;
  }
  busy.value = true;
  refusal.value = null;
  moved.value = null;
  const outgoing: Outgoing = { to: form.to, subject: form.subject, message: form.message, attach_pdf: form.attach };
  if (!props.again) {
    outgoing.number = shown.number;
  }
  try {
    done = { sent: await props.send(outgoing) };
    away();
  } catch (e) {
    const now = numberNow(e);
    if (now && outgoing.number) {
      form.subject = swapped(form.subject, outgoing.number, now);
      form.message = swapped(form.message, outgoing.number, now);
      moved.value = { was: outgoing.number, now };
      shown.number = now;
    } else {
      const field = refusedField(e);
      refusal.value = { field, message: errorMessage(e), seen: held(field) };
    }
  } finally {
    busy.value = false;
  }
}

// away takes the window away once the invoice is sent, or scheduled. Closed already, while that was being done, it hands
// on what came of it at once, or the page would go on offering to send the invoice.
function away(): void {
  if (open.value) {
    open.value = false;
  } else {
    closed();
  }
}

function closed(): void {
  if (done && "sent" in done) {
    emit("sent", done.sent);
  } else if (done) {
    emit("scheduled", done.scheduled);
  }
  done = null;
}
</script>

<template>
  <BaseModal
    v-model:open="open"
    :title="t('invoices.sending.title', { name: customer })"
    size="lg"
    @submit="submit"
    @closed="closed"
  >
    <div v-if="loadError" class="alert alert-danger mb-0" role="alert">{{ loadError }}</div>
    <template v-else-if="email">
      <div class="mb-3">
        <label class="form-label" :for="ids.to">{{ t("invoices.sending.to") }}</label>
        <RecipientsField
          :id="ids.to"
          v-model="form.to"
          :label="t('invoices.sending.to')"
          :placeholder="t('invoices.sending.toAdd')"
          :invalid="fieldError('to') !== ''"
          :describedby="ids.toHelp"
        />
        <div v-if="fieldError('to')" class="invalid-feedback d-block">{{ fieldError("to") }}</div>
        <div :id="ids.toHelp" class="form-text">{{ t("invoices.sending.toHelp", { name: customer }) }}</div>
      </div>
      <div class="mb-3">
        <label class="form-label" :for="ids.subject">{{ t("invoices.sending.subject") }}</label>
        <input
          :id="ids.subject"
          v-model="form.subject"
          class="form-control"
          :class="{ 'is-invalid': fieldError('subject') }"
          autocomplete="off"
        />
        <div v-if="fieldError('subject')" class="invalid-feedback">{{ fieldError("subject") }}</div>
      </div>
      <div class="mb-3">
        <label class="form-label" :for="ids.message">{{ t("invoices.sending.message") }}</label>
        <textarea
          :id="ids.message"
          v-model="form.message"
          class="form-control"
          :class="{ 'is-invalid': fieldError('message') }"
          rows="6"
        ></textarea>
        <div v-if="fieldError('message')" class="invalid-feedback">{{ fieldError("message") }}</div>
      </div>
      <div class="form-check form-switch mb-3">
        <input :id="ids.attach" v-model="form.attach" class="form-check-input" type="checkbox" role="switch" />
        <label class="form-check-label" :for="ids.attach">{{ t("invoices.sending.attach") }}</label>
      </div>
      <fieldset v-if="choosing && later" class="border rounded-3 p-3 mb-3">
        <legend class="visually-hidden">{{ t("invoices.sending.later") }}</legend>
        <div class="row g-3">
          <div class="col-sm-6">
            <label class="form-label" :for="ids.day">{{ t("invoices.sending.day") }}</label>
            <input
              :id="ids.day"
              ref="dayField"
              v-model="at.day"
              type="date"
              class="form-control"
              :class="{ 'is-invalid': fieldError('at') }"
              :min="later.today"
              :max="later.dueOn"
              :aria-describedby="ids.zone"
            />
          </div>
          <div class="col-sm-6">
            <label class="form-label" :for="ids.time">{{ t("invoices.sending.time") }}</label>
            <input
              :id="ids.time"
              v-model="at.time"
              type="time"
              class="form-control"
              :class="{ 'is-invalid': fieldError('at') }"
              :aria-describedby="ids.zone"
            />
          </div>
        </div>
        <div v-if="fieldError('at')" class="invalid-feedback d-block">{{ fieldError("at") }}</div>
        <div class="d-flex flex-wrap align-items-baseline justify-content-between gap-2 mt-1">
          <div :id="ids.zone" class="form-text mt-0">{{ zoneHelp }}</div>
          <button type="button" class="btn btn-link btn-sm p-0" @click="sendNow">
            {{ t("invoices.sending.sendNow") }}
          </button>
        </div>
      </fieldset>
      <div class="alert alert-info d-flex gap-2 align-items-start small mb-0" role="note">
        <i class="bi bi-info-circle-fill flex-none mt-1" aria-hidden="true"></i>
        <div class="flex-grow-1 min-w-0">{{ note }}</div>
      </div>
      <div v-if="moved" class="alert alert-warning d-flex gap-2 align-items-start small mt-3 mb-0" role="alert">
        <i class="bi bi-exclamation-triangle-fill flex-none mt-1" aria-hidden="true"></i>
        <div class="flex-grow-1 min-w-0">{{ t("invoices.sending.renumbered", moved) }}</div>
      </div>
      <div v-if="formError" class="alert alert-danger mt-3 mb-0" role="alert">{{ formError }}</div>
    </template>
    <template #footer>
      <button type="button" class="btn btn-outline-secondary" data-bs-dismiss="modal">
        {{ t("invoices.sending.cancel") }}
      </button>
      <div v-if="laterOffered && !choosing" class="dropdown">
        <button
          type="button"
          class="btn btn-outline-secondary d-inline-flex align-items-center gap-2"
          data-bs-toggle="dropdown"
          aria-expanded="false"
          :disabled="!email || busy"
        >
          {{ t("invoices.sending.later") }}<i class="bi bi-chevron-down small" aria-hidden="true"></i>
        </button>
        <ul class="dropdown-menu dropdown-menu-end">
          <li v-for="o in offered" :key="o.at">
            <button type="button" class="dropdown-item" @click="scheduleAt(o.at)">
              <span class="d-block">{{ o.label }}</span>
              <span class="d-block small text-body-secondary">{{ wallTime(o.at) }}</span>
            </button>
          </li>
          <li v-if="offered.length > 0"><hr class="dropdown-divider" /></li>
          <li>
            <button type="button" class="dropdown-item" @click="choose">{{ t("invoices.sending.choose") }}</button>
          </li>
        </ul>
      </div>
      <button type="submit" class="btn btn-primary d-inline-flex align-items-center gap-2" :disabled="!email || busy">
        <template v-if="choosing"
          ><i class="bi bi-clock" aria-hidden="true"></i>{{ t("invoices.sending.schedule") }}</template
        >
        <template v-else><i class="bi bi-send" aria-hidden="true"></i>{{ t("invoices.sending.send") }}</template>
      </button>
    </template>
  </BaseModal>
</template>
