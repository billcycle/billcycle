<!-- SPDX-License-Identifier: Apache-2.0 -->
<script setup lang="ts">
import { computed, onMounted, ref, useId, watch } from "vue";
import { useI18n } from "vue-i18n";
import { RouterLink } from "vue-router";

import { errorMessage } from "@/api/http";
import BaseChip from "@/components/BaseChip.vue";
import BaseModal from "@/components/BaseModal.vue";
import BaseSteps from "@/components/BaseSteps.vue";
import { usePageToasts } from "@/composables/usePageToasts";
import { useStaffLengths } from "@/composables/useStaffLengths";
import { checkPayPal, type Changes, type PayPalCheck } from "@/features/settings/api";
import SettingRow from "@/features/settings/components/SettingRow.vue";
import { useSettingsForm } from "@/features/settings/composables/useSettingsForm";
import { useAdminSessionStore } from "@/stores/adminSession";
import { dayAndTime, shortDay } from "@/utils/dates";

// PayPal's connection, at the top of Settings › Payments' PayPal section: the keys of the REST app the money goes
// through, the business account the app belongs to, and where PayPal sends its payment events. Admins connect it
// (settings.providers); the other roles that may see settings see it. It is a section of the settings of its own
// (paypal), saved apart from the rest of the page, as Stripe's connection is (StripeConnection): the keys are tried with
// PayPal before they are saved, and each asks for the password typed lately.
//
// Not connected, it is the drawing's steps: the client ID and the secret pasted, Check with PayPal, which says whose
// account the app is, in which mode, and whether the app sends its events here; then the payment events' address and
// events to add to the app in PayPal, and Save. Connected, it is the account, the client ID, the sealed secret with
// Replace, and the payment events, with the ID PayPal gave the app's webhook and when the last event came. Check
// connection, under the rows the page puts in the section, tries the saved keys again; what PayPal then says that
// differs from what was saved with them (a webhook added since, saved accounts allowed) is saved with Save PayPal's
// answer, which saves the keys again as they are.
//
// What PayPal says is saved with the keys, never typed: which of its APIs they are for, the webhook, the account's name
// and address as far as PayPal gives them, and whether the business may save its customers' PayPal accounts. The page
// is told whether PayPal is connected, and whether it may save accounts, for its own rows (state).
const STEPS = ["keys", "check", "events", "save"] as const;
// PayPal's developer dashboard, at the sandbox's apps, whose keys try BillCycle with money that isn't real.
const SANDBOX = "https://developer.paypal.com/dashboard/applications/sandbox";
// The settings saved from PayPal's answer, as the answer names them.
const ANSWER = {
  paypal_live: (c: PayPalCheck) => c.account.live,
  paypal_webhook_id: (c: PayPalCheck) => c.webhook_id,
  paypal_account_name: (c: PayPalCheck) => c.account.name,
  paypal_account_email: (c: PayPalCheck) => c.account.email,
  paypal_vault: (c: PayPalCheck) => c.account.vault,
};

const emit = defineEmits<{ state: [{ connected: boolean; vault: boolean }] }>();
const { t } = useI18n();
const { recentFor } = useStaffLengths();
const session = useAdminSessionStore();
const toasts = usePageToasts();
const form = useSettingsForm("paypal");
const { values, settings, refused } = form;
const ids = { client: useId(), secret: useId(), secretHelp: useId(), field: useId() };
onMounted(() => void form.load());

const canChange = computed(() => session.can("settings.providers"));
const connected = computed(() => !!settings.value.paypal_secret?.set);
const live = computed(() => settings.value.paypal_live?.value === true);
const vault = computed(() => settings.value.paypal_vault?.value === true);
const info = computed(() => form.paypal.value);
watch([connected, vault], () => emit("state", { connected: connected.value, vault: vault.value }), {
  immediate: true,
});

// A key or an ID with its middle left out, as the drawing shows them: enough to tell one from another. The webhook's
// ID is no secret, and is shown as the drawing has it all the same.
const masked = (s: string, head: number, dots: number, tail = 4): string =>
  s.length > head + tail ? `${s.slice(0, head)}${"•".repeat(dots)}${s.slice(-tail)}` : s;
const textOf = (name: string): string => String(settings.value[name]?.value ?? "");
const savedBy = (name: string): { who: string; when: string } | null => {
  const c = settings.value[name]?.changed;
  return c ? { who: c.by, when: shortDay(c.at) } : null;
};

// What PayPal answered to the last check, or why it could not be asked.
const checked = ref<PayPalCheck | null>(null);
const checkError = ref("");
const checking = ref(false);
async function check(changes: Changes): Promise<boolean> {
  checking.value = true;
  checkError.value = "";
  checked.value = null;
  try {
    checked.value = await checkPayPal(changes);
    return true;
  } catch (e) {
    checkError.value = errorMessage(e);
    return false;
  } finally {
    checking.value = false;
  }
}
// answered is PayPal's answer in words: whose account the app is, as far as PayPal names it, in which mode, and whether
// the business may save accounts; and, asked to, in the same sentence as the drawing has it, that the payment events
// are verified and every one is on, when nothing stands in the way.
function answered(c: PayPalCheck, events: boolean): string {
  const mode = c.account.live ? t("paypalSettings.live") : t("paypalSettings.sandbox");
  const account = c.account.name
    ? t("paypalSettings.answeredAccount", { name: c.account.name, mode })
    : c.account.live
      ? t("paypalSettings.answeredLive")
      : t("paypalSettings.answeredSandbox");
  if (events && c.problems.length === 0) {
    const count = info.value?.events.length ?? 0;
    return `${account} ${c.account.vault ? t("paypalSettings.vaultAndEvents", { count }) : t("paypalSettings.noVaultAndEvents", { count })}`;
  }
  return `${account} ${c.account.vault ? t("paypalSettings.vault") : t("paypalSettings.noVault")}`;
}
// differs is whether PayPal's answer to Check connection is not what was saved with the keys.
const differs = computed(() => {
  const c = checked.value;
  return (
    !!c &&
    connected.value &&
    Object.entries(ANSWER).some(([name, of]) => (settings.value[name]?.value ?? null) !== of(c))
  );
});

// Connecting: the steps as far as they have come. A key changed after a check is checked again.
const keysTyped = computed(() => String(values.paypal_client_id ?? "") + String(values.paypal_secret ?? ""));
watch(keysTyped, () => {
  if (!connected.value) {
    checked.value = null;
  }
});
const step = computed(() => {
  if (!checked.value) {
    return keysTyped.value.trim() === "" ? 0 : 1;
  }
  return checked.value.webhook_id === "" ? 2 : 3;
});
const steps = computed(() => STEPS.map((s) => t(`paypalSettings.steps.${s}`)));
async function connect(): Promise<void> {
  if (await form.save()) {
    checked.value = null;
    toasts.success(textOf("paypal_webhook_id") ? t("paypalSettings.connected") : t("paypalSettings.keysSaved"));
  }
}

// Save PayPal's answer: the keys saved again as they are, which asks PayPal again and keeps what it says.
async function keep(): Promise<void> {
  form.discard();
  if (await form.save()) {
    checked.value = null;
    toasts.success(t("paypalSettings.savedAnswer"));
  }
}

// Replace: a window for a new secret, checked with PayPal before it can be saved.
const replacing = ref(false);
const typed = ref("");
const replaceChecked = ref(false);
function replace(): void {
  typed.value = "";
  replaceChecked.value = false;
  checkError.value = "";
  checked.value = null;
  form.discard();
  replacing.value = true;
}
watch(typed, () => (replaceChecked.value = false));
// A new secret, and what PayPal said of it, are the window's, and go with it: one put aside is not sent with the next
// save.
watch(replacing, (open) => {
  if (!open) {
    checked.value = null;
    checkError.value = "";
    form.discard();
  }
});
async function checkReplacement(): Promise<void> {
  replaceChecked.value = await check({ paypal_secret: typed.value.trim() });
}
async function saveReplacement(): Promise<void> {
  values.paypal_secret = typed.value.trim();
  // What the server refuses once the window is closed is said on the page itself, but for what it refuses of the secret.
  if (await form.save(() => replacing.value || unplaced.value !== "")) {
    replacing.value = false;
    toasts.success(t("paypalSettings.savedSecret"));
  }
}
const canSaveReplacement = computed(() => typed.value.trim() !== "" && replaceChecked.value && !form.busy.value);
const replaceRefused = computed(() => (refused.message && replacing.value ? refused.message : ""));

// The payment events' address, copied whole. The clipboard is there only on a page served over HTTPS or from the
// computer it is opened on, so without it there is no Copy, and the address is there to select.
const canCopy = !!globalThis.navigator?.clipboard;
const copied = ref(false);
async function copy(): Promise<void> {
  try {
    await navigator.clipboard.writeText(info.value?.webhook_url ?? "");
  } catch {
    return;
  }
  copied.value = true;
  window.setTimeout(() => (copied.value = false), 2000);
}

// What the server refused at a save outside the window, said where it applies.
const errorFor = (n: string): string => (!replacing.value && refused.setting === n ? refused.message : "");
const unplaced = computed(() =>
  refused.message && !replacing.value && !["paypal_client_id", "paypal_secret"].includes(refused.setting)
    ? refused.message
    : "",
);
</script>

<template>
  <div v-if="form.loadError.value" class="bc-set-pad pt-3">
    <div class="alert alert-danger d-flex gap-2 align-items-start mb-0" role="alert">
      <i class="bi bi-exclamation-octagon-fill flex-none mt-1" aria-hidden="true"></i>
      <div class="flex-grow-1 min-w-0">{{ form.loadError.value }}</div>
    </div>
  </div>
  <fieldset v-if="form.ready.value" :disabled="!canChange">
    <!-- Not connected: the steps. -->
    <div v-if="!connected" class="bc-set-pad py-4 border-bottom">
      <BaseSteps :steps="steps" :now="step" />
      <div class="row g-3 mt-2">
        <div class="col-lg-6">
          <label :for="ids.client" class="form-label">
            {{ t("paypalSettings.clientId") }}<span class="text-danger" aria-hidden="true"> *</span>
          </label>
          <input
            :id="ids.client"
            v-model="values.paypal_client_id"
            class="form-control font-monospace"
            :class="{ 'is-invalid': !!errorFor('paypal_client_id') }"
            :placeholder="t('paypalSettings.keyPlaceholder')"
            autocomplete="off"
            spellcheck="false"
          />
          <div v-if="errorFor('paypal_client_id')" class="invalid-feedback">{{ errorFor("paypal_client_id") }}</div>
        </div>
        <div class="col-lg-6">
          <label :for="ids.secret" class="form-label">
            {{ t("paypalSettings.secret") }}<span class="text-danger" aria-hidden="true"> *</span>
          </label>
          <input
            :id="ids.secret"
            v-model="values.paypal_secret"
            type="password"
            class="form-control font-monospace"
            :class="{ 'is-invalid': !!errorFor('paypal_secret') }"
            :placeholder="t('paypalSettings.keyPlaceholder')"
            :aria-describedby="ids.secretHelp"
            autocomplete="new-password"
            spellcheck="false"
          />
          <div v-if="errorFor('paypal_secret')" class="invalid-feedback">{{ errorFor("paypal_secret") }}</div>
          <div :id="ids.secretHelp" class="form-text">{{ t("paypalSettings.secretHelp") }}</div>
        </div>
      </div>
      <div v-if="checkError" class="alert alert-danger d-flex gap-2 align-items-start mt-3 mb-0" role="alert">
        <i class="bi bi-exclamation-octagon-fill flex-none mt-1" aria-hidden="true"></i>
        <div class="flex-grow-1 min-w-0">{{ checkError }}</div>
      </div>
      <div class="d-flex flex-wrap gap-2 mt-3">
        <button
          type="button"
          class="btn btn-primary d-inline-flex align-items-center gap-2"
          :disabled="checking || step === 0"
          @click="check(form.changes.value)"
        >
          <span v-if="checking" class="spinner-border spinner-border-sm" aria-hidden="true"></span>
          <i v-else class="bi bi-plug" aria-hidden="true"></i>{{ t("paypalSettings.checkWith") }}
        </button>
        <a class="btn btn-outline-secondary" :href="SANDBOX" target="_blank" rel="noopener">
          {{ t("paypalSettings.sandboxKeys") }}
        </a>
      </div>

      <template v-if="checked">
        <div class="alert alert-success d-flex gap-2 align-items-start mt-3 mb-0" role="status">
          <i class="bi bi-check-circle-fill flex-none mt-1" aria-hidden="true"></i>
          <div class="flex-grow-1 min-w-0">
            <b>{{ t("paypalSettings.answered") }}</b> {{ answered(checked, false) }}
          </div>
        </div>
        <div
          v-if="checked.problems.length"
          class="alert alert-warning d-flex gap-2 align-items-start mt-2 mb-0"
          role="note"
        >
          <i class="bi bi-exclamation-triangle-fill flex-none mt-1" aria-hidden="true"></i>
          <div class="flex-grow-1 min-w-0">
            <ul class="mb-0 ps-3">
              <li v-for="p in checked.problems" :key="p">{{ p }}</li>
            </ul>
          </div>
        </div>
        <div class="mt-3">
          <div class="fw-semibold mb-1">{{ t("paypalSettings.events") }}</div>
          <p class="small text-body-secondary mb-2">{{ t("paypalSettings.eventsHelp") }}</p>
          <div class="bc-code mb-2">
            <span class="user-select-all">{{ info?.webhook_url }}</span>
            <button
              v-if="canCopy"
              type="button"
              class="btn btn-outline-secondary btn-sm"
              :title="t('paypalSettings.copy')"
              :aria-label="t('paypalSettings.copy')"
              @click="copy"
            >
              <i class="bi" :class="copied ? 'bi-check-lg' : 'bi-copy'" aria-hidden="true"></i>
            </button>
          </div>
          <div class="bc-chips mb-2">
            <span
              v-for="e in info?.events ?? []"
              :key="e"
              class="badge rounded-pill bg-body-secondary text-body-secondary border font-monospace fw-normal text-wrap text-break"
              >{{ e }}</span
            >
          </div>
          <template v-if="checked.webhook_id">
            <div class="small fw-semibold mb-1">{{ t("paypalSettings.hookId") }}</div>
            <div class="font-monospace small">{{ masked(checked.webhook_id, 6, 10, 3) }}</div>
          </template>
        </div>
        <div v-if="unplaced" class="alert alert-danger d-flex gap-2 align-items-start mt-3 mb-0" role="alert">
          <i class="bi bi-exclamation-octagon-fill flex-none mt-1" aria-hidden="true"></i>
          <div class="flex-grow-1 min-w-0">{{ unplaced }}</div>
        </div>
        <button
          type="button"
          class="btn btn-primary mt-3 d-inline-flex align-items-center gap-2"
          :disabled="form.busy.value"
          @click="connect"
        >
          <span v-if="form.busy.value" class="spinner-border spinner-border-sm" aria-hidden="true"></span>
          {{ t("paypalSettings.steps.save") }}
        </button>
      </template>
    </div>

    <!-- Connected: the account, the keys and the payment events. -->
    <template v-else>
      <div v-if="checked && !replacing" class="bc-set-pad pt-3">
        <div class="alert alert-success d-flex gap-2 align-items-start mb-0" role="status">
          <i class="bi bi-check-circle-fill flex-none mt-1" aria-hidden="true"></i>
          <div class="flex-grow-1 min-w-0">
            <b>{{ t("paypalSettings.answered") }}</b> {{ answered(checked, true) }}
          </div>
        </div>
        <div
          v-if="checked.problems.length"
          class="alert alert-warning d-flex gap-2 align-items-start mt-2 mb-0"
          role="note"
        >
          <i class="bi bi-exclamation-triangle-fill flex-none mt-1" aria-hidden="true"></i>
          <div class="flex-grow-1 min-w-0">
            <ul class="mb-0 ps-3">
              <li v-for="p in checked.problems" :key="p">{{ p }}</li>
            </ul>
          </div>
        </div>
        <div v-if="differs" class="d-flex flex-wrap align-items-center gap-2 mt-2">
          <span class="small">{{ t("paypalSettings.differs") }}</span>
          <button
            type="button"
            class="btn btn-primary btn-sm d-inline-flex align-items-center gap-2"
            :disabled="form.busy.value"
            @click="keep"
          >
            <span v-if="form.busy.value" class="spinner-border spinner-border-sm" aria-hidden="true"></span>
            {{ t("paypalSettings.saveAnswer") }}
          </button>
        </div>
        <div v-if="unplaced" class="alert alert-danger d-flex gap-2 align-items-start mt-2 mb-0" role="alert">
          <i class="bi bi-exclamation-octagon-fill flex-none mt-1" aria-hidden="true"></i>
          <div class="flex-grow-1 min-w-0">{{ unplaced }}</div>
        </div>
      </div>
      <div v-else-if="(checkError || unplaced) && !replacing" class="bc-set-pad pt-3">
        <div class="alert alert-danger d-flex gap-2 align-items-start mb-0" role="alert">
          <i class="bi bi-exclamation-octagon-fill flex-none mt-1" aria-hidden="true"></i>
          <div class="flex-grow-1 min-w-0">{{ checkError || unplaced }}</div>
        </div>
      </div>
      <SettingRow :title="t('paypalSettings.account')" :help="t('paypalSettings.accountHelp')">
        <div class="d-flex align-items-center gap-2">
          <span class="fw-semibold">{{ textOf("paypal_account_name") || t("paypalSettings.unnamed") }}</span>
          <BaseChip :tone="live ? 'success' : 'warning'">
            {{ live ? t("paypalSettings.liveChip") : t("paypalSettings.sandboxChip") }}
          </BaseChip>
        </div>
        <div v-if="textOf('paypal_account_email')" class="small text-body-secondary mt-1">
          {{ textOf("paypal_account_email") }}
        </div>
        <template v-if="savedBy('paypal_secret')" #source>
          <span>{{ t("paypalSettings.connectedBy", savedBy("paypal_secret")!) }}</span>
        </template>
      </SettingRow>
      <SettingRow
        v-slot="c"
        :title="t('paypalSettings.clientId')"
        :help="t('paypalSettings.clientIdHelp')"
        :setting="settings.paypal_client_id"
      >
        <input
          class="form-control font-monospace"
          :value="masked(textOf('paypal_client_id'), 4, 16)"
          readonly
          :aria-labelledby="c.labelledby"
          :aria-describedby="c.describedby"
        />
      </SettingRow>
      <SettingRow
        v-slot="c"
        :title="t('paypalSettings.secret')"
        :help="t('paypalSettings.secretRowHelp')"
        :recent="settings.paypal_secret?.recent"
      >
        <div class="input-group">
          <span class="input-group-text"><i class="bi bi-lock-fill" aria-hidden="true"></i></span>
          <input
            class="form-control font-monospace"
            value="••••••••••••"
            readonly
            :aria-labelledby="c.labelledby"
            :aria-describedby="c.describedby"
          />
          <button type="button" class="btn btn-outline-secondary" @click="replace">
            {{ t("paypalSettings.replace") }}
          </button>
        </div>
        <div v-if="savedBy('paypal_secret')" class="src">
          <span>{{ t("paypalSettings.sealedBy", savedBy("paypal_secret")!) }}</span>
        </div>
      </SettingRow>
      <SettingRow :title="t('paypalSettings.events')" :help="t('paypalSettings.eventsHelp')">
        <div class="bc-code mb-2">
          <span class="user-select-all">{{ info?.webhook_url }}</span>
          <button
            v-if="canCopy"
            type="button"
            class="btn btn-outline-secondary btn-sm"
            :title="t('paypalSettings.copy')"
            :aria-label="t('paypalSettings.copy')"
            @click="copy"
          >
            <i class="bi" :class="copied ? 'bi-check-lg' : 'bi-copy'" aria-hidden="true"></i>
          </button>
        </div>
        <div class="bc-chips mb-2">
          <span
            v-for="e in info?.events ?? []"
            :key="e"
            class="badge rounded-pill bg-body-secondary text-body-secondary border font-monospace fw-normal text-wrap text-break"
            >{{ e }}</span
          >
        </div>
        <div class="small fw-semibold mb-1">{{ t("paypalSettings.hookId") }}</div>
        <div v-if="textOf('paypal_webhook_id')" class="font-monospace small">
          {{ masked(textOf("paypal_webhook_id"), 6, 10, 3) }}
        </div>
        <div v-else class="alert alert-warning d-flex gap-2 align-items-start py-2 small mb-0" role="note">
          <i class="bi bi-exclamation-triangle-fill flex-none mt-1" aria-hidden="true"></i>
          <div class="flex-grow-1 min-w-0">{{ t("paypalSettings.noHook") }}</div>
        </div>
        <template #source>
          <span v-if="info?.last_event_at">
            <span class="bc-dot ok" aria-hidden="true"></span>
            {{ t("paypalSettings.lastEvent", { when: dayAndTime(info.last_event_at) })
            }}<template v-if="session.can('records.read')">
              ·
              <RouterLink :to="{ name: 'admin-payment-events' }">{{ t("paymentEvents.title") }}</RouterLink></template
            >
          </span>
          <span v-else>{{ t("settings.source.default", { value: t("paypalSettings.noEvent") }) }}</span>
        </template>
      </SettingRow>
    </template>
  </fieldset>

  <slot />

  <div
    v-if="form.ready.value && connected"
    class="bc-set-pad py-3 border-top d-flex flex-wrap align-items-center gap-2"
  >
    <button
      type="button"
      class="btn btn-outline-secondary d-inline-flex align-items-center gap-2"
      :disabled="!canChange || checking"
      @click="check({})"
    >
      <span v-if="checking && !replacing" class="spinner-border spinner-border-sm" aria-hidden="true"></span>
      <i v-else class="bi bi-plug" aria-hidden="true"></i>{{ t("paypalSettings.check") }}
    </button>
    <span class="small text-body-secondary">{{ t("paypalSettings.checkHelp") }}</span>
  </div>

  <BaseModal
    v-model:open="replacing"
    :title="t('paypalSettings.replaceSecret')"
    @submit="canSaveReplacement && saveReplacement()"
  >
    <p>{{ t("paypalSettings.replaceSecretText") }}</p>
    <div class="alert alert-info d-flex gap-2 align-items-start" role="note">
      <i class="bi bi-info-circle-fill flex-none mt-1" aria-hidden="true"></i>
      <div class="flex-grow-1 min-w-0">{{ t("paypalSettings.recentNote", { length: recentFor }) }}</div>
    </div>
    <label :for="`${ids.field}-new`" class="form-label">{{ t("paypalSettings.newSecret") }}</label>
    <input
      :id="`${ids.field}-new`"
      v-model="typed"
      type="password"
      class="form-control font-monospace"
      :class="{ 'is-invalid': !!replaceRefused || !!checkError }"
      autocomplete="new-password"
      spellcheck="false"
    />
    <div v-if="replaceRefused || checkError" class="invalid-feedback">{{ replaceRefused || checkError }}</div>
    <div class="form-text">{{ t("paypalSettings.newSecretHelp") }}</div>
    <div
      v-if="replaceChecked && checked"
      class="alert alert-success d-flex gap-2 align-items-start mt-3 mb-0"
      role="status"
    >
      <i class="bi bi-check-circle-fill flex-none mt-1" aria-hidden="true"></i>
      <div class="flex-grow-1 min-w-0">
        <b>{{ t("paypalSettings.answered") }}</b> {{ answered(checked, false) }}
      </div>
    </div>
    <template #footer>
      <button type="button" class="btn btn-outline-secondary" data-bs-dismiss="modal">
        {{ t("paypalSettings.cancel") }}
      </button>
      <button
        type="button"
        class="btn btn-outline-secondary d-inline-flex align-items-center gap-2"
        :disabled="checking || !typed.trim()"
        @click="checkReplacement"
      >
        <span v-if="checking" class="spinner-border spinner-border-sm" aria-hidden="true"></span>
        <i v-else class="bi bi-plug" aria-hidden="true"></i>{{ t("paypalSettings.checkWith") }}
      </button>
      <button type="submit" class="btn btn-primary" :disabled="!canSaveReplacement">
        {{ t("paypalSettings.saveSecret") }}
      </button>
    </template>
  </BaseModal>
</template>
