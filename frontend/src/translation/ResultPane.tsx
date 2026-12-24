import type { ReactNode } from "react";
import { Button } from "react-aria-components";
import type { Failure, Translation } from "./api";
import { primaryButton, secondaryButton } from "./buttonStyles";
import type { CopyState, TranslationState } from "./useTranslation";

interface ResultPaneProps {
  state: TranslationState;
  copyState: CopyState;
  onCopy: () => void;
  onRegenerate: () => void;
  renderFailure: (failure: Failure) => ReactNode;
}

export function ResultPane({
  state,
  copyState,
  onCopy,
  onRegenerate,
  renderFailure,
}: ResultPaneProps) {
  return (
    <section
      aria-label="Result"
      aria-live={state.kind === "failed" ? "off" : "polite"}
      aria-busy={state.kind === "streaming"}
      className="flex min-h-0 flex-1 flex-col gap-2 border-t border-border p-4"
    >
      <Content state={state} renderFailure={renderFailure} />
      {state.kind === "done" && (
        <div aria-live="off" className="flex flex-col gap-2">
          <div className="flex items-center gap-2">
            <Button onPress={onCopy} className={primaryButton}>
              {copyState === "copied" ? "Copied" : "Copy"}
              <kbd aria-hidden="true" className="font-sans text-xs opacity-70">
                ⇧⌘C
              </kbd>
            </Button>
            <Button onPress={onRegenerate} className={secondaryButton}>
              Regenerate
            </Button>
          </div>
          <span role="status" className="sr-only">
            {copyState === "copied" ? "Result copied" : ""}
          </span>
          {copyState === "failed" && (
            <p role="alert" className="text-sm">
              The result could not be copied. Try again.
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
}

function Content({ state, renderFailure }: ContentProps) {
  switch (state.kind) {
    case "empty":
      return <p className="text-content-muted">The result appears here</p>;
    case "streaming":
      return state.partial ? (
        <>
          <ResultText text={state.partial.text} />
          <Producer translation={state.partial} />
        </>
      ) : (
        <p className="text-content-muted">Waiting for the first words…</p>
      );
    case "done":
      return <ResultText text={state.translation.text} />;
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

function ResultText({ text }: { text: string }) {
  return (
    <p className="min-h-0 flex-1 overflow-y-auto text-lg break-words whitespace-pre-wrap select-text">
      {text}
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
