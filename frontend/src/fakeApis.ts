import { vi } from "vitest";
import type { Connection, ConnectionsApi } from "./connections/api";
import type { ModelList, ModelsApi } from "./models/api";
import type { Settings, SettingsApi } from "./settings/api";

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
};

export const twoModels: ModelList = {
  models: [
    { id: "model-a", name: "Model A" },
    { id: "model-b", name: "Model B" },
  ],
  selected: "model-a",
};

export function fakeModels(overrides: Partial<ModelsApi> = {}): ModelsApi {
  return {
    list: vi.fn(() => Promise.resolve(twoModels)),
    choose: vi.fn(() => Promise.resolve()),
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
    open: vi.fn(() => Promise.resolve()),
    onChange: vi.fn(() => () => undefined),
    ...overrides,
  };
}
