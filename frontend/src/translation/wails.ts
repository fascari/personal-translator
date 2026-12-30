import { Clipboard, Events } from "@wailsio/runtime";
import { TranslationsService } from "../../bindings/github.com/fascari/personal-translator/internal/desktop";
import type { TranslationDTO } from "../../bindings/github.com/fascari/personal-translator/internal/desktop";
import { providerFailures, TranslationError } from "./api";
import type { Delta, FailureKind, Translation, TranslationApi } from "./api";

const deltaEvent = "translation:delta";

interface DeltaDTO extends Delta {
  requestId: string;
}

function toFailureKind(kind: string): FailureKind {
  return providerFailures.find((known) => known === kind) ?? "other";
}

let requests = 0;

function nextRequestId(): string {
  requests += 1;
  return `${String(Date.now())}-${String(requests)}`;
}

function isDelta(data: unknown): data is DeltaDTO {
  return (
    typeof data === "object" &&
    data !== null &&
    ["requestId", "text", "provider", "model"].every(
      (key) => typeof (data as Record<string, unknown>)[key] === "string",
    )
  );
}

function toTranslation({
  text,
  provider,
  model,
}: Pick<Translation, "text" | "provider" | "model">): Translation {
  return { text, provider, model };
}

export function toFinished(result: TranslationDTO): Translation {
  return {
    ...toTranslation(result),
    ...(result.historyId > 0 && { historyId: result.historyId }),
    ...(result.historyFailed && { historyFailed: true }),
    ...(result.otherFailures?.length && {
      otherFailures: result.otherFailures,
    }),
  };
}

export const wailsTranslationApi: TranslationApi = {
  async translate(request, onDelta, signal) {
    const id = nextRequestId();
    const stopListening = Events.On(deltaEvent, (event) => {
      const data: unknown = event.data;
      if (isDelta(data) && data.requestId === id) {
        onDelta({ ...toTranslation(data), attempt: data.attempt ?? 0 });
      }
    });
    try {
      const { refinement, ...rest } = request;
      const result = await TranslationsService.Translate({
        ...rest,
        id,
        sourceLanguage: request.sourceLanguage ?? "",
        ...(refinement && {
          refinement: { ...refinement, historyId: refinement.historyId ?? 0 },
        }),
      }).cancelOn(signal);
      if (result.failure) {
        const { kind, message } = result.failure;
        throw new TranslationError({
          kind: toFailureKind(kind),
          message,
          otherFailures: result.otherFailures ?? [],
        });
      }
      return toFinished(result);
    } finally {
      stopListening();
    }
  },

  async copy(text) {
    await Clipboard.SetText(text);
  },
};
