<!-- SPDX-License-Identifier: Apache-2.0 -->
<script setup lang="ts">
import { useI18n } from "vue-i18n";

// The bar at the foot of a settings page's last section that holds its unsaved changes: how many there are, and what
// saving them does beyond the obvious (why), then Discard and Save. With nothing changed it says how changes are saved,
// and Save waits. Save is the form's submit button, so Enter in a field saves too; blocked says why a save must wait
// (a test that has not passed), and holds it. For a role that may only look, it says so in place of the buttons. A page
// whose saving says more than how changes are saved, such as when what was saved goes out, says it instead (idle).
withDefaults(
  defineProps<{ count: number; why?: string; busy?: boolean; blocked?: string; readOnly?: boolean; idle?: string }>(),
  { why: "", busy: false, blocked: "", readOnly: false, idle: "" },
);
const emit = defineEmits<{ discard: [] }>();
const { t } = useI18n();
</script>

<template>
  <div v-if="readOnly" class="bc-savebar">
    <span class="grow">{{ t("settings.save.readOnly") }}</span>
  </div>
  <div v-else class="bc-savebar" :class="{ dirty: count > 0 }">
    <span class="grow" role="status">
      <template v-if="count > 0">
        {{ t("settings.save.unsaved", count) }}<template v-if="blocked || why"> · {{ blocked || why }}</template>
      </template>
      <template v-else>{{ idle || t("settings.save.idle") }}</template>
    </span>
    <button v-if="count > 0" type="button" class="btn btn-outline-secondary" :disabled="busy" @click="emit('discard')">
      {{ t("settings.save.discard") }}
    </button>
    <button type="submit" class="btn btn-primary" :disabled="count === 0 || busy || !!blocked">
      {{ t("settings.save.save") }}
    </button>
  </div>
</template>
