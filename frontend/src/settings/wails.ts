import { SettingsService } from "../../bindings/github.com/fascari/personal-translator/internal/desktop";
import { onStateChange } from "../stateChanges";
import type { SettingsApi } from "./api";

export const wailsSettingsApi: SettingsApi = {
  async load() {
    return await SettingsService.Load();
  },

  async saveDisplayName(name) {
    return await SettingsService.SaveDisplayName(name);
  },

  async saveOllamaAddress(address) {
    return await SettingsService.SaveOllamaAddress(address);
  },

  async open() {
    await SettingsService.Open();
  },

  onChange: onStateChange,
};
