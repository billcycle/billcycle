<!-- SPDX-License-Identifier: Apache-2.0 -->
<script setup lang="ts">
import Offcanvas from "bootstrap/js/dist/offcanvas";
import { onBeforeUnmount, onMounted, useId, useTemplateRef, watch } from "vue";
import { useI18n } from "vue-i18n";

import { letGo } from "@/utils/panels";

// A record opened beside its list, such as an email's delivery: Bootstrap's offcanvas, from the right, opened and closed
// through open (v-model:open). Closed by its own close button, Escape or a click beside it, it says so through open,
// and emits closed once it has gone. Its title is the title slot's, where a status can stand beside the words.
const open = defineModel<boolean>("open", { required: true });
const emit = defineEmits<{ closed: [] }>();
const { t } = useI18n();

const el = useTemplateRef<HTMLElement>("el");
const titleId = useId();
let panel: Offcanvas | null = null;

function hidden(): void {
  open.value = false;
  emit("closed");
}

onMounted(() => {
  const node = el.value!;
  panel = new Offcanvas(node);
  node.addEventListener("hidden.bs.offcanvas", hidden);
  if (open.value) {
    panel.show();
  }
});

watch(open, (value) => (value ? panel?.show() : panel?.hide()));

// A page left while its panel is open takes the panel with it.
onBeforeUnmount(() => {
  const node = el.value;
  const gone = panel;
  panel = null;
  if (!node || !gone) {
    return;
  }
  node.removeEventListener("hidden.bs.offcanvas", hidden);
  letGo(node, gone);
});
</script>

<template>
  <Teleport to="body">
    <div ref="el" class="offcanvas offcanvas-end bc-panel" tabindex="-1" :aria-labelledby="titleId">
      <div class="offcanvas-header border-bottom gap-2">
        <h2 :id="titleId" class="offcanvas-title fs-5 d-flex flex-wrap align-items-center gap-2 min-w-0">
          <slot name="title" />
        </h2>
        <button type="button" class="btn-close" data-bs-dismiss="offcanvas" :aria-label="t('modal.close')"></button>
      </div>
      <div class="offcanvas-body"><slot /></div>
    </div>
  </Teleport>
</template>
