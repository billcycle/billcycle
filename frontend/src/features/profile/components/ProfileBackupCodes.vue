<!-- SPDX-License-Identifier: Apache-2.0 -->
<script setup lang="ts">
import { ref, watch } from "vue";
import { useI18n } from "vue-i18n";

import BaseModal from "@/components/BaseModal.vue";
import { usePageToasts } from "@/composables/usePageToasts";
import { useRecent } from "@/composables/useRecent";
import { useWhyNot } from "@/composables/useWhyNot";
import BackupCodes from "@/features/two-step/components/BackupCodes.vue";
import { newBackupCodes } from "@/features/two-step/api";
import { useAdminSessionStore, type Staff } from "@/stores/adminSession";

// New backup codes, in a window: first what making them does, as the old ones stop working the moment the new ones are
// made, then the ten new ones, shown this once, to download, print or copy. Making them asks for the password typed
// lately, as the server does (useRecent); the profile's card then counts ten left. Closed before they are made, it comes
// back with them, as they are made all the same; and somebody who has left the page is told that they were not shown.
const open = defineModel<boolean>("open", { required: true });
const props = defineProps<{ me: Staff }>();
const session = useAdminSessionStore();
const toasts = usePageToasts();
const whyNot = useWhyNot(open);
const { withRecent } = useRecent();
const { t } = useI18n();

const codes = ref<string[]>([]);
const busy = ref(false);
const error = ref("");

// Each time it opens, the window starts again from what making them does, but as it comes back with the codes.
let back = false;
watch(open, (now) => {
  if (now && !back) {
    codes.value = [];
    error.value = "";
  }
  back = false;
});

async function make(): Promise<void> {
  if (busy.value) {
    return;
  }
  if (codes.value.length) {
    open.value = false;
    return;
  }
  busy.value = true;
  error.value = "";
  try {
    const made = await withRecent(newBackupCodes);
    session.changed({ two_step: { ...props.me.two_step, backup_codes_left: made.length } });
    if (toasts.gone()) {
      toasts.error(t("profile.twoStep.unseen"), t("profile.twoStep.unseenMore"));
      return;
    }
    codes.value = made;
    back = !open.value;
    open.value = true;
  } catch (e) {
    error.value = whyNot(e);
  } finally {
    busy.value = false;
  }
}
</script>

<template>
  <BaseModal v-model:open="open" :title="t('profile.twoStep.newCodes')" @submit="make">
    <div v-if="error" class="alert alert-danger" role="alert">{{ error }}</div>
    <template v-if="codes.length">
      <p class="text-body-secondary">{{ t("profile.twoStep.madeLead") }}</p>
      <BackupCodes :codes="codes" :username="me.username" />
    </template>
    <p v-else class="mb-0">{{ t("profile.twoStep.newCodesLead") }}</p>
    <template #footer>
      <button v-if="!codes.length" type="button" class="btn btn-outline-secondary" data-bs-dismiss="modal">
        {{ t("modal.cancel") }}
      </button>
      <button type="submit" class="btn btn-primary" :disabled="busy">
        {{ codes.length ? t("profile.twoStep.done") : t("profile.twoStep.make") }}
      </button>
    </template>
  </BaseModal>
</template>
