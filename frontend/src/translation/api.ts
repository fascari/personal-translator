import type { Language, Operation, Tone } from "./options";

export interface TranslationRequest {
  operation: Operation;
  tone: Tone;
  /** Undefined when only Translate needs to know it. */
  sourceLanguage: Language | undefined;
  targetLanguage: Language;
  profileId: string;
  text: string;
  refinement?: Refinement;
}

export const maxInstruction = 300;

/** One change to a result that is already on the screen. */
export interface Refinement {
  previous: string;
  instruction: string;
  /** The history entry of the previous result, which the new one takes over. */
  historyId?: number;
}

export interface Translation {
  text: string;
  provider: string;
  model: string;
  /** The history entry that holds this result, when it was saved. */
  historyId?: number;
  /** The history is on and could not keep this result. */
  historyFailed?: boolean;
}

export interface ShownResult {
  request: Pick<
    TranslationRequest,
    "operation" | "text" | "sourceLanguage" | "targetLanguage"
  >;
  translation: Translation;
}

/** A result from before, with what is needed to show it again. */
export interface SavedResult {
  id: number;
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
