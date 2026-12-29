import { useEffect, useRef } from "react";
import { Button, Input, TextField } from "react-aria-components";
import { controlStyle } from "../OptionSelect";

export type Pair = readonly [string, string];

interface Props {
  title: string;
  description: string;
  /** What one row is called, such as "Term". */
  rowName: string;
  columns: readonly [string, string];
  pairs: readonly Pair[];
  onChange: (pairs: Pair[]) => void;
  isReadOnly: boolean;
  max?: number;
}

const box =
  "w-full rounded-md border border-border bg-surface-muted px-2 py-1 text-sm outline-none placeholder:text-content-muted data-[focus-visible]:ring-2 data-[focus-visible]:ring-accent";

/** Edits rows of two texts. Terms and examples have the same shape. */
export function PairsEditor({
  title,
  description,
  rowName,
  columns,
  pairs,
  onChange,
  isReadOnly,
  max,
}: Props) {
  const addButton = useRef<HTMLButtonElement>(null);
  const hasRemoved = useRef(false);
  useEffect(() => {
    // The pressed button left with its row, and Add is enabled again only now.
    if (hasRemoved.current) {
      hasRemoved.current = false;
      addButton.current?.focus();
    }
  }, [pairs.length]);
  const [first, second] = columns;
  const replace = (index: number, pair: Pair) => {
    onChange(pairs.map((current, i) => (i === index ? pair : current)));
  };
  return (
    <div role="group" aria-label={title} className="flex flex-col gap-2">
      <p className="text-sm font-medium">
        {title}
        {max !== undefined && (
          <span className="font-normal text-content-muted">
            {` ${String(pairs.length)} of ${String(max)}`}
          </span>
        )}
      </p>
      <p className="text-xs text-content-muted">{description}</p>
      {pairs.map(([left, right], index) => {
        const row = `${rowName} ${String(index + 1)}`;
        return (
          <div key={index} className="flex items-center gap-2">
            <TextField
              aria-label={`${row}, ${first}`}
              value={left}
              onChange={(value) => {
                replace(index, [value, right]);
              }}
              isReadOnly={isReadOnly}
              className="min-w-0 flex-1"
            >
              <Input placeholder={first} className={box} />
            </TextField>
            <TextField
              aria-label={`${row}, ${second}`}
              value={right}
              onChange={(value) => {
                replace(index, [left, value]);
              }}
              isReadOnly={isReadOnly}
              className="min-w-0 flex-1"
            >
              <Input placeholder={second} className={box} />
            </TextField>
            {!isReadOnly && (
              <Button
                aria-label={`Remove ${row}`}
                onPress={() => {
                  hasRemoved.current = true;
                  onChange(pairs.filter((_, i) => i !== index));
                }}
                className={controlStyle}
              >
                <span aria-hidden="true">✕</span>
              </Button>
            )}
          </div>
        );
      })}
      {!isReadOnly && (
        <Button
          ref={addButton}
          isDisabled={max !== undefined && pairs.length >= max}
          onPress={() => {
            onChange([...pairs, ["", ""]]);
          }}
          className={`${controlStyle} self-start`}
        >
          Add {rowName.toLowerCase()}
        </Button>
      )}
    </div>
  );
}
