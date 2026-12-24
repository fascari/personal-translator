import { useCallback, useRef, useState } from "react";
import { errorMessage } from "../errorMessage";
import type { Translation, TranslationApi } from "./api";

export type TranslationState =
  | { kind: "empty" }
  | { kind: "streaming"; partial?: Translation }
  | { kind: "done"; translation: Translation }
  | { kind: "failed"; message: string };

function append(state: TranslationState, delta: Translation): TranslationState {
  if (state.kind !== "streaming") {
    return state;
  }
  const text = (state.partial?.text ?? "") + delta.text;
  return { kind: "streaming", partial: { ...delta, text } };
}

export function useTranslation(api: TranslationApi) {
  const [state, setState] = useState<TranslationState>({ kind: "empty" });
  const running = useRef(false);

  const translate = useCallback(
    async (text: string) => {
      if (running.current || text.trim() === "") {
        return;
      }
      running.current = true;
      setState({ kind: "streaming" });
      try {
        const translation = await api.translate(text, (delta) => {
          setState((current) => append(current, delta));
        });
        setState({ kind: "done", translation });
      } catch (error) {
        const message = errorMessage(
          error,
          "The translation could not be completed. Try again.",
        );
        setState({ kind: "failed", message });
      } finally {
        running.current = false;
      }
    },
    [api],
  );

  return { state, translate };
}
