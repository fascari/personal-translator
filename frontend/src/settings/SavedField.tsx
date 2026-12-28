import { useState } from "react";
import {
  Button,
  FieldError,
  Form,
  Input,
  Label,
  Text,
  TextField,
} from "react-aria-components";
import { errorMessage } from "../errorMessage";

interface Props {
  label: string;
  value: string;
  description?: string | undefined;
  onSave: (value: string) => Promise<void>;
}

/** A text field that keeps what the user typed until it is saved. */
export function SavedField({ label, value, description, onSave }: Props) {
  const [draft, setDraft] = useState<string | null>(null);
  const [failure, setFailure] = useState<string | null>(null);

  const save = async () => {
    if (draft === null) {
      return;
    }
    try {
      await onSave(draft);
      // Anything typed while this was saving is still not saved.
      setDraft((current) => (current === draft ? null : current));
      setFailure(null);
    } catch (error) {
      setFailure(errorMessage(error, "This could not be saved. Try again."));
    }
  };

  return (
    <Form
      validationBehavior="aria"
      onSubmit={(event) => {
        event.preventDefault();
        void save();
      }}
      className="flex items-start gap-2"
    >
      <TextField
        value={draft ?? value}
        onChange={(next) => {
          setDraft(next);
          setFailure(null);
        }}
        isInvalid={failure !== null}
        className="flex min-w-0 flex-1 flex-col gap-1"
      >
        <Label className="text-sm font-medium">{label}</Label>
        <Input className="rounded-md border border-border bg-surface-muted px-3 py-1.5 text-sm outline-none data-[focus-visible]:ring-2 data-[focus-visible]:ring-accent" />
        {/* Always there, because React Aria does not link one added later. */}
        <Text slot="description" className="text-xs text-content-muted">
          {description}
        </Text>
        <FieldError className="text-xs">{failure}</FieldError>
      </TextField>
      <Button
        type="submit"
        aria-label={`Save ${label}`}
        isDisabled={draft === null || draft === value}
        className="mt-6 rounded-md bg-accent px-3 py-1.5 text-sm font-medium text-on-accent outline-none data-[disabled]:opacity-50 data-[focus-visible]:ring-2 data-[focus-visible]:ring-accent data-[focus-visible]:ring-offset-2 data-[focus-visible]:ring-offset-surface data-[hovered]:opacity-80"
      >
        Save
      </Button>
    </Form>
  );
}
