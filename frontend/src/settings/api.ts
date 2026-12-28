export interface Settings {
  displayName: string;
  ollamaAddress: string;
  ollamaIsLocal: boolean;
}

export interface SettingsApi {
  load(): Promise<Settings>;
  saveDisplayName(name: string): Promise<Settings>;
  saveOllamaAddress(address: string): Promise<Settings>;
  open(): Promise<void>;
  onChange(listener: () => void): () => void;
}
