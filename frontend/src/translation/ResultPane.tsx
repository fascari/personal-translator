import { useMemo, useState } from "react";
import type { ReactNode } from "react";
import { Button } from "react-aria-components";
import type { FailedAttempt, Failure, ShownResult, Translation } from "./api";
import { primaryButton, secondaryButton } from "./buttonStyles";
import { diffWords } from "./diffWords";
import type { Change } from "./diffWords";
import { MarkedText } from "./MarkedText";
import { RefineBox } from "./RefineBox";
import type { Operation } from "./options";
import type { CopyState, TranslationState } from "./useTranslation";

interface ResultPaneProps {
  operation: Operation;
  state: TranslationState;
  copyState: CopyState;
  onCopy: () => void;
  /** The source holds this result, so the next press brings the old text back. */
  isReplaced: boolean;
  onReplace: () => void;
  renderFailure: (failure: Failure) => ReactNode;
  /** What else can be done with a result, such as rating it. */
  renderActions: (result: ShownResult) => ReactNode;
  /** Why the result on screen could not be refined. */
  refineFailure: Failure | null;
  onRefine: (instruction: string) => Promise<boolean>;
}

export function ResultPane({
  operation,
  state,
  copyState,
  onCopy,
  isReplaced,
  onReplace,
  renderFailure,
  renderActions,
  refineFailure,
  onRefine,
}: ResultPaneProps) {
  const [showsChanges, setShowsChanges] = useState(true);
  const changes = useMemo(
    () =>
      state.kind === "done" && state.request.operation === "improve"
        ? diffWords(state.request.text, state.translation.text)
        : [],
    [state],
  );
  const isRefining = state.kind === "streaming" && state.isRefining;
  const canRefine =
    operation !== "explain" && (isRefining || state.kind === "done");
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
          <div className="flex flex-wrap items-center gap-2">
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
            {renderActions(state)}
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
        </div>
      )}
      {canRefine && (
        <div aria-live="off" className="flex flex-col gap-2">
          {refineFailure && (
            <FailureNotice failure={refineFailure} render={renderFailure} />
          )}
          <RefineBox
            key={operation}
            isRunning={isRefining}
            onRefine={onRefine}
          />
        </div>
      )}
      {state.kind === "done" && (
        <div aria-live="off">
          <Producer translation={state.translation} />
          <OtherFailures failures={state.translation.otherFailures} />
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
      if (!state.partial) {
        return (
          <p className="text-content-muted">Waiting for the first words…</p>
        );
      }
      return state.partial.text === "" ? (
        <p className="text-content-muted">
          Trying {state.partial.provider}…
        </p>
      ) : (
        <>
          <ResultText>{state.partial.text}</ResultText>
          <Producer translation={state.partial} />
        </>
      );
    case "done":
      return (
        <ResultText>
          {changes ? <MarkedText changes={changes} /> : state.translation.text}
        </ResultText>
      );
    case "failed":
      return (
        <FailureNotice failure={state.failure} render={renderFailure} />
      );
  }
}

interface FailureNoticeProps {
  failure: Failure;
  render: (failure: Failure) => ReactNode;
}

function FailureNotice({ failure, render }: FailureNoticeProps) {
  return (
    <>
      {render(failure) ?? (
        <p
          role="alert"
          className="rounded-lg border border-border bg-surface-muted p-3 text-sm"
        >
          {failure.message}
        </p>
      )}
      <OtherFailures failures={failure.otherFailures} />
    </>
  );
}

function OtherFailures({
  failures = [],
}: {
  failures?: readonly FailedAttempt[] | undefined;
}) {
  if (failures.length === 0) {
    return null;
  }
  return (
    <ul aria-label="Also tried" className="text-xs text-content-muted">
      {failures.map(({ provider, model, message }) => (
        <li key={`${provider} ${model}`}>
          {`${[provider, model].filter(Boolean).join(", ")} did not answer. ${message}`}
        </li>
      ))}
    </ul>
  );
}

function ResultText({ children }: { children: ReactNode }) {
  return (
    <p
      role="group"
      aria-label="Result text"
      // eslint-disable-next-line jsx-a11y/no-noninteractive-tabindex -- the arrow keys can only scroll a long result that has the focus
      tabIndex={0}
      className="min-h-0 flex-1 overflow-y-auto rounded-md text-lg break-words whitespace-pre-wrap outline-none select-text focus-visible:ring-2 focus-visible:ring-accent"
    >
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
