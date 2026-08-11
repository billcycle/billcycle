// SPDX-License-Identifier: Apache-2.0
import { mount } from "@vue/test-utils";
import { describe, expect, it } from "vitest";
import { createMemoryHistory, createRouter } from "vue-router";

import ReadyCard from "@/features/time/components/ReadyCard.vue";
import RunningNow from "@/features/time/components/RunningNow.vue";
import WeekGrid from "@/features/time/components/WeekGrid.vue";

import { at, moving, portal, ready, running, week } from "./time";

const Blank = { template: "<p>page</p>" };
const router = createRouter({
  history: createMemoryHistory(),
  routes: [
    { path: "/projects", name: "admin-projects", component: Blank },
    { path: "/projects/:id(\\d+)", name: "admin-project", component: Blank },
  ],
});
const global = { plugins: [router] };
const text = (w: { text(): string }): string => w.text().replace(/\s+/g, " ").trim();
const now = Date.parse(at(6, 9, 12, 16));

describe("the week's grid", () => {
  it("adds a timer's clock to time already logged today, and gives a row with only a timer no total yet", () => {
    const w = week();
    const rows = w.people[0]!.rows;
    rows[0] = { ...rows[0]!, days: [180, 150, 240, 90, 180, 0, 30], minutes: 870 };
    // Priya's second timer row, on her business's own project, with no task and no note, has no time yet.
    rows[1] = {
      ...rows[1]!,
      project: moving,
      task: null,
      note: "",
      days: [0, 0, 0, 0, 0, 0, 0],
      minutes: 0,
      running: 9,
    };
    const grid = mount(WeekGrid, { props: { week: { ...w, people: [w.people[0]!] }, now }, global });
    const cells = grid.findAll(".bc-week > div").map(text);
    expect(cells.slice(10, 19)).toEqual([
      "Patient portal integrationPatient sign-in and forms",
      "3",
      "2.5",
      "4",
      "1.5",
      "3",
      "·",
      "0.5 1:42",
      "14.5",
    ]);
    expect(cells.slice(19, 28)).toEqual([
      "Moving billing to BillCyclenot billable",
      "·",
      "·",
      "·",
      "·",
      "·",
      "·",
      "1:42",
      "·",
    ]);
  });

  it("shows no timer in a row whose timer has stopped since", () => {
    const grid = mount(WeekGrid, { props: { week: week({ running: [] }), now }, global });
    expect(grid.find("[title='Timer running']").exists()).toBe(false);
  });
});

describe("Running now", () => {
  it("says a timer on no project, with no note, that is not billable, and offers no Stop to who may not stop it", () => {
    const card = mount(RunningNow, {
      props: {
        running: [
          running(),
          running({ id: 10, project: null, project_id: null, task: null, task_id: null, note: "", billable: false }),
        ],
        now,
        canStop: (r) => r.id === 9,
        stopping: 9,
      },
      global,
    });
    const lines = card.findAll(".card-body > div");
    expect(text(lines[1]!.get(".fw-semibold"))).toBe("No project");
    expect(text(lines[1]!.get(".small"))).toBe("Priya Nair · started 7:30 AM · not billable");
    expect(lines[1]!.classes()).toContain("border-top");
    expect(lines[1]!.find("button").exists()).toBe(false);
    // The timer being stopped waits.
    expect(lines[0]!.get("button").attributes("disabled")).toBeDefined();
  });

  it("stops the timer whose Stop is pressed", async () => {
    const card = mount(RunningNow, {
      props: { running: [running()], now, canStop: () => true, stopping: 0 },
      global,
    });
    await card.get("button").trigger("click");
    expect(card.emitted("stop")).toEqual([[running()]]);
  });
});

describe("Ready to invoice", () => {
  it("says when nothing is ready", () => {
    const card = mount(ReadyCard, { props: { ready: [] }, global });
    expect(text(card.get(".card-body"))).toBe("Nothing is ready to invoice.");
    expect(card.find("li").exists()).toBe(false);
  });

  it("marks a project of the business's own with its house", () => {
    const own = { ...ready[0]!, project: { ...portal, customer: null } };
    const card = mount(ReadyCard, { props: { ready: [own] }, global });
    expect(card.find("li .bc-org .bi-house-gear").exists()).toBe(true);
    expect(text(card.get("li .small"))).toBe("internal · 9.25 h not invoiced");
  });
});
