import { SettingsService } from "../../bindings/github.com/fascari/personal-translator/internal/desktop";
import { onStateChange } from "../stateChanges";
import type { SettingsDTO } from "../../bindings/github.com/fascari/personal-translator/internal/desktop";
import { known } from "../translation/options";
import { historyChoices, openAtLoginStates, retentions } from "./api";
import type { OpenAtLogin, Settings, SettingsApi } from "./api";

const unreadable = "The settings could not be read.";

function toSettings(dto: SettingsDTO): Settings {
  return {
    ...dto,
    history: known(historyChoices, dto.history, unreadable),
    historyRetention: known(retentions, dto.historyRetention, unreadable),
  };
}

function toOpenAtLogin(state: string): OpenAtLogin {
  return known(openAtLoginStates, state, unreadable);
}

export const wailsSettingsApi: SettingsApi = {
  async load() {
    return toSettings(await SettingsService.Load());
  },

  async saveDisplayName(name) {
    return toSettings(await SettingsService.SaveDisplayName(name));
  },

  async saveOllamaAddress(address) {
    return toSettings(await SettingsService.SaveOllamaAddress(address));
  },

  async saveHistory(isOn) {
    return toSettings(await SettingsService.SaveHistory(isOn));
  },

  async saveHistoryRetention(retention) {
    return toSettings(await SettingsService.SaveHistoryRetention(retention));
  },

  async saveUpdateChecks(isOn) {
    return toSettings(await SettingsService.SaveUpdateChecks(isOn));
  },

  async openAtLogin() {
    return toOpenAtLogin(await SettingsService.OpenAtLogin());
  },

  async saveOpenAtLogin(isOn) {
    return toOpenAtLogin(await SettingsService.SaveOpenAtLogin(isOn));
  },

  async showLoginItems() {
    await SettingsService.ShowLoginItems();
  },

  async open() {
    await SettingsService.Open();
  },

  onChange: onStateChange,
};
