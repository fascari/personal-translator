import type { Change } from "./diffWords";

/** Removed words cannot be selected, so a manual copy holds only the result. */
export function MarkedText({ changes }: { changes: Change[] }) {
  return changes.map(({ kind, text }, index) => {
    switch (kind) {
      case "same":
        return <span key={index}>{text}</span>;
      case "added":
        return (
          <ins key={index} className="rounded-sm bg-added no-underline">
            {text}
          </ins>
        );
      case "removed":
        return (
          <del key={index} className="rounded-sm bg-removed select-none">
            {text}
          </del>
        );
    }
  });
}
