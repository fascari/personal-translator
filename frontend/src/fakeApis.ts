import { vi } from "vitest";
import type { Connection, ConnectionsApi } from "./connections/api";
import type { FallbacksApi } from "./fallbacks/api";
import type { HistoryApi, HistoryEntry } from "./history/api";
import type { ModelList, ModelsApi } from "./models/api";
import type { PanelApi } from "./panel/api";
import type { Profile, ProfileList, ProfilesApi } from "./profiles/api";
import type { Settings, SettingsApi } from "./settings/api";
import type { UpdatesApi } from "./updates/api";

export const ana: Connection = {
  id: "CONN001",
  provider: "chatgpt",
  label: "ana@example.com",
  status: "connected",
  active: true,
  chatgpt: { planUsage: "enabled", welcomePending: false },
};

export const localOllama: Connection = {
  id: "ollama",
  provider: "ollama",
  label: "http://127.0.0.1:11434",
  status: "connected",
  active: true,
};

export const savedSettings: Settings = {
  displayName: "Ana Souza",
  ollamaAddress: "http://127.0.0.1:11434",
  ollamaIsLocal: true,
  history: "off",
  historyRetention: "forever",
  checksForUpdates: true,
};

export const twoModels: ModelList = {
  models: [
    { id: "model-a", name: "Model A" },
    { id: "model-b", name: "Model B" },
  ],
  selected: "model-a",
};

export const neutral: Profile = {
  id: "builtin:neutral",
  isBuiltIn: true,
  name: "Neutral",
  description: "",
  instructions: "Use simple words.",
  audience: "",
  formality: "",
  defaultTone: "casual",
  defaultOperation: "translate",
  sourceLanguage: "pt-BR",
  targetLanguage: "en-US",
  terms: [],
  examples: [],
  localOnly: false,
};

export const anaVoice: Profile = {
  ...neutral,
  id: "PROFILE001",
  isBuiltIn: false,
  name: "Ana's voice",
  instructions: "Keep the jokes.",
  defaultTone: "formal",
  defaultOperation: "improve",
  terms: [{ text: "deploy", translation: "" }],
  examples: [{ source: "Bora almoçar?", result: "Lunch?" }],
};

export const twoProfiles: ProfileList = {
  profiles: [neutral, anaVoice],
  selected: neutral.id,
};

export function fakeProfiles(
  overrides: Partial<ProfilesApi> = {},
): ProfilesApi {
  return {
    list: vi.fn(() => Promise.resolve(twoProfiles)),
    choose: vi.fn(() => Promise.resolve()),
    create: vi.fn(() => Promise.resolve(anaVoice)),
    duplicate: vi.fn(() => Promise.resolve(anaVoice)),
    save: vi.fn(() => Promise.resolve()),
    addExample: vi.fn(() => Promise.resolve(anaVoice)),
    delete: vi.fn(() => Promise.resolve()),
    importFile: vi.fn(() => Promise.resolve(null)),
    exportFile: vi.fn(() => Promise.resolve()),
    onChange: vi.fn(() => () => undefined),
    ...overrides,
  };
}

export function fakePanel(overrides: Partial<PanelApi> = {}): PanelApi {
  return {
    resize: vi.fn(() => Promise.resolve()),
    hide: vi.fn(() => Promise.resolve()),
    openInMain: vi.fn(() => Promise.resolve()),
    onContent: vi.fn(() => () => undefined),
    ...overrides,
  };
}

export function fakeModels(overrides: Partial<ModelsApi> = {}): ModelsApi {
  return {
    list: vi.fn(() => Promise.resolve(twoModels)),
    choose: vi.fn(() => Promise.resolve()),
    ...overrides,
  };
}

export function fakeFallbacks(
  overrides: Partial<FallbacksApi> = {},
): FallbacksApi {
  return {
    list: vi.fn(() => Promise.resolve([])),
    save: vi.fn(() => Promise.resolve()),
    onChange: vi.fn(() => () => undefined),
    ...overrides,
  };
}

export function inactive(connection: Connection): Connection {
  return { ...connection, active: false };
}

/** Announces each change that worked, as Go does. */
export function fakeConnections(
  overrides: Partial<ConnectionsApi> = {},
): ConnectionsApi {
  const listeners = new Set<() => void>();
  const api: ConnectionsApi = {
    list: vi.fn(() => Promise.resolve([])),
    connectChatGPT: vi.fn(() => Promise.resolve(ana)),
    enableChatGPTPlanUsage: vi.fn(() => Promise.resolve(ana)),
    cancelChatGPT: vi.fn(() => Promise.resolve()),
    signOutChatGPT: vi.fn(() => Promise.resolve("revoked" as const)),
    acknowledgeChatGPTWelcome: vi.fn(() => Promise.resolve()),
    openChatGPTUsage: vi.fn(() => Promise.resolve()),
    connectOllama: vi.fn(() => Promise.resolve()),
    disconnectOllama: vi.fn(() => Promise.resolve()),
    activate: vi.fn(() => Promise.resolve()),
    onChange: (listener) => {
      listeners.add(listener);
      return () => {
        listeners.delete(listener);
      };
    },
    ...overrides,
  };
  const announce = () => {
    listeners.forEach((listener) => {
      listener();
    });
  };
  return {
    ...api,
    connectOllama: () => api.connectOllama().then(announce),
    disconnectOllama: () => api.disconnectOllama().then(announce),
    activate: (provider) => api.activate(provider).then(announce),
  };
}

export function fakeSettings(
  overrides: Partial<SettingsApi> = {},
): SettingsApi {
  return {
    load: vi.fn(() => Promise.resolve(savedSettings)),
    saveDisplayName: vi.fn(() => Promise.resolve(savedSettings)),
    saveOllamaAddress: vi.fn(() => Promise.resolve(savedSettings)),
    saveHistory: vi.fn(() => Promise.resolve(savedSettings)),
    saveHistoryRetention: vi.fn(() => Promise.resolve(savedSettings)),
    saveUpdateChecks: vi.fn(() => Promise.resolve(savedSettings)),
    openAtLogin: vi.fn(() => Promise.resolve("off" as const)),
    saveOpenAtLogin: vi.fn(() => Promise.resolve("off" as const)),
    showLoginItems: vi.fn(() => Promise.resolve()),
    open: vi.fn(() => Promise.resolve()),
    onChange: vi.fn(() => () => undefined),
    ...overrides,
  };
}

export function fakeUpdates(overrides: Partial<UpdatesApi> = {}): UpdatesApi {
  return {
    state: vi.fn(() => Promise.resolve({ status: "idle" as const })),
    install: vi.fn(() => Promise.resolve()),
    dismiss: vi.fn(() => Promise.resolve()),
    openDownloadPage: vi.fn(() => Promise.resolve()),
    onChange: vi.fn(() => () => undefined),
    ...overrides,
  };
}

export const savedEntry: HistoryEntry = {
  id: 1,
  createdAt: "2026-12-22T12:00:00Z",
  operation: "translate",
  tone: "formal",
  sourceLanguage: "en-US",
  targetLanguage: "pt-BR",
  profile: "Ana's voice",
  provider: "Ollama",
  model: "Model B",
  source: "The meeting is off",
  result: "A reunião caiu",
  rating: "",
};

export function fakeHistory(overrides: Partial<HistoryApi> = {}): HistoryApi {
  return {
    list: vi.fn(() => Promise.resolve({ entries: [], hasMore: false })),
    rate: vi.fn(() => Promise.resolve()),
    delete: vi.fn(() => Promise.resolve()),
    clear: vi.fn(() => Promise.resolve()),
    onChange: vi.fn(() => () => undefined),
    setSidebarWidth: vi.fn(() => Promise.resolve()),
    ...overrides,
  };
}
