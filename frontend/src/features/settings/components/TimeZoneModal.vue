<!-- SPDX-License-Identifier: Apache-2.0 -->
<script setup lang="ts">
import { computed } from "vue";
import { useI18n } from "vue-i18n";

import BaseModal from "@/components/BaseModal.vue";
import { namedZone, offsetMinutes } from "@/utils/zones";

// Asked before a new time zone is saved, because everything BillCycle does at a time of day moves with it: how far,
// and what. How far is today's: a zone that keeps summer time when the other does not is an hour nearer or further for
// part of the year.
const open = defineModel<boolean>("open", { required: true });
const props = defineProps<{ from: string; to: string }>();
const emit = defineEmits<{ change: [] }>();
const { t, locale } = useI18n();

// The subscription run's hour, which is fixed: subscriptions are issued in the morning, before anyone looks.
const RUN_HOUR = 6;

const zone = computed(() => {
  const name = namedZone(props.to);
  return name ? t(`zones.${name}`) : props.to;
});
// How much later in the day, as the world's clocks run, the same hour comes in the new zone: positive is later.
const shift = computed(() => offsetMinutes(props.from) - offsetMinutes(props.to));
const lead = computed(() => {
  const m = Math.abs(shift.value);
  const hours = t("general.zone.hours", Math.floor(m / 60));
  const minutes = t("general.zone.minutes", m % 60);
  const amount = m % 60 === 0 ? hours : m < 60 ? minutes : t("general.zone.hoursAndMinutes", { hours, minutes });
  if (shift.value === 0) {
    return t("general.zone.same");
  }
  return t(shift.value > 0 ? "general.zone.later" : "general.zone.earlier", { amount });
});
const runAt = computed(() =>
  new Intl.DateTimeFormat(locale.value, { hour: "numeric", minute: "2-digit" }).format(new Date(2000, 0, 1, RUN_HOUR)),
);
</script>

<template>
  <BaseModal v-model:open="open" :title="t('general.zone.title', { zone })" @submit="emit('change')">
    <p>{{ lead }}</p>
    <ul class="ps-3">
      <li>{{ t("general.zone.run", { time: runAt, zone }) }}</li>
      <li>{{ t("general.zone.due", { zone }) }}</li>
      <li>{{ t("general.zone.reminders", { zone }) }}</li>
      <li>{{ t("general.zone.history", { zone }) }}</li>
    </ul>
    <div class="alert alert-info d-flex gap-2 align-items-start mb-0" role="note">
      <i class="bi bi-info-circle-fill flex-none mt-1" aria-hidden="true"></i>
      <div class="flex-grow-1 min-w-0">{{ t("general.zone.portal") }}</div>
    </div>
    <template #footer>
      <button type="button" class="btn btn-outline-secondary" data-bs-dismiss="modal">{{ t("modal.cancel") }}</button>
      <button type="submit" class="btn btn-primary">{{ t("general.zone.change", { zone }) }}</button>
    </template>
  </BaseModal>
</template>
