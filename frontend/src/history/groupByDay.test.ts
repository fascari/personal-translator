import { describe, expect, it } from "vitest";
import { savedEntry } from "../fakeApis";
import { groupByDay } from "./groupByDay";

function at(id: number, date: Date) {
  return { ...savedEntry, id, createdAt: date.toISOString() };
}

describe("groupByDay", () => {
  it("should name the days in the time zone of the user", () => {
    const now = new Date(2026, 0, 1, 0, 30);
    const entries = [
      at(4, new Date(2026, 0, 1, 0, 5)),
      at(3, new Date(2025, 11, 31, 23, 55)),
      at(2, new Date(2025, 11, 31, 8, 0)),
      at(1, new Date(2025, 11, 30, 23, 59)),
    ];

    const days = groupByDay(entries, now).map(({ name, entries: listed }) => [
      name,
      listed.map(({ id }) => id),
    ]);

    expect(days).toEqual([
      ["Today", [4]],
      ["Yesterday", [3, 2]],
      ["December 30, 2025", [1]],
    ]);
  });
});
