import type { ReactNode } from "react";
import { Button } from "react-aria-components";
import type { FailedAttempt, Failure, Translation } from "./api";
import { primaryButton } from "./buttonStyles";
import type { Change } from "./diffWords";
import { MarkedText } from "./MarkedText";
import type { CopyState, TranslationState } from "./useTranslation";

interface ResultContentProps {
  state: TranslationState;
  renderFailure: (failure: Failure) => ReactNode;
  /** Null shows the plain result. */
  changes?: Change[] | null;
}

export function ResultContent({
  state,
  renderFailure,
  changes = null,
}: ResultContentProps) {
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

export function FailureNotice({ failure, render }: FailureNoticeProps) {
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

export function OtherFailures({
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

export function Producer({ translation }: { translation: Translation }) {
  return (
    <p className="text-xs text-content-muted">
      {translation.provider}, {translation.model}
    </p>
  );
}

export function CopyButton({
  copyState,
  onCopy,
}: {
  copyState: CopyState;
  onCopy: () => void;
}) {
  return (
    <Button onPress={onCopy} className={primaryButton}>
      {copyState === "copied" ? "Copied" : "Copy"}
      <kbd aria-hidden="true" className="font-sans text-xs opacity-70">
        ⇧⌘C
      </kbd>
    </Button>
  );
}

/** What went right or wrong after the result arrived. */
export function ResultNotices({
  copyState,
  translation,
}: {
  copyState: CopyState;
  translation: Translation;
}) {
  return (
    <>
      <span role="status" className="sr-only">
        {copyState === "copied" ? "Result copied" : ""}
      </span>
      {copyState === "failed" && (
        <p role="alert" className="text-sm">
          The result could not be copied. Try again.
        </p>
      )}
      {translation.historyFailed && (
        <p role="alert" className="text-sm">
          This result could not be saved to the history.
        </p>
      )}
    </>
  );
}
