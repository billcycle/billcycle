<!-- SPDX-License-Identifier: Apache-2.0 -->
<script setup lang="ts">
import Modal from "bootstrap/js/dist/modal";
import { onBeforeUnmount, onMounted, useId, useTemplateRef, watch } from "vue";
import { useI18n } from "vue-i18n";

// A window over the page: Bootstrap's modal, opened and closed through open (v-model:open). Its content is a form, so
// that Enter in a field sends it (submit), and its buttons go in the footer slot. Closed by its own close button,
// Escape or a click beside it, it says so through open, and emits closed once it has gone, for whatever waits on it.
// shown is emitted once it is open, for a field to take the focus.
const open = defineModel<boolean>("open", { required: true });
withDefaults(defineProps<{ title: string; size?: "" | "sm" | "lg" }>(), { size: "" });
const emit = defineEmits<{ submit: []; shown: []; closed: [] }>();
const { t } = useI18n();

const el = useTemplateRef<HTMLElement>("el");
const titleId = useId();
let modal: Modal | null = null;

function shown(): void {
  emit("shown");
}
function hidden(): void {
  open.value = false;
  emit("closed");
}

onMounted(() => {
  const node = el.value!;
  modal = new Modal(node);
  node.addEventListener("shown.bs.modal", shown);
  node.addEventListener("hidden.bs.modal", hidden);
  if (open.value) {
    modal.show();
  }
});

watch(open, (value) => (value ? modal?.show() : modal?.hide()));

// A page left while its window is open takes the window with it. Bootstrap tidies up after a window it closes, not one
// taken away, so what it put on the page for an open one goes here: the backdrop, and the hold on the page's scrolling.
onBeforeUnmount(() => {
  const node = el.value;
  node?.removeEventListener("shown.bs.modal", shown);
  node?.removeEventListener("hidden.bs.modal", hidden);
  modal?.dispose();
  modal = null;
  if (node?.classList.contains("show")) {
    document.querySelectorAll(".modal-backdrop").forEach((backdrop) => backdrop.remove());
    document.body.classList.remove("modal-open");
    document.body.style.removeProperty("overflow");
    document.body.style.removeProperty("padding-right");
  }
});
</script>

<template>
  <Teleport to="body">
    <div ref="el" class="modal fade" tabindex="-1" :aria-labelledby="titleId" aria-hidden="true">
      <div class="modal-dialog" :class="size ? `modal-${size}` : ''">
        <form class="modal-content" novalidate @submit.prevent="emit('submit')">
          <div class="modal-header">
            <h2 :id="titleId" class="modal-title fs-5">{{ title }}</h2>
            <button type="button" class="btn-close" data-bs-dismiss="modal" :aria-label="t('modal.close')"></button>
          </div>
          <div class="modal-body"><slot /></div>
          <div v-if="$slots.footer" class="modal-footer"><slot name="footer" /></div>
        </form>
      </div>
    </div>
  </Teleport>
</template>
