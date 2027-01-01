<!-- SPDX-License-Identifier: Apache-2.0 -->
<script setup lang="ts">
import { computed, useId } from "vue";
import { useI18n } from "vue-i18n";
import { RouterLink } from "vue-router";

import type { Step } from "@/features/home/composables/useSetup";

// The first day's list of what is left to set up, beside how far it has come. A step done says what it was set to; a
// step left has the one button that takes it to its settings page, described by the step's name for a screen reader,
// as "Add" alone says little.
const props = defineProps<{ steps: Step[]; done: number }>();
const { t } = useI18n();
const id = useId();

const percent = computed(() => (props.steps.length ? Math.round((props.done / props.steps.length) * 100) : 0));
</script>

<template>
  <div class="card">
    <div class="card-body">
      <div class="row g-4 align-items-center">
        <div class="col-lg-5">
          <h2 class="h5">{{ t("home.setup.title") }}</h2>
          <p class="text-body-secondary mb-3">{{ t("home.setup.body") }}</p>
          <div
            class="progress"
            role="progressbar"
            :aria-label="t('home.setup.progress')"
            :aria-valuenow="percent"
            aria-valuemin="0"
            aria-valuemax="100"
            style="height: 8px"
          >
            <div class="progress-bar" :style="{ width: `${percent}%` }"></div>
          </div>
          <p class="small text-body-secondary mt-2 mb-0">
            {{ t("home.setup.count", { done, total: steps.length }) }}
          </p>
        </div>
        <div class="col-lg-7">
          <ul class="list-group">
            <li v-for="step in steps" :key="step.key" class="list-group-item d-flex align-items-center gap-3">
              <i
                class="bi flex-none"
                :class="step.done ? 'bi-check-circle-fill text-success' : 'bi-circle text-body-secondary'"
                aria-hidden="true"
              ></i>
              <div class="flex-grow-1 min-w-0">
                <div :id="`${id}-${step.key}`" class="fw-semibold">{{ step.title }}</div>
                <div class="small text-body-secondary">{{ step.detail }}</div>
              </div>
              <span v-if="step.done" class="bc-whole small text-success fw-semibold">{{
                t("home.setup.doneStep")
              }}</span>
              <RouterLink
                v-else
                :to="step.to"
                class="btn btn-outline-secondary btn-sm"
                :aria-describedby="`${id}-${step.key}`"
              >
                {{ step.go }}
              </RouterLink>
            </li>
          </ul>
        </div>
      </div>
    </div>
  </div>
</template>
