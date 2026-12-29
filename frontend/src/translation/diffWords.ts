export interface Change {
  kind: "same" | "added" | "removed";
  text: string;
}

const token = /\s+|[\p{L}\p{N}]+(?:['’-][\p{L}\p{N}]+)*|[^\s]/gu;

/** Above this many pairs of words a comparison would freeze the window. */
const maxPairs = 4_000_000;

/** Joining what is not removed gives back the result, character by character. */
export function diffWords(source: string, result: string): Change[] {
  const before: string[] = source.match(token) ?? [];
  const after: string[] = result.match(token) ?? [];
  let start = 0;
  while (start < before.length && before[start] === after[start]) {
    start += 1;
  }
  let end = 0;
  while (
    end < Math.min(before.length, after.length) - start &&
    before.at(-1 - end) === after.at(-1 - end)
  ) {
    end += 1;
  }

  const changes: Change[] = [];
  push(changes, "same", before.slice(0, start));
  compare(
    changes,
    before.slice(start, before.length - end),
    after.slice(start, after.length - end),
  );
  push(changes, "same", before.slice(before.length - end));
  return changes;
}

function compare(changes: Change[], before: string[], after: string[]) {
  if (before.length * after.length > maxPairs) {
    push(changes, "removed", before);
    push(changes, "added", after);
    return;
  }
  const width = after.length + 1;
  const common = new Uint32Array((before.length + 1) * width);
  const at = (i: number, j: number) => common[i * width + j] ?? 0;
  for (let i = before.length - 1; i >= 0; i -= 1) {
    for (let j = after.length - 1; j >= 0; j -= 1) {
      common[i * width + j] =
        before[i] === after[j]
          ? at(i + 1, j + 1) + 1
          : Math.max(at(i + 1, j), at(i, j + 1));
    }
  }

  let i = 0;
  let j = 0;
  while (i < before.length || j < after.length) {
    if (i < before.length && j < after.length && before[i] === after[j]) {
      push(changes, "same", before.slice(i, i + 1));
      i += 1;
      j += 1;
    } else if (
      i < before.length &&
      (j === after.length || at(i + 1, j) >= at(i, j + 1))
    ) {
      push(changes, "removed", before.slice(i, i + 1));
      i += 1;
    } else {
      push(changes, "added", after.slice(j, j + 1));
      j += 1;
    }
  }
}

function push(changes: Change[], kind: Change["kind"], tokens: string[]) {
  const text = tokens.join("");
  const last = changes.at(-1);
  if (text === "") {
    return;
  }
  if (last?.kind === kind) {
    last.text += text;
    return;
  }
  changes.push({ kind, text });
}
