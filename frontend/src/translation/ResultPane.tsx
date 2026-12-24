import type { Translation } from "./api";
import type { TranslationState } from "./useTranslation";

export function ResultPane({ state }: { state: TranslationState }) {
  return (
    <section
      aria-label="Result"
      aria-live={state.kind === "failed" ? "off" : "polite"}
      aria-busy={state.kind === "streaming"}
      className="flex min-h-0 flex-1 flex-col gap-2 border-t border-border p-4"
    >
      <Content state={state} />
    </section>
  );
}

function Content({ state }: { state: TranslationState }) {
  switch (state.kind) {
    case "empty":
      return <p className="text-content-muted">The result appears here</p>;
    case "streaming":
      return state.partial ? (
        <Produced translation={state.partial} />
      ) : (
        <p className="text-content-muted">Waiting for the first words…</p>
      );
    case "done":
      return <Produced translation={state.translation} />;
    case "failed":
      return (
        <p
          role="alert"
          className="rounded-lg border border-border bg-surface-muted p-3 text-sm"
        >
          {state.message}
        </p>
      );
  }
}

function Produced({ translation }: { translation: Translation }) {
  return (
    <>
      <p className="min-h-0 flex-1 overflow-y-auto text-lg break-words whitespace-pre-wrap select-text">
        {translation.text}
      </p>
      <p className="text-xs text-content-muted">
        {translation.provider}, {translation.model}
      </p>
    </>
  );
}
