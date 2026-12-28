export interface Translation {
  text: string;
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
    text: string,
    onDelta: (delta: Translation) => void,
    signal: AbortSignal,
  ): Promise<Translation>;
  copy(text: string): Promise<void>;
}
