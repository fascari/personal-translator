import { useEffect, useState } from "react";
import type { ReactNode } from "react";
import type { Failure, TranslationApi } from "./api";
import { ResultPane } from "./ResultPane";
import { SourcePane } from "./SourcePane";
import { useTranslation } from "./useTranslation";

// WebKit ends a composition before the Esc that closed it, so isComposing is
// already false there and only this key code tells the two apart.
const compositionKeyCode = 229;

function isComposing(event: KeyboardEvent): boolean {
  // eslint-disable-next-line @typescript-eslint/no-deprecated
  return event.isComposing || event.keyCode === compositionKeyCode;
}

interface TranslationViewProps {
  api: TranslationApi;
  /** The provider session in use: undefined while unknown, null when there is none. */
  session?: string | null | undefined;
  onFailure?: () => void;
  /** Returns null for a failure that only needs its message. */
  renderFailure?: (failure: Failure) => ReactNode;
}

export function TranslationView({
  api,
  session,
  onFailure,
  renderFailure = () => null,
}: TranslationViewProps) {
  const [source, setSource] = useState("");
  const { state, copyState, translate, regenerate, cancel, copy } =
    useTranslation(api, { onFailure, session });

  useEffect(() => {
    const onKeyDown = (event: KeyboardEvent) => {
      if (event.defaultPrevented || event.repeat || isComposing(event)) {
        return;
      }
      if (event.key === "Escape" && state.kind === "streaming") {
        event.preventDefault();
        cancel();
      }
      if (
        event.metaKey &&
        event.shiftKey &&
        event.key.toLowerCase() === "c" &&
        state.kind === "done"
      ) {
        event.preventDefault();
        void copy();
      }
    };
    window.addEventListener("keydown", onKeyDown);
    return () => {
      window.removeEventListener("keydown", onKeyDown);
    };
  }, [state.kind, cancel, copy]);

  return (
    <div className="flex min-h-0 flex-1 flex-col">
      <SourcePane
        text={source}
        onChange={setSource}
        onTranslate={() => void translate(source)}
        onCancel={cancel}
        isTranslating={state.kind === "streaming"}
        hasResult={state.kind === "done"}
      />
      <ResultPane
        state={state}
        copyState={copyState}
        renderFailure={renderFailure}
        onCopy={() => void copy()}
        onRegenerate={() => void regenerate()}
      />
    </div>
  );
}
