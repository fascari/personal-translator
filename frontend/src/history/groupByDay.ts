import type { HistoryEntry } from "./api";

export interface Day {
  name: string;
  entries: HistoryEntry[];
}

function nameOfDay(date: Date, today: Date): string {
  const yesterday = new Date(today);
  yesterday.setDate(today.getDate() - 1);
  switch (date.toDateString()) {
    case today.toDateString():
      return "Today";
    case yesterday.toDateString():
      return "Yesterday";
    default:
      return date.toLocaleDateString("en-US", { dateStyle: "long" });
  }
}

/** Keeps the order of the entries, which come newest first. */
export function groupByDay(
  entries: readonly HistoryEntry[],
  today: Date,
): Day[] {
  const days: Day[] = [];
  for (const entry of entries) {
    const name = nameOfDay(new Date(entry.createdAt), today);
    const last = days.at(-1);
    if (last?.name === name) {
      last.entries.push(entry);
    } else {
      days.push({ name, entries: [entry] });
    }
  }
  return days;
}
