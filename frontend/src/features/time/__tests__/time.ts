// SPDX-License-Identifier: Apache-2.0
// Time for the tests of the Time page, as the API sends it: the week of Nov 30 to Dec 6, 2026, on its Sunday.

import type { Choices, Day, Listed, ProjectRef, Ready, Running, Week } from "@/features/time/api";

export const DAYS = ["2026-11-30", "2026-12-01", "2026-12-02", "2026-12-03", "2026-12-04", "2026-12-05", "2026-12-06"];
// LAST are the days of the week before.
export const LAST = ["2026-11-23", "2026-11-24", "2026-11-25", "2026-11-26", "2026-11-27", "2026-11-28", "2026-11-29"];

// at is a moment on a day of the week, where the browser is, as the API writes it.
export const at = (day: number, hour: number, minute = 0, second = 0): string =>
  new Date(2026, 10, 30 + day, hour, minute, second).toISOString();

// portal is a project by the hour for Harbor & Pine Dental; office another, for Kestrel Law.
export const portal: ProjectRef = {
  id: 1,
  name: "Patient portal integration",
  billing: "hourly",
  rate: 13500,
  currency: "USD",
  status: "active",
  customer: { slug: "harbor-pine-dental", name: "Harbor & Pine Dental" },
};
export const office: ProjectRef = {
  ...portal,
  id: 4,
  name: "Office move, network and phones",
  rate: 12500,
  customer: { slug: "kestrel-law", name: "Kestrel Law" },
};
// fleet is a fixed price for Copperline Logistics; moving, the business's own.
export const fleet: ProjectRef = {
  ...portal,
  id: 3,
  name: "Fleet dashboard, version 2",
  billing: "fixed",
  rate: 0,
  customer: { slug: "copperline-logistics", name: "Copperline Logistics" },
};
export const moving: ProjectRef = {
  ...portal,
  id: 2,
  name: "Moving billing to BillCycle",
  billing: "internal",
  rate: 0,
  customer: null,
};

export const priya = { id: 5, name: "Priya Nair" };
export const lee = { id: 2, name: "Lee Chen" };
// Sam Ortiz is the Admin the tests sign in as (sam), and Lee Chen staff (lee).
export const samOrtiz = { id: 1, name: "Sam Ortiz" };

const signIn = { id: 11, name: "Patient sign-in and forms" };

// running is Priya's timer on the portal's sign-in task, started at 7:30 this morning.
export const running = (more: Partial<Running> = {}): Running => ({
  id: 9,
  staff_id: priya.id,
  project_id: portal.id,
  task_id: signIn.id,
  milestone_id: null,
  note: "Insurance card upload",
  billable: true,
  started_at: at(6, 7, 30),
  project: portal,
  task: signIn,
  milestone: null,
  person: priya,
  ...more,
});

const none = { task: null, milestone: null };

// ready is the office move's billable time, and the fleet dashboard's next milestone.
export const ready: Ready[] = [
  { project: office, minutes: 555, draft: null, milestone: null, amount: 115625 },
  {
    project: fleet,
    minutes: 0,
    draft: null,
    milestone: { id: 31, name: "Design", due_on: "2026-12-15", amount: 300000 },
    amount: 300000,
  },
];

// week is the team's week: Priya's on the portal, with her timer running in today's cell, and on the business's own
// move; Sam's on the office move and on no project.
export const week = (more: Partial<Week> = {}): Week => ({
  start: DAYS[0]!,
  end: DAYS[6]!,
  days: DAYS,
  today: DAYS[6]!,
  this: DAYS[0]!,
  first: "2026-11-16",
  people: [
    {
      person: priya,
      minutes: 1110,
      billable: 840,
      rows: [
        {
          project: portal,
          task: signIn,
          milestone: null,
          note: "",
          billable: true,
          days: [180, 150, 240, 90, 180, 0, 0],
          minutes: 840,
          running: 9,
        },
        {
          project: moving,
          task: { id: 21, name: "Templates and branding" },
          milestone: null,
          note: "",
          billable: false,
          days: [60, 90, 0, 120, 0, 0, 0],
          minutes: 270,
          running: null,
        },
      ],
    },
    {
      person: samOrtiz,
      minutes: 375,
      billable: 135,
      rows: [
        {
          project: office,
          task: { id: 41, name: "Cabling plan and order" },
          milestone: null,
          note: "",
          billable: true,
          days: [0, 75, 0, 60, 0, 0, 0],
          minutes: 135,
          running: null,
        },
        {
          project: null,
          ...none,
          note: "Customer calls and billing questions",
          billable: false,
          days: [60, 30, 60, 30, 60, 0, 0],
          minutes: 240,
          running: null,
        },
      ],
    },
  ],
  by_day: [300, 345, 300, 300, 240, 0, 0],
  minutes: 1485,
  billable: 975,
  projects: [
    { project: portal, minutes: 840, billable: true },
    { project: moving, minutes: 270, billable: false },
    { project: null, minutes: 240, billable: false },
    { project: office, minutes: 135, billable: true },
  ],
  running: [running()],
  ready,
  ...more,
});

// nothing is a week nobody has logged time in, with nothing ready to invoice either, as drawn.
export const nothing = (more: Partial<Week> = {}): Week =>
  week({
    people: [],
    by_day: [0, 0, 0, 0, 0, 0, 0],
    minutes: 0,
    billable: 0,
    projects: [],
    running: [],
    ready: [],
    ...more,
  });

// listed is time as the Day view lists it.
export const listed = (more: Partial<Listed> = {}): Listed => ({
  id: 70,
  staff_id: lee.id,
  worked_on: DAYS[3]!,
  project_id: office.id,
  task_id: 41,
  milestone_id: null,
  minutes: 90,
  note: "Patch panel labels",
  billable: true,
  created_at: at(3, 17),
  updated_at: at(3, 17),
  created_by_id: lee.id,
  project: office,
  task: { id: 41, name: "Cabling plan and order" },
  milestone: null,
  person: lee,
  ...more,
});

// day is Thursday's time: Lee's on the office move, and Sam's on no project.
export const day = (more: Partial<Day> = {}): Day => ({
  day: DAYS[3]!,
  today: DAYS[6]!,
  start: DAYS[0]!,
  end: DAYS[6]!,
  days: DAYS,
  entries: [
    listed(),
    listed({
      id: 71,
      staff_id: samOrtiz.id,
      project_id: null,
      task_id: null,
      minutes: 30,
      note: "Customer calls and billing questions",
      billable: false,
      created_by_id: samOrtiz.id,
      project: null,
      task: null,
      person: samOrtiz,
    }),
  ],
  minutes: 120,
  billable: 90,
  ...more,
});

// choices are what the window offers: whoever logs time, and the projects under way with their tasks or milestones.
export const choices = (): Choices => ({
  today: DAYS[6]!,
  people: [
    { ...lee, role: "staff" },
    { ...priya, role: "staff" },
    { ...samOrtiz, role: "admin" },
  ],
  projects: [
    {
      ...fleet,
      tasks: [],
      milestones: [
        { id: 31, name: "Design" },
        { id: 32, name: "Build" },
      ],
    },
    { ...moving, tasks: [{ id: 21, name: "Templates and branding", done: false }], milestones: [] },
    {
      ...office,
      tasks: [
        { id: 40, name: "Survey new office", done: true },
        { id: 41, name: "Cabling plan and order", done: false },
      ],
      milestones: [],
    },
    { ...portal, tasks: [], milestones: [] },
  ],
});
