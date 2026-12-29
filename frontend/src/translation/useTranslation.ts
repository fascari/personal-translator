import { useCallback, useEffect, useRef, useState } from "react";
import { errorMessage } from "../errorMessage";
import { TranslationError } from "./api";
import type {
  Delta,
  Failure,
  ShownResult,
  Translation,
  TranslationApi,
  TranslationRequest,
} from "./api";

const copiedForMs = 2000;

interface Done extends ShownResult {
  kind: "done";
}

interface Failed {
  failure: Failure;
  sessionChanges: number;
}

export type TranslationState =
  | { kind: "empty" }
  | {
      kind: "streaming";
      isRefining: boolean;
      partial?: Delta;
      previous?: Done;
    }
  | Done
  | ({ kind: "failed" } & Failed);

export type CopyState = "idle" | "copied" | "failed";

interface CopyOutcome {
  kind: "copied" | "failed";
  result: Done;
}

function append(state: TranslationState, delta: Delta): TranslationState {
  if (state.kind !== "streaming") {
    return state;
  }
  const isSameAttempt = state.partial?.attempt === delta.attempt;
  const text = (isSameAttempt ? (state.partial?.text ?? "") : "") + delta.text;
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
      "The request could not be completed. Try again.",
    ),
    ...(error instanceof TranslationError && {
      otherFailures: error.otherFailures,
    }),
  };
}

const empty: TranslationState = { kind: "empty" };

// A sign-in or another provider can fix what the last one failed at,
// even while the request that failed was still running.
function isOutdated(failed: Failed, sessionChanges: number): boolean {
  return (
    failed.failure.kind !== "other" && failed.sessionChanges !== sessionChanges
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
  onDone?: ((translation: Translation) => void) | undefined;
  onFailure?: (() => void) | undefined;
  session: Session;
}

export function useTranslation(
  api: TranslationApi,
  { onDone, onFailure, session }: Options,
) {
  const [latest, setState] = useState<TranslationState>(empty);
  const sessionChanges = useSessionChanges(session);
  const state =
    latest.kind === "failed" && isOutdated(latest, sessionChanges)
      ? empty
      : latest;
  // Beside the state, because the result that could not be refined stays there.
  const [unrefined, setUnrefined] = useState<Failed | null>(null);
  const refineFailure =
    unrefined && !isOutdated(unrefined, sessionChanges)
      ? unrefined.failure
      : null;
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

  /** Answers whether there is a new result. */
  const translate = useCallback(
    async (request: TranslationRequest): Promise<boolean> => {
      if (running.current || request.text.trim() === "") {
        return false;
      }
      const isRefining = request.refinement !== undefined;
      const call = new AbortController();
      running.current = call;
      call.signal.addEventListener("abort", () => {
        running.current = null;
        setState(discardPartial);
      });
      setUnrefined(null);
      setState((current) =>
        current.kind === "done"
          ? { kind: "streaming", isRefining, previous: current }
          : { kind: "streaming", isRefining },
      );

      let translation: Translation;
      try {
        translation = await api.translate(
          request,
          (delta) => {
            if (!call.signal.aborted) {
              setState((current) => append(current, delta));
            }
          },
          call.signal,
        );
      } catch (error) {
        if (!call.signal.aborted) {
          const failed = { failure: toFailure(error), sessionChanges };
          running.current = null;
          if (isRefining) {
            setState(discardPartial);
            setUnrefined(failed);
          } else {
            setState({ kind: "failed", ...failed });
          }
          onFailure?.();
        }
        return false;
      }
      if (call.signal.aborted) {
        return false;
      }
      running.current = null;
      setState({ kind: "done", request, translation });
      onDone?.(translation);
      return true;
    },
    [api, onDone, onFailure, sessionChanges],
  );

  const cancel = useCallback(() => {
    running.current?.abort();
  }, []);

  const clear = useCallback(() => {
    running.current?.abort();
    setState(empty);
  }, []);

  const show = useCallback(
    ({ request, translation }: ShownResult) => {
      running.current?.abort();
      setUnrefined(null);
      setState({ kind: "done", request, translation });
    },
    [],
  );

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

  return {
    state,
    refineFailure,
    copyState,
    translate,
    cancel,
    clear,
    show,
    copy,
  };
}
