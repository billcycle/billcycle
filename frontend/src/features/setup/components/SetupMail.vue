<!-- SPDX-License-Identifier: Apache-2.0 -->
<script setup lang="ts">
import { computed, onMounted, ref, useId } from "vue";
import { useI18n } from "vue-i18n";

import { errorMessage } from "@/api/http";
import { testMail, type MailTest } from "@/features/settings/api";
import { useSettingsForm } from "@/features/settings/composables/useSettingsForm";
import { useAdminSessionStore } from "@/stores/adminSession";

// Setup's third step: the mail server, saved to Settings › Sending mail as its Save would save it. Send test tries what
// is typed before anything is saved, to the Admin's own address unless another is typed, and says what came of it.
// Skip for now leaves mail for later: email waits in the outbox until there is a server. Back goes to the business,
// which is saved, to change it.
//
// The port and how the connection is kept private are one choice, as the drawing has them: the three pairs most mail
// servers take, and the one saved when it is another. Send as is the name and the address mail is from, in one line:
// left empty it follows the business, as Settings › General names it, and so does whichever half is the business's
// own.
const emit = defineEmits<{ back: []; done: [] }>();
const session = useAdminSessionStore();
const { t, locale } = useI18n();
const form = useSettingsForm("mail");
const { values } = form;
const ids = {
  server: useId(),
  port: useId(),
  username: useId(),
  password: useId(),
  passwordHelp: useId(),
  sendAs: useId(),
  testTo: useId(),
  error: useId(),
};

const text = (name: string) => String(values[name] ?? "");
const errorFor = (...names: string[]) => (names.includes(form.refused.setting) ? form.refused.message : "");
const describedby = (name: string, help = "") =>
  [help, errorFor(name) ? ids.error : ""].filter(Boolean).join(" ") || undefined;

// ---- the port, with how the connection is kept private
const PAIRS = [
  { port: 587, security: "starttls" },
  { port: 465, security: "tls" },
  { port: 25, security: "none" },
];
const pairs = computed(() => {
  const now = { port: Number(values.smtp_port), security: text("smtp_security") };
  return PAIRS.some((p) => p.port === now.port && p.security === now.security) ? PAIRS : [...PAIRS, now];
});
const pair = computed({
  get: () => `${String(values.smtp_port)}/${text("smtp_security")}`,
  set: (chosen: string) => {
    const [port = "", security = ""] = chosen.split("/");
    values.smtp_port = Number(port);
    values.smtp_security = security;
  },
});

// ---- the password, a secret: null while one saved is kept, which is never sent to the page; text once it is typed
const password = computed({
  get: () => (typeof values.smtp_password === "string" ? values.smtp_password : ""),
  set: (typed: string) => (values.smtp_password = typed),
});

// ---- who mail is from
const business = computed(() => ({
  name: String(form.other("general", "business_name")?.value ?? ""),
  address: String(form.other("general", "billing_email")?.value ?? ""),
}));
const sendAs = ref("");
const sendAsWrong = ref(false);

// written is a sender as Send as shows one: "Name <address>", or the address alone.
function written(name: string, address: string): string {
  if (!address) {
    return "";
  }
  return name ? `${name} <${address}>` : address;
}

// parse reads Send as: an address alone, or a name and an address in <>, a name in quotes taken out of them; empty for
// the business's own; null for neither.
function parse(line: string): { name: string; address: string } | null {
  const typed = line.trim();
  if (typed === "") {
    return { name: "", address: "" };
  }
  const both = /^(.*?)\s*<\s*([^<>\s]+)\s*>$/.exec(typed);
  if (both) {
    return { name: (both[1] ?? "").replace(/^"(.*)"$/, "$1").trim(), address: both[2] ?? "" };
  }
  return /^[^\s<>]+$/.test(typed) ? { name: "", address: typed } : null;
}

// fromSendAs puts Send as into the form, leaving whichever half is the business's own to follow the business, and
// says whether it could be read.
function fromSendAs(): boolean {
  const read = parse(sendAs.value);
  sendAsWrong.value = read === null;
  if (read) {
    values.from_name = read.name === business.value.name ? "" : read.name;
    values.from_address = read.address === business.value.address ? "" : read.address;
  }
  return read !== null;
}

// ---- the test
const testTo = ref("");
const testing = ref(false);
const tried = ref<{ result: MailTest; at: Date; to: string } | null>(null);
const testError = ref("");
const at = computed(() =>
  tried.value
    ? new Intl.DateTimeFormat(locale.value, { hour: "numeric", minute: "2-digit" }).format(tried.value.at)
    : "",
);

async function sendTest(): Promise<void> {
  if (!fromSendAs()) {
    return;
  }
  testing.value = true;
  tried.value = null;
  testError.value = "";
  const to = testTo.value.trim();
  try {
    tried.value = { result: await testMail(to, form.changes.value), at: new Date(), to };
  } catch (e) {
    testError.value = errorMessage(e);
  } finally {
    testing.value = false;
  }
}

onMounted(async () => {
  await form.load();
  // Send as starts as who mail is from now, the business's own filling in whichever half is not set: empty when both
  // are, for the placeholder to show the business's.
  if (text("from_name") || text("from_address")) {
    sendAs.value = written(text("from_name") || business.value.name, text("from_address") || business.value.address);
  }
  testTo.value = session.me?.email ?? "";
});

// Continue saves what changed, and goes on.
async function submit(): Promise<void> {
  if (fromSendAs() && (form.dirty.value.length === 0 || (await form.save()))) {
    emit("done");
  }
}
</script>

<template>
  <form novalidate @submit.prevent="submit">
    <h2 class="h3 mb-1">{{ t("setup.mail") }}</h2>
    <p class="small text-body-secondary mb-3">{{ t("setup.mailLead") }}</p>
    <div v-if="form.loadError.value" class="alert alert-danger" role="alert">{{ form.loadError.value }}</div>
    <div v-else-if="form.refused.message && !form.refused.setting" class="alert alert-danger" role="alert">
      {{ form.refused.message }}
    </div>
    <div v-if="form.ready.value" class="row g-3">
      <div class="col-sm-8">
        <label class="form-label" :for="ids.server">{{ t("setup.server") }}</label>
        <input
          :id="ids.server"
          v-model="values.smtp_host"
          class="form-control"
          :class="{ 'is-invalid': errorFor('smtp_host') }"
          autocapitalize="none"
          spellcheck="false"
          :aria-describedby="describedby('smtp_host')"
        />
        <div v-if="errorFor('smtp_host')" :id="ids.error" class="invalid-feedback">{{ form.refused.message }}</div>
      </div>
      <div class="col-sm-4">
        <label class="form-label" :for="ids.port">{{ t("setup.port") }}</label>
        <select
          :id="ids.port"
          v-model="pair"
          class="form-select"
          :class="{ 'is-invalid': errorFor('smtp_port', 'smtp_security') }"
          :aria-describedby="errorFor('smtp_port', 'smtp_security') ? ids.error : undefined"
        >
          <option v-for="p in pairs" :key="`${p.port}/${p.security}`" :value="`${p.port}/${p.security}`">
            {{ t("setup.portNamed", { port: p.port, security: t(`setup.securities.${p.security}`) }) }}
          </option>
        </select>
        <div v-if="errorFor('smtp_port', 'smtp_security')" :id="ids.error" class="invalid-feedback">
          {{ form.refused.message }}
        </div>
      </div>
      <div class="col-sm-6">
        <label class="form-label" :for="ids.username">{{ t("setup.mailUsername") }}</label>
        <input
          :id="ids.username"
          v-model="values.smtp_username"
          class="form-control"
          :class="{ 'is-invalid': errorFor('smtp_username') }"
          autocomplete="off"
          autocapitalize="none"
          spellcheck="false"
          :aria-describedby="describedby('smtp_username')"
        />
        <div v-if="errorFor('smtp_username')" :id="ids.error" class="invalid-feedback">{{ form.refused.message }}</div>
      </div>
      <div class="col-sm-6">
        <label class="form-label" :for="ids.password">{{ t("setup.mailPassword") }}</label>
        <input
          :id="ids.password"
          v-model="password"
          type="password"
          class="form-control"
          :class="{ 'is-invalid': errorFor('smtp_password') }"
          autocomplete="off"
          :aria-describedby="describedby('smtp_password', ids.passwordHelp)"
        />
        <div v-if="errorFor('smtp_password')" :id="ids.error" class="invalid-feedback">{{ form.refused.message }}</div>
        <div :id="ids.passwordHelp" class="form-text">{{ t("setup.sealed") }}</div>
      </div>
      <div class="col-12">
        <label class="form-label" :for="ids.sendAs">{{ t("setup.sendAs") }}</label>
        <input
          :id="ids.sendAs"
          v-model="sendAs"
          class="form-control"
          :class="{ 'is-invalid': sendAsWrong || errorFor('from_name', 'from_address') }"
          :placeholder="written(business.name, business.address)"
          spellcheck="false"
          :aria-describedby="sendAsWrong || errorFor('from_name', 'from_address') ? ids.error : undefined"
        />
        <div v-if="sendAsWrong" :id="ids.error" class="invalid-feedback">{{ t("setup.sendAsWrong") }}</div>
        <div v-else-if="errorFor('from_name', 'from_address')" :id="ids.error" class="invalid-feedback">
          {{ form.refused.message }}
        </div>
      </div>
      <div class="col-12">
        <label class="form-label" :for="ids.testTo">{{ t("setup.testTo") }}</label>
        <div class="input-group">
          <input :id="ids.testTo" v-model="testTo" type="email" class="form-control" autocomplete="email" />
          <button type="button" class="btn btn-outline-secondary" :disabled="testing" @click="sendTest">
            {{ t("setup.sendTest") }}
          </button>
        </div>
      </div>
    </div>
    <div
      v-if="tried?.result.sent"
      class="alert alert-success d-flex gap-2 align-items-start mt-3 mb-0 small"
      role="status"
    >
      <i class="bi bi-check-circle-fill flex-none mt-1" aria-hidden="true"></i>
      <div class="flex-grow-1 min-w-0">
        {{ tried.result.log ? t("setup.logged", { time: at }) : t("setup.tested", { time: at, to: tried.to }) }}
      </div>
    </div>
    <div
      v-else-if="tried || testError"
      class="alert alert-danger d-flex gap-2 align-items-start mt-3 mb-0 small"
      role="alert"
    >
      <i class="bi bi-exclamation-octagon-fill flex-none mt-1" aria-hidden="true"></i>
      <div class="flex-grow-1 min-w-0">
        <b>{{ t("setup.notTested") }}</b> {{ tried?.result.problem || testError }}
      </div>
    </div>
    <div class="d-flex flex-wrap align-items-center gap-2 mt-4 pt-3 border-top">
      <button type="button" class="btn btn-outline-secondary" @click="emit('back')">{{ t("setup.back") }}</button>
      <span class="ms-auto d-flex flex-wrap gap-2">
        <button type="button" class="btn btn-link" @click="emit('done')">{{ t("setup.skip") }}</button>
        <button type="submit" class="btn btn-primary" :disabled="!form.ready.value || form.busy.value">
          {{ t("setup.next") }}
        </button>
      </span>
    </div>
  </form>
</template>
