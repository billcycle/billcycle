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
import { checkStripe, type Changes, type StripeCheck, type Wallets } from "@/features/settings/api";
import SettingRow from "@/features/settings/components/SettingRow.vue";
import { useSettingsForm } from "@/features/settings/composables/useSettingsForm";
import { useAdminSessionStore } from "@/stores/adminSession";
import { dayAndTime, shortDay } from "@/utils/dates";

// Stripe's connection, at the top of Settings › Payments' Stripe section: its keys, the account they belong to, and
// where Stripe sends its payment events. Admins connect it (settings.providers); the other roles that may see settings
// see it. It is a section of the settings of its own (stripe), saved apart from the rest of the page: the keys are
// tried with Stripe before they are saved, and each asks for the password typed lately.
//
// Not connected, it is the drawing's steps: the two keys pasted, Check with Stripe, which says whose account they are,
// then the payment events' address and events to add in Stripe, with the signing secret Stripe gives for them, and
// Save. Connected, it is the account, the publishable key, the sealed secret key with Replace, and the payment events,
// with the sealed signing secret and when the last one came; Replace opens a window that checks a new key with Stripe
// before it is saved. Check connection, under the rows the page puts in the section, tries the saved keys again.
//
// The page's rows (what customers pay with, and the card fee) go in the slot, between the connection and Check
// connection, as the drawing has them; they are shown before Stripe is connected too, as they are settings of their own.
// Under Cards the page says how Apple Pay and Google Pay stand, which it hears from here (wallets): as the server last
// said, or as Check connection has just found.
const STEPS = ["keys", "check", "events", "save"] as const;
const PRESENT = "https://dashboard.stripe.com/test/apikeys";

const emit = defineEmits<{ wallets: [Wallets | null] }>();
const { t } = useI18n();
const { recentFor } = useStaffLengths();
const session = useAdminSessionStore();
const toasts = usePageToasts();
const form = useSettingsForm("stripe");
const { values, settings, refused } = form;
const ids = { publishable: useId(), secret: useId(), signing: useId(), secretHelp: useId(), field: useId() };
onMounted(() => void form.load());

const canChange = computed(() => session.can("settings.providers"));
const connected = computed(() => !!settings.value.stripe_secret_key?.set);
const signed = computed(() => !!settings.value.stripe_webhook_secret?.set);
const live = computed(() => String(settings.value.stripe_publishable_key?.value ?? "").startsWith("pk_live_"));
const info = computed(() => form.stripe.value);
watch(info, (i) => emit("wallets", i?.wallets ?? null));

// A key or an ID with its middle left out, as the drawing shows them: enough to tell one from another. The publishable
// key keeps a key's length of dots, the account ID a few.
const masked = (s: string, head: number, dots = 4): string =>
  s.length > head + 4 ? `${s.slice(0, head)}${"•".repeat(dots)}${s.slice(-4)}` : s;
const textOf = (name: string): string => String(settings.value[name]?.value ?? "");
const savedBy = (name: string): { who: string; when: string } | null => {
  const c = settings.value[name]?.changed;
  return c ? { who: c.by, when: shortDay(c.at) } : null;
};

// What Stripe answered to the last check, or why it could not be asked.
const checked = ref<StripeCheck | null>(null);
const checkError = ref("");
const checking = ref(false);
async function check(changes: Changes): Promise<boolean> {
  checking.value = true;
  checkError.value = "";
  checked.value = null;
  try {
    checked.value = await checkStripe(changes);
    if (checked.value.wallets) {
      emit("wallets", checked.value.wallets);
    }
    return true;
  } catch (e) {
    checkError.value = errorMessage(e);
    return false;
  } finally {
    checking.value = false;
  }
}
const answered = computed(() => {
  const c = checked.value;
  if (!c) {
    return "";
  }
  const mode = c.account.live ? t("stripeSettings.live") : t("stripeSettings.test");
  return c.account.name
    ? t("stripeSettings.answeredAccount", { name: c.account.name, mode })
    : t("stripeSettings.answeredRestricted", { mode });
});

// Connecting: the steps as far as they have come. A key changed after a check is checked again.
const keysTyped = computed(() => String(values.stripe_publishable_key ?? "") + String(values.stripe_secret_key ?? ""));
watch(keysTyped, () => {
  if (!connected.value) {
    checked.value = null;
  }
});
const step = computed(() => {
  if (!checked.value) {
    return keysTyped.value.trim() === "" ? 0 : 1;
  }
  return String(values.stripe_webhook_secret ?? "").trim() === "" ? 2 : 3;
});
const steps = computed(() => STEPS.map((s) => t(`stripeSettings.steps.${s}`)));
async function connect(): Promise<void> {
  if (await form.save()) {
    checked.value = null;
    // The boxes of the two keys go once they are saved, and with them what was typed there meanwhile, for the next save
    // not to send what nobody sees. The signing secret's box stays, with what is typed in it.
    Object.assign(values, { stripe_publishable_key: textOf("stripe_publishable_key"), stripe_secret_key: null });
    toasts.success(t("stripeSettings.connected"));
  }
}

// The signing secret, when the keys were saved without one: pasted and saved on its own.
async function sign(): Promise<void> {
  if (await form.save()) {
    toasts.success(t("stripeSettings.savedSigning"));
  }
}

// Replace: a window for a new secret key, checked with Stripe before it can be saved, or a new signing secret.
const replacing = ref<"" | "secret" | "signing">("");
const open = computed({ get: () => replacing.value !== "", set: (on: boolean) => !on && (replacing.value = "") });
const typed = ref("");
const replaceChecked = ref(false);
const name = computed(() => (replacing.value === "secret" ? "stripe_secret_key" : "stripe_webhook_secret"));
function replace(kind: "secret" | "signing"): void {
  typed.value = "";
  replaceChecked.value = false;
  checkError.value = "";
  checked.value = null;
  form.discard();
  replacing.value = kind;
}
watch(typed, () => (replaceChecked.value = false));
// A new key, and what Stripe said of it, are the window's, and go with it: one put aside is not sent with the next save.
watch(replacing, (kind) => {
  if (!kind) {
    checked.value = null;
    checkError.value = "";
    form.discard();
  }
});
async function checkReplacement(): Promise<void> {
  replaceChecked.value = await check({ stripe_secret_key: typed.value.trim() });
}
async function saveReplacement(): Promise<void> {
  values[name.value] = typed.value.trim();
  if (await form.save(open)) {
    replacing.value = "";
    toasts.success(t("stripeSettings.savedKey"));
  }
}
const canSaveReplacement = computed(
  () => typed.value.trim() !== "" && (replacing.value === "signing" || replaceChecked.value) && !form.busy.value,
);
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
  refused.message && !replacing.value && !refused.setting.startsWith("stripe_") ? refused.message : "",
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
          <label :for="ids.publishable" class="form-label">
            {{ t("stripeSettings.publishable") }}<span class="text-danger" aria-hidden="true"> *</span>
          </label>
          <input
            :id="ids.publishable"
            v-model="values.stripe_publishable_key"
            class="form-control font-monospace"
            :class="{ 'is-invalid': !!errorFor('stripe_publishable_key') }"
            :placeholder="t('stripeSettings.publishablePlaceholder')"
            autocomplete="off"
            spellcheck="false"
          />
          <div v-if="errorFor('stripe_publishable_key')" class="invalid-feedback">
            {{ errorFor("stripe_publishable_key") }}
          </div>
        </div>
        <div class="col-lg-6">
          <label :for="ids.secret" class="form-label">
            {{ t("stripeSettings.secret") }}<span class="text-danger" aria-hidden="true"> *</span>
          </label>
          <input
            :id="ids.secret"
            v-model="values.stripe_secret_key"
            type="password"
            class="form-control font-monospace"
            :class="{ 'is-invalid': !!errorFor('stripe_secret_key') }"
            :placeholder="t('stripeSettings.secretPlaceholder')"
            :aria-describedby="ids.secretHelp"
            autocomplete="new-password"
            spellcheck="false"
          />
          <div v-if="errorFor('stripe_secret_key')" class="invalid-feedback">{{ errorFor("stripe_secret_key") }}</div>
          <div :id="ids.secretHelp" class="form-text">{{ t("stripeSettings.secretHelp") }}</div>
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
          <i v-else class="bi bi-plug" aria-hidden="true"></i>{{ t("stripeSettings.checkWith") }}
        </button>
        <a class="btn btn-outline-secondary" :href="PRESENT" target="_blank" rel="noopener">
          {{ t("stripeSettings.testKeys") }}
        </a>
      </div>

      <template v-if="checked">
        <div class="alert alert-success d-flex gap-2 align-items-start mt-3 mb-0" role="status">
          <i class="bi bi-check-circle-fill flex-none mt-1" aria-hidden="true"></i>
          <div class="flex-grow-1 min-w-0">
            <b>{{ t("stripeSettings.answered") }}</b> {{ answered }}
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
          <div class="fw-semibold mb-1">{{ t("stripeSettings.events") }}</div>
          <p class="small text-body-secondary mb-2">{{ t("stripeSettings.eventsHelp") }}</p>
          <div class="bc-code mb-2">
            <span class="user-select-all">{{ info?.webhook_url }}</span>
            <button
              v-if="canCopy"
              type="button"
              class="btn btn-outline-secondary btn-sm"
              :title="t('stripeSettings.copy')"
              :aria-label="t('stripeSettings.copy')"
              @click="copy"
            >
              <i class="bi" :class="copied ? 'bi-check-lg' : 'bi-copy'" aria-hidden="true"></i>
            </button>
          </div>
          <div class="bc-chips mb-3">
            <span
              v-for="e in info?.events ?? []"
              :key="e"
              class="badge rounded-pill bg-body-secondary text-body-secondary border font-monospace fw-normal text-wrap text-break"
              >{{ e }}</span
            >
          </div>
          <label :for="ids.signing" class="form-label">{{ t("stripeSettings.signing") }}</label>
          <input
            :id="ids.signing"
            v-model="values.stripe_webhook_secret"
            type="password"
            class="form-control font-monospace bc-signing"
            :class="{ 'is-invalid': !!errorFor('stripe_webhook_secret') }"
            :placeholder="t('stripeSettings.signingPlaceholder')"
            autocomplete="new-password"
            spellcheck="false"
          />
          <div v-if="errorFor('stripe_webhook_secret')" class="invalid-feedback">
            {{ errorFor("stripe_webhook_secret") }}
          </div>
          <div class="form-text">{{ t("stripeSettings.signingHelp") }}</div>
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
          {{ t("stripeSettings.steps.save") }}
        </button>
      </template>
    </div>

    <!-- Connected: the account, the keys and the payment events. -->
    <template v-else>
      <div v-if="checked && !replacing" class="bc-set-pad pt-3">
        <div class="alert alert-success d-flex gap-2 align-items-start mb-0" role="status">
          <i class="bi bi-check-circle-fill flex-none mt-1" aria-hidden="true"></i>
          <div class="flex-grow-1 min-w-0">
            <b>{{ t("stripeSettings.answered") }}</b> {{ answered }}
            {{ checked.problems.length ? "" : t("stripeSettings.allEvents", { count: info?.events.length ?? 0 }) }}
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
      </div>
      <div v-else-if="checkError && !replacing" class="bc-set-pad pt-3">
        <div class="alert alert-danger d-flex gap-2 align-items-start mb-0" role="alert">
          <i class="bi bi-exclamation-octagon-fill flex-none mt-1" aria-hidden="true"></i>
          <div class="flex-grow-1 min-w-0">{{ checkError }}</div>
        </div>
      </div>
      <SettingRow :title="t('stripeSettings.account')" :help="t('stripeSettings.accountHelp')">
        <div class="d-flex align-items-center gap-2">
          <span class="fw-semibold">{{ textOf("stripe_account_name") || t("stripeSettings.unnamed") }}</span>
          <BaseChip :tone="live ? 'success' : 'warning'">
            {{ live ? t("stripeSettings.liveChip") : t("stripeSettings.testChip") }}
          </BaseChip>
        </div>
        <div v-if="textOf('stripe_account')" class="small font-monospace text-body-secondary mt-1">
          {{ masked(textOf("stripe_account"), 7) }}
        </div>
        <template v-if="savedBy('stripe_secret_key')" #source>
          <span>{{ t("stripeSettings.connectedBy", savedBy("stripe_secret_key")!) }}</span>
        </template>
      </SettingRow>
      <SettingRow
        v-slot="c"
        :title="t('stripeSettings.publishable')"
        :help="t('stripeSettings.publishableHelp')"
        :setting="settings.stripe_publishable_key"
      >
        <input
          class="form-control font-monospace"
          :value="masked(textOf('stripe_publishable_key'), 11, 14)"
          readonly
          :aria-labelledby="c.labelledby"
          :aria-describedby="c.describedby"
        />
      </SettingRow>
      <SettingRow
        v-slot="c"
        :title="t('stripeSettings.secret')"
        :help="t('stripeSettings.secretRowHelp')"
        :recent="settings.stripe_secret_key?.recent"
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
          <button type="button" class="btn btn-outline-secondary" @click="replace('secret')">
            {{ t("stripeSettings.replace") }}
          </button>
        </div>
        <div v-if="savedBy('stripe_secret_key')" class="src">
          <span>{{ t("stripeSettings.sealedBy", savedBy("stripe_secret_key")!) }}</span>
        </div>
      </SettingRow>
      <SettingRow :title="t('stripeSettings.events')" :help="t('stripeSettings.eventsHelp')">
        <div class="bc-code mb-2">
          <span class="user-select-all">{{ info?.webhook_url }}</span>
          <button
            v-if="canCopy"
            type="button"
            class="btn btn-outline-secondary btn-sm"
            :title="t('stripeSettings.copy')"
            :aria-label="t('stripeSettings.copy')"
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
        <label :for="ids.field" class="small fw-semibold mb-1 d-block">{{ t("stripeSettings.signing") }}</label>
        <div v-if="signed" class="input-group">
          <span class="input-group-text"><i class="bi bi-lock-fill" aria-hidden="true"></i></span>
          <input :id="ids.field" class="form-control font-monospace" value="••••••••••••" readonly />
          <button type="button" class="btn btn-outline-secondary" @click="replace('signing')">
            {{ t("stripeSettings.replace") }}
          </button>
        </div>
        <template v-else>
          <div class="alert alert-warning d-flex gap-2 align-items-start py-2 small mb-2" role="note">
            <i class="bi bi-exclamation-triangle-fill flex-none mt-1" aria-hidden="true"></i>
            <div class="flex-grow-1 min-w-0">{{ t("stripeSettings.noSigning") }}</div>
          </div>
          <div class="input-group has-validation">
            <input
              :id="ids.field"
              v-model="values.stripe_webhook_secret"
              type="password"
              class="form-control font-monospace"
              :class="{ 'is-invalid': !!errorFor('stripe_webhook_secret') }"
              :placeholder="t('stripeSettings.signingPlaceholder')"
              autocomplete="new-password"
              spellcheck="false"
            />
            <button
              type="button"
              class="btn btn-primary"
              :disabled="form.busy.value || !String(values.stripe_webhook_secret ?? '').trim()"
              @click="sign"
            >
              {{ t("stripeSettings.saveSecret") }}
            </button>
            <div v-if="errorFor('stripe_webhook_secret')" class="invalid-feedback">
              {{ errorFor("stripe_webhook_secret") }}
            </div>
          </div>
        </template>
        <div v-if="signed && savedBy('stripe_webhook_secret')" class="src">
          <span>{{ t("stripeSettings.sealedBy", savedBy("stripe_webhook_secret")!) }}</span>
        </div>
        <template #source>
          <span v-if="info?.last_event_at">
            <span class="bc-dot ok" aria-hidden="true"></span>
            {{ t("stripeSettings.lastEvent", { when: dayAndTime(info.last_event_at) })
            }}<template v-if="session.can('records.read')">
              ·
              <RouterLink :to="{ name: 'admin-payment-events' }">{{ t("paymentEvents.title") }}</RouterLink></template
            >
          </span>
          <span v-else>{{ t("settings.source.default", { value: t("stripeSettings.noEvent") }) }}</span>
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
      <i v-else class="bi bi-plug" aria-hidden="true"></i>{{ t("stripeSettings.check") }}
    </button>
    <span class="small text-body-secondary">{{ t("stripeSettings.checkHelp") }}</span>
  </div>

  <BaseModal
    v-model:open="open"
    :title="replacing === 'signing' ? t('stripeSettings.replaceSigning') : t('stripeSettings.replaceSecret')"
    @submit="canSaveReplacement && saveReplacement()"
  >
    <p>
      {{ replacing === "signing" ? t("stripeSettings.replaceSigningText") : t("stripeSettings.replaceSecretText") }}
    </p>
    <div class="alert alert-info d-flex gap-2 align-items-start" role="note">
      <i class="bi bi-info-circle-fill flex-none mt-1" aria-hidden="true"></i>
      <div class="flex-grow-1 min-w-0">{{ t("stripeSettings.recentNote", { length: recentFor }) }}</div>
    </div>
    <label :for="`${ids.field}-new`" class="form-label">
      {{ replacing === "signing" ? t("stripeSettings.newSigning") : t("stripeSettings.newSecret") }}
    </label>
    <input
      :id="`${ids.field}-new`"
      v-model="typed"
      type="password"
      class="form-control font-monospace"
      :class="{ 'is-invalid': !!replaceRefused || (replacing === 'secret' && !!checkError) }"
      autocomplete="new-password"
      spellcheck="false"
    />
    <div v-if="replaceRefused || (replacing === 'secret' && checkError)" class="invalid-feedback">
      {{ replaceRefused || checkError }}
    </div>
    <div v-if="replacing === 'secret'" class="form-text">{{ t("stripeSettings.newSecretHelp") }}</div>
    <div
      v-if="replacing === 'secret' && replaceChecked && checked"
      class="alert alert-success d-flex gap-2 align-items-start mt-3 mb-0"
      role="status"
    >
      <i class="bi bi-check-circle-fill flex-none mt-1" aria-hidden="true"></i>
      <div class="flex-grow-1 min-w-0">
        <b>{{ t("stripeSettings.answered") }}</b> {{ answered }}
      </div>
    </div>
    <template #footer>
      <button type="button" class="btn btn-outline-secondary" data-bs-dismiss="modal">
        {{ t("stripeSettings.cancel") }}
      </button>
      <button
        v-if="replacing === 'secret'"
        type="button"
        class="btn btn-outline-secondary d-inline-flex align-items-center gap-2"
        :disabled="checking || !typed.trim()"
        @click="checkReplacement"
      >
        <span v-if="checking" class="spinner-border spinner-border-sm" aria-hidden="true"></span>
        <i v-else class="bi bi-plug" aria-hidden="true"></i>{{ t("stripeSettings.checkWith") }}
      </button>
      <button type="submit" class="btn btn-primary" :disabled="!canSaveReplacement">
        {{ replacing === "signing" ? t("stripeSettings.saveSecret") : t("stripeSettings.saveKey") }}
      </button>
    </template>
  </BaseModal>
</template>
