<!-- SPDX-License-Identifier: Apache-2.0 -->
<script setup lang="ts">
import { computed } from "vue";
import { useI18n } from "vue-i18n";

import BaseChip from "@/components/BaseChip.vue";
import { useStaffLengths } from "@/composables/useStaffLengths";
import type { Device, Session } from "@/features/profile/api";
import { dayAndTime } from "@/utils/dates";

// Where you are signed in: this browser first, marked as where you are, then each other, with Sign out for each, and
// Sign out everywhere else when there is anywhere else. Its sub-line says how long a session lasts, as Settings › Staff
// sign-in has it.
const props = defineProps<{ sessions: Session[]; busy: boolean }>();
const emit = defineEmits<{ end: [id: number]; endOthers: [] }>();
const { t } = useI18n();
const { idleFor, sessionFor } = useStaffLengths();

const listed = computed(() => [...props.sessions].sort((a, b) => Number(b.current) - Number(a.current)));
const icons: Record<Device, string> = { computer: "bi-laptop", phone: "bi-phone", tablet: "bi-tablet" };
</script>

<template>
  <div class="card">
    <div class="card-header">
      <div class="min-w-0">
        <h2>{{ t("profile.sessions") }}</h2>
        <p class="bc-sub">{{ t("profile.sessionsSub", { idle: idleFor, longest: sessionFor }) }}</p>
      </div>
    </div>
    <ul class="list-group list-group-flush">
      <li v-for="s in listed" :key="s.id" class="list-group-item d-flex align-items-center gap-3">
        <i class="bi flex-none fs-5 text-body-secondary" :class="icons[s.device]" aria-hidden="true"></i>
        <div class="flex-grow-1 min-w-0">
          <div class="fw-semibold">
            {{ s.current ? t(`thisDevice.${s.device}`) : t(`devices.${s.device}`) }}
            <BaseChip v-if="s.current" tone="success">{{ t("profile.youAreHere") }}</BaseChip>
          </div>
          <div class="small text-body-secondary">
            {{ t("profile.signedIn", { when: dayAndTime(s.created_at), ip: s.ip_address }) }}
          </div>
        </div>
        <span v-if="!s.current" class="flex-none">
          <button type="button" class="btn btn-outline-secondary btn-sm" :disabled="busy" @click="emit('end', s.id)">
            {{ t("profile.signOut") }}
          </button>
        </span>
      </li>
    </ul>
    <div class="card-footer bg-transparent">
      <button
        type="button"
        class="btn btn-outline-secondary btn-sm"
        :disabled="busy || sessions.length < 2"
        @click="emit('endOthers')"
      >
        {{ t("profile.signOutOthers") }}
      </button>
    </div>
  </div>
</template>
