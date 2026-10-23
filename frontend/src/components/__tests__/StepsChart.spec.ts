// SPDX-License-Identifier: Apache-2.0
import { mount, type VueWrapper } from "@vue/test-utils";
import { afterEach, beforeEach, describe, expect, it, vi } from "vitest";
import { nextTick } from "vue";

import { late, owing, paid } from "@/__tests__/portal";
import StepsChart from "@/components/StepsChart.vue";
import type { BalanceHistory } from "@/stores/portalAccount";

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

async function draw(history: BalanceHistory, width: number, bare = false): Promise<VueWrapper> {
  wrapper = mount(StepsChart, {
    props: {
      history,
      currency: "USD",
      label: "Your balance over the last twelve months",
      height: bare ? 34 : 120,
      bare,
    },
  });
  resize(width);
  await nextTick();
  return wrapper;
}

const texts = (w: VueWrapper, selector: string): string[] => w.findAll(selector).map((e) => e.text());

describe("the balance as the mark draws it", () => {
  it("draws nothing until it knows how wide it is, and is one picture to a screen reader", () => {
    wrapper = mount(StepsChart, { props: { history: owing.history, currency: "USD", label: "Balance" } });
    expect(wrapper.find("svg").exists()).toBe(false);
    expect(wrapper.get(".bc-chart").attributes()).toMatchObject({ role: "img", "aria-label": "Balance" });
    expect(wrapper.get(".bc-chart").attributes("style")).toContain("height: 120px");
  });

  it("marks each month and a round axis to above the highest balance", async () => {
    const w = await draw(owing.history, 640);
    expect(texts(w, "text.tick[text-anchor=middle]")).toEqual([
      "Jan",
      "Feb",
      "Mar",
      "Apr",
      "May",
      "Jun",
      "Jul",
      "Aug",
      "Sep",
      "Oct",
      "Nov",
      "Dec",
    ]);
    // $4,294.80 at most: steps of $2k to $6k.
    expect(texts(w, "text.tick[text-anchor=end]")).toEqual(["$0", "$2k", "$4k", "$6k"]);
    expect(w.findAll("line.grid")).toHaveLength(4);
  });

  it.each([
    [300000, ["$0", "$1k", "$2k", "$3k"]],
    [1500000, ["$0", "$5k", "$10k", "$15k"]],
    [2400000, ["$0", "$10k", "$20k", "$30k"]],
  ])("steps its axis by round figures to above %i cents", async (opening, steps) => {
    const w = await draw({ ...owing.history, opening, steps: [] }, 640);
    expect(texts(w, "text.tick[text-anchor=end]")).toEqual(steps);
  });

  it("steps from the opening balance at each move, and holds to the end", async () => {
    const w = await draw(owing.history, 640);
    // 52px of axis on the left and 10 on the right leave 578 for the year's 365 days; 86px of height go from $6k at
    // 10px to $0 at 96px.
    const x = (days: number): string => (52 + (578 * days) / 365).toFixed(1);
    const y = (cents: number): string => (96 - (cents / 600000) * 86).toFixed(1);
    const line = `M52,${y(0)}H${x(86)}V${y(40000)}H${x(125)}V${y(0)}H${x(347)}V${y(233730)}H${x(362)}V${y(429480)}H630.0`;
    expect(w.get("path.l1:not(.pulse)").attributes("d")).toBe(line);
    expect(w.get("path.area").attributes("d")).toBe(`${line}V96.0H52Z`);
    // The latest rise, in signal blue, from the balance before it.
    expect(w.get("path.pulse").attributes("d")).toBe(`M${x(362)},${y(233730)}V${y(429480)}H630.0`);
    expect(w.get("path.pulse").attributes("style")).toContain("stroke-width: 3");
    // Each move names its day and balance when pointed at.
    expect(texts(w, "rect title")).toEqual([
      "Mar 2: balance $400.00",
      "Apr 10: balance $0.00",
      "Nov 18: balance $2,337.30",
      "Dec 3: balance $4,294.80",
    ]);
    expect(w.get("rect").attributes()).toMatchObject({ x: (Number(x(86)) - 4).toFixed(1), y: "10", width: "8" });
  });

  it("carries the pulse on through what follows the latest rise", async () => {
    const history: BalanceHistory = {
      ...owing.history,
      steps: [...owing.history.steps, { on: "2026-12-05", balance: 195750 }],
    };
    const w = await draw(history, 640);
    expect(w.get("path.pulse").attributes("d")).toMatch(/V[\d.]+H[\d.]+V[\d.]+H630\.0$/);
  });

  it("starts from a balance carried into the year, which can be the rise", async () => {
    const w = await draw({ ...late.history, steps: [] }, 640);
    expect(w.get("path.l1:not(.pulse)").attributes("d")).toMatch(/^M52,[\d.]+H630\.0$/);
    expect(w.find("path.pulse").exists()).toBe(false);
    const rising = await draw({ ...late.history, opening: 0 }, 640);
    expect(rising.get("path.pulse").attributes("d")).toMatch(/^M[\d.]+,96\.0V/);
  });

  it("draws no pulse when the balance only fell", async () => {
    const w = await draw({ ...paid.history, opening: 40000, steps: [{ on: "2026-04-10", balance: 0 }] }, 640);
    expect(w.find("path.pulse").exists()).toBe(false);
  });

  it("draws a year with nothing in it against an axis to a thousand", async () => {
    const w = await draw({ from: "2025-12-06", to: "2026-12-06", opening: 0, steps: [] }, 640);
    expect(texts(w, "text.tick[text-anchor=end]")).toEqual(["$0", "$500", "$1k"]);
    expect(w.findAll("rect")).toHaveLength(0);
  });

  it("marks every third month when narrow, with less room for the axis", async () => {
    const w = await draw(owing.history, 390);
    expect(texts(w, "text.tick[text-anchor=middle]")).toEqual(["Jan", "Apr", "Jul", "Oct"]);
    expect(w.get("line.grid").attributes("x1")).toBe("40");
  });

  it("draws only the wave when bare, as the account card does, and redraws when resized", async () => {
    const w = await draw(owing.history, 260, true);
    expect(w.findAll("text")).toHaveLength(0);
    expect(w.findAll("line")).toHaveLength(0);
    // 34px tall, 10 above and 2 below: nothing is at 32px.
    expect(w.get("path.l1:not(.pulse)").attributes("d")).toMatch(/^M2,32\.0H/);
    expect(w.get("path.pulse").attributes("style")).toContain("stroke-width: 2.5");
    resize(300);
    await nextTick();
    expect(w.get("path.l1:not(.pulse)").attributes("d")).toMatch(/H298\.0$/);
  });

  it("stops watching its size when it goes", async () => {
    const w = await draw(owing.history, 640);
    w.unmount();
    wrapper = null;
    expect(disconnected).toHaveBeenCalledOnce();
  });
});
