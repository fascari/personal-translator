export interface Translation {
  text: string;
  provider: string;
  model: string;
}

export const accountFailures = [
  "sign_in_required",
  "not_enabled",
  "not_allowed",
  "usage_limit",
] as const;

export type FailureKind = (typeof accountFailures)[number] | "other";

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
