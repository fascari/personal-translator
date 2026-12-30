import { SwitchButton, SwitchField } from "react-aria-components";

interface Props {
  label: string;
  isSelected: boolean;
  onChange: (isSelected: boolean) => void;
}

export function SettingSwitch({ label, isSelected, onChange }: Props) {
  return (
    <SwitchField isSelected={isSelected} onChange={onChange}>
      <SwitchButton className="group flex items-center gap-2 text-sm font-medium outline-none">
        <span
          aria-hidden="true"
          className="flex h-5 w-9 items-center rounded-full border border-border bg-surface-muted p-0.5 group-data-[focus-visible]:ring-2 group-data-[focus-visible]:ring-accent group-data-[focus-visible]:ring-offset-2 group-data-[focus-visible]:ring-offset-surface group-data-[selected]:justify-end group-data-[selected]:border-accent group-data-[selected]:bg-accent"
        >
          <span className="size-3.5 rounded-full bg-content-muted group-data-[selected]:bg-on-accent" />
        </span>
        {label}
      </SwitchButton>
    </SwitchField>
  );
}
