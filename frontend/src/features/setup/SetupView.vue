<!-- SPDX-License-Identifier: Apache-2.0 -->
<script setup lang="ts">
import { computed, nextTick, ref, useTemplateRef, watch } from "vue";
import { useI18n } from "vue-i18n";

import BarePage from "@/components/BarePage.vue";
import BaseChip from "@/components/BaseChip.vue";
import BaseSteps from "@/components/BaseSteps.vue";
import EntryHead from "@/components/EntryHead.vue";
import RecentPasswordModal from "@/components/RecentPasswordModal.vue";
import SetupAccount from "@/features/setup/components/SetupAccount.vue";
import SetupBusiness from "@/features/setup/components/SetupBusiness.vue";
import SetupClosed from "@/features/setup/components/SetupClosed.vue";
import SetupDone from "@/features/setup/components/SetupDone.vue";
import SetupMail from "@/features/setup/components/SetupMail.vue";
import SetupPayments from "@/features/setup/components/SetupPayments.vue";
import { useAdminSessionStore } from "@/stores/adminSession";

// Setting BillCycle up on its first start, from the browser, so that nobody has to edit a file: the first Admin, then
// the business, the payment providers and the mail server, then what was set. The page opens only while BillCycle has
// no account, and only for thirty minutes from the server's start (router/adminGuards.ts): the chip says until when,
// and once they are up the page says how to open it again.
//
// The account is made first, and signs in, so that the steps after it are saved as Settings saves them, with the same
// rules and the same trail; from then on the thirty minutes no longer matter, and the chip goes. There is no going back
// to the account, which is made, and the steps are not addresses of their own: the page opened again once there is an
// account leads home, whose first-day list has whatever was left.
type Step = "account" | "business" | "payments" | "mail" | "done";
const STEPS: Step[] = ["account", "business", "payments", "mail", "done"];

const session = useAdminSessionStore();
const { t, locale } = useI18n();
const step = ref<Step>("account");
// The database is said as setup found it on opening: once the account is made, how setup stands names none.
const database = session.setup?.database ?? null;
const closed = computed(() => step.value === "account" && !!session.setup?.required && session.setup.closed);
// openUntil is when the thirty minutes are up, by the browser's clock, and not in the zone utils/dates.ts writes times
// in: the business has chosen none yet, and the server says UTC until it has.
const openUntil = computed(() => {
  const until = session.setup?.open_until;
  return until
    ? new Intl.DateTimeFormat(locale.value, { hour: "numeric", minute: "2-digit" }).format(new Date(until))
    : "";
});
const names = computed(() => [
  t("setup.steps.account"),
  t("setup.steps.business"),
  t("setup.steps.payments"),
  t("setup.steps.mail"),
  t("setup.steps.done"),
]);
// now is the step's place among the steps, and their number once all are done.
const now = computed(() => (step.value === "done" ? STEPS.length : STEPS.indexOf(step.value)));

// Each step is a new page to whoever cannot see it change, so its heading takes the focus, as a new page's would.
const card = useTemplateRef<HTMLElement>("card");
watch(step, async () => {
  await nextTick();
  const head = card.value?.querySelector<HTMLElement>(step.value === "done" ? "h1" : "form h2");
  head?.setAttribute("tabindex", "-1");
  head?.focus();
});
</script>

<template>
  <BarePage foot="version">
    <SetupClosed v-if="closed" />
    <div v-else ref="card" class="card bc-bare-card wide">
      <div class="card-body">
        <EntryHead
          v-if="step === 'done'"
          icon="check-lg"
          tone="success"
          :title="t('setup.ready')"
          :sub="t('setup.readyLead')"
        />
        <div v-else class="d-flex flex-wrap align-items-start justify-content-between gap-2 mb-3">
          <div class="min-w-0">
            <h1 class="h2 mb-1">{{ t("setup.title") }}</h1>
            <p class="text-body-secondary mb-0">{{ t("setup.lead") }}</p>
          </div>
          <BaseChip v-if="step === 'account' && openUntil" tone="warning" icon="clock">
            {{ t("setup.openUntil", { time: openUntil }) }}
          </BaseChip>
        </div>
        <div class="mb-4"><BaseSteps :steps="names" :now="now" /></div>
        <SetupAccount v-if="step === 'account'" :database="database" @done="step = 'business'" />
        <SetupBusiness v-else-if="step === 'business'" @done="step = 'payments'" />
        <SetupPayments v-else-if="step === 'payments'" @back="step = 'business'" @done="step = 'mail'" />
        <SetupMail v-else-if="step === 'mail'" @back="step = 'payments'" @done="step = 'done'" />
        <SetupDone v-else :database="database" />
      </div>
    </div>
    <RecentPasswordModal />
  </BarePage>
</template>
