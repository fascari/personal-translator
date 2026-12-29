import { describe, expect, it } from "vitest";
import { diffWords } from "./diffWords";
import type { Change } from "./diffWords";

function join(changes: Change[], without: Change["kind"]) {
  return changes
    .filter(({ kind }) => kind !== without)
    .map(({ text }) => text)
    .join("");
}

describe("diffWords", () => {
  it.each<{ name: string; source: string; result: string; want: Change[] }>([
    {
      name: "nothing when the texts are the same",
      source: "I have it.",
      result: "I have it.",
      want: [{ kind: "same", text: "I have it." }],
    },
    {
      name: "a replaced word",
      source: "I has it",
      result: "I have it",
      want: [
        { kind: "same", text: "I " },
        { kind: "removed", text: "has" },
        { kind: "added", text: "have" },
        { kind: "same", text: " it" },
      ],
    },
    {
      name: "only the punctuation that was added",
      source: "ok lets go",
      result: "ok, let's go",
      want: [
        { kind: "same", text: "ok" },
        { kind: "added", text: "," },
        { kind: "same", text: " " },
        { kind: "removed", text: "lets" },
        { kind: "added", text: "let's" },
        { kind: "same", text: " go" },
      ],
    },
    {
      name: "a removed word at the end",
      source: "go now",
      result: "go",
      want: [
        { kind: "same", text: "go" },
        { kind: "removed", text: " now" },
      ],
    },
    {
      name: "everything when the source was empty",
      source: "",
      result: "go",
      want: [{ kind: "added", text: "go" }],
    },
  ])("should mark $name", ({ source, result, want }) => {
    expect(diffWords(source, result)).toEqual(want);
  });

  it.each([
    ["a a a b", "a b a"],
    ["olá,\n\nvocê  viu? 👩‍💻", "Olá!\nvocê viu isso? 👩‍🔬"],
    ["same same", "same same same"],
    ["x ".repeat(3000), "y ".repeat(3000)],
  ])("should give both texts back, case %#", (source, result) => {
    const changes = diffWords(source, result);

    expect(join(changes, "added")).toBe(source);
    expect(join(changes, "removed")).toBe(result);
  });
});
