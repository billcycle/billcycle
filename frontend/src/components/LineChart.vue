<!-- SPDX-License-Identifier: Apache-2.0 -->
<script setup lang="ts">
import { computed, onBeforeUnmount, onMounted, ref, useTemplateRef } from "vue";
import { useI18n } from "vue-i18n";

import { money, moneyShort } from "@/utils/money";

// An amount over time as a line, one point to a label, as the drawing draws monthly recurring at the end of each month:
// the line over a wash of the accent down to the baseline, against an axis from nothing that lands on round figures,
// with half a step of room over the top line; the last point ringed, with its amount beside it written short. A label
// with no amount (a month still to come) has no point, so the line stops at the last one there is, with the labels of
// the whole period under it. Each point names its label and its amount when it is pointed at.
//
// It is drawn at its real width, measured, and again whenever that changes, in the colours of the palette's classes
// (bc-chart), so that it follows the colour mode without being drawn again. Below 520px the axis is narrower, the
// labels are every other one, by their first letter, and the last amount is left to the ring, as the drawing has it.
// The chart is one picture to a screen reader, named by label.
const props = withDefaults(
  defineProps<{
    values: (number | null)[];
    labels: string[];
    currency: string;
    label: string;
    height?: number;
  }>(),
  { height: 220 },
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

// A line of nothing is drawn against an axis to a thousand, rather than to nothing.
const EMPTY_TOP = 100000;

const fixed = (n: number): string => n.toFixed(1);

const drawn = computed(() => {
  const W = width.value;
  if (W <= 0) {
    return null;
  }
  const H = props.height;
  const narrow = W < 520;
  const pad = { l: narrow ? 40 : 52, r: narrow ? 12 : 64, t: 14, b: 24 };
  const iw = W - pad.l - pad.r;
  const ih = H - pad.t - pad.b;
  const n = props.labels.length;
  const max = Math.max(0, ...props.values.map((v) => v ?? 0));
  const step = niceStep(max > 0 ? max : EMPTY_TOP);
  const top = Math.ceil((max > 0 ? max : EMPTY_TOP) / step) * step;
  const hi = top + step / 2;
  const x = (i: number): number => pad.l + (iw * i) / Math.max(1, n - 1);
  const y = (v: number): number => pad.t + ih - (Math.max(0, v) / hi) * ih;
  const base = fixed(pad.t + ih);

  const ticks: { v: number; y: string; words: string }[] = [];
  for (let v = 0; v <= top; v += step) {
    ticks.push({ v, y: fixed(y(v)), words: moneyShort(v, props.currency, locale.value) });
  }
  const points = props.labels.flatMap((at, i) => {
    const v = props.values[i];
    return v === null || v === undefined
      ? []
      : [
          {
            key: i,
            x: fixed(x(i)),
            y: fixed(y(v)),
            v,
            // The strip that names the point is as wide as a label's share of the axis, centred on it.
            strip: fixed(x(i) - iw / n / 2),
            words: t("charts.point", { at, amount: money(v, props.currency, locale.value) }),
          },
        ];
  });
  const labels = props.labels.map((at, i) => ({
    key: i,
    x: fixed(x(i)),
    words: !narrow || i % 2 === 0 ? (narrow ? at.slice(0, 1) : at) : "",
  }));
  const line = points.map((p) => `${p.x},${p.y}`).join("L");
  const last = points.at(-1);
  return {
    H,
    pad,
    ih,
    gridEnd: fixed(pad.l + iw),
    stripWidth: fixed(iw / Math.max(1, n)),
    ticks,
    labels,
    points,
    line: line ? `M${line}` : "",
    area: last ? `M${points[0]!.x},${base}L${line}L${last.x},${base}Z` : "",
    last: last ? { ...last, words: narrow ? "" : moneyShort(last.v, props.currency, locale.value) } : null,
  };
});
</script>

<template>
  <div ref="box" class="bc-chart" :style="{ height: `${height}px` }" role="img" :aria-label="label">
    <svg v-if="drawn" aria-hidden="true">
      <template v-for="tick in drawn.ticks" :key="tick.v">
        <line class="grid" :x1="drawn.pad.l" :x2="drawn.gridEnd" :y1="tick.y" :y2="tick.y" />
        <text class="tick" :x="drawn.pad.l - 6" :y="Number(tick.y) + 4" text-anchor="end">{{ tick.words }}</text>
      </template>
      <path v-if="drawn.area" class="area" :d="drawn.area" />
      <path v-if="drawn.line" class="l1" :d="drawn.line" />
      <template v-for="at in drawn.labels" :key="at.key">
        <text v-if="at.words" class="tick" :x="at.x" :y="drawn.H - 6" text-anchor="middle">{{ at.words }}</text>
      </template>
      <rect
        v-for="p in drawn.points"
        :key="p.key"
        :x="p.strip"
        :y="drawn.pad.t"
        :width="drawn.stripWidth"
        :height="drawn.ih"
        fill="transparent"
      >
        <title>{{ p.words }}</title>
      </rect>
      <template v-if="drawn.last">
        <circle class="dot" :cx="drawn.last.x" :cy="drawn.last.y" r="4" />
        <text v-if="drawn.last.words" class="lbl" :x="Number(drawn.last.x) + 8" :y="Number(drawn.last.y) + 4">
          {{ drawn.last.words }}
        </text>
      </template>
    </svg>
  </div>
</template>
