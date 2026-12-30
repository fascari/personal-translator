import type { Option } from "../OptionSelect";

export type HistoryChoice = "not_asked" | "on" | "off";
export type Retention = "forever" | "90_days" | "30_days" | "7_days";

export type OpenAtLogin = "off" | "on" | "blocked";

export const historyChoices: readonly Option<HistoryChoice>[] = [
  { id: "not_asked", name: "Not asked" },
  { id: "on", name: "On" },
  { id: "off", name: "Off" },
];

export const retentions: readonly Option<Retention>[] = [
  { id: "forever", name: "Forever" },
  { id: "90_days", name: "90 days" },
  { id: "30_days", name: "30 days" },
  { id: "7_days", name: "7 days" },
];

export const openAtLoginStates: readonly Option<OpenAtLogin>[] = [
  { id: "off", name: "Off" },
  { id: "on", name: "On" },
  { id: "blocked", name: "Blocked" },
];

export interface Settings {
  displayName: string;
  ollamaAddress: string;
  ollamaIsLocal: boolean;
  history: HistoryChoice;
  historyRetention: Retention;
  checksForUpdates: boolean;
}

export interface SettingsApi {
  load(): Promise<Settings>;
  saveDisplayName(name: string): Promise<Settings>;
  saveOllamaAddress(address: string): Promise<Settings>;
  saveHistory(isOn: boolean): Promise<Settings>;
  saveHistoryRetention(retention: Retention): Promise<Settings>;
  saveUpdateChecks(isOn: boolean): Promise<Settings>;
  openAtLogin(): Promise<OpenAtLogin>;
  saveOpenAtLogin(isOn: boolean): Promise<OpenAtLogin>;
  showLoginItems(): Promise<void>;
  open(): Promise<void>;
  onChange(listener: () => void): () => void;
}
