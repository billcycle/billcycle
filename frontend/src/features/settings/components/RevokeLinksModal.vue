<!-- SPDX-License-Identifier: Apache-2.0 -->
<script setup lang="ts">
import { computed, ref, useId, useTemplateRef, watch } from "vue";
import { useI18n } from "vue-i18n";

import { errorMessage, refusedField } from "@/api/http";
import BaseModal from "@/components/BaseModal.vue";
import { useRecent } from "@/composables/useRecent";
import { useStaffLengths } from "@/composables/useStaffLengths";
import { revokeEveryLink, type Revoked } from "@/features/settings/api";
import { useAdminSessionStore } from "@/stores/adminSession";

// Revoke every link?, in the drawing's window: what stops, for how many customers (customers, those on the lists), and
// what does not, then why, which Activity keeps and the server asks for. What stops is every link that opens something
// without signing in, a receipt's and the sign-in links not yet used among them, which the first line says as the
// drawing's does not.
//
// Revoking asks for the password typed lately, as the server has it: the window says so, and for how long, before the
// password is asked for, once that time has passed (recent_until), and the revocation goes through useRecent, which
// asks for it when the server refuses for want of it. What the server refuses under why is said there until why is
// changed, and anything else above the field. Once revoked, the window closes, and only then says so (revoked).
const open = defineModel<boolean>("open", { required: true });
defineProps<{ customers: number }>();
const emit = defineEmits<{ revoked: [revoked: Revoked] }>();
const { t } = useI18n();
const session = useAdminSessionStore();
const withRecent = useRecent();
const { recentFor } = useStaffLengths();
const ids = { why: useId(), help: useId() };
const field = useTemplateRef<HTMLInputElement>("field");

const reason = ref("");
const busy = ref(false);
const refusal = ref<{ field: string; message: string; seen: string } | null>(null);
// Whether the password will be asked for first, as the window opened.
const asks = ref(false);
let done: Revoked | null = null;

const standing = computed(() => {
  const r = refusal.value;
  return r && (r.field !== "reason" || reason.value === r.seen) ? r : null;
});
const whyError = computed(() => (standing.value?.field === "reason" ? standing.value.message : ""));
const formError = computed(() => (standing.value && standing.value.field !== "reason" ? standing.value.message : ""));

// Each time it opens, the window starts empty.
watch(open, (now) => {
  if (now) {
    reason.value = "";
    refusal.value = null;
    done = null;
    const until = session.me?.recent_until;
    asks.value = !until || new Date(until).getTime() <= Date.now();
  }
});

async function submit(): Promise<void> {
  if (busy.value) {
    return;
  }
  busy.value = true;
  refusal.value = null;
  try {
    done = await withRecent(() => revokeEveryLink(reason.value));
    if (open.value) {
      open.value = false;
    } else {
      // Closed while the links were being revoked: they were all the same, and the page says so now.
      closed();
    }
  } catch (e) {
    refusal.value = { field: refusedField(e), message: errorMessage(e), seen: reason.value };
  } finally {
    busy.value = false;
  }
}

function closed(): void {
  if (done) {
    emit("revoked", done);
    done = null;
  }
}
</script>

<template>
  <BaseModal
    v-model:open="open"
    :title="t('portalSettings.revoking.title')"
    @submit="submit"
    @shown="field?.focus()"
    @closed="closed"
  >
    <div v-if="formError" class="alert alert-danger" role="alert">{{ formError }}</div>
    <p>{{ t("portalSettings.revoking.body", { n: customers }, customers) }}</p>
    <ul class="ps-3">
      <li>{{ t("portalSettings.revoking.fresh") }}</li>
      <li>{{ t("portalSettings.revoking.signedIn") }}</li>
      <li>{{ t("portalSettings.revoking.after") }}</li>
    </ul>
    <div v-if="asks" class="alert alert-info d-flex gap-2 align-items-start mb-3" role="note">
      <i class="bi bi-info-circle-fill flex-none mt-1" aria-hidden="true"></i>
      <div class="flex-grow-1 min-w-0">{{ t("portalSettings.revoking.password", { length: recentFor }) }}</div>
    </div>
    <div class="mb-0">
      <label class="form-label" :for="ids.why">{{ t("portalSettings.revoking.why") }}</label>
      <input
        :id="ids.why"
        ref="field"
        v-model="reason"
        class="form-control"
        :class="{ 'is-invalid': whyError }"
        maxlength="500"
        :placeholder="t('portalSettings.revoking.whyPlaceholder')"
        :aria-describedby="ids.help"
      />
      <div v-if="whyError" class="invalid-feedback">{{ whyError }}</div>
      <div :id="ids.help" class="form-text">{{ t("portalSettings.revoking.kept") }}</div>
    </div>
    <template #footer>
      <button type="button" class="btn btn-outline-secondary" data-bs-dismiss="modal">{{ t("modal.cancel") }}</button>
      <button type="submit" class="btn btn-danger" :disabled="busy">{{ t("portalSettings.revoke") }}</button>
    </template>
  </BaseModal>
</template>
