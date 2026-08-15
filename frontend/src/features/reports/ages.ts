// SPDX-License-Identifier: Apache-2.0
// The spans of lateness Aging adds up by, as admin's home does (services/home.Span): not yet due, 1–30 days late,
// 31–60, 61–90 and over 90, by their words' names, and the colour each is drawn in, from the accent for what is not yet
// due through amber to red and darker, as the drawing's are.

export const AGES = ["notDue", "days30", "days60", "days90", "over90"] as const;

export const AGE_COLOURS = [
  "var(--bc-accent)",
  "var(--bc-warn)",
  "color-mix(in srgb, var(--bc-warn) 45%, var(--bc-danger))",
  "var(--bc-danger)",
  "color-mix(in srgb, var(--bc-danger) 70%, var(--bc-fg))",
] as const;
