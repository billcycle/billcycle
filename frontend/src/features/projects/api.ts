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
  // What a fixed price comes to, its milestones added up, and what of it is still to invoice, on no invoice sent, in
  // milestones_left milestones; 0 for a project billed any other way. For a project by the hour, to_invoice is what its
  // billable time on no invoice sent comes to at its rate.
  price: number;
  to_invoice: number;
  milestones_left: number;
  // A project by the hour's billable time on no invoice sent, which to_invoice is at its rate, drafted_minutes of it on
  // a draft; and its time on an invoice sent. Each is 0 for a project billed any other way.
  unbilled_minutes: number;
  drafted_minutes: number;
  invoiced_minutes: number;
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
  // scheduled for one with a day, and pending for one that waits, until an invoice bills it: drafted while it is on a
  // draft, then invoiced once that is sent, and paid.
  status: "scheduled" | "pending" | "drafted" | "invoiced" | "paid";
}

// Billed is where an invoice billing time stands: on a draft, sent and due, or paid; "" for time on no invoice.
export type Billed = "" | "draft" | "due" | "paid";

// Logged is time logged on a project, as its page lists it (entryResponse): the day it was worked, how long, to the
// minute, whose it is, and the task or milestone it is on, each null for none.
export interface Logged {
  id: number;
  worked_on: string;
  minutes: number;
  note: string;
  billable: boolean;
  billed: Billed;
  person: Person;
  task: { id: number; name: string } | null;
  milestone: { id: number; name: string } | null;
}

// ProjectInvoice is an invoice billing a project's work, as its Invoices card lists it (projectInvoice): a draft has no
// number yet. billed is what it bills of the work, before tax, and minutes the time it bills, 0 for a milestone's.
export interface ProjectInvoice {
  id: number;
  number: string | null;
  status: "draft" | "due" | "paid";
  issued_on: string;
  due_on: string;
  total: number;
  billed: number;
  minutes: number;
}

// Overdue is what a project's customer owes past due, which its page and Invoice unbilled time warn of before more is
// invoiced: how much, on how many invoices, and the one longest overdue, by its number, and its days late.
export interface Overdue {
  amount: number;
  count: number;
  number: string;
  days: number;
}

// TimeStanding is where a project by the hour's billable time stands (timeStandingResponse): on no invoice, and what it
// comes to at the rate; on its drafts, and what they come to; and on its invoices sent, and what they billed for it.
export interface TimeStanding {
  free_minutes: number;
  free_amount: number;
  drafted_minutes: number;
  drafted_amount: number;
  invoiced_minutes: number;
  invoiced_amount: number;
}

// Opened is a project as its page and its window show it (oneResponse): with the product its rate came from and the
// quote it started from, null when there is none, and its tasks and milestones in their order. today is the business's
// day, which the page counts the days to the due day from. fields are what it holds in the business's own fields on
// projects, by variable; one holding nothing is left out. entries are all the time logged on it, the latest first, and
// week_start and week_end the first and last days of this week, whose time a fixed price's page and an internal
// project's list. invoices are those billing its work, none void: its drafts, then the rest, the latest first; overdue
// is what its customer owes past due, null for nothing and for an internal project; and time is where a project by the
// hour's billable time stands, null for one billed any other way.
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
  invoices: ProjectInvoice[];
  overdue: Overdue | null;
  time: TimeStanding | null;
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
// business's (currency) first; the next day one is invoiced on, with its project; the billable time of projects by the
// hour on no invoice sent, what it comes to in each currency and what of that is on a draft, in the same order; and
// the minutes the team has logged this week, all of them and those billable.
export interface Figures {
  currency: string;
  all: number;
  active: number;
  internal: number;
  to_invoice: Sum[];
  next: { on: string; project_id: number } | null;
  time: { minutes: number; amounts: Sum[]; drafted: Sum[] };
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

// Lines is how the lines of time invoiced read: one for all of it, one for each task, or one for each entry.
export const lines = ["all", "task", "entry"] as const;
export type Lines = (typeof lines)[number];

// UnbilledEntry is an entry of time on no invoice, as Invoice unbilled time offers it: whose it is, the task it is on,
// null for none, and what it comes to at the project's rate.
export interface UnbilledEntry {
  id: number;
  worked_on: string;
  minutes: number;
  note: string;
  person: Person;
  task: { id: number; name: string } | null;
  amount: number;
}

// Unbilled is a project's time on no invoice (unbilledResponse): the project, with its customer, rate and currency;
// what a line of all of it is called; the tasks its entries are on, in the order a line for each task takes; each
// entry, the latest first; and what the customer owes past due, null for nothing.
export interface Unbilled {
  project: { id: number; name: string; customer: Named; currency: string; rate: number };
  line: string;
  tasks: { id: number; name: string }[];
  entries: UnbilledEntry[];
  overdue: Overdue | null;
}

// TimeChosen is the time chosen to invoice: the entries, by their IDs, and how the lines read.
export interface TimeChosen {
  entries: number[];
  lines: Lines;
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

export function getUnbilled(id: number, signal?: AbortSignal): Promise<Unbilled> {
  return call<Unbilled>("GET", `${path(id)}/unbilled`, undefined, signal);
}

// invoiceTime drafts a new invoice to the project's customer for the time chosen, and says which draft it made, for
// the editor to open.
export function invoiceTime(id: number, chosen: TimeChosen): Promise<{ id: number }> {
  return call<{ id: number }>("POST", `${path(id)}/invoices`, chosen);
}

// invoiceMilestone drafts the invoice of a fixed price's milestone, and says which draft it made.
export function invoiceMilestone(id: number, milestone: number): Promise<{ id: number }> {
  return call<{ id: number }>("POST", `${path(id)}/milestones/${milestone}/invoices`);
}

// getCustomerProjects is every project of the customer whose slug it is, for their page's Projects tab.
export function getCustomerProjects(slug: string, signal?: AbortSignal): Promise<{ items: Project[] }> {
  return call<{ items: Project[] }>("GET", `/admin/customers/${encodeURIComponent(slug)}/projects`, undefined, signal);
}
