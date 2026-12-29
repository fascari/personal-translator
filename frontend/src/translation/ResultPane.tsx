import { useMemo, useState } from "react";
import type { ReactNode } from "react";
import { Button } from "react-aria-components";
import type { Failure, Translation } from "./api";
import { primaryButton, secondaryButton } from "./buttonStyles";
import { diffWords } from "./diffWords";
import type { Change } from "./diffWords";
import { MarkedText } from "./MarkedText";
import type { CopyState, TranslationState } from "./useTranslation";

interface ResultPaneProps {
  state: TranslationState;
  copyState: CopyState;
  onCopy: () => void;
  /** The source holds this result, so the next press brings the old text back. */
  isReplaced: boolean;
  onReplace: () => void;
  renderFailure: (failure: Failure) => ReactNode;
}

export function ResultPane({
  state,
  copyState,
  onCopy,
  isReplaced,
  onReplace,
  renderFailure,
}: ResultPaneProps) {
  const [showsChanges, setShowsChanges] = useState(true);
  const changes = useMemo(
    () =>
      state.kind === "done" && state.request.operation === "improve"
        ? diffWords(state.request.text, state.translation.text)
        : [],
    [state],
  );
  const hasChanges = changes.some(({ kind }) => kind !== "same");
  return (
    <section
      aria-label="Result"
      aria-live={state.kind === "failed" ? "off" : "polite"}
      aria-busy={state.kind === "streaming"}
      className="flex min-h-0 flex-1 flex-col gap-2 border-t border-border p-4"
    >
      <Content
        state={state}
        renderFailure={renderFailure}
        changes={hasChanges && showsChanges ? changes : null}
      />
      {state.kind === "done" && (
        <div aria-live="off" className="flex flex-col gap-2">
          <div className="flex items-center gap-2">
            <Button onPress={onCopy} className={primaryButton}>
              {copyState === "copied" ? "Copied" : "Copy"}
              <kbd aria-hidden="true" className="font-sans text-xs opacity-70">
                ⇧⌘C
              </kbd>
            </Button>
            {hasChanges && (
              <Button onPress={onReplace} className={secondaryButton}>
                {isReplaced ? "Undo replace" : "Replace text"}
              </Button>
            )}
            {hasChanges && (
              <Button
                onPress={() => {
                  setShowsChanges(!showsChanges);
                }}
                className={secondaryButton}
              >
                {showsChanges ? "Hide changes" : "Show changes"}
              </Button>
            )}
            {changes.length > 0 && !hasChanges && (
              <p className="text-sm text-content-muted">Nothing to change</p>
            )}
          </div>
          <span role="status" className="sr-only">
            {copyState === "copied" ? "Result copied" : ""}
          </span>
          {copyState === "failed" && (
            <p role="alert" className="text-sm">
              The result could not be copied. Try again.
            </p>
          )}
          {state.translation.historyFailed && (
            <p role="alert" className="text-sm">
              This result could not be saved to the history.
            </p>
          )}
          <Producer translation={state.translation} />
        </div>
      )}
    </section>
  );
}

interface ContentProps {
  state: TranslationState;
  renderFailure: (failure: Failure) => ReactNode;
  /** Null shows the plain result. */
  changes: Change[] | null;
}

function Content({ state, renderFailure, changes }: ContentProps) {
  switch (state.kind) {
    case "empty":
      return <p className="text-content-muted">The result appears here</p>;
    case "streaming":
      return state.partial ? (
        <>
          <ResultText>{state.partial.text}</ResultText>
          <Producer translation={state.partial} />
        </>
      ) : (
        <p className="text-content-muted">Waiting for the first words…</p>
      );
    case "done":
      return (
        <ResultText>
          {changes ? <MarkedText changes={changes} /> : state.translation.text}
        </ResultText>
      );
    case "failed":
      return (
        renderFailure(state.failure) ?? (
          <p
            role="alert"
            className="rounded-lg border border-border bg-surface-muted p-3 text-sm"
          >
            {state.failure.message}
          </p>
        )
      );
  }
}

function ResultText({ children }: { children: ReactNode }) {
  return (
    <p className="min-h-0 flex-1 overflow-y-auto text-lg break-words whitespace-pre-wrap select-text">
      {children}
    </p>
  );
}

function Producer({ translation }: { translation: Translation }) {
  return (
    <p className="text-xs text-content-muted">
      {translation.provider}, {translation.model}
    </p>
  );
}
