export interface Translation {
  text: string;
  provider: string;
  model: string;
}

export interface TranslationApi {
  translate(
    text: string,
    onDelta: (delta: Translation) => void,
    signal: AbortSignal,
  ): Promise<Translation>;
  copy(text: string): Promise<void>;
}
