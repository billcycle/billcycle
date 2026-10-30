<!-- SPDX-License-Identifier: Apache-2.0 -->
<script setup lang="ts">
import { computed, ref, watch } from "vue";
import { useI18n } from "vue-i18n";

import { isRefusal } from "@/api/http";
import BaseModal from "@/components/BaseModal.vue";
import { useAction } from "@/composables/useAction";
import { inviteAll, type Listing } from "@/features/customers/api";

// Inviting every customer on the list to the portal at once, which the list offers with its Portal filter at Never
// signed in: asked first in a window, as it emails each one's billing contact, saying how many, the count the list
// showed as it opened. The server invites them only while the list holds as many, as so many emails are what was agreed
// to. When it holds another number, nobody is invited and the window says how many it holds now: the list is read again
// behind it (changed), and Send waits for the window to be opened again from the list as it then stands. Once they are
// invited, the window closes, and only then hands how many to the page (done), which says so.
const open = defineModel<boolean>("open", { required: true });
const props = defineProps<{ listing: Listing; count: number }>();
const emit = defineEmits<{ done: [invited: number]; changed: [] }>();
const { t, locale } = useI18n();

// How many the list showed as the window opened, which it asks to invite, whatever the list behind it reads meanwhile.
const n = ref(props.count);
const shown = computed(() => n.value.toLocaleString(locale.value));
const changed = ref(false);
let invited = 0;
const sending = useAction(async () => {
  try {
    invited = (await inviteAll(props.listing, n.value)).invited;
  } catch (e) {
    if (isRefusal(e, "conflict")) {
      changed.value = true;
      emit("changed");
    }
    throw e;
  }
  if (open.value) {
    open.value = false;
  } else {
    // Closed while they were being invited: they were all the same, and the page says so now, or it would go on offering
    // to invite them.
    closed();
  }
});

// Each time it opens, it starts afresh, from the list as it stands.
watch(open, (now) => {
  if (now) {
    n.value = props.count;
    changed.value = false;
    sending.error.value = "";
    invited = 0;
  }
});

function closed(): void {
  if (invited > 0) {
    emit("done", invited);
    invited = 0;
  }
}
</script>

<template>
  <BaseModal
    v-model:open="open"
    :title="t('customers.inviteAll.title', { n: shown }, n)"
    @submit="sending.run()"
    @closed="closed"
  >
    <p class="mb-0">{{ t("customers.inviteAll.body", { n: shown }, n) }}</p>
    <div v-if="sending.error.value" class="alert alert-danger mt-3 mb-0" role="alert">{{ sending.error.value }}</div>
    <template #footer>
      <button type="button" class="btn btn-outline-secondary" data-bs-dismiss="modal">
        {{ t("customers.inviteAll.cancel") }}
      </button>
      <button type="submit" class="btn btn-primary" :disabled="sending.busy.value || changed">
        {{ t("customers.inviteAll.send", { n: shown }, n) }}
      </button>
    </template>
  </BaseModal>
</template>
