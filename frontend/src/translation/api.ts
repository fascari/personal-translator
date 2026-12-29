import type { Language, Operation, Tone } from "./options";

export interface TranslationRequest {
  operation: Operation;
  tone: Tone;
  /** Undefined when only Translate needs to know it. */
  sourceLanguage: Language | undefined;
  targetLanguage: Language;
  profileId: string;
  text: string;
}

export interface Translation {
  text: string;
  provider: string;
  model: string;
  /** The history is on and could not keep this result. */
  historyFailed?: boolean;
}

/** A result from before, with what is needed to show it again. */
export interface SavedResult {
  operation: Operation;
  tone: Tone;
  sourceLanguage: Language | undefined;
  targetLanguage: Language;
  source: string;
  result: string;
  provider: string;
  model: string;
}

export const providerFailures = [
  "sign_in_required",
  "not_enabled",
  "not_allowed",
  "usage_limit",
  "not_running",
  "no_model",
  "local_only",
] as const;

export type FailureKind = (typeof providerFailures)[number] | "other";

export interface Failure {
  kind: FailureKind;
  message: string;
}

export class TranslationError extends Error {
  readonly kind: FailureKind;

  constructor({ kind, message }: Failure) {
    super(message);
    this.name = "TranslationError";
    this.kind = kind;
  }
}

export interface TranslationApi {
  translate(
    request: TranslationRequest,
    onDelta: (delta: Translation) => void,
    signal: AbortSignal,
  ): Promise<Translation>;
  copy(text: string): Promise<void>;
}
