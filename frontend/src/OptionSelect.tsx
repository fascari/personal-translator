import type { RefObject } from "react";
import {
  Button,
  Label,
  ListBox,
  ListBoxItem,
  Popover,
  Select,
  SelectValue,
} from "react-aria-components";

export interface Option<Id extends string = string> {
  id: Id;
  name: string;
}

interface Props<Id extends string> {
  label: string;
  /** Shows the label beside the control and not only to VoiceOver. */
  showsLabel?: boolean;
  options: readonly Option<Id>[];
  value: Id;
  onChange: (id: Id) => void;
  onOpenChange?: (isOpen: boolean) => void;
  isDisabled?: boolean;
  placement?: "top start" | "bottom start";
  triggerRef?: RefObject<HTMLButtonElement | null>;
}

export const controlStyle =
  "flex min-w-0 items-center gap-1 rounded-md border border-border bg-surface-muted px-2 py-1 text-sm outline-none data-[disabled]:opacity-50 data-[focus-visible]:ring-2 data-[focus-visible]:ring-accent data-[hovered]:opacity-80 data-[pending]:opacity-50";

export function OptionSelect<Id extends string>({
  label,
  showsLabel = false,
  options,
  value,
  onChange,
  onOpenChange = () => undefined,
  isDisabled = false,
  placement = "bottom start",
  triggerRef,
}: Props<Id>) {
  return (
    <Select
      className="flex min-w-0 items-center gap-2"
      {...(!showsLabel && { "aria-label": label })}
      isDisabled={isDisabled}
      value={value}
      onChange={(id) => {
        const chosen = options.find((option) => option.id === id);
        if (chosen) {
          onChange(chosen.id);
        }
      }}
      onOpenChange={onOpenChange}
    >
      {showsLabel && (
        <Label className="shrink-0 text-sm text-content-muted">{label}</Label>
      )}
      <Button ref={triggerRef} className={`${controlStyle} max-w-52`}>
        <SelectValue className="truncate" />
        <span aria-hidden="true" className="text-xs text-content-muted">
          ▾
        </span>
      </Button>
      <Popover
        placement={placement}
        className="max-h-72 min-w-(--trigger-width) overflow-y-auto rounded-lg border border-border bg-surface p-1 shadow-lg"
      >
        <ListBox items={options} className="outline-none">
          {({ name }) => (
            <ListBoxItem
              textValue={name}
              className="cursor-default rounded-md px-2 py-1 text-sm outline-none data-[focused]:bg-accent data-[focused]:text-on-accent data-[selected]:font-semibold"
            >
              {name}
            </ListBoxItem>
          )}
        </ListBox>
      </Popover>
    </Select>
  );
}
