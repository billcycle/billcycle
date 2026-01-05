<!-- SPDX-License-Identifier: Apache-2.0 -->
<script setup lang="ts">
import logo from "../../brand/billcycle-one-line.svg?raw";

// The one-line logo: the app icon's tile with the mark, then the name. It is the brand kit's themed file, put into the
// page as it is, so that it is coloured by the palette's custom properties (styles/_brand.scss), which differ in each
// colour mode. The drawing names itself ("BillCycle"), as an image, so the name is read once. Given class "lg", it is
// drawn at the size the bare pages draw it.
//
// The lint rule against v-html is for what a person typed or a server sent. This is a file of this build, so it is off
// here, for the whole template rather than its one line: a comment in the template would make the component two nodes
// in development, and the class it is given would not reach its element.
/* eslint-disable vue/no-v-html */
</script>

<template>
  <span class="bc-logo" v-html="logo"></span>
</template>
