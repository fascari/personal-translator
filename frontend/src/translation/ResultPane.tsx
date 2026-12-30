import { useMemo, useState } from "react";
import type { ReactNode } from "react";
import { Button } from "react-aria-components";
import type { Failure, ShownResult } from "./api";
import { secondaryButton } from "./buttonStyles";
import { diffWords } from "./diffWords";
import { RefineBox } from "./RefineBox";
import {
  CopyButton,
  FailureNotice,
  OtherFailures,
  Producer,
  ResultContent,
  ResultNotices,
} from "./ResultContent";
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
      <ResultContent
        state={state}
        renderFailure={renderFailure}
        changes={hasChanges && showsChanges ? changes : null}
      />
      {state.kind === "done" && (
        <div aria-live="off" className="flex flex-col gap-2">
          <div className="flex flex-wrap items-center gap-2">
            <CopyButton copyState={copyState} onCopy={onCopy} />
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
          <ResultNotices
            copyState={copyState}
            translation={state.translation}
          />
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
