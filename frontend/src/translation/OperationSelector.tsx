import { ToggleButton, ToggleButtonGroup } from "react-aria-components";
import { operations } from "./options";
import type { Operation } from "./options";

interface Props {
  value: Operation;
  onChange: (operation: Operation) => void;
}

export function OperationSelector({ value, onChange }: Props) {
  return (
    <ToggleButtonGroup
      aria-label="Operation"
      disallowEmptySelection
      selectedKeys={[value]}
      onSelectionChange={(keys) => {
        const chosen = operations.find(({ id }) => keys.has(id));
        if (chosen) {
          onChange(chosen.id);
        }
      }}
      className="flex gap-1 rounded-lg bg-surface-muted p-0.5"
    >
      {operations.map(({ id, name }) => (
        <ToggleButton
          key={id}
          id={id}
          className="cursor-default rounded-md px-3 py-1 text-sm outline-none data-[focus-visible]:ring-2 data-[focus-visible]:ring-accent data-[selected]:bg-surface data-[selected]:font-semibold data-[selected]:shadow-sm"
        >
          {name}
        </ToggleButton>
      ))}
    </ToggleButtonGroup>
  );
}
