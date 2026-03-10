<!-- SPDX-License-Identifier: Apache-2.0 -->
<script setup lang="ts">
import { computed, onBeforeUnmount, onMounted, ref, useTemplateRef } from "vue";
import { useI18n } from "vue-i18n";

import { money, moneyShort } from "@/utils/money";

// Amounts as bars, one to a label, as the home page draws what each month billed: each bar rounded at its top and
// square on the baseline, at the drawing's width for its bars, against an axis that lands on round figures. Each bar
// names its label, what it measures and the amount when it is pointed at.
//
// It is drawn at its real width, measured, and again whenever that changes, in the colour of the palette's class
// (bc-chart .s2, the drawing's colour for what was billed), so that it follows the colour mode without being drawn
// again. Below 520px the axis is narrower and the labels are every other one, by their first letter, as the drawing
// has them. The chart is one picture to a screen reader, named by label.
const props = withDefaults(
  defineProps<{
    values: number[];
    labels: string[];
    name: string;
    currency: string;
    label: string;
    height?: number;
  }>(),
  { height: 230 },
);
const { t, locale } = useI18n();

const box = useTemplateRef<HTMLDivElement>("box");
const width = ref(0);
let watcher: ResizeObserver | null = null;
onMounted(() => {
  width.value = box.value!.getBoundingClientRect().width;
  watcher = new ResizeObserver((entries) => {
    width.value = entries[0]!.contentRect.width;
  });
  watcher.observe(box.value!);
});
onBeforeUnmount(() => watcher?.disconnect());

// niceStep is a step for an axis that lands on round figures: 1, 2 or 5 of a power of ten, about four to the range.
function niceStep(range: number): number {
  const raw = range / 4;
  const power = 10 ** Math.floor(Math.log10(raw));
  const f = raw / power;
  return (f <= 1 ? 1 : f <= 2 ? 2 : f <= 5 ? 5 : 10) * power;
}

// Bars with nothing in them are drawn against an axis to a thousand, rather than to nothing.
const EMPTY_TOP = 100000;
// The gap the drawing leaves between two bars of a label, which a bar on its own keeps beside it.
const GAP = 2;

const fixed = (n: number): string => n.toFixed(1);

const drawn = computed(() => {
  const W = width.value;
  if (W <= 0) {
    return null;
  }
  const H = props.height;
  const narrow = W < 520;
  const pad = { l: narrow ? 36 : 48, r: 8, t: 10, b: 24 };
  const iw = W - pad.l - pad.r;
  const ih = H - pad.t - pad.b;
  const max = Math.max(0, ...props.values);
  const step = niceStep(max > 0 ? max : EMPTY_TOP);
  const top = Math.ceil((max > 0 ? max : EMPTY_TOP) / step) * step;
  const y = (v: number): number => pad.t + ih - (Math.max(0, v) / top) * ih;
  const base = pad.t + ih;
  const band = iw / Math.max(1, props.values.length);
  // As wide as each of the drawing's two bars to a label, at most 18px.
  const bw = Math.max(2, Math.min(18, (band - 8) / 2 - GAP / 2));

  const ticks: { v: number; y: string; words: string }[] = [];
  for (let v = 0; v <= top; v += step) {
    ticks.push({ v, y: fixed(y(v)), words: moneyShort(v, props.currency, locale.value) });
  }
  const bars = props.values.map((v, i) => {
    const cx = pad.l + band * i + band / 2;
    const x = cx - bw / 2;
    const yt = y(v);
    // Rounded at the top only, square on the baseline; a bar of nothing is not drawn.
    const r = Math.min(4, bw / 2, base - yt);
    const at = props.labels[i] ?? "";
    return {
      key: i,
      d:
        v > 0
          ? `M${fixed(x)} ${fixed(base)}V${fixed(yt + r)}Q${fixed(x)} ${fixed(yt)} ${fixed(x + r)} ${fixed(yt)}` +
            `H${fixed(x + bw - r)}Q${fixed(x + bw)} ${fixed(yt)} ${fixed(x + bw)} ${fixed(yt + r)}V${fixed(base)}Z`
          : "",
      words: t("charts.bar", { at, name: props.name, amount: money(v, props.currency, locale.value) }),
      cx: fixed(cx),
      label: !narrow || i % 2 === 0 ? (narrow ? at.slice(0, 1) : at) : "",
    };
  });
  return { H, pad, gridEnd: W - pad.r, ticks, bars };
});
</script>

<template>
  <div ref="box" class="bc-chart" :style="{ height: `${height}px` }" role="img" :aria-label="label">
    <svg v-if="drawn" aria-hidden="true">
      <template v-for="tick in drawn.ticks" :key="tick.v">
        <line class="grid" :x1="drawn.pad.l" :x2="drawn.gridEnd" :y1="tick.y" :y2="tick.y" />
        <text class="tick" :x="drawn.pad.l - 6" :y="Number(tick.y) + 4" text-anchor="end">{{ tick.words }}</text>
      </template>
      <template v-for="bar in drawn.bars" :key="bar.key">
        <path v-if="bar.d" class="s2" :d="bar.d">
          <title>{{ bar.words }}</title>
        </path>
        <text v-if="bar.label" class="tick" :x="bar.cx" :y="drawn.H - 6" text-anchor="middle">{{ bar.label }}</text>
      </template>
    </svg>
  </div>
</template>
