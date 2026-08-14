// SPDX-License-Identifier: Apache-2.0
// The calls Time makes, with what they answer (api/v1/admin/timekeeping).

import { call } from "@/api/http";
import type { Billing } from "@/features/projects/api";

// Person is a member of staff as time names them: whose time it is.
export interface Person {
  id: number;
  name: string;
}

// ProjectRef is a project as time names it (projectRef): enough to name it and lead to it, to say whether its time is
// billable, and what an hour of it costs, in minor units of currency; 0 on a project not billed by the hour.
export interface ProjectRef {
  id: number;
  name: string;
  billing: Billing;
  rate: number;
  currency: string;
  status: "active" | "done";
  // null for the business's own.
  customer: { slug: string; name: string } | null;
}

// Part is a task of a project, or a fixed price's milestone, as time names it.
export interface Part {
  id: number;
  name: string;
}

// On is what time is on (onResponse): each null for none, or for a task or milestone removed since.
export interface On {
  project: ProjectRef | null;
  task: Part | null;
  milestone: Part | null;
}

// Entry is time as it was saved (entryResponse): whose it is and what it is on, by ID. worked_on is the day it was
// worked, where the business is, and minutes how long, to the minute.
export interface Entry {
  id: number;
  staff_id: number;
  worked_on: string;
  project_id: number | null;
  task_id: number | null;
  milestone_id: number | null;
  minutes: number;
  note: string;
  billable: boolean;
  created_at: string;
  updated_at: string;
  created_by_id: number;
}

// Listed is time as the Day view lists it (listedResponse): with whose it is and what it is on, by name.
export interface Listed extends Entry, On {
  person: Person;
}

// Timer is a timer as it was started (timerResponse): one a person, kept on the server, so that it runs whichever page
// or device it is looked at from.
export interface Timer {
  id: number;
  staff_id: number;
  project_id: number | null;
  task_id: number | null;
  milestone_id: number | null;
  note: string;
  billable: boolean;
  started_at: string;
}

// Running is a timer running, as Running now shows it (runningResponse).
export interface Running extends Timer, On {
  person: Person;
}

// Row is a row of the week (rowResponse): what it is on, its note when it has neither task nor milestone, whether it is
// billable, its minutes each day and all of them, and the ID of the timer running in today's cell, or null.
export interface Row extends On {
  note: string;
  billable: boolean;
  days: number[];
  minutes: number;
  running: number | null;
}

// PersonWeek is one person's week: their rows, and their minutes, all of them and those billable.
export interface PersonWeek {
  person: Person;
  minutes: number;
  billable: number;
  rows: Row[];
}

// Bar is a project's minutes in the week, or those on no project when project is null, and whether any are billable.
export interface Bar {
  project: ProjectRef | null;
  minutes: number;
  billable: boolean;
}

// Ready is something ready to invoice: a project by the hour's billable time on no invoice and what it comes to at its
// rate; its time on a draft, draft being the newest of its drafts, and what they come to; or a fixed price's next
// dated milestone and its amount, in the project's currency.
export interface Ready {
  project: ProjectRef;
  minutes: number;
  draft: number | null;
  milestone: { id: number; name: string; due_on: string; amount: number } | null;
  amount: number;
}

// Week is the team's week, as the Time page shows it (weekResponse). start and end are its first and last days and
// days all seven; today is the business's day; this is the first day of this week, which Next week goes no further
// than, and first the first day of the earliest week with time logged, which Last week goes no further back than.
// minutes and billable are the week's, and by_day its minutes each day. The timers running and what is ready to invoice
// come with it.
export interface Week {
  start: string;
  end: string;
  days: string[];
  today: string;
  this: string;
  first: string;
  people: PersonWeek[];
  by_day: number[];
  minutes: number;
  billable: number;
  projects: Bar[];
  running: Running[];
  ready: Ready[];
}

// Day is a day's time, as the Day view shows it (dayResponse), with its week: everybody's entries on it, by whose they
// are, and its minutes, all of them and those billable.
export interface Day {
  day: string;
  today: string;
  start: string;
  end: string;
  days: string[];
  entries: Listed[];
  minutes: number;
  billable: number;
}

// Choice is a project time can be logged on, with its tasks, done or not, and a fixed price's milestones.
export interface Choice extends ProjectRef {
  tasks: (Part & { done: boolean })[];
  milestones: Part[];
}

// Choices are what Add time and Start timer offer (choicesResponse): whoever logs time, by name, and the projects
// under way, by name.
export interface Choices {
  today: string;
  people: (Person & { role: string })[];
  projects: Choice[];
}

// EntryForm is time as Add time and its Edit send it, every field each time. staff is whose it is, null for the one
// logging it; project, task and milestone are what it is on, each null for none.
export interface EntryForm {
  staff: number | null;
  worked_on: string;
  project: number | null;
  task: number | null;
  milestone: number | null;
  minutes: number;
  note: string;
  billable: boolean;
}

// TimerForm is a timer as Start timer sends it, for whoever starts it.
export interface TimerForm {
  project: number | null;
  task: number | null;
  milestone: number | null;
  note: string;
  billable: boolean;
}

// getWeek is the week week is a day of, as 2006-01-02, or this week for none.
export function getWeek(week = "", signal?: AbortSignal): Promise<Week> {
  return call<Week>("GET", `/admin/time${week ? `?week=${encodeURIComponent(week)}` : ""}`, undefined, signal);
}

export function getDay(day: string, signal?: AbortSignal): Promise<Day> {
  return call<Day>("GET", `/admin/time/days/${encodeURIComponent(day)}`, undefined, signal);
}

export function getChoices(signal?: AbortSignal): Promise<Choices> {
  return call<Choices>("GET", "/admin/time/choices", undefined, signal);
}

export function logTime(form: EntryForm): Promise<Entry> {
  return call<Entry>("POST", "/admin/time", form);
}

export function changeTime(id: number, form: EntryForm): Promise<Entry> {
  return call<Entry>("PUT", `/admin/time/${id}`, form);
}

export function removeTime(id: number): Promise<void> {
  return call<void>("DELETE", `/admin/time/${id}`);
}

export function startTimer(form: TimerForm): Promise<Timer> {
  return call<Timer>("POST", "/admin/timers", form);
}

// stopTimer stops a timer, and answers with the time it logged.
export function stopTimer(id: number): Promise<Entry> {
  return call<Entry>("DELETE", `/admin/timers/${id}`);
}
