// SPDX-License-Identifier: Apache-2.0
import { mount, type VueWrapper } from "@vue/test-utils";
import { afterEach, beforeEach, describe, expect, it, vi } from "vitest";
import { nextTick } from "vue";

import LineChart from "@/components/LineChart.vue";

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
// A year of monthly recurring: $2,800.00 to March, when one is paused, and $2,500.00 from June.
const YEAR = [280000, 280000, 230000, 230000, 230000, 250000, 250000, 250000, 250000, 250000, 250000, 250000];
// The same year on a day in June: the months to come have no figure.
const JUNE = [...YEAR.slice(0, 6), ...Array<null>(6).fill(null)];

async function draw(values: (number | null)[], width: number): Promise<VueWrapper> {
  wrapper = mount(LineChart, {
    props: { values, labels: MONTHS, currency: "USD", label: "Monthly recurring revenue, 2026" },
  });
  resize(width);
  await nextTick();
  return wrapper;
}

const texts = (w: VueWrapper, selector: string): string[] => w.findAll(selector).map((e) => e.text());

describe("an amount over time as a line", () => {
  it("draws nothing until it knows how wide it is, and is one picture to a screen reader", () => {
    wrapper = mount(LineChart, {
      props: { values: YEAR, labels: MONTHS, currency: "USD", label: "Monthly recurring" },
    });
    expect(wrapper.find("svg").exists()).toBe(false);
    expect(wrapper.get(".bc-chart").attributes()).toMatchObject({ role: "img", "aria-label": "Monthly recurring" });
    expect(wrapper.get(".bc-chart").attributes("style")).toContain("height: 220px");
  });

  it("labels every month and draws a round axis from nothing to above the highest, with room over it", async () => {
    const w = await draw(YEAR, 640);
    expect(texts(w, "text.tick[text-anchor=middle]")).toEqual(MONTHS);
    // $2,800.00 at most: steps of $1k to $3k, and half a step over the top line.
    expect(texts(w, "text.tick[text-anchor=end]")).toEqual(["$0", "$1k", "$2k", "$3k"]);
    expect(w.findAll("line.grid")).toHaveLength(4);
    // 182px from the top line to the baseline at 196: $3k is 182 × 3/3.5 = 156px up, at 40.
    expect(w.findAll("line.grid").map((l) => l.attributes("y1"))).toEqual(["196.0", "144.0", "92.0", "40.0"]);
  });

  it("joins a point for each month, each naming its month and amount, and rings the last with its amount", async () => {
    const w = await draw(YEAR, 640);
    expect(w.findAll("rect").map((r) => r.get("title").text())).toEqual(
      MONTHS.map((m, i) => `${m}: $${(YEAR[i]! / 100).toLocaleString("en-US")}.00`),
    );
    // From x=52 to 576, 524px wide: a point every 47.6px.
    const line = w.get("path.l1").attributes("d")!;
    expect(line).toMatch(/^M52\.0,50\.4L99\.6,50\.4L147\.3,/);
    expect(line.split("L")).toHaveLength(12);
    expect(w.get("path.area").attributes("d")).toMatch(/^M52\.0,196\.0L52\.0,50\.4L.*L576\.0,196\.0Z$/);
    expect(w.get("circle.dot").attributes()).toMatchObject({ cx: "576.0", r: "4" });
    expect(w.get("text.lbl").text()).toBe("$2.5k");
    expect(w.get("text.lbl").attributes("x")).toBe("584");
  });

  it.each([
    [400000, ["$0", "$1k", "$2k", "$3k", "$4k"]],
    [600000, ["$0", "$2k", "$4k", "$6k"]],
    [3200000, ["$0", "$10k", "$20k", "$30k", "$40k"]],
  ])("steps its axis by round figures to above %i cents", async (most, steps) => {
    expect(texts(await draw([most], 640), "text.tick[text-anchor=end]")).toEqual(steps);
  });

  it("stops at the last month with a figure, with the months to come still under it", async () => {
    const w = await draw(JUNE, 640);
    expect(texts(w, "text.tick[text-anchor=middle]")).toEqual(MONTHS);
    expect(w.findAll("rect")).toHaveLength(6);
    expect(w.get("path.l1").attributes("d")!.split("L")).toHaveLength(6);
    // June is the sixth of twelve points: 5 × 47.6 from 52.
    expect(w.get("circle.dot").attributes("cx")).toBe("290.2");
    expect(w.get("text.lbl").text()).toBe("$2.5k");
  });

  it("labels every other month by its first letter on a phone, and leaves the last amount to its ring", async () => {
    const w = await draw(YEAR, 360);
    expect(texts(w, "text.tick[text-anchor=middle]")).toEqual(["J", "M", "M", "J", "S", "N"]);
    expect(w.get("text.tick[text-anchor=end]").attributes("x")).toBe("34");
    expect(w.find("circle.dot").exists()).toBe(true);
    expect(w.find("text.lbl").exists()).toBe(false);
  });

  it("draws nothing against an axis to a thousand, no line without a figure, and again when its width changes", async () => {
    const w = await draw(Array(12).fill(0), 640);
    expect(texts(w, "text.tick[text-anchor=end]")).toEqual(["$0", "$500", "$1k"]);
    expect(w.get("circle.dot").attributes("cy")).toBe("196.0");
    await w.setProps({ values: Array(12).fill(null) });
    expect(w.find("path.l1").exists()).toBe(false);
    expect(w.find("path.area").exists()).toBe(false);
    expect(w.find("circle.dot").exists()).toBe(false);
    expect(w.findAll("rect")).toHaveLength(0);
    resize(360);
    await nextTick();
    expect(texts(w, "text.tick[text-anchor=middle]")).toHaveLength(6);
    w.unmount();
    wrapper = null;
    expect(disconnected).toHaveBeenCalledOnce();
  });
});
