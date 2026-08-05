// SPDX-License-Identifier: Apache-2.0
// Projects for the tests of the Projects pages, as the API sends them.

import type { Choices, Opened, Project, ProjectList } from "@/features/projects/api";

// move is a project by the hour for Kestrel Law, led by Priya Nair, started from a quote.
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
  to_invoice: 0,
  milestones_left: 0,
  created_by: "Sam Ortiz",
  created_at: "2026-11-23T15:00:00Z",
  updated_at: "2026-11-23T15:00:00Z",
};

// portal is a fixed price for Copper & Vine in three milestones, one of them waiting for the launch.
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
};

// backups is the business's own project, with no due day and nobody leading it.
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
};

// archive is a project by the hour that is done.
export const archive: Project = {
  ...move,
  id: 7,
  name: "Records archive",
  due_on: "2026-10-30",
  status: "done",
  done_at: "2026-11-02T10:00:00Z",
  customer: { slug: "harbor-pine-dental", name: "Harbor & Pine Dental" },
};

// opened is a project as its page has it: move's, with the quote it started from and two tasks, one done.
export const openedMove: Opened = {
  ...move,
  product: { slug: "dev-hr", name: "Web development" },
  quote: { number: "QUO-2026-0089", title: "Office move" },
  tasks: [
    { id: 11, name: "Survey new office", done: true, done_at: "2026-11-24T10:00:00Z" },
    { id: 12, name: "Move day: network and phones", done: false, done_at: null },
  ],
  milestones: [],
  today: "2026-12-08",
  fields: {},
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
  today: "2026-12-08",
  fields: {},
};

export const openedBackups: Opened = {
  ...backups,
  product: null,
  quote: null,
  tasks: [{ id: 31, name: "Test restores", done: false, done_at: null }],
  milestones: [],
  today: "2026-12-08",
  fields: {},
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
    figures: { currency: "USD", all: 0, active: 0, internal: 0, to_invoice: [], next: null },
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
