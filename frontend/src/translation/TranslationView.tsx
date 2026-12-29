import { useEffect, useImperativeHandle, useState } from "react";
import type { ReactNode, Ref } from "react";
import type {
  Failure,
  SavedResult,
  ShownResult,
  Translation,
  TranslationApi,
} from "./api";
import { ResultPane } from "./ResultPane";
import { SourcePane } from "./SourcePane";
import type { LanguageProblem } from "./SourcePane";
import { detectLanguage } from "./detectLanguage";
import type { Language, Operation } from "./options";
import type { Composer } from "./useComposer";
import { useTranslation } from "./useTranslation";

// WebKit ends a composition before the Esc that closed it, so isComposing is
// already false there and only this key code tells the two apart.
const compositionKeyCode = 229;

function isComposing(event: KeyboardEvent): boolean {
  // eslint-disable-next-line @typescript-eslint/no-deprecated
  return event.isComposing || event.keyCode === compositionKeyCode;
}

/** The refine box, dialogs and open lists do something else with Enter. */
function hasOwnEnter(target: EventTarget | null): boolean {
  return (
    target instanceof Element &&
    target.closest("form input, [role=dialog], [role=alertdialog], [role=listbox], [role=menu]") !==
      null
  );
}

function findLanguageProblem(
  spoken: Language | undefined,
  target: Language,
): LanguageProblem | null {
  if (spoken === undefined) {
    return "unknown";
  }
  return spoken === target ? "same" : null;
}

/** The text that a result took the place of, kept so that it can come back. */
interface Replacement {
  by: Translation;
  original: string;
}

export interface TranslationHandle {
  /** Shows an earlier result with its text and choices, in place of what is there. */
  open: (saved: SavedResult) => void;
}

interface TranslationViewProps {
  ref?: Ref<TranslationHandle>;
  api: TranslationApi;
  composer: Composer;
  /** The provider session in use: undefined while unknown, null when there is none. */
  session?: string | null | undefined;
  onDone?: (translation: Translation) => void;
  onFailure?: () => void;
  /** Returns null for a failure that only needs its message. */
  renderFailure?: (failure: Failure) => ReactNode;
  renderActions?: (result: ShownResult) => ReactNode;
}

export function TranslationView({
  ref,
  api,
  composer,
  session,
  onDone,
  onFailure,
  renderFailure = () => null,
  renderActions = () => null,
}: TranslationViewProps) {
  const [source, setSource] = useState("");
  const [replacement, setReplacement] = useState<Replacement | null>(null);
  const { operation, tone, target, profileId } = composer;
  // Each tab keeps its own result, so a visit to Explain loses nothing.
  const tabs = {
    translate: useTranslation(api, { onDone, onFailure, session }),
    improve: useTranslation(api, { onDone, onFailure, session }),
    explain: useTranslation(api, { onDone, onFailure, session }),
  };
  useImperativeHandle(ref, () => ({
    open: (saved) => {
      const { id, source: text, result, provider, model, ...choices } = saved;
      composer.restore(saved);
      setSource(text);
      tabs[saved.operation].show({
        request: { ...choices, text },
        translation: { text: result, provider, model, historyId: id },
      });
    },
  }));
  const { state, refineFailure, copyState, translate, cancel, copy } =
    tabs[operation];
  const detected = detectLanguage(source);
  const spoken = composer.source === "detect" ? detected : composer.source;
  const hasText = source.trim() !== "";
  const languageProblem =
    operation === "translate" && hasText
      ? findLanguageProblem(spoken, target)
      : null;
  const canImprove = hasText && profileId !== undefined;
  const canRun = canImprove && languageProblem === null;

  const send = (requested: Operation) => {
    if (profileId !== undefined) {
      void translate({
        operation: requested,
        tone,
        sourceLanguage: spoken,
        targetLanguage: target,
        profileId,
        text: source,
      });
    }
  };

  const refine = async (instruction: string) => {
    if (state.kind !== "done" || profileId === undefined) {
      return false;
    }
    const { request, translation } = state;
    const { historyId } = translation;
    return translate({
      operation: request.operation,
      sourceLanguage: request.sourceLanguage,
      targetLanguage: request.targetLanguage,
      text: request.text,
      tone,
      profileId,
      refinement: {
        previous: translation.text,
        instruction,
        ...(historyId !== undefined && { historyId }),
      },
    });
  };

  const undoable =
    state.kind === "done" &&
    replacement?.by === state.translation &&
    source === state.translation.text
      ? replacement
      : null;
  const toggleReplacement = () => {
    if (undoable) {
      setSource(undoable.original);
      setReplacement(null);
    } else if (state.kind === "done") {
      setReplacement({ by: state.translation, original: source });
      setSource(state.translation.text);
    }
  };

  const run = () => {
    if (canRun) {
      send(operation);
    }
  };
  useEffect(() => {
    const onRunKey = (event: KeyboardEvent) => {
      const isRunKey = event.metaKey && event.key === "Enter";
      if (
        !isRunKey ||
        event.repeat ||
        isComposing(event) ||
        session === null ||
        hasOwnEnter(event.target)
      ) {
        return;
      }
      event.preventDefault();
      event.stopPropagation();
      run();
    };
    // On the way down, or the focused button would also take the Enter as a press.
    window.addEventListener("keydown", onRunKey, true);
    return () => {
      window.removeEventListener("keydown", onRunKey, true);
    };
  });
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
        composer={composer}
        detected={detected}
        canRun={canRun}
        onRun={run}
        canImprove={canImprove}
        onImprove={() => {
          send("improve");
        }}
        onCancel={cancel}
        onClear={() => {
          setSource("");
          for (const tab of Object.values(tabs)) {
            tab.clear();
          }
          composer.chooseSource("detect");
        }}
        isRunning={state.kind === "streaming"}
        canClear={
          source !== "" ||
          Object.values(tabs).some((tab) => tab.state.kind !== "empty")
        }
        languageProblem={languageProblem}
        hasResult={
          state.kind === "done" ||
          (state.kind === "streaming" && state.isRefining)
        }
      />
      <ResultPane
        operation={operation}
        state={state}
        copyState={copyState}
        renderFailure={renderFailure}
        onCopy={() => void copy()}
        isReplaced={undoable !== null}
        onReplace={toggleReplacement}
        renderActions={renderActions}
        refineFailure={refineFailure}
        onRefine={refine}
      />
    </div>
  );
}
