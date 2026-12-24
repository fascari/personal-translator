import { useEffect, useRef } from "react";
import { Button, Label, TextArea, TextField } from "react-aria-components";
import { primaryButton, secondaryButton } from "./buttonStyles";

interface SourcePaneProps {
  text: string;
  onChange: (text: string) => void;
  onTranslate: () => void;
  onCancel: () => void;
  isTranslating: boolean;
  hasResult: boolean;
}

export function SourcePane({
  text,
  onChange,
  onTranslate,
  onCancel,
  isTranslating,
  hasResult,
}: SourcePaneProps) {
  const runButton = useRef<HTMLButtonElement>(null);
  const wasTranslating = useRef(isTranslating);
  useEffect(() => {
    if (wasTranslating.current === isTranslating) {
      return;
    }
    wasTranslating.current = isTranslating;
    // The pressed button leaves the screen and takes the focus with it.
    if (document.activeElement === document.body) {
      runButton.current?.focus();
    }
  }, [isTranslating]);

  return (
    <section
      aria-label="Source"
      className={`flex min-h-0 flex-col gap-2 px-4 pb-3 ${hasResult ? "basis-1/3" : "flex-1"}`}
    >
      <TextField
        value={text}
        onChange={onChange}
        onKeyDown={(event) => {
          if (event.metaKey && event.key === "Enter") {
            event.preventDefault();
            onTranslate();
            return;
          }
          event.continuePropagation();
        }}
        className="flex min-h-0 flex-1 flex-col"
      >
        <Label className="sr-only">Source text</Label>
        <TextArea
          placeholder="Type or paste text"
          className="flex-1 resize-none rounded-md border border-border bg-surface-muted p-3 outline-none placeholder:text-content-muted data-[focus-visible]:ring-2 data-[focus-visible]:ring-accent"
        />
      </TextField>
      <div className="flex items-center justify-between">
        <p className="text-sm text-content-muted">
          Portuguese <span aria-hidden="true">→</span>
          <span className="sr-only">to</span> English (US)
        </p>
        {/* The key keeps a press that began on Cancel from ending on Translate,
            because that would send the text again. */}
        <Button
          key={isTranslating ? "cancel" : "translate"}
          ref={runButton}
          onPress={isTranslating ? onCancel : onTranslate}
          isDisabled={!isTranslating && text.trim() === ""}
          className={
            hasResult || isTranslating ? secondaryButton : primaryButton
          }
        >
          {isTranslating ? "Cancel" : "Translate"}
          <kbd aria-hidden="true" className="font-sans text-xs opacity-70">
            {isTranslating ? "esc" : "⌘↩"}
          </kbd>
        </Button>
      </div>
    </section>
  );
}
