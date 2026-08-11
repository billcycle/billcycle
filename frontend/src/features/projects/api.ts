// SPDX-License-Identifier: Apache-2.0
// The calls Projects makes, with what they answer (api/v1/admin/projects).

import { call } from "@/api/http";
import type { FieldValues } from "@/utils/customFields";

// billings are the ways a project is billed, in the order the window offers them (services/projects): by the hour at
// a rate, at a fixed price paid in milestones, or not at all, the business's own work.
export const billings = ["hourly", "fixed", "internal"] as const;
export type Billing = (typeof billings)[number];

// statuses are where a project stands, in the order the tabs offer them.
export const statuses = ["active", "done"] as const;
export type Status = (typeof statuses)[number];

// Named is a customer or a product, by the slug its page is at and its name.
export interface Named {
  slug: string;
  name: string;
}

// Person is a member of staff as a project names them: who leads it.
export interface Person {
  id: number;
  name: string;
}

// Project is a project as the list shows it (projectResponse).
export interface Project {
  id: number;
  name: string;
  billing: Billing;
  // Its customer's, or the business's for an internal project.
  currency: string;
  // What an hour costs, in minor units of currency; 0 for a project not billed by the hour.
  rate: number;
  // The time it is expected to take, to the minute; null for no budget.
  budget_minutes: number | null;
  // "" for no day.
  due_on: string;
  started_on: string;
  status: Status;
  done_at: string | null;
  // null for an internal project.
  customer: Named | null;
  // null for one nobody leads.
  lead: Person | null;
  // What a fixed price comes to, its milestones added up, and what of it is still to invoice, in milestones_left
  // milestones; 0 for a project billed any other way.
  price: number;
  to_invoice: number;
  milestones_left: number;
  // All the time logged on it, to the minute.
  logged_minutes: number;
  created_by: string;
  created_at: string;
  updated_at: string;
}

// Task is something there is to do on a project.
export interface Task {
  id: number;
  name: string;
  done: boolean;
  done_at: string | null;
}

// Milestone is a part of a fixed price, invoiced on its day, or once what it waits for has happened.
export interface Milestone {
  id: number;
  name: string;
  amount: number;
  // "" while it waits for waits_for ("When it launches").
  due_on: string;
  waits_for: string;
  // scheduled for one with a day; pending for one that waits.
  status: "scheduled" | "pending";
}

// Logged is time logged on a project, as its page lists it (entryResponse): the day it was worked, how long, to the
// minute, whose it is, and the task or milestone it is on, each null for none.
export interface Logged {
  id: number;
  worked_on: string;
  minutes: number;
  note: string;
  billable: boolean;
  person: Person;
  task: { id: number; name: string } | null;
  milestone: { id: number; name: string } | null;
}

// Opened is a project as its page and its window show it (oneResponse): with the product its rate came from and the
// quote it started from, null when there is none, and its tasks and milestones in their order. today is the business's
// day, which the page counts the days to the due day from. fields are what it holds in the business's own fields on
// projects, by variable; one holding nothing is left out. entries are all the time logged on it, the latest first, and
// week_start and week_end the first and last days of this week, whose time a fixed price's page and an internal
// project's list.
export interface Opened extends Project {
  product: Named | null;
  quote: { number: string; title: string } | null;
  tasks: Task[];
  milestones: Milestone[];
  today: string;
  fields: FieldValues;
  week_start: string;
  week_end: string;
  entries: Logged[];
}

// Sum is an amount in one currency.
export interface Sum {
  currency: string;
  amount: number;
}

// Counts are how many projects each tab holds, with the same customer, lead and search.
export interface Counts {
  all: number;
  active: number;
  done: number;
}

// Figures are what the list's figures say, whatever its filters: how many projects there are, are under way, and of
// those how many are internal; what the milestones of fixed prices still have to invoice, in each currency, the
// business's (currency) first; the next day one is invoiced on, with its project; and the minutes the team has logged
// this week, all of them and those billable.
export interface Figures {
  currency: string;
  all: number;
  active: number;
  internal: number;
  to_invoice: Sum[];
  next: { on: string; project_id: number } | null;
  week_minutes: number;
  week_billable: number;
}

// ProjectList is a page of projects (projectsResponse), with the tabs' counts, the figures, and what the filters offer:
// the customers with projects, and those who lead one.
export interface ProjectList {
  items: Project[];
  total: number;
  limit: number;
  offset: number;
  counts: Counts;
  figures: Figures;
  filters: { customers: Named[]; leads: Person[] };
}

// Filter is which projects to list: one status, one customer's (by slug), those one member of staff leads, and words
// found in a project's name or its customer's. limit and offset are the page.
export interface Filter {
  status?: Status;
  customer?: string;
  lead?: number;
  q?: string;
  limit?: number;
  offset?: number;
}

// Startable is a quote a project by the hour may start from, and what it gives one: its lines as the first tasks, and
// from its lines for time their price and product as the rate, and their hours as the budget, to the minute; null when
// it has no such line. standing is pending, for one waiting for an answer, or approved.
export interface Startable {
  number: string;
  title: string;
  standing: "pending" | "approved";
  tasks: string[];
  rate: number;
  product: Named | null;
  budget_minutes: number | null;
}

// Choices are what the project window offers: the customers a project may be for, with the currency each is billed
// in; the business's currency, an internal project's; who may lead one, those who log time; and the quotes of the
// customer asked about that a project may start from, and what they hold in their own fields (theirs), which mark a
// field on projects required while one of theirs is yes.
export interface Choices {
  today: string;
  currency: string;
  customers: (Named & { currency: string })[];
  leads: Person[];
  quotes: Startable[];
  theirs: FieldValues;
}

// MilestoneForm is a milestone as the window sends it: one kept with its id, a new one with 0.
export interface MilestoneForm {
  id: number;
  name: string;
  amount: number;
  due_on: string;
  waits_for: string;
}

// ProjectForm is the project window as it is sent: every field, each time; anything left out is emptied. quote is
// a new project's alone; done marks it done, or under way again, and null leaves it as it is. fields are what it holds
// in the business's own fields, by variable, where one left out keeps what it holds.
export interface ProjectForm {
  customer: string;
  name: string;
  billing: Billing;
  rate: number;
  budget_minutes: number | null;
  due_on: string;
  lead: number | null;
  quote: string;
  milestones: MilestoneForm[];
  done: boolean | null;
  fields: FieldValues;
}

const path = (id: number): string => `/admin/projects/${id}`;

export function getProjects(filter: Filter = {}, signal?: AbortSignal): Promise<ProjectList> {
  const query = new URLSearchParams();
  for (const [key, value] of Object.entries(filter)) {
    if (value !== undefined && value !== "") {
      query.set(key, String(value));
    }
  }
  const qs = query.toString();
  return call<ProjectList>("GET", `/admin/projects${qs ? `?${qs}` : ""}`, undefined, signal);
}

export function getProject(id: number, signal?: AbortSignal): Promise<Opened> {
  return call<Opened>("GET", path(id), undefined, signal);
}

// getChoices is what the window offers, with the quotes of the customer whose slug is customer; with none, no quotes.
export function getChoices(customer = "", signal?: AbortSignal): Promise<Choices> {
  const qs = customer ? `?customer=${encodeURIComponent(customer)}` : "";
  return call<Choices>("GET", `/admin/projects/choices${qs}`, undefined, signal);
}

export function addProject(form: ProjectForm): Promise<Opened> {
  return call<Opened>("POST", "/admin/projects", form);
}

export function saveProject(id: number, form: ProjectForm): Promise<Opened> {
  return call<Opened>("PUT", path(id), form);
}

export function addTask(id: number, name: string): Promise<Task> {
  return call<Task>("POST", `${path(id)}/tasks`, { name });
}

// changeTask renames a task, or ticks it off, or not; what is left out stays as it is.
export function changeTask(id: number, task: number, change: { name?: string; done?: boolean }): Promise<Task> {
  return call<Task>("PUT", `${path(id)}/tasks/${task}`, change);
}

export function removeTask(id: number, task: number): Promise<void> {
  return call<void>("DELETE", `${path(id)}/tasks/${task}`);
}

// getCustomerProjects is every project of the customer whose slug it is, for their page's Projects tab.
export function getCustomerProjects(slug: string, signal?: AbortSignal): Promise<{ items: Project[] }> {
  return call<{ items: Project[] }>("GET", `/admin/customers/${encodeURIComponent(slug)}/projects`, undefined, signal);
}
