import { useCallback, useEffect, useRef, useState } from "react";
import { errorMessage } from "../errorMessage";
import type { Translation, TranslationApi } from "./api";

const copiedForMs = 2000;

interface Done {
  kind: "done";
  source: string;
  translation: Translation;
}

export type TranslationState =
  | { kind: "empty" }
  | { kind: "streaming"; partial?: Translation; previous?: Done }
  | Done
  | { kind: "failed"; message: string };

export type CopyState = "idle" | "copied" | "failed";

interface CopyOutcome {
  kind: "copied" | "failed";
  result: Done;
}

function append(state: TranslationState, delta: Translation): TranslationState {
  if (state.kind !== "streaming") {
    return state;
  }
  const text = (state.partial?.text ?? "") + delta.text;
  return { ...state, partial: { ...delta, text } };
}

function discardPartial(state: TranslationState): TranslationState {
  if (state.kind !== "streaming") {
    return state;
  }
  return state.previous ?? { kind: "empty" };
}

export function useTranslation(api: TranslationApi) {
  const [state, setState] = useState<TranslationState>({ kind: "empty" });
  const [copyOutcome, setCopyOutcome] = useState<CopyOutcome | null>(null);
  const running = useRef<AbortController | null>(null);

  useEffect(() => {
    if (copyOutcome?.kind !== "copied") {
      return;
    }
    const timer = setTimeout(() => {
      setCopyOutcome(null);
    }, copiedForMs);
    return () => {
      clearTimeout(timer);
    };
  }, [copyOutcome]);

  const translate = useCallback(
    async (source: string) => {
      if (running.current || source.trim() === "") {
        return;
      }
      const request = new AbortController();
      running.current = request;
      setState((current) =>
        current.kind === "done"
          ? { kind: "streaming", previous: current }
          : { kind: "streaming" },
      );

      let outcome: TranslationState;
      try {
        const translation = await api.translate(
          source,
          (delta) => {
            if (!request.signal.aborted) {
              setState((current) => append(current, delta));
            }
          },
          request.signal,
        );
        outcome = { kind: "done", source, translation };
      } catch (error) {
        const message = errorMessage(
          error,
          "The translation could not be completed. Try again.",
        );
        outcome = { kind: "failed", message };
      }
      if (!request.signal.aborted) {
        running.current = null;
        setState(outcome);
      }
    },
    [api],
  );

  const regenerate = useCallback(async () => {
    if (state.kind === "done") {
      await translate(state.source);
    }
  }, [state, translate]);

  const cancel = useCallback(() => {
    running.current?.abort();
    running.current = null;
    setState(discardPartial);
  }, []);

  const copy = useCallback(async () => {
    if (state.kind !== "done") {
      return;
    }
    try {
      await api.copy(state.translation.text);
      setCopyOutcome({ kind: "copied", result: state });
    } catch {
      setCopyOutcome({ kind: "failed", result: state });
    }
  }, [api, state]);

  const copyState: CopyState =
    copyOutcome?.result === state ? copyOutcome.kind : "idle";

  return { state, copyState, translate, regenerate, cancel, copy };
}
