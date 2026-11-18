<!-- SPDX-License-Identifier: Apache-2.0 -->
<script setup lang="ts">
import { inject, provide, ref, unref, watch } from "vue";
import { RouterView, useRoute, useRouter, viewDepthKey, type RouteLocation } from "vue-router";

import { BECOMING } from "@/composables/usePageRouter";

// The page at the address, as App.vue shows it and as the frames round admin's and the portal's pages do. A page is of
// what its address names, such as an invoice, and is made anew once the address names another: after a search, the
// browser's Back, or a link from one to the next. What a page holds goes with the one it was of, as none of it is about
// the next: what was read and what could not be, what was typed, what came of an action, a window left open, and the
// answers still to come.
//
// What an address names is its path as far as the last of its parameters. A customer's tabs, each at an address under
// the customer's own, are one page, and so is a page whatever follows the "?" or the "#" of its address. A page with
// its list or its tabs beside what is open stays as its address goes from one to the next, and reads each one itself:
// its route says so (meta.stays). A page that has kept something new takes the address of what it kept, and is still
// the page of it (become, in usePageRouter).
//
// of is what else the page is of: in the portal, the customer whose account is open, which somebody who signs in for
// several changes without the address changing.
const props = withDefaults(defineProps<{ of?: string }>(), { of: "" });

const route = useRoute();
const router = useRouter();
// Which of the routes the address matched is this view's to draw: the first is App.vue's, and the one within it is the
// frame's. A frame's own path names nothing, so it stays as it is round one page after another.
const depth = unref(inject(viewDepthKey, 0));

function named(to: Pick<RouteLocation, "matched" | "path">): string {
  const page = to.matched[depth];
  const parts = page && !page.meta.stays ? page.path.split("/") : [];
  const last = parts.map((part) => part.startsWith(":")).lastIndexOf(true);
  return [props.of, ...to.path.split("/").slice(0, last + 1)].join("/");
}

const visit = ref(0);
let becoming: string | null = null;
// Counted as the address changes, before anything is drawn for it, so that a page is never drawn at another's address.
watch(
  () => named(route),
  (now) => {
    if (now !== becoming) {
      visit.value++;
    }
  },
  { flush: "sync" },
);
provide(BECOMING, async (to) => {
  becoming = named(router.resolve(to));
  try {
    await router.replace(to);
  } finally {
    becoming = null;
  }
});
</script>

<template>
  <RouterView v-slot="{ Component }">
    <component :is="Component" :key="visit" />
  </RouterView>
</template>
