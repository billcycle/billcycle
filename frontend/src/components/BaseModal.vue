<!-- SPDX-License-Identifier: Apache-2.0 -->
<script setup lang="ts">
import Modal from "bootstrap/js/dist/modal";
import { onBeforeUnmount, onMounted, useId, useTemplateRef, watch } from "vue";
import { useI18n } from "vue-i18n";

// A window over the page: Bootstrap's modal, opened and closed through open (v-model:open). Its content is a form, so
// that Enter in a field sends it (submit), and its buttons go in the footer slot. Closed by its own close button,
// Escape or a click beside it, it says so through open, and emits closed once it has gone, for whatever waits on it.
// shown is emitted once it is open, for a field to take the focus, unless somebody has put it in one by then.
const open = defineModel<boolean>("open", { required: true });
withDefaults(defineProps<{ title: string; size?: "" | "sm" | "lg" }>(), { size: "" });
const emit = defineEmits<{ submit: []; shown: []; closed: [] }>();
const { t } = useI18n();

const el = useTemplateRef<HTMLElement>("el");
const titleId = useId();
let modal: Modal | null = null;
// Whether Bootstrap is opening or closing the window, which it finishes on the window's element once the transition is
// over (shown, hidden). It is asked nothing more until then. Asked to close a window it is still opening, it does
// nothing, and the window would stay open while open says it is closed. Asked to open one it is closing, it opens it
// as soon as the window is out of sight, while the backdrop is still going: the closing's end then takes the opening
// window's backdrop with it, and says the window has gone after it has opened again. So what open says is followed
// once each opening or closing is over (follow).
let moving = false;
// Whether the window closing was closed by Bootstrap itself, by its close button, Escape or a click beside it, rather
// than through open, which is told once the window has gone.
let dismissed = false;

// follow opens or closes the window as open says, unless Bootstrap is opening or closing it: the end of that follows
// open in turn.
function follow(): void {
  if (!modal || moving) {
    return;
  }
  if (open.value) {
    modal.show();
  } else {
    modal.hide();
  }
}

// A window takes a moment to open, and somebody quick has put the focus in one of its fields by then. Bootstrap gives
// it to the window itself as it finishes opening, and what they type next would go nowhere, so the field has it back.
const within = (node: Element | null): boolean => node !== el.value && el.value!.contains(node);
function keepFocus(event: FocusEvent): void {
  const field = event.relatedTarget;
  if (moving && event.target === el.value && field instanceof HTMLElement && within(field)) {
    field.focus();
  }
}

function opens(): void {
  moving = true;
}
function closes(): void {
  moving = true;
  dismissed = open.value;
}
function shown(): void {
  moving = false;
  if (!within(document.activeElement)) {
    emit("shown");
  }
  follow();
}
// hidden says the window has gone, through open when Bootstrap closed it itself. open is not read again once it is
// told: a page's v-model gives it the page's word only as the page next draws. A window opened again while it closed
// opens now, and has not gone for whatever waits on closed.
function hidden(): void {
  moving = false;
  if (dismissed) {
    dismissed = false;
    open.value = false;
  } else if (open.value) {
    follow();
    return;
  }
  emit("closed");
}

onMounted(() => {
  const node = el.value!;
  modal = new Modal(node);
  node.addEventListener("show.bs.modal", opens);
  node.addEventListener("shown.bs.modal", shown);
  node.addEventListener("hide.bs.modal", closes);
  node.addEventListener("hidden.bs.modal", hidden);
  follow();
});

watch(open, follow);

// release takes away what Bootstrap put on the page for an open window: the backdrop, and the hold on the page's
// scrolling.
function release(): void {
  document.querySelectorAll(".modal-backdrop").forEach((backdrop) => backdrop.remove());
  document.body.classList.remove("modal-open");
  document.body.style.removeProperty("overflow");
  document.body.style.removeProperty("padding-right");
}

// A page left while its window is open takes the window with it. Bootstrap tidies up after a window it closes, not one
// taken away, so what it put on the page for an open one goes (release). A window taken away while Bootstrap is still
// opening or closing it is let go once Bootstrap has finished, which it does on the window's element: let go before
// then, it would have no element to finish on. As it is asked one thing at a time (follow), the first end it comes to
// is the last. One closing tidies up after itself as it finishes; one opening is put back on the page to be opened,
// and once it is, is taken away again with what Bootstrap put there for it.
onBeforeUnmount(() => {
  const node = el.value;
  const m = modal;
  modal = null;
  if (!node || !m) {
    return;
  }
  node.removeEventListener("show.bs.modal", opens);
  node.removeEventListener("shown.bs.modal", shown);
  node.removeEventListener("hide.bs.modal", closes);
  node.removeEventListener("hidden.bs.modal", hidden);
  if (moving) {
    node.addEventListener("hidden.bs.modal", () => m.dispose(), { once: true });
    node.addEventListener(
      "shown.bs.modal",
      () => {
        m.dispose();
        node.remove();
        release();
      },
      { once: true },
    );
    return;
  }
  m.dispose();
  if (node.classList.contains("show")) {
    release();
  }
});
</script>

<template>
  <Teleport to="body">
    <div ref="el" class="modal fade" tabindex="-1" :aria-labelledby="titleId" aria-hidden="true" @focusin="keepFocus">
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
