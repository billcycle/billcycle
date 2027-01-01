<!-- SPDX-License-Identifier: Apache-2.0 -->
<script setup lang="ts">
import { computed, onBeforeUnmount, onMounted, ref, useTemplateRef } from "vue";
import { useI18n } from "vue-i18n";

import type { BalanceHistory } from "@/stores/portalAccount";
import { calendarDay, daysApart } from "@/utils/dates";
import { money, moneyShort } from "@/utils/money";

// A balance over a year, drawn as the mark draws it: a square wave that steps up when an invoice is sent and down when
// it is paid, and holds until the next move. It starts at the balance the year began with, and the latest rise, with
// what follows it, is drawn in signal blue, as the mark draws its latest pulse. Each move has a strip over it that names
// the day and the balance when it is pointed at.
//
// It is drawn at its real width, measured, and again whenever that changes, in the colours of the palette's classes
// (bc-chart), so that it follows the colour mode without being drawn again. Below 520px the months are every third.
// Bare, as the account card draws it small, it has no axes. The chart is one picture to a screen reader, named by
// label; the overview says in words what it shows.
const props = withDefaults(
  defineProps<{ history: BalanceHistory; currency: string; label: string; height?: number; bare?: boolean }>(),
  { height: 120, bare: false },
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

// niceStep is a step for an axis that lands on round figures: 1, 2 or 5 of a power of ten, about n to the range.
function niceStep(range: number, n: number): number {
  const raw = range / n;
  const power = 10 ** Math.floor(Math.log10(raw));
  const f = raw / power;
  return (f <= 1 ? 1 : f <= 2 ? 2 : f <= 5 ? 5 : 10) * power;
}

// monthStart is the first day of the month n months after day's, as the server writes a day.
function monthStart(day: string, n: number): string {
  const [year, month] = day.split("-").map(Number);
  return new Date(Date.UTC(year!, month! - 1 + n, 1)).toISOString().slice(0, 10);
}

// A year with nothing in it is drawn against an axis to a thousand, rather than to nothing.
const EMPTY_TOP = 100000;

const fixed = (n: number): string => n.toFixed(1);

const drawn = computed(() => {
  const W = width.value;
  if (W <= 0) {
    return null;
  }
  const H = props.height;
  const narrow = W < 520;
  const pad = props.bare ? { l: 2, r: 2, t: 10, b: 2 } : { l: narrow ? 40 : 52, r: 10, t: 10, b: 24 };
  const iw = W - pad.l - pad.r;
  const ih = H - pad.t - pad.b;
  const { from, to, opening, steps } = props.history;
  const span = daysApart(from, to);
  const x = (day: string): number => pad.l + (iw * Math.max(0, daysApart(from, day))) / span;
  const max = Math.max(opening, ...steps.map((s) => s.balance));
  const step = niceStep(max > 0 ? max : EMPTY_TOP, 3);
  const top = Math.ceil((max > 0 ? max : EMPTY_TOP) / step) * step;
  const y = (v: number): number => pad.t + ih - (Math.max(0, v) / top) * ih;

  const ticks: { v: number; y: string; words: string }[] = [];
  const months: { day: string; x: string; words: string }[] = [];
  if (!props.bare) {
    for (let v = 0; v <= top; v += step) {
      ticks.push({ v, y: fixed(y(v)), words: moneyShort(v, props.currency, locale.value) });
    }
    const name = new Intl.DateTimeFormat(locale.value, { month: "short", timeZone: "UTC" });
    for (let k = 0; k <= 12; k += narrow ? 3 : 1) {
      const day = monthStart(from, k + 1);
      if (day > to) {
        break;
      }
      months.push({ day, x: fixed(x(day)), words: name.format(new Date(`${day}T00:00:00Z`)) });
    }
  }

  // The balance holds until the next move: a step after each, like the mark's wave.
  const end = fixed(pad.l + iw);
  let line = `M${pad.l},${fixed(y(opening))}`;
  let lastRise = -1;
  steps.forEach((s, i) => {
    line += `H${fixed(x(s.on))}V${fixed(y(s.balance))}`;
    if (s.balance > (i > 0 ? steps[i - 1]!.balance : opening)) {
      lastRise = i;
    }
  });
  line += `H${end}`;
  let pulse = "";
  if (lastRise >= 0) {
    const rise = steps[lastRise]!;
    pulse = `M${fixed(x(rise.on))},${fixed(y(lastRise > 0 ? steps[lastRise - 1]!.balance : opening))}V${fixed(y(rise.balance))}`;
    for (const s of steps.slice(lastRise + 1)) {
      pulse += `H${fixed(x(s.on))}V${fixed(y(s.balance))}`;
    }
    pulse += `H${end}`;
  }
  const strips = steps.map((s) => ({
    x: fixed(x(s.on) - 4),
    words: t("portal.stepTitle", {
      day: calendarDay(s.on),
      amount: money(s.balance, props.currency, locale.value),
    }),
  }));
  return {
    H,
    pad,
    ih,
    gridEnd: W - pad.r,
    ticks,
    months,
    line,
    area: `${line}V${fixed(y(0))}H${pad.l}Z`,
    pulse,
    strips,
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
      <text
        v-for="month in drawn.months"
        :key="month.day"
        class="tick"
        :x="month.x"
        :y="drawn.H - 6"
        text-anchor="middle"
      >
        {{ month.words }}
      </text>
      <path :d="drawn.area" class="area" />
      <path :d="drawn.line" class="l1" />
      <path v-if="drawn.pulse" :d="drawn.pulse" class="l1 pulse" :style="{ strokeWidth: bare ? 2.5 : 3 }" />
      <rect
        v-for="(strip, i) in drawn.strips"
        :key="i"
        :x="strip.x"
        :y="drawn.pad.t"
        width="8"
        :height="drawn.ih"
        fill="transparent"
      >
        <title>{{ strip.words }}</title>
      </rect>
    </svg>
  </div>
</template>
