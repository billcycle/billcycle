// SPDX-License-Identifier: Apache-2.0
// Projects for the tests of the Projects pages, as the API sends them.

import type { Choices, Logged, Opened, Project, ProjectList, Unbilled } from "@/features/projects/api";

// The people who log time on them.
const sam = { id: 1, name: "Sam Ortiz" };
const priya = { id: 3, name: "Priya Nair" };
const alex = { id: 6, name: "Alex Rivera" };

// move is a project by the hour for Kestrel Law, led by Priya Nair, started from a quote, with 9.25 of its 24 hours
// logged.
export const move: Project = {
  id: 4,
  name: "Office move, network and phones",
  billing: "hourly",
  currency: "USD",
  rate: 12500,
  budget_minutes: 24 * 60,
  due_on: "2027-02-26",
  started_on: "2026-11-23",
  status: "active",
  done_at: null,
  customer: { slug: "kestrel-law", name: "Kestrel Law" },
  lead: { id: 3, name: "Priya Nair" },
  price: 0,
  // Its billable time, 8.25 h, at its rate.
  to_invoice: 103125,
  milestones_left: 0,
  unbilled_minutes: 495,
  drafted_minutes: 0,
  invoiced_minutes: 0,
  logged_minutes: 555,
  created_by: "Sam Ortiz",
  created_at: "2026-11-23T15:00:00Z",
  updated_at: "2026-11-23T15:00:00Z",
};

// portal is a fixed price for Copper & Vine in three milestones, one of them waiting for the launch, with 71 of its 80
// hours logged.
export const portal: Project = {
  ...move,
  id: 2,
  name: "Client portal",
  billing: "fixed",
  rate: 0,
  budget_minutes: 80 * 60,
  due_on: "2027-03-31",
  customer: { slug: "copper-vine", name: "Copper & Vine" },
  lead: { id: 1, name: "Sam Ortiz" },
  price: 1200000,
  to_invoice: 1200000,
  milestones_left: 3,
  unbilled_minutes: 0,
  logged_minutes: 71 * 60,
};

// backups is the business's own project, with no due day, nobody leading it and no budget, and 22 hours logged.
export const backups: Project = {
  ...move,
  id: 5,
  name: "Backup rotation",
  billing: "internal",
  rate: 0,
  budget_minutes: null,
  due_on: "",
  customer: null,
  lead: null,
  to_invoice: 0,
  unbilled_minutes: 0,
  logged_minutes: 22 * 60,
};

// archive is a project by the hour that is done, past its budget: 40.5 of 24 hours.
export const archive: Project = {
  ...move,
  id: 7,
  name: "Records archive",
  due_on: "2026-10-30",
  status: "done",
  done_at: "2026-11-02T10:00:00Z",
  customer: { slug: "harbor-pine-dental", name: "Harbor & Pine Dental" },
  // All of its time invoiced.
  to_invoice: 0,
  unbilled_minutes: 0,
  invoiced_minutes: 2430,
  logged_minutes: 2430,
};

// logged is time on a project, Sam's and billable on no task or milestone unless more says otherwise.
const logged = (id: number, worked_on: string, minutes: number, more: Partial<Logged> = {}): Logged => ({
  id,
  worked_on,
  minutes,
  note: "",
  billable: true,
  billed: "",
  person: sam,
  task: null,
  milestone: null,
  ...more,
});

// This week, from Monday Dec 7, where the business is: today is Tuesday Dec 8.
const week = { today: "2026-12-08", week_start: "2026-12-07", week_end: "2026-12-13" };

// opened is a project as its page has it: move's, with the quote it started from and two tasks, one done, and its time,
// the latest first: four entries, one of them not billable and on no task.
export const openedMove: Opened = {
  ...move,
  product: { slug: "dev-hr", name: "Web development" },
  quote: { number: "QUO-2026-0089", title: "Office move" },
  tasks: [
    { id: 11, name: "Survey new office", done: true, done_at: "2026-11-24T10:00:00Z" },
    { id: 12, name: "Move day: network and phones", done: false, done_at: null },
  ],
  milestones: [],
  fields: {},
  ...week,
  entries: [
    logged(101, "2026-12-08", 75, {
      note: "Vendor quotes for cabling",
      task: { id: 12, name: "Move day: network and phones" },
    }),
    logged(102, "2026-12-01", 60, { note: "Calls about the move", billable: false }),
    logged(103, "2026-11-25", 240, {
      note: "Move-day plan",
      person: priya,
      task: { id: 12, name: "Move day: network and phones" },
    }),
    logged(104, "2026-11-23", 180, {
      note: "Walked the new office",
      task: { id: 11, name: "Survey new office" },
    }),
  ],
  invoices: [],
  overdue: null,
  time: {
    free_minutes: 495,
    free_amount: 103125,
    drafted_minutes: 0,
    drafted_amount: 0,
    invoiced_minutes: 0,
    invoiced_amount: 0,
  },
};

export const openedPortal: Opened = {
  ...portal,
  product: null,
  quote: null,
  tasks: [],
  milestones: [
    { id: 21, name: "Design", amount: 300000, due_on: "2026-12-18", waits_for: "", status: "scheduled" },
    { id: 22, name: "Build", amount: 600000, due_on: "2027-01-15", waits_for: "", status: "scheduled" },
    { id: 23, name: "Launch", amount: 300000, due_on: "", waits_for: "When it launches", status: "pending" },
  ],
  fields: {},
  ...week,
  // 7 hours this week on Build, and the rest before it on Design.
  entries: [
    logged(201, "2026-12-08", 240, { note: "Map layer", person: alex, milestone: { id: 22, name: "Build" } }),
    logged(202, "2026-12-07", 180, { note: "Route history", person: alex, milestone: { id: 22, name: "Build" } }),
    logged(203, "2026-11-30", 64 * 60, { milestone: { id: 21, name: "Design" } }),
  ],
  invoices: [],
  overdue: null,
  time: null,
};

// 2 hours this week, Alex's on its task and Priya's on none, and 20 before it; none of it billable.
export const openedBackups: Opened = {
  ...backups,
  product: null,
  quote: null,
  tasks: [{ id: 31, name: "Test restores", done: false, done_at: null }],
  milestones: [],
  fields: {},
  ...week,
  entries: [
    logged(301, "2026-12-08", 90, {
      note: "Restore drill",
      billable: false,
      person: alex,
      task: { id: 31, name: "Test restores" },
    }),
    logged(302, "2026-12-07", 30, { note: "Rotation check", billable: false, person: priya }),
    logged(303, "2026-11-20", 20 * 60, { billable: false, person: priya, task: { id: 31, name: "Test restores" } }),
  ],
  invoices: [],
  overdue: null,
  time: null,
};

// list is a page of projects, with the figures of a business billing in dollars.
export const list = (more: Partial<ProjectList> = {}): ProjectList => ({
  items: [move, portal, backups, archive],
  total: 4,
  limit: 50,
  offset: 0,
  counts: { all: 4, active: 3, done: 1 },
  figures: {
    currency: "USD",
    all: 4,
    active: 3,
    internal: 1,
    to_invoice: [{ currency: "USD", amount: 1200000 }],
    next: { on: "2026-12-18", project_id: 2 },
    time: { minutes: 495, amounts: [{ currency: "USD", amount: 103125 }], drafted: [{ currency: "USD", amount: 0 }] },
    week_minutes: 46 * 60 + 45,
    week_billable: 32 * 60 + 45,
  },
  filters: {
    customers: [
      { slug: "copper-vine", name: "Copper & Vine" },
      { slug: "harbor-pine-dental", name: "Harbor & Pine Dental" },
      { slug: "kestrel-law", name: "Kestrel Law" },
    ],
    leads: [
      { id: 3, name: "Priya Nair" },
      { id: 1, name: "Sam Ortiz" },
    ],
  },
  ...more,
});

// nothing is the list of a business with no project yet.
export const nothing = (): ProjectList =>
  list({
    items: [],
    total: 0,
    counts: { all: 0, active: 0, done: 0 },
    figures: {
      currency: "USD",
      all: 0,
      active: 0,
      internal: 0,
      to_invoice: [],
      next: null,
      time: { minutes: 0, amounts: [], drafted: [] },
      week_minutes: 0,
      week_billable: 0,
    },
    filters: { customers: [], leads: [] },
  });

// choices are what the window offers: two customers, one billed in Canadian dollars; two who may lead; and, asked
// with Kestrel Law, the quote waiting for their answer, and what they hold in their own fields: PO required, yes.
export const choices = (quotes = false): Choices => ({
  today: "2026-12-08",
  currency: "USD",
  customers: [
    { slug: "kestrel-law", name: "Kestrel Law", currency: "USD" },
    { slug: "maple-co", name: "Maple Co", currency: "CAD" },
  ],
  leads: [
    { id: 3, name: "Priya Nair" },
    { id: 1, name: "Sam Ortiz" },
  ],
  quotes: quotes
    ? [
        {
          number: "QUO-2026-0089",
          title: "Office move",
          standing: "pending",
          tasks: ["Survey new office", "Move day: network and phones"],
          rate: 12500,
          product: { slug: "dev-hr", name: "Web development" },
          budget_minutes: 24 * 60,
        },
      ]
    : [],
  theirs: quotes ? { po_required: "yes" } : {},
});

// The office move's time on no invoice, as Invoice unbilled time offers it: its billable entries, the latest first.
export const unbilledMove = (): Unbilled => ({
  project: {
    id: 4,
    name: "Office move, network and phones",
    customer: { slug: "kestrel-law", name: "Kestrel Law" },
    currency: "USD",
    rate: 12500,
  },
  line: "Web development",
  tasks: [
    { id: 11, name: "Survey new office" },
    { id: 12, name: "Move day: network and phones" },
  ],
  entries: [
    {
      id: 101,
      worked_on: "2026-12-08",
      minutes: 75,
      note: "Vendor quotes for cabling",
      person: sam,
      task: { id: 12, name: "Move day: network and phones" },
      amount: 15625,
    },
    {
      id: 105,
      worked_on: "2026-12-02",
      minutes: 25,
      note: "Called the landlord",
      person: sam,
      task: null,
      amount: 5213,
    },
    {
      id: 103,
      worked_on: "2026-11-25",
      minutes: 240,
      note: "Move-day plan",
      person: priya,
      task: { id: 12, name: "Move day: network and phones" },
      amount: 50000,
    },
    {
      id: 104,
      worked_on: "2026-11-23",
      minutes: 180,
      note: "Walked the new office",
      person: sam,
      task: { id: 11, name: "Survey new office" },
      amount: 37500,
    },
  ],
  overdue: null,
});
