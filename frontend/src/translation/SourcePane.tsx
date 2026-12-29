import { useEffect, useRef } from "react";
import { Button, Label, TextArea, TextField } from "react-aria-components";
import { primaryButton, secondaryButton } from "./buttonStyles";
import { LanguageBar } from "./LanguageBar";
import { languages, nameOf, operations } from "./options";
import type { Language } from "./options";
import type { Composer } from "./useComposer";

/** Unknown when no language was recognized, same when both sides are equal. */
export type LanguageProblem = "unknown" | "same";

interface SourcePaneProps {
  text: string;
  onChange: (text: string) => void;
  composer: Composer;
  detected: Language | undefined;
  canRun: boolean;
  onRun: () => void;
  canImprove: boolean;
  /** Improves the text once, without leaving Translate. */
  onImprove: () => void;
  onCancel: () => void;
  onClear: () => void;
  isRunning: boolean;
  canClear: boolean;
  /** Why the text cannot be translated yet. */
  languageProblem: LanguageProblem | null;
  hasResult: boolean;
}

export function SourcePane({
  text,
  onChange,
  composer,
  detected,
  canRun,
  onRun,
  canImprove,
  onImprove,
  onCancel,
  onClear,
  isRunning,
  canClear,
  languageProblem,
  hasResult,
}: SourcePaneProps) {
  const textArea = useRef<HTMLTextAreaElement>(null);
  const runButton = useRef<HTMLButtonElement>(null);
  const improveButton = useRef<HTMLButtonElement>(null);
  const wasRunning = useRef(isRunning);
  useEffect(() => {
    if (wasRunning.current === isRunning) {
      return;
    }
    wasRunning.current = isRunning;
    // The pressed button leaves the screen and takes the focus with it.
    if (document.activeElement === document.body) {
      runButton.current?.focus();
    }
    // Translate is disabled, and refuses the focus, for text in the target language.
    if (document.activeElement === document.body) {
      improveButton.current?.focus();
    }
  }, [isRunning]);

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
            onRun();
            return;
          }
          event.continuePropagation();
        }}
        className="flex min-h-0 flex-1 flex-col"
      >
        <Label className="sr-only">Source text</Label>
        <TextArea
          ref={textArea}
          placeholder="Type or paste text"
          className="flex-1 resize-none rounded-md border border-border bg-surface-muted p-3 outline-none placeholder:text-content-muted data-[focus-visible]:ring-2 data-[focus-visible]:ring-accent"
        />
      </TextField>
      <div
        role="status"
        className="text-sm text-content-muted empty:hidden"
      >
        {languageProblem === "unknown" &&
          "Choose the language of your text to translate it."}
        {languageProblem === "same" &&
          `This text already looks like ${nameOf(languages, composer.target)}. You can improve it instead.`}
      </div>
      <div className="flex flex-wrap items-center gap-2">
        <LanguageBar composer={composer} detected={detected} />
        <Button
          onPress={() => {
            onClear();
            textArea.current?.focus();
          }}
          isDisabled={!canClear || isRunning}
          className={`${secondaryButton} ml-auto`}
        >
          Clear
        </Button>
        {composer.operation === "translate" && !isRunning && (
          <Button
            ref={improveButton}
            onPress={onImprove}
            isDisabled={!canImprove}
            className={
              languageProblem === "same" && !hasResult
                ? primaryButton
                : secondaryButton
            }
          >
            Improve
          </Button>
        )}
        {/* The key keeps a press that began on Cancel from ending on Translate,
            because that would send the text again. */}
        <Button
          key={isRunning ? "cancel" : "run"}
          ref={runButton}
          onPress={isRunning ? onCancel : onRun}
          isDisabled={!isRunning && !canRun}
          className={
            hasResult || isRunning || languageProblem === "same"
              ? secondaryButton
              : primaryButton
          }
        >
          {isRunning ? "Cancel" : nameOf(operations, composer.operation)}
          <kbd aria-hidden="true" className="font-sans text-xs opacity-70">
            {isRunning ? "esc" : "⌘↩"}
          </kbd>
        </Button>
      </div>
    </section>
  );
}
