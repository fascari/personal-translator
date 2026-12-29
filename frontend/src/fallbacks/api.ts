export interface Fallback {
  provider: string;
  model: string;
}

export interface FallbacksApi {
  list(): Promise<Fallback[]>;
  save(fallbacks: readonly Fallback[]): Promise<void>;
  onChange(listener: () => void): () => void;
}
