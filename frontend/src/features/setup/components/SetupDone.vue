<!-- SPDX-License-Identifier: Apache-2.0 -->
<script setup lang="ts">
import { computed, onMounted, ref, useId } from "vue";
import { useI18n } from "vue-i18n";
import { RouterLink } from "vue-router";

import { errorMessage } from "@/api/http";
import { getHome, type Home } from "@/features/home/api";
import { useSetup } from "@/features/home/composables/useSetup";
import { useDatabase } from "@/features/setup/composables/useDatabase";
import { useAdminSessionStore, type SetupState } from "@/stores/adminSession";

// Setup's last page: what was set, read back from the server as the home page reads it, so that it says what was
// saved rather than what was typed, and what can wait until later. Of the drawing's later steps only adding the team
// can be taken today; bringing in the customers and directory sign-in join it as BillCycle comes to do them. The
// account is signed in by now, so Open BillCycle goes straight in.
const props = defineProps<{ database: SetupState["database"] }>();
const session = useAdminSessionStore();
const { t } = useI18n();
const home = ref<Home | null>(null);
const loadError = ref("");
const { steps } = useSetup(home);
const { from } = useDatabase(() => props.database);
const teamTitle = useId();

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
    // Stripe's keys saved without its payment events say what is left; none saved, that it waits.
    payments
      ? {
          key: "payments",
          title: t("setup.steps.payments"),
          detail: payments.done || home.value?.setup.keys ? payments.detail : t("setup.paymentsSkipped"),
          done: payments.done,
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
  try {
    home.value = await getHome();
  } catch (e) {
    loadError.value = errorMessage(e);
  }
});
</script>

<template>
  <div v-if="loadError" class="alert alert-danger" role="alert">{{ loadError }}</div>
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
  </ul>
  <RouterLink :to="{ name: 'admin-home' }" class="btn btn-primary w-100">{{ t("setup.openBillCycle") }}</RouterLink>
</template>
