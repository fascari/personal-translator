import { Input, Label, Text, TextArea, TextField } from "react-aria-components";

interface Props {
  label: string;
  value: string;
  onChange: (value: string) => void;
  description?: string;
  isReadOnly?: boolean;
  isMultiline?: boolean;
}

const box =
  "rounded-md border border-border bg-surface-muted px-3 py-1.5 text-sm outline-none data-[focus-visible]:ring-2 data-[focus-visible]:ring-accent";

export function ProfileField({
  label,
  value,
  onChange,
  description,
  isReadOnly = false,
  isMultiline = false,
}: Props) {
  return (
    <TextField
      value={value}
      onChange={onChange}
      isReadOnly={isReadOnly}
      className="flex min-w-0 flex-1 flex-col gap-1"
    >
      <Label className="text-sm font-medium">{label}</Label>
      {isMultiline ? (
        <TextArea rows={5} className={`${box} resize-y`} />
      ) : (
        <Input className={box} />
      )}
      {description !== undefined && (
        <Text slot="description" className="text-xs text-content-muted">
          {description}
        </Text>
      )}
    </TextField>
  );
}
