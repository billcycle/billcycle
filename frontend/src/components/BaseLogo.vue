<!-- SPDX-License-Identifier: Apache-2.0 -->
<script setup lang="ts">
import { computed } from "vue";

import icon from "../../brand/billcycle-icon.svg?raw";
import oneLineSmall from "../../brand/billcycle-one-line-small.svg?raw";
import oneLine from "../../brand/billcycle-one-line.svg?raw";
import poweredBy from "../../brand/billcycle-powered-by.svg?raw";

// The logo, in the forms the drawings use: the one-line logo (the app icon's tile with the mark, then the name) on the
// bare pages, its small cut in admin's rail, where it is drawn at 26px and the kit draws the mark heavier to stay clear,
// the icon alone in admin's bar on a phone, and Powered by BillCycle at the foot of what carries a business's own logo.
// Each is the brand kit's themed file, put into the page as it is, so that it is coloured by the palette's custom
// properties (styles/_brand.scss), which differ in each colour mode. Each drawing names itself ("BillCycle"), as an
// image, so the name is read once. Given class "lg", the one-line logo is drawn at the size the bare pages draw it.
//
// The lint rule against v-html is for what a person typed or a server sent. These are files of this build, so it is off
// here, for the whole template rather than its one line: a comment in the template would make the component two nodes
// in development, and the class it is given would not reach its element.
/* eslint-disable vue/no-v-html */
const props = withDefaults(defineProps<{ variant?: "one-line" | "small" | "icon" | "powered-by" }>(), {
  variant: "one-line",
});
const svg = computed(
  () => ({ "one-line": oneLine, small: oneLineSmall, icon, "powered-by": poweredBy })[props.variant],
);
</script>

<template>
  <span class="bc-logo" :class="{ icon: variant === 'icon' }" v-html="svg"></span>
</template>
