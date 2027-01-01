<!-- SPDX-License-Identifier: Apache-2.0 -->
<script setup lang="ts">
import { onMounted, ref } from "vue";
import { useI18n } from "vue-i18n";

import { errorMessage } from "@/api/http";
import { useLoad } from "@/composables/useLoad";
import { usePageToasts } from "@/composables/usePageToasts";
import { getNotices, setNotices, type Notices } from "@/features/profile/api";

// Emails to you, as drawn: a switch for each email to staff there is so far, each saved as it is turned: a customer
// approving or declining a quote online, and autopay failing for good. The drawing's emails about bounces and failed
// payment events, and its summary every Monday morning, join with what sends them. A switch that cannot be saved is
// put back, with why in a notice, and the switches are read again, as what they showed may be out of date.
const { t } = useI18n();
const toasts = usePageToasts();

const notices = useLoad(() => getNotices());
onMounted(notices.load);
const busy = ref(false);

async function turned(key: keyof Notices, event: Event): Promise<void> {
  const box = event.target as HTMLInputElement;
  busy.value = true;
  try {
    notices.data.value = await setNotices({ ...notices.data.value!, [key]: box.checked });
  } catch (e) {
    box.checked = !box.checked;
    toasts.error(errorMessage(e));
    await notices.load();
  } finally {
    busy.value = false;
  }
}
</script>

<template>
  <div class="card" data-test="notices">
    <div class="card-header">
      <div class="min-w-0">
        <h2>{{ t("profile.emails") }}</h2>
      </div>
    </div>
    <div class="card-body">
      <div v-if="notices.data.value" class="d-grid gap-2">
        <div class="form-check form-switch">
          <input
            id="notices-quotes"
            class="form-check-input"
            type="checkbox"
            role="switch"
            :checked="notices.data.value.quotes"
            :disabled="busy"
            @change="turned('quotes', $event)"
          />
          <label class="form-check-label" for="notices-quotes">{{ t("profile.quoteNotices") }}</label>
        </div>
        <div class="form-check form-switch">
          <input
            id="notices-autopay"
            class="form-check-input"
            type="checkbox"
            role="switch"
            :checked="notices.data.value.autopay"
            :disabled="busy"
            @change="turned('autopay', $event)"
          />
          <label class="form-check-label" for="notices-autopay">{{ t("profile.autopayNotices") }}</label>
        </div>
      </div>
      <div v-else-if="notices.error.value" class="alert alert-danger mb-0" role="alert">{{ notices.error.value }}</div>
    </div>
  </div>
</template>
