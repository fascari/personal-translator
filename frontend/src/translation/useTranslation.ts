import { useCallback, useEffect, useRef, useState } from "react";
import { errorMessage } from "../errorMessage";
import { TranslationError } from "./api";
import type { Failure, Translation, TranslationApi } from "./api";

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
  | { kind: "failed"; failure: Failure; sessionChanges: number };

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

function toFailure(error: unknown): Failure {
  return {
    kind: error instanceof TranslationError ? error.kind : "other",
    message: errorMessage(
      error,
      "The translation could not be completed. Try again.",
    ),
  };
}

const empty: TranslationState = { kind: "empty" };

// A sign-in or another provider can fix what the last one failed at,
// even while the request that failed was still running.
function isOutdated(state: TranslationState, sessionChanges: number): boolean {
  return (
    state.kind === "failed" &&
    state.failure.kind !== "other" &&
    state.sessionChanges !== sessionChanges
  );
}

type Session = string | null | undefined;

/** Counts the changes from one known session to another. */
function useSessionChanges(session: Session): number {
  const [known, setKnown] = useState({ session, changes: 0 });
  if (session !== undefined && session !== known.session) {
    const isFirst = known.session === undefined;
    setKnown({ session, changes: known.changes + (isFirst ? 0 : 1) });
  }
  return known.changes;
}

interface Options {
  onFailure?: (() => void) | undefined;
  session: Session;
}

export function useTranslation(
  api: TranslationApi,
  { onFailure, session }: Options,
) {
  const [latest, setState] = useState<TranslationState>(empty);
  const sessionChanges = useSessionChanges(session);
  const state = isOutdated(latest, sessionChanges) ? empty : latest;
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
      request.signal.addEventListener("abort", () => {
        running.current = null;
        setState(discardPartial);
      });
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
        outcome = { kind: "failed", failure: toFailure(error), sessionChanges };
      }
      if (!request.signal.aborted) {
        running.current = null;
        setState(outcome);
        if (outcome.kind === "failed") {
          onFailure?.();
        }
      }
    },
    [api, onFailure, sessionChanges],
  );

  const regenerate = useCallback(async () => {
    if (state.kind === "done") {
      await translate(state.source);
    }
  }, [state, translate]);

  const cancel = useCallback(() => {
    running.current?.abort();
  }, []);

  useEffect(() => {
    if (session === null) {
      cancel();
    }
  }, [session, cancel]);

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
