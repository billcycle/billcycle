<!-- SPDX-License-Identifier: Apache-2.0 -->
<script setup lang="ts">
import { computed, onMounted, ref, watch } from "vue";
import { useI18n } from "vue-i18n";

import BaseChip from "@/components/BaseChip.vue";
import StaffAvatar from "@/components/StaffAvatar.vue";
import { useAction } from "@/composables/useAction";
import { useLateEmit } from "@/composables/useLateEmit";
import { useLoad } from "@/composables/useLoad";
import { addNote, getNotes, pinNote, type Note } from "@/features/customers/api";
import { dayAndTime } from "@/utils/dates";
import { startSentence } from "@/utils/words";

// The notes staff keep about a customer, which the customer never sees: the pinned first, then the newest. Whoever may
// change customers (canEdit) writes a note in the box at the top, and pins one to the top or lets it go, which the
// drawing marks only by its chip. Each change is on the customer's activity, which the page is told of (changed). Add
// note can always be pressed, as drawn: a note with nothing in it is the server's to refuse, under the box.
const props = defineProps<{ slug: string; canEdit: boolean }>();
const emit = defineEmits<{ changed: [] }>();
const tell = useLateEmit(emit);
const { t } = useI18n();

const list = useLoad(() => getNotes(props.slug));
const notes = computed<Note[]>(() => list.data.value?.items ?? []);
onMounted(() => void list.load());
watch(
  () => props.slug,
  () => void list.load(),
);

const body = ref("");
const adding = useAction(async () => {
  await addNote(props.slug, body.value);
  body.value = "";
  await list.load();
  tell("changed");
});

const pinning = useAction(async (n: Note) => {
  await pinNote(props.slug, n.id, !n.pinned);
  await list.load();
  tell("changed");
});
</script>

<template>
  <div class="card">
    <div class="card-header">
      <div class="min-w-0">
        <h2>{{ t("customers.notes") }}</h2>
        <p class="bc-sub">{{ t("customers.notesSub") }}</p>
      </div>
    </div>
    <div class="card-body">
      <form v-if="canEdit" novalidate @submit.prevent="adding.run()">
        <textarea
          v-model="body"
          class="form-control"
          :class="{ 'is-invalid': adding.error.value }"
          rows="2"
          :placeholder="t('customers.notePlaceholder')"
          :aria-label="t('customers.newNote')"
        ></textarea>
        <div v-if="adding.error.value" class="invalid-feedback">{{ adding.error.value }}</div>
        <div class="d-flex justify-content-end mt-2">
          <button type="submit" class="btn btn-sm btn-primary" :disabled="adding.busy.value">
            {{ t("customers.addNote") }}
          </button>
        </div>
      </form>
      <div v-if="list.error.value" class="alert alert-danger mt-3 mb-0" role="alert">{{ list.error.value }}</div>
      <div v-if="pinning.error.value" class="alert alert-danger mt-3 mb-0" role="alert">{{ pinning.error.value }}</div>
      <ul v-if="notes.length > 0" class="list-group list-group-flush" :class="{ 'border-top mt-3': canEdit }">
        <li v-for="n in notes" :key="n.id" class="list-group-item px-0 py-3">
          <div class="d-flex flex-wrap align-items-center gap-2 mb-1">
            <StaffAvatar :name="n.author_name" />
            <b class="small">{{ n.author_name }}</b>
            <span class="small text-body-secondary">{{ startSentence(dayAndTime(n.created_at)) }}</span>
            <span v-if="n.pinned || canEdit" class="ms-auto d-inline-flex align-items-center gap-2">
              <BaseChip v-if="n.pinned" icon="pin-angle">{{ t("customers.pinned") }}</BaseChip>
              <button
                v-if="canEdit"
                type="button"
                class="btn btn-link btn-sm p-0 small text-body-secondary"
                :title="n.pinned ? t('customers.unpinAbout') : t('customers.pinAbout')"
                :disabled="pinning.busy.value"
                @click="pinning.run(n)"
              >
                {{ n.pinned ? t("customers.unpin") : t("customers.pin") }}
              </button>
            </span>
          </div>
          <p class="mb-0 small bc-note">{{ n.body }}</p>
        </li>
      </ul>
      <p v-else-if="list.data.value" class="small text-body-secondary mb-0" :class="{ 'mt-3': canEdit }">
        {{ t("customers.noNotes") }}
      </p>
    </div>
  </div>
</template>
