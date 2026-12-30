import { beforeEach, describe, expect, it, vi } from "vitest";
import { savedSettings } from "../fakeApis";
import { wailsSettingsApi } from "./wails";

const service = vi.hoisted(() => ({
  Load: vi.fn(),
  SaveDisplayName: vi.fn(),
  SaveOllamaAddress: vi.fn(),
  SaveHistory: vi.fn(),
  SaveHistoryRetention: vi.fn(),
  SaveUpdateChecks: vi.fn(),
  OpenAtLogin: vi.fn(),
  SaveOpenAtLogin: vi.fn(),
  ShowLoginItems: vi.fn(),
  Open: vi.fn(),
}));

vi.mock("@wailsio/runtime", () => ({ Events: { On: vi.fn() } }));
vi.mock(
  "../../bindings/github.com/fascari/personal-translator/internal/desktop",
  () => ({ SettingsService: service }),
);

describe("wailsSettingsApi", () => {
  beforeEach(() => {
    vi.resetAllMocks();
  });

  it("should read and save each setting in Go", async () => {
    const renamed = { ...savedSettings, displayName: "Bia" };
    const moved = { ...savedSettings, ollamaIsLocal: false };
    service.Load.mockResolvedValue(savedSettings);
    service.SaveDisplayName.mockResolvedValue(renamed);
    service.SaveOllamaAddress.mockResolvedValue(moved);

    await expect(wailsSettingsApi.load()).resolves.toEqual(savedSettings);
    await expect(wailsSettingsApi.saveDisplayName("Bia")).resolves.toEqual(
      renamed,
    );
    await expect(
      wailsSettingsApi.saveOllamaAddress("192.168.1.5"),
    ).resolves.toEqual(moved);

    expect(service.SaveDisplayName).toHaveBeenCalledExactlyOnceWith("Bia");
    expect(service.SaveOllamaAddress).toHaveBeenCalledExactlyOnceWith(
      "192.168.1.5",
    );
  });

  it("should save the history choices in Go", async () => {
    const on = { ...savedSettings, history: "on" };
    const kept = { ...on, historyRetention: "7_days" };
    service.SaveHistory.mockResolvedValue(on);
    service.SaveHistoryRetention.mockResolvedValue(kept);

    await expect(wailsSettingsApi.saveHistory(true)).resolves.toEqual(on);
    await expect(
      wailsSettingsApi.saveHistoryRetention("7_days"),
    ).resolves.toEqual(kept);

    expect(service.SaveHistory).toHaveBeenCalledExactlyOnceWith(true);
    expect(service.SaveHistoryRetention).toHaveBeenCalledExactlyOnceWith(
      "7_days",
    );
  });

  it("should save the choice about updates in Go", async () => {
    const off = { ...savedSettings, checksForUpdates: false };
    service.SaveUpdateChecks.mockResolvedValue(off);

    await expect(wailsSettingsApi.saveUpdateChecks(false)).resolves.toEqual(off);

    expect(service.SaveUpdateChecks).toHaveBeenCalledExactlyOnceWith(false);
  });

  it("should read and change opening at login in Go", async () => {
    service.OpenAtLogin.mockResolvedValue("blocked");
    service.SaveOpenAtLogin.mockResolvedValue("on");

    await expect(wailsSettingsApi.openAtLogin()).resolves.toBe("blocked");
    await expect(wailsSettingsApi.saveOpenAtLogin(true)).resolves.toBe("on");
    await wailsSettingsApi.showLoginItems();

    expect(service.SaveOpenAtLogin).toHaveBeenCalledExactlyOnceWith(true);
    expect(service.ShowLoginItems).toHaveBeenCalledOnce();
  });

  it("should open the Settings window", async () => {
    await wailsSettingsApi.open();

    expect(service.Open).toHaveBeenCalledOnce();
  });
});
