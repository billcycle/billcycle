<!-- SPDX-License-Identifier: Apache-2.0 -->
<script setup lang="ts">
import { computed, useId, useSlots } from "vue";
import { useI18n } from "vue-i18n";

import type { Setting } from "@/features/settings/api";
import { shortDay } from "@/utils/dates";

// A setting: what it is and what it does, beside its control, and under the control where its value came from. The
// control is the slot's, given the IDs of the row's title and help to name and describe it by.
//
// Where the value came from is said one of six ways, the first that holds:
//   it was decided as this BillCycle was built (builtIn);
//   the server's environment decides it (pinned), with the variable's name, or the row shows what the environment
//   set rather than a setting (env), with the name of each variable that sets it;
//   it is changed and not saved yet, and what it was;
//   it was typed in and has no default to go back to (required, or a default of nothing that means nothing): who set
//   it, and when;
//   it was changed from its default: who changed it, when, what the default is, and Reset, which puts the default
//   back as a change to save;
//   it is its default, and what that is.
// A row whose value is said some other way (a figure counted from the records) gives the source slot instead, and one
// whose help names a record, to open it, the help slot.
//
// A setting the environment decides cannot be changed here, so its control is turned off; so is a row of what the
// environment set, and of what was built in.
const props = withDefaults(
  defineProps<{
    title: string;
    help?: string;
    setting?: Setting | null;
    // The setting differs from what is saved.
    dirty?: boolean;
    // What is saved, in words, for "Not saved yet · was …".
    was?: string;
    // The default, in words.
    byDefault?: string;
    // What the server refused in it at the last save.
    error?: string;
    // It asks for the password again before it is saved.
    recent?: boolean;
    // The control takes the row's whole width, under the title.
    wide?: boolean;
    // Its default is nothing, and nothing means something to go back to: no mail server, or the business's own name
    // as who mail is from. Changed, it says who changed it and offers Reset, as a row with any other default does.
    resettable?: boolean;
    // The variables in the server's environment that set what the row shows, for a row of what the environment set
    // rather than of a setting (Settings › Server).
    env?: string[];
    // What the row shows was decided as this BillCycle was built, so that no variable changes it either.
    builtIn?: boolean;
  }>(),
  {
    help: "",
    setting: null,
    dirty: false,
    was: "",
    byDefault: "",
    error: "",
    recent: false,
    wide: false,
    resettable: false,
    env: () => [],
    builtIn: false,
  },
);
const emit = defineEmits<{ reset: [] }>();
const slots = useSlots();
const { t } = useI18n();
const titleId = useId();
const helpId = useId();
const errorId = useId();

type Source = "built" | "env" | "pinned" | "dirty" | "set" | "changed" | "default" | "";
const source = computed<Source>(() => {
  const s = props.setting;
  if (props.builtIn) return "built";
  if (props.env.length > 0) return "env";
  if (s?.pinned) return "pinned";
  if (props.dirty) return "dirty";
  if (!s) return "";
  if (s.changed) return s.required || (s.default === "" && !props.resettable) ? "set" : "changed";
  return "default";
});
const when = computed(() => (props.setting?.changed ? shortDay(props.setting.changed.at) : ""));
const helped = computed(() => !!props.help || !!slots.help);
const describedBy = computed(() => [helped.value ? helpId : "", props.error ? errorId : ""].filter(Boolean).join(" "));
const locked = computed(() => props.builtIn || props.env.length > 0 || !!props.setting?.pinned);
</script>

<template>
  <div class="bc-set" :class="{ dirty, pinned: locked, wide }">
    <div class="min-w-0">
      <h3>
        <span :id="titleId">{{ title }}</span>
        <span v-if="recent" class="bc-recent">
          <i class="bi bi-shield-lock" aria-hidden="true"></i>{{ t("settings.recent") }}
        </span>
      </h3>
      <p v-if="helped" :id="helpId">
        <slot name="help">{{ help }}</slot>
      </p>
    </div>
    <div class="min-w-0">
      <fieldset class="min-w-0" :disabled="locked">
        <slot :labelledby="titleId" :describedby="describedBy || undefined" :invalid="!!error" />
      </fieldset>
      <div v-if="error" :id="errorId" class="invalid-feedback d-block">{{ error }}</div>
      <div v-if="$slots.source || source" class="src">
        <slot name="source">
          <span v-if="source === 'built'">{{ t("settings.source.built") }}</span>
          <template v-else-if="source === 'env'">
            <span v-for="name in env" :key="name" class="bc-envtag">
              <i class="bi bi-lock-fill" aria-hidden="true"></i>{{ name }}
            </span>
            <span>{{ t("settings.source.env") }}</span>
          </template>
          <template v-else-if="source === 'pinned'">
            <span class="bc-envtag"><i class="bi bi-lock-fill" aria-hidden="true"></i>{{ setting?.pinned }}</span>
            <span>{{ t("settings.source.env") }}</span>
          </template>
          <template v-else-if="source === 'dirty'">
            <span class="text-primary fw-semibold">{{ t("settings.source.notSaved") }}</span>
            <span>{{ t("settings.source.was", { value: was }) }}</span>
          </template>
          <span v-else-if="source === 'set'">
            {{ t("settings.source.setBy", { who: setting?.changed?.by, when }) }}
          </span>
          <template v-else-if="source === 'changed'">
            <span>{{ t("settings.source.changed", { who: setting?.changed?.by, when, value: byDefault }) }}</span>
            <button type="button" class="btn btn-link" @click="emit('reset')">
              {{ t("settings.source.reset") }}
            </button>
          </template>
          <span v-else-if="source === 'default'">{{ t("settings.source.default", { value: byDefault }) }}</span>
        </slot>
      </div>
    </div>
  </div>
</template>
