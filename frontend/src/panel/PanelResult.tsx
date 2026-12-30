import type { ReactNode } from "react";
import type { Failure } from "../translation/api";
import {
  CopyButton,
  OtherFailures,
  Producer,
  ResultContent,
  ResultNotices,
} from "../translation/ResultContent";
import type { CopyState, TranslationState } from "../translation/useTranslation";

interface Props {
  state: TranslationState;
  copyState: CopyState;
  onCopy: () => void;
  renderFailure: (failure: Failure) => ReactNode;
}

export function PanelResult({
  state,
  copyState,
  onCopy,
  renderFailure,
}: Props) {
  return (
    <section
      aria-label="Result"
      aria-live={state.kind === "failed" ? "off" : "polite"}
      aria-busy={state.kind === "streaming"}
      className="flex flex-col gap-2 border-t border-border pt-3"
    >
      {/* The limit keeps the buttons in reach of a long result. */}
      <div className="flex max-h-64 flex-col gap-2">
        <ResultContent state={state} renderFailure={renderFailure} />
      </div>
      {state.kind === "done" && (
        <div aria-live="off" className="flex flex-col gap-2">
          <div className="flex items-center gap-3">
            <CopyButton copyState={copyState} onCopy={onCopy} />
            <Producer translation={state.translation} />
          </div>
          <ResultNotices
            copyState={copyState}
            translation={state.translation}
          />
          <OtherFailures failures={state.translation.otherFailures} />
        </div>
      )}
    </section>
  );
}
