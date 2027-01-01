<!-- SPDX-License-Identifier: Apache-2.0 -->
<script setup lang="ts">
import { computed, onMounted, ref, useId } from "vue";
import { useI18n } from "vue-i18n";
import { RouterLink } from "vue-router";

import { errorMessage } from "@/api/http";
import { getHome, type Home } from "@/features/home/api";
import { useSetup, type Step } from "@/features/home/composables/useSetup";
import { useSettingsForm } from "@/features/settings/composables/useSettingsForm";
import { useDatabase } from "@/features/setup/composables/useDatabase";
import { useAdminSessionStore, type SetupState } from "@/stores/adminSession";

// Setup's last page: what was set, read back from the server as the home page reads it, so that it says what was
// saved rather than what was typed, and what can wait until later: the import from another system, first as the
// drawing has it, adding the team, and directory sign-in, each for the Admin setup made, who may take all three. The
// account is signed in by now, so Open BillCycle goes straight in.
//
// Payments name each provider set up: Stripe as the home page says it, and PayPal from its settings, connected once
// PayPal named the app's webhook for this server, or with its keys saved and its payment events left to add, as setup
// leaves them unless the webhook was added first.
const props = defineProps<{ database: SetupState["database"] }>();
const session = useAdminSessionStore();
const { t } = useI18n();
const home = ref<Home | null>(null);
const homeError = ref("");
const { steps, stripe } = useSetup(home);
const paypal = useSettingsForm("paypal");
const loadError = computed(() => homeError.value || paypal.loadError.value);

// paypalIs is how far PayPal was set up: "connected", "keys", or "" for not at all.
const paypalIs = computed<"connected" | "keys" | "">(() => {
  const v = paypal.values;
  if (!v.paypal_client_id || !paypal.settings.value.paypal_secret?.set) {
    return "";
  }
  return v.paypal_webhook_id ? "connected" : "keys";
});
// paymentsSaid is the payments line: a development server's stand-in, which takes every payment whatever keys are
// saved; else each provider set up, the two said as one where both wait for their payment events; else that it waits.
function paymentsSaid(step: Step): string {
  const setup = home.value?.setup;
  if (setup?.provider === "dev" && step.done) {
    return step.detail;
  }
  if (stripe.value && !setup?.cards && paypalIs.value === "keys") {
    return t("setup.bothKeys");
  }
  const mode = t(paypal.values.paypal_live === true ? "paypalSettings.live" : "paypalSettings.sandbox");
  const own = { connected: t("setup.paypalConnected", { mode }), keys: t("setup.paypalKeys"), "": "" }[paypalIs.value];
  if (stripe.value && own) {
    return t("setup.both", { stripe: stripe.value, paypal: own });
  }
  return stripe.value || own || t("setup.paymentsSkipped");
}
const { from } = useDatabase(() => props.database);
const importTitle = useId();
const teamTitle = useId();
const directoryTitle = useId();

// Line is one thing setup set: done, or left for later.
interface Line {
  key: string;
  title: string;
  detail: string;
  done: boolean;
}
const lines = computed<Line[]>(() => {
  const business = steps.value.find((s) => s.key === "business");
  const payments = steps.value.find((s) => s.key === "payments");
  const mail = steps.value.find((s) => s.key === "mail");
  const me = session.me;
  return [
    from.value ? { key: "database", title: t("setup.database"), detail: from.value, done: true } : null,
    me
      ? {
          key: "admin",
          title: t("setup.admin"),
          detail: t("setup.adminWho", { name: me.name, username: me.username }),
          done: true,
        }
      : null,
    business
      ? { key: "business", title: t("setup.steps.business"), detail: business.detail, done: business.done }
      : null,
    // Keys saved without their payment events say what is left; none saved, that it waits.
    payments
      ? {
          key: "payments",
          title: t("setup.steps.payments"),
          detail: paymentsSaid(payments),
          done: payments.done || paypalIs.value === "connected",
        }
      : null,
    mail
      ? {
          key: "mail",
          title: t("setup.steps.mail"),
          detail: mail.done ? mail.detail : t("setup.mailSkipped"),
          done: mail.done,
        }
      : null,
  ].filter((line): line is Line => line !== null);
});

onMounted(async () => {
  const read = paypal.load();
  try {
    home.value = await getHome();
  } catch (e) {
    homeError.value = errorMessage(e);
  }
  await read;
});
</script>

<template>
  <div v-if="loadError" class="alert alert-danger d-flex gap-2 align-items-start" role="alert">
    <i class="bi bi-exclamation-octagon-fill flex-none mt-1" aria-hidden="true"></i>
    <div class="flex-grow-1 min-w-0">{{ loadError }}</div>
  </div>
  <ul class="list-group mb-4">
    <li v-for="line in lines" :key="line.key" class="list-group-item d-flex align-items-start gap-3">
      <i
        class="bi flex-none mt-1"
        :class="line.done ? 'bi-check-circle-fill text-success' : 'bi-circle text-body-secondary'"
        aria-hidden="true"
      ></i>
      <div class="min-w-0">
        <div class="fw-semibold">{{ line.title }}</div>
        <div class="small text-body-secondary">{{ line.detail }}</div>
      </div>
    </li>
  </ul>
  <h2 class="h3 mb-2">{{ t("setup.whenReady") }}</h2>
  <ul class="list-group mb-4">
    <li class="list-group-item d-flex align-items-center gap-3">
      <div class="flex-grow-1 min-w-0">
        <div :id="importTitle" class="fw-semibold">{{ t("setup.import") }}</div>
        <div class="small text-body-secondary">{{ t("setup.importDetail") }}</div>
      </div>
      <RouterLink
        :to="{ name: 'admin-settings-data-import' }"
        class="btn btn-outline-secondary btn-sm"
        :aria-describedby="importTitle"
      >
        {{ t("setup.open") }}
      </RouterLink>
    </li>
    <li class="list-group-item d-flex align-items-center gap-3">
      <div class="flex-grow-1 min-w-0">
        <div :id="teamTitle" class="fw-semibold">{{ t("setup.team") }}</div>
        <div class="small text-body-secondary">{{ t("setup.teamDetail") }}</div>
      </div>
      <RouterLink
        :to="{ name: 'admin-settings-team' }"
        class="btn btn-outline-secondary btn-sm"
        :aria-describedby="teamTitle"
      >
        {{ t("setup.open") }}
      </RouterLink>
    </li>
    <li class="list-group-item d-flex align-items-center gap-3">
      <div class="flex-grow-1 min-w-0">
        <div :id="directoryTitle" class="fw-semibold">{{ t("setup.directory") }}</div>
        <div class="small text-body-secondary">{{ t("setup.directoryDetail") }}</div>
      </div>
      <RouterLink
        :to="{ name: 'admin-settings-signin' }"
        class="btn btn-outline-secondary btn-sm"
        :aria-describedby="directoryTitle"
      >
        {{ t("setup.open") }}
      </RouterLink>
    </li>
  </ul>
  <RouterLink :to="{ name: 'admin-home' }" class="btn btn-primary w-100">{{ t("setup.openBillCycle") }}</RouterLink>
</template>
