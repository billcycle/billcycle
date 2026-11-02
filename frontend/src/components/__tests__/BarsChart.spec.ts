// SPDX-License-Identifier: Apache-2.0
import { mount, type VueWrapper } from "@vue/test-utils";
import { afterEach, beforeEach, describe, expect, it, vi } from "vitest";
import { nextTick } from "vue";

import BarsChart from "@/components/BarsChart.vue";

// A ResizeObserver that a test tells the box's width, as a browser tells it when the box is laid out or resized.
let resize: (width: number) => void = () => undefined;
const disconnected = vi.fn();
beforeEach(() => {
  vi.stubGlobal(
    "ResizeObserver",
    class {
      constructor(callback: ResizeObserverCallback) {
        resize = (width) => callback([{ contentRect: { width } } as ResizeObserverEntry], this as never);
      }
      observe(): void {}
      disconnect(): void {
        disconnected();
      }
    },
  );
});
let wrapper: VueWrapper | null = null;
afterEach(() => {
  wrapper?.unmount();
  wrapper = null;
  disconnected.mockReset();
  vi.unstubAllGlobals();
});

const MONTHS = ["Jan", "Feb", "Mar", "Apr", "May", "Jun", "Jul", "Aug", "Sep", "Oct", "Nov", "Dec"];
// A year billed in January, March and December.
const YEAR = [100000, 0, 500000, 0, 0, 0, 0, 0, 0, 0, 0, 400000];

// What came in: some of January's, more than March billed, and nothing yet of December's.
const CAME = [50000, 0, 700000, 0, 0, 0, 0, 0, 0, 0, 0, 0];

async function draw(values: number[], width: number, collected?: number[]): Promise<VueWrapper> {
  const series = [{ name: "Billed", values }];
  if (collected) {
    series.push({ name: "Collected", values: collected });
  }
  wrapper = mount(BarsChart, {
    props: { series, labels: MONTHS, currency: "USD", label: "Billed and collected by month, 2026" },
  });
  resize(width);
  await nextTick();
  return wrapper;
}

const texts = (w: VueWrapper, selector: string): string[] => w.findAll(selector).map((e) => e.text());

describe("amounts as bars", () => {
  it("draws nothing until it knows how wide it is, and is one picture to a screen reader", () => {
    wrapper = mount(BarsChart, {
      props: { series: [{ name: "Billed", values: YEAR }], labels: MONTHS, currency: "USD", label: "Billed" },
    });
    expect(wrapper.find("svg").exists()).toBe(false);
    expect(wrapper.get(".bc-chart").attributes()).toMatchObject({ role: "img", "aria-label": "Billed" });
    expect(wrapper.get(".bc-chart").attributes("style")).toContain("height: 230px");
  });

  it("labels every bar and draws a round axis to above the highest", async () => {
    const w = await draw(YEAR, 640);
    expect(texts(w, "text.tick[text-anchor=middle]")).toEqual(MONTHS);
    // $5,000.00 at most: steps of $2k to $6k.
    expect(texts(w, "text.tick[text-anchor=end]")).toEqual(["$0", "$2k", "$4k", "$6k"]);
    expect(w.findAll("line.grid")).toHaveLength(4);
  });

  it("draws a bar for each amount but nothing, at the drawing's width, each naming what it is", async () => {
    const w = await draw(YEAR, 640);
    const bars = w.findAll("path.s2");
    expect(bars.map((b) => b.get("title").text())).toEqual([
      "Jan: Billed $1,000.00",
      "Mar: Billed $5,000.00",
      "Dec: Billed $4,000.00",
    ]);
    // January's band is 48.7px wide from x=48, so its 18px bar stands centred on 72.3, from the baseline at 206.
    expect(bars[0]!.attributes("d")).toMatch(/^M63\.3 206\.0V/);
    expect(bars[0]!.attributes("d")).toContain("H77.3Q81.3");
  });

  it("draws a second measure beside the first, in its own colour, against one axis to above the highest of both", async () => {
    const w = await draw(YEAR, 640, CAME);
    // $7,000.00 collected in March: steps of $2k to $8k.
    expect(texts(w, "text.tick[text-anchor=end]")).toEqual(["$0", "$2k", "$4k", "$6k", "$8k"]);
    expect(w.findAll("path").map((b) => [b.classes(), b.get("title").text()])).toEqual([
      [["s2"], "Jan: Billed $1,000.00"],
      [["s1"], "Jan: Collected $500.00"],
      [["s2"], "Mar: Billed $5,000.00"],
      [["s1"], "Mar: Collected $7,000.00"],
      [["s2"], "Dec: Billed $4,000.00"],
    ]);
    // January's two 18px bars stand 2px apart either side of its centre, 72.3: from 53.3 and from 73.3.
    const [billed, collected] = w.findAll("path");
    expect(billed!.attributes("d")).toMatch(/^M53\.3 206\.0V/);
    expect(collected!.attributes("d")).toMatch(/^M73\.3 206\.0V/);
    // A label is said once, under both.
    expect(texts(w, "text.tick[text-anchor=middle]")).toEqual(MONTHS);
  });

  it.each([
    [400000, ["$0", "$1k", "$2k", "$3k", "$4k"]],
    [2000000, ["$0", "$5k", "$10k", "$15k", "$20k"]],
    [3200000, ["$0", "$10k", "$20k", "$30k", "$40k"]],
  ])("steps its axis by round figures to above %i cents", async (most, steps) => {
    expect(texts(await draw([most], 640), "text.tick[text-anchor=end]")).toEqual(steps);
  });

  it("draws no bar for a label a measure has no figure for", async () => {
    const w = await draw(YEAR, 640, CAME.slice(0, 1));
    expect(w.findAll("path.s1").map((b) => b.get("title").text())).toEqual(["Jan: Collected $500.00"]);
    expect(w.findAll("path.s2")).toHaveLength(3);
  });

  it("labels every other bar by its first letter on a phone", async () => {
    const w = await draw(YEAR, 360);
    expect(texts(w, "text.tick[text-anchor=middle]")).toEqual(["J", "M", "M", "J", "S", "N"]);
    expect(w.findAll("path.s2")).toHaveLength(3);
  });

  it("draws nothing against an axis to a thousand, and draws again when its width changes", async () => {
    const w = await draw(Array(12).fill(0), 640);
    expect(texts(w, "text.tick[text-anchor=end]")).toEqual(["$0", "$500", "$1k"]);
    expect(w.findAll("path.s2")).toHaveLength(0);
    resize(360);
    await nextTick();
    expect(texts(w, "text.tick[text-anchor=middle]")).toHaveLength(6);
    w.unmount();
    wrapper = null;
    expect(disconnected).toHaveBeenCalledOnce();
  });
});
