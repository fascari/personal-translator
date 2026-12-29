import { useRef, useState } from "react";
import { Button, Form, Input, Label, TextField } from "react-aria-components";
import { controlStyle } from "../OptionSelect";
import { maxInstruction } from "./api";
import { secondaryButton } from "./buttonStyles";

const suggestions = [
  {
    name: "Shorter",
    instruction: "Make it shorter. Keep the meaning and every fact.",
  },
  {
    name: "More casual",
    instruction: "Make it more casual, as in a chat with a friend.",
  },
  {
    name: "No greeting",
    instruction: "Remove the greeting at the start. Change nothing else.",
  },
];

interface Props {
  isRunning: boolean;
  /** Answers whether there is a new result. */
  onRefine: (instruction: string) => Promise<boolean>;
}

/** Stays on the screen during a request, so it keeps the focus and what was typed. */
export function RefineBox({ isRunning, onRefine }: Props) {
  const [draft, setDraft] = useState("");
  const input = useRef<HTMLInputElement>(null);
  const submit = useRef<HTMLButtonElement>(null);
  const refine = async () => {
    if (!isRunning && draft.trim() !== "" && (await onRefine(draft))) {
      // Anything typed while this was running is still not sent.
      setDraft((current) => (current === draft ? "" : current));
      // An empty box disables the pressed button, which would keep the focus.
      if (document.activeElement === submit.current) {
        input.current?.focus();
      }
    }
  };
  return (
    <Form
      aria-label="Refine"
      onSubmit={(event) => {
        event.preventDefault();
        void refine();
      }}
      className="flex flex-col gap-2"
    >
      <div role="group" aria-label="Suggestions" className="flex flex-wrap gap-2">
        {suggestions.map(({ name, instruction }) => (
          <Button
            key={name}
            isPending={isRunning}
            onPress={() => void onRefine(instruction)}
            className={controlStyle}
          >
            {name}
          </Button>
        ))}
      </div>
      <div className="flex gap-2">
        <TextField
          value={draft}
          onChange={setDraft}
          maxLength={maxInstruction}
          className="min-w-0 flex-1"
        >
          <Label className="sr-only">Refine the result</Label>
          <Input
            ref={input}
            placeholder="Or say what to change"
            className="w-full rounded-md border border-border bg-surface-muted px-3 py-1.5 text-sm outline-none placeholder:text-content-muted data-[focus-visible]:ring-2 data-[focus-visible]:ring-accent"
          />
        </TextField>
        <Button
          ref={submit}
          type="submit"
          isPending={isRunning}
          isDisabled={draft.trim() === ""}
          className={secondaryButton}
        >
          Refine
        </Button>
      </div>
    </Form>
  );
}
