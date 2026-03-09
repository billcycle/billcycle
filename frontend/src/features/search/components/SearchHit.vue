<!-- SPDX-License-Identifier: Apache-2.0 -->
<script setup lang="ts">
import { RouterLink, type RouteLocationRaw } from "vue-router";

// One result in the search box, as the drawing draws one: its tile (lead), a line in bold with one under it (sub), and
// what sits at its right (side: an amount owed, a badge, a key). It is an option of the box's list: the field keeps
// the keyboard and says which option is chosen (on), so an option never takes the focus, not even from a click.
//
// One that leads to a page (to) is a link to it, which a click follows, or opens in a tab of its own with a key held;
// a plain click says so (followed), for the box to close even when the page is the one already open. One that does
// something instead (acts) says when it is clicked (act). One that does neither, such as a draft to a role that may not
// write one, is there to be seen.
const props = defineProps<{ id: string; on: boolean; to?: RouteLocationRaw | null; acts?: boolean }>();
const emit = defineEmits<{ followed: []; act: [] }>();

function clicked(event: MouseEvent): void {
  if (props.to) {
    if (event.button === 0 && !event.metaKey && !event.ctrlKey && !event.shiftKey && !event.altKey) {
      emit("followed");
    }
  } else if (props.acts) {
    emit("act");
  }
}
</script>

<template>
  <component
    :is="to ? RouterLink : 'div'"
    :id="id"
    :to="to ?? undefined"
    role="option"
    :aria-selected="on"
    :aria-disabled="to || acts ? undefined : 'true'"
    tabindex="-1"
    class="item"
    :class="{ on, 'text-body text-decoration-none': to, 'bc-acts': acts }"
    @mousedown.prevent
    @click="clicked"
  >
    <slot name="lead" />
    <span class="grow">
      <span class="d-block fw-semibold text-truncate"><slot /></span>
      <span v-if="$slots.sub" class="d-block small text-body-secondary text-truncate"><slot name="sub" /></span>
    </span>
    <span v-if="$slots.side" class="flex-none"><slot name="side" /></span>
  </component>
</template>
