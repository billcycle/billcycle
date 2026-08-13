// SPDX-License-Identifier: Apache-2.0
// Time invoiced as the server writes it on a draft (services/projects), so that Invoice unbilled time can say what the
// draft will hold before it is made: the lines, each billing its time to the thousandth of an hour at the project's
// rate.

import type { Lines, Unbilled, UnbilledEntry } from "@/features/projects/api";

// timeQuantity is minutes as a line made from time bills them: hours, to the nearest thousandth, as a line keeps its
// quantity (1500 is an hour and a half).
export function timeQuantity(minutes: number): number {
  return Math.floor((minutes * 1000 + 30) / 60);
}

// timeAmount is what minutes come to at rate, in minor units an hour, as a line billing them does: its quantity times
// the rate, rounded half up.
export function timeAmount(minutes: number, rate: number): number {
  return Math.floor((timeQuantity(minutes) * rate + 500) / 1000);
}

// TimeLine is a line the time chosen makes: what it is called, the details under it, and the minutes it bills.
export interface TimeLine {
  description: string;
  details: string;
  minutes: number;
}

// LineWords are the details the server writes under a line of time, in the words of the reader's language: of all of
// it, over the days it was worked ("Office move, Dec 1–Dec 8 (time from the project)"); of a task's; and of one entry,
// by its day and whose it is.
export interface LineWords {
  all: (project: string, days: string) => string;
  task: (project: string) => string;
  entry: (day: string, who: string) => string;
  day: (day: string) => string;
}

const sum = (list: UnbilledEntry[]): number => list.reduce((n, e) => n + e.minutes, 0);
// Oldest first, as the lines of each entry are made.
const oldest = (a: UnbilledEntry, b: UnbilledEntry): number =>
  a.worked_on === b.worked_on ? a.id - b.id : a.worked_on < b.worked_on ? -1 : 1;

// timeLines are the lines the entries chosen of u make, reading as how says: one of all of them, called what u says a
// line of all of it is, over the days they were worked; one for each task, in the tasks' order, the time on no task
// last under that name; or one for each entry, oldest first, called by its task, or else its note.
export function timeLines(u: Unbilled, chosen: UnbilledEntry[], how: Lines, words: LineWords): TimeLine[] {
  if (chosen.length === 0) {
    return [];
  }
  const project = u.project.name;
  if (how === "entry") {
    return [...chosen].sort(oldest).map((e) => ({
      description: e.task?.name ?? (e.note || u.line),
      details: words.entry(words.day(e.worked_on), e.person.name),
      minutes: e.minutes,
    }));
  }
  if (how === "task") {
    const order = (e: UnbilledEntry): number => {
      const i = u.tasks.findIndex((task) => task.id === e.task?.id);
      return i < 0 ? u.tasks.length : i;
    };
    const groups = new Map<number, UnbilledEntry[]>();
    for (const e of chosen) {
      groups.set(order(e), [...(groups.get(order(e)) ?? []), e]);
    }
    return [...groups.keys()]
      .sort((a, b) => a - b)
      .map((k) => ({
        description: u.tasks[k]?.name ?? u.line,
        details: words.task(project),
        minutes: sum(groups.get(k)!),
      }));
  }
  const days = chosen.map((e) => e.worked_on).sort();
  const first = words.day(days[0]!);
  const last = words.day(days[days.length - 1]!);
  return [
    {
      description: u.line,
      details: words.all(project, first === last ? first : `${first}–${last}`),
      minutes: sum(chosen),
    },
  ];
}
